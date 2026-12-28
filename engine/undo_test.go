package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// answer builds with some of the questions answered, and gives what it asks next.
func (s *studio) answer(t *testing.T, a answers) string {
	t.Helper()
	if err := s.buildAs(a); err != nil {
		t.Fatal(err)
	}
	if e := s.wait(t); e != "" {
		t.Fatal(e)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.wary != nil:
		return fmt.Sprintf("wary old=%v %v", s.wary.Old, s.wary.Names)
	case len(s.ask) > 0:
		return "ask " + strings.Join(s.ask, ",")
	}
	return ""
}

func (s *studio) newest(t *testing.T) *Shot {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	_, l := s.shotList()
	if len(l) == 0 {
		t.Fatal("there's nothing to undo")
	}
	return l[0]
}

func (s *studio) undo(t *testing.T) { t.Helper(); s.step(t, false) }
func (s *studio) redo(t *testing.T) { t.Helper(); s.step(t, true) }

func (s *studio) step(t *testing.T, redo bool) {
	t.Helper()
	var x *Shot
	_, l := s.shotList()
	for _, o := range l {
		if o.redo() == redo {
			x = o
			break
		}
	}
	if x == nil {
		t.Fatal("there's nothing to put back")
	}
	if err := s.area(areaAsk{Do: "undo", ID: x.ID}); err != nil {
		t.Fatal(err)
	}
	if e := s.wait(t); e != "" {
		t.Fatal(e)
	}
	t.Log("undid", x.Why, s.did.Text)
}

// house puts something of the player's own in the world, which no plan knows about.
func (h *fakeXbox) house(t *testing.T, x0, z0, n int32) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for x := int32(0); x < n; x++ {
		for z := int32(0); z < n; z++ {
			h.blocks[[3]int32{x0 + x, -61, z0 + z}] = plain(t, "minecraft:cobblestone")
			for y := int32(-60); y < -55; y++ {
				if x == 0 || z == 0 || x == n-1 || z == n-1 {
					h.blocks[[3]int32{x0 + x, y, z0 + z}] = plain(t, "minecraft:spruce_planks")
				} else {
					delete(h.blocks, [3]int32{x0 + x, y, z0 + z})
				}
			}
			h.blocks[[3]int32{x0 + x, -55, z0 + z}] = plain(t, "minecraft:stone_bricks")
		}
	}
}

// TestNeverClears is what happened on 28 December: a place was waiting to be cleared, something else had been built
// there since, and the next build wiped it.
func TestNeverClears(t *testing.T) {
	h := startHost(t)
	h.flatten(110)
	h.land = true
	flat := h.copyBlocks()
	s := testStudio(t, h)
	wood := s.put(t, Source{Kind: "biome", ID: "dark_forest", W: 64, D: 64, Hills: 1}, 0, 0, 0)
	s.do(t, false)
	forest := h.copyBlocks()
	s.away(wood.ID)
	h.house(t, 10, 10, 20)
	h.house(t, 40, 40, 9)
	now := h.copyBlocks()

	// A tower somewhere else is all that's asked for.
	s.put(t, Source{Kind: "preset", ID: "wizard_tower"}, -60, -40, 0)
	if q := s.answer(t, answers{}); q != "wary old=false [dark_forest]" {
		t.Fatal("it asked:", q)
	}
	h.matches(t, "nothing touched before a yes", now)
	t.Log(s.wary.N, "blocks,", s.wary.Boxes)

	// With no record of what stood there, as plans from before had it.
	w := s.world()
	left := w.Left
	w.Left = nil
	if q := s.answer(t, answers{}); q != "wary old=true []" {
		t.Fatal("it asked:", q)
	}
	h.matches(t, "nor with an old plan", now)
	w.Left = left

	// Taking out only the forest leaves both houses.
	if q := s.answer(t, answers{Keep: true}); q != "" {
		t.Fatal("it asked:", q)
	}
	h.mu.Lock()
	lost, trees := 0, 0
	for k, v := range now {
		if (strings.Contains(v, "spruce_planks") || strings.Contains(v, "stone_bricks")) && k[0] >= 0 && k[2] >= 0 && h.blocks[k] != v {
			lost++
		}
	}
	for k, v := range h.blocks {
		if strings.Contains(v, "dark_oak_l") && k[0] >= 0 && k[2] >= 0 {
			trees++
		}
	}
	h.mu.Unlock()
	if lost > 0 || trees > 0 {
		t.Errorf("%d blocks of the houses went, and %d blocks of trees are left", lost, trees)
	}
	if len(w.Gone)+len(w.Left) > 0 || len(w.Items) != 1 {
		t.Error("the plan still has", w.Gone, w.Left, len(w.Items))
	}
	done := h.copyBlocks()

	// Undo puts the lot back, plan and all, and can itself be undone.
	s.undo(t)
	h.matches(t, "undone", now)
	if len(w.Items) != 1 || w.Items[0].Name != "dark_forest" || s.status(w, w.Items[0]) != "built" || len(w.Gone) > 0 {
		t.Error("the plan is", s.pending(w), len(w.Items))
	}
	s.redo(t)
	h.matches(t, "and done again", done)
	if len(w.Items) != 1 || w.Items[0].Name != "wizard_tower" || s.status(w, w.Items[0]) != "built" {
		t.Error("the plan is", s.pending(w), len(w.Items))
	}
	s.undo(t)
	h.matches(t, "undone again", now)

	// Clearing everything, once it's been agreed, can be undone as well.
	s.away(wood.ID)
	if q := s.answer(t, answers{Clear: true}); q != "" {
		t.Fatal("it asked:", q)
	}
	h.matches(t, "cleared", flat)
	s.undo(t)
	h.matches(t, "all of it back", now)
	_ = forest
}

// TestUndoBuild builds, moves and stops partway, with an app that's reopened in between, and takes each back.
func TestUndoBuild(t *testing.T) {
	h := startHost(t)
	h.flatten(120)
	h.land = true
	h.house(t, -20, -10, 6)
	h.mu.Lock()
	h.blocks[[3]int32{-14, -58, -7}] = plain(t, `minecraft:torch["torch_facing_direction"="west"]`)
	h.mu.Unlock()
	start := h.copyBlocks()
	s := testStudio(t, h)
	it := s.put(t, Source{Kind: "preset", ID: "cottage"}, -30, -18, 0)
	it.Fit = 1
	h.mu.Lock()
	h.blocks[[3]int32{-22, -60, -8}] = plain(t, `minecraft:chest["minecraft:cardinal_direction"="north"]`)
	h.mu.Unlock()
	if q := s.answer(t, answers{}); q != "ask cottage" || s.chests != 1 { // what's in a chest can't be brought back
		t.Fatal(q, s.chests)
	}
	h.mu.Lock()
	delete(h.blocks, [3]int32{-22, -60, -8})
	h.mu.Unlock()
	if q := s.answer(t, answers{}); q != "" { // but a house is just built over
		t.Fatal(q)
	}
	one := h.copyBlocks()
	it.X, it.Lift = 20, 3
	s.answer(t, answers{Over: true})
	moved := h.copyBlocks()
	if x := s.newest(t); x.Why != "changing cottage" {
		t.Error("the undo is called", x.Why)
	}
	s.undo(t)
	h.matches(t, "moved back", one)
	w := s.world()
	if len(w.Items) != 1 || w.Items[0].X != -30 || w.Items[0].Lift != 0 || s.status(w, w.Items[0]) != "built" {
		t.Error("the plan is", w.Items[0].X, w.Items[0].Lift, s.pending(w))
	}
	s.redo(t)
	h.matches(t, "moved again", moved)
	s.undo(t)
	h.matches(t, "and back", one)
	s = reopen(t, s)
	s.undo(t)
	h.matches(t, "as it all began", start)
	w = s.world()
	if len(w.Items) != 0 || len(s.pending(w)) != 0 {
		t.Error("the plan is", s.pending(w))
	}

	// Stopped partway, and undone from there.
	s.put(t, Source{Kind: "biome", ID: "dark_forest", W: 96, D: 96, Hills: 1}, -48, -48, 0)
	if err := s.buildAs(answers{Over: true}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 600; i++ {
		s.mu.Lock()
		n := s.prog.Done
		s.mu.Unlock()
		if n > 500 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.a.mu.Lock()
	s.a.stop()
	s.a.mu.Unlock()
	s.wait(t)
	if w.Queue == nil {
		t.Fatal("it wasn't stopped partway")
	}
	s.undo(t)
	h.matches(t, "stopped and undone", start)
	if len(w.Items) != 0 || w.Queue != nil {
		t.Error("the plan is", s.pending(w), w.Queue != nil)
	}
}

func reopen(t *testing.T, s *studio) *studio {
	t.Helper()
	s.mu.Lock()
	s.save()
	s.mu.Unlock()
	a := s.a
	a.studio = openStudio(a)
	if _, err := os.Stat(a.studio.dir); err != nil {
		t.Fatal(err)
	}
	return a.studio
}

// TestKeepIt drops changes that were never asked for.
func TestKeepIt(t *testing.T) {
	h := startHost(t)
	h.flatten(90)
	h.land = true
	s := testStudio(t, h)
	a, b := s.put(t, Source{Kind: "preset", ID: "cottage"}, -40, 0, 0), s.put(t, Source{Kind: "biome", ID: "dark_forest", W: 48, D: 48, Hills: 1}, 10, 10, 0)
	a.Fit = 1
	s.do(t, false)
	w := s.world()
	a.X, a.Rot, a.Lift = 0, 1, 2
	_ = s.measure(a)
	s.keepIt(w, a.ID, 0)
	if a.X != -40 || a.Rot != 0 || a.Lift != 0 || len(s.pending(w)) > 0 {
		t.Error("the cottage is at", a.X, a.Rot, a.Lift, s.pending(w))
	}
	s.away(b.ID)
	if l := s.pending(w); len(l) != 1 || l[0].Do != "out" {
		t.Error("waiting:", l)
	}
	s.keepIt(w, b.ID, 0)
	if len(s.pending(w)) > 0 || len(w.Items) != 2 || len(w.Gone)+len(w.Left) > 0 {
		t.Error("still waiting:", s.pending(w), w.Gone)
	}
	s.forgetIt(w, b.ID)
	if len(s.pending(w)) > 0 || len(w.Items) != 1 {
		t.Error("still there:", s.pending(w), len(w.Items))
	}
	w.Gone = append(w.Gone, Box{0, 0, 255, 255, -40})
	if l := s.pending(w); len(l) != 1 || l[0].Do != "old" {
		t.Error("waiting:", l)
	}
	s.keepIt(w, 0, 0)
	if len(w.Gone) > 0 {
		t.Error("the old spot is still waiting")
	}
}

// TestMissing wipes a corner of a build that isn't on the plan, puts the same build on the plan a little way off, and has
// it filled in. Everything else has to stay, changes made by hand included.
func TestMissing(t *testing.T) {
	h := startHost(t)
	h.flatten(130)
	h.land = true
	s := testStudio(t, h)
	src := Source{Kind: "preset", ID: "castle"}
	it := s.put(t, src, -30, -25, 0)
	it.Fit = -1
	s.do(t, false)
	whole := h.copyBlocks()
	w := s.world()
	s.forgetIt(w, it.ID)
	bw, bd := it.W, it.D
	h.mu.Lock()
	mine := 0
	for k, v := range h.blocks { // a few changes by hand
		if strings.Contains(v, "stone_bricks") && k[0] < -12 && (k[0]*7+k[1]*3+k[2])%41 == 0 {
			h.blocks[k] = "minecraft:gold_block"
			whole[k] = "minecraft:gold_block"
			mine++
		}
	}
	cx, cz := -30+bw/2, -25+bd/2
	n := 0
	for k, v := range h.blocks {
		if k[0] >= cx && k[2] >= cz && k[0] < -30+bw && k[2] < -25+bd {
			delete(h.blocks, k)
			n++
			_ = v
		}
	}
	for x := cx; x < -30+bw; x++ {
		for z := cz; z < -25+bd; z++ {
			h.blocks[[3]int32{x, -64, z}] = "minecraft:bedrock"
			h.blocks[[3]int32{x, -63, z}], h.blocks[[3]int32{x, -62, z}] = "minecraft:dirt", "minecraft:dirt"
			h.blocks[[3]int32{x, -61, z}] = "minecraft:grass_block"
		}
	}
	h.mu.Unlock()
	broken := h.copyBlocks()
	t.Log(n, "blocks wiped,", mine, "changed by hand")
	it = s.put(t, src, -19, -31, 0)
	it.Fit = 1
	if q := s.answer(t, answers{}); q != "ask castle" {
		t.Fatal(q)
	}
	h.matches(t, "nothing touched yet", broken)
	if s.twin == nil || s.twin.X != -30 || s.twin.Z != -25 {
		t.Fatal("it wasn't recognised:", s.twin)
	}
	t.Log("found at", s.twin.X, s.twin.Z, "with", s.twin.Missing, "columns missing")
	if q := s.answer(t, answers{Mend: true}); q != "" {
		t.Fatal(q)
	}
	h.matches(t, "filled in", whole)
	s.undo(t)
	h.matches(t, "undone", broken)
}

// TestDoorByHand is a door whose top half the console never takes, as two were in the wizard's tower on a real Xbox.
func TestDoorByHand(t *testing.T) {
	h := startHost(t)
	h.flatten(80)
	h.land = true
	s := testStudio(t, h)
	it := s.put(t, Source{Kind: "preset", ID: "wizard_tower", Style: "Blue and gold"}, -10, -10, 0)
	it.Fit = -1
	m, _ := s.model(it.Src, 0)
	n := 0
	want := map[[3]int32]string{}
	eachBlock(m.V, func(x, y, z int32, id uint16, _ bool) {
		st := m.V.States[id]
		k := [3]int32{it.X + x, -61 + y - m.Ground, it.Z + z}
		if strings.HasSuffix(st.Name, "_door") {
			want[k] = st.Name + st.Props
			if n++; strings.Contains(st.Props, upperBit) {
				h.nodoor = k
			}
		}
	})
	s.do(t, false)
	h.mu.Lock()
	defer h.mu.Unlock()
	for k, v := range want {
		if plain(t, h.blocks[k]) != plain(t, v) {
			t.Errorf("at %v there should be %s, but there's %q", k, v, h.blocks[k])
		}
	}
	if s.prog.Failed > 0 {
		t.Error("still refused:", s.prog.Samples)
	}
	for k := range h.bad {
		t.Error(k)
	}
	t.Log(n, "door halves, one refused at", h.nodoor)
}

// TestPark fills in a corner of a whole map, as 0.12 wiped one of Larkspire Park. PARK is a world file.
func TestPark(t *testing.T) {
	file := os.Getenv("PARK")
	if file == "" {
		t.Skip("needs PARK")
	}
	h := startHost(t)
	h.flatten(300)
	h.land = true
	s := testStudio(t, h)
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.a.dir+"/"+incoming, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.importMap("Park.mcworld", Area{Auto: true}, ""); err != nil {
		t.Fatal(err)
	}
	s.a.busy = ""
	e := s.lib[0]
	src := Source{Kind: "lib", ID: e.ID}
	it := s.put(t, src, 0, 0, 0)
	it.X, it.Z = -it.W/2, -it.D/2
	x0, z0, x1, z1 := it.X, it.Z, it.X+it.W, it.Z+it.D
	t.Log(it.W, "by", it.D)
	w := s.world()
	v, _, err := s.compose(w, it.box())
	if err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	for x := x0; x < x1; x++ {
		for z := z0; z < z1; z++ {
			for y := int32(-64); y < -60; y++ {
				delete(h.blocks, [3]int32{x, y, z})
			}
		}
	}
	eachBlock(v, func(x, y, z int32, id uint16, _ bool) {
		if st := v.States[id]; st.Pass != passSkip && z < z1 && x < x1 {
			h.blocks[[3]int32{x, y, z}] = st.Name + st.Props
		}
	})
	h.mu.Unlock()
	whole := h.copyBlocks()
	h.mu.Lock()
	for k := range h.blocks {
		if k[0] >= 0 && k[2] >= 0 {
			delete(h.blocks, k)
		}
	}
	for x := int32(0); x <= 300; x++ {
		for z := int32(0); z <= 300; z++ {
			h.blocks[[3]int32{x, -64, z}] = "minecraft:bedrock"
			h.blocks[[3]int32{x, -63, z}], h.blocks[[3]int32{x, -62, z}] = "minecraft:dirt", "minecraft:dirt"
			h.blocks[[3]int32{x, -61, z}] = "minecraft:grass_block"
		}
	}
	h.mu.Unlock()
	it.X, it.Z = x0+38, z0-13
	at := time.Now()
	t.Log("asks:", s.answer(t, answers{}), time.Since(at))
	if s.twin == nil {
		t.Fatal("not recognised")
	}
	t.Log("found at", s.twin.X, s.twin.Z, s.twin.Missing)
	at = time.Now()
	t.Log("then:", s.answer(t, answers{Mend: true}), time.Since(at), s.prog.Failed, s.prog.Samples)
	h.matches(t, "the park", whole)
}
