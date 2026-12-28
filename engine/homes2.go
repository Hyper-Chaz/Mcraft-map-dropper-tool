package main

import (
	"math"
	"strings"
)

func glasshouse(b *bld, o Opt) {
	p := [][5]string{{"white_concrete", "bricks*4|granite", "brick", "iron_bars", "quartz"}, {"waxed_oxidized_cut_copper", "stone_bricks*4|mossy_stone_bricks", "stone_brick", "waxed_oxidized_copper_bars", "waxed_oxidized_cut_copper"}, {"polished_blackstone", "deepslate_bricks*4|cracked_deepslate_bricks", "deepslate_brick", "iron_bars", "polished_blackstone"}}[o.Style]
	l := int32(18 + o.Size*8) // long, with a dome in the middle
	const w = 14
	vault := []int32{5, 7, 8, 9, 10, 10, 11, 11, 11, 10, 10, 9, 8, 7, 5}
	b.fill(0, 0, 0, w, 0, l, "smooth_stone*3|polished_andesite")
	for x := int32(1); x < w; x++ {
		for z := int32(1); z < l; z++ {
			if (x+z)%2 == 0 {
				b.set(x, 0, z, "polished_diorite")
			}
		}
	}
	b.fill(1, 1, 1, w-1, 11, l-1, "air")
	b.walls(0, 0, 0, w, 2, l, p[1])
	b.walls(0, 3, 0, w, 3, l, p[0])
	for z := int32(0); z <= l; z++ {
		rib := z%4 == 0 || z == l
		m := "glass"
		if rib {
			m = p[0]
		}
		for x := int32(0); x <= w; x++ {
			top := vault[x]
			from := top
			if x > 0 && x < w {
				from = min(top, min(vault[x-1], vault[x+1])+1)
			}
			if x == 0 || x == w {
				from = 4
			}
			for y := from; y <= top; y++ {
				b.set(x, y, z, m)
			}
			if z == 0 || z == l { // the ends
				for y := int32(4); y < top; y++ {
					q := "glass"
					if x%3 == 1 && x != 7 || y == 6 {
						q = p[0]
					}
					b.set(x, y, z, q)
				}
			}
		}
		b.set(0, 5, z, p[0])
		b.set(w, 5, z, p[0])
		b.set(7, 12, z, p[3])
	}
	// the dome
	c := float64(l) / 2
	ci := int32(c)
	b.ball(7, 11, c, 5.2, 6, 5.2, 1, true, "glass")
	for i := 0; i < 8; i++ {
		a := float64(i) * math.Pi / 4
		for t := 0.0; t <= 1; t += .05 {
			b.set(int32(math.Round(7+math.Cos(a)*5.2*math.Cos(t*math.Pi/2))), int32(math.Round(11+6*math.Sin(t*math.Pi/2))), int32(math.Round(c+math.Sin(a)*5.2*math.Cos(t*math.Pi/2))), p[0])
		}
	}
	b.disc(7, 11, c, 5.2, 5.2, 1, p[0])
	b.disc(7, 11, c, 4.2, 4.2, 0, "air")
	b.disc(7, 10, c, 3.6, 3.6, 0, "air")
	b.set(7, 17, ci, p[0])
	b.set(7, 18, ci, "lightning_rod[facing=up]")
	b.set(7, 16, ci, p[0])
	b.chandelier(7, 16, ci, 4, 2, "dark_oak")
	// porch
	b.fill(5, 1, l, 9, 5, l+2, "air")
	for _, z := range []int32{l, l + 1, l + 2} {
		m := "glass"
		if z != l+1 {
			m = p[0]
		}
		b.fill(4, 1, z, 4, 2, z, p[1])
		b.fill(10, 1, z, 10, 2, z, p[1])
		b.fill(4, 3, z, 4, 5, z, m)
		b.fill(10, 3, z, 10, 5, z, m)
		b.fill(5, 6, z, 9, 6, z, m)
		b.fill(6, 7, z, 8, 7, z, m)
		b.set(4, 6, z, p[0])
		b.set(10, 6, z, p[0])
	}
	b.fill(4, 0, l, 10, 0, l+2, "polished_andesite")
	b.fill(5, 1, l+2, 5, 5, l+2, p[0])
	b.fill(9, 1, l+2, 9, 5, l+2, p[0])
	b.fill(6, 3, l+2, 8, 5, l+2, "glass")
	b.set(6, 1, l+2, p[1])
	b.set(6, 2, l+2, p[1])
	b.fill(6, 3, l+2, 6, 3, l+2, p[0])
	b.door(7, 1, l+2, "south", "birch", 2)
	b.path([][3]int32{{7, 0, l + 3}, {7, 0, l + 6}}, "gravel*3|stone_bricks|andesite", 4, true)
	// deep beds down both sides
	kinds := []string{"fern*3|azalea", "allium|pink_tulip|white_tulip", "sweet_berry_bush[age=3]", "blue_orchid|orange_tulip|red_tulip", "flowering_azalea|azalea|fern", "cornflower|oxeye_daisy|poppy"}
	st, _, _ := family(p[2])
	for z := int32(1); z < l; z++ {
		if z >= ci-1 && z <= ci+1 { // a cross path
			continue
		}
		for _, x := range []int32{1, 2, 12, 13} {
			b.set(x, 0, z, "grass_block*3|podzol|moss_block")
			b.set(x, 1, z, "grass_block*3|podzol|moss_block*2")
			b.set(x, 2, z, kinds[int(z/3+x/5)%len(kinds)])
		}
		b.set(3, 1, z, st+"[facing=west]")
		b.set(11, 1, z, st+"[facing=east]")
	}
	for i, z := range []int32{3, ci - 4, ci + 5, l - 3} { // fruit trees
		for _, x := range []int32{1 + int32(i%2), 13 - int32(i%2)} {
			b.post(x, z, 2, 4, []string{"birch_log", "jungle_log", "acacia_log", "cherry_log"}[i])
			leaf := []string{"azalea_leaves*3|flowering_azalea_leaves", "jungle_leaves", "oak_leaves*4|shroomlight*.4", "cherry_leaves"}[i]
			for dx := int32(-1); dx <= 1; dx++ {
				for dz := int32(-2); dz <= 2; dz++ {
					for y := int32(5); y <= 6; y++ {
						if X := x + dx; X > 0 && X < w && y < vault[X] && b.empty(X, y, z+dz) && abs(dx)+abs(dz) < 3 && (y == 5 || abs(dx)+abs(dz) < 2) {
							b.set(X, y, z+dz, leaf)
						}
					}
				}
			}
		}
	}
	// the fountain under the dome
	b.disc(7, 1, c, 2.3, 2.3, 0, p[0])
	b.disc(7, 1, c, 1.4, 1.4, 0, "water")
	b.set(7, 1, ci, p[0])
	b.set(7, 2, ci, "sea_lantern")
	b.set(7, 3, ci, p[0])
	b.set(7, 4, ci, "flowering_azalea_leaves")
	// seats, a potting bench and hanging baskets
	for _, z := range []int32{ci - 5, ci + 5} {
		b.set(6, 1, z, "dark_oak_stairs[facing=west]")
		b.set(6, 1, z+1, "dark_oak_stairs[facing=west]")
		b.set(8, 1, z, "dark_oak_stairs[facing=east]")
		b.set(8, 1, z+1, "dark_oak_stairs[facing=east]")
	}
	for i, x := range []int32{5, 6, 7, 8, 9} {
		b.set(x, 1, 1, []string{"barrel[facing=up]", "spruce_slab[type=top]", "composter", "spruce_slab[type=top]", "water_cauldron[level=3]"}[i])
	}
	b.set(5, 2, 1, "potted_fern")
	b.set(6, 2, 1, "decorated_pot[facing=south]")
	b.set(8, 2, 1, "lantern[hanging=false]")
	for z := int32(4); z < l; z += 4 {
		if abs(z-ci) < 5 {
			continue
		}
		for i, x := range []int32{4, 10} {
			b.set(x, 9, z, "iron_chain[axis=y]")
			b.set(x, 8, z, "iron_chain[axis=y]")
			if (z/4+int32(i))%2 == 0 {
				b.set(x, 7, z, "lantern[hanging=true]")
			} else {
				b.set(x, 7, z, "flowering_azalea_leaves*2|azalea_leaves|jungle_leaves")
				b.set(x, 6, z, "hanging_roots")
			}
		}
	}
	for x := int32(-1); x <= w+1; x++ { // clipped hedges outside
		for z := int32(-1); z <= l; z++ {
			if (x < 0 || x > w || z < 0) && z%4 != 0 {
				b.set(x, 1, z, "azalea_leaves*3|flowering_azalea_leaves")
			}
		}
	}
}

func watermill(b *bld, o Opt) {
	s := cosy[[]int{1, 0, 2}[o.Style]]
	b.calm = true
	// the stream and its stone banks
	for z := int32(-3); z <= 17; z++ {
		w := b.noise(1, float64(z), 6, 180) * 2.4
		for x := int32(12); x <= 19+int32(w); x++ {
			switch {
			case x == 12:
				b.fill(x, -2, z, x, 0, z, "stone_bricks*2|mossy_stone_bricks*2|cobblestone")
			case x >= 18+int32(w):
				b.set(x, -1, z, "stone*2|mossy_cobblestone|gravel")
				b.set(x, 0, z, "mossy_cobblestone*2|stone|gravel|grass_block*2")
			default:
				b.set(x, -2, z, "gravel*3|sand|clay|stone")
				b.set(x, -1, z, "water")
				b.set(x, 0, z, "water")
			}
		}
	}
	// two storeys: stone below, timber above
	b.shell(0, 0, 11, 13, 1, 5, s, s.base, 0)
	b.fill(1, 0, 1, 10, 0, 12, "stone_bricks*3|andesite*2|polished_andesite")
	b.box(0, 0, 0, 11, 5, 13, "polished_andesite", "corners")
	b.fill(0, 6, 0, 11, 6, 13, s.floor)
	b.shell(0, 0, 11, 13, 7, 4, s, s.upper, 4)
	for x := int32(0); x <= 11; x++ {
		b.set(x, 6, 0, s.frame+"[axis=x]")
		b.set(x, 6, 13, s.frame+"[axis=x]")
	}
	b.beam(0, 6, 0, 0, 13, s.frame)
	b.beam(11, 6, 0, 11, 13, s.frame)
	b.fill(1, 11, 1, 10, 11, 12, s.floor)
	b.pitched(0, 0, 11, 13, 11, "z", s.roof, s.trim, s.upper, 1, 1)
	for y := int32(12); y < 17; y++ {
		if y-10 <= 21-y {
			b.fill(y-10, y, 1, 21-y, y, 12, "air")
		}
	}
	b.door(5, 1, 13, "south", s.wood, 1)
	b.opening(2, 2, 13, "south", 2, 2, s, true)
	b.opening(8, 2, 13, "south", 2, 2, s, true)
	b.opening(0, 2, 3, "west", 2, 2, s, false)
	b.opening(0, 2, 9, "west", 2, 2, s, false)
	b.opening(3, 2, 0, "north", 2, 2, s, false)
	b.opening(2, 8, 13, "south", 2, 2, s, true)
	b.opening(8, 8, 13, "south", 2, 2, s, true)
	b.windowBox(2, 6, 13, "south", 2, s.wood)
	b.windowBox(8, 6, 13, "south", 2, s.wood)
	b.opening(3, 8, 0, "north", 2, 2, s, false)
	b.opening(8, 8, 0, "north", 2, 2, s, false)
	b.opening(0, 8, 2, "west", 2, 2, s, false)
	b.opening(0, 8, 9, "west", 2, 2, s, false)
	b.opening(11, 8, 10, "east", 2, 2, s, false)
	b.fill(5, 13, 13, 6, 14, 13, s.glass)
	b.fill(5, 13, 0, 6, 14, 0, s.glass)
	b.beam(5, 16, 13, 5, 15, s.frame) // the sack hoist
	b.set(5, 15, 15, "iron_chain[axis=y]")
	b.set(5, 14, 15, "iron_chain[axis=y]")
	b.set(5, 13, 15, "hay_block")
	// the wheel turns just clear of the wall
	const cy, cz = 4.0, 6.0
	for y := int32(-2); y <= 10; y++ {
		for z := int32(0); z <= 13; z++ {
			q := math.Hypot(float64(y)-cy, float64(z)-cz)
			a := math.Atan2(float64(y)-cy, float64(z)-cz) / math.Pi * 8
			spoke := math.Abs(a-math.Round(a/2)*2)*q < 1.3
			switch {
			case q > 4.4 && q < 5.5:
				b.set(13, y, z, "spruce_planks")
				b.set(15, y, z, "spruce_planks")
				b.set(14, y, z, "stripped_dark_oak_log")
			case q >= 5.5 && q < 6.4 && math.Abs(a-math.Round(a/2)*2)*q < 1.7:
				b.set(13, y, z, "dark_oak_planks")
				b.set(14, y, z, "dark_oak_planks")
				b.set(15, y, z, "dark_oak_planks")
			case q <= 4.4 && q > .9 && spoke:
				b.set(13, y, z, "stripped_spruce_log")
				b.set(15, y, z, "stripped_spruce_log")
			}
		}
	}
	b.fill(8, 4, 6, 17, 4, 6, "stripped_dark_oak_log[axis=x]") // the axle
	b.fill(17, -2, 6, 17, 3, 6, "stone_bricks*2|mossy_stone_bricks")
	b.set(17, 4, 6, "polished_andesite")
	// inside: gears, stones and sacks
	for y := int32(2); y <= 5; y++ {
		for z := int32(4); z <= 8; z++ {
			if q := math.Hypot(float64(y)-4, float64(z)-6); q > 1.3 && q < 2.4 {
				b.set(9, y, z, "spruce_planks")
			}
		}
	}
	b.set(8, 4, 6, "stripped_dark_oak_log[axis=y]")
	b.post(6, 6, 3, 5, "stripped_dark_oak_log")
	b.set(7, 4, 6, "spruce_planks")
	b.fill(5, 1, 5, 7, 1, 7, "smooth_stone")
	b.fill(5, 2, 5, 7, 2, 7, "stone_slab")
	b.set(6, 2, 6, "smooth_stone")
	b.set(6, 3, 6, "stripped_dark_oak_log")
	for _, q := range [][3]int32{{1, 1, 11}, {1, 1, 12}, {2, 1, 12}, {1, 2, 12}, {1, 1, 6}, {1, 1, 7}, {1, 2, 7}} {
		b.set(q[0], q[1], q[2], "white_wool*2|hay_block[axis=x]|white_terracotta")
	}
	b.set(3, 1, 1, "barrel[facing=up]")
	b.set(4, 1, 1, "barrel[facing=up]")
	b.set(3, 2, 1, "barrel[facing=south]")
	b.set(1, 1, 1, "composter")
	b.set(2, 1, 1, "crafting_table")
	b.set(10, 1, 1, "barrel[facing=up]")
	b.set(9, 1, 1, "barrel[facing=up]")
	b.set(10, 2, 1, "lantern[hanging=false]")
	b.set(8, 1, 1, "chest[facing=south]")
	b.hang(3, 6, 4, 0)
	b.hang(3, 6, 9, 0)
	b.hang(7, 6, 10, 0)
	b.stairwell(10, 1, 12, "north", s.wood, 1, 6, "")
	// the miller's rooms upstairs
	b.fill(1, 7, 7, 8, 10, 7, s.inner)
	b.door(6, 7, 7, "north", s.wood, 1)
	b.double(1, 7, 12, "west", s.cloth, s.wood)
	b.wardrobe(4, 7, 8, "north", s.wood)
	b.set(1, 7, 8, "chest[facing=east]")
	b.desk(8, 7, 12, "south", s.wood)
	b.rug(4, 7, 10, 6, 11, s.cloth, s.cloth2)
	b.hearth(1, 7, 5, "west", 3, 11, s.stone, s.stoneStair)
	b.fill(1, 11, 4, 1, 14, 4, s.stone)
	b.chimney(1, 4, 13, 18, 1, 1, s.stone, s.stoneStair)
	b.kitchen(3, 7, 1, "north", 5, s.wood, false)
	b.cafe(5, 7, 4, s.wood, s.wood, 4)
	b.fill(8, 7, 7, 9, 10, 7, s.inner)
	b.fill(9, 7, 8, 9, 10, 12, s.inner)
	b.set(10, 7, 1, "bookshelf")
	b.set(9, 7, 1, "bookshelf")
	b.set(10, 8, 1, "lantern[hanging=false]")
	b.set(10, 7, 3, "chest[facing=west]")
	b.set(12, 5, 3, "wall_torch[facing=east]")
	b.set(12, 5, 9, "wall_torch[facing=east]")
	for _, q := range [][2]int32{{4, 3}, {4, 10}, {8, 4}} {
		b.set(q[0], 10, q[1], "lantern[hanging=true]")
	}
	for y := int32(7); y <= 11; y++ { // up to the grain loft
		b.set(8, y, 6, "ladder[facing=north]")
	}
	b.set(8, 11, 7, s.floor)
	for _, q := range [][3]int32{{3, 12, 2}, {4, 12, 2}, {3, 12, 3}, {7, 12, 10}, {7, 12, 11}, {4, 12, 10}, {4, 13, 2}} {
		b.set(q[0], q[1], q[2], "hay_block*2|barrel[facing=up]")
	}
	b.set(5, 12, 6, "lantern[hanging=false]")
	// a footbridge and a bit of garden
	for x := int32(12); x <= 20; x++ {
		for z := int32(14); z <= 15; z++ {
			if x == 12 || x == 20 {
				b.set(x, 1, z, "stone_brick_stairs[facing="+map[bool]string{true: "east", false: "west"}[x == 12]+"]")
			} else {
				b.set(x, 1, z, "spruce_slab[type=top]")
			}
		}
		if x > 12 && x < 20 {
			b.set(x, 1, 13, "spruce_fence")
			b.set(x, 2, 13, "spruce_fence")
			b.set(x, 1, 16, "spruce_fence")
			b.set(x, 2, 16, "spruce_fence")
		}
	}
	b.set(13, 3, 16, "lantern[hanging=false]")
	b.set(19, 3, 13, "lantern[hanging=false]")
	b.path([][3]int32{{5, 0, 14}, {5, 0, 17}}, "gravel*2|dirt_path*3|cobblestone", 3, true)
	b.path([][3]int32{{6, 0, 15}, {11, 0, 15}}, "gravel*2|dirt_path*3|cobblestone", 2, true)
	b.set(2, 1, 14, "barrel[facing=up]")
	b.set(3, 1, 14, "hay_block[axis=x]")
	b.set(8, 1, 14, s.wood+"_stairs[facing=north]")
	b.set(9, 1, 14, s.wood+"_stairs[facing=north]")
	for i := int32(0); i < 10; i++ {
		z := -3 + int32(b.rnd(i, 61, 2)*20)
		for x := int32(17); x < 23; x++ {
			if g := b.nameAt(x, 0, z); (g == "grass_block" || g == "gravel") && b.nameAt(x-1, 0, z) == "water" && b.empty(x, 1, z) && z < 13 {
				b.set(x, 0, z, "grass_block")
				b.set(x, 1, z, "sugar_cane")
				b.set(x, 2, z, "sugar_cane")
				break
			}
		}
	}
}

func teaHouse(b *bld, o Opt) {
	p := [][4]string{{"dark_oak", "deepslate_tile", "cherry", "red"}, {"spruce", "dark_prismarine", "birch", "blue"}, {"cherry", "polished_blackstone_brick", "cherry", "pink"}}[o.Style]
	post, frame := p[0]+"_log", "stripped_"+p[0]+"_log"
	const W, D = 20, 14
	st, sl, full := family(p[1])
	// a raised deck on stone footings, with the house set back on it
	for x := int32(0); x <= W; x++ {
		for z := int32(0); z <= D; z++ {
			b.set(x, 1, z, p[0]+"_planks")
			if (x%4 == 0 || x == W) && (z%7 == 0) {
				b.set(x, 0, z, "stone_bricks")
			}
			if x == 0 || z == 0 || x == W || z == D {
				b.set(x, 1, z, p[0]+"_slab[type=top]")
			}
		}
	}
	b.fill(3, 1, 3, W-3, 1, D-3, "spruce_planks")
	for x := int32(4); x < W-3; x++ { // straw mats laid two by one
		for z := int32(4); z < D-3; z++ {
			if ((x-4)/2+(z-4))%2 == 0 {
				b.set(x, 1, z, "stripped_bamboo_block[axis=x]")
			} else {
				b.set(x, 1, z, "stripped_bamboo_block[axis=z]")
			}
		}
	}
	b.fill(4, 2, 4, W-4, 6, D-4, "air")
	for x := int32(3); x <= W-3; x++ {
		for _, z := range []int32{3, D - 3} {
			if (x-3)%2 == 0 && (x-3)%4 == 0 || x == W-3 {
				b.post(x, z, 2, 5, post)
			} else {
				b.set(x, 2, z, p[0]+"_planks")
				b.set(x, 3, z, "white_stained_glass_pane")
				b.set(x, 4, z, "white_stained_glass_pane")
				b.set(x, 5, z, "white_concrete")
			}
		}
	}
	for z := int32(3); z <= D-3; z++ {
		for _, x := range []int32{3, W - 3} {
			if (z-3)%4 == 0 {
				b.post(x, z, 2, 5, post)
			} else {
				b.set(x, 2, z, p[0]+"_planks")
				b.set(x, 3, z, "white_stained_glass_pane")
				b.set(x, 4, z, "white_stained_glass_pane")
				b.set(x, 5, z, "white_concrete")
			}
		}
	}
	b.walls(3, 6, 3, W-3, 6, D-3, frame+"[axis=x]")
	b.beam(3, 6, 3, 3, D-3, frame)
	b.beam(W-3, 6, 3, W-3, D-3, frame)
	// deck posts
	for x := int32(1); x < W; x += 6 {
		for _, z := range []int32{1, D - 1} {
			b.post(x, z, 2, 5, frame)
		}
	}
	for _, z := range []int32{1, 7, D - 1} {
		b.post(1, z, 2, 5, frame)
		b.post(W-1, z, 2, 5, frame)
	}
	b.beam(1, 6, 1, W-1, 1, frame)
	b.beam(1, 6, D-1, W-1, D-1, frame)
	b.beam(1, 6, 1, 1, D-1, frame)
	b.beam(W-1, 6, 1, W-1, D-1, frame)
	// a wide hipped skirt, then a gabled roof standing on it
	for k := int32(0); k < 6; k++ {
		a, c, e, f := -1+k, -1+k, W+1-k, D+1-k
		y := 6 + (k+1)*2/3
		half := (k+1)*2%3 != 0
		for x := a; x <= e; x++ {
			for z := c; z <= f; z++ {
				if x != a && x != e && z != c && z != f {
					continue
				}
				switch {
				case half:
					b.set(x, y+1, z, sl)
					b.set(x, y, z, sl+"[type=top]")
				default:
					b.set(x, y, z, full)
				}
			}
		}
	}
	for _, q := range [][2]int32{{-1, -1}, {W + 1, -1}, {-1, D + 1}, {W + 1, D + 1}} { // tips that turn up
		b.set(q[0], 7, q[1], full)
		b.set(q[0], 8, q[1], sl)
		b.set(q[0]+sign2(q[0]), 8, q[1], sl)
		b.set(q[0], 8, q[1]+sign2(q[1]), sl)
	}
	b.fill(4, 7, 4, W-4, 9, D-4, "air")
	h := b.pitched(4, 4, W-4, D-4, 10, "x", p[1], p[0], "white_concrete", 1, 1)
	b.fill(4, 10, 4, W-4, 10, 4, "")
	for x := int32(3); x <= W-3; x++ {
		b.set(x, h, D/2, full)
	}
	b.set(2, h, D/2, st+"[facing=east]")
	b.set(W-2, h, D/2, st+"[facing=west]")
	b.set(3, h+1, D/2, sl)
	b.set(W-3, h+1, D/2, sl)
	for x := int32(4); x <= W-4; x += 4 {
		b.beam(x, 6, 4, x, D-4, frame)
	}
	// sliding doors stand open to the deck
	b.fill(8, 2, D-3, 10, 4, D-3, "air")
	b.set(8, 2, D-3, "birch_trapdoor[facing=east,half=bottom,open=true]")
	b.fill(8, 2, D-3, 8, 4, D-3, "air")
	b.fill(W-3, 2, 8, W-3, 3, 9, "air")
	b.climb(8, 1, D+1, "north", "stone_brick", 3, 1, true)
	b.fill(8, 1, D+1, 10, 1, D+1, "stone_brick_slab")
	// the tea room, round a sunken hearth
	b.set(8, 1, 7, "campfire[lit=true]")
	for _, q := range [][2]int32{{7, 6}, {8, 6}, {9, 6}, {7, 7}, {9, 7}, {7, 8}, {8, 8}, {9, 8}} {
		b.set(q[0], 1, q[1], "polished_blackstone")
	}
	b.set(8, 5, 7, "iron_chain[axis=y]")
	b.set(8, 4, 7, "iron_chain[axis=y]")
	b.set(8, 6, 7, frame+"[axis=z]")
	for _, q := range [][2]int32{{6, 6}, {6, 8}, {10, 6}, {10, 8}} {
		b.set(q[0], 2, q[1], p[3]+"_carpet")
	}
	b.fill(6, 2, 4, 9, 2, 4, p[0]+"_slab")
	b.set(6, 3, 4, "")
	b.set(4, 2, 4, p[0]+"_planks") // the alcove
	b.set(4, 2, 5, p[0]+"_planks")
	b.set(4, 2, 6, p[0]+"_planks")
	b.set(4, 3, 5, "potted_flowering_azalea_bush")
	b.set(4, 3, 4, "decorated_pot[facing=east]")
	b.set(4, 3, 6, "candle[candles=3,lit=true]")
	b.set(4, 2, 9, "barrel[facing=east]")
	b.set(4, 3, 9, "potted_bamboo")
	b.set(4, 2, 10, "bookshelf")
	b.set(5, 2, 10, "bookshelf")
	b.set(5, 3, 10, "lantern[hanging=false]")
	// a screen, and the sleeping room beyond
	for z := int32(4); z <= D-4; z++ {
		if z == 6 || z == 7 {
			continue
		}
		b.set(12, 2, z, p[0]+"_planks")
		b.set(12, 3, z, "white_stained_glass_pane")
		b.set(12, 4, z, "white_stained_glass_pane")
	}
	b.fill(12, 5, 4, 12, 5, D-4, "white_concrete")
	b.bed(14, 2, 5, "north", "white")
	b.bed(15, 2, 5, "north", "white")
	b.set(13, 2, 4, "barrel[facing=south]")
	b.set(13, 3, 4, "lantern[hanging=false]")
	b.set(16, 2, 4, "chest[facing=south]")
	b.fill(13, 2, 10, 14, 2, 10, p[0]+"_slab[type=top]")
	b.set(13, 3, 10, "candle[candles=2,lit=true]")
	b.set(14, 3, 10, "decorated_pot[facing=north]")
	b.set(13, 2, 9, p[3]+"_carpet")
	b.set(16, 2, 10, "bookshelf")
	b.set(16, 3, 10, "potted_fern")
	b.hang(16, 6, 7, 0)
	b.hang(12, 6, 7, 0)
	b.set(12, 5, 7, "lantern[hanging=true]")
	b.set(4, 5, 7, "lantern[hanging=true]")
	for _, x := range []int32{7, 13} {
		b.set(x, 5, D-1, "lantern[hanging=true]")
	}
	b.set(2, 2, 3, "potted_bamboo")
	b.set(6, 2, D-2, "potted_azalea_bush")
	// a pocket garden in front
	for i := int32(0); i < 4; i++ {
		b.set(9+i%2, 0, D+2+i*2, "smooth_stone")
		b.set(8+i%2, 0, D+3+i*2, "polished_andesite")
	}
	b.at(4, 0, D+4, 0, func() { lampPost(b, 2) })
	b.boulder(2, .4, D+6, 1.6, 1.8, 1.3, "stone*3|mossy_cobblestone|andesite")
	b.tree(p[2], 16, 0, D+5, 0)
	b.disc(12.5, 0, D+8, 2, 1.3, 0, "water")
	b.disc(12.5, -1, D+8, 2, 1.3, 0, "gravel")
	b.disc(12.5, 0, D+8, 2.9, 2.2, 1, "mossy_cobblestone*2|stone|moss_block")
	b.set(12, 1, D+8, "lily_pad")
	for i := int32(0); i < 26; i++ {
		x, z := int32(b.rnd(i, 62, 1)*21), D+2+int32(b.rnd(i, 63, 1)*8)
		if b.empty(x, 1, z) && (b.empty(x, 0, z) || soil(b.nameAt(x, 0, z))) && abs(x-9) > 1 {
			b.set(x, 0, z, "moss_block*2|grass_block")
			b.set(x, 1, z, "fern*2|short_grass*2|pink_petals[flower_amount=4]*2|azalea")
		}
	}
}

func sign2(a int32) int32 {
	if a <= 0 {
		return -1
	}
	return 1
}

func burrow(b *bld, o Opt) {
	c := [][3]string{{"green_concrete", "spruce", "red"}, {"blue_concrete", "dark_oak", "blue"}, {"yellow_concrete", "birch", "green"}}[o.Style]
	wood := c[1]
	w := wood + "_planks"
	const cx, cz = 17.0, 13.0
	hill := func(x, z int32) float64 {
		q := math.Hypot((float64(x)-cx)/17.5, (float64(z)-cz)/14.5) + (b.noise(float64(x), float64(z), 7, 190)-.5)*.1
		if q >= 1 {
			return 0
		}
		return 9.4 * math.Pow(1-math.Pow(q, 2.6), .6)
	}
	const face = 21 // the front wall
	for x := int32(0); x <= 35; x++ {
		for z := int32(0); z < face; z++ {
			h := int32(math.Round(hill(x, z)))
			if z > face-3 && abs(x-17) < 13 { // it leans out over the front
				h = max(h, 6)
			}
			for y := int32(1); y <= h; y++ {
				b.set(x, y, z, "dirt")
			}
			if h > 0 {
				b.set(x, h, z, "grass_block")
			}
		}
	}
	// the front: stone and timber, with round windows and a round door
	for x := int32(3); x <= 31; x++ {
		top := int32(5)
		if abs(x-17) > 11 {
			top = 5 - (abs(x-17)-11)*2
		}
		for y := int32(1); y <= top; y++ {
			b.set(x, y, face, "stone*3|cobblestone*2|mossy_cobblestone|andesite")
		}
	}
	round := func(x, y int32, in string) { // a ring three across, with the corners rounded off
		for dx := int32(-2); dx <= 2; dx++ {
			for dy := int32(-2); dy <= 2; dy++ {
				q := abs(dx) + abs(dy)
				switch {
				case q > 3:
				case abs(dx) == 2 || abs(dy) == 2 || q == 3:
					b.set(x+dx, y+dy, face, "stripped_"+wood+"_log")
				default:
					b.set(x+dx, y+dy, face, in)
				}
			}
		}
	}
	// rooms, dug out one at a time: x1, z1, x2, z2
	for _, r := range [][4]int32{{14, 5, 20, 20}, {6, 12, 12, 20}, {22, 12, 28, 20}, {8, 5, 12, 10}, {22, 5, 27, 10}} {
		b.fill(r[0]-1, 0, r[1]-1, r[2]+1, 5, r[3], w)
		b.walls(r[0]-1, 1, r[1]-1, r[2]+1, 5, r[3], w)
		b.fill(r[0], 1, r[1], r[2], 4, r[3], "air")
		b.fill(r[0], 5, r[1], r[2], 5, r[3], w)
		for x := r[0]; x <= r[2]; x++ { // curved ceilings
			if x == r[0] || x == r[2] {
				f := "west"
				if x == r[2] {
					f = "east"
				}
				for z := r[1]; z <= r[3]; z++ {
					b.set(x, 4, z, wood+"_stairs[facing="+f+",half=top]")
				}
			}
		}
	}
	for z := int32(5); z <= 20; z += 5 { // ribs down the hall
		for _, x := range []int32{13, 21} {
			b.post(x, z, 1, 4, "stripped_"+wood+"_log")
		}
		b.beam(14, 5, z, 20, z, "stripped_"+wood+"_log")
	}
	b.fill(3, 1, face, 31, 0, face, "")
	round(17, 3, c[0])
	b.fill(16, 1, face, 18, 4, face, c[0])
	b.set(16, 4, face, "stripped_"+wood+"_log")
	b.set(18, 4, face, "stripped_"+wood+"_log")
	b.set(17, 4, face, c[0])
	b.door(17, 1, face, "south", wood, 1)
	b.set(17, 3, face, "yellow_stained_glass")
	for _, x := range []int32{9, 25} {
		round(x, 3, "yellow_stained_glass_pane")
		b.set(x, 3, face, "stripped_"+wood+"_log")
		b.windowBox(x-1, 0, face, "south", 3, wood)
	}
	for x := int32(4); x <= 30; x++ { // turf hanging over the edge
		if b.rnd(x, 64, 1) < .8 && abs(x-17) < 13 {
			b.set(x, 6, face, "grass_block")
			if b.rnd(x, 65, 1) < .4 {
				b.set(x, 5, face+1, "oak_leaves|azalea_leaves")
			}
			if b.rnd(x, 66, 1) < .6 {
				b.set(x, 6, face+1, wood+"_slab[type=top]")
			}
		}
	}
	// ways through
	b.fill(13, 1, 15, 13, 3, 16, "air")
	b.fill(21, 1, 15, 21, 3, 16, "air")
	b.door(13, 1, 8, "east", wood, 1)
	b.door(21, 1, 8, "west", wood, 1)
	b.set(13, 3, 8, w)
	b.set(21, 3, 8, w)
	// the hall
	b.rug(16, 1, 9, 18, 19, c[2], "yellow")
	b.set(14, 1, 20, "decorated_pot[facing=east]")
	b.set(20, 1, 20, "barrel[facing=up]")
	b.set(20, 2, 20, "potted_red_tulip")
	b.shelves(16, 1, 5, "north", 3, 3, wood)
	b.set(14, 1, 5, wood+"_stairs[facing=north]")
	b.set(20, 1, 5, wood+"_stairs[facing=north]")
	b.set(14, 1, 12, "chest[facing=east]")
	b.set(20, 1, 12, "barrel[facing=west]")
	b.set(20, 2, 12, "candle[candles=3,lit=true]")
	for _, z := range []int32{7, 13, 18} {
		b.hang(17, 5, z, 0)
	}
	// the parlour, with a fire
	b.hearth(6, 1, 18, "west", 5, 5, "stone_bricks*3|andesite", "stone_brick")
	b.fill(6, 5, 16, 6, 10, 16, "stone_bricks*3|cobblestone")
	b.chimney(6, 16, 7, 11, 1, 1, "stone_bricks*3|cobblestone", "stone_brick")
	b.rug(8, 1, 14, 10, 18, c[2], "white")
	b.set(8, 1, 13, wood+"_stairs[facing=north]")
	b.set(9, 1, 13, wood+"_stairs[facing=north]")
	b.set(10, 1, 13, wood+"_stairs[facing=north]")
	b.set(11, 1, 19, wood+"_stairs[facing=south]")
	b.set(12, 1, 19, "barrel[facing=up]")
	b.set(12, 2, 19, "potted_oxeye_daisy")
	b.shelves(11, 1, 12, "north", 2, 3, wood)
	b.set(7, 1, 20, "bookshelf")
	b.set(8, 1, 20, wood+"_slab[type=top]")
	b.set(9, 1, 20, wood+"_slab[type=top]")
	b.set(10, 1, 20, wood+"_slab[type=top]")
	b.set(9, 2, 20, "candle[candles=2,lit=true]")
	b.hang(9, 5, 16, 0)
	// the kitchen, and a table by the window
	b.kitchen(28, 1, 13, "east", 5, wood, true)
	b.table(24, 1, 17, 25, 18, wood, wood, true)
	b.set(22, 1, 12, "barrel[facing=up]")
	b.set(23, 1, 12, "barrel[facing=up]")
	b.set(22, 2, 12, "barrel[facing=south]")
	b.set(24, 1, 12, "hay_block")
	b.set(28, 1, 19, "composter")
	b.set(28, 1, 20, "barrel[facing=up]")
	b.set(28, 2, 20, "cake")
	b.hang(25, 5, 15, 0)
	b.hang(23, 5, 19, 0)
	// a store for the pantry, and the bedroom
	for i, z := range []int32{5, 6, 7} {
		b.set(8, 1, z, "barrel[facing=east]")
		b.set(8, 2, z, []string{"barrel[facing=east]", "hay_block", "barrel[facing=east]"}[i])
		b.set(8, 3, z, []string{"pumpkin", "barrel[facing=east]", "melon"}[i])
	}
	b.set(10, 1, 5, "chest[facing=south]")
	b.set(11, 1, 5, "barrel[facing=up]")
	b.set(11, 2, 5, "lantern[hanging=false]")
	b.set(12, 1, 5, "pumpkin")
	b.set(8, 1, 10, "water_cauldron[level=3]")
	b.set(9, 1, 10, "barrel[facing=up]")
	b.set(10, 1, 10, "barrel[facing=up]")
	b.set(10, 2, 10, "cake")
	b.double(24, 1, 5, "north", c[2], wood)
	b.wardrobe(22, 1, 5, "north", wood)
	b.set(27, 1, 9, "chest[facing=west]")
	b.set(27, 1, 10, "bookshelf")
	b.set(26, 1, 10, "bookshelf")
	b.set(26, 2, 10, "candle[candles=3,lit=true]")
	b.set(23, 1, 10, wood+"_stairs[facing=south]")
	b.rug(24, 1, 8, 25, 9, c[2], c[2])
	b.hang(24, 5, 8, 0)
	// the garden
	b.path([][3]int32{{17, 0, face + 1}, {17, 0, face + 4}, {15, 0, face + 8}}, "dirt_path*4|gravel|coarse_dirt", 3, true)
	b.set(16, 0, face+1, "cobblestone")
	b.set(18, 0, face+1, "cobblestone")
	for x := int32(5); x <= 29; x++ {
		if abs(x-17) > 2 {
			if x%6 == 5 {
				b.set(x, 1, face+6, "stripped_"+wood+"_log")
			} else {
				b.set(x, 1, face+6, wood+"_fence")
			}
		}
	}
	for x := int32(6); x <= 13; x++ { // a vegetable patch on one side, flowers on the other
		for z := int32(face + 3); z <= face+5; z++ {
			if z == face+4 && x == 9 {
				b.set(x, 0, z, "water")
				continue
			}
			b.set(x, 0, z, "farmland[moisture=7]")
			b.set(x, 1, z, []string{"carrots[age=7]", "potatoes[age=7]", "wheat[age=7]"}[z-face-3])
		}
	}
	b.scatter(21, face+2, 29, face+5, "poppy*2|cornflower*2|oxeye_daisy*2|allium|dandelion|short_grass*2", .8)
	b.set(14, 1, face+2, wood+"_stairs[facing=north]")
	b.set(13, 1, face+2, wood+"_stairs[facing=north]")
	b.set(20, 1, face+2, "barrel[facing=up]")
	b.at(20, 0, face+6, 0, func() { lampPost(b, 1) })
	// flowers and a small tree on the roof
	b.tree("oak", 25, int32(math.Round(hill(25, 9))), 9, 0)
	b.scatter(2, 2, 33, face-1, "short_grass*7|poppy|dandelion|oxeye_daisy|cornflower", .3)
}

func mushroomHouse(b *bld, o Opt) {
	c := [][4]string{{"red_mushroom_block", "white_concrete", "spruce", "red"}, {"brown_mushroom_block", "mushroom_stem", "oak", "yellow"}, {"warped_wart_block", "shroomlight", "warped", "cyan"}}[o.Style]
	const cx, cz = 12.0, 12.0
	ci := int32(cx)
	stem := "mushroom_stem"
	for y := int32(0); y <= 9; y++ { // a stem that swells at the foot
		r := 4.3 + 1.5*math.Pow(1-float64(y)/9, 3)
		b.disc(cx, float64(y), cz, r, r, 1.4, stem)
		if y > 0 {
			b.disc(cx, float64(y), cz, r-1.3, r-1.3, 0, "air")
		}
	}
	b.disc(cx, 0, cz, 4.6, 4.6, 0, c[2]+"_planks")
	// the cap: a deep dome with the gills showing underneath
	const base = 9
	cap := func(dx, dz float64) float64 { // height of the cap over its rim
		q := math.Hypot(dx, dz) / 10.4
		if q >= 1 {
			return -1
		}
		return 9.6 * math.Pow(1-math.Pow(q, 1.9), .66)
	}
	for x := int32(0); x <= 24; x++ {
		for z := int32(0); z <= 24; z++ {
			dx, dz := float64(x)-cx, float64(z)-cz
			h := cap(dx, dz)
			if h < 0 {
				continue
			}
			q := math.Hypot(dx, dz)
			if q > 3.4 {
				b.set(x, base, z, stem)
			}
			if q > 7.6 {
				b.set(x, base, z, c[0])
				b.set(x, base-1, z, c[0])
			}
			for y := int32(1); y <= int32(math.Round(h)); y++ {
				in := cap(dx*1.16, dz*1.16) - 1.1
				if q < 8.2 && float64(y) <= in {
					b.set(x, base+y, z, "air")
				} else {
					b.set(x, base+y, z, c[0])
				}
			}
		}
	}
	for i := int32(0); i < 12; i++ { // spots
		a, e := float64(i)*2.4, math.Sqrt((float64(i)+.4)/12)
		q := 10 * e
		x, z := cx+math.Cos(a)*q, cz+math.Sin(a)*q
		r := .9 + b.rnd(i, 82, 1)*.7
		for dx := -2.0; dx <= 2; dx++ {
			for dz := -2.0; dz <= 2; dz++ {
				if math.Hypot(dx, dz) > r+.2 {
					continue
				}
				X, Z := int32(math.Round(x+dx)), int32(math.Round(z+dz))
				for y := int32(base + 10); y >= base; y-- {
					if b.nameAt(X, y, Z) == strings.TrimPrefix(c[0], "minecraft:") {
						b.set(X, y, Z, c[1])
						if y > base && b.nameAt(X, y-1, Z) == c[0] && math.Hypot(float64(X)-cx, float64(Z)-cz) > 8 {
							b.set(X, y-1, Z, c[1])
						}
						break
					}
				}
			}
		}
	}
	b.disc(cx, base, cz, 7, 7, 0, c[2]+"_planks")
	// the crooked chimney
	b.fill(ci-5, base+4, ci-3, ci-5, base+9, ci-3, "stone_bricks*2|cobblestone")
	b.set(ci-6, base+9, ci-3, "cobblestone")
	b.set(ci-6, base+10, ci-3, "cobblestone")
	b.set(ci-6, base+11, ci-3, "campfire[lit=true]")
	// round windows
	for _, q := range []struct {
		x, y, z int32
	}{{ci + 5, 3, ci}, {ci - 5, 3, ci}, {ci, 5, ci + 4}, {ci, 4, ci - 5}} {
		b.set(q.x, q.y, q.z, "yellow_stained_glass")
		b.set(q.x, q.y+1, q.z, "yellow_stained_glass")
		in := [2]int32{sign0(ci - q.x), sign0(ci - q.z)}
		for y := q.y; y <= q.y+1; y++ {
			if y < 5 || q.z == ci+4 {
				b.set(q.x+in[0], y, q.z+in[1], "air")
			}
		}
	}
	for i := 0; i < 5; i++ { // dormers in the cap
		a := float64(i)*1.2566 + .3
		for k := 7.2; k < 10; k += .5 {
			x, z := int32(math.Round(cx+math.Cos(a)*k)), int32(math.Round(cz+math.Sin(a)*k))
			for y := int32(base + 2); y <= base+3; y++ {
				if g := b.nameAt(x, y, z); g == c[0] || g == c[1] {
					b.set(x, y, z, "yellow_stained_glass")
				}
			}
		}
	}
	// the way in
	b.fill(ci-2, 1, ci+4, ci+2, 4, ci+6, stem)
	b.fill(ci-1, 1, ci+3, ci+1, 3, ci+5, "air")
	b.fill(ci-1, 0, ci+4, ci+1, 0, ci+5, c[2]+"_planks")
	b.fill(ci, 0, ci+4, ci, 0, ci+7, "stone_bricks")
	b.door(ci, 1, ci+6, "south", c[2], 1)
	b.set(ci-1, 3, ci+7, c[2]+"_slab[type=top]")
	b.set(ci, 3, ci+7, c[2]+"_slab[type=top]")
	b.set(ci+1, 3, ci+7, c[2]+"_slab[type=top]")
	b.set(ci+1, 2, ci+7, "lantern[hanging=true]")
	// kitchen and sitting room below
	b.spiral(cx, cz, 3, 1, base+1, 320, true, c[2]+"_slab", c[2]+"_planks")
	put := func(x, y, z int32, s string) {
		for _, q := range b.steps3 {
			if y >= q[1]-1 && y < q[1]+3 && abs(q[0]-x)+abs(q[2]-z) < 1 {
				return
			}
		}
		if b.empty(x, y, z) {
			b.set(x, y, z, s)
		}
	}
	put(ci-4, 1, ci+1, "smoker[facing=east,lit=true]")
	put(ci-4, 1, ci, "water_cauldron[level=3]")
	put(ci-4, 1, ci+2, "barrel[facing=up]")
	put(ci-3, 1, ci+3, "barrel[facing=up]")
	b.set(ci-3, 2, ci+3, "potted_red_mushroom")
	put(ci+3, 1, ci+3, "crafting_table")
	put(ci, 1, ci, c[2]+"_fence")
	b.set(ci, 2, ci, c[2]+"_pressure_plate")
	put(ci-1, 1, ci, c[2]+"_stairs[facing=west]")
	put(ci+1, 1, ci, c[2]+"_stairs[facing=east]")
	b.hang(ci, base, ci, 2)
	b.set(ci-3, 4, ci+2, "")
	// a big round room under the cap
	for _, q := range b.steps3 {
		b.fill(q[0], max(q[1], base), q[2], q[0], max(q[1]+3, base), q[2], "air")
	}
	last := b.steps3[len(b.steps3)-1]
	b.set(last[0], base, last[2], c[2]+"_planks")
	b.set(last[0], base+1, last[2], "air")
	b.mat(cx, base+1, cz, 2.6, c[3], "white")
	y := int32(base + 1)
	b.double(ci-6, y, ci+3, "west", c[3], map[string]string{"spruce": "spruce", "oak": "oak", "warped": "warped"}[c[2]])
	b.set(ci-6, y, ci-1, "")
	b.set(ci+5, y, ci+3, "bookshelf")
	b.set(ci+5, y+1, ci+3, "bookshelf")
	b.set(ci+5, y, ci+2, "bookshelf")
	b.set(ci+5, y+1, ci+2, "candle[candles=3,lit=true]")
	b.set(ci+4, y, ci+4, "bookshelf")
	b.set(ci+4, y+1, ci+4, "potted_brown_mushroom")
	b.set(ci+6, y, ci, c[2]+"_slab[type=top]")
	b.set(ci+6, y, ci+1, c[2]+"_slab[type=top]")
	b.set(ci+6, y+1, ci, "decorated_pot[facing=west]")
	b.set(ci+5, y, ci, c[2]+"_stairs[facing=west]")
	b.set(ci, y, ci+6, "chest[facing=north]")
	b.set(ci+1, y, ci+6, "barrel[facing=up]")
	b.set(ci+1, y+1, ci+6, "lantern[hanging=false]")
	b.set(ci-5, y, ci-3, "campfire[lit=true]")
	b.set(ci-6, y, ci-3, "stone_bricks")
	b.set(ci-5, y, ci-4, "stone_bricks")
	b.fill(ci-5, y+2, ci-3, ci-5, base+4, ci-3, "stone_bricks*2|cobblestone")
	b.set(ci-4, y, ci-1, c[2]+"_stairs[facing=south]")
	b.hang(ci+1, base+8, ci+1, 2)
	b.set(ci+1, base+8, ci+1, c[0])
	// a smaller one beside it, and a garden
	for q := int32(0); q < 2; q++ {
		x, z, h := 22+q*0, 20-q*17, 5+q*2
		b.post(x, z, 0, h, stem)
		b.disc(float64(x), float64(h+1), float64(z), 2.4, 2.4, 0, c[0])
		b.disc(float64(x), float64(h), float64(z), 3, 3, 1, c[0])
		b.disc(float64(x), float64(h+2), float64(z), 1.1, 1.1, 0, c[1])
		b.set(x+1, h, z, "shroomlight")
	}
	b.path([][3]int32{{ci, 0, ci + 8}, {ci + 1, 0, ci + 13}}, "dirt_path*4|gravel|podzol", 3, true)
	for i := int32(0); i < 40; i++ {
		a, q := b.rnd(i, 83, 1)*6.28, 7+b.rnd(i, 84, 1)*5
		x, z := int32(cx+math.Cos(a)*q), int32(cz+math.Sin(a)*q)
		if !b.empty(x, 1, z) || !b.empty(x, 0, z) || abs(x-ci) < 3 && z > ci {
			continue
		}
		if i%4 == 0 {
			b.set(x, 0, z, "podzol")
			b.set(x, 1, z, "red_mushroom|brown_mushroom")
		} else {
			b.set(x, 0, z, "moss_block*2|grass_block*3")
			b.set(x, 1, z, "fern*3|short_grass*3|allium|blue_orchid|azalea")
		}
	}
}

func sign0(a int32) int32 {
	switch {
	case a > 0:
		return 1
	case a < 0:
		return -1
	}
	return 0
}
