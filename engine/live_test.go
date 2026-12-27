package main

import (
	"math/rand"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/df-mc/dragonfly/server/world/chunk"
)

// farmland puts a map file into the simulated console's world, as if the player had built it.
func (h *fakeXbox) farmland(t testing.TB, file string) *Model {
	v, err := LoadMap(file, "x.mcworld", t.TempDir(), Area{}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	for k, s := range v.Sections {
		for i, id := range s.B {
			if id != 0 {
				q := v.States[id]
				h.blocks[[3]int32{k[0]<<4 + int32(i&15), k[1]<<4 + int32(i>>8), k[2]<<4 + int32(i>>4&15)}] = q.Name + q.Props
			}
		}
	}
	h.land = true
	return nil
}

// TestLive reads a world through the builder's connection and compares every block, then tries the teleports.
func TestLive(t *testing.T) {
	f := os.Getenv("FARM")
	if f == "" {
		t.Skip()
	}
	h := startHost(t)
	h.farmland(t, f)
	h.player = [3]float32{150.5, -53, 150.5}
	s := testStudio(t, h)
	l := s.a.land()
	wait := func(what string, ok func() bool) {
		for i := 0; i < 200; i++ {
			if ok() {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("waited too long for ", what)
	}
	quiet := func() bool { st := l.state(); return st["waiting"].(int) == 0 && st["got"].(int) >= 169 }
	t0 := time.Now()
	wait("the land", quiet)
	t.Log("first read took", time.Since(t0), l.state()["got"], "chunks")
	if err := s.a.move("tome", "", 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	wait("the land by the player", quiet)
	check := func(cx, cz int32) {
		n, wrong := 0, 0
		m := l.model(cx, cz, 160, 160)
		w, err := m.win(0, 0, m.W-1, m.D-1)
		if err != nil {
			t.Fatal(err)
		}
		for x := int32(0); x < m.W; x++ {
			for z := int32(0); z < m.D; z++ {
				for y := int32(0); y < 144; y++ {
					q := w.V.States[w.At(x, y, z)]
					a, b := q.Name+q.Props, h.blocks[[3]int32{x + cx&^15, y - 64, z + cz&^15}]
					if q.Name == "minecraft:air" {
						a = ""
					}
					if n++; a != b {
						if wrong++; wrong < 4 {
							t.Logf("%d %d %d reads %q, is %q", x+cx, y-64, z+cz, a, b)
						}
					}
				}
			}
		}
		if t.Logf("%d blocks compared, %d wrong", n, wrong); wrong > 0 {
			t.Error("the land was read wrongly")
		}
	}
	check(80, 80)
	if len(l.odd) > 0 {
		t.Error("unknown numbers:", l.odd)
	}
	// Teleports: onto a block, and never into something solid.
	if err := s.a.move("go", "", 158, -61, 122); err != nil { // tapped the ground under the barn
		t.Fatal(err)
	}
	if err := s.a.move("go", "", -4, -61, -4); err != nil { // the middle of a block west of 0 is at -3.5
		t.Fatal(err)
	}
	if w := h.went[len(h.went)-1]; !strings.HasPrefix(w, "/tp @s -3.5 ") || !strings.HasSuffix(w, " -3.5") {
		t.Error("sent to the wrong place:", w)
	}
	if err := s.a.move("bring", "", 92, -30, 90); err != nil {
		t.Fatal(err)
	}
	t.Log(strings.Join(h.went, "; "))
	wait("the check", func() bool { return l.state()["proof"] != "" })
	if l.state()["proof"] != "right" {
		t.Error("the check says", l.state()["proof"])
	}
	// A change in the game shows up.
	h.mu.Lock()
	h.command("/setblock 150 -40 150 gold_block")
	h.mu.Unlock()
	t.Log(l.report())
}

// TestSections reads land packed by another project's code, and checks our list of block numbers against its hashes.
func TestSections(t *testing.T) {
	reg := world.DefaultBlockRegistry
	reg.Finalize()
	r := rand.New(rand.NewSource(4))
	for _, kinds := range []int{1, 2, 3, 7, 14, 30, 60, 200, 900} {
		c := chunk.New(reg, cube.Range{-64, 319})
		pal := make([]uint32, kinds)
		for i := range pal {
			pal[i] = uint32(r.Intn(20000))
		}
		for i := 0; i < 4096; i++ {
			c.SetBlock(uint8(i>>8), int16(i&15)-64, uint8(i>>4&15), 0, pal[r.Intn(kinds)])
			if kinds == 7 && i%5 == 0 {
				c.SetBlock(uint8(i>>8), int16(i&15)-64, uint8(i>>4&15), 1, 77)
			}
		}
		b := chunk.EncodeSubChunk(c, chunk.NetworkEncoding, 0)
		ls, rest, ok := layers(append(b, 10, 0, 0))
		if !ok || len(rest) != 3 {
			t.Fatal(kinds, "kinds: not understood", ok, len(rest))
		}
		for l, raw := range ls {
			pal, at, _, _ := storage(raw)
			for i := int32(0); i < 4096; i++ {
				if want := c.Block(uint8(i>>8), int16(i&15)-64, uint8(i>>4&15), uint8(l)); pal[at(i)] != want {
					t.Fatalf("%d kinds, layer %d: block %d is %d, not %d", kinds, l, i, pal[at(i)], want)
				}
			}
		}
	}
	same, other := 0, 0
	for i := uint32(0); ; i++ {
		h, ok := reg.RuntimeIDToHash(i)
		if !ok {
			break
		}
		n, p, _ := reg.RuntimeIDToState(i)
		s, ok := theBook().state(h, true)
		if !ok {
			continue // blocks this version changed
		}
		if s.Name == n && s.Props == commandProps(p) {
			same++
		} else {
			other++
		}
	}
	t.Log(same, "hashes agree,", other, "don't")
	if other > 0 || same < 23000 {
		t.Error("the hashes are wrong")
	}
}
