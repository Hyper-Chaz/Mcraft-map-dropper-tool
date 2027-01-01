package main

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
)

// croft makes a little farm to merge: rolling land with a lane down the middle, a cottage, a walled yard, a pond and trees,
// in a flat border of the kind a map saved from a flat world has.
func croft(t *testing.T, seed int64, w, d, border int32, high float64) *Model {
	t.Helper()
	b := newBld("Croft", seed)
	h := func(x, z int32) int32 {
		e := float64(min(x-border, z-border, w-1-border-x, d-1-border-z))
		if e < 0 {
			return 0
		}
		return int32(math.Round(smooth(0, 9, e)*high + (b.fbm(float64(x), float64(z), 23, 3)-.5)*5*smooth(0, 6, e)))
	}
	cottage, yard := Box{w/2 + 14, d/2 - 4, w/2 + 24, d/2 + 4, 0}, Box{w/2 - 34, d/2 - 8, w/2 - 16, d/2 + 8, 0}
	cy := h(cottage.X1+5, cottage.Z1+4)
	px, pz := float64(w/2+22), float64(d/2+26)
	py := h(int32(px), int32(pz)) - 1
	for x := int32(0); x < w; x++ {
		for z := int32(0); z < d; z++ {
			y := h(x, z)
			pond := math.Hypot(float64(x)-px, float64(z)-pz)
			if cottage.grow(2).has(x, z) {
				y = cy
			} else if pond < 11 {
				y = py
			}
			b.fill(x, -4, z, x, y-1, z, "dirt")
			b.set(x, y, z, "grass_block")
			in := x >= border && z >= border && x < w-border && z < d-border
			switch {
			case pond < 7:
				b.fill(x, y-1, z, x, y, z, "water")
				b.set(x, y-2, z, "sand")
			case in && abs32(x-w/2) <= 1:
				b.set(x, y, z, "dirt_path")
			case in && !cottage.grow(1).has(x, z) && b.rnd(x, 1, z) < .3:
				b.set(x, y+1, z, "short_grass")
			}
			if yard.has(x, z) && !yard.grow(-1).has(x, z) {
				b.set(x, y+1, z, "oak_fence")
			}
		}
	}
	b.box(cottage.X1, cy+1, cottage.Z1, cottage.X2, cy+5, cottage.Z2, "oak_planks", "hollow")
	b.sign(cottage.X1+5, cy+1, cottage.Z2+1, "south", "oak", "Home", false)
	for x := border + 6; x < w-border-5; x += 11 {
		for z := border + 6; z < d-border-5; z += 13 {
			if !cottage.grow(7).has(x, z) && !yard.grow(4).has(x, z) && abs32(x-w/2) > 6 && math.Hypot(float64(x)-px, float64(z)-pz) > 15 {
				b.tree("oak", x, h(x, z)+1, z, 0)
			}
		}
	}
	m, err := b.finish()
	if err != nil {
		t.Fatal(err)
	}
	for y := m.H - 1; y >= 0; y-- {
		if n := bare(m.V.States[m.V.At(0, y, 0)]); n == "grass_block" {
			m.Ground = y
			break
		}
	}
	return m
}

// fair checks a join for the things that would look wrong, or go wrong, in the game.
func (o *mergeOut) fair(t *testing.T, what string) {
	t.Helper()
	r := o.r
	u, err := lookOver(o.v, Box{0, 0, r.W - 1, r.D - 1, 0}, func() (*Volume, error) { return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	holes, leaks, cliffs, seams, cut := 0, 0, 0, 0, 0
	where := ""
	for c := int32(0); c < r.A; c++ {
		if o.own[c] == 0 {
			if u.g[c] != noGround {
				t.Errorf("%s: there's land where neither map has any", what)
				return
			}
			continue
		}
		if u.g[c] == noGround {
			holes++
			continue
		}
		x, z := c%r.W, c/r.W
		r.sides(c, func(d int32) {
			if o.own[d] == 0 {
				return
			}
			other := o.own[d] != o.own[c]
			if other {
				seams++
			}
			if other && u.g[d] != noGround && !u.made[c] && !u.made[d] && u.wl[c] == noGround && u.wl[d] == noGround && abs32(u.g[c]-u.g[d]) > 2 {
				cliffs++
			}
		})
		// Water has to be held in, as it was on its own map.
		for y := u.low; y <= u.top; y++ {
			if n := u.names[u.cell[(y-u.low)*u.A+c]]; n != "water" {
				continue
			}
			r.sides(c, func(d int32) {
				if o.own[d] == 0 || u.cell[(y-u.low)*u.A+d] != 0 {
					return
				}
				h := r.h[o.own[c]-1]
				if h.land[d] && h.u.At(d%r.W, y, d/r.W) == 0 && h.u.At(x, y, z) != 0 && o.own[d] == o.own[c] {
					return // it ran out there before too
				}
				leaks++
				where = fmt.Sprint(" at ", x+r.box.X1, " ", y, " ", z+r.box.Z1)
			})
		}
	}
	for i, h := range r.h {
		for n, k := range h.trees() {
			base := h.p.seeds[n].cols[0]
			if o.own[base] != int8(i+1) || len(k) < 12 {
				continue
			}
			// It's all there or all gone.
			most := 0
			for rise := int32(-20); rise <= 20; rise++ {
				foot, here := h.p.g[base]+1, false
				for y := foot; y < foot+3; y++ { // on a slope, its lowest log can be in the ground
					id, was := o.v.At(base%r.W, y+rise, base/r.W), h.cell(base, y)
					here = here || was != 0 && o.v.States[id] == h.u.States[was]
				}
				if !here {
					continue // its trunk isn't here
				}
				got, other := 0, 0
				for _, a := range k {
					x, z, y := a%h.p.A%r.W, a%h.p.A/r.W, a/h.p.A+h.p.low+rise
					if id := o.v.At(x, y, z); id != 0 && o.v.States[id] == h.u.States[h.p.cell[a]] {
						got++
					} else if id != 0 && (kindOf(o.v.States[id]) == kLeaf || kindOf(o.v.States[id]) == kLog) {
						other++ // it runs into the next tree, as they do in any wood
					}
				}
				if got > len(k)/4 {
					got += other
				}
				if most = max(most, got); most > len(k)*3/4 {
					break
				}
			}
			if most > len(k)/4 && most <= len(k)*3/4 {
				cut++
				where += fmt.Sprintf(" map %d, %d of %d blocks at %d, %d", i, most, len(k), base%r.W+r.box.X1, base/r.W+r.box.Z1)
			}
		}
	}
	t.Logf("%s: %d seam edges, %d cliffs, %d leaks, %d holes, %d cut trees. %s %s", what, seams, cliffs, leaks, holes, cut, o.say, o.warn)
	if holes > 0 || leaks > 0 || cut > 0 || cliffs*25 > seams {
		t.Errorf("%s: %d holes, %d leaks, %d cliffs in %d, %d cut trees:%s", what, holes, leaks, cliffs, seams, cut, where)
	}
}

// strides walks from one spot to another without jumping more than a block, and says whether it got there.
func (o *mergeOut) strides(from, to [2]int32, most int) bool {
	r := o.r
	tops := make([]int32, r.A)
	kinds := make([]uint8, len(o.v.States))
	for i, st := range o.v.States {
		if i > 0 {
			kinds[i] = kindOf(st)
		}
	}
	for c := range tops {
		tops[c] = noGround
	}
	eachBlock(o.v, func(x, y, z int32, id uint16, _ bool) {
		if k := kinds[id]; k == kLand || k == kMade && wayName.MatchString(bare(o.v.States[id])) {
			tops[z*r.W+x] = max(tops[z*r.W+x], y)
		}
	})
	a, b := r.col(from[0], from[1]), r.col(to[0], to[1])
	far := map[int32]int{a: 0}
	todo := []int32{a}
	for i := 0; i < len(todo); i++ {
		if c := todo[i]; c == b {
			return far[c] <= most
		} else if far[c] < most {
			r.sides(c, func(d int32) {
				x, z := d%r.W, d/r.W
				if _, ok := far[d]; ok || tops[d] == noGround || abs32(tops[d]-tops[c]) > 1 {
					return
				}
				n := strings.Contains(o.v.States[o.v.At(x, tops[d], z)].Name, "path") || strings.Contains(o.v.States[o.v.At(x, tops[d], z)].Name, "slab") || strings.Contains(o.v.States[o.v.At(x, tops[d], z)].Name, "dirt")
				if !n && d != b {
					return
				}
				far[d] = far[c] + 1
				todo = append(todo, d)
			})
		}
	}
	return false
}

func spotOf(k mergeClash) string { return fmt.Sprintf("at %d, %d", k.X, k.Z) }

func plainStudio(t *testing.T) *studio {
	a := &app{dir: t.TempDir(), account: &Account{}}
	a.studio = openStudio(a)
	return a.studio
}

func TestMerge(t *testing.T) {
	s := plainStudio(t)
	a := s.shelve(t, croft(t, 3, 130, 130, 14, 4), "Bedrock")
	b := s.shelve(t, croft(t, 8, 130, 120, 10, 7), "Bedrock")
	for _, c := range []struct {
		what    string
		x, z    int32
		rot     int
		lift    int32
		soft    int
		clashes bool
	}{
		{"end to end", 6, 96, 0, 0, 18, false},
		{"end to end, tight", 6, 96, 0, 0, 4, false},
		{"end to end, wide", -4, 84, 2, 0, 32, false},
		{"only the borders", 0, 118, 0, 0, 18, false},
		{"side by side", 92, 9, 1, 0, 18, false},
		{"corner to corner", 88, 80, 0, 0, 18, false},
		{"raised", 3, 90, 0, 6, 24, false},
		{"right on top", 8, 5, 0, 0, 18, true},
	} {
		w := s.world()
		w.Items = nil
		x, y := s.put(t, Source{Kind: "lib", ID: a.ID}, 0, 0, 0), s.put(t, Source{Kind: "lib", ID: b.ID}, c.x, c.z, c.rot)
		y.Lift = c.lift
		o, err := s.planMerge(x.ID, y.ID, 0, mergeAsk{Soft: c.soft, Paths: true}, false)
		if err != nil {
			t.Fatal(c.what, err)
		}
		if out := os.Getenv("MERGED"); out != "" {
			m, _ := o.model(true)
			p, _ := m.topImage()
			_ = os.WriteFile(out+strings.ReplaceAll(c.what, " ", "-")+".png", p, 0o644)
		}
		o.fair(t, c.what)
		if len(o.line) == 0 {
			t.Errorf("%s: there's no line to drag", c.what)
		}
		if c.clashes != (len(o.clashes) > 0) {
			t.Errorf("%s: %d buildings in the same spot", c.what, len(o.clashes))
		}
		for _, k := range o.clashes { // either one can be picked, and it's there whole
			for side := range 2 {
				o, err := s.planMerge(x.ID, y.ID, 0, mergeAsk{Soft: c.soft, Keep: []mergeKeep{{k.X, k.Z, side}}}, false)
				if err != nil {
					t.Fatal(err)
				}
				h := o.r.h[side]
				for i := range h.all {
					b := &h.all[i]
					if q := (Box{b.box.X1 + o.r.box.X1, b.box.Z1 + o.r.box.Z1, b.box.X2 + o.r.box.X1, b.box.Z2 + o.r.box.Z1, 0}); !q.within(k.Box) || b.fat == 0 {
						continue
					}
					for _, c := range b.cols {
						if y := h.p.g[c] + 1; h.fat[c] && h.cell(c, y) != 0 && o.v.States[o.v.At(c%o.r.W, y, c/o.r.W)] != h.u.States[h.cell(c, y)] {
							t.Fatalf("%s: building %d isn't all there", spotOf(k), side)
						}
					}
				}
				o.fair(t, c.what+", picked")
			}
		}
	}
}

func TestMergePath(t *testing.T) {
	s := plainStudio(t)
	a := s.shelve(t, croft(t, 3, 130, 130, 14, 4), "Bedrock")
	b := s.shelve(t, croft(t, 8, 130, 120, 10, 7), "Bedrock")
	x, y := s.put(t, Source{Kind: "lib", ID: a.ID}, 0, 0, 0), s.put(t, Source{Kind: "lib", ID: b.ID}, 14, 96, 0)
	o, err := s.planMerge(x.ID, y.ID, 0, mergeAsk{Soft: 18, Paths: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	from, to := [2]int32{65, 70}, [2]int32{79, 140}
	if len(o.paths) != 1 || !o.strides(from, to, 130) {
		t.Errorf("the lane isn't joined up: %v", o.paths)
	}
	if o, err = s.planMerge(x.ID, y.ID, 0, mergeAsk{Soft: 18}, false); err != nil || len(o.paths) != 0 || o.strides(from, to, 130) {
		t.Errorf("the lane was joined up when it wasn't wanted: %v", o.paths)
	}
	if o, err = s.planMerge(x.ID, y.ID, 0, mergeAsk{Soft: 18, Paths: true, Skip: [][2]int32{{o.r.in.X1 + 60, 112}}}, false); err != nil {
		t.Fatal(err)
	}
	if o, err = s.planMerge(x.ID, y.ID, 0, mergeAsk{Soft: 18, Links: []mergeLink{{65, 84, 79, 128}}}, false); err != nil || len(o.paths) != 1 || !o.paths[0].Mine || !o.strides(from, to, 130) {
		t.Errorf("the two spots weren't joined: %v", o.paths)
	}
	// Dragging the line moves it there.
	mid := o.line[0][len(o.line[0])/2]
	p := mergePin{FX: mid[0], FZ: mid[1], X: mid[0], Z: mid[1] + 9}
	if o, err = s.planMerge(x.ID, y.ID, 0, mergeAsk{Soft: 18, Pins: []mergePin{p}}, false); err != nil {
		t.Fatal(err)
	}
	near := 1e9
	for _, q := range o.line[0] {
		near = min(near, math.Hypot(q[0]-p.X, q[1]-p.Z))
	}
	if near > 4 {
		t.Errorf("the line is %.1f blocks from where it was dragged", near)
	}
	o.fair(t, "dragged")
}

func TestMergeKeep(t *testing.T) {
	s := plainStudio(t)
	ma, mb := croft(t, 3, 130, 130, 14, 4), croft(t, 8, 130, 120, 10, 7)
	a, b := s.shelve(t, ma, "Bedrock"), s.shelve(t, mb, "Bedrock")
	x, y := s.put(t, Source{Kind: "lib", ID: a.ID}, 0, 0, 0), s.put(t, Source{Kind: "lib", ID: b.ID}, 6, 90, 0)
	far := s.put(t, Source{Kind: "preset", ID: presets[0].ID, Size: 1, Seed: 1}, 400, 400, 0)
	x.Name, y.Name = "Oakend", "Millside"
	was := [2]Item{*x, *y}
	o, err := s.planMerge(x.ID, y.ID, 0, mergeAsk{Soft: 18, Paths: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	m, at := o.model(false)
	id, err := s.keepMerge(o.id)
	if err != nil {
		t.Fatal(err)
	}
	w := s.world()
	it := w.item(id)
	if len(w.Items) != 2 || it == nil || w.item(far.ID) == nil || it.Name != "Oakend and Millside" || !s.entry(it.Src.ID).Merge {
		t.Fatalf("the plan has %d builds: %+v", len(w.Items), it)
	}
	if it.X != at[0] || it.Z != at[2] || s.level(w, it)-it.Base != at[1] {
		t.Errorf("it's at %d, %d, %d and should be at %v", it.X, s.level(w, it)-it.Base, it.Z, at)
	}
	got, err := s.model(it.Src, 0)
	if err != nil {
		t.Fatal(err)
	}
	got.sameAs(t, m, "the saved map")
	if n := len(got.extras(0, 0, got.W-1, got.D-1)); n != 2 {
		t.Errorf("it has %d signs, not 2", n)
	}
	// Away from the join nothing has changed.
	wa, _ := got.win(0, 0, got.W-1, 40)
	for x := int32(0); x < ma.W; x++ {
		for z := int32(0); z < 40; z++ {
			for y := int32(0); y < ma.H; y++ {
				p, q := ma.V.States[ma.V.At(x, y, z)], wa.V.States[wa.At(x-it.X, y+s.level(w, &was[0])-was[0].Base-at[1], z-it.Z)]
				if p != q {
					t.Fatalf("%d, %d, %d was %v and is now %v", x, y, z, p, q)
				}
			}
		}
	}

	// It can be opened again and changed, even once it's been moved and turned.
	it.X, it.Z, it.Rot = it.X+50, it.Z-20, 1
	if err := s.measure(it); err != nil {
		t.Fatal(err)
	}
	old := it.Src.ID
	if o, err = s.planMerge(0, 0, id, mergeAsk{}, true); err != nil {
		t.Fatal(err)
	}
	if o.ask.Soft != 18 || len(o.paths) != 1 {
		t.Errorf("it's forgotten how it was merged: %+v", o.ask)
	}
	n, _ := o.model(false)
	got, err = s.model(it.Src, it.Rot)
	if err != nil {
		t.Fatal(err)
	}
	if got.W != n.W || got.D != n.D || got.H != n.H && abs32(got.H-n.H) > 3 {
		t.Errorf("turned, it's %d by %d, not %d by %d", n.W, n.D, got.W, got.D)
	}
	if _, err = s.keepMerge(o.id); err != nil {
		t.Fatal(err)
	}
	if it = w.item(id); it.Src.ID == old || s.entry(old) != nil || it.Rot != 0 || len(w.Items) != 2 {
		t.Errorf("the change wasn't kept: %+v", it)
	}
	// And taken apart.
	it.X, it.Z = it.X-50, it.Z+20
	if err := s.splitMerge(id); err != nil {
		t.Fatal(err)
	}
	if len(w.Items) != 3 || s.entry(a.ID) == nil || s.entry(b.ID) == nil || slices.ContainsFunc(s.lib, func(e *Entry) bool { return e.Merge }) {
		t.Errorf("split, there are %d builds and %d library maps", len(w.Items), len(s.lib))
	}
	for i := range was {
		it := w.item(was[i].ID)
		if it == nil || it.Rot != 1 || it.W != was[i].D || it.D != was[i].W {
			t.Errorf("%s came back as %+v", was[i].Name, it)
		}
	}
}

// TestMergeBuild builds a merged map in a pretend world where one of the two was already standing, then takes it out.
func TestMergeBuild(t *testing.T) {
	h := startHost(t)
	h.snowKingdom(130)
	h.land = true
	before := h.copyBlocks()
	s := testStudio(t, h)
	a, b := s.shelve(t, croft(t, 3, 110, 100, 12, 4), "Bedrock"), s.shelve(t, croft(t, 8, 110, 100, 10, 6), "Bedrock")
	up := func(what string) {
		t.Helper()
		if q := s.answer(t, answers{}); q != "" || s.short != nil || s.clashed != nil {
			t.Fatal(what, q, s.short, s.clashed)
		}
		s.compare(t, h, before)
	}
	x := s.placed(t, a, -60, -100)
	up("the first map alone")
	y := s.placed(t, b, -52, -28)
	o, err := s.planMerge(x.ID, y.ID, 0, mergeAsk{Soft: 18, Paths: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.keepMerge(o.id)
	if err != nil {
		t.Fatal(err)
	}
	up("merged")
	w := s.world()
	if it := w.item(id); it == nil || s.status(w, it) != "built" || len(w.Items) != 1 {
		t.Errorf("it isn't marked as built: %+v", it)
	}
	s.away(id)
	up("taken out")
	h.matches(t, "taken out", before)
	// Undone, it's all there again, and can still be split.
	s.undo(t)
	w = s.world()
	if len(w.Items) != 1 {
		t.Fatalf("there are %d builds on the plan", len(w.Items))
	}
	s.compare(t, h, before)
	if err := s.splitMerge(w.Items[0].ID); err != nil {
		t.Fatal(err)
	}
	if len(w.Items) != 2 {
		t.Fatalf("split, there are %d builds on the plan", len(w.Items))
	}
}

// TestMergeLeft merges over a map that's in the world already, then splits them before anything's been built.
func TestMergeLeft(t *testing.T) {
	s := plainStudio(t)
	a, b := s.shelve(t, croft(t, 3, 110, 100, 12, 4), "Bedrock"), s.shelve(t, croft(t, 8, 110, 100, 10, 6), "Bedrock")
	x, y := s.placed(t, a, 0, 0), s.placed(t, b, 6, 70)
	w := s.world()
	x.Built = s.snap(w, x)
	o, err := s.planMerge(x.ID, y.ID, 0, mergeAsk{Soft: 18}, false)
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.keepMerge(o.id)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Items) != 1 || len(w.Left) != 1 || len(w.Gone) != 1 {
		t.Fatalf("%d on the plan, %d left over, %d to clear", len(w.Items), len(w.Left), len(w.Gone))
	}
	if err := s.splitMerge(id); err != nil {
		t.Fatal(err)
	}
	if it := w.item(x.ID); it == nil || s.status(w, it) != "built" || len(w.Items) != 2 || len(w.Left) != 0 || len(w.Gone) != 0 {
		t.Errorf("it didn't come back as it stands: %+v, %d left over, %d to clear", it, len(w.Left), len(w.Gone))
	}
}
