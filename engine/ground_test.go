package main

import (
	"strings"
	"testing"
)

// snowKingdom lays the ground of Bedrock's Snowy Kingdom: 60 blocks higher than Classic Flat, with patches of snow.
func (h *fakeXbox) snowKingdom(n int32) {
	for x := -n; x <= n; x++ {
		for z := -n; z <= n; z++ {
			for y := int32(-64); y <= -1; y++ {
				b := "minecraft:stone"
				switch {
				case y == -64:
					b = `minecraft:bedrock["infiniburn_bit"=false]`
				case y == -1:
					b = "minecraft:grass_block"
				case y >= -4:
					b = "minecraft:dirt"
				}
				h.blocks[[3]int32{x, y, z}] = b
			}
			if (x*x+z*7)%5 != 0 {
				h.blocks[[3]int32{x, 0, z}] = `minecraft:snow_layer["covered_bit"=false,"height"=0]`
			}
		}
	}
}

func (h *fakeXbox) copyBlocks() map[[3]int32]string {
	m := map[[3]int32]string{}
	for k, v := range h.blocks {
		m[k] = v
	}
	return m
}

// TestGround builds in a Snowy Kingdom. The map has to sit on its grass, not where a Classic Flat world's would be.
func TestGround(t *testing.T) {
	h := startHost(t)
	h.snowKingdom(60)
	before := h.copyBlocks()
	s := testStudio(t, h)
	it := s.put(t, Source{Kind: "preset", ID: "cottage"}, 0, 0, 0)
	_ = s.build(false, false)
	if e := s.wait(t); e != "" || len(s.ask) > 0 || s.sunk != nil {
		t.Fatal(e, s.ask, s.sunk)
	}
	if w := s.world(); w.Ground != -1 || w.Kind != "grass" || it.Built.Y != -1 {
		t.Fatal(w.Ground, w.Kind, it.Built.Y)
	}
	s.compare(t, h, before)
}

// TestSunk repeats what 0.6.1 did in a Snowy Kingdom: built a map 60 blocks down, with the hole's sides standing round it. Starting
// again in the same world asks first, then fills the hole and builds on the grass.
func TestSunk(t *testing.T) {
	h := startHost(t)
	h.snowKingdom(90)
	before := h.copyBlocks()
	s := testStudio(t, h)
	s.put(t, Source{Kind: "preset", ID: "castle"}, 0, 0, 0) // tall enough to open the ground up to the sky, or nearly
	s.world().Fixed = true                                  // how 0.6.1 did it
	_ = s.build(true, false)
	if e := s.wait(t); e != "" {
		t.Fatal(e)
	}
	if len(h.blocks) >= len(before) {
		t.Fatal("this should have left a hole")
	}
	s.world().Fixed = false
	s.world().restart(false)
	n := h.copyBlocks()
	_ = s.build(false, false)
	if e := s.wait(t); e != "" || s.sunk == nil || s.sunk.From != -61 || s.sunk.To != -1 || len(n) != len(h.blocks) {
		t.Fatal("it should have asked and built nothing:", e, s.sunk)
	}
	_ = s.buildAs(answers{Level: true})
	if e := s.wait(t); e != "" || s.sunk != nil || len(s.ask) > 0 {
		t.Fatal(e, s.sunk, s.ask)
	}
	s.compare(t, h, before)
	// The hole is gone: under the build it's the world's own stone again.
	it := s.world().Items[0]
	for x := it.X; x < it.X+it.W; x++ {
		for z := it.Z; z < it.Z+it.D; z++ {
			for y := int32(-64); y < -4; y++ {
				if k := [3]int32{x, y, z}; h.blocks[k] != before[k] {
					t.Fatalf("at %v there's %q, not %q", k, h.blocks[k], before[k])
				}
			}
		}
	}
	if s.world().Dug != nil {
		t.Error("the hole is still on the list")
	}
}

// TestUneven checks that natural ground is never dug up by mistake.
func TestUneven(t *testing.T) {
	h := startHost(t)
	for x := int32(-60); x <= 60; x++ {
		for z := int32(-60); z <= 60; z++ {
			for y := int32(-64); y <= 60+(x+z*2)/12; y++ {
				h.blocks[[3]int32{x, y, z}] = "minecraft:stone"
			}
		}
	}
	n := len(h.blocks)
	s := testStudio(t, h)
	s.put(t, Source{Kind: "preset", ID: "cottage"}, 0, 0, 0)
	_ = s.build(true, false)
	if e := s.wait(t); !strings.Contains(e, "can't see the ground") || len(h.blocks) != n || s.world().Flat { // this console doesn't show the land
		t.Fatal(e, len(h.blocks)-n)
	}
}

// TestGuess checks that working out a map's ground again gives what importing it did.
func TestGuess(t *testing.T) {
	m, _ := makeSource(Source{Kind: "biome", ID: "plains", W: 96, D: 96})
	if g, err := m.guessGround(); err != nil || g != m.Ground {
		t.Error(g, m.Ground, err)
	}
}
