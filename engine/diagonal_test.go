package main

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// ravine is flat grass with a deep, wet gorge across the middle.
func ravine(t *testing.T) *Volume {
	v := newVolume()
	id := func(n string) uint16 { st, _ := chosen(n); return v.intern(st) }
	grass, rock, water := id("grass_block"), id("stone"), id("water")
	for x := int32(-110); x <= 110; x++ {
		for z := int32(-110); z <= 110; z++ {
			top := int32(0)
			if x > -24 && x < 24 {
				top = -14
			}
			for y := int32(-22); y < top; y++ {
				v.Set(x, y, z, rock)
			}
			v.Set(x, top, z, grass)
			for y := top + 1; y <= -10 && top < -10; y++ {
				v.Set(x, y, z, water)
			}
		}
	}
	return v
}

// walker goes about on what's been built, the way a player does.
type walker struct {
	at   func(x, y, z int32) string
	step float64
}

// fill is what part of a block's height is solid, and whether it fills the block from side to side.
func fill(n string) (lo, hi float64, wide bool) {
	b := n
	if i := strings.IndexByte(n, '['); i >= 0 {
		b = n[:i]
	}
	switch {
	case b == "" || hasAny(b, "water", "lantern", "torch", "rail", "button", "_grass", "fern", "flower", "poppy", "dandelion", "vine", "leaf_litter", "petals", "daisy", "bluet", "bush", "tulip", "lily", "allium", "cornflower", "banner"):
		return 0, 0, false
	case strings.HasSuffix(b, "_fence") || strings.HasSuffix(b, "_wall") || strings.HasSuffix(b, "_bars"):
		return 0, 1.5, false
	case hasAny(b, "_slab"):
		if strings.Contains(n, "top") {
			return .5, 1, true
		}
		return 0, .5, true
	}
	return 0, 1, true
}

// on finds where someone would stand in a column, coming from a height.
func (w walker) on(x, z int32, from float64) (float64, bool) {
	clear := func(a, b float64) bool {
		for y := int32(math.Floor(a)) - 1; float64(y) < b; y++ {
			if lo, hi, _ := fill(w.at(x, y, z)); hi > 0 && float64(y)+lo < b-.01 && float64(y)+hi > a+.01 {
				return false
			}
		}
		return true
	}
	for y := int32(math.Floor(from + w.step)); y > -30; y-- {
		if _, hi, _ := fill(w.at(x, y, z)); hi > 0 {
			if t := float64(y) + hi; t <= from+w.step+.01 && clear(t, max(t, from)+1.8) {
				return t, true
			} else if t > from+w.step+.01 || t > from-3 {
				return 0, false
			}
		} else if strings.HasPrefix(w.at(x, y, z), "water") {
			return float64(y), true
		}
	}
	return -30, true
}

// TestDiagonalWalks walks along roads, bridges and walls that go diagonally: they have to be wide enough, and have no gaps
// to fall through.
func TestDiagonalWalks(t *testing.T) {
	have := ravine(t)
	tilts := map[string][2]float64{"square": {1, 0}, "diagonal": {1, 1}, "other diagonal": {1, -1}, "one in two": {2, 1}, "one in three": {3, -1}, "bends": {1, 0}, "sharp bends": {1, 1}}
	var asks []drawAsk
	for _, st := range []string{"Country lane", "Cobbled street", "Modern road"} {
		for _, w := range []int{3, 5, 9} {
			asks = append(asks, drawAsk{Kind: "road", Style: st, Wide: w, Lamps: true})
		}
	}
	for _, st := range []string{"Grey castle", "Desert fort", "Timber stockade"} {
		for w := range 3 {
			asks = append(asks, drawAsk{Kind: "wall", Style: st, Wide: w, Lamps: true})
		}
	}
	for tilt, d := range tilts {
		for _, q := range asks {
			name := fmt.Sprintf("%s, %s, %d", tilt, q.Style, q.Wide)
			k := 75 / math.Hypot(d[0], d[1])
			q.Pts = [][2]float64{{.5 - d[0]*k, .5 - d[1]*k}, {.5 + d[0]*k, .5 + d[1]*k}}
			if strings.HasSuffix(tilt, "bends") {
				q.Pts = wiggle(60, func(u float64) (float64, float64) {
					return -70 + 140*u, map[string]float64{"bends": 9, "sharp bends": 14}[tilt] * math.Sin((u-.5)*map[string]float64{"bends": 14, "sharp bends": 22}[tilt])
				})
			}
			o, err := planDraw(q, have, -63)
			if err != nil {
				t.Fatal(name, err)
			}
			at := func(x, y, z int32) string {
				v, id := o.to, o.to.At(x, y, z)
				if id == 0 {
					v, id = have, have.At(x, y, z)
				}
				if id == 0 || v.States[id].Name == digName {
					return ""
				}
				return bare(v.States[id]) + "[" + v.States[id].Props
			}
			w := walker{at, .6} // jumping off is up to them
			// Walk out from the middle of the gorge, along what's been built.
			n := len(o.line)
			mid := o.line[n/2]
			x0, z0 := int32(math.Floor(mid[0])), int32(math.Floor(mid[1]))
			top := -999.0
			if q.Style == "Timber stockade" { // the walk is behind it
				ax, az := o.line[n/2+2][0]-o.line[n/2-2][0], o.line[n/2+2][1]-o.line[n/2-2][1]
				l := math.Hypot(ax, az)
				x0, z0 = int32(math.Floor(mid[0]+az/l*1.7)), int32(math.Floor(mid[1]-ax/l*1.7))
			}
			for y := int32(60); y > -20; y-- {
				if _, hi, _ := fill(at(x0, y, z0)); hi > 0 {
					top = float64(y) + hi
					break
				}
			}
			type spot struct{ x, z int32 }
			seen := map[spot]float64{{x0, z0}: top}
			todo := []spot{{x0, z0}}
			falls, over := map[spot]bool{}, map[spot]spot{}
			reach := 0.0
			for len(todo) > 0 {
				p := todo[0]
				todo = todo[1:]
				h := seen[p]
				for dx := int32(-1); dx <= 1; dx++ {
					for dz := int32(-1); dz <= 1; dz++ {
						r := spot{p.x + dx, p.z + dz}
						if _, ok := seen[r]; ok || r.x < -22 || r.x > 22 { // only over the gorge
							continue
						}
						if dx != 0 && dz != 0 { // squeezing past a corner
							tight := false
							for _, c := range []spot{{p.x + dx, p.z}, {p.x, p.z + dz}} {
								for _, y := range []float64{h + .1, h + 1.1} {
									yy := int32(math.Floor(y))
									if lo, hi, wide := fill(at(c.x, yy, c.z)); wide && float64(yy)+lo < y+.5 && float64(yy)+hi > h+w.step {
										tight = true
									}
								}
							}
							if tight {
								continue
							}
						}
						if f, ok := w.on(r.x, r.z, h); ok {
							if f < h-3 {
								falls[r], over[r] = true, p
								continue
							}
							seen[r] = f
							todo = append(todo, r)
							reach = max(reach, math.Abs(float64(r.x)))
						}
					}
				}
			}
			if reach < 20 {
				t.Errorf("%s: can only walk %.0f blocks along it", name, reach)
			}
			if len(falls) > 0 {
				for r := range falls {
					col := func(p spot) (l string) {
						for y := int32(12); y > -20; y-- {
							if n := at(p.x, y, p.z); n != "" && len(l) < 160 {
								l += fmt.Sprintf(" %d:%s", y, n)
							}
						}
						return
					}
					p := over[r]
					t.Errorf("%s: %d places to fall off, such as %v from %v at %v\n   from%s\n   to%s\n   beside%s\n   beside%s", name, len(falls), r, p, seen[p], col(p), col(r), col(spot{p.x, r.z}), col(spot{r.x, p.z}))
					break
				}
			}
			// How much room there is from side to side, all the way along.
			thin := 99.0
			for i := 2; i < n-2; i++ {
				x, z := o.line[i][0], o.line[i][1]
				tower := false
				for _, m := range o.marks["tower"] {
					tower = tower || math.Hypot(float64(m[0])+.5-x, float64(m[2])+.5-z) < 10
				}
				if math.Abs(x) > 18 || tower {
					continue
				}
				ax, az := o.line[i+2][0]-o.line[i-2][0], o.line[i+2][1]-o.line[i-2][1]
				l := math.Hypot(ax, az)
				if q.Style == "Timber stockade" {
					x, z = x+az/l*2.12, z-ax/l*2.12
				}
				room := 0.0
				for _, side := range []float64{-1, 1} {
					for off := .05; off < 12; off += .1 {
						if _, ok := seen[spot{int32(math.Floor(x - az/l*off*side)), int32(math.Floor(z + ax/l*off*side))}]; !ok {
							break
						}
						room += .1
					}
				}
				thin = min(thin, room)
			}
			least := 2.0
			if q.Kind == "road" {
				least = float64(q.Wide) - 1
			}
			if thin < least {
				t.Errorf("%s: only %.1f blocks to walk in", name, thin)
			}
			t.Logf("%-36s %.1f wide, %d falls", name, thin, len(falls))
		}
	}
}
