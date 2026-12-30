package main

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
)

// inspect goes over a build the way a player would: it walks in through the door and up the stairs, and looks for rooms
// it can't get into, dark corners, and things with nothing holding them up.
func inspect(m *Model) (bad []string) {
	W, H, D := m.W+6, m.H+4, m.D+6
	G := m.Ground
	lk := make([]look, len(m.V.States))
	for i, s := range m.V.States {
		lk[i] = lookOf(s)
	}
	earth := look{Name: "grass_block", Shape: shCube, Face: -1}
	air := look{Shape: shNone, Face: -1}
	at := func(x, y, z int32) look {
		x, z = x-3, z-3
		if x >= 0 && z >= 0 && x < m.W && z < m.D && y >= 0 && y < m.H {
			if id := m.V.At(x, y, z); id != 0 {
				return lk[id]
			}
		}
		if y <= G {
			return earth
		}
		return air
	}
	prop := func(x, y, z int32) map[string]string {
		if id := m.V.At(x-3, y, z-3); id != 0 {
			return propsOf(m.V.States[id].Props)
		}
		return nil
	}
	say := func(f string, a ...any) { bad = append(bad, fmt.Sprintf(f, a...)) }
	where := func(x, y, z int32) string { return fmt.Sprintf("%d,%d,%d", x-3+m.from[0], y+m.from[1], z-3+m.from[2]) }
	d4 := [4][2]int32{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}
	firm := func(l look) bool { // something can hang from it or stand against it
		switch l.Shape {
		case shNone, shTorch, shPlant, shCarpet, shLiquid, shLadder, shButton, shRail, shSign, shLantern:
			return false
		}
		return true
	}
	ground := func(l look) bool { // the top of it holds things up
		switch l.Shape {
		case shCube:
			return true
		case shSlab, shStairs, shTrapdoor:
			return l.Upper
		case shFence, shWall, shPost, shChest, shPane:
			return true
		}
		return false
	}
	// 1. nothing without support
	for y := int32(0); y < m.H; y++ {
		for z := int32(3); z < D-3; z++ {
			for x := int32(3); x < W-3; x++ {
				if m.V.At(x-3, y, z-3) == 0 {
					continue
				}
				l, below, above := at(x, y, z), at(x, y-1, z), at(x, y+1, z)
				if y == 0 {
					below = earth
				}
				n := l.Name
				switch {
				case l.Shape == shLantern && l.Upper && !firm(above):
					say("lantern at %s hangs from nothing (%s)", where(x, y, z), above.Name)
				case l.Shape == shLantern && !l.Upper && !ground(below):
					say("lantern at %s stands on nothing (%s)", where(x, y, z), below.Name)
				case l.Shape == shTorch && l.Face >= 0 && !firm(at(x+d4[(l.Face+2)%4][0], y, z+d4[(l.Face+2)%4][1])):
					say("torch at %s has no wall", where(x, y, z))
				case strings.HasSuffix(n, "candle") && !ground(below) && below.Shape != shLow:
					say("candle at %s stands on %s", where(x, y, z), below.Name)
				case (n == "flower_pot" || strings.HasSuffix(n, "pressure_plate") || n == "cake" || n == "decorated_pot" || n == "brewing_stand") && !ground(below):
					say("%s at %s stands on %s", n, where(x, y, z), below.Name)
				case strings.HasSuffix(n, "carpet") && below.Shape == shNone:
					say("%s at %s lies on air", n, where(x, y, z))
				case l.Shape == shDoor && !l.Upper && (below.Shape != shCube && !(below.Shape == shSlab && below.Upper) && !(below.Shape == shStairs && below.Upper)):
					say("door at %s stands on %s", where(x, y, z), below.Name)
				case l.Shape == shDoor && !l.Upper && (above.Shape != shDoor || !above.Upper):
					say("door at %s has no top half", where(x, y, z))
				case n == "ladder" && at(x+d4[(l.Face+2)%4][0], y, z+d4[(l.Face+2)%4][1]).Shape != shCube:
					say("ladder at %s has nothing behind it (%s)", where(x, y, z), at(x+d4[(l.Face+2)%4][0], y, z+d4[(l.Face+2)%4][1]).Name)
				case n == "tripwire_hook" || strings.HasSuffix(n, "wall_sign"):
					if l.Face >= 0 && !firm(at(x+d4[(l.Face+2)%4][0], y, z+d4[(l.Face+2)%4][1])) {
						say("%s at %s has no wall", n, where(x, y, z))
					}
				case n == "vine":
					b := 0
					fmt.Sscan(prop(x, y, z)["vine_direction_bits"], &b)
					ok := above.Name == "vine"
					for i, q := range [4][2]int32{{0, 1}, {-1, 0}, {0, -1}, {1, 0}} { // south, west, north, east
						if b>>i&1 == 1 {
							s := at(x+q[0], y, z+q[1])
							ok = ok || s.Shape == shCube || s.Leaves
						}
					}
					if !ok {
						say("vine at %s holds on to nothing", where(x, y, z))
					}
				case (n == "sand" || n == "red_sand" || n == "gravel" || strings.HasSuffix(n, "concrete_powder")) && (below.Shape == shNone || below.Shape == shLiquid):
					say("%s at %s would fall", n, where(x, y, z))
				case l.Shape == shPlant && l.Upper == false && n != "vine" && n != "web" && n != "pale_hanging_moss" && n != "hanging_roots" && n != "waterlily":
					if g := below.Name; !soil(g) && g != n && !strings.HasSuffix(g, "sand") && g != "farmland" && !strings.HasSuffix(g, "nylium") && !(n == "waterlily" && g == "water") && !(strings.HasSuffix(n, "amethyst_cluster") || n == "amethyst_cluster" || strings.HasSuffix(n, "mushroom") || n == "sea_pickle" || strings.Contains(n, "coral") || n == "chorus_flower") && !(n == "bamboo" && g == "bamboo") && below.Shape != shPlant {
						say("%s at %s can't grow on %s", n, where(x, y, z), g)
					}
				case l.Shape == shLiquid:
					for _, q := range d4 {
						if s := at(x+q[0], y, z+q[1]); s.Shape == shNone || s.Shape == shPlant && s.Name != "seagrass" || s.Shape == shCarpet {
							k := y - 1
							for ; k > 0 && at(x+q[0], k, z+q[1]).Shape == shNone; k-- {
							}
							if at(x+q[0], k, z+q[1]).Shape != shLiquid {
								say("%s at %s spills out", n, where(x, y, z))
							}
						}
					}
				}
			}
		}
	}
	// 2. walk everywhere. Heights are in half blocks.
	type pos struct{ x, z, f int32 }
	half := func(x, z, k int32) bool { // is this half block in the way
		l := at(x, k>>1, z)
		top := k&1 == 1
		switch l.Shape {
		case shCube, shFence, shWall, shPane, shChest:
			return !(l.Name == "web")
		case shPost:
			return l.Name != "iron_chain" || true
		case shSlab:
			return l.Upper == top
		case shLow:
			return !top
		case shStairs:
			return l.Upper || !top
		case shTrapdoor:
			return !l.Open && l.Upper && top && at(x, k>>1, z).Name != "" && at(x, (k>>1)-1, z).Name != "ladder" && at(x, k>>1, z).Name != "ladder"
		}
		return false
	}
	stairsUp := func(x, z, f int32) bool { // the high half of a stair, reached at its top
		l := at(x, (f-2)>>1, z)
		return f&1 == 0 && l.Shape == shStairs && !l.Upper
	}
	stand := func(p pos) bool {
		if p.x < 0 || p.z < 0 || p.x >= W || p.z >= D || p.f < 1 {
			return false
		}
		lad := at(p.x, p.f>>1, p.z).Name == "ladder"
		if !half(p.x, p.z, p.f-1) && !stairsUp(p.x, p.z, p.f) && !lad {
			return false
		}
		if l := at(p.x, (p.f-1)>>1, p.z); (l.Shape == shFence || l.Shape == shWall || l.Shape == shPane) && !lad {
			return false
		}
		for k := p.f; k < p.f+4; k++ {
			if half(p.x, p.z, k) {
				return false
			}
		}
		return true
	}
	seen := map[pos]bool{}
	var todo []pos
	add := func(p pos) {
		if !seen[p] && stand(p) {
			seen[p] = true
			todo = append(todo, p)
		}
	}
	for x := int32(0); x < W; x++ {
		for z := int32(0); z < D; z++ {
			if x == 0 || z == 0 || x == W-1 || z == D-1 {
				add(pos{x, z, 2 * (G + 1)})
			}
		}
	}
	hops := 0
	for i := 0; i < len(todo); i++ {
		p := todo[i]
		for _, q := range d4 {
			for _, f := range []int32{0, 1, -1, -2, -3, -4} {
				add(pos{p.x + q[0], p.z + q[1], p.f + f})
			}
		}
		if stairsUp(p.x, p.z, p.f+1) {
			add(pos{p.x, p.z, p.f + 1})
		}
		if at(p.x, p.f>>1, p.z).Name == "ladder" || at(p.x, (p.f-1)>>1, p.z).Name == "ladder" {
			for _, f := range []int32{1, 2, -1, -2} {
				add(pos{p.x, p.z, p.f + f})
			}
		}
		if i == len(todo)-1 && hops == 0 { // only now jump, for steps a block high
			hops = len(todo)
			for _, p := range todo[:hops] {
				for _, q := range d4 {
					n := pos{p.x + q[0], p.z + q[1], p.f + 2}
					if !seen[n] && stand(n) && !half(p.x, p.z, p.f+4) && !half(p.x, p.z, p.f+5) {
						add(n)
					}
				}
			}
		}
	}
	// The same walk again, but only where two people could stand side by side. Doorways, stairs and ladders may be narrower.
	wide := func(p pos) bool {
		for _, q := range [4][2]int32{{0, 0}, {-1, 0}, {0, -1}, {-1, -1}} {
			n := 0
			for _, c := range [4][2]int32{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				for _, f := range []int32{0, 1, -1} {
					if seen[pos{p.x + q[0] + c[0], p.z + q[1] + c[1], p.f + f}] {
						n++
						break
					}
				}
			}
			if n == 4 {
				return true
			}
		}
		y := p.f >> 1
		for _, q := range [5][2]int32{{0, 0}, {0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
			for _, k := range []int32{y - 1, y, y + 1} {
				if l := at(p.x+q[0], k, p.z+q[1]); l.Shape == shDoor || l.Shape == shStairs && k < y+1 && seen[pos{p.x + q[0], p.z + q[1], 2*k + 2}] || l.Shape == shSlab && seen[pos{p.x + q[0], p.z + q[1], 2*k + 1}] || l.Name == "ladder" || strings.HasSuffix(l.Name, "fence_gate") {
					return true
				}
			}
		}
		return false
	}
	easy := map[pos]bool{}
	var walk []pos
	step := func(p pos) {
		if seen[p] && !easy[p] && wide(p) {
			easy[p] = true
			walk = append(walk, p)
		}
	}
	for p := range seen {
		if p.x == 0 || p.z == 0 || p.x == W-1 || p.z == D-1 {
			step(p)
		}
	}
	for i := 0; i < len(walk); i++ {
		p := walk[i]
		for _, q := range [5][2]int32{{0, 0}, {0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
			for f := int32(-2); f <= 2; f++ {
				step(pos{p.x + q[0], p.z + q[1], p.f + f})
			}
		}
	}
	if os.Getenv("PINCH") != "" { // where the easy walk stops: the narrow bits with more room beyond them
		for p := range seen {
			if easy[p] || wide(p) {
				continue
			}
			from, dist := false, map[pos]bool{p: true}
			for l, k := []pos{p}, 0; k < 4 && len(l) > 0; k++ {
				var n []pos
				for _, c := range l {
					for _, q := range d4 {
						for f := int32(-2); f <= 2; f++ {
							e := pos{c.x + q[0], c.z + q[1], c.f + f}
							if k == 0 && easy[e] {
								from = true
							}
							if seen[e] && !dist[e] && !easy[e] {
								if wide(e) {
									if from {
										fmt.Println("   pinch", where(p.x, p.f>>1, p.z), "before", where(e.x, e.f>>1, e.z))
									}
									n, l, k = nil, nil, 9
								}
								dist[e] = true
								n = append(n, e)
							}
						}
					}
				}
				l = n
			}
		}
	}
	roomy := func(x, y, z int32) bool {
		for dx := int32(-2); dx <= 2; dx++ {
			for dz := int32(-2); dz <= 2; dz++ {
				for f := 2*y - 3; f <= 2*y+3; f++ {
					if abs(dx)+abs(dz) <= 2 && easy[pos{x + dx, z + dz, f}] {
						return true
					}
				}
			}
		}
		return false
	}
	near := func(x, y, z int32) bool { // can a player get beside it
		for dx := int32(-2); dx <= 2; dx++ {
			for dz := int32(-2); dz <= 2; dz++ {
				for f := 2*y - 3; f <= 2*y+3; f++ {
					if abs(dx)+abs(dz) <= 2 && seen[pos{x + dx, z + dz, f}] {
						return true
					}
				}
			}
		}
		return false
	}
	// 3. light, spreading from every lamp
	light := make([]int8, W*H*D)
	idx := func(x, y, z int32) int32 { return (y*D+z)*W + x }
	var glow [][3]int32
	for y := int32(0); y < H; y++ {
		for z := int32(0); z < D; z++ {
			for x := int32(0); x < W; x++ {
				if v := rayLight[at(x, y, z).Name]; v > 0 || strings.HasSuffix(at(x, y, z).Name, "candle") {
					v = max(v, 6)
					light[idx(x, y, z)] = int8(v)
					glow = append(glow, [3]int32{x, y, z})
				}
			}
		}
	}
	for i := 0; i < len(glow); i++ {
		p := glow[i]
		v := light[idx(p[0], p[1], p[2])]
		for _, q := range [6][3]int32{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
			x, y, z := p[0]+q[0], p[1]+q[1], p[2]+q[2]
			if v < 2 || x < 0 || y < 0 || z < 0 || x >= W || y >= H || z >= D {
				continue
			}
			l := at(x, y, z)
			if l.Shape == shCube && !strings.Contains(l.Name, "glass") && !l.Leaves || light[idx(x, y, z)] >= v-1 {
				continue
			}
			light[idx(x, y, z)] = v - 1
			glow = append(glow, [3]int32{x, y, z})
		}
	}
	covered := func(x, y, z int32) bool {
		for k := y + 2; k < H; k++ {
			if l := at(x, k, z); l.Shape != shNone && l.Shape != shPlant && !l.Leaves {
				return true
			}
		}
		return false
	}
	indoors := func(x, y, z int32) bool { // walls on every side
		for _, q := range [8][2]int32{{0, -1}, {1, 0}, {0, 1}, {-1, 0}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
			X, Z := x, z
			for ; X >= 0 && Z >= 0 && X < W && Z < D; X, Z = X+q[0], Z+q[1] {
				if firm(at(X, y+1, Z)) || at(X, y+1, Z).Shape == shDoor {
					break
				}
			}
			if X < 0 || Z < 0 || X >= W || Z >= D {
				return false
			}
		}
		return true
	}
	var dark, shut, thin [][3]int32
	for y := G + 1; y < H-2; y++ {
		for z := int32(3); z < D-3; z++ {
			for x := int32(3); x < W-3; x++ {
				l := at(x, y, z)
				below := at(x, y-1, z)
				if l.Shape == shNone && (below.Shape == shCube || below.Shape == shSlab && below.Upper) && at(x, y+1, z).Shape == shNone && covered(x, y, z) && indoors(x, y, z) {
					if light[idx(x, y, z)] == 0 && !below.Clear && !below.Leaves {
						dark = append(dark, [3]int32{x, y, z})
					}
					if !seen[pos{x, z, 2 * y}] {
						shut = append(shut, [3]int32{x, y, z})
					} else if !easy[pos{x, z, 2 * y}] {
						thin = append(thin, [3]int32{x, y, z})
					}
				}
				if l.Name == "bed" || strings.HasSuffix(l.Name, "_bed") || l.Name == "chest" || l.Shape == shDoor && !l.Upper || l.Name == "lectern" || l.Name == "enchanting_table" {
					if !near(x, y, z) {
						say("can't get to the %s at %s", l.Name, where(x, y, z))
					} else if !roomy(x, y, z) {
						say("tight squeeze to the %s at %s", l.Name, where(x, y, z))
					}
				}
				if l.Shape == shDoor && !l.Upper { // both sides of a door must be clear
					for _, s := range []int8{l.Face, (l.Face + 2) % 4} {
						if l.Face >= 0 {
							q := d4[s]
							ok := false
							for f := 2*y - 2; f <= 2*y+1; f++ {
								ok = ok || seen[pos{x + q[0], z + q[1], f}]
							}
							if !ok {
								say("door at %s is blocked to the %s", where(x, y, z), [4]string{"north", "east", "south", "west"}[s])
							}
						}
					}
				}
			}
		}
	}
	group := func(l [][3]int32, least int, f string) { // report whole areas, not every block
		in := map[[3]int32]bool{}
		for _, q := range l {
			in[q] = true
		}
		for _, q := range l {
			if !in[q] {
				continue
			}
			g := [][3]int32{q}
			delete(in, q)
			for i := 0; i < len(g); i++ {
				for _, d := range d4 {
					n := [3]int32{g[i][0] + d[0], g[i][1], g[i][2] + d[1]}
					if in[n] {
						delete(in, n)
						g = append(g, n)
					}
				}
			}
			big := least == 1
			all := map[[3]int32]bool{}
			for _, q := range g {
				all[q] = true
			}
			for _, q := range g { // the top of a beam or a wall isn't a room
				big = big || all[[3]int32{q[0] + 1, q[1], q[2]}] && all[[3]int32{q[0], q[1], q[2] + 1}] && all[[3]int32{q[0] + 1, q[1], q[2] + 1}]
			}
			if len(g) >= least && big {
				say(f, len(g), where(q[0], q[1], q[2]), where(g[len(g)-1][0], g[len(g)-1][1], g[len(g)-1][2]))
			}
		}
	}
	group(dark, 1, "%d dark blocks of floor from %s to %s")
	group(thin, 5, "%d blocks of floor are only reached by squeezing, from %s to %s")
	group(shut, 3, "%d blocks of floor can't be reached, from %s to %s")
	return
}

// TestQuality inspects the newer ready-made builds. ONLY=tavern,manor picks some, and TELL=1 lists everything.
func TestQuality(t *testing.T) {
	list := slices.Clone(newer)
	for _, p := range presets { // and older ones that have been redone
		if p.V > 0 {
			list = append(list, p)
		}
	}
	if os.Getenv("ALL") != "" { // the first ones too
		list = presets
	}
	for _, p := range list {
		if o := os.Getenv("ONLY"); o != "" && !strings.Contains(","+o+",", ","+p.ID+",") {
			continue
		}
		for size := range p.Sizes {
			for i, st := range p.Styles {
				if i > 0 && os.Getenv("TELL") != "" {
					break
				}
				m, err := makeSource(Source{Kind: "preset", ID: p.ID, Size: size, Style: st, V: p.V})
				if err != nil {
					t.Fatal(p.ID, err)
				}
				if len(m.Notes) > 0 || len(m.Swaps) > 0 {
					t.Errorf("%s: %v %v", p.ID, m.Notes, m.Swaps)
				}
				bad := slices.DeleteFunc(inspect(m), func(f string) bool { // ledges inside open roofs aren't rooms
					return p.ID == "tea_house" && strings.Contains(f, "from 3,7,3") || p.ID == "station" && strings.Contains(f, "squeez") && (strings.Contains(f, "from 13,2,") || strings.Contains(f, "from 14,2,")) || // the aisle of a train
						p.ID == "marble_temple" && strings.Contains(f, "from 12,6,12") || // the goddess's plinth
						p.ID == "pagoda" && strings.Contains(f, "dark blocks") || // the gaps over its eaves
						p.ID == "treehouse" && strings.HasPrefix(f, "1 dark") // between the beams under its floor
				})
				sort.Strings(bad)
				if len(bad) > 0 {
					t.Errorf("%s, size %d, %s: %d faults\n   %s", p.ID, size, st, len(bad), strings.Join(bad[:min(len(bad), 40)], "\n   "))
				}
			}
		}
	}
}
