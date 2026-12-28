package main

import (
	"strings"
	"testing"
)

// TestClash puts builds in each other's way, and checks that nothing is ruined without asking.
func TestClash(t *testing.T) {
	h := startHost(t)
	h.flatten(150)
	h.land = true
	before := h.copyBlocks()
	s := testStudio(t, h)
	castle := s.put(t, Source{Kind: "preset", ID: "castle"}, -40, -40, 0)
	castle.Fit = 1
	if q := s.answer(t, answers{}); q != "" || s.clashed != nil {
		t.Fatal(q, s.clashed)
	}
	stood := h.copyBlocks()
	hut := s.put(t, Source{Kind: "preset", ID: "cottage"}, castle.X+castle.W-6, -20, 0)
	hut.Fit = 1
	s.answer(t, answers{})
	c := s.clashed
	if c == nil || c.ID != hut.ID || c.With != castle.ID || c.Loses != castle.Name || c.N < 10 || !c.Clear {
		t.Fatalf("it should have asked: %+v", c)
	}
	t.Logf("%s would take out %d blocks of %s. Clear at %d %d, instead of %d %d", c.Name, c.N, c.Other, c.X, c.Z, hut.X, hut.Z)
	h.matches(t, "nothing touched before an answer", stood)
	if err := s.settleClash(s.world(), c.ID, c.With, true); err != nil {
		t.Fatal(err)
	}
	if hut.box().hits(castle.box()) {
		t.Fatal("it's still in the way")
	}
	if q := s.answer(t, answers{}); q != "" || s.clashed != nil {
		t.Fatal(q, s.clashed)
	}
	h.mu.Lock()
	gone := 0
	b := castle.box()
	for k, v := range stood {
		if b.has(k[0], k[2]) && h.blocks[k] != v {
			gone++
		}
	}
	h.mu.Unlock()
	if gone > 0 {
		t.Error("the castle lost", gone, "blocks")
	}
	// On purpose this time, and it isn't asked twice.
	well := s.put(t, Source{Kind: "preset", ID: "well"}, castle.X+3, castle.Z+3, 0)
	well.Fit = 1
	s.answer(t, answers{})
	if s.clashed == nil {
		t.Fatal("a well through a castle's wall should be asked about")
	}
	if err := s.settleClash(s.world(), s.clashed.ID, s.clashed.With, false); err != nil {
		t.Fatal(err)
	}
	if q := s.answer(t, answers{}); q != "" || s.clashed != nil {
		t.Fatal(q, s.clashed)
	}
	s.undo(t)
	for _, it := range append([]*Item{}, s.world().Items...) {
		s.away(it.ID)
	}
	if q := s.answer(t, answers{}); q != "" {
		t.Fatal(q)
	}
	h.matches(t, "all taken out", before)
}

// TestClashMeadow sets things down on a map's open land, which needs no asking, and next to it, where a slope mustn't bury it.
func TestClashMeadow(t *testing.T) {
	a := &app{dir: t.TempDir(), account: &Account{}}
	a.studio = openStudio(a)
	s := a.studio
	w := s.world()
	e := s.shelve(t, hillMap(t, 100, 100), "Bedrock")
	land := s.placed(t, e, 0, 0)
	land.Fit = 1
	cot := s.put(t, Source{Kind: "preset", ID: "cottage"}, 8, 8, 0)
	cot.Fit = 1
	if c, err := s.clash(w); err != nil || c != nil {
		t.Errorf("a cottage on a meadow is fine: %+v %v", c, err)
	}
	cot.X, cot.Z = 56, 46 // on the hut
	c, err := s.clash(w)
	if err != nil || c == nil || c.Loses != land.Name {
		t.Errorf("a cottage on a hut isn't: %+v %v", c, err)
	}
	s.away(cot.ID)
	up := s.put(t, Source{Kind: "preset", ID: "castle"}, 106, 10, 0) // 12 up, right beside the map
	up.Fit, up.Lift = 1, 12
	v, _, err := s.compose(w, land.box())
	if err != nil {
		t.Fatal(err)
	}
	m, _ := s.model(land.Src, 0)
	wrong := 0
	for x := int32(0); x < 100; x++ {
		for z := int32(0); z < 100; z++ {
			for y := m.Ground; y < m.H; y++ {
				a, b := m.V.At(x, y, z), v.At(x, w.Ground+y-m.Ground, z)
				if m.V.States[a].Name != v.States[b].Name && !(a == 0 && b == 0) {
					if wrong++; wrong < 4 {
						t.Log(x, y, z, m.V.States[a].Name, strings.TrimPrefix(v.States[b].Name, "minecraft:"))
					}
				}
			}
		}
	}
	if wrong > 0 {
		t.Error("the castle's slope buried", wrong, "blocks of the map beside it")
	}
}
