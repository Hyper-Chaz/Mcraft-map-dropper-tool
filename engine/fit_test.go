package main

import (
	"strings"
	"testing"
	"time"
)

// plain spells a block the way the game's own list does.
func plain(t *testing.T, b string) string {
	if b == "" {
		return b
	}
	name, props, _ := strings.Cut(b, "[")
	if props != "" {
		props = "[" + props
	}
	n, ok := theBook().number(State{Name: name, Props: props}, false)
	if !ok {
		t.Fatal("not a block:", b)
	}
	s := theBook().list[n]
	return s.Name + s.Props
}

// matches compares the whole world with how it was.
func (h *fakeXbox) matches(t *testing.T, what string, before map[[3]int32]string) {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	wrong := 0
	for k, v := range before {
		if h.blocks[k] != v && plain(t, h.blocks[k]) != plain(t, v) {
			if wrong++; wrong < 6 {
				t.Errorf("%s: at %v there was %q, now %q", what, k, v, h.blocks[k])
			}
		}
	}
	for k, v := range h.blocks {
		if _, ok := before[k]; !ok && v != "" {
			if wrong++; wrong < 6 {
				t.Errorf("%s: at %v there's a stray %q", what, k, v)
			}
		}
	}
	if len(h.bad) > 0 {
		t.Errorf("refused by the game's rules: %v", h.bad)
	}
	t.Logf("%s: %d blocks compared, %d wrong, %d commands so far", what, len(before), wrong, h.count)
}

func (s *studio) do(t *testing.T, over bool, asks ...string) {
	t.Helper()
	at := time.Now()
	if err := s.build(over, false); err != nil {
		t.Fatal(err)
	}
	e := s.wait(t)
	if e != "" || strings.Join(s.ask, ",") != strings.Join(asks, ",") {
		t.Fatal(e, s.ask)
	}
	t.Log("took", time.Since(at).Round(time.Millisecond))
}

// away removes an item the way the app does.
func (s *studio) away(id int) {
	w := s.world()
	for i, it := range w.Items {
		if it.ID == id {
			w.Gone = append(w.Gone, it.Built.Box)
			w.dug(it)
			if sv := s.saved(w); it.Terrain && sv != nil {
				sv = sv.copy()
				s.strip(sv, []Box{it.Built.Box})
				_ = s.store(w.ID, sv)
			}
			w.Items = append(w.Items[:i:i], w.Items[i+1:]...)
			return
		}
	}
}

// sound checks what a blended build looks like: walls clear of growth, and no sheer drops round it.
func (h *fakeXbox) sound(t *testing.T, s *studio, it *Item, steep int32, before map[[3]int32]string) {
	t.Helper()
	m, _ := s.model(it.Src, it.Rot)
	y0 := s.level(s.world(), it)
	mine := map[[2]int32]bool{}
	for x := int32(0); x < m.W; x++ {
		for z := int32(0); z < m.D; z++ {
			for y := int32(0); y < m.H; y++ {
				if m.V.At(x, y, z) != 0 {
					mine[[2]int32{it.X + x, it.Z + z}] = true
				}
			}
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.blocks
	kind := func(x, y, z int32) uint8 {
		b := now[[3]int32{x, y, z}]
		if b == "" {
			return kAir
		}
		n, p, _ := strings.Cut(b, "[")
		return kindOf(State{Name: n, Props: p, Pass: classify(n, nil)})
	}
	ground := func(x, z int32) int32 {
		for y := int32(200); y > -64; y-- {
			if k := kind(x, y, z); k == kLand || k == kWater || strings.Contains(now[[3]int32{x, y, z}], "cobblestone") { // a boulder is ground too
				return y
			}
		}
		return -64
	}
	grown, uneven := 0, 0
	for p := range mine {
		for dx := int32(-2); dx <= 2; dx++ {
			for dz := int32(-2); dz <= 2; dz++ {
				q := [2]int32{p[0] + dx, p[1] + dz}
				if mine[q] {
					continue
				}
				for y := y0 + 1; y < y0+60; y++ {
					if k := kind(q[0], y, q[1]); k == kLog || k == kLeaf || k == kPlant && !strings.Contains(h.blocks[[3]int32{q[0], y, q[1]}], "snow_layer") {
						if grown++; grown < 4 {
							t.Logf("growth at %v %d: %s", q, y, h.blocks[[3]int32{q[0], y, q[1]}])
						}
					}
				}
			}
		}
	}
	worst := int32(0)
	for x := it.X - 30; x < it.X+it.W+30; x++ {
		for z := it.Z - 30; z < it.Z+it.D+30; z++ {
			if mine[[2]int32{x, z}] || mine[[2]int32{x + 1, z}] || mine[[2]int32{x, z + 1}] {
				continue
			}
			g := ground(x, z)
			for _, n := range []int32{ground(x+1, z), ground(x, z+1)} {
				if d := max(g-n, n-g); d > steep {
					now = before // was it as steep before?
					was := []int32{ground(x, z), ground(x+1, z), ground(x, z+1)}
					now = h.blocks
					if max(was[0]-was[1], was[1]-was[0], was[0]-was[2], was[2]-was[0]) >= d {
						continue
					}
					if uneven++; uneven < 6 {
						t.Logf("step of %d at %d %d, which stood at %v and is now %d and %d", d, x, z, was, g, n)
					}
					worst = max(worst, d)
				}
			}
		}
	}
	t.Logf("ground at %d, growth by the walls %d, sheer steps %d, worst %d", y0, grown, uneven, worst)
	if grown > 0 {
		t.Error("something grows by the walls")
	}
	if uneven > 0 {
		t.Error("there are sheer drops")
	}
}

// TestFitFlat raises a cottage on flat ground, moves it and takes it away.
func TestFitFlat(t *testing.T) {
	h := startHost(t)
	h.flatten(120)
	h.land = true
	h.blocks[[3]int32{-14, -60, 6}] = plain(t, "minecraft:gold_block") // the player's, on the slope
	before := h.copyBlocks()
	s := testStudio(t, h)
	it := s.put(t, Source{Kind: "preset", ID: "cottage"}, 0, 0, 0)
	it.Fit, it.Lift = 1, 7
	s.do(t, false)
	h.sound(t, s, it, 1, before)
	if h.blocks[[3]int32{-14, -60, 6}] == "" {
		t.Error("the player's block is gone")
	}
	it.X, it.Z = 25, -10
	s.do(t, false)
	h.sound(t, s, it, 1, before)
	it.Lift = 2
	s.do(t, false)
	s.away(it.ID)
	s.do(t, false)
	h.matches(t, "put back", before)
}

// TestFitForest puts a castle in a dark forest, with something of the player's under it and more beside it.
func TestFitForest(t *testing.T) {
	h := startHost(t)
	h.flatten(150)
	h.land = true
	flat := h.copyBlocks()
	s := testStudio(t, h)
	wood := s.put(t, Source{Kind: "biome", ID: "dark_forest", W: 160, D: 160, Hills: 1}, -80, -80, 0)
	wood.Fit = 1
	s.do(t, false)
	forest := h.copyBlocks()
	castle := s.put(t, Source{Kind: "preset", ID: "castle"}, -30, -30, 0)
	castle.Fit = 1
	s.do(t, false)
	h.sound(t, s, castle, 2, forest)
	castle.X, castle.Z = 5, -20
	s.do(t, false)
	h.sound(t, s, castle, 2, forest)
	s.away(castle.ID)
	s.do(t, false)
	h.matches(t, "the forest", forest)

	// Now with a hut in the way, and a wall just outside.
	h.mu.Lock()
	n := 0
	put := func(x, y, z int32, b string) {
		h.blocks[[3]int32{x, y, z}] = plain(t, b)
		n++
	}
	g := int32(-50)
	for ; h.blocks[[3]int32{0, g, 0}] == ""; g-- {
	}
	for x := int32(-3); x <= 3; x++ {
		for z := int32(-3); z <= 3; z++ {
			for y := g + 1; y <= g+4; y++ {
				if max(x, -x, z, -z) == 3 {
					put(x, y, z, "minecraft:spruce_planks")
				} else {
					delete(h.blocks, [3]int32{x, y, z})
				}
			}
			put(x, g+5, z, "minecraft:stone_bricks")
		}
	}
	put(0, g+1, 0, `minecraft:torch["torch_facing_direction"="top"]`)
	for x := int32(-30); x < 10; x++ {
		put(x, g+1, 48, "minecraft:cobblestone")
		put(x, g+2, 48, "minecraft:cobblestone")
	}
	h.mu.Unlock()
	hut := h.copyBlocks()
	castle = s.put(t, Source{Kind: "preset", ID: "castle"}, -30, -30, 1)
	castle.Fit = 1
	s.do(t, false, "castle")
	h.matches(t, "nothing touched before a yes", hut)
	s.do(t, true)
	h.sound(t, s, castle, 40, hut)
	castle.X -= 9
	castle.Lift = 3
	s.do(t, true)
	cottage := s.put(t, Source{Kind: "preset", ID: "cottage"}, 40, 0, 0) // on the castle's slope
	cottage.Fit = 1
	s.do(t, true)
	s.away(castle.ID)
	s.do(t, true)
	s.away(cottage.ID)
	s.do(t, true)
	h.matches(t, "the hut, the wall and the forest", hut)
	if sv := s.saved(s.world()); sv != nil && len(sv.Layers)+len(sv.Marks) > 0 {
		t.Log("still kept:", len(sv.Layers), "layers", len(sv.Marks), "marks")
	}
	s.away(wood.ID)
	s.do(t, true)
	h.matches(t, "bare ground", flat) // the wall and the hut stood on the forest, and go with it
}

// TestFitSunk sinks a build into deep ground.
func TestFitSunk(t *testing.T) {
	h := startHost(t)
	h.snowKingdom(110)
	h.land = true
	before := h.copyBlocks()
	s := testStudio(t, h)
	it := s.put(t, Source{Kind: "preset", ID: "cottage"}, 0, 0, 0)
	it.Fit, it.Lift = 1, -9
	s.do(t, false)
	h.sound(t, s, it, 1, before)
	it.X = 40
	s.do(t, false)
	s.away(it.ID)
	s.do(t, false)
	h.matches(t, "filled in", before)
}

// hills is natural land: rolling ground with trees, a lake and ore.
func (h *fakeXbox) hills(t *testing.T, n int32) {
	b, err := makeSource(Source{Kind: "biome", ID: "forest", W: 2*n + 1, D: 2*n + 1, Hills: 2, Seed: 5})
	if err != nil {
		t.Fatal(err)
	}
	for x := -n; x <= n; x++ {
		for z := -n; z <= n; z++ {
			h.blocks[[3]int32{x, -64, z}] = plain(t, "minecraft:bedrock")
			for y := int32(-63); y < 60; y++ {
				h.blocks[[3]int32{x, y, z}] = "minecraft:stone"
				if (x*7+z*13+y*5)%97 == 0 {
					h.blocks[[3]int32{x, y, z}] = "minecraft:iron_ore"
				}
			}
			top := false
			for y := b.H - 1; y >= 0; y-- {
				if id := b.V.At(x+n, y, z+n); id != 0 {
					st := b.V.States[id]
					h.blocks[[3]int32{x, 60 + y, z}] = st.Name + st.Props
					top = true
				} else if y <= b.Ground && !top {
					continue
				}
			}
			for y := int32(60); y < 60+b.Ground; y++ {
				if h.blocks[[3]int32{x, y, z}] == "" {
					h.blocks[[3]int32{x, y, z}] = "minecraft:stone"
				}
			}
		}
	}
	h.land, h.tall = true, 14
}

// TestFitHills builds on natural land, which 0.7 could neither level nor put back.
func TestFitHills(t *testing.T) {
	h := startHost(t)
	h.hills(t, 110)
	before := h.copyBlocks()
	s := testStudio(t, h)
	g := int32(120)
	for ; h.blocks[[3]int32{10, g, 10}] == "" || strings.Contains(h.blocks[[3]int32{10, g, 10}], "lea") || strings.Contains(h.blocks[[3]int32{10, g, 10}], "log"); g-- {
	}
	w := s.world()
	w.Flat, w.Fixed, w.Ground = false, true, g
	it := s.put(t, Source{Kind: "preset", ID: "castle"}, -15, -15, 0)
	it.Fit = 1
	s.do(t, false)
	h.sound(t, s, it, 3, before)
	it.X, it.Z, it.Lift = 12, -20, 4
	s.do(t, false)
	s.away(it.ID)
	s.do(t, false)
	h.matches(t, "the hills", before)
}

// TestFitResume cuts builds off partway, reopens the app from its files each time, and checks that nothing's forgotten.
func TestFitResume(t *testing.T) {
	h := startHost(t)
	h.flatten(110)
	h.land = true
	for x := int32(-12); x < 0; x++ { // the player's wall, half under the castle
		h.blocks[[3]int32{x, -60, 20}] = plain(t, "minecraft:oak_planks")
		h.blocks[[3]int32{x, -59, 20}] = plain(t, "minecraft:glass")
	}
	before := h.copyBlocks()
	s := testStudio(t, h)
	version = "test"
	cut := func(after int) {
		h.mu.Lock()
		h.dropAt = h.count + after
		h.mu.Unlock()
		_ = s.build(true, false)
		if e := s.wait(t); e == "" {
			t.Fatal("it should have been cut off")
		}
		a := &app{dir: s.a.dir, account: &Account{}, target: h.addr}
		a.studio = openStudio(a)
		s = a.studio
		joinTest(t, a)
	}
	it := s.put(t, Source{Kind: "preset", ID: "castle"}, -10, -10, 0)
	it.Fit, it.Lift = 1, 5
	cut(200)
	cut(900)
	s.world().restart(false) // start again from the first step
	cut(500)
	s.do(t, true)
	it = s.world().Items[0]
	h.sound(t, s, it, 5, before) // the ground beside the player's wall isn't piled up against it
	it.X -= 25
	cut(700)
	s.do(t, true)
	h.sound(t, s, it, 1, before)
	s.away(it.ID)
	s.save()
	cut(150)
	s.do(t, true)
	h.matches(t, "after five cuts", before)
}

// TestFitOld opens a castle that 0.7 built, which had its own flat ground, and moves it.
func TestFitOld(t *testing.T) {
	h := startHost(t)
	h.flatten(120)
	h.land = true
	before := h.copyBlocks()
	s := testStudio(t, h)
	it := s.put(t, Source{Kind: "preset", ID: "cottage"}, 0, 0, 0) // Fit is 0, as in an old save
	it.Lift = 4
	s.do(t, false)
	if st := s.status(s.world(), it); st != "built" {
		t.Fatal(st)
	}
	it.X, it.Fit = 30, 1
	s.conf.NoLive = true
	s.a.land().enable(false) // saving works with live data switched off
	s.do(t, false)
	h.sound(t, s, it, 1, before)
	if n := len(s.a.land().cols); n > 0 {
		t.Error("kept", n, "columns with live data off")
	}
	it.Fit = -1
	s.do(t, false)
	s.away(it.ID)
	s.do(t, false)
	h.matches(t, "an old build", before)
}

// TestFitSigns builds over a hand-written sign and a potted plant, and expects both back.
func TestFitSigns(t *testing.T) {
	h := startHost(t)
	h.flatten(100)
	h.land = true
	sign, pot := [3]int32{3, -60, 3}, [3]int32{4, -60, 3}
	h.blocks[sign] = plain(t, `minecraft:standing_sign["ground_sign_direction"=8]`)
	h.blocks[pot] = plain(t, "minecraft:flower_pot")
	h.signs[sign], h.pots[pot] = "Our first house\nKeep out", "poppy"
	before := h.copyBlocks()
	s := testStudio(t, h)
	it := s.put(t, Source{Kind: "preset", ID: "cottage"}, 0, 0, 0)
	it.Fit = 1
	s.do(t, false, "cottage")
	s.do(t, true)
	h.mu.Lock()
	h.signs, h.pots = map[[3]int32]string{}, map[[3]int32]string{} // gone with their blocks
	h.mu.Unlock()
	s.away(it.ID)
	s.do(t, true)
	h.matches(t, "the sign and the pot", before)
	if h.signs[sign] != "Our first house\nKeep out" || h.pots[pot] != "poppy" {
		t.Errorf("came back as %q and %q", h.signs[sign], h.pots[pot])
	}
}
