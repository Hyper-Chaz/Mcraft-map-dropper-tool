package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mineTown is a patch of land with things built under it: a rail that comes down a cutting into a tunnel, a cellar with
// a chest, and a hut on top. Its ground is layer 14.
func mineTown(t *testing.T) *Model {
	t.Helper()
	v := newVolume()
	v.Name, v.Format = "Mine town", "Bedrock"
	for x := int32(0); x < 3; x++ {
		for z := int32(0); z < 3; z++ {
			v.Chunks = append(v.Chunks, [2]int32{x, z})
		}
	}
	id := func(n string, p map[string]any) uint16 { return v.Intern("minecraft:"+n, p) }
	stone, dirt, grass, plank, glass, brick := id("stone", nil), id("dirt", nil), id("grass_block", nil), id("oak_planks", nil), id("glass", nil), id("stone_bricks", nil)
	rail := id("golden_rail", map[string]any{"rail_direction": int32(0), "rail_data_bit": uint8(0)})
	chest := id("chest", map[string]any{"minecraft:cardinal_direction": "north"})
	const g = 14
	for x := int32(0); x < 48; x++ {
		for z := int32(0); z < 48; z++ {
			for y := int32(0); y < g; y++ {
				v.Set(x, y, z, stone)
				if y > g-4 {
					v.Set(x, y, z, dirt)
				}
			}
			v.Set(x, g, z, grass)
		}
	}
	for z := int32(4); z < 44; z++ { // down a cutting, then along a tunnel
		y := max(g-6, g-1-z/3)
		for x := int32(20); x < 23; x++ {
			for u := y; u <= g; u++ {
				if y > g-6 || u < y+3 {
					v.Set(x, u, z, 0)
				}
			}
			v.Set(x, y-1, z, brick)
		}
		v.Set(21, y, z, rail)
	}
	for x := int32(30); x < 38; x++ { // a cellar ten down
		for z := int32(30); z < 38; z++ {
			for y := int32(g - 10); y < g-5; y++ {
				if y == g-10 || y == g-6 || x == 30 || x == 37 || z == 30 || z == 37 {
					v.Set(x, y, z, plank)
				} else {
					v.Set(x, y, z, 0)
				}
			}
			for y := int32(g + 1); y < g+5; y++ {
				if x == 30 || x == 37 || z == 30 || z == 37 || y == g+4 {
					v.Set(x, y, z, glass)
				}
			}
		}
	}
	v.Set(33, g-9, 33, chest)
	m, err := importModel(v)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// asDrawn checks every block of a map against the world, its open spaces included, down to a depth.
func (h *fakeXbox) asDrawn(t *testing.T, what string, m *Model, x0, y0, z0, down int32) {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	bad, n, holes := 0, 0, 0
	for x := int32(0); x < m.W; x++ {
		for z := int32(0); z < m.D; z++ {
			for y := m.Ground - down; y < m.H; y++ {
				id := m.V.At(x, y, z)
				got := h.blocks[[3]int32{x0 + x, y0 + y - m.Ground, z0 + z}]
				want := ""
				if id != 0 {
					want = m.V.States[id].Name
				} else if y <= m.Ground {
					holes++
				}
				n++
				if name, _, _ := strings.Cut(got, "["); name != want {
					if bad++; bad < 6 {
						t.Errorf("%s: at %d %d %d there should be %q, but there's %q", what, x0+x, y0+y-m.Ground, z0+z, want, got)
					}
				}
			}
		}
	}
	t.Logf("%s: %d places checked, %d of them open below ground, %d wrong", what, n, holes, bad)
}

func (s *studio) shelve(t *testing.T, m *Model, from string) *Entry {
	t.Helper()
	e, err := s.keep(m, "map", from, nil)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// placed puts a library map on the plan the way the app does.
func (s *studio) placed(t *testing.T, e *Entry, x, z int32) *Item {
	t.Helper()
	src := Source{Kind: "lib", ID: e.ID}
	if err := s.settleSource(&src); err != nil {
		t.Fatal(err)
	}
	it := s.put(t, src, x, z, 0)
	it.Fit = 1
	return it
}

// TestUnderground builds a map with a tunnel and a cellar in the kinds of flat world there are.
func TestUnderground(t *testing.T) {
	m := mineTown(t)
	t.Run("deep flat", func(t *testing.T) {
		h := startHost(t)
		h.snowKingdom(100)
		h.land = true
		before := h.copyBlocks()
		s := testStudio(t, h)
		it := s.placed(t, s.shelve(t, m, "Bedrock"), -24, -24)
		if it.Base != 14 || it.Src.Down != 10 {
			t.Fatal("ground and depth:", it.Base, it.Src.Down)
		}
		if q := s.answer(t, answers{}); q != "" || s.short != nil {
			t.Fatal(q, s.short)
		}
		h.asDrawn(t, "built", m, -24, -1, -24, 10)
		s.undo(t)
		h.matches(t, "undone", before)
		s.redo(t)
		h.asDrawn(t, "and again", m, -24, -1, -24, 10)
		s.world().Items[0].X = 20
		s.answer(t, answers{})
		h.asDrawn(t, "moved", m, 20, -1, -24, 10)
		s.away(s.world().Items[0].ID)
		s.answer(t, answers{})
		h.matches(t, "taken out", before)
	})
	t.Run("classic flat", func(t *testing.T) {
		h := startHost(t)
		h.flatten(100)
		h.land = true
		before := h.copyBlocks()
		s := testStudio(t, h)
		it := s.placed(t, s.shelve(t, m, "Bedrock"), -24, -24)
		s.answer(t, answers{})
		if s.short == nil || s.short.Down != 10 || s.short.Room != 2 || s.short.Lift != 8 {
			t.Fatal("it should have asked:", s.short)
		}
		h.matches(t, "nothing touched before a choice", before)
		it.Src.Raise = true
		if q := s.answer(t, answers{}); q != "" || s.short != nil {
			t.Fatal(q, s.short)
		}
		h.asDrawn(t, "raised", m, -24, -53, -24, 10)
		s.undo(t)
		h.matches(t, "undone", before)
		it = s.placed(t, s.lib[0], -24, -24)
		it.Src.Trim = true
		s.answer(t, answers{})
		h.asDrawn(t, "without the deep part", m, -24, -61, -24, 2)
		s.away(it.ID)
		s.answer(t, answers{})
		h.matches(t, "taken out", before)
	})
}

// TestFixUnder digs out a map that was built the way 0.13 did it, keeping what's been changed by hand.
func TestFixUnder(t *testing.T) {
	m := mineTown(t)
	h := startHost(t)
	h.snowKingdom(90)
	h.land = true
	s := testStudio(t, h)
	e := s.shelve(t, m, "Bedrock")
	it := s.put(t, Source{Kind: "lib", ID: e.ID}, -24, -24, 0)
	it.Fit = 1
	s.answer(t, answers{})
	if g := h.blocks[[3]int32{-24 + 21, -1, -24 + 8}]; !strings.Contains(g, "grass_block") {
		t.Fatal("0.13 left grass over the rail, but here there's", g)
	}
	s.depthsFor(e.ID)
	fix := func() bool {
		b := s.state()["world"].(map[string]any)["items"]
		return strings.Contains(mustJSON(b), `"fix":true`)
	}
	if !fix() {
		t.Error("it doesn't offer to fix it")
	}
	h.mu.Lock()
	mine := [3]int32{-24 + 5, 0, -24 + 5}
	h.blocks[mine] = "minecraft:gold_block"           // built by hand
	delete(h.blocks, [3]int32{-24 + 21, -1, -24 + 8}) // and one of the blocks over the rail cleared by hand
	h.mu.Unlock()
	was := h.copyBlocks()
	if err := s.fixUnder(it.ID); err != nil {
		t.Fatal(err)
	}
	if e := s.wait(t); e != "" || s.wary != nil || s.short != nil {
		t.Fatal(e, s.wary, s.short)
	}
	if h.blocks[mine] != "minecraft:gold_block" {
		t.Error("the block that was put there by hand is gone")
	}
	h.mu.Lock()
	delete(h.blocks, mine)
	h.mu.Unlock()
	h.asDrawn(t, "fixed", m, -24, -1, -24, 10)
	h.mu.Lock()
	h.blocks[mine] = "minecraft:gold_block"
	h.mu.Unlock()
	if fix() {
		t.Error("it still offers to fix it")
	}
	s.undo(t)
	h.matches(t, "undone", was)
}

// TestUnderHills puts the same map in a natural world, where the tunnel has to be cut from solid rock.
func TestUnderHills(t *testing.T) {
	m := mineTown(t)
	h := startHost(t)
	h.hills(t, 100)
	h.land = true
	before := h.copyBlocks()
	s := testStudio(t, h)
	g := int32(120)
	for ; h.blocks[[3]int32{10, g, 10}] == "" || strings.Contains(h.blocks[[3]int32{10, g, 10}], "lea") || strings.Contains(h.blocks[[3]int32{10, g, 10}], "log"); g-- {
	}
	w := s.world()
	w.Flat, w.Fixed, w.Ground = false, true, g
	it := s.placed(t, s.shelve(t, m, "Bedrock"), -24, -24)
	if q := s.answer(t, answers{}); q != "" || s.short != nil {
		t.Fatal(q, s.short)
	}
	h.asDrawn(t, "in the hills", m, -24, s.level(w, it), -24, 10) // at the height the land there gave it
	s.away(it.ID)
	s.answer(t, answers{})
	h.matches(t, "taken out", before)
}

// TestDepths checks how the ground and depth of maps and structures are worked out.
func TestDepths(t *testing.T) {
	m := mineTown(t)
	d, err := depthsOf(m, true)
	if err != nil {
		t.Fatal(err)
	}
	g, sure := d.ground()
	built, deep := d.need(g)
	t.Log("ground", g, sure, "built", built, "deep", deep, "blocked", d.blocked(g, 10), "row", d.Row[g-1], "col", d.Col[g-1])
	if g != 14 || !sure || built != 10 || d.blocked(g, 10) == 0 {
		t.Error("the mine town was misread")
	}
	// A house saved as a structure, with a cellar whose footing sticks out a block all round.
	v := newVolume()
	v.Format = "Bedrock structure"
	brick, plank := v.Intern("minecraft:stone_bricks", nil), v.Intern("minecraft:oak_planks", nil)
	door := func(up uint8) uint16 {
		return v.Intern("minecraft:wooden_door", map[string]any{"door_hinge_bit": uint8(0), "minecraft:cardinal_direction": "east", "open_bit": uint8(0), "upper_block_bit": up})
	}
	for x := int32(0); x < 12; x++ {
		for z := int32(0); z < 12; z++ {
			v.Set(x, 0, z, brick)
			if x < 1 || z < 1 || x > 10 || z > 10 {
				continue
			}
			for y := int32(1); y < 10; y++ {
				if x == 1 || z == 1 || x == 10 || z == 10 || y == 5 || y == 9 {
					v.Set(x, y, z, plank)
				}
			}
		}
	}
	v.Set(5, 6, 1, door(0))
	v.Set(5, 7, 1, door(1))
	sm, err := importModel(v)
	if err != nil {
		t.Fatal(err)
	}
	d, _ = depthsOf(sm, false)
	if g, _ := d.ground(); g != 5 {
		t.Error("the house stands on layer", g)
	}
	h := startHost(t)
	h.snowKingdom(60)
	h.land = true
	s := testStudio(t, h)
	e := s.shelve(t, sm, "Bedrock structure")
	if err := s.setGround(e.ID, 5); err != nil {
		t.Fatal(err)
	}
	it := s.placed(t, e, 0, 0)
	it.Fit = -1
	if it.Src.Down != 5 {
		t.Error("depth", it.Src.Down)
	}
	s.answer(t, answers{})
	if h.blocks[[3]int32{5, -4, 5}] != "" {
		t.Error("the cellar is full of", h.blocks[[3]int32{5, -4, 5}])
	}
	if h.blocks[[3]int32{0, -4, 5}] == "" || h.blocks[[3]int32{0, -1, 5}] == "" {
		t.Error("there's a trench round the cellar")
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// TestExportDeep saves the mine town as a world file and reads it back.
func TestExportDeep(t *testing.T) {
	m := mineTown(t)
	h := startHost(t)
	s := testStudio(t, h)
	e := s.shelve(t, m, "Bedrock")
	file, _, err := s.export("item", Source{Kind: "lib", ID: e.ID})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(s.a.dir, file))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.a.dir, incoming), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.importMap("Mine town.mcworld", Area{}, ""); err != nil {
		t.Fatal(err)
	}
	got, err := s.loadEntry(Source{ID: s.lib[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	// It stands somewhere inside a wider flat world. The only gold rails are its own.
	find := func(m *Model) (p [3]int32) {
		p = [3]int32{1 << 30, 1 << 30, 1 << 30}
		eachBlock(m.V, func(x, y, z int32, id uint16, _ bool) {
			if strings.HasSuffix(m.V.States[id].Name, "golden_rail") {
				p[0], p[1], p[2] = min(p[0], x), min(p[1], y), min(p[2], z)
			}
		})
		return
	}
	a, c := find(m), find(got)
	bad, n := 0, 0
	for x := int32(0); x < m.W; x++ {
		for z := int32(0); z < m.D; z++ {
			for y := m.Ground - 10; y < m.H; y++ {
				p, q := m.V.States[m.V.At(x, y, z)].Name, got.V.States[got.V.At(x-a[0]+c[0], y-a[1]+c[1], z-a[2]+c[2])].Name
				if n++; p != q {
					if bad++; bad < 5 {
						t.Error("at", x, y, z, "want", p, "got", q)
					}
				}
			}
		}
	}
	t.Log(n, "places compared,", bad, "wrong")
}
