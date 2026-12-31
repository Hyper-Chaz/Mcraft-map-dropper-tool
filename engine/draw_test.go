package main

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

// drawLand is a piece of natural land, or flat grass, to draw on. Its middle is at 0, 0.
func drawLand(t *testing.T, biome string, n int32, hills float64) *Volume {
	v := newVolume()
	id := func(n string) uint16 {
		st, ok := chosen(n)
		if !ok {
			t.Fatal(n)
		}
		return v.intern(st)
	}
	grass, dirt, rock, bed := id("grass_block"), id("dirt"), id("stone"), id("bedrock")
	if biome == "flat" {
		for x := -n; x <= n; x++ {
			for z := -n; z <= n; z++ {
				v.Set(x, -61, z, grass)
				v.Set(x, -62, z, dirt)
				v.Set(x, -63, z, dirt)
				v.Set(x, -64, z, bed)
			}
		}
		return v
	}
	m, err := makeSource(Source{Kind: "biome", ID: biome, W: 2*n + 1, D: 2*n + 1, Hills: hills, Seed: 5})
	if err != nil {
		t.Fatal(err)
	}
	w, err := m.win(0, 0, m.W-1, m.D-1)
	if err != nil {
		t.Fatal(err)
	}
	for x := int32(0); x < m.W; x++ {
		for z := int32(0); z < m.D; z++ {
			ground := false
			for y := m.H - 1; y >= 0; y-- {
				if i := w.At(x, y, z); i != 0 {
					st := w.V.States[i]
					ground = ground || kindOf(st) == kLand
					if st.Pass != passSkip {
						v.put(x-n, 60+y-m.Ground, z-n, v.intern(st), wetAt(w.V, x, y, z))
					}
				} else if ground {
					v.Set(x-n, 60+y-m.Ground, z-n, rock)
				}
			}
			for y := int32(30); y < 60-m.Ground; y++ {
				v.Set(x-n, y, z-n, rock)
			}
		}
	}
	return v
}

// after is the land with a drawn line built on it.
func after(have *Volume, o *laid, b Box) *Model {
	v := newVolume()
	v.Name, v.Format = "Drawn", "World"
	lo, hi := int32(400), int32(-65)
	set := func(x, y, z int32, st State, wet bool) {
		if b.has(x, z) && y > -65 {
			lo, hi = min(lo, y), max(hi, y)
			v.put(x-b.X1, y+64, z-b.Z1, v.intern(st), wet)
		}
	}
	eachBlock(have, func(x, y, z int32, id uint16, wet bool) {
		if o.to.At(x, y, z) == 0 {
			set(x, y, z, have.States[id], wet)
		}
	})
	eachBlock(o.to, func(x, y, z int32, id uint16, wet bool) {
		if st := o.to.States[id]; st.Name != digName {
			set(x, y, z, st, wet)
		}
	})
	lo = max(lo, hi-120)
	return &Model{Name: "Drawn", V: v.moved([3]int32{0, lo + 64, 0}, [3]int32{b.X2 - b.X1, hi + 64, b.Z2 - b.Z1}, 0), W: b.X2 - b.X1 + 1, H: hi - lo + 1, D: b.Z2 - b.Z1 + 1}
}

func wiggle(n int, f func(t float64) (float64, float64)) (l [][2]float64) {
	for i := 0; i <= n; i++ {
		x, z := f(float64(i) / float64(n))
		l = append(l, [2]float64{x, z})
	}
	return
}

var drawShapes = map[string][][2]float64{
	"s":    wiggle(60, func(t float64) (float64, float64) { return -100 + 200*t, 34 * math.Sin(t*6.3) }),
	"diag": wiggle(60, func(t float64) (float64, float64) { return -90 + 180*t, -80 + 150*t + 14*math.Sin(t*9) }),
	"ring": wiggle(80, func(t float64) (float64, float64) {
		a := t * 2 * math.Pi
		r := 62 + 12*math.Sin(3*a+1)
		return r * math.Cos(a), r * .85 * math.Sin(a)
	}),
	"long diag": wiggle(50, func(t float64) (float64, float64) { return -85 + 168*t, -80 + 158*t + 2.500*math.Sin(t*9) }),
	"bend":      {{-80, -50}, {-20, -50}, {-10, -40}, {-10, 30}, {0, 44}, {70, 44}},
}

// TestDrawPictures writes a drawn line as a scene for tools/ray.c: RAY=file ASK='{"kind":"road",...}' SHAPE=s LAND=flat
func TestDrawPictures(t *testing.T) {
	if os.Getenv("RAY") == "" || os.Getenv("ASK") == "" {
		t.Skip()
	}
	var q drawAsk
	if err := json.Unmarshal([]byte(os.Getenv("ASK")), &q); err != nil {
		t.Fatal(err)
	}
	if q.Pts == nil {
		q.Pts = drawShapes[os.Getenv("SHAPE")]
		q.Loop = os.Getenv("SHAPE") == "ring"
	}
	land, hills, _ := strings.Cut(os.Getenv("LAND"), ":")
	h := 1.0
	if hills != "" {
		_ = json.Unmarshal([]byte(hills), &h)
	}
	floor := int32(-63)
	have := drawLand(t, land, 128, h)
	o, err := planDraw(q, have, floor)
	if err != nil {
		t.Fatal(err)
	}
	m := after(have, o, Box{-128, -128, 128, 128, 0})
	n := 0
	eachBlock(o.to, func(_, _, _ int32, _ uint16, _ bool) { n++ })
	if err := os.WriteFile(os.Getenv("RAY"), m.forRay(4), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Log("SIZE", m.W, m.H, m.D, o.say, o.warn, n, "blocks")
	var pts []int32
	for _, p := range o.line {
		pts = append(pts, int32(p[2]))
	}
	t.Log(pts)
	low := int32(400)
	eachBlock(have, func(_, y, _ int32, _ uint16, _ bool) { low = min(low, y) })
	eachBlock(o.to, func(_, y, _ int32, _ uint16, _ bool) { low = min(low, y) })
	hi := int32(-64)
	eachBlock(have, func(_, y, _ int32, _ uint16, _ bool) { hi = max(hi, y) })
	eachBlock(o.to, func(_, y, _ int32, id uint16, _ bool) {
		if o.to.States[id].Name != digName {
			hi = max(hi, y)
		}
	})
	for k, l := range o.marks {
		for i := range l {
			l[i][1] -= max(low, hi-120)
		}
		t.Log("MARK", k, l)
	}
}

// rails follows a track from its start, joining each rail to the next the way the game does.
func followRails(t *testing.T, o *laid, from [3]int32) (n int, end [3]int32) {
	t.Helper()
	type rail struct {
		dir   int
		name  string
		on    bool
		under string
	}
	get := func(p [3]int32) *rail {
		id := o.to.At(p[0], p[1], p[2])
		if id == 0 || !strings.HasSuffix(o.to.States[id].Name, "rail") {
			return nil
		}
		st := o.to.States[id]
		k := propsOf(st.Props)
		var d int
		_ = json.Unmarshal([]byte(k["rail_direction"]), &d)
		u := ""
		if i := o.to.At(p[0], p[1]-1, p[2]); i != 0 {
			u = bare(o.to.States[i])
		}
		return &rail{d, bare(st), k["rail_data_bit"] == "true" || k["rail_data_bit"] == "1", u}
	}
	// where each end of a rail leads: x, z, and how much higher
	ends := [][2][3]int32{{{0, 0, -1}, {0, 0, 1}}, {{1, 0, 0}, {-1, 0, 0}}, {{1, 1, 0}, {-1, 0, 0}}, {{-1, 1, 0}, {1, 0, 0}}, {{0, 1, -1}, {0, 0, 1}}, {{0, 1, 1}, {0, 0, -1}}, {{0, 0, 1}, {1, 0, 0}}, {{0, 0, 1}, {-1, 0, 0}}, {{0, 0, -1}, {-1, 0, 0}}, {{0, 0, -1}, {1, 0, 0}}}
	joins := func(p, q [3]int32) bool { // does p have an end that meets an end of q
		a, b := get(p), get(q)
		if a == nil || b == nil {
			return false
		}
		for _, e := range ends[a.dir] {
			for _, f := range ends[b.dir] {
				if p[0]+e[0] == q[0] && p[2]+e[2] == q[2] && q[0]+f[0] == p[0] && q[2]+f[2] == p[2] && p[1]+e[1] == q[1]+f[1] {
					return true
				}
			}
		}
		return false
	}
	seen := map[[3]int32]bool{from: true}
	at, plain := from, 0
	if r := get(from); r == nil || r.name != "golden_rail" || r.on {
		t.Fatalf("the first rail is %+v", r)
	}
	for n = 1; ; n++ {
		var next [][3]int32
		for _, d := range railWays {
			for dy := int32(-1); dy <= 1; dy++ {
				if q := ([3]int32{at[0] + d[0], at[1] + dy, at[2] + d[1]}); !seen[q] && joins(at, q) {
					next = append(next, q)
				}
			}
		}
		if len(next) == 0 {
			return n, at
		}
		if len(next) > 1 {
			t.Fatalf("the track forks at %v", at)
		}
		at = next[0]
		seen[at] = true
		r := get(at)
		if r.on && r.under != "redstone_block" {
			t.Errorf("nothing powers the rail at %v", at)
		}
		if plain++; r.on {
			plain = 0
		}
		if plain > 14 {
			t.Errorf("no push for %d rails by %v", plain, at)
		}
		for h := int32(1); h <= 2; h++ { // room for a rider
			if id := o.to.At(at[0], at[1]+h, at[2]); id != 0 && o.to.States[id].Name != digName {
				t.Errorf("%s is in the way at %v", o.to.States[id].Name, at)
			}
		}
	}
}

// TestDrawTracks checks that every rail joins the next, all the way from one station to the other.
func TestDrawTracks(t *testing.T) {
	for _, land := range []string{"flat", "meadow", "mountains"} {
		have := drawLand(t, land, 128, 1.6)
		for shape, pts := range drawShapes {
			for _, q := range []drawAsk{{Kind: "rail", Style: "Country railway"}, {Kind: "rail", Style: "Timber trestle"}, {Kind: "coaster", Style: "Red steel"}, {Kind: "coaster", Style: "Old timber", Wide: 1}, {Kind: "coaster", Style: "Night flight", Wide: 2}} {
				q.Pts, q.Loop, q.Lamps = pts, shape == "ring", true
				o, err := planDraw(q, have, -63)
				if err != nil {
					t.Errorf("%s %s %s: %v", land, shape, q.Kind, err)
					continue
				}
				all := 0
				eachBlock(o.to, func(_, _, _ int32, id uint16, _ bool) {
					if strings.HasSuffix(o.to.States[id].Name, "rail") {
						all++
					}
				})
				if n, end := followRails(t, o, o.carts[0]); n != all {
					t.Errorf("%s %s %s %s: only %d of %d rails join up, as far as %v", land, shape, q.Kind, q.Style, n, all, end)
				}
			}
		}
	}
}

// TestDraw builds each kind of line on natural land, checks every block, and takes it back.
func TestDraw(t *testing.T) {
	for _, world := range []string{"hills", "flat"} {
		h := startHost(t)
		if world == "flat" {
			h.flatten(120)
			h.land = true
		} else {
			h.hills(t, 110)
		}
		before := h.copyBlocks()
		s := testStudio(t, h)
		if world == "hills" {
			s.world().Flat = false
		}
		l := s.a.bot.live
		for ready := false; !ready; time.Sleep(50 * time.Millisecond) { // the first land takes a moment to come
			l.mu.Lock()
			ready = len(l.want) > 0
			l.mu.Unlock()
		}
		for _, q := range []drawAsk{{Kind: "coaster", Style: "Red steel", Wide: 1}, {Kind: "road", Style: "Country lane", Wide: 5}, {Kind: "river", Style: "Quiet stream", Wide: 7}, {Kind: "wall", Style: "Grey castle", Wide: 1, Gate: true},
			{Kind: "road", Style: "Modern road", Wide: 9}, {Kind: "river", Style: "Rocky river", Wide: 9}, {Kind: "wall", Style: "Timber stockade", Wide: 1, Gate: true}, {Kind: "wall", Style: "Garden wall", Wide: 1, Gate: true}, {Kind: "rail", Style: "Country railway"}} {
			if other := q.Style == "Modern road" || q.Style == "Rocky river" || q.Style == "Timber stockade" || q.Style == "Garden wall" || q.Kind == "rail"; other != (world == "flat") {
				continue
			}
			q.Lamps, q.Pts, q.Loop = true, wiggle(40, func(u float64) (float64, float64) { return -60 + 120*u, 14 + 24*math.Sin(u*5) }), false
			k, err := s.planLine(t.Context(), q)
			if err != nil {
				t.Fatal(world, q.Kind, err)
			}
			if err := s.buildLine(q); err != nil {
				t.Fatal(err)
			}
			if e := s.wait(t); e != "" {
				t.Fatal(world, q.Kind, e)
			}
			want := map[[3]int32]string{}
			for p, v := range before {
				want[p] = v
			}
			eachBlock(k.o.to, func(x, y, z int32, id uint16, _ bool) {
				if st := k.o.to.States[id]; st.Name == digName {
					delete(want, [3]int32{x, y, z})
				} else {
					want[[3]int32{x, y, z}] = st.Name + st.Props
				}
			})
			h.matches(t, world+" "+q.Kind+" "+q.Style+", "+k.o.say, want)
			undo := s.did.Undo
			s.tool(t, areaAsk{Do: "undo", ID: undo})
			h.matches(t, "undoing the "+q.Kind, before)
			if t.Failed() {
				t.FailNow()
			}
		}
	}
}

// TestDrawFaults looks for things left hanging, water getting out, and places that can't be walked to. The land's own
// faults don't count.
func TestDrawFaults(t *testing.T) {
	for _, land := range []string{"flat", "meadow"} {
		have := drawLand(t, land, 128, 1.5)
		b := Box{-90, -90, 90, 90, 0}
		look := func(o *laid) map[string]bool {
			m := after(have, o, b)
			m.from = [3]int32{b.X1, 0, b.Z1}
			m.Ground = 0
			out := map[string]bool{}
			for _, x := range inspect(m) {
				if !strings.Contains(x, "blocks of floor") && !strings.HasPrefix(x, "seagrass") {
					out[x] = true
				}
			}
			return out
		}
		was := look(&laid{to: newVolume()})
		for _, q := range []drawAsk{{Kind: "road", Style: "Country lane", Wide: 5}, {Kind: "road", Style: "Cobbled street", Wide: 5}, {Kind: "road", Style: "Modern road", Wide: 9}, {Kind: "river", Style: "Quiet stream", Wide: 7}, {Kind: "river", Style: "Rocky river", Wide: 15}, {Kind: "wall", Style: "Grey castle", Wide: 1, Gate: true}, {Kind: "wall", Style: "Desert fort", Wide: 2, Gate: true},
			{Kind: "wall", Style: "Timber stockade", Wide: 1, Gate: true}, {Kind: "wall", Style: "Garden wall", Wide: 1, Gate: true}, {Kind: "rail", Style: "Country railway"}, {Kind: "rail", Style: "Timber trestle"}, {Kind: "coaster", Style: "Red steel", Wide: 1}, {Kind: "coaster", Style: "Old timber", Wide: 0}} {
			q.Lamps, q.Pts = true, wiggle(40, func(u float64) (float64, float64) { return -70 + 140*u, 4 + 24*math.Sin(u*5) })
			o, err := planDraw(q, have, -63)
			if err != nil {
				t.Fatal(land, q.Kind, err)
			}
			n := 0
			for x := range look(o) {
				if !was[x] {
					if n++; n < 7 {
						t.Errorf("%s %s: %s", land, q.Style, x)
					}
				}
			}
			if n > 6 {
				t.Errorf("%s %s: %d faults in all", land, q.Style, n)
			}
		}
	}
}
