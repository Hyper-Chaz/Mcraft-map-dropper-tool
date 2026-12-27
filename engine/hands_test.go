//go:build dragon

// Run with: go test -modfile=x.mod -tags dragon -run TestHands .
// x.mod is a copy of go.mod with dragonfly at v0.11.7-0.20261223100116-0c07324ab0b8, replaced by a local copy in which
// server/listener.go no longer sets nethernet.ListenConfig.API (it uses an older webrtc than ours).

package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/df-mc/dragonfly/server"
	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/player"
	"github.com/df-mc/dragonfly/server/session"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/go-gl/mathgl/mgl64"
	"github.com/sandertv/gophertunnel/minecraft"
)

// dragon is a whole Minecraft server written by other people, joined over the same kind of connection as a console.
// The helper's clicks are checked against it, as it decides for itself whether a click is within reach, what it hits
// and what it does.
type dragon struct {
	t    *testing.T
	srv  *server.Server
	addr *net.UDPAddr
	mu   sync.Mutex
	who  *world.EntityHandle
	log  []string
}

type dragonDoor struct{ *minecraft.Listener }

func (d dragonDoor) Accept() (session.Conn, error) {
	c, err := d.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return c.(session.Conn), nil
}

func (d dragonDoor) Disconnect(c session.Conn, reason string) error {
	return d.Listener.Disconnect(c.(*minecraft.Conn), reason)
}

func startDragon(t *testing.T) *dragon {
	l, addr := listenLAN(t)
	d := &dragon{t: t, addr: addr}
	d.srv = server.Config{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), AuthDisabled: true, DisableResourceBuilding: true, SaveInterval: -1, RandomTickSpeed: -1,
		Listeners: []func(server.Config) (server.Listener, error){func(server.Config) (server.Listener, error) { return dragonDoor{l}, nil }}}.New()
	d.srv.Listen()
	go func() {
		for p := range d.srv.Accept() {
			p.SetGameMode(world.GameModeCreative)
			d.mu.Lock()
			d.who = p.H()
			d.mu.Unlock()
		}
	}()
	t.Cleanup(func() { _ = d.srv.Close() })
	return d
}

func (d *dragon) tx(f func(tx *world.Tx)) {
	done := make(chan struct{})
	d.srv.World().Do(func(tx *world.Tx) { defer close(done); f(tx) })
	<-done
}

func (d *dragon) player(tx *world.Tx) *player.Player {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.who == nil {
		return nil
	}
	e, _ := d.who.Entity(tx)
	p, _ := e.(*player.Player)
	return p
}

// Do carries out the handful of commands the builder gives while the helper works.
func (d *dragon) Do(_ context.Context, cmd string, _ time.Duration) (r result, err error) {
	d.log = append(d.log, cmd)
	f := strings.Fields(cmd)
	n := func(i int) float64 { v, _ := strconv.ParseFloat(f[i], 64); return v }
	ok := func(b bool, good, bad string) {
		r = result{message: bad}
		if b {
			r = result{ok: true, message: good}
		}
	}
	d.tx(func(tx *world.Tx) {
		p := d.player(tx)
		at := func(i int) cube.Pos { return cube.Pos{int(n(i)), int(n(i + 1)), int(n(i + 2))} }
		switch {
		case f[0] == "/tickingarea" || f[0] == "/gamemode" || f[0] == "/tp" && len(f) == 5:
			ok(true, "commands.tp.success", "")
		case f[0] == "/tp":
			if p == nil {
				ok(false, "", "commands.generic.noTargetMatch")
				return
			}
			to, look := mgl64.Vec3{n(2), n(3), n(4)}, mgl64.Vec3{n(6), n(7), n(8)}
			v := look.Sub(to.Add(mgl64.Vec3{0, 1.62}))
			yaw, pitch := math.Atan2(-v[0], v[2])*180/math.Pi, -math.Atan2(v[1], math.Hypot(v[0], v[2]))*180/math.Pi
			p.Move(mgl64.Vec3{}, yaw-p.Rotation().Yaw(), pitch-p.Rotation().Pitch())
			p.Teleport(to)
			ok(true, "commands.tp.success", "")
		case f[0] == "/clear":
			_, off := p.HeldItems()
			p.SetHeldItems(item.Stack{}, off)
			ok(true, "commands.clear.success", "")
		case f[0] == "/replaceitem" && f[1] == "entity":
			i, found := world.ItemByName("minecraft:"+f[5], int16(n(7)))
			if p == nil || !found {
				ok(false, "", "commands.replaceitem.failed")
				return
			}
			_, off := p.HeldItems()
			p.SetHeldItems(item.NewStack(i, 1), off)
			ok(true, "commands.replaceitem.success", "")
		case f[0] == "/setblock" && f[4] == "air":
			tx.SetBlock(at(1), nil, nil)
			ok(true, "commands.setblock.success", "")
		case (f[0] == "/setblock" || f[0] == "/testforblock") && f[4] == "bed":
			q := propsOf(f[5])
			dir := []cube.Direction{cube.South, cube.West, cube.North, cube.East}[atoi(q["direction"])]
			if f[0] == "/setblock" {
				tx.SetBlock(at(1), block.Bed{Colour: item.ColourRed(), Facing: dir, Head: q["head_piece_bit"] == "true"}, nil)
				ok(true, "commands.setblock.success", "")
				return
			}
			b, isBed := tx.Block(at(1)).(block.Bed)
			ok(isBed && b.Facing == dir && b.Head == (q["head_piece_bit"] == "true"), "commands.testforblock.success", "commands.testforblock.failed.tile")
		default:
			d.t.Error("a command this stand-in doesn't know:", cmd)
		}
	})
	return
}

// TestHands has the helper write signs and lay coloured beds on a real server, in every direction it might meet.
func TestHands(t *testing.T) {
	d := startDragon(t)
	f, err := newFinder(d.addr)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100 && len(f.Hosts()) == 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	var jobs []handJob
	base := int32(0)
	d.tx(func(tx *world.Tx) { base = int32(tx.HighestBlock(0, 0)) + 1 })
	put := func(x, z int32, b world.Block) handJob {
		d.tx(func(tx *world.Tx) { tx.SetBlock(cube.Pos{int(x), int(base), int(z)}, b, nil) })
		n, p := b.EncodeBlock()
		return handJob{Extra{X: x, Y: base, Z: z}, State{Name: n, Props: commandProps(p)}}
	}
	for i := 0; i < 4; i++ { // on walls
		c := []cube.Direction{cube.North, cube.East, cube.South, cube.West}[i]
		x := int32(4 + i*6)
		j := put(x, 5, block.Sign{Wood: block.OakWood(), Attach: block.WallAttachment(c)})
		b := cube.Pos{int(x), int(base), 5}.Side(c.Opposite().Face())
		d.tx(func(tx *world.Tx) { tx.SetBlock(b, block.Stone{}, nil) })
		j.Kind, j.Text = "sign", fmt.Sprintf("Wall %d\nThe Red Lion\nEst. 1650", i)
		jobs = append(jobs, j)
	}
	for i := 0; i < 16; i++ { // standing, at all sixteen angles, some written on both sides
		j := put(int32(4+i*4), 14, block.Sign{Wood: block.OakWood(), Attach: block.StandingAttachment(cube.Orientation(i))})
		j.Kind, j.Text = "sign", fmt.Sprintf("Post %d", i)
		if i%3 == 0 {
			j.Back = fmt.Sprintf("Back of %d", i)
		}
		jobs = append(jobs, j)
	}
	dirs := []cube.Direction{cube.South, cube.West, cube.North, cube.East}
	for i := 0; i < 16; i++ {
		c := dirs[i%4]
		x := int32(4 + i*5)
		j := put(x, 24, block.Bed{Colour: item.ColourRed(), Facing: c})
		h := cube.Pos{int(x), int(base), 24}.Side(c.Face())
		d.tx(func(tx *world.Tx) { tx.SetBlock(h, block.Bed{Colour: item.ColourRed(), Facing: c, Head: true}, nil) })
		j.Kind, j.Color = "bed", uint8(i)
		jobs = append(jobs, j)
	}
	hs := f.Hosts()
	if len(hs) == 0 {
		t.Fatal("no host")
	}
	bot, err := join(context.Background(), f, hs[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	defer bot.Close()
	time.Sleep(time.Second)
	t0 := time.Now()
	r, err := finishing(context.Background(), d, nil, jobs, func(x, y, z int32) State { return State{Name: "minecraft:grass_block"} }, func() *hands { return useHands(bot) }, func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%v, in %.1f s: %s", *r, time.Since(t0).Seconds(), r.words())
	d.tx(func(tx *world.Tx) {
		for _, j := range jobs {
			b := tx.Block(cube.Pos{int(j.X), int(j.Y), int(j.Z)})
			switch j.Kind {
			case "sign":
				s, ok := b.(block.Sign)
				if !ok || s.Front.Text != j.Text || s.Back.Text != j.Back {
					t.Errorf("sign at %d,%d says %q and %q, not %q and %q", j.X, j.Z, s.Front.Text, s.Back.Text, j.Text, j.Back)
				}
			case "bed":
				c := dirs[atoi(propsOf(j.Block.Props)["direction"])]
				x, ok := b.(block.Bed)
				y, ok2 := tx.Block(cube.Pos{int(j.X), int(j.Y), int(j.Z)}.Side(c.Face())).(block.Bed)
				if !ok || !ok2 || x.Colour.Uint8() != j.Color || y.Colour.Uint8() != j.Color || x.Facing != c || !y.Head || x.Head {
					t.Errorf("bed at %d,%d is %+v and %+v, not colour %d facing %v", j.X, j.Z, x, y, j.Color, c)
				}
			}
		}
	})
}
