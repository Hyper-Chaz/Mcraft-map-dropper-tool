package main

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

// zigs is how many rails there are, how many are part of a zigzag, and the longest run of corners.
func zigs(o *laid) (all, zig, most int) {
	at := map[[3]int32]int{}
	eachBlock(o.to, func(x, y, z int32, id uint16, _ bool) {
		if st := o.to.States[id]; strings.HasSuffix(st.Name, "rail") {
			var d int
			fmt.Sscan(propsOf(st.Props)["rail_direction"], &d)
			at[[3]int32{x, y, z}] = d + 1
		}
	})
	seen := map[[3]int32]bool{}
	for p, d := range at {
		if all++; d < 7 || seen[p] {
			continue
		}
		n, next := 0, [][3]int32{p}
		for seen[p] = true; len(next) > 0; n++ {
			q := next[0]
			next = next[1:]
			for _, w := range railWays {
				if r := ([3]int32{q[0] + w[0], q[1], q[2] + w[1]}); at[r] >= 7 && !seen[r] {
					seen[r] = true
					next = append(next, r)
				}
			}
		}
		if n > 2 {
			zig += n
		}
		most = max(most, n)
	}
	return
}

// TestZigzag checks that track on a diagonal is all corners, joins up, and is still pushed along.
func TestZigzag(t *testing.T) {
	for _, land := range []string{"flat", "meadow", "mountains"} {
		have := drawLand(t, land, 128, 1.6)
		for name, pts := range map[string][][2]float64{
			"diagonal":  byHand(3, .02, [2]float64{-75, -72}, [2]float64{75, 78}),
			"other way": byHand(4, .02, [2]float64{80, -70}, [2]float64{-70, 72}),
			"dogleg":    byHand(5, .02, [2]float64{-90, -40}, [2]float64{-20, -42}, [2]float64{55, 36}, [2]float64{57, 95}),
			"diamond":   byHand(6, .01, [2]float64{-40, -70}, [2]float64{30, -70}, [2]float64{85, -15}, [2]float64{40, 40}, [2]float64{-40, 40}, [2]float64{-90, -20}, [2]float64{-41, -70}),
		} {
			for _, q := range []drawAsk{{Kind: "rail", Style: "Country railway"}, {Kind: "rail", Style: "Timber trestle"}, {Kind: "coaster", Style: "Red steel"}, {Kind: "coaster", Style: "Old timber", Wide: 1}, {Kind: "coaster", Style: "Night flight", Wide: 2}} {
				q.Pts, q.Loop, q.Lamps = pts, name == "diamond", true
				at := time.Now()
				o, err := planDraw(q, have, -63)
				if err != nil {
					t.Errorf("%s %s %s: %v", land, name, q.Kind, err)
					continue
				}
				all, zig, most := zigs(o)
				low, high := math.Inf(1), math.Inf(-1)
				eachBlock(o.to, func(_, y, _ int32, id uint16, _ bool) {
					if strings.HasSuffix(o.to.States[id].Name, "rail") {
						low, high = min(low, float64(y)), max(high, float64(y))
					}
				})
				t.Logf("%-9s %-9s %-7s %d: %4d rails, %4d in zigzags, %2d corners at most, Y %v to %v, %v", land, name, q.Kind, q.Wide, all, zig, most, low, high, time.Since(at).Round(time.Millisecond))
				if n, end := followRails(t, o, o.carts[0]); n != all {
					t.Errorf("%s %s %s %s: only %d of %d rails join up, as far as %v", land, name, q.Kind, q.Style, n, all, end)
				}
				if name == "diagonal" || name == "other way" { // it never doubles back, so it's as short as it can be
					a, b := o.line[0], o.line[len(o.line)-1]
					if least := int(math.Abs(a[0]-b[0]) + math.Abs(a[1]-b[1])); all > least+4 {
						t.Errorf("%s %s %s: it doubles back, with %d rails for %d blocks", land, name, q.Kind, all, least)
					}
				}
				if most > zigMost {
					t.Errorf("%s %s %s: %d corners without a push", land, name, q.Kind, most)
				}
				if land == "flat" && zig == 0 || land == "flat" && q.Kind == "rail" && name != "dogleg" && name != "diamond" && zig < all/2 {
					t.Errorf("%s %s %s: hardly any zigzag", land, name, q.Kind)
				}
			}
		}
	}
}
