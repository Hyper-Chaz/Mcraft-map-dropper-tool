package main

import (
	"math"
	"strings"
)

// The furnishing kit for the newer ready-made builds. Pieces are written as if they stand against a wall to their north,
// with X running along it and Z coming out into the room. against turns them to suit the other walls.

// against runs f with X along a wall, from its left end as you face it, and Z coming away from it.
func (b *bld) against(wall string, x, y, z int32, f func()) {
	b.at(x, y, z, map[string]int32{"north": 0, "east": 1, "south": 2, "west": 3}[wall], f)
}

// style is a set of materials that go together.
type style struct {
	name                    string
	base, wall, upper       string // foot of the walls, walls, and the storey above
	frame                   string // posts and beams
	roof, trim              string // materials that come as stairs. roof may be a blend
	floor, wood             string
	glass, cloth, cloth2    string
	stone, stoneStair, leaf string
	inner                   string // walls between rooms
}

func styleNames(l []style) (n []string) {
	for _, s := range l {
		n = append(n, s.name)
	}
	return
}

// oneOf picks from a blend by position, keeping like with like.
func (b *bld) oneOf(s string, x, y, z int32) string {
	if strings.IndexByte(s, '|') < 0 {
		return s
	}
	m := parseMix(s)
	r := b.clump(x+b.ox, y+b.oy, z+b.oz)*.68 + b.rnd(x, y, z)*.32
	for i, u := range m.upTo {
		if r < u {
			return m.names[i]
		}
	}
	return m.names[len(m.names)-1]
}

// clump changes slowly from place to place, and is spread evenly from 0 to 1.
func (b *bld) clump(x, y, z int32) float64 {
	fx, fy, fz := float64(x), float64(y), float64(z)
	return smooth(.12, .88, b.noise(fx+fy*1.3, fz-fy*1.1, 3.6, 131))
}

// pitched is a gabled roof with its ends trimmed. rise is how far it climbs for each block in. wall fills the gables.
func (b *bld) pitched(x1, z1, x2, z2, y int32, axis, main, trim, wall string, rise, over int32) (top int32) {
	if axis == "z" {
		b.at(x2, 0, z1, 1, func() { top = b.pitched(0, 0, z2-z1, x2-x1, y, "x", main, trim, wall, rise, over) })
		return
	}
	lo, hi, h := z1-over, z2+over, y
	for ; lo <= hi; lo, hi, h = lo+1, hi-1, h+rise {
		for x := x1 - over; x <= x2+over; x++ {
			end := x == x1-over || x == x2+over
			for _, z := range []int32{lo, hi} {
				m := b.shingle(main, x, h, z)
				if end {
					m = trim
				}
				st, sl, full := family(m)
				if lo == hi {
					if rise > 1 {
						b.set(x, h, z, full)
						b.set(x, h+1, z, sl)
					} else {
						b.set(x, h, z, sl)
					}
					break
				}
				for r := int32(0); r < rise-1; r++ {
					b.set(x, h+r, z, full)
				}
				f := "south"
				if z == hi {
					f = "north"
				}
				b.set(x, h+rise-1, z, st+"[facing="+f+"]")
				if end && over > 0 && lo < hi-1 { // a moulding under the verge
					b.set(x, h+rise-2-b2(rise > 1)*0, z+dirXZ[f][1], st+"[facing="+opposite[f]+",half=top]")
				}
			}
		}
		if wall != "" {
			for z := max(z1, lo+1); z <= min(z2, hi-1); z++ {
				for r := int32(0); r < rise; r++ {
					b.set(x1, h+r, z, wall)
					b.set(x2, h+r, z, wall)
				}
			}
		}
	}
	return h
}

// eaves runs upside-down stairs along under a roof's edge, or under a jetty.
func (b *bld) eaves(x1, z1, x2, z2, y int32, out, mat string) {
	st, _, _ := family(mat)
	for x := min(x1, x2); x <= max(x1, x2); x++ {
		for z := min(z1, z2); z <= max(z1, z2); z++ {
			b.set(x, y, z, st+"[facing="+opposite[out]+",half=top]")
		}
	}
}

// post is an upright from y1 to y2.
func (b *bld) post(x, z, y1, y2 int32, s string) { b.fill(x, y1, z, x, y2, z, s) }

// beam runs along one axis, with its grain.
func (b *bld) beam(x1, y, z1, x2, z2 int32, log string) {
	ax := "x"
	if z1 != z2 {
		ax = "z"
	}
	b.fill(x1, y, z1, x2, y, z2, log+"[axis="+ax+"]")
}

// opening is a window with a sill below, a hood above and, if asked, shutters. It's set into a wall that faces out.
func (b *bld) opening(x, y, z int32, out string, w, h int32, s style, shutters bool) {
	r := map[string]int32{"south": 0, "west": 1, "north": 2, "east": 3}[out]
	if out == "north" { // x and z are always its lower corner
		x += w - 1
	} else if out == "east" {
		z += w - 1
	}
	b.at(x, y, z, r, func() {
		for i := int32(0); i < w; i++ {
			for j := int32(0); j < h; j++ {
				b.set(i, j, 0, s.glass)
			}
			b.set(i, -1, 1, s.wood+"_trapdoor[facing=south,half=top,open=false]")
		}
		if shutters {
			for j := int32(0); j < h; j++ {
				b.set(-1, j, 1, s.wood+"_trapdoor[facing=south,half=bottom,open=true]")
				b.set(w, j, 1, s.wood+"_trapdoor[facing=south,half=bottom,open=true]")
			}
		}
	})
}

// windowBox hangs flowers under a window.
func (b *bld) windowBox(x, y, z int32, out string, w int32, wood string) {
	r := map[string]int32{"south": 0, "west": 1, "north": 2, "east": 3}[out]
	if out == "north" { // x and z are always its lower corner
		x += w - 1
	} else if out == "east" {
		z += w - 1
	}
	b.at(x, y, z, r, func() {
		for i := int32(0); i < w; i++ {
			b.set(i, 0, 1, "grass_block")
			b.set(i, 1, 1, "azalea_leaves|flowering_azalea_leaves*2|cherry_leaves")
			b.set(i, 0, 2, wood+"_trapdoor[facing=south,half=bottom,open=true]")
		}
		b.set(-1, 0, 1, wood+"_trapdoor[facing=west,half=bottom,open=true]")
		b.set(w, 0, 1, wood+"_trapdoor[facing=east,half=bottom,open=true]")
	})
}

// hang puts a lantern on a chain below a ceiling. y is the block it hangs from.
func (b *bld) hang(x, y, z, chain int32) {
	for i := int32(1); i <= chain; i++ {
		b.set(x, y-i, z, "iron_chain[axis=y]")
	}
	b.set(x, y-chain-1, z, "lantern[hanging=true]")
}

// chandelier hangs a wheel of lamps from the block at y.
func (b *bld) chandelier(x, y, z, drop, r int32, wood string) {
	for i := int32(1); i <= drop; i++ {
		b.set(x, y-i, z, "iron_chain[axis=y]")
	}
	h := y - drop - 1
	b.set(x, h, z, wood+"_fence")
	for _, q := range [][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		for i := int32(1); i <= r; i++ {
			b.set(x+q[0]*i, h, z+q[1]*i, wood+"_fence")
		}
		b.set(x+q[0]*r, h-1, z+q[1]*r, "lantern[hanging=true]")
		if r > 1 {
			b.set(x+q[0]*r, h+1, z+q[1]*r, "candle[candles=3,lit=true]")
		}
	}
	if r > 1 {
		b.set(x, h-1, z, "lantern[hanging=true]")
	}
}

// rug lays carpet with a border.
func (b *bld) rug(x1, y, z1, x2, z2 int32, in, edge string) {
	b.fill(x1, y, z1, x2, y, z2, in+"_carpet")
	b.walls(x1, y, z1, x2, y, z2, edge+"_carpet")
}

// hearth is a fireplace w wide, with its flue going up to top.
func (b *bld) hearth(x, y, z int32, wall string, w, top int32, stone, stair string) {
	st, sl, _ := family(stair)
	b.against(wall, x, y, z, func() {
		b.fill(0, 0, 0, w-1, 3, 0, stone)
		b.fill(1, -1, 0, w-2, -1, 1, stone)
		b.fill(1, 0, 0, w-2, 1, 0, "air")
		for i := int32(1); i < w-1; i++ {
			b.set(i, 0, 0, "campfire[facing=south,lit=true]")
		}
		b.set(0, 0, 1, st+"[facing=north]")
		b.set(w-1, 0, 1, st+"[facing=north]")
		for i := int32(0); i < w; i++ {
			b.set(i, 2, 1, sl+"[type=top]")
		}
		b.set(0, 3, 1, "candle[candles=3,lit=true]")
		b.set(w-1, 3, 1, "candle[candles=2,lit=true]")
		if w > 3 {
			b.set(w/2, 3, 1, "decorated_pot[facing=south]")
		}
		for h := int32(4); y+h <= top; h++ {
			b.fill(w/2-1, h, 0, w/2+b2(w%2 == 0)*0+b2(w > 3), h, 0, stone)
		}
	})
}

// chimney finishes a flue above the roof.
func (b *bld) chimney(x, z, y1, y2, w, d int32, stone, stair string) {
	_, sl, _ := family(stair)
	b.fill(x, y1, z, x+w-1, y2, z+d-1, stone)
	for i := x - 1; i <= x+w; i++ {
		for k := z - 1; k <= z+d; k++ {
			if i < x || i >= x+w || k < z || k >= z+d {
				b.set(i, y2, k, sl+"[type=top]")
			}
		}
	}
	for i := x; i < x+w; i++ {
		for k := z; k < z+d; k++ {
			if (i+k)%2 == (x+z)%2 {
				b.set(i, y2+1, k, "campfire[lit=true]")
			} else {
				b.set(i, y2+1, k, sl)
			}
		}
	}
}

// kitchen is a run of worktops w long: stove, sink, cupboards and a shelf of crocks.
func (b *bld) kitchen(x, y, z int32, wall string, w int32, wood string, shelf bool) {
	b.against(wall, x, y, z, func() {
		for i := int32(0); i < w; i++ {
			switch i % 5 {
			case 0:
				b.set(i, 0, 0, "barrel[facing=south]")
				b.set(i, 1, 0, "potted_fern")
			case 1:
				b.set(i, 0, 0, "smoker[facing=south,lit=true]")
			case 2:
				b.set(i, 0, 0, "water_cauldron[level=3]")
				b.set(i, 1, 0, "tripwire_hook[facing=south]")
			case 3:
				b.set(i, 0, 0, "crafting_table")
				b.set(i, 1, 0, wood+"_pressure_plate")
			case 4:
				b.set(i, 0, 0, "furnace[facing=south,lit=false]")
				b.set(i, 1, 0, "candle[candles=2,lit=true]")
			}
		}
		if shelf {
			for i := int32(0); i < w; i++ {
				if i%5 != 2 {
					b.set(i, 2, 0, wood+"_slab[type=top]")
					switch b.hash(i, 41, w) % 4 {
					case 0:
						b.set(i, 3, 0, "decorated_pot[facing=south]")
					case 1:
						b.set(i, 3, 0, "barrel[facing=up]")
					case 2:
						b.set(i, 3, 0, "candle[candles=1,lit=true]")
					}
				}
			}
		}
	})
}

// table stands on fence legs with a top of slabs, and chairs down both long sides.
func (b *bld) table(x1, y, z1, x2, z2 int32, wood, chair string, laid bool) {
	cs, _, _ := family(chair)
	for x := x1; x <= x2; x++ {
		for z := z1; z <= z2; z++ {
			b.set(x, y, z, wood+"_slab[type=top]")
			if laid {
				switch h := b.hash(x, 43, z) % 7; {
				case h == 0:
					b.set(x, y+1, z, "candle[candles=3,lit=true]")
				case h == 1 && (x+z)%2 == 0:
					b.set(x, y+1, z, "cake")
				case h == 2:
					b.set(x, y+1, z, "decorated_pot[facing=south]")
				}
			}
		}
	}
	if x2-x1 >= z2-z1 {
		for x := x1; x <= x2; x++ {
			b.set(x, y, z1-1, cs+"[facing=north]")
			b.set(x, y, z2+1, cs+"[facing=south]")
		}
	} else {
		for z := z1; z <= z2; z++ {
			b.set(x1-1, y, z, cs+"[facing=west]")
			b.set(x2+1, y, z, cs+"[facing=east]")
		}
	}
}

// cafe is a small round table with chairs.
func (b *bld) cafe(x, y, z int32, wood, chair string, seats int) {
	cs, _, _ := family(chair)
	b.set(x, y, z, wood+"_fence")
	b.set(x, y+1, z, wood+"_pressure_plate")
	for i, d := range []string{"west", "east", "north", "south"} {
		if i < seats {
			b.set(x+dirXZ[d][0], y, z+dirXZ[d][1], cs+"[facing="+d+"]")
		}
	}
}

// sofa is w long and faces away from its wall, with an arm at each end.
func (b *bld) sofa(x, y, z int32, wall string, w int32, wood string) {
	st, _, _ := family(wood)
	t := strings.TrimSuffix(st, "_stairs")
	b.against(wall, x, y, z, func() {
		for i := int32(0); i < w; i++ {
			b.set(i, 0, 0, st+"[facing=north]")
		}
		if _, ok := blockName(t + "_trapdoor"); ok {
			b.set(-1, 0, 0, t+"_trapdoor[facing=west,half=bottom,open=true]")
			b.set(w, 0, 0, t+"_trapdoor[facing=east,half=bottom,open=true]")
		}
	})
}

// shelves fills a stretch of wall with books, broken up by the odd ornament.
func (b *bld) shelves(x, y, z int32, wall string, w, h int32, wood string) {
	b.against(wall, x, y, z, func() {
		for i := int32(0); i < w; i++ {
			for j := int32(0); j < h; j++ {
				q := "bookshelf"
				switch v := b.hash(i, j+60, w) % 11; {
				case v == 0:
					q = "chiseled_bookshelf[facing=south,slot_0_occupied=true,slot_1_occupied=true,slot_2_occupied=false,slot_3_occupied=true,slot_4_occupied=false,slot_5_occupied=true]"
				case v == 1:
					q = "chiseled_bookshelf[facing=south,slot_0_occupied=true,slot_1_occupied=false,slot_2_occupied=true,slot_3_occupied=true,slot_4_occupied=true,slot_5_occupied=true]"
				case v == 2 && j > 0:
					q = "barrel[facing=south]"
				}
				b.set(i, j, 0, q)
			}
		}
	})
}

// desk is a writing table with a chair, a book and a light. It takes three blocks of wall.
func (b *bld) desk(x, y, z int32, wall, wood string) {
	b.against(wall, x, y, z, func() {
		b.set(0, 0, 0, "barrel[facing=south]")
		b.set(1, 0, 0, wood+"_slab[type=top]")
		b.set(2, 0, 0, "lectern[facing=south,has_book=false]")
		b.set(0, 1, 0, "candle[candles=3,lit=true]")
		b.set(1, 0, 1, wood+"_stairs[facing=south]")
	})
}

// double is a double bed with a headboard, bedside lights and a blanket box. It's six wide with its tables.
func (b *bld) double(x, y, z int32, wall, colour, wood string) {
	b.against(wall, x, y, z, func() {
		for i := int32(1); i < 3; i++ {
			b.bed(i, 0, 1, "north", colour)
		}
		b.set(0, 0, 0, "barrel[facing=south]")
		b.set(3, 0, 0, "barrel[facing=south]")
		b.set(0, 1, 0, "lantern[hanging=false]")
		b.set(3, 1, 0, "lantern[hanging=false]")
		b.set(1, 1, 0, wood+"_trapdoor[facing=south,half=bottom,open=true]")
		b.set(2, 1, 0, wood+"_trapdoor[facing=south,half=bottom,open=true]")
	})
}

// single is one bed with a table beside it.
func (b *bld) single(x, y, z int32, wall, colour, wood string) {
	b.against(wall, x, y, z, func() {
		b.bed(0, 0, 1, "north", colour)
		b.set(1, 0, 0, "barrel[facing=south]")
		b.set(1, 1, 0, "candle[candles=2,lit=true]")
	})
}

// wardrobe is a tall cupboard two wide.
func (b *bld) wardrobe(x, y, z int32, wall, wood string) {
	b.against(wall, x, y, z, func() {
		for i := int32(0); i < 2; i++ {
			b.set(i, 0, 0, "barrel[facing=south]")
			b.set(i, 1, 0, "stripped_"+wood+"_log")
			b.set(i, 2, 0, wood+"_slab")
			b.set(i, 1, 1, wood+"_trapdoor[facing=south,half=bottom,open=true]")
		}
	})
}

// bathroom is a tub, a basin and a lavatory along five blocks of wall.
func (b *bld) bathroom(x, y, z int32, wall, stone string) {
	st, _, full := family(stone)
	b.against(wall, x, y, z, func() {
		b.set(0, 0, 0, full)
		b.set(1, 0, 0, "water_cauldron[level=3]")
		b.set(2, 0, 0, "water_cauldron[level=3]")
		b.set(3, 0, 0, full)
		b.set(1, 1, 0, "tripwire_hook[facing=south]")
		b.set(0, 1, 0, "candle[candles=3,lit=true]")
		b.set(3, 1, 0, "potted_fern")
		b.set(5, 0, 0, st+"[facing=north]")
	})
}

// planter is a clipped bush in a tub.
func (b *bld) planter(x, y, z int32, tub, leaf string) {
	b.set(x, y, z, tub)
	b.set(x, y+1, z, leaf)
}

// stairwell climbs h blocks inside a building towards facing, and opens the floor above it. rail puts a balustrade
// round the hole.
func (b *bld) stairwell(x, y, z int32, facing, mat string, w, h int32, rail string) {
	st, _, full := family(mat)
	d, r := dirXZ[facing], dirXZ[rightOf[facing]]
	for i := int32(0); i < h; i++ {
		for k := int32(0); k < w; k++ {
			px, pz := x+d[0]*i+r[0]*k, z+d[1]*i+r[1]*k
			for q := y + i + 1; q <= y+i+3; q++ {
				b.set(px, q, pz, "air")
			}
			b.set(px, y+i, pz, st+"[facing="+facing+"]")
			if i > 0 {
				b.set(px, y+i-1, pz, st+"[facing="+opposite[facing]+",half=top]")
			}
			if i == h-1 {
				b.set(px+d[0], y+i, pz+d[1], full)
			}
		}
	}
	if rail != "" { // along the open side, on the floor above
		for i := int32(0); i < h-1; i++ {
			px, pz := x+d[0]*i+r[0]*w, z+d[1]*i+r[1]*w
			if b.empty(px, y+h, pz) && !b.empty(px, y+h-1, pz) {
				b.set(px, y+h, pz, rail)
			}
		}
	}
}

// round marks a circle's edge with walls and clears inside it, from y1 to y2.
func (b *bld) drum(cx, cz, r float64, y1, y2 int32, wall string) {
	for y := y1; y <= y2; y++ {
		b.disc(cx, float64(y), cz, r, r, 1, wall)
		b.disc(cx, float64(y), cz, r-1, r-1, 0, "air")
	}
}

// ivy grows leaves and vines up a wall that faces out, thickest at the foot.
func (b *bld) ivy(x1, x2, y1, y2, z int32, out string, thick float64) {
	hold := opposite[out]
	for x := min(x1, x2); x <= max(x1, x2); x++ {
		tall := int32(float64(y2-y1+1) * thick * b.noise(float64(x), float64(z), 3.3, 133) * 1.7)
		for y := y1; y <= min(y2, y1+tall); y++ {
			X, Z := x, z
			if out == "east" || out == "west" {
				X, Z = z, x
			}
			if b.empty(X, y, Z) && !b.empty(X+dirXZ[hold][0], y, Z+dirXZ[hold][1]) {
				b.set(X, y, Z, "vine["+hold+"=true]")
			}
		}
	}
}

func ring(n int, f func(i int, c, s float64)) {
	for i := 0; i < n; i++ {
		a := float64(i) * 2 * math.Pi / float64(n)
		f(i, math.Cos(a), math.Sin(a))
	}
}

// layers draws floor plans from the bottom up. Rows go south and are split by /, and a space leaves a block alone.
func (b *bld) layers(x, y, z int32, key map[byte]string, plans ...string) {
	for j, p := range plans {
		for k, row := range strings.Split(p, "/") {
			for i := 0; i < len(row); i++ {
				if q, ok := key[row[i]]; ok {
					b.set(x+int32(i), y+int32(j), z+int32(k), q)
				}
			}
		}
	}
}

// spiral climbs half a block at a time round a circle, so it can turn any way. from is its starting angle in degrees,
// clockwise from east. It clears its own headroom, and gives back the angle where it comes out.
func (b *bld) spiral(cx, cz, r float64, y1, y2 int32, from float64, back bool, slab, under string) float64 {
	type cell struct{ x, z int32 }
	var path []cell
	need := int((y2-y1)*2) + 1
	a := from
	for step := 0; len(path) < need && step < 4000; step++ {
		q := a * math.Pi / 180
		c := cell{int32(math.Round(cx + math.Cos(q)*r)), int32(math.Round(cz + math.Sin(q)*r))}
		if n := len(path); n == 0 || path[n-1] != c {
			if n > 0 && path[n-1].x != c.x && path[n-1].z != c.z { // never cut a corner
				p := path[n-1]
				k := cell{c.x, p.z}
				if math.Hypot(float64(k.x)-cx, float64(k.z)-cz) > math.Hypot(float64(p.x)-cx, float64(c.z)-cz) {
					k = cell{p.x, c.z}
				}
				for _, o := range path {
					if o == k { // that way is taken, so go round the other
						k = cell{p.x + c.x - k.x, p.z + c.z - k.z}
						break
					}
				}
				path = append(path, k)
			}
			path = append(path, c)
		}
		if back {
			a--
		} else {
			a++
		}
	}
	b.steps3 = b.steps3[:0]
	for i, c := range path[:min(need, len(path))] {
		y := y1 + int32(i)/2
		b.steps3 = append(b.steps3, [3]int32{c.x, y, c.z})
		for h := y; h <= y+3; h++ {
			b.set(c.x, h, c.z, "air")
		}
		if i == need-1 {
			b.set(c.x, y-1, c.z, under)
			break
		}
		if i%2 == 0 {
			b.set(c.x, y, c.z, slab)
		} else {
			b.set(c.x, y, c.z, slab+"[type=top]")
		}
	}
	return a
}

// shell is one storey: a floor, four walls on a stone course, posts with beams along the top, and nothing inside.
func (b *bld) shell(x1, z1, x2, z2, y, h int32, s style, wall string, bay int32) {
	b.fill(x1, y-1, z1, x2, y-1, z2, s.floor)
	b.walls(x1, y, z1, x2, y+h-1, z2, wall)
	b.fill(x1+1, y, z1+1, x2-1, y+h-1, z2-1, "air")
	b.box(x1, y, z1, x2, y+h-1, z2, s.frame, "corners")
	if bay > 0 {
		nx, nz := max(1, (x2-x1+bay/2)/bay), max(1, (z2-z1+bay/2)/bay)
		for i := int32(1); i < nx; i++ {
			x := x1 + (x2-x1)*i/nx
			b.post(x, z1, y, y+h-1, s.frame)
			b.post(x, z2, y, y+h-1, s.frame)
		}
		for i := int32(1); i < nz; i++ {
			z := z1 + (z2-z1)*i/nz
			b.post(x1, z, y, y+h-1, s.frame)
			b.post(x2, z, y, y+h-1, s.frame)
		}
	}
	for _, z := range []int32{z1, z2} {
		b.beam(x1, y+h-1, z, x2, z, s.frame)
	}
	for _, x := range []int32{x1, x2} {
		b.beam(x, y+h-1, z1, x, z2, s.frame)
	}
}

// course lays the stone foot of a wall.
func (b *bld) course(x1, z1, x2, z2, y1, y2 int32, base string) {
	b.walls(x1, y1, z1, x2, y2, z2, base)
}

// dormer is a window standing up out of a roof that slopes down to the south at 45 degrees. y is the roof at its face.
func (b *bld) dormer(x, y, z int32, s style, back int32) {
	st, sl, full := family(s.trim)
	for k := int32(0); k <= back; k++ {
		for _, d := range []int32{-1, 1} {
			for h := y + k; h <= y+1; h++ {
				b.set(x+d, h, z-k, s.upper)
			}
			f := "east"
			if d > 0 {
				f = "west"
			}
			b.set(x+d, y+2, z-k, st+"[facing="+f+"]")
		}
		for h := y; h <= y+1; h++ {
			b.set(x, h, z-k, "air")
		}
		b.set(x, y+2, z-k, full)
		b.set(x, y+3, z-k, sl)
	}
	b.set(x-1, y, z, s.frame)
	b.set(x+1, y, z, s.frame)
	b.set(x-1, y+1, z, s.frame)
	b.set(x+1, y+1, z, s.frame)
	b.set(x, y, z, s.glass)
	b.set(x, y+1, z, s.glass)
	b.set(x, y+2, z+1, sl+"[type=top]")
	b.set(x-1, y+2, z+1, st+"[facing=east]")
	b.set(x+1, y+2, z+1, st+"[facing=west]")
	b.set(x, y+3, z+1, sl)
}

// shingle picks from a roof's blend, mostly at random with a slight drift, so it looks laid by hand.
func (b *bld) shingle(s string, x, y, z int32) string {
	if strings.IndexByte(s, '|') < 0 {
		return s
	}
	m := parseMix(s)
	r := .8*b.rnd(x, y, z) + .2*b.clump(x+b.ox, y+b.oy, z+b.oz)
	for i, u := range m.upTo {
		if r < u {
			return m.names[i]
		}
	}
	return m.names[len(m.names)-1]
}

// mat is a round rug. It lies only where there's floor.
func (b *bld) mat(cx float64, y int32, cz, r float64, in, edge string) {
	for x := int32(cx - r - 1); x <= int32(cx+r+1); x++ {
		for z := int32(cz - r - 1); z <= int32(cz+r+1); z++ {
			q := math.Hypot(float64(x)-cx, float64(z)-cz)
			if q > r+.35 || b.empty(x, y-1, z) || !b.empty(x, y, z) {
				continue
			}
			c := in
			if q > r-.65 {
				c = edge
			}
			b.set(x, y, z, c+"_carpet")
		}
	}
}
