package main

import (
	"fmt"
	"testing"
)

// hillMap is a piece of a world: rolling land on 20 layers of ground, with a hill and a river that run off its edges, a
// road across it, and a hut in the middle.
func hillMap(t *testing.T, w, d int32) *Model {
	v := newVolume()
	v.Name, v.Format = "Hills", "Bedrock"
	id := func(n string) uint16 { return v.Intern("minecraft:"+n, nil) }
	bed, stone, dirt, grass, sand, road, plank := v.Intern("minecraft:bedrock", map[string]any{"infiniburn_bit": uint8(0)}), id("stone"), id("dirt"), id("grass_block"), id("sand"), id("stone_bricks"), id("spruce_planks")
	water := v.Intern("minecraft:water", map[string]any{"liquid_depth": int32(0)})
	for x := int32(0); x < w; x++ {
		for z := int32(0); z < d; z++ {
			h := float64(20)
			if r := float64(sq(x-w)+sq(z-d/3)) / 500; r < 4 { // a hill at the east side
				h += 9 * smooth(4, 0, r)
			}
			g, skin := round32(h), grass
			river := z > d*3/4 && z < d*3/4+7
			if river {
				g, skin = 17, sand
			}
			for y := int32(0); y <= g; y++ {
				b := stone
				switch {
				case y == 0:
					b = bed
				case y == g:
					b = skin
				case y > g-3:
					b = dirt
				}
				v.Set(x, y, z, b)
			}
			if river {
				v.Set(x, 18, z, water)
				v.Set(x, 19, z, water)
			} else if x > w/2-3 && x < w/2+3 {
				v.Set(x, g, z, road)
			}
		}
	}
	for x := w/2 + 8; x < w/2+16; x++ {
		for z := d/2 - 4; z < d/2+4; z++ {
			for y := int32(21); y < 26; y++ {
				if x == w/2+8 || x == w/2+15 || z == d/2-4 || z == d/2+3 || y == 25 {
					v.Set(x, y, z, plank)
				}
			}
		}
	}
	m, err := importModel(v)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// lay is the height of the ground, or of water, in a volume.
func (v *Volume) lay(x, z int32) int32 {
	for y := int32(319); y >= -64; y-- {
		if id := v.At(x, y, z); id != 0 {
			if k := kindOf(v.States[id]); k == kLand || k == kWater || k == kMade {
				return y
			}
		}
	}
	return -65
}

// walls counts the places round a build where the ground steps by more than a player can jump, and gives the worst.
func (s *studio) walls(t *testing.T, w *World, it *Item, most int32) (n int, worst int32) {
	t.Helper()
	b := it.box()
	b.X1, b.Z1, b.X2, b.Z2 = b.X1-44, b.Z1-44, b.X2+44, b.Z2+44
	v, _, err := s.compose(w, b)
	if err != nil {
		t.Fatal(err)
	}
	in := it.box()
	for x := b.X1; x < b.X2; x++ {
		for z := b.Z1; z < b.Z2; z++ {
			for _, q := range [2][2]int32{{x + 1, z}, {x, z + 1}} {
				if in.has(x, z) && in.has(q[0], q[1]) {
					continue
				}
				d := v.lay(x, z) - v.lay(q[0], q[1])
				if d = max(d, -d); d > most {
					n++
					worst = max(worst, d)
				}
			}
		}
	}
	return
}

// TestEdges sets a map down at its own height, too high, too low, and at the wrong layer, and looks for walls of earth and
// ditches round it. Then it's built, moved, and taken away.
func TestEdges(t *testing.T) {
	h := startHost(t)
	h.snowKingdom(130)
	h.land = true
	before := h.copyBlocks()
	s := testStudio(t, h)
	m := hillMap(t, 80, 80)
	e := s.shelve(t, m, "Bedrock")
	d, err := s.depthsFor(e.ID)
	if err != nil {
		t.Fatal(err)
	}
	g, sure := d.ground()
	if g != 20 || !sure {
		t.Fatal("the ground was taken to be layer", g, sure)
	}
	w := s.world()
	w.Ground, w.Kind = -1, "grass"
	for _, c := range []struct{ line, lift int32 }{{21, 0}, {21, 20}, {21, -8}, {1, 0}, {11, 0}, {26, 0}} {
		it := s.put(t, Source{Kind: "lib", ID: e.ID, Line: c.line}, -40, -40, 0)
		it.Lift, it.Fit = c.lift, 1
		if err := s.settleSource(&it.Src); err != nil {
			t.Fatal(err)
		}
		_ = s.measure(it)
		n, worst := s.walls(t, w, it, 2)
		t.Logf("line %d, lift %d: %d places too steep to walk, worst %d", c.line, c.lift, n, worst)
		if n > 3 || worst > 3 {
			t.Error("there's a wall round it")
		}
		w.Items = nil
	}
	w.Ground, w.Kind = flatGround, ""
	it := s.placed(t, e, -40, -40)
	it.Fit, it.Lift = 1, 20 // 20 blocks up, which used to stand on a square of earth
	if q := s.answer(t, answers{}); q != "" {
		t.Fatal(q)
	}
	it.X, it.Lift = 0, 0
	if q := s.answer(t, answers{}); q != "" {
		t.Fatal(q)
	}
	s.undo(t)
	s.redo(t)
	s.away(it.ID)
	if q := s.answer(t, answers{}); q != "" {
		t.Fatal(q)
	}
	h.matches(t, "taken away", before)
}

// TestPieces checks that a big build is blended the same a piece at a time as all at once.
func TestFitPieces(t *testing.T) {
	a := &app{dir: t.TempDir(), account: &Account{}}
	a.studio = openStudio(a)
	s := a.studio
	e := s.shelve(t, hillMap(t, 230, 150), "Bedrock")
	w := s.world()
	hash := func(x, z, y int32, st State) string { return fmt.Sprint(x, " ", y, " ", z, " ", st.Name, st.Props) }
	for _, lift := range []int32{0, 14} {
		w.Items = nil
		it := s.put(t, Source{Kind: "lib", ID: e.ID, Line: 21}, 5, -9, 0)
		it.Lift, it.Fit = lift, 1
		_ = s.settleSource(&it.Src)
		_ = s.measure(it)
		b := it.room()
		all := func() map[string]bool {
			s.fitted = nil
			v, _, err := s.compose(w, b)
			if err != nil {
				t.Fatal(err)
			}
			m := map[string]bool{}
			eachBlock(v, func(x, y, z int32, id uint16, _ bool) { m[hash(x, z, y, v.States[id])] = true })
			return m
		}
		one := all()
		fitWhole = 100
		two := all()
		n, worst := s.walls(t, w, it, 2)
		fitWhole = 320
		diff := 0
		for k := range one {
			if !two[k] {
				if diff++; diff < 5 {
					t.Log("only when done whole:", k)
				}
			}
		}
		for k := range two {
			if !one[k] {
				if diff++; diff < 5 {
					t.Log("only in pieces:", k)
				}
			}
		}
		t.Logf("lift %d: %d blocks, %d differ, %d too steep, worst %d", lift, len(one), diff, n, worst)
		if diff > 0 || n > 3 {
			t.Error("the pieces don't meet")
		}
	}
	// And one that's too big to do whole.
	e = s.shelve(t, hillMap(t, 500, 420), "Bedrock")
	w.Items = nil
	it := s.put(t, Source{Kind: "lib", ID: e.ID, Line: 1}, 0, 0, 0) // its ground taken to be 20 layers too low
	it.Fit = 1
	_ = s.settleSource(&it.Src)
	_ = s.measure(it)
	n, worst := s.walls(t, w, it, 2)
	t.Logf("500 by 420, 20 too high: %d too steep, worst %d", n, worst)
	if n > 3 {
		t.Error("there's a wall round it")
	}
}

// TestGroundGuess works out where the ground is on maps that used to come out wrong.
func TestGroundGuess(t *testing.T) {
	see := func(what string, m *Model, world bool, want int32) {
		d, err := depthsOf(m, world)
		if err != nil {
			t.Fatal(err)
		}
		if g, sure := d.ground(); g != want || !sure {
			t.Errorf("%s: ground on layer %d, sure %v, but it should be %d", what, g, sure, want)
		}
	}
	block := func(fill func(x, y, z int32) string, w, h, d int32) *Model {
		v := newVolume()
		v.Format = "Bedrock structure"
		for x := int32(0); x < w; x++ {
			for z := int32(0); z < d; z++ {
				for y := int32(0); y < h; y++ {
					if n := fill(x, y, z); n != "" {
						v.Set(x, y, z, v.Intern("minecraft:"+n, nil))
					}
				}
			}
		}
		m, err := importModel(v)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	// A castle filling a square of desert 20 layers thick, saved as a structure. It has no grass and no doors.
	see("castle on sand", block(func(x, y, z int32) string {
		in := min(x, z, 39-x, 39-z)
		switch {
		case y < 17:
			return "stone"
		case y < 20:
			return "sand"
		case in >= 3 && in < 6 && y < 34:
			return "stone_bricks"
		case in >= 6 && y == 20:
			return "polished_andesite"
		}
		return ""
	}, 40, 40, 40), false, 19)
	// A desert house with sandstone walls right to its edge stands on its floor, not on its roof.
	see("sandstone house", block(func(x, y, z int32) string {
		if min(x, z, 11-x, 9-z) == 0 || y == 0 || y == 7 {
			return "sandstone"
		}
		return ""
	}, 12, 8, 10), false, 0)
	// A world with hills all round, that stop just short of the edge.
	see("hills near the edge", block(func(x, y, z int32) string {
		in := min(x, z, 63-x, 63-z)
		if top := 5 + max(0, in-2)*2; y == top {
			return "grass_block"
		} else if y < top {
			return "dirt"
		}
		return ""
	}, 64, 70, 64), true, 5)
}

// TestFitHillsPieces does natural land a piece at a time, and puts it back.
func TestFitHillsPieces(t *testing.T) {
	fitWhole = 30
	defer func() { fitWhole = 320 }()
	TestFitHills(t)
}

// TestOldBig checks that a big build from before 0.15 doesn't show as changed.
func TestOldBig(t *testing.T) {
	dir := t.TempDir()
	a := &app{dir: dir, account: &Account{}}
	a.studio = openStudio(a)
	s := a.studio
	e := s.shelve(t, hillMap(t, 340, 40), "Bedrock")
	it := s.placed(t, e, 0, 0)
	it.Fit = 1
	it.Built = s.snap(s.world(), it)
	it.Built.Fit = false
	s.save()
	b := &app{dir: dir, account: &Account{}}
	b.studio = openStudio(b)
	it = b.studio.world().Items[0]
	if st := b.studio.status(b.studio.world(), it); st != "built" {
		t.Error("it shows as", st)
	}
}
