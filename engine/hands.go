package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/df-mc/dragonfly/server/world"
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
}

// useHands lets the builder do things by hand until Close is called.
func useHands(b *Bot) *hands {
	b.mu.Lock()
	at := b.pos
	b.mu.Unlock()
	p := &hands{conn: b.conn, bot: b, pos: at, opened: map[protocol.BlockPos]bool{}, records: map[protocol.BlockPos]map[string]any{}}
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

// click uses whatever is held on a face of a block. st is the block being clicked.
func (p *hands) click(at protocol.BlockPos, face int32, st State) error {
	id := uint32(0)
	if rid, ok := stateRID(st); ok {
		id = rid
		if p.conn.GameData().UseBlockNetworkIDHashes {
			if h, ok := world.DefaultBlockRegistry.RuntimeIDToHash(rid); ok {
				id = h
			}
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.conn.WritePacket(&packet.InventoryTransaction{TransactionData: &protocol.UseItemTransactionData{
		ActionType: protocol.UseItemActionClickBlock, TriggerType: protocol.TriggerTypePlayerInput, BlockPosition: at, BlockFace: face,
		HeldItem: p.held, Position: p.pos, ClickedPosition: mgl32.Vec3{.5, .5, .5}, BlockRuntimeID: id, ClientPrediction: protocol.ClientPredictionSuccess,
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
	done := true
	for _, side := range []struct {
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
		if p.stand(ctx, by, cx+nx*k, float64(j.Y)-.6, cz+nz*k, cx, cy, cz) != nil {
			return false
		}
		p.mu.Lock()
		delete(p.opened, at)
		delete(p.records, at)
		p.mu.Unlock()
		face := map[[2]float64]int32{{0, -1}: 2, {0, 1}: 3, {-1, 0}: 4, {1, 0}: 5}[[2]float64{math.Round(nx), math.Round(nz)}]
		if face == 0 {
			face = 3
		}
		if p.click(at, face, j.Block) != nil {
			return false
		}
		if !p.until(ctx, 2500*time.Millisecond, func() bool { _, ok := p.opened[at]; return ok }) {
			return false
		}
		words := func(s string) map[string]any {
			return map[string]any{"Text": s, "TextOwner": "", "SignTextColor": int32(-16777216), "IgnoreLighting": uint8(0), "HideGlowOutline": uint8(0), "PersistFormatting": uint8(1)}
		}
		id := "Sign"
		if strings.Contains(j.Block.Name, "hanging") {
			id = "HangingSign"
		}
		front, back := j.Text, ""
		if !side.front {
			back = j.Back
		}
		p.mu.Lock()
		err := p.conn.WritePacket(&packet.BlockActorData{Position: at, NBTData: map[string]any{"id": id, "x": j.X, "y": j.Y, "z": j.Z, "isMovable": uint8(1), "IsWaxed": uint8(0), "LockedForEditingBy": p.conn.GameData().EntityUniqueID, "FrontText": words(clip(front)), "BackText": words(clip(back))}})
		p.mu.Unlock()
		if err != nil {
			return false
		}
		key := map[bool]string{true: "FrontText", false: "BackText"}[side.front]
		done = p.until(ctx, 2500*time.Millisecond, func() bool {
			s, _ := p.records[at][key].(map[string]any)
			t, _ := s["Text"].(string)
			return strings.TrimSpace(t) == strings.TrimSpace(clip(side.text))
		}) && done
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
	do("/setblock %d %d %d air", hx, j.Y, hz)
	do("/setblock %d %d %d air", j.X, j.Y, j.Z)
	at := protocol.BlockPos{j.X, j.Y, j.Z}
	p.mu.Lock()
	delete(p.records, at)
	p.mu.Unlock()
	time.Sleep(110 * time.Millisecond)
	if p.click(protocol.BlockPos{j.X, j.Y - 1, j.Z}, 1, under) == nil {
		time.Sleep(200 * time.Millisecond)
		if judge(do(`/testforblock %d %d %d bed ["direction"=%d,"head_piece_bit"=false]`, j.X, j.Y, j.Z, dir)) == vDone && judge(do(`/testforblock %d %d %d bed ["direction"=%d,"head_piece_bit"=true]`, hx, j.Y, hz, dir)) == vDone {
			return true
		}
	}
	do("/setblock %d %d %d bed %s", j.X, j.Y, j.Z, j.Block.Props)
	do("/setblock %d %d %d bed %s", hx, j.Y, hz, strings.Replace(j.Block.Props, `"head_piece_bit"=false`, `"head_piece_bit"=true`, 1))
	return false
}

// pot plants something in an empty pot.
func (p *hands) pot(ctx context.Context, by commander, j handJob) bool {
	if !p.hold(ctx, by, j.Plant, 0) || p.stand(ctx, by, float64(j.X)+.5, float64(j.Y), float64(j.Z)+1.6, float64(j.X)+.5, float64(j.Y)+.3, float64(j.Z)+.5) != nil {
		return false
	}
	at := protocol.BlockPos{j.X, j.Y, j.Z}
	p.mu.Lock()
	delete(p.records, at)
	p.mu.Unlock()
	if p.click(at, 1, j.Block) != nil {
		return false
	}
	return p.until(ctx, 2*time.Second, func() bool {
		b, _ := p.records[at]["PlantBlock"].(map[string]any)
		n, _ := b["name"].(string)
		return n != "" && n != "minecraft:air"
	})
}
