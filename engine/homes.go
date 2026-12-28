package main

import (
	"math"
	"strings"
)

// Furnished houses, shops and workshops.

var cosy = []style{
	{name: "Timber and plaster", base: "cobblestone*4|mossy_cobblestone|stone*2|andesite", wall: "white_terracotta*6|calcite*2|smooth_sandstone", upper: "white_terracotta*6|calcite*2|smooth_sandstone", frame: "dark_oak_log", roof: "dark_oak*5|spruce", trim: "spruce", floor: "spruce_planks", wood: "spruce", glass: "glass_pane", cloth: "red", cloth2: "white", stone: "stone_bricks*4|cracked_stone_bricks|andesite", stoneStair: "stone_brick", leaf: "oak", inner: "white_terracotta*3|calcite"},
	{name: "Stone and slate", base: "stone_bricks*4|cracked_stone_bricks|mossy_stone_bricks", wall: "stone*4|andesite*3|cobblestone*2|stone_bricks", upper: "calcite*4|white_terracotta*3|diorite", frame: "spruce_log", roof: "deepslate_tile*5|cobbled_deepslate", trim: "dark_oak", floor: "oak_planks", wood: "dark_oak", glass: "glass_pane", cloth: "blue", cloth2: "light_gray", stone: "deepslate_bricks*4|cracked_deepslate_bricks|polished_deepslate", stoneStair: "deepslate_brick", leaf: "birch", inner: "birch_planks"},
	{name: "Brick and teal", base: "stone_bricks*3|andesite*2", wall: "bricks*6|granite|terracotta*.6", upper: "bricks*6|granite|terracotta*.6", frame: "stripped_dark_oak_log", roof: "warped*5|dark_prismarine", trim: "dark_oak", floor: "dark_oak_planks", wood: "dark_oak", glass: "glass_pane", cloth: "green", cloth2: "yellow", stone: "bricks*3|granite", stoneStair: "brick", leaf: "cherry", inner: "white_terracotta*3|calcite"},
}

func tavern(b *bld, o Opt) {
	s := cosy[o.Style]
	b.calm = true
	// ground floor, with the kitchen wing on its east side
	b.shell(0, 0, 16, 12, 1, 4, s, s.wall, 4)
	b.course(0, 0, 16, 12, 0, 1, s.base)
	b.shell(16, 2, 24, 10, 1, 4, s, s.wall, 4)
	b.course(16, 2, 24, 10, 0, 1, s.base)
	b.walls(16, 2, 3, 16, 4, 9, s.wall)
	// upstairs juts out over the street
	b.fill(0, 5, -1, 16, 5, 13, s.floor)
	b.shell(0, -1, 16, 13, 6, 4, s, s.upper, 4)
	b.beam(0, 5, -1, 16, -1, s.frame)
	b.beam(0, 5, 13, 16, 13, s.frame)
	for x := int32(0); x <= 16; x += 4 {
		b.eaves(x, 13, x, 13, 4, "south", s.trim)
		b.eaves(x, -1, x, -1, 4, "north", s.trim)
	}
	b.fill(1, 10, 0, 15, 10, 12, s.floor)
	b.fill(17, 5, 3, 24, 9, 9, "air")
	b.pitched(17, 2, 24, 10, 5, "x", s.roof, s.trim, s.wall, 1, 1)
	for x := int32(16); x <= 16; x++ { // the wing's roof stops at the house
		b.fill(x, 5, 1, x, 5, 1, s.frame)
	}
	b.fill(16, 6, 0, 16, 8, 12, s.upper)
	b.post(16, 4, 6, 9, s.frame)
	b.post(16, 8, 6, 9, s.frame)
	b.pitched(0, -1, 16, 13, 10, "x", s.roof, s.trim, s.upper, 1, 1)
	b.fill(1, 11, 1, 15, 11, 11, "air")
	for _, x := range []int32{4, 12} {
		b.dormer(x, 13, 11, s, 3)
	}
	for _, x := range []int32{0, 16} { // gable windows
		b.fill(x, 12, 5, x, 13, 7, s.glass)
	}
	// windows and doors
	b.door(8, 1, 12, "south", s.wood, 2)
	b.opening(3, 2, 12, "south", 3, 2, s, true)
	b.opening(12, 2, 12, "south", 2, 2, s, true)
	b.opening(3, 2, 0, "north", 2, 2, s, false)
	b.opening(0, 2, 10, "west", 1, 2, s, false)
	b.opening(0, 2, 1, "west", 2, 2, s, false)
	b.opening(19, 2, 10, "south", 3, 2, s, true)
	b.opening(24, 2, 4, "east", 1, 2, s, false)
	b.door(22, 1, 2, "north", s.wood, 1)
	for _, x := range []int32{2, 9} {
		b.opening(x, 7, 13, "south", 2, 2, s, true)
		b.windowBox(x, 5, 13, "south", 2, s.wood)
	}
	b.opening(14, 7, 13, "south", 1, 2, s, false)
	for _, x := range []int32{2, 9, 13} {
		b.opening(x, 7, -1, "north", 2, 2, s, false)
	}
	b.opening(0, 7, 9, "west", 2, 2, s, false)
	b.opening(0, 7, 1, "west", 1, 2, s, false)
	b.sign(7, 3, 13, "south", s.wood, "The\nCopper\nKettle", true)
	b.set(6, 4, 13, "lantern[hanging=true]")
	b.set(11, 4, 13, "lantern[hanging=true]")
	// the fire, whose chimney goes up the west end
	b.hearth(1, 1, 8, "west", 5, 10, s.stone, s.stoneStair)
	b.fill(1, 5, 5, 1, 17, 6, s.stone)
	b.chimney(1, 5, 15, 21, 2, 2, s.stone, s.stoneStair)
	// the bar
	bar := s.wood
	for x := int32(5); x <= 11; x++ {
		b.set(x, 1, 4, bar+"_stairs[facing=north,half=top]")
		if x%2 == 1 {
			b.set(x, 1, 6, bar+"_slab")
		}
		b.set(x, 1, 1, "barrel[facing=south]")
		b.set(x, 2, 1, []string{"barrel[facing=south]", "chiseled_bookshelf[facing=south]", "decorated_pot[facing=south]"}[x%3])
		if x%3 == 2 {
			b.set(x, 3, 1, bar+"_slab[type=top]")
		} else {
			b.set(x, 3, 1, "barrel[facing=south]")
		}
	}
	for z := int32(1); z <= 4; z++ {
		b.set(12, 1, z, bar+"_stairs[facing=west,half=top]")
	}
	b.set(12, 1, 4, bar+"_planks")
	b.set(5, 1, 4, bar+"_planks")
	b.set(12, 1, 2, bar+"_fence_gate[facing=east]")
	b.set(6, 2, 4, "candle[candles=3,lit=true]")
	b.set(8, 2, 4, "cake")
	b.set(10, 2, 4, "brewing_stand[has_bottle_0=true,has_bottle_1=true]")
	b.set(12, 2, 4, "lantern[hanging=false]")
	// tables, and a settle by the fire
	b.cafe(5, 1, 9, s.wood, "oak", 4)
	b.cafe(11, 1, 9, s.wood, "oak", 3)
	b.set(3, 1, 3, s.wood+"_stairs[facing=north]")
	b.set(2, 1, 3, s.wood+"_stairs[facing=north]")
	b.rug(3, 1, 5, 4, 7, s.cloth, s.cloth)
	b.set(1, 1, 11, "decorated_pot[facing=east]")
	b.set(2, 1, 11, "barrel[facing=up]")
	b.set(2, 2, 11, "potted_red_tulip")
	b.stairwell(14, 1, 9, "north", s.wood, 2, 5, "")
	b.post(13, 6, 1, 4, s.frame)
	b.set(13, 1, 7, s.wood+"_fence")
	b.set(13, 1, 8, s.wood+"_fence")
	b.set(13, 1, 9, s.frame)
	b.set(13, 2, 9, "candle[candles=2,lit=true]")
	for _, z := range []int32{3, 7} { // ceiling beams
		b.beam(1, 4, z, 12, z, s.frame)
	}
	b.hang(4, 4, 7, 0)
	b.hang(9, 4, 7, 0)
	b.hang(8, 4, 3, 0)
	b.set(2, 4, 3, "lantern[hanging=true]")
	b.beam(1, 4, 3, 12, 3, s.frame)
	b.set(2, 3, 3, "lantern[hanging=true]")
	// kitchen
	b.fill(16, 1, 6, 16, 2, 6, "air")
	b.door(16, 1, 6, "west", s.wood, 1)
	b.kitchen(17, 1, 3, "north", 5, s.wood, true)
	b.hearth(23, 1, 6, "east", 3, 9, s.stone, s.stoneStair)
	b.fill(23, 5, 7, 23, 10, 7, s.stone)
	b.chimney(23, 7, 10, 13, 1, 1, s.stone, s.stoneStair)
	b.fill(19, 1, 6, 21, 1, 6, s.wood+"_slab[type=top]")
	b.set(19, 2, 6, "cake")
	b.set(20, 2, 6, "decorated_pot[facing=south]")
	b.set(21, 2, 6, "candle[candles=3,lit=true]")
	b.set(17, 1, 9, "barrel[facing=up]")
	b.set(17, 2, 9, "barrel[facing=east]")
	b.set(18, 1, 9, "hay_block[axis=x]")
	b.set(23, 1, 9, "composter")
	b.beam(17, 5, 6, 23, 6, s.frame)
	b.hang(20, 5, 6, 0)
	// upstairs: a passage, with rooms on both sides
	b.fill(1, 6, 3, 15, 9, 3, s.inner)
	b.fill(1, 6, 6, 13, 9, 6, s.inner)
	b.fill(7, 6, 7, 7, 9, 12, s.inner)
	b.fill(13, 6, 7, 13, 9, 12, s.inner)
	b.fill(6, 6, 0, 6, 9, 2, s.inner)
	b.fill(11, 6, 0, 11, 9, 2, s.inner)
	b.fill(1, 6, 5, 1, 9, 6, s.stone)
	b.door(4, 6, 6, "north", s.wood, 1)
	b.door(10, 6, 6, "north", s.wood, 1)
	b.door(4, 6, 3, "south", s.wood, 1)
	b.door(9, 6, 3, "south", s.wood, 1)
	b.door(13, 6, 3, "south", s.wood, 1)
	b.fill(2, 6, 4, 13, 6, 5, s.cloth+"_carpet")
	b.double(1, 6, 7, "north", s.cloth, s.wood)
	b.double(1, 6, 7, "north", s.cloth, s.wood)
	b.set(4, 6, 7, "air")
	b.set(4, 7, 7, "air")
	b.set(6, 6, 12, "chest[facing=west]")
	b.set(6, 6, 11, s.wood+"_stairs[facing=east]")
	b.rug(2, 6, 10, 4, 11, s.cloth2, s.cloth2)
	b.desk(8, 6, 12, "west", s.wood)
	b.single(12, 6, 7, "north", s.cloth2, s.wood)
	b.set(12, 6, 12, "chest[facing=west]")
	b.fill(13, 6, 10, 13, 8, 11, "air") // a nook over the stairs
	b.set(8, 6, 7, "decorated_pot[facing=south]")
	b.rug(9, 6, 8, 11, 9, s.cloth, s.cloth2)
	b.single(1, 6, 0, "north", s.cloth, s.wood)
	b.set(5, 6, 0, "chest[facing=west]")
	b.single(7, 6, 0, "north", s.cloth2, s.wood)
	b.set(10, 6, 0, "barrel[facing=up]")
	b.set(10, 7, 0, "potted_cornflower")
	b.single(14, 6, 0, "north", s.cloth, s.wood)
	b.set(12, 6, 0, "chest[facing=south]")
	for _, q := range [][2]int32{{4, 9}, {10, 10}, {3, 1}, {8, 1}, {13, 1}, {5, 4}, {11, 5}} {
		b.set(q[0], 9, q[1], "lantern[hanging=true]")
	}
	b.set(14, 6, 12, s.wood+"_stairs[facing=south]")
	b.set(15, 6, 12, "barrel[facing=up]")
	b.set(15, 7, 12, "potted_fern")
	b.set(14, 6, 9, s.wood+"_fence")
	b.set(15, 6, 9, s.wood+"_fence")
	// a ladder to the landlord's loft
	for y := int32(6); y <= 10; y++ {
		b.set(15, y, 4, "ladder[facing=west]")
	}
	b.fill(16, 10, 4, 16, 10, 4, s.upper)
	b.double(6, 11, 4, "north", s.cloth, s.wood)
	b.desk(12, 11, 9, "south", s.wood)
	for _, q := range [][2]int32{{2, 9}, {3, 9}, {2, 3}, {3, 3}} {
		b.set(q[0], 11, q[1], "barrel[facing=up]")
	}
	b.set(2, 12, 9, "barrel[facing=up]")
	b.set(3, 12, 3, "lantern[hanging=false]")
	b.set(14, 11, 9, "hay_block[axis=x]")
	b.rug(6, 11, 6, 10, 8, s.cloth, s.cloth2)
	b.beam(1, 16, 6, 15, 6, s.frame)
	b.hang(8, 16, 6, 1)
	b.hang(13, 16, 6, 1)
	// outside
	b.path([][3]int32{{8, 0, 13}, {8, 0, 17}}, "cobblestone*3|gravel*2|dirt_path", 4, true)
	b.set(8, 0, 13, "stone_bricks")
	b.set(9, 0, 13, "stone_bricks")
	b.set(3, 1, 14, s.wood+"_stairs[facing=north]")
	b.set(4, 1, 14, s.wood+"_stairs[facing=north]")
	b.set(1, 1, 13, "barrel[facing=up]")
	b.set(1, 2, 13, "barrel[facing=up]")
	b.set(2, 1, 13, "barrel[facing=south]")
	b.set(14, 1, 13, "hay_block[axis=x]")
	b.set(15, 1, 13, "barrel[facing=up]")
	for x := int32(18); x <= 23; x++ {
		if x != 20 {
			b.set(x, 1, 11, "azalea_leaves|flowering_azalea_leaves*2")
		}
	}
	for _, x := range []int32{5, 12} {
		b.at(x, 0, 16, 0, func() { lampPost(b, 1) })
	}
}

func wizardTower(b *bld, o Opt) {
	p := []struct{ wall, dark, trim, roof, spot, glass, wood, floor, cloth, glow string }{
		{"stone_bricks*6|cracked_stone_bricks*2|mossy_stone_bricks*2|andesite*2", "deepslate_bricks*3|cobbled_deepslate", "polished_andesite", "purple_concrete*3|purple_terracotta*2", "amethyst_block", "purple_stained_glass", "dark_oak", "dark_oak_planks", "purple", "pearlescent_froglight"},
		{"deepslate_bricks*5|cracked_deepslate_bricks*2|polished_deepslate*2|deepslate_tiles", "polished_blackstone_bricks*3|blackstone", "waxed_cut_copper", "waxed_oxidized_cut_copper*3|waxed_weathered_cut_copper*2|dark_prismarine", "waxed_copper_block", "cyan_stained_glass", "warped", "spruce_planks", "cyan", "verdant_froglight"},
		{"calcite*5|white_terracotta*2|diorite*2|smooth_sandstone", "stone_bricks*3|andesite", "polished_granite", "blue_terracotta*2|blue_concrete*2|lapis_block*.6", "gold_block", "light_blue_stained_glass", "spruce", "oak_planks", "blue", "ochre_froglight"},
	}[o.Style]
	const c = 12.0
	ci := int32(c)
	// a rocky foot
	for x := int32(0); x <= 24; x++ {
		for z := int32(0); z <= 24; z++ {
			q := math.Hypot(float64(x)-c, float64(z)-c) + (b.noise(float64(x), float64(z), 4.5, 170)-.5)*4
			if q < 11 {
				b.set(x, 0, z, "grass_block*4|podzol*2|moss_block*2|coarse_dirt")
			}
			if h := int32((8.7 - q) * 1.5); h > 0 && !(z > ci && abs(x-ci) < 3) {
				for y := int32(1); y <= min(h, 3); y++ {
					b.set(x, y, z, "stone*4|mossy_cobblestone*2|andesite*2|moss_block")
				}
			}
		}
	}
	// the drum, which widens near the top
	wide := func(y int32) float64 {
		switch {
		case y < 3:
			return 6.6
		case y < 19:
			return 6
		case y == 19:
			return 6.6
		}
		return 7.4
	}
	for y := int32(0); y <= 31; y++ {
		r := wide(y)
		s := p.wall
		if y < 3 || y == 19 || y == 20 {
			s = p.dark
		} else if y == 7 || y == 13 || y == 25 || y == 31 {
			s = p.trim
		}
		b.disc(c, float64(y), c, r, r, 1, s)
		b.disc(c, float64(y), c, r-1, r-1, 0, "air")
	}
	ring(16, func(_ int, co, si float64) { // brackets where it widens
		b.set(int32(math.Round(c+co*7.2)), 19, int32(math.Round(c+si*7.2)), p.trim)
		b.set(int32(math.Round(c+co*7)), 18, int32(math.Round(c+si*7)), "stone_brick_wall")
	})
	for _, y := range []int32{0, 7, 13, 19, 25} {
		r := wide(y) - 1
		b.disc(c, float64(y), c, r, r, 0, p.floor)
	}
	// the roof leans as it climbs
	for y := 0; y < 21; y++ {
		f := float64(y) / 21
		r := 9 * math.Pow(1-f, .82)
		lean := f * f * 4.5
		s := p.roof
		if y == 0 {
			s = p.trim
		} else if b.rnd(int32(y), 7, 7) < .2 {
			s = p.spot + "*.5|" + p.roof
		}
		b.disc(c+lean, float64(31+y), c-lean*.4, max(.2, r), max(.2, r), 1.5, s)
		if y < 14 {
			b.disc(c+lean, float64(31+y), c-lean*.4, max(.1, r-1.5), max(.1, r-1.5), 0, "air")
		}
	}
	b.set(ci+5, 52, ci-2, p.spot)
	b.set(ci+5, 53, ci-2, "lightning_rod[facing=up]")
	for i := 0; i < 8; i++ { // ribs up the drum
		a := (float64(i)+.5)*math.Pi/4 + .1
		x, z := int32(math.Round(c+math.Cos(a)*7)), int32(math.Round(c+math.Sin(a)*7))
		if math.Sin(a) < .8 {
			for y := int32(1); y < 19; y++ {
				if b.empty(x, y, z) {
					b.set(x, y, z, map[bool]string{true: p.dark, false: "stone_brick_wall"}[y < 6])
				}
			}
		}
	}
	// a little turret hanging off the side, with its own hat
	tx, tz := c-7.4, c-3.0
	for y := int32(14); y <= 27; y++ {
		r := 2.4
		if y < 18 {
			r = float64(y-13) * .55
		}
		b.disc(tx, float64(y), tz, r, r, 0, map[bool]string{true: p.wall, false: p.dark}[y > 18])
		if y >= 20 && y < 25 {
			b.disc(tx, float64(y), tz, 1.3, 1.3, 0, "air")
		}
	}
	for y := 0; y < 9; y++ {
		r := 3.4 * (1 - float64(y)/9)
		b.disc(tx, float64(28+y), tz, r, r, 0, p.roof)
	}
	b.set(int32(tx), 37, int32(tz), "lightning_rod[facing=up]")
	b.set(int32(tx)-2, 22, int32(tz), p.glass)
	b.set(int32(tx)-2, 23, int32(tz), p.glass)
	b.set(int32(tx), 22, int32(tz)-2, p.glass)
	b.set(int32(tx), 23, int32(tz)-2, p.glass)
	b.fill(int32(tx)+1, 20, int32(tz), int32(tx)+4, 21, int32(tz), "air")
	b.set(int32(tx), 20, int32(tz), "decorated_pot[facing=east]")
	b.set(int32(tx), 24, int32(tz), "lantern[hanging=true]")
	// little windows, lit from inside
	for _, y := range []int32{3, 9, 15, 21, 27} {
		ring(6, func(i int, co, si float64) {
			r := wide(y)
			a := float64(i)*math.Pi/3 + math.Pi/6 + float64(y)*.2
			if y == 3 && math.Sin(a) > .8 {
				return
			}
			x, z := int32(math.Round(c+math.Cos(a)*r)), int32(math.Round(c+math.Sin(a)*r))
			for h := y; h < y+2; h++ {
				if !b.empty(x, h, z) {
					b.set(x, h, z, p.glass)
				}
			}
		})
	}
	// the way in, up a few steps
	b.fill(ci-1, 1, ci+5, ci+1, 4, ci+7, "air")
	b.fill(ci-2, 1, ci+6, ci-2, 5, ci+7, p.dark)
	b.fill(ci+2, 1, ci+6, ci+2, 5, ci+7, p.dark)
	b.fill(ci-1, 4, ci+6, ci+1, 5, ci+7, p.dark)
	b.fill(ci-1, 0, ci+5, ci+1, 0, ci+7, "polished_deepslate")
	b.fill(ci-1, 1, ci+6, ci-1, 3, ci+6, p.trim)
	b.fill(ci+1, 1, ci+6, ci+1, 3, ci+6, p.trim)
	b.set(ci, 3, ci+6, p.glass)
	b.door(ci, 1, ci+6, "south", p.wood, 1)
	b.set(ci-1, 1, ci+7, "air")
	b.pitched(ci-2, ci+6, ci+2, ci+8, 6, "z", "dark_oak", "deepslate_tile", p.dark, 1, 0)
	b.set(ci-2, 5, ci+8, "air")
	b.set(ci-1, 3, ci+8, "air")
	b.set(ci, 5, ci+8, "dark_oak_fence")
	b.set(ci, 4, ci+8, "soul_lantern[hanging=true]")
	b.path([][3]int32{{ci, 0, ci + 8}, {ci, 0, ci + 12}}, "polished_deepslate*2|cobbled_deepslate|gravel", 3, true)
	// each flight takes about a quarter turn against the wall
	slab := p.wood + "_slab"
	a := 20.0
	var treads [][3]int32
	for i, y := range []int32{1, 8, 14, 20} {
		r := 4.0
		if y == 20 {
			r = 5
		}
		a = b.spiral(c, c, r, y, []int32{8, 14, 20, 26}[i], a, true, slab, p.wood+"_planks") - 26
		treads = append(treads, b.steps3...)
	}
	wall := func(y int32, deg float64, in float64, s string) (int32, int32) { // something against the wall
		q := deg * math.Pi / 180
		x, z := int32(math.Round(c+math.Cos(q)*in)), int32(math.Round(c+math.Sin(q)*in))
		for _, q := range treads { // never on the stairs, nor where you step on and off them
			if y >= q[1]-1 && y < q[1]+3 && abs(q[0]-x)+abs(q[2]-z) < 2 {
				return x, z
			}
		}
		if s != "" && b.empty(x, y, z) && !b.empty(x, y-1, z) {
			b.set(x, y, z, s)
		}
		return x, z
	}
	face := func(deg float64) string { // looking in from the wall
		d := math.Mod(deg+720, 360)
		switch {
		case d < 45 || d >= 315:
			return "west"
		case d < 135:
			return "north"
		case d < 225:
			return "east"
		}
		return "south"
	}
	_ = face
	// ground floor: a sitting room round the cauldron
	b.mat(c, 1, c, 2.6, p.cloth, "black")
	b.set(ci-1, 6, ci-3, "lantern[hanging=true]")
	b.set(ci, 1, ci, "soul_campfire[lit=true]")
	b.set(ci, 2, ci, "water_cauldron[level=3]")
	b.set(ci-2, 1, ci+1, "dark_oak_stairs[facing=west]")
	b.set(ci-2, 1, ci-1, "dark_oak_stairs[facing=west]")
	for d := 150.0; d < 260; d += 11 {
		for y := int32(1); y < 4; y++ {
			wall(y, d, 5, "bookshelf*4|chiseled_bookshelf[facing="+face(d)+"]|barrel[facing="+face(d)+"]")
		}
	}
	b.set(ci-3, 1, ci+3, "decorated_pot[facing=south]")
	b.set(ci+2, 1, ci+4, "barrel[facing=up]")
	b.set(ci+2, 2, ci+4, "potted_red_mushroom")
	// first floor: the library
	for d := 0.0; d < 360; d += 7 {
		for y := int32(8); y < 12; y++ {
			q := d * math.Pi / 180
			if g := b.nameAt(int32(math.Round(c+math.Cos(q)*6)), y, int32(math.Round(c+math.Sin(q)*6))); y > 8 && strings.HasSuffix(g, "glass") {
				break
			}
			wall(y, d, 5, "bookshelf*5|chiseled_bookshelf[facing="+face(d)+"]")
		}
	}
	b.set(ci, 8, ci, "lectern[facing=south,has_book=false]")
	b.set(ci-1, 8, ci+1, p.wood+"_slab[type=top]")
	b.set(ci-1, 9, ci+1, "candle[candles=4,lit=true]")
	b.disc(c, 8, c, 2.2, 2.2, 0, "")
	b.chandelier(ci, 13, ci, 1, 1, "dark_oak")
	// second floor: the laboratory
	for i, d := range []float64{100, 118, 136, 154, 172, 190, 208} {
		x, z := wall(14, d, 5, []string{"barrel[facing=up]", p.wood + "_slab[type=top]", "barrel[facing=up]", "water_cauldron[level=3]", "barrel[facing=up]", p.wood + "_slab[type=top]", "blast_furnace[facing=" + face(d) + ",lit=true]"}[i])
		if t := []string{"brewing_stand[has_bottle_0=true]", "decorated_pot[facing=south]", "candle[candles=3,lit=true]", "", "brewing_stand[has_bottle_1=true,has_bottle_2=true]", "candle[candles=2,lit=true]", ""}[i]; t != "" && b.empty(x, 15, z) && !b.empty(x, 14, z) && b.nameAt(x, 14, z) != p.wood+"_stairs" {
			b.set(x, 15, z, t)
		}
	}
	b.set(ci-1, 14, ci-1, "obsidian")
	b.set(ci-1, 15, ci-1, "enchanting_table")
	b.set(ci-1, 14, ci-1, "")
	b.set(ci-1, 14, ci-1, "enchanting_table")
	b.set(ci-1, 15, ci-1, "air")
	b.set(ci-3, 14, ci-1, "amethyst_block")
	b.set(ci-3, 15, ci-1, "amethyst_cluster[facing=up]")
	b.set(ci+1, 14, ci+2, "amethyst_block")
	b.set(ci+1, 15, ci+2, "amethyst_cluster[facing=up]")
	b.hang(ci, 19, ci, 1)
	// third floor: the bedroom
	b.mat(c, 20, c, 3.4, p.cloth, "white")
	bx := ci - 2
	b.double(bx, 20, ci-2, "north", p.cloth, "dark_oak")
	b.fill(bx, 20, ci-3, bx+3, 21, ci-3, "bookshelf")
	b.fill(bx+1, 21, ci-2, bx+2, 21, ci-2, "air")
	b.set(ci-4, 20, ci+4, "decorated_pot[facing=north]")
	b.set(ci-3, 20, ci+5, p.wood+"_slab[type=top]")
	b.set(ci-3, 21, ci+5, "candle[candles=3,lit=true]")
	b.set(ci-3, 20, ci+4, p.wood+"_stairs[facing=north]")
	b.hang(ci, 25, ci, 0)
	// a balcony outside the bedroom
	b.fill(ci+6, 20, ci+3, ci+8, 21, ci+3, "air")
	for x := ci + 7; x <= ci+10; x++ {
		for z := ci + 1; z <= ci+5; z++ {
			if b.empty(x, 19, z) {
				b.set(x, 19, z, p.wood+"_planks")
			}
			if (x == ci+10 || z == ci+1 || z == ci+5) && b.empty(x, 20, z) {
				b.set(x, 20, z, p.wood+"_fence")
			}
		}
	}
	b.fill(ci+7, 20, ci+2, ci+9, 21, ci+4, "air")
	b.door(ci+7, 20, ci+3, "east", p.wood, 1)
	b.set(ci+7, 22, ci+3, p.glass)
	for _, z := range []int32{ci + 2, ci + 4} {
		b.set(ci+7, 20, z, p.trim)
		b.set(ci+7, 21, z, p.trim)
		b.set(ci+8, 18, z, "stone_brick_stairs[facing=west,half=top]")
	}
	b.set(ci+10, 21, ci+1, "lantern[hanging=false]")
	b.set(ci+9, 20, ci+4, "potted_blue_orchid")
	// the top: stars on the floor and a brass telescope
	for i := int32(0); i < 9; i++ {
		x, z := ci-4+int32(b.rnd(i, 71, 3)*9), ci-4+int32(b.rnd(i, 72, 3)*9)
		if b.nameAt(x, 25, z) != "" && !b.empty(x, 25, z) && b.empty(x, 26, z) {
			b.set(x, 25, z, "gold_block|sea_lantern")
		}
	}
	b.set(ci, 26, ci, "polished_deepslate")
	b.set(ci, 27, ci, "polished_deepslate_wall")
	b.set(ci, 28, ci, "waxed_cut_copper")
	b.set(ci, 28, ci+1, "waxed_copper_block")
	b.set(ci, 29, ci+2, "waxed_copper_block")
	b.set(ci, 29, ci+3, "waxed_cut_copper")
	b.set(ci, 30, ci+4, "waxed_oxidized_cut_copper")
	b.set(ci, 27, ci-1, "waxed_copper_trapdoor[facing=north,half=top,open=true]")
	b.fill(ci-1, 29, ci+6, ci+1, 32, ci+9, "air")
	b.fill(ci-1, 28, ci+7, ci+1, 28, ci+7, p.trim)
	b.set(ci-3, 26, ci-3, "lectern[facing=south,has_book=false]")
	b.set(ci+3, 26, ci-3, "cartography_table")
	b.set(ci+3, 27, ci-3, "lantern[hanging=false]")
	b.hang(ci, 39, ci-1, 2)
	b.set(ci, 39, ci-1, "dark_oak_log[axis=x]")
	b.beam(ci-3, 39, ci-1, ci+5, ci-1, "dark_oak_log")
	// a garden of odd things
	for i, q := range [][2]int32{{2, 8}, {21, 9}, {4, 19}, {20, 18}, {8, 22}} {
		if i%2 == 0 {
			b.set(q[0], 0, q[1], "mycelium")
			b.set(q[0], 1, q[1], "red_mushroom|brown_mushroom")
		} else {
			b.set(q[0], 1, q[1], "amethyst_block")
			b.set(q[0], 2, q[1], "amethyst_cluster[facing=up]")
		}
	}
	b.scatter(1, 1, 23, 23, "fern*3|short_grass*4|allium*2|blue_orchid", .3)
}

var farmhouses = []style{
	{name: "White boards", base: "stone_bricks*3|cobblestone*2|andesite", wall: "white_concrete", upper: "white_concrete", frame: "stripped_birch_log", roof: "deepslate_tile*4|cobbled_deepslate", trim: "quartz", floor: "oak_planks", wood: "dark_oak", glass: "glass_pane", cloth: "blue", cloth2: "white", stone: "bricks*4|granite", stoneStair: "brick", leaf: "oak", inner: "white_concrete"},
	{name: "Sage and cream", base: "bricks*3|granite", wall: "green_terracotta*4|cyan_terracotta*.7", upper: "green_terracotta*4|cyan_terracotta*.7", frame: "stripped_birch_log", roof: "dark_oak*5|spruce", trim: "birch", floor: "birch_planks", wood: "birch", glass: "glass_pane", cloth: "green", cloth2: "yellow", stone: "stone_bricks*4|andesite", stoneStair: "stone_brick", leaf: "birch", inner: "smooth_quartz"},
	{name: "Barn red", base: "cobblestone*3|stone*2", wall: "red_terracotta*4|red_concrete*2", upper: "red_terracotta*4|red_concrete*2", frame: "stripped_pale_oak_log", roof: "spruce*5|dark_oak", trim: "pale_oak", floor: "spruce_planks", wood: "spruce", glass: "glass_pane", cloth: "red", cloth2: "white", stone: "cobblestone*3|stone*2", stoneStair: "cobblestone", leaf: "oak", inner: "pale_oak_planks"},
}

func farmhouse(b *bld, o Opt) {
	s := farmhouses[o.Style]
	b.calm = true
	rail := s.wood + "_fence"
	if o.Style == 0 {
		rail = "birch_fence"
	}
	const D, W = 10, 20
	// a deep verandah along the front and round the east side
	b.fill(9, 0, D+1, W+3, 0, D+4, s.base)
	b.fill(W+1, 0, 0, W+3, 0, D+4, s.base)
	b.fill(9, 1, D+1, W+3, 1, D+4, s.floor)
	b.fill(W+1, 1, 0, W+3, 1, D+4, s.floor)
	// the house stands one step up
	for _, q := range [][4]int32{{0, 0, W, D}, {0, D, 8, D + 6}} {
		b.fill(q[0], 0, q[1], q[2], 1, q[3], s.base)
		b.shell(q[0], q[1], q[2], q[3], 2, 4, s, s.wall, 0)
	}
	b.fill(1, 2, D, 7, 4, D, "air")
	b.beam(0, 5, D, 8, D, s.frame)
	for _, q := range [][4]int32{{0, 0, W, D}, {0, D, 8, D + 6}} {
		b.shell(q[0], q[1], q[2], q[3], 7, 4, s, s.upper, 0)
		b.walls(q[0], 6, q[1], q[2], 6, q[3], func() string { _, _, f := family(s.trim); return f }())
	}
	b.fill(1, 6, 1, W-1, 6, D-1, s.floor)
	b.fill(1, 6, D, 7, 6, D+5, s.floor)
	b.fill(1, 7, D, 7, 10, D, "air")
	b.pitched(0, 0, W, D, 11, "x", s.roof, s.trim, s.upper, 1, 1)
	b.fill(1, 11, 1, W-1, 11, D-1, s.floor)
	b.pitched(0, D-5, 8, D+6, 11, "z", s.roof, s.trim, s.upper, 1, 1)
	b.fill(1, 11, D, 7, 11, D+5, s.floor)
	for y := int32(12); y < 16; y++ { // open the two roofs into each other
		e := y - 11
		if e < 4 {
			b.fill(1+e, y, 5, 7-e, y, D+5, "air")
		}
		b.fill(1, y, e+1, W-1, y, D-1-e, "air")
	}
	b.dormer(13, 14, 8, s, 3)
	b.dormer(17, 14, 8, s, 3)
	// verandah roof, posts and rail
	st, sl, full := family(s.roof)
	_ = full
	for x := int32(9); x <= W+4; x++ {
		for k := int32(0); k < 5; k++ {
			if z := D + 5 - k; x <= W+4-k {
				b.set(x, 5+k/3, z, sl+[]string{"", "[type=top]", "[type=top]"}[k%3])
			}
		}
	}
	for z := int32(-1); z <= D+5; z++ {
		for k := int32(0); k < 4; k++ {
			if x := W + 4 - k; z <= D+5-k {
				b.set(x, 5+k/3, z, sl+[]string{"", "[type=top]", "[type=top]"}[k%3])
			}
		}
	}
	_ = st
	for _, q := range [][2]int32{{9, D + 4}, {13, D + 4}, {16, D + 4}, {W + 3, D + 4}, {W + 3, D - 1}, {W + 3, 5}, {W + 3, 0}} {
		b.post(q[0], q[1], 2, 4, s.frame)
	}
	for x := int32(9); x <= W+3; x++ {
		if b.empty(x, 2, D+4) && (x < 14 || x > 15) {
			b.set(x, 2, D+4, rail)
		}
	}
	for z := int32(0); z <= D+3; z++ {
		if b.empty(W+3, 2, z) {
			b.set(W+3, 2, z, rail)
		}
	}
	b.set(W+1, 2, 0, rail)
	b.set(W+2, 2, 0, rail)
	b.climb(14, 1, D+5, "north", s.stoneStair, 2, 1, true)
	b.fill(14, 0, D+5, 15, 0, D+5, s.base)
	// windows and doors
	b.door(14, 2, D, "south", s.wood, 2)
	for _, x := range []int32{10, 17} {
		b.opening(x, 3, D, "south", 2, 2, s, true)
	}
	b.fill(2, 3, D+6, 6, 4, D+6, s.glass)
	b.post(4, D+6, 2, 5, s.frame)
	b.windowBox(2, 1, D+6, "south", 5, s.wood)
	for _, x := range []int32{3, 6, 13, 17} {
		if x != 13 {
			b.opening(x, 3, 0, "north", 2, 2, s, x != 6)
		}
		if x != 13 {
			b.opening(x, 8, 0, "north", 2, 2, s, x != 6)
		}
	}
	for _, x := range []int32{10, 14, 18} {
		b.opening(x, 8, D, "south", 2, 2, s, true)
	}
	b.opening(3, 8, D+6, "south", 3, 2, s, true)
	b.set(4, 13, D+6, s.glass)
	b.set(4, 14, D+6, s.glass)
	for _, z := range []int32{3, 12} {
		b.opening(0, 3, z, "west", 2, 2, s, true)
		b.opening(0, 8, z, "west", 2, 2, s, true)
	}
	b.opening(W, 3, 6, "east", 2, 2, s, false)
	b.opening(W, 8, 3, "east", 2, 2, s, true)
	b.opening(8, 3, 13, "east", 2, 2, s, false)
	b.opening(8, 8, 13, "east", 2, 2, s, true)
	b.door(W, 2, 3, "east", s.wood, 1)
	b.door(12, 2, 0, "north", s.wood, 1)
	b.climb(12, 1, -1, "south", s.stoneStair, 1, 1, true)
	// inside: sitting room to the west, hall in the middle, kitchen and dining room to the east
	b.fill(9, 2, 1, 9, 5, D-1, s.inner)
	b.fill(9, 2, 7, 9, 4, 8, "air")
	b.fill(13, 2, 1, 13, 5, 5, s.inner)
	b.fill(13, 2, 3, 13, 3, 4, "air")
	b.post(13, 5, 2, 5, s.frame)
	b.stairwell(10, 2, 6, "north", s.wood, 1, 5, rail)
	b.hearth(1, 2, 8, "west", 4, 12, s.stone, s.stoneStair)
	b.fill(1, 6, 6, 1, 13, 7, s.stone)
	b.chimney(1, 6, 13, 20, 2, 2, s.stone, s.stoneStair)
	b.rug(2, 2, 10, 6, 13, s.cloth, s.cloth2)
	b.sofa(6, 2, 15, "south", 4, s.wood)
	b.set(4, 2, 12, s.wood+"_slab[type=top]")
	b.set(5, 2, 12, s.wood+"_slab[type=top]")
	b.set(4, 3, 12, "candle[candles=3,lit=true]")
	b.set(7, 2, 10, s.wood+"_stairs[facing=east]")
	b.set(7, 2, 11, s.wood+"_stairs[facing=east]")
	b.shelves(1, 2, 1, "north", 2, 3, s.wood)
	b.shelves(5, 2, 1, "north", 3, 3, s.wood)
	b.desk(8, 2, 2, "east", s.wood)
	b.set(1, 2, 15, "decorated_pot[facing=east]")
	b.set(1, 2, 2, "jukebox")
	b.rug(3, 2, 4, 6, 6, s.cloth2, s.cloth)
	b.set(7, 2, 9, "barrel[facing=up]")
	b.set(7, 3, 9, "potted_fern")
	// kitchen and dining
	b.kitchen(14, 2, 1, "north", 6, s.wood, true)
	b.set(19, 2, 2, "barrel[facing=west]")
	b.set(19, 3, 2, "cake")
	b.table(15, 2, 6, 18, 7, s.wood, s.wood, true)
	b.rug(14, 2, 8, 14, 9, s.cloth, s.cloth)
	b.set(19, 2, 9, "barrel[facing=up]")
	b.set(19, 3, 9, "potted_oxeye_daisy")
	b.set(19, 2, 8, "chest[facing=west]")
	b.fill(13, 2, 9, 15, 2, 9, s.cloth+"_carpet")
	b.set(10, 2, 9, "barrel[facing=up]")
	b.set(10, 3, 9, "lantern[hanging=false]")
	b.set(12, 2, 4, "chest[facing=north]")
	for _, q := range [][2]int32{{4, 12}, {4, 4}, {16, 6}, {16, 3}, {12, 8}, {12, 2}} {
		b.set(q[0], 5, q[1], "lantern[hanging=true]")
	}
	// upstairs: three bedrooms and a bathroom off the landing
	b.fill(9, 7, 6, W-1, 10, 6, s.inner)
	b.fill(9, 7, 1, 9, 10, D-1, s.inner)
	b.fill(13, 7, 1, 13, 10, 5, s.inner)
	b.fill(1, 7, 7, 8, 10, 7, s.inner)
	b.fill(14, 7, 7, 14, 10, D-1, s.inner)
	b.door(9, 7, 1, "east", s.wood, 1)
	b.door(12, 7, 6, "north", s.wood, 1)
	b.door(13, 7, 4, "west", s.wood, 1)
	b.door(9, 7, 8, "east", s.wood, 1)
	b.door(14, 7, 8, "west", s.wood, 1)
	b.fill(1, 7, 5, 1, 10, 7, s.inner)
	b.fill(1, 7, 6, 1, 10, 7, s.stone)
	b.double(2, 7, 1, "north", s.cloth, s.wood)
	b.wardrobe(6, 7, 1, "north", s.wood)
	b.rug(2, 7, 4, 6, 5, s.cloth2, s.cloth)
	b.set(1, 7, 4, "chest[facing=east]")
	b.double(1, 7, 14, "west", s.cloth2, s.wood)
	b.rug(4, 7, 10, 6, 13, s.cloth, s.cloth2)
	b.desk(7, 7, 13, "east", s.wood)
	b.set(1, 7, 8, "chest[facing=east]")
	b.set(2, 7, 8, "bookshelf")
	b.set(3, 7, 8, "bookshelf")
	b.set(2, 8, 8, "lantern[hanging=false]")
	b.bathroom(14, 7, 1, "north", "quartz")
	b.fill(14, 6, 1, W-1, 6, 5, "polished_diorite|smooth_quartz")
	b.fill(16, 7, 3, 17, 7, 4, "white_carpet")
	b.set(10, 7, 9, s.wood+"_stairs[facing=south]") // a window seat on the landing
	b.set(11, 7, 9, s.wood+"_stairs[facing=south]")
	b.set(12, 7, 9, "bookshelf")
	b.set(12, 8, 9, "potted_allium")
	b.set(13, 7, 9, "bookshelf")
	b.fill(10, 7, 8, 13, 7, 8, s.cloth+"_carpet")
	b.single(19, 7, 7, "east", s.cloth, s.wood)
	b.set(15, 7, 9, "chest[facing=north]")
	b.set(16, 7, 9, s.wood+"_stairs[facing=south]")
	b.set(17, 7, 9, "bookshelf")
	b.set(17, 8, 9, "candle[candles=3,lit=true]")
	b.rug(15, 7, 7, 16, 8, s.cloth2, s.cloth2)
	for _, q := range [][2]int32{{4, 11}, {5, 3}, {16, 3}, {12, 8}, {17, 8}, {11, 4}} {
		b.set(q[0], 10, q[1], "lantern[hanging=true]")
	}
	// attic
	for y := int32(7); y <= 11; y++ {
		b.set(12, y, 3, "ladder[facing=west]")
	}
	for _, q := range [][2]int32{{3, 4}, {4, 4}, {15, 4}, {16, 6}, {4, 12}} {
		b.set(q[0], 12, q[1], "barrel[facing=up]")
	}
	b.set(4, 13, 4, "lantern[hanging=false]")
	b.set(16, 13, 6, "lantern[hanging=false]")
	b.set(4, 13, 12, "lantern[hanging=false]")
	b.set(14, 12, 6, "chest[facing=south]")
	b.fill(9, 12, 4, 11, 12, 6, s.cloth+"_carpet")
	// on the verandah
	b.set(11, 2, D+1, s.wood+"_stairs[facing=north]")
	b.set(12, 2, D+1, s.wood+"_stairs[facing=north]")
	b.set(19, 2, D+1, s.wood+"_stairs[facing=north]")
	b.set(18, 2, D+1, "barrel[facing=up]")
	b.set(18, 3, D+1, "potted_red_tulip")
	b.set(W+1, 2, 8, s.wood+"_stairs[facing=west]")
	b.set(W+1, 2, 9, s.wood+"_stairs[facing=west]")
	b.set(13, 4, D+1, "")
	for _, x := range []int32{12, 18} {
		b.set(x, 4, D+3, "lantern[hanging=true]")
	}
	b.set(W+2, 4, 5, "lantern[hanging=true]")
	b.path([][3]int32{{14, 0, D + 6}, {14, 0, D + 9}}, "gravel*2|dirt_path*3|cobblestone", 3, true)
	for x := int32(9); x <= W+3; x++ {
		if x < 13 || x > 16 {
			b.set(x, 1, D+5, "azalea_leaves*2|flowering_azalea_leaves*2|oak_leaves")
		}
	}
}

func bakery(b *bld, o Opt) {
	s := cosy[[]int{2, 0, 1}[o.Style]]
	b.calm = true
	aw := []string{"red", "blue", "orange"}[o.Style]
	b.shell(0, 0, 12, 11, 1, 5, s, s.wall, 6)
	b.course(0, 0, 12, 11, 0, 1, s.base)
	b.fill(1, 0, 1, 11, 0, 10, "smooth_quartz")
	for x := int32(1); x < 12; x++ {
		for z := int32(5); z < 11; z++ {
			if (x+z)%2 == 0 {
				b.set(x, 0, z, "polished_andesite")
			}
		}
	}
	b.fill(0, 6, 0, 12, 6, 11, s.floor)
	b.shell(0, 0, 12, 11, 7, 4, s, s.upper, 4)
	b.fill(-0, 6, 11, 12, 6, 11, s.floor)
	b.beam(0, 6, 11, 12, 11, s.frame)
	b.fill(1, 11, 1, 11, 11, 10, s.floor)
	b.pitched(0, 0, 12, 11, 11, "z", s.roof, s.trim, s.upper, 1, 1)
	for y := int32(12); y < 17; y++ {
		b.fill(y-10, y, 1, 22-y, y, 10, "air")
	}
	b.fill(5, 13, 11, 7, 14, 11, s.glass)
	b.fill(5, 13, 0, 7, 14, 0, s.glass)
	// the shop front, under a striped awning
	b.fill(1, 2, 11, 4, 4, 11, s.glass)
	b.fill(8, 2, 11, 11, 4, 11, s.glass)
	b.door(6, 1, 11, "south", s.wood, 1)
	b.set(5, 1, 11, s.frame)
	b.set(7, 1, 11, s.frame)
	b.post(5, 11, 1, 4, s.frame)
	b.post(7, 11, 1, 4, s.frame)
	b.set(6, 3, 11, s.glass)
	b.set(6, 4, 11, s.glass)
	for x := int32(0); x <= 12; x++ {
		c := aw
		if x%2 == 1 {
			c = "white"
		}
		b.set(x, 5, 12, c+"_wool")
		b.set(x, 4, 13, c+"_wool")
		b.set(x, 4, 14, c+"_wool")
	}
	b.fill(0, 4, 14, 12, 4, 14, "air")
	b.sign(6, 6, 12, "south", s.wood, "\nBakery", true)
	b.opening(3, 8, 11, "south", 2, 2, s, true)
	b.opening(8, 8, 11, "south", 2, 2, s, true)
	b.opening(3, 8, 0, "north", 2, 2, s, false)
	b.opening(8, 8, 0, "north", 2, 2, s, false)
	b.opening(0, 8, 5, "west", 2, 2, s, false)
	b.opening(12, 8, 5, "east", 2, 2, s, false)
	b.opening(0, 2, 7, "west", 2, 2, s, false)
	b.opening(12, 2, 9, "east", 1, 2, s, false)
	b.opening(0, 2, 3, "west", 2, 2, s, false)
	b.opening(5, 3, 0, "north", 1, 1, s, false)
	b.door(10, 1, 0, "north", s.wood, 1)
	// counter with cakes, and the ovens behind
	for x := int32(1); x <= 8; x++ {
		b.set(x, 1, 6, s.wood+"_stairs[facing=north,half=top]")
	}
	b.set(8, 1, 6, s.wood+"_planks")
	for x, t := range map[int32]string{1: "cake", 3: "cake", 4: "candle[candles=2,lit=true]", 5: "decorated_pot[facing=south]", 7: "cake"} {
		b.set(x, 2, 6, t)
	}
	b.fill(2, 1, 5, 2, 1, 5, "air")
	for i, x := range []int32{2, 3, 4, 5, 6} {
		b.set(x, 1, 1, []string{"smoker[facing=south,lit=true]", "furnace[facing=south,lit=true]", "smoker[facing=south,lit=true]", "furnace[facing=south,lit=true]", "smoker[facing=south,lit=true]"}[i])
		b.set(x, 2, 1, s.stone)
		b.set(x, 3, 1, s.stoneStair+"_stairs[facing=north]")
	}
	b.fill(3, 3, 1, 5, 5, 1, s.stone)
	b.fill(4, 6, 1, 4, 16, 1, s.stone)
	b.chimney(4, 1, 15, 19, 1, 1, s.stone, s.stoneStair)
	b.set(1, 1, 1, "water_cauldron[level=3]")
	b.fill(4, 1, 3, 6, 1, 3, s.wood+"_slab[type=top]")
	b.set(4, 2, 3, "cake")
	b.set(6, 2, 3, "decorated_pot[facing=south]")
	b.set(1, 1, 3, "barrel[facing=up]")
	b.set(1, 1, 4, "hay_block[axis=x]")
	b.set(1, 2, 3, "barrel[facing=east]")
	b.fill(8, 1, 1, 9, 3, 1, "barrel[facing=south]*2|hay_block[axis=z]|chiseled_bookshelf[facing=south]")
	b.cafe(3, 1, 9, s.wood, s.wood, 2)
	b.cafe(9, 1, 9, s.wood, s.wood, 2)
	for _, q := range [][2]int32{{3, 8}, {9, 8}, {5, 4}, {9, 3}} {
		b.hang(q[0], 6, q[1], 0)
	}
	// stairs at the back, up to the flat
	b.stairwell(11, 1, 8, "north", s.wood, 1, 6, "")
	b.fill(1, 7, 6, 7, 10, 6, s.inner)
	b.fill(7, 7, 7, 7, 10, 10, s.inner)
	b.door(6, 7, 6, "north", s.wood, 1)
	b.door(7, 7, 8, "east", s.wood, 1)
	b.double(1, 7, 10, "west", s.cloth, s.wood)
	b.wardrobe(4, 7, 10, "south", s.wood)
	b.set(6, 7, 10, "chest[facing=north]")
	b.rug(4, 7, 8, 5, 8, s.cloth2, s.cloth)
	b.kitchen(1, 7, 1, "north", 3, s.wood, false)
	b.fill(4, 7, 1, 4, 10, 1, s.stone)
	b.cafe(3, 7, 4, s.wood, s.wood, 2)
	b.sofa(8, 7, 10, "south", 1, s.wood)
	b.set(8, 7, 10, "bookshelf")
	b.set(9, 7, 10, "bookshelf")
	b.set(8, 8, 10, "lantern[hanging=false]")
	b.set(11, 7, 10, "decorated_pot[facing=north]")
	b.set(9, 7, 8, s.wood+"_stairs[facing=east]")
	b.set(9, 7, 7, s.wood+"_stairs[facing=east]")
	for z := int32(3); z <= 9; z++ {
		b.set(10, 7, z, s.wood+"_fence")
	}
	b.set(11, 7, 9, s.wood+"_fence")
	for _, q := range [][2]int32{{4, 8}, {3, 3}, {9, 8}, {8, 3}} {
		b.set(q[0], 10, q[1], "lantern[hanging=true]")
	}
	b.fill(5, 12, 4, 7, 12, 6, s.cloth+"_carpet")
	b.set(3, 12, 3, "hay_block")
	b.set(9, 12, 8, "barrel[facing=up]")
	b.set(9, 13, 8, "lantern[hanging=false]")
	for y := int32(7); y <= 11; y++ {
		b.set(8, y, 1, "ladder[facing=south]")
	}
	b.fill(8, 8, 0, 8, 9, 0, s.upper)
	// tables on the pavement
	b.fill(-1, 0, 12, 13, 0, 16, "stone_bricks*3|andesite*2|polished_andesite")
	b.cafe(2, 1, 14, "spruce", "spruce", 2)
	b.cafe(10, 1, 14, "spruce", "spruce", 2)
	b.planter(5, 1, 12, "terracotta", "flowering_azalea_leaves")
	b.planter(7, 1, 12, "terracotta", "flowering_azalea_leaves")
	b.windowBox(3, 6, 11, "south", 2, s.wood)
	b.windowBox(8, 6, 11, "south", 2, s.wood)
	b.at(13, 0, 15, 0, func() { lampPost(b, 0) })
}
