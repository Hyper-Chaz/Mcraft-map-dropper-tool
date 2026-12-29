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
	lift    bool // start flying with the next report, so as not to drop out of reach
	held    protocol.ItemInstance
	opened  map[protocol.BlockPos]bool           // signs the console opened for writing, and whether it was the front
	records map[protocol.BlockPos]map[string]any // what the console last said a block holds
	ids     map[protocol.BlockPos]uint32         // the number the console last gave for the block in a place
	known   map[State]uint32                     // the console's own number for a block, once it's been seen
	why     string                               // how the last thing that failed went wrong
	plants  int                                  // signs that only took their text once Brickie put them up himself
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
	b.wake()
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
	if p.lift {
		in.InputData.Set(packet.InputFlagStartFlying)
		p.lift = false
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
	if p.bot != nil && !p.bot.flying() {
		p.mu.Lock()
		p.lift = true
		p.mu.Unlock()
	}
	time.Sleep(110 * time.Millisecond) // two game ticks, so the console has its position
	return nil
}

// spot finds where to stand to reach the front (or back) of a sign: in clear air if there is some, close by if not.
func (p *hands) spot(ctx context.Context, j handJob, nx, nz float64) (x, y, z float64) {
	cx, cz := float64(j.X)+.5, float64(j.Z)+.5
	low := float64(j.Y)
	if lookOf(j.Block).Face >= 0 {
		low -= .6
	}
	x, y, z = cx+nx*1.6, low, cz+nz*1.6
	b := Box{j.X - 3, j.Z - 3, j.X + 3, j.Z + 3, 0}
	if p.bot == nil || p.bot.live == nil || p.bot.live.gather(ctx, p.bot, b, func(int, int) {}) != nil {
		return
	}
	v, _ := p.bot.live.volume(b)
	clear := func(x, y, z float64) bool { // room for someone 0.6 wide and 1.8 tall
		for bx := math.Floor(x - .3); bx <= math.Floor(x+.3); bx++ {
			for bz := math.Floor(z - .3); bz <= math.Floor(z+.3); bz++ {
				for by := math.Floor(y); by <= math.Floor(y+1.8); by++ {
					if i := v.At(int32(bx), int32(by), int32(bz)); i != 0 && !openAir(v.States[i].Name) {
						return false
					}
				}
			}
		}
		return true
	}
	for _, up := range []float64{0, -1, -.6, 1} {
		for _, k := range []float64{1.6, 1.3, 2.2, 1, .85} {
			if a, b, c := cx+nx*k, float64(j.Y)+up, cz+nz*k; clear(a, b, c) {
				return a, b, c
			}
		}
	}
	return
}

// openAir says whether someone can stand in a block.
func openAir(n string) bool {
	n = strings.TrimPrefix(n, "minecraft:")
	return n == "" || n == "air" || n == "short_grass" || n == "fern" || n == "light_block" || strings.HasPrefix(n, "light_block_") || strings.HasSuffix(n, "_sign") || strings.HasSuffix(n, "torch") || strings.HasSuffix(n, "carpet") || strings.HasSuffix(n, "button") || strings.HasSuffix(n, "rail") || n == "redstone_wire"
}

// strayed says whether the builder has been moved from where he was put, by falling for instance.
func (p *hands) strayed(x, y, z float64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return math.Hypot(float64(p.pos[0])-x, float64(p.pos[2])-z) > .8 || math.Abs(float64(p.pos[1])-1.62-y) > .8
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

// sign writes on one sign. It reports whether the console kept the text. First Brickie taps the sign that's there, as a
// player does to edit it. If that doesn't work he takes it down and puts it up again himself, as the game opens a sign for
// whoever placed it.
func (p *hands) sign(ctx context.Context, by commander, j handJob) bool {
	nx, nz := signFront(j.Block)
	cx, cy, cz := float64(j.X)+.5, float64(j.Y)+.5, float64(j.Z)+.5
	at := protocol.BlockPos{j.X, j.Y, j.Z}
	done, id := true, uint32(0)
	for _, side := range []struct {
		front bool
		text  string
	}{{true, j.Text}, {false, j.Back}} {
		if side.text == "" {
			continue
		}
		dx, dz := nx, nz
		if !side.front {
			dx, dz = -nx, -nz
		}
		sx, sy, sz := p.spot(ctx, j, dx, dz)
		if err := p.stand(ctx, by, sx, sy, sz, cx, cy, cz); err != nil {
			p.why = whyReach
			p.note("sign at %v: %v", at, err)
			return false
		}
		face := int32(3) // the side of the sign that looks at him
		switch {
		case math.Abs(dx) > math.Abs(dz) && dx < 0:
			face = 4
		case math.Abs(dx) > math.Abs(dz):
			face = 5
		case dz < 0:
			face = 2
		}
		tap := func() bool { // opens the sign that's there
			if id == 0 {
				id = p.number(ctx, by, at, j.Block, "air")
			}
			if p.strayed(sx, sy, sz) && p.stand(ctx, by, sx, sy, sz, cx, cy, cz) != nil {
				p.why = whyReach
				return false
			}
			p.forgetSign(at)
			if p.click(at, face, id) != nil {
				return false
			}
			if !p.wasOpened(ctx, at) {
				p.why = whyIgnored
				p.mu.Lock()
				me := p.pos
				p.mu.Unlock()
				p.note("sign at %v: tapped it as %d from %.1f %.1f %.1f, and it didn't open", at, id, me[0], me[1]-1.62, me[2])
				return false
			}
			return true
		}
		ok := false
		if !side.front || p.plants < 2 { // once putting signs up is what works here, it goes first
			ok = tap() && p.write(ctx, by, j, side.front, side.text)
		}
		if !ok && side.front && ctx.Err() == nil && p.ctx.Err() == nil {
			if p.plant(ctx, by, j) && p.write(ctx, by, j, true, side.text) {
				ok = true
				p.plants++
			}
		}
		done = ok && done
	}
	return done
}

// signFront is the way a sign's front looks.
func signFront(st State) (nx, nz float64) {
	if l := lookOf(st); l.Face >= 0 {
		d := [4][2]float64{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}[l.Face]
		return d[0], d[1]
	} else if g := propsOf(st.Props)["ground_sign_direction"]; g != "" {
		a := float64(atoi(g)) * math.Pi / 8
		return -math.Sin(a), math.Cos(a)
	}
	return 0, 1
}

func (p *hands) forgetSign(at protocol.BlockPos) {
	p.mu.Lock()
	delete(p.opened, at)
	p.mu.Unlock()
}

func (p *hands) wasOpened(ctx context.Context, at protocol.BlockPos) bool {
	return p.until(ctx, 2500*time.Millisecond, func() (ok bool) { _, ok = p.opened[at]; return })
}

// write puts text on one side of a sign the console has opened, and checks that it stayed.
func (p *hands) write(ctx context.Context, by commander, j handJob, front bool, text string) bool {
	at := protocol.BlockPos{j.X, j.Y, j.Z}
	time.Sleep(250 * time.Millisecond) // the sign's own record follows
	words := func(s string) map[string]any {
		return map[string]any{"Text": s, "TextOwner": "", "SignTextColor": int32(-16777216), "IgnoreLighting": uint8(0), "HideGlowOutline": uint8(0), "PersistFormatting": uint8(1), "FilteredText": ""}
	}
	kind := "Sign"
	if strings.Contains(j.Block.Name, "hanging") {
		kind = "HangingSign"
	}
	key := map[bool]string{true: "FrontText", false: "BackText"}[front]
	// Send back the console's own record of the sign with one side's text changed, as the game does. Without one, make it up.
	p.mu.Lock()
	rec, shown := p.records[at], p.opened[at]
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
	already := own && strings.TrimSpace(had) == strings.TrimSpace(clip(text)) // an earlier try did it, unannounced
	out[key].(map[string]any)["Text"] = clip(text)
	delete(p.records, at)
	err := p.conn.WritePacket(&packet.BlockActorData{Position: at, NBTData: out})
	p.mu.Unlock()
	if err != nil {
		return false
	}
	if front != shown {
		p.note("sign at %v: the console opened its other side", at)
	}
	if already || p.until(ctx, 1200*time.Millisecond, func() bool {
		s, _ := p.records[at][key].(map[string]any)
		t, _ := s["Text"].(string)
		return strings.TrimSpace(t) == strings.TrimSpace(clip(text))
	}) {
		return true
	}
	// Not every console tells whoever wrote it, so look at the sign itself.
	got, known := p.reads(ctx, at, front)
	if known && strings.TrimSpace(got) == strings.TrimSpace(clip(text)) {
		return true
	}
	p.mu.Lock()
	rec = p.records[at]
	p.mu.Unlock()
	p.why = whyLost
	p.note("sign at %v: opened and written (from the console's record: %v), then the console sent back %v, and the sign itself says %q (seen: %v)", at, own, rec, got, known)
	return false
}

// reads looks up what a sign in the world says.
func (p *hands) reads(ctx context.Context, at protocol.BlockPos, front bool) (string, bool) {
	if p.bot == nil || p.bot.live == nil {
		return "", false
	}
	b := Box{at[0], at[2], at[0], at[2], 0}
	if p.bot.live.gather(ctx, p.bot, b, func(int, int) {}) != nil {
		return "", false
	}
	_, l := p.bot.live.volume(b)
	for _, e := range l {
		if e.Kind == "sign" && e.X == at[0] && e.Y == at[1] && e.Z == at[2] {
			if front {
				return e.Text, true
			}
			return e.Back, true
		}
	}
	return "", true
}

// signItem is the item that puts up a sign block. Hanging signs have several ways to hang, so they're left out.
func signItem(st State) string {
	n := strings.TrimPrefix(st.Name, "minecraft:")
	if strings.Contains(n, "hanging") {
		return ""
	}
	for _, end := range []string{"standing_sign", "wall_sign"} {
		if w, ok := strings.CutSuffix(n, end); ok {
			switch w {
			case "":
				return "oak_sign"
			case "darkoak_":
				return "dark_oak_sign"
			}
			return w + "sign"
		}
	}
	return ""
}

// plant takes a sign down and puts the same one up by hand, so that the console opens it for writing. If it doesn't come
// out the same, the first one goes back.
func (p *hands) plant(ctx context.Context, by commander, j handJob) bool {
	item := signItem(j.Block)
	if item == "" || p.bot == nil || p.bot.live == nil {
		return false
	}
	nx, nz := signFront(j.Block)
	at := protocol.BlockPos{j.X, j.Y, j.Z}
	base, face := protocol.BlockPos{j.X, j.Y - 1, j.Z}, int32(1)
	if lookOf(j.Block).Face >= 0 {
		base = protocol.BlockPos{j.X - int32(nx), j.Y, j.Z - int32(nz)}
		face = map[[2]int32]int32{{0, -1}: 2, {0, 1}: 3, {-1, 0}: 4, {1, 0}: 5}[[2]int32{int32(nx), int32(nz)}]
	}
	b := Box{base[0], base[2], base[0], base[2], 0}
	if p.bot.live.gather(ctx, p.bot, b, func(int, int) {}) != nil {
		return false
	}
	v, _ := p.bot.live.volume(b)
	under := v.States[v.At(base[0], base[1], base[2])]
	if v.At(base[0], base[1], base[2]) == 0 || !p.hold(ctx, by, item, 0) {
		return false
	}
	defer p.empty(ctx, by)
	back := func() {
		for try := 0; try < 8; try++ {
			if r, err := by.Do(ctx, setblock(at, j.Block), 5*time.Second); err != nil || judge(r) == vDone {
				return
			}
			time.Sleep(150 * time.Millisecond)
		}
	}
	for try := 0; try < 2; try++ {
		id := p.guess(under)
		if try > 0 { // ask the console what it calls the block behind the sign
			if holds(under) {
				break
			}
			swap := "stone"
			if strings.HasSuffix(under.Name, ":stone") {
				swap = "dirt"
			}
			if n := p.number(ctx, by, base, under, swap); n == id {
				break
			} else {
				id = n
			}
		}
		if _, err := by.Do(ctx, setblock(at, State{Name: "air"}), 5*time.Second); err != nil {
			back()
			return false
		}
		time.Sleep(110 * time.Millisecond)
		p.mu.Lock()
		delete(p.opened, at)
		delete(p.records, at)
		p.mu.Unlock()
		if p.click(base, face, id) == nil && p.wasOpened(ctx, at) {
			r, err := by.Do(ctx, strings.Replace(setblock(at, j.Block), "/setblock", "/testforblock", 1), 5*time.Second)
			if err == nil && judge(r) == vDone {
				return true
			}
			p.note("sign at %v: put up by hand, but it came out differently: %s", at, r.message)
			back()
			return false
		}
		p.note("sign at %v: tapped the %s behind or under it as %d with a %s, and no sign opened", at, under.Name, id, item)
	}
	back()
	return false
}

// empty puts away whatever the builder is holding.
func (p *hands) empty(ctx context.Context, by commander) {
	_, _ = by.Do(ctx, "/clear @s", 5*time.Second)
	p.until(ctx, time.Second, func() bool { return p.held.Stack.Count == 0 })
	p.mu.Lock()
	p.held = protocol.ItemInstance{}
	p.mu.Unlock()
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
