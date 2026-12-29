package main

import (
	"strings"
	"testing"
)

// TestHillsSeat builds in an ordinary world with nothing set by hand: MapDrop sees that it isn't flat, finds the ground
// under each build by itself, and puts everything back.
func TestHillsSeat(t *testing.T) {
	h := startHost(t)
	h.hills(t, 125)
	before := h.copyBlocks()
	top := func(x, z int32) int32 {
		for y := int32(140); ; y-- {
			if b := h.blocks[[3]int32{x, y, z}]; b != "" && (kindOf(State{Name: strings.SplitN(b, "[", 2)[0]}) == kLand || strings.Contains(b, "water")) {
				return y
			}
		}
	}
	s := testStudio(t, h)
	w := s.world()
	if !w.Flat {
		t.Fatal("a new map should start out flat")
	}
	near := func(it *Item) {
		t.Helper()
		if it.At == nil {
			t.Fatal(it.Name, "has no height")
		}
		var n, off int32
		for x := it.X; x < it.X+it.W; x += 2 {
			for z := it.Z; z < it.Z+it.D; z += 2 {
				d := top(x, z) - *it.At
				n++
				off += max(d, -d)
			}
		}
		if off > n*4 {
			t.Errorf("%s sits at Y %d, which is %d from the ground on average", it.Name, *it.At, off/n)
		}
		t.Logf("%s sits at Y %d on %+v", it.Name, *it.At, it.Site)
	}
	it := s.put(t, Source{Kind: "preset", ID: "cottage"}, -15, -15, 0)
	it.Fit = 1
	s.do(t, false)
	if w.Flat {
		t.Fatal("it still takes this for a flat world")
	}
	if st := s.status(w, it); st != "built" {
		t.Fatal(st)
	}
	h.blocks, before = before, h.blocks // measured against the land as it was
	near(it)
	h.blocks, before = before, h.blocks
	h.sound(t, s, it, 3, before)
	was, old := *it.At, *it
	// Somewhere else, at a height of its own, and back again.
	it.X, it.Z = 34, -52
	it.unseat()
	s.do(t, false)
	if s.status(w, it) != "built" || it.At == nil {
		t.Fatal("it didn't move:", s.status(w, it), it.At, it.Built, s.snap(w, it), s.slope, s.ask, s.wary)
	}
	it.X, it.Z = old.X, old.Z
	it.unseat()
	s.do(t, false)
	if d := *it.At - was; d > 1 || d < -1 {
		t.Errorf("back in its old place it sits at %d, not %d", *it.At, was)
	}
	castle := s.put(t, Source{Kind: "preset", ID: "castle"}, 20, 30, 0)
	castle.Fit = 1
	s.do(t, false)
	if *castle.At == 0 || s.status(w, castle) != "built" || s.status(w, it) != "built" {
		t.Error("the castle isn't up")
	}
	s.away(castle.ID)
	s.away(it.ID)
	s.do(t, false)
	h.matches(t, "the hills", before)
}

// TestSteep puts a build on a cliff, and expects to be asked, and offered somewhere better.
func TestSteep(t *testing.T) {
	h := startHost(t)
	for x := int32(-110); x <= 110; x++ {
		for z := int32(-110); z <= 110; z++ {
			y := int32(64) + (x+z)&1
			if x > 0 {
				y += 30
			}
			for k := y - 6; k < y; k++ {
				h.blocks[[3]int32{x, k, z}] = "minecraft:stone"
			}
			h.blocks[[3]int32{x, y, z}] = "minecraft:grass_block"
		}
	}
	h.land, h.tall = true, 14
	n := len(h.blocks)
	s := testStudio(t, h)
	w := s.world()
	it := s.put(t, Source{Kind: "preset", ID: "cottage"}, -8, -8, 0)
	it.Fit = 1
	_ = s.build(false, false)
	if e := s.wait(t); e != "" {
		t.Fatal(e)
	}
	q := s.slope
	if q == nil || q.ID != it.ID || q.High-q.Low < 25 || !q.Near {
		t.Fatalf("it should have asked: %+v, and the site is %+v", q, it.Site)
	}
	if len(h.blocks) != n {
		t.Error("something was built before the answer")
	}
	if err := s.settleSteep(w, it.ID, true, q.X, q.Z); err != nil {
		t.Fatal(err)
	}
	s.do(t, false)
	if s.status(w, it) != "built" || it.Site == nil || it.Site.tall() > 3 {
		t.Errorf("the better spot is %+v", it.Site)
	}
	// and on the cliff itself, if that's what's wanted
	it.X, it.Z = -8, -8
	it.unseat()
	_ = s.build(false, false)
	s.wait(t)
	if s.slope == nil {
		t.Fatalf("it did not ask again: %+v at %v, status %s, ask %v wary %v err %q", it.Site, *it.At, s.status(w, it), s.ask, s.wary, s.a.err)
	}
	_ = s.settleSteep(w, it.ID, false, 0, 0)
	s.do(t, false)
	if s.status(w, it) != "built" {
		t.Error("it isn't up on the cliff")
	}
}
