package main

import (
	"math"
	"math/rand"
	"testing"
)

// byHand draws a line through some corners the way a finger does: it wobbles, bows, and cuts the corners a little.
func byHand(seed int64, wobble float64, c ...[2]float64) (out [][2]float64) {
	r := rand.New(rand.NewSource(seed))
	for k := 1; k < len(c); k++ {
		a, b := c[k-1], c[k]
		long := apart(a, b)
		dx, dz := (b[0]-a[0])/long, (b[1]-a[1])/long
		bow, p1, p2 := (r.Float64()-.5)*2*wobble*long, r.Float64()*6, r.Float64()*6
		for t := 0.0; t < 1; t += 2.2 / long {
			o := bow*4*t*(1-t) + wobble*long*.35*(math.Sin(t*9+p1)-math.Sin(p1)*(1-t)-math.Sin(9+p1)*t) + .25*math.Sin(t*long/2.5+p2)
			out = append(out, [2]float64{a[0] + dx*t*long - dz*o, a[1] + dz*t*long + dx*o})
		}
	}
	x, z := make([]float64, len(out)), make([]float64, len(out))
	for i, a := range out {
		x[i], z[i] = a[0], a[1]
	}
	x, z = blur(x, 1.2, false), blur(z, 1.2, false)
	for i := range out {
		out[i] = [2]float64{x[i], z[i]}
	}
	return append(out, c[len(c)-1])
}

// square2 is how much of a line runs exactly along the blocks, in per cent.
func square2(l *lane) int {
	n := 0
	for i := 1; i < l.n(); i++ {
		if math.Abs(l.x[i]-l.x[i-1]) < 1e-6 || math.Abs(l.z[i]-l.z[i-1]) < 1e-6 {
			n++
		}
	}
	return 100 * n / (l.n() - 1)
}

func TestStraighten(t *testing.T) {
	try := func(pts [][2]float64, loop bool) *lane {
		q := drawAsk{Kind: "road", Wide: 5, Pts: pts, Loop: loop}
		l, err := trace(q, q.softness())
		if err != nil {
			t.Fatal(err)
		}
		far := 0.0 // it stays near where it was drawn
		for i := range l.x {
			d := math.Inf(1)
			for _, p := range pts {
				d = min(d, math.Hypot(p[0]-l.x[i], p[1]-l.z[i]))
			}
			far = max(far, d)
		}
		if far > 17 {
			t.Errorf("it strays %.1f blocks from the line", far)
		}
		return l
	}
	worst := map[string]int{"straight": 100, "corner": 100, "square": 100}
	for seed := range int64(300) {
		for _, tilt := range []float64{0, 3, 6} {
			long := 40 + float64(seed%5)*50
			a := tilt * math.Pi / 180
			l := try(byHand(seed, .02, [2]float64{-9.3, 4.1}, [2]float64{-9.3 + long*math.Cos(a), 4.1 + long*math.Sin(a)}), false)
			if p := square2(l); p < 100 && !(tilt == 6 && long > 200) {
				worst["straight"] = min(worst["straight"], p)
				if seed < 60 {
					t.Errorf("seed %d, %v long, tilted %v: only %d%% is straight", seed, long, tilt, p)
				}
			}
		}
		worst["corner"] = min(worst["corner"], square2(try(byHand(seed, .02, [2]float64{-60, 2}, [2]float64{30, 5}, [2]float64{34, 90}), false)))
		worst["square"] = min(worst["square"], square2(try(byHand(seed, .015, [2]float64{-60, -50}, [2]float64{60, -47}, [2]float64{58, 50}, [2]float64{-62, 52}, [2]float64{-60, -50}), true)))
	}
	t.Log(worst)
	if worst["corner"] < 60 || worst["square"] < 60 {
		t.Error("corners stop it seeing the straights:", worst)
	}
	// What's meant to bend still bends.
	for name, f := range map[string]func(u float64) (float64, float64){
		"ring":      func(u float64) (float64, float64) { return 60 * math.Cos(6.283*u), 60 * math.Sin(6.283*u) },
		"wide ring": func(u float64) (float64, float64) { return 150 * math.Cos(6.283*u), 150 * math.Sin(6.283*u) },
		"small arc": func(u float64) (float64, float64) { return 30 * math.Cos(2.5*u), 30 * math.Sin(2.5*u) },
		"wide arc":  func(u float64) (float64, float64) { return 160 * math.Cos(1.5*u), 160 * math.Sin(1.5*u) },
		"waves":     func(u float64) (float64, float64) { return -90 + 180*u, 22 * math.Sin(u*12) },
	} {
		pts := wiggle(140, f)
		p := evenly(pts, name == "ring" || name == "wide ring", 1)
		s := straighten(p, name == "ring" || name == "wide ring")
		off := 0.0
		for _, a := range s {
			d := math.Inf(1)
			for _, b := range p {
				d = min(d, apart(a, b))
			}
			off = max(off, d)
		}
		t.Logf("%s: moves %.1f blocks at most", name, off)
		if off > 2 && name != "waves" || off > 4 {
			t.Errorf("%s was meant to bend, and moved %.1f blocks", name, off)
		}
	}
}

// TestStraightEdges checks that the edges of an angled straight step evenly: moved along by one step, it's the same again.
func TestStraightEdges(t *testing.T) {
	have := newVolume()
	st, _ := chosen("grass_block")
	g := have.intern(st)
	for x := int32(-90); x <= 90; x++ {
		for z := int32(-90); z <= 90; z++ {
			have.Set(x, 0, z, g)
		}
	}
	for _, w := range squarest[:6] {
		for wide := 3; wide <= 11; wide += 2 {
			k := 50 / math.Hypot(w[0], w[1])
			q := drawAsk{Kind: "road", Wide: wide, Pts: [][2]float64{{.5 - w[1]*k, .5 - w[0]*k}, {.5 + w[1]*k, .5 + w[0]*k}}}
			l, err := trace(q, q.softness())
			if err != nil {
				t.Fatal(err)
			}
			s, err := survey(q, l, have, -63)
			if err != nil {
				t.Fatal(err)
			}
			for _, half := range []float64{float64(wide) / 2, float64(wide)/2 + 1} {
				in := func(x, z int32) bool { c := s.col(x, z); return c >= 0 && s.near[c] >= 0 && float64(s.far[c]) <= half }
				odd, gaps := 0, 0
				for x := int32(-20); x <= 20; x++ {
					for z := int32(-20); z <= 20; z++ {
						post := func(x, z int32) bool {
							c := s.col(x, z)
							return s.far[c] > float32(wide)/2 && (s.far[c] <= float32(wide)/2+1 || s.elbow(x, z, float64(wide)/2))
						}
						for _, k := range []int32{1, -1} { // two posts that only touch at a corner
							if post(x, z) && post(x+1, z+k) && !post(x+1, z) && !post(x, z+k) {
								gaps++
							}
						}
						if in(x, z) != in(x+int32(w[1]), z+int32(w[0])) || in(x, z) != in(-x, -z) {
							odd++
						}
					}
				}
				if gaps > 0 {
					t.Errorf("%v in %v, %d wide: %d gaps in the railing", w[0], w[1], wide, gaps)
				}
				if odd > 0 {
					t.Errorf("%v in %v, %d wide: %d columns out of step at %.1f", w[0], w[1], wide, odd, half)
				}
			}
		}
	}
}
