package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// Commands can't write on signs, colour beds or put plants in pots. A player can, and the builder is one. Once every block
// is in, it goes round and does those by hand, over the connection it already has. (Until 0.6 a second guest joined for
// this. A real Xbox answers that by throwing the first one out.)

type hands struct {
	conn   *minecraft.Conn
	bot    *Bot
	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	pos     mgl32.Vec3
	yaw     float32
	pitch   float32
	tele    bool
	held    protocol.ItemInstance
	opened  map[protocol.BlockPos]bool           // signs the console opened for writing, and whether it was the front
	records map[protocol.BlockPos]map[string]any // what the console last said a block holds
	ids     map[protocol.BlockPos]uint32         // the number the console last gave for the block in a place
	known   map[State]uint32                     // the console's own number for a block, once it's been seen
	why     string                               // how the last thing that failed went wrong
}

// The console ignores a click that names the wrong block, and it names blocks by number. The numbers shift with every game
// update that adds blocks, so working them out from a block list goes wrong as soon as the list is a little old. Until
// 0.6.6 that's what happened, and a real Xbox ignored every click. The console sends the number itself whenever a block
// changes nearby, so the builder changes the block, puts it back and reads the number.

const (
	whyIgnored = "the console didn't react when Brickie tapped them"
	whyLost    = "the console didn't keep what Brickie wrote or placed"
	whyReach   = "Brickie couldn't get next to them"
)

// note keeps a line for the report the player can copy.
func (p *hands) note(f string, a ...any) {
	joinTrace.hand(fmt.Sprintf(f, a...))
}

// guess works out a block's number from the block list, for when the console hasn't said.
func (p *hands) guess(st State) uint32 {
	n, _ := theBook().number(st, p.conn.GameData().UseBlockNetworkIDHashes)
	return n
}

func setblock(at protocol.BlockPos, st State) string {
	return strings.TrimSpace(fmt.Sprintf("/setblock %d %d %d %s %s", at[0], at[1], at[2], strings.TrimPrefix(st.Name, "minecraft:"), st.Props))
}

// number finds out the console's own number for a block by swapping it for something else and putting it back.
func (p *hands) number(ctx context.Context, by commander, at protocol.BlockPos, st State, swap string) uint32 {
	p.mu.Lock()
	id, ok := p.known[st]
	p.mu.Unlock()
	if ok {
		return id
	}
	mine := p.guess(st)
	put := func(s State) (uint32, bool) {
		p.mu.Lock()
		delete(p.ids, at)
		p.mu.Unlock()
		for try := 0; try < 12; try++ { // whatever was taken away has to go back
			if r, err := by.Do(ctx, setblock(at, s), 5*time.Second); err == nil && judge(r) == vDone {
				break
			}
			if ctx.Err() != nil || p.ctx.Err() != nil {
				return 0, false
			}
			time.Sleep(150 * time.Millisecond)
		}
		var id uint32
		ok := p.until(ctx, 800*time.Millisecond, func() (y bool) { id, y = p.ids[at]; return })
		return id, ok
	}
	other, _ := put(State{Name: swap})
	id, ok = put(st)
	if !ok || id == other {
		p.note("the console didn't give its number for %s %s, so using %d", st.Name, st.Props, mine)
		return mine
	}
	p.note("%s %s is %d on the console, %d in MapDrop's list", st.Name, st.Props, id, mine)
	p.mu.Lock()
	p.known[st] = id
	p.mu.Unlock()
	return id
}

// holds says whether swapping a block out for a moment would lose something.
func holds(st State) bool {
	return st.Name == "" || hasAnyOf(st.Name, "chest", "barrel", "shulker", "furnace", "smoker", "hopper", "dispenser", "dropper", "brewing", "lectern", "jukebox", "beacon", "command", "spawner", "shelf", "campfire", "crafter", "pot", "sign", "door", "bed", "vault", "hive", "nest", "sand", "gravel", "concrete_powder", "piston", "head", "skull", "banner", "air")
}

func hasAnyOf(s string, l ...string) bool {
	for _, x := range l {
		if strings.Contains(s, x) && !(x == "bed" && strings.Contains(s, "bedrock")) && !(x == "air" && strings.Contains(s, "stairs")) && !(x == "sand" && strings.Contains(s, "sandstone")) {
			return true
		}
	}
	return false
}

// useHands lets the builder do things by hand until Close is called.
func useHands(b *Bot) *hands {
	b.mu.Lock()
	at := b.pos
	b.mu.Unlock()
	p := &hands{conn: b.conn, bot: b, pos: at, opened: map[protocol.BlockPos]bool{}, records: map[protocol.BlockPos]map[string]any{}, ids: map[protocol.BlockPos]uint32{}, known: map[State]uint32{}}
	joinTrace.hand("")
	p.note("The console names blocks by %s", map[bool]string{true: "hash", false: "place in the list"}[b.conn.GameData().UseBlockNetworkIDHashes])
	p.ctx, p.cancel = context.WithCancel(b.ctx)
	b.hand.Store(p)
	return p
}

func (p *hands) Close() {
	p.bot.hand.Store(nil)
	p.cancel()
}

// see is shown everything the console sends the builder.
func (p *hands) see(pk packet.Packet) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch k := pk.(type) {
	case *packet.MovePlayer:
		if k.EntityRuntimeID == p.conn.GameData().EntityRuntimeID {
			p.pos, p.yaw, p.pitch, p.tele = k.Position, k.Yaw, k.Pitch, true
		}
	case *packet.CorrectPlayerMovePrediction:
		p.pos = k.Position
	case *packet.InventorySlot:
		if k.WindowID == protocol.WindowIDInventory && k.Slot == 0 {
			p.held = k.NewItem
		}
	case *packet.InventoryContent:
		if k.WindowID == protocol.WindowIDInventory && len(k.Content) > 0 {
			p.held = k.Content[0]
		}
	case *packet.OpenSign:
		p.opened[k.Position] = k.FrontSide
	case *packet.BlockActorData:
		p.records[k.Position] = k.NBTData
	case *packet.UpdateBlock:
		if k.Layer == 0 {
			p.ids[k.Position] = k.NewBlockRuntimeID
		}
	case *packet.UpdateSubChunkBlocks:
		for _, c := range k.Blocks {
			p.ids[c.BlockPos] = c.BlockRuntimeID
		}
	}
}

// pose adds which way the builder looks to what it reports 20 times a second.
func (p *hands) pose(in *packet.PlayerAuthInput) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.tele {
		in.InputData.Set(packet.InputFlagHandledTeleport)
		p.tele = false
	}
	in.Position, in.Yaw, in.HeadYaw, in.InteractYaw, in.Pitch, in.InteractPitch = p.pos, p.yaw, p.yaw, p.yaw, p.pitch, p.pitch
}

// until waits for something to become true.
func (p *hands) until(ctx context.Context, wait time.Duration, ok func() bool) bool {
	for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(25 * time.Millisecond) {
		p.mu.Lock()
		y := ok()
		p.mu.Unlock()
		if y {
			return true
		}
		if ctx.Err() != nil || p.ctx.Err() != nil {
			return false
		}
	}
	return false
}

// click uses whatever is held on a face of a block, the way a player's tap does. id is the console's number for that block.
func (p *hands) click(at protocol.BlockPos, face int32, id uint32) error {
	next := at
	next[[6]int{1, 1, 2, 2, 0, 0}[face]] += [6]int32{-1, 1, -1, 1, -1, 1}[face]
	spot := [6]mgl32.Vec3{{.5, 0, .5}, {.5, 1, .5}, {.5, .5, 0}, {.5, .5, 1}, {0, .5, .5}, {1, .5, .5}}[face]
	me := p.conn.GameData().EntityRuntimeID
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.conn.WritePacket(&packet.PlayerAction{EntityRuntimeID: me, ActionType: protocol.PlayerActionStartItemUseOn, BlockPosition: at, ResultPosition: next, BlockFace: face}); err != nil {
		return err
	}
	defer func() {
		_ = p.conn.WritePacket(&packet.PlayerAction{EntityRuntimeID: me, ActionType: protocol.PlayerActionStopItemUseOn, BlockPosition: next})
	}()
	return p.conn.WritePacket(&packet.InventoryTransaction{TransactionData: &protocol.UseItemTransactionData{
		ActionType: protocol.UseItemActionClickBlock, TriggerType: protocol.TriggerTypePlayerInput, BlockPosition: at, BlockFace: face,
		HeldItem: p.held, Position: p.pos, ClickedPosition: spot, BlockRuntimeID: id, ClientPrediction: protocol.ClientPredictionSuccess,
	}})
}

// commander runs a command as the builder. Tests stand in for it.
type commander interface {
	Do(ctx context.Context, cmd string, wait time.Duration) (result, error)
}

// job is one thing to do by hand, in world coordinates.
type handJob struct {
	Extra
	Block State // what stands there
}

// stand puts the builder next to a block, looking at it.
func (p *hands) stand(ctx context.Context, by commander, x, y, z float64, lx, ly, lz float64) error {
	want := mgl32.Vec3{float32(x), float32(y), float32(z)}
	if _, err := by.Do(ctx, fmt.Sprintf("/tp @s %.2f %.2f %.2f facing %.2f %.2f %.2f", x, y, z, lx, ly, lz), 5*time.Second); err != nil {
		return err
	}
	if !p.until(ctx, 3*time.Second, func() bool {
		d := p.pos.Sub(want)
		return math.Hypot(float64(d[0]), float64(d[2])) < 1 && math.Abs(float64(d[1])) < 3 && !p.tele
	}) {
		return errors.New("the builder couldn't get there")
	}
	time.Sleep(110 * time.Millisecond) // two game ticks, so the console has its position
	return nil
}

func (p *hands) hold(ctx context.Context, by commander, item string, data int16) bool {
	p.mu.Lock()
	p.held = protocol.ItemInstance{}
	p.mu.Unlock()
	r, err := by.Do(ctx, fmt.Sprintf("/replaceitem entity @s slot.weapon.mainhand 0 %s 1 %d", item, data), 5*time.Second)
	if err != nil || judge(r) == vFailed || judge(r) == vStop {
		return false
	}
	return p.until(ctx, 2*time.Second, func() bool { return p.held.Stack.Count > 0 })
}

// sign writes on one sign. It reports whether the console kept the text.
func (p *hands) sign(ctx context.Context, by commander, j handJob) bool {
	l := lookOf(j.Block)
	nx, nz := 0.0, 1.0 // which way its front looks
	if l.Face >= 0 {
		d := [4][2]float64{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}[l.Face]
		nx, nz = d[0], d[1]
	} else if g := propsOf(j.Block.Props)["ground_sign_direction"]; g != "" {
		a := float64(atoi(g)) * math.Pi / 8
		nx, nz = -math.Sin(a), math.Cos(a)
	}
	cx, cy, cz := float64(j.X)+.5, float64(j.Y)+.5, float64(j.Z)+.5
	at := protocol.BlockPos{j.X, j.Y, j.Z}
	feet := float64(j.Y) - .6
	if l.Face < 0 { // on the ground, not in it
		feet = float64(j.Y)
	}
	done, id := true, uint32(0)
	for n, side := range []struct {
		front bool
		text  string
	}{{true, j.Text}, {false, j.Back}} {
		if side.text == "" {
			continue
		}
		k := 1.6
		if !side.front {
			k = -1.6
		}
		if err := p.stand(ctx, by, cx+nx*k, feet, cz+nz*k, cx, cy, cz); err != nil {
			p.why = whyReach
			p.note("sign at %v: %v", at, err)
			return false
		}
		if n == 0 || id == 0 {
			id = p.number(ctx, by, at, j.Block, "air")
		}
		p.mu.Lock()
		delete(p.opened, at)
		p.mu.Unlock()
		face := map[[2]float64]int32{{0, -1}: 2, {0, 1}: 3, {-1, 0}: 4, {1, 0}: 5}[[2]float64{math.Round(nx), math.Round(nz)}]
		if face == 0 {
			face = 3
		}
		if p.click(at, face, id) != nil {
			return false
		}
		front := side.front
		if !p.until(ctx, 2500*time.Millisecond, func() (ok bool) { front, ok = p.opened[at]; return }) {
			p.why = whyIgnored
			p.note("sign at %v: tapped it as %d, and it didn't open", at, id)
			return false
		}
		time.Sleep(250 * time.Millisecond) // the sign's own record follows
		words := func(s string) map[string]any {
			return map[string]any{"Text": s, "TextOwner": "", "SignTextColor": int32(-16777216), "IgnoreLighting": uint8(0), "HideGlowOutline": uint8(0), "PersistFormatting": uint8(1), "FilteredText": ""}
		}
		kind := "Sign"
		if strings.Contains(j.Block.Name, "hanging") {
			kind = "HangingSign"
		}
		key := map[bool]string{true: "FrontText", false: "BackText"}[side.front]
		// Send back the console's own record of the sign with one side's text changed, as the game does. Without one, make it up.
		p.mu.Lock()
		rec := p.records[at]
		_, own := rec[key].(map[string]any)
		out := map[string]any{"id": kind, "x": j.X, "y": j.Y, "z": j.Z, "IsWaxed": uint8(0), "LockedForEditingBy": p.conn.GameData().EntityUniqueID, "FrontText": words(clip(j.Text)), "BackText": words("")}
		if own {
			out = map[string]any{}
			for k, v := range rec {
				out[k] = v
			}
			s := map[string]any{}
			for k, v := range rec[key].(map[string]any) {
				s[k] = v
			}
			out[key] = s
		}
		had, _ := out[key].(map[string]any)["Text"].(string)
		already := own && strings.TrimSpace(had) == strings.TrimSpace(clip(side.text)) // an earlier try did it, unannounced
		out[key].(map[string]any)["Text"] = clip(side.text)
		delete(p.records, at)
		err := p.conn.WritePacket(&packet.BlockActorData{Position: at, NBTData: out})
		p.mu.Unlock()
		if err != nil {
			return false
		}
		if front != side.front {
			p.note("sign at %v: the console opened its other side", at)
		}
		kept := already || p.until(ctx, 2500*time.Millisecond, func() bool {
			s, _ := p.records[at][key].(map[string]any)
			t, _ := s["Text"].(string)
			return strings.TrimSpace(t) == strings.TrimSpace(clip(side.text))
		})
		if !kept {
			p.mu.Lock()
			rec := p.records[at]
			p.mu.Unlock()
			p.why = whyLost
			p.note("sign at %v: opened and written (from the console's record: %v), then the console sent back %v", at, own, rec)
		}
		done = kept && done
	}
	return done
}

func clip(s string) string {
	if r := []rune(s); len(r) > 200 {
		return string(r[:200])
	}
	return s
}

func atoi(s string) (n int) {
	_, _ = fmt.Sscan(s, &n)
	return
}

// bed swaps a plain bed for a coloured one. If that fails, the plain one goes back.
func (p *hands) bed(ctx context.Context, by commander, j handJob, under State) bool {
	dir := atoi(propsOf(j.Block.Props)["direction"]) // 0 south, 1 west, 2 north, 3 east
	d := [4][2]int32{{0, 1}, {-1, 0}, {0, -1}, {1, 0}}[dir&3]
	hx, hz := j.X+d[0], j.Z+d[1]
	if !p.hold(ctx, by, "bed", int16(j.Color)) {
		return false
	}
	// Stand behind the foot and look along the bed, as a bed points the way the player looks.
	if p.stand(ctx, by, float64(j.X)+.5-float64(d[0]), float64(j.Y), float64(j.Z)+.5-float64(d[1]), float64(hx)+.5+float64(d[0])*9, float64(j.Y)+1.6, float64(hz)+.5+float64(d[1])*9) != nil {
		return false
	}
	do := func(f string, a ...any) result {
		r, _ := by.Do(ctx, fmt.Sprintf(f, a...), 5*time.Second)
		return r
	}
	floor := protocol.BlockPos{j.X, j.Y - 1, j.Z}
	do("/setblock %d %d %d air", hx, j.Y, hz)
	do("/setblock %d %d %d air", j.X, j.Y, j.Z)
	at := protocol.BlockPos{j.X, j.Y, j.Z}
	p.mu.Lock()
	delete(p.records, at)
	p.mu.Unlock()
	id := p.guess(under)
	if !holds(under) {
		swap := "stone"
		if strings.HasSuffix(under.Name, ":stone") {
			swap = "dirt"
		}
		id = p.number(ctx, by, floor, under, swap)
	}
	time.Sleep(110 * time.Millisecond)
	if p.click(floor, 1, id) == nil {
		time.Sleep(200 * time.Millisecond)
		if judge(do(`/testforblock %d %d %d bed ["direction"=%d,"head_piece_bit"=false]`, j.X, j.Y, j.Z, dir)) == vDone && judge(do(`/testforblock %d %d %d bed ["direction"=%d,"head_piece_bit"=true]`, hx, j.Y, hz, dir)) == vDone {
			return true
		}
		p.why = whyIgnored
		p.note("bed at %v: tapped the %s under it as %d, and no bed came", at, under.Name, id)
	}
	do("/setblock %d %d %d bed %s", j.X, j.Y, j.Z, j.Block.Props)
	do("/setblock %d %d %d bed %s", hx, j.Y, hz, strings.Replace(j.Block.Props, `"head_piece_bit"=false`, `"head_piece_bit"=true`, 1))
	return false
}

// door hangs a door by tapping the floor under it. y is its bottom half. Facing sets which way it hangs, as for a player.
func (p *hands) door(ctx context.Context, by *Bot, x, y, z int32, name, props string) bool {
	d := map[string][2]int32{"east": {0, -1}, "south": {1, 0}, "west": {0, 1}, "north": {-1, 0}}[strings.Trim(propsOf(props)["minecraft:cardinal_direction"], `"`)]
	if d == [2]int32{} {
		return false
	}
	at := Box{x, z, x, z, 0}
	if by.live.gather(ctx, by, at, func(int, int) {}) != nil {
		return false
	}
	v, _ := by.live.volume(at)
	under := v.States[v.At(x, y-1, z)]
	if v.At(x, y-1, z) == 0 || !p.hold(ctx, by, name, 0) {
		return false
	}
	if p.stand(ctx, by, float64(x)+.5-float64(d[0]), float64(y), float64(z)+.5-float64(d[1]), float64(x)+.5+float64(d[0])*9, float64(y)+1.6, float64(z)+.5+float64(d[1])*9) != nil {
		return false
	}
	do := func(f string, a ...any) result {
		r, _ := by.Do(ctx, fmt.Sprintf(f, a...), 5*time.Second)
		return r
	}
	do("/setblock %d %d %d air", x, y+1, z)
	do("/setblock %d %d %d air", x, y, z)
	floor := protocol.BlockPos{x, y - 1, z}
	id := p.guess(under)
	if !holds(under) {
		swap := "stone"
		if strings.HasSuffix(under.Name, ":stone") {
			swap = "dirt"
		}
		id = p.number(ctx, by, floor, under, swap)
	}
	time.Sleep(110 * time.Millisecond)
	if p.click(floor, 1, id) != nil {
		return false
	}
	time.Sleep(200 * time.Millisecond)
	if judge(do(`/testforblock %d %d %d %s`, x, y, z, name)) == vDone && judge(do(`/testforblock %d %d %d %s`, x, y+1, z, name)) == vDone {
		return true
	}
	p.note("door at %d %d %d: tapped the %s under it as %d, and no door came", x, y, z, under.Name, id)
	return false
}

// pot plants something in an empty pot.
func (p *hands) pot(ctx context.Context, by commander, j handJob) bool {
	if !p.hold(ctx, by, j.Plant, 0) || p.stand(ctx, by, float64(j.X)+.5, float64(j.Y), float64(j.Z)+1.6, float64(j.X)+.5, float64(j.Y)+.3, float64(j.Z)+.5) != nil {
		return false
	}
	at := protocol.BlockPos{j.X, j.Y, j.Z}
	id := p.number(ctx, by, at, j.Block, "air")
	p.mu.Lock()
	delete(p.records, at)
	p.mu.Unlock()
	if p.click(at, 1, id) != nil {
		return false
	}
	if p.until(ctx, 2*time.Second, func() bool {
		b, _ := p.records[at]["PlantBlock"].(map[string]any)
		n, _ := b["name"].(string)
		return n != "" && n != "minecraft:air"
	}) {
		return true
	}
	p.why = whyIgnored
	p.note("pot at %v: tapped it as %d holding %s, and nothing was planted", at, id, j.Plant)
	return false
}
