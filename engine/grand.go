package main

import (
	"math"
	"strings"
)

// The big ones. Every room is furnished and can be walked to.

type noble struct{ name, wall, trim, stair, roof, floor, wood, glass, cloth, cloth2, accent, pillar string }

var nobles = []noble{
	{"Red brick", "bricks*7|granite", "smooth_quartz", "quartz", "deepslate_tile*6|cobbled_deepslate", "dark_oak_planks", "dark_oak", "glass_pane", "red", "yellow", "gold_block", "quartz_pillar"},
	{"Honey stone", "smooth_sandstone*5|sandstone*2|cut_sandstone", "polished_diorite", "polished_diorite", "warped*6|dark_prismarine", "spruce_planks", "spruce", "glass_pane", "blue", "white", "waxed_cut_copper", "stripped_birch_log"},
	{"Grey stone", "stone_bricks*5|andesite*2|cracked_stone_bricks", "polished_andesite", "polished_andesite", "dark_oak*6|spruce", "oak_planks", "dark_oak", "glass_pane", "green", "light_gray", "waxed_oxidized_cut_copper", "stripped_oak_log"},
}

// block is a storeyed box with a plinth, quoins and string courses.
func (b *bld) wing(x1, z1, x2, z2, y1, y2 int32, p noble) {
	b.walls(x1, y1, z1, x2, y2, z2, p.wall)
	b.fill(x1+1, y1, z1+1, x2-1, y2, z2-1, "air")
	for y := y1; y <= y2; y++ {
		n := int32(1)
		if (y-y1)%4 > 1 {
			n = 0
		}
		for _, q := range [][2]int32{{x1, z1}, {x2, z1}, {x1, z2}, {x2, z2}} {
			dx, dz := int32(1), int32(1)
			if q[0] == x2 {
				dx = -1
			}
			if q[1] == z2 {
				dz = -1
			}
			b.set(q[0], y, q[1], p.trim)
			if n > 0 {
				b.set(q[0]+dx, y, q[1], p.trim)
				b.set(q[0], y, q[1]+dz, p.trim)
			}
		}
	}
}

// cornice runs a moulding round the outside, one block out.
func (b *bld) cornice(x1, z1, x2, z2, y int32, stair string) {
	for x := x1 - 1; x <= x2+1; x++ {
		b.set(x, y, z1-1, stair+"_stairs[facing=south,half=top]")
		b.set(x, y, z2+1, stair+"_stairs[facing=north,half=top]")
	}
	for z := z1; z <= z2; z++ {
		b.set(x1-1, y, z, stair+"_stairs[facing=east,half=top]")
		b.set(x2+1, y, z, stair+"_stairs[facing=west,half=top]")
	}
}

// sash is a tall window with a stone surround.
func (b *bld) sash(x, y, z int32, out string, w, h int32, p noble) {
	r := map[string]int32{"south": 0, "west": 1, "north": 2, "east": 3}[out]
	if out == "north" {
		x += w - 1
	} else if out == "east" {
		z += w - 1
	}
	b.at(x, y, z, r, func() {
		b.fill(0, 0, 0, w-1, h-1, 0, p.glass)
		b.fill(0, h, 0, w-1, h, 0, p.trim)
		b.set(-1, h, 0, p.stair+"_stairs[facing=east,half=top]")
		b.set(w, h, 0, p.stair+"_stairs[facing=west,half=top]")
		for i := int32(0); i < w; i++ {
			b.set(i, -1, 1, p.stair+"_slab[type=top]")
		}
	})
}

func manor(b *bld, o Opt) {
	p := nobles[o.Style]
	b.calm = true
	const C = 23
	st := p.stair
	b.fill(-2, 0, -2, 48, 0, 20, "stone_bricks*3|andesite*2")
	// two wings and a taller middle that stands forward
	for _, x := range []int32{0, 34} {
		b.wing(x, 2, x+12, 16, 1, 11, p)
		b.walls(x, 1, 2, x+12, 1, 16, "stone_bricks*3|polished_andesite")
		b.walls(x, 6, 2, x+12, 6, 16, p.trim)
		b.fill(x+1, 0, 3, x+11, 0, 15, p.floor)
		b.fill(x+1, 6, 3, x+11, 6, 15, p.floor)
		b.fill(x+1, 11, 3, x+11, 11, 15, p.floor)
		b.cornice(x, 2, x+12, 16, 11, st)
		b.roof("hip", x, 2, x+12, 16, 12, "deepslate_tile", "", "x", 1)
	}
	b.wing(12, 0, 34, 18, 1, 12, p)
	b.walls(12, 1, 0, 34, 1, 18, "stone_bricks*3|polished_andesite")
	b.walls(12, 6, 0, 34, 6, 18, p.trim)
	b.cornice(12, 0, 34, 18, 12, st)
	b.fill(13, 0, 1, 33, 0, 17, "polished_diorite")
	for x := int32(13); x <= 33; x++ {
		for z := int32(1); z <= 17; z++ {
			if (x+z)%2 == 0 {
				b.set(x, 0, z, "polished_deepslate")
			}
		}
	}
	b.fill(13, 6, 1, 33, 6, 17, p.floor)
	b.fill(16, 6, 4, 30, 6, 13, "air") // the hall is open to the ceiling
	b.fill(13, 12, 1, 33, 12, 17, p.floor)
	rst, _, _ := family(p.roof)
	_ = rst
	mat, _, _ := strings.Cut(p.roof, "*")
	for _, x := range []int32{0, 34} {
		b.roof("hip", x, 2, x+12, 16, 12, mat, "", "x", 1)
	}
	b.roof("hip", 12, 0, 34, 18, 13, mat, "", "x", 1)
	b.fill(9, 12, 8, 14, 14, 10, "air") // the attics join up
	b.fill(32, 12, 8, 37, 14, 10, "air")
	b.fill(9, 11, 8, 14, 11, 10, p.floor)
	b.fill(32, 11, 8, 37, 11, 10, p.floor)
	b.fill(12, 12, 8, 14, 12, 10, p.wood+"_stairs[facing=east]")
	b.fill(13, 12, 8, 14, 12, 10, p.floor)
	b.fill(32, 12, 8, 34, 12, 10, p.wood+"_stairs[facing=west]")
	b.fill(32, 12, 8, 33, 12, 10, p.floor)
	b.fill(12, 13, 8, 14, 15, 10, "air")
	b.fill(32, 13, 8, 34, 15, 10, "air")
	// the portico
	b.fill(16, 0, 19, 30, 0, 23, p.trim)
	b.fill(16, 1, 19, 30, 1, 22, p.trim)
	b.fill(17, 1, 23, 29, 1, 23, st+"_stairs[facing=north]")
	for _, x := range []int32{17, 21, 25, 29} {
		b.set(x, 2, 22, p.trim)
		b.post(x, 22, 3, 11, p.pillar)
		for d, q := range dirXZ {
			b.set(x+q[0], 11, 22+q[1], st+"_stairs[facing="+opposite[d]+",half=top]")
		}
		b.set(x, 11, 22, p.trim)
	}
	b.fill(16, 12, 19, 30, 12, 23, p.trim)
	b.pitched(17, 18, 29, 23, 13, "z", mat, st, p.trim, 1, 1)
	for y := int32(13); y < 20; y++ {
		b.fill(17+y-13, y, 19, 29-y+13, y, 22, p.trim)
	}
	b.set(C, 15, 23, p.accent)
	b.set(C-1, 14, 23, p.accent)
	b.set(C+1, 14, 23, p.accent)
	b.set(C, 14, 23, p.accent)
	b.fill(18, 1, 18, 28, 1, 18, p.wall)
	b.fill(C-1, 1, 18, C+1, 5, 18, p.trim)
	b.fill(C, 1, 18, C, 1, 18, "air")
	b.door(C, 2, 18, "south", p.wood, 1)
	b.set(C, 1, 18, p.trim)
	b.set(C, 4, 18, p.glass)
	b.fill(C-1, 1, 17, C+1, 1, 17, st+"_stairs[facing=south]")
	b.hang(19, 12, 20, 1)
	b.hang(27, 12, 20, 1)
	b.sash(C-1, 8, 18, "south", 3, 3, p)
	// windows, evenly spaced
	for _, x := range []int32{15, 18, 27, 30} {
		b.sash(x, 2, 18, "south", 1, 3, p)
		b.sash(x, 8, 18, "south", 1, 3, p)
	}
	for _, x := range []int32{15, 19, 23, 27, 31} {
		b.sash(x, 8, 0, "north", 1, 3, p)
		if x != C {
			b.sash(x, 2, 0, "north", 1, 3, p)
		}
	}
	for _, w := range []int32{0, 34} {
		for _, x := range []int32{2, 6, 10} {
			b.sash(w+x, 2, 16, "south", 1, 3, p)
			b.sash(w+x, 8, 16, "south", 1, 2, p)
			b.sash(w+x, 2, 2, "north", 1, 3, p)
			b.sash(w+x, 8, 2, "north", 1, 2, p)
		}
		for _, z := range []int32{5, 13} {
			if w == 0 {
				b.sash(0, 8, z, "west", 1, 2, p)
			} else {
				b.sash(46, 2, z, "east", 1, 3, p)
				b.sash(46, 8, z, "east", 1, 2, p)
			}
		}
	}
	b.door(C, 1, 0, "north", p.wood, 1)
	b.set(C, 3, 0, p.trim)
	// an imperial stair: one flight up to a landing, then one each way
	b.climb(C-1, 1, 10, "north", st, 3, 3, true)
	b.fill(19, 1, 4, 27, 3, 7, p.trim)
	b.climb(18, 4, 6, "west", st, 3, 3, true)
	b.climb(28, 4, 4, "east", st, 3, 3, true)
	b.fill(16, 1, 4, 18, 3, 6, p.trim)
	b.fill(28, 1, 4, 30, 3, 6, p.trim)
	rail := p.wood + "_fence"
	for _, x := range []int32{19, 20, 21, 25, 26, 27} {
		b.set(x, 4, 7, rail)
	}
	for z := int32(8); z <= 11; z++ {
		b.set(C-2, 1, z, p.trim)
		b.set(C+2, 1, z, p.trim)
		b.set(C-2, 2, z, rail)
		b.set(C+2, 2, z, rail)
	}
	b.set(C-2, 2, 11, p.trim)
	b.set(C+2, 2, 11, p.trim)
	b.set(C-2, 3, 11, "lantern[hanging=false]")
	b.set(C+2, 3, 11, "lantern[hanging=false]")
	b.fill(C, 4, 4, C, 4, 7, p.cloth+"_carpet")
	b.set(C, 4, 4, "decorated_pot[facing=south]")
	b.fill(C-1, 5, 1, C+1, 9, 1, "")
	for x := int32(15); x <= 31; x++ {
		b.set(x, 7, 3, rail)
		b.set(x, 7, 14, rail)
	}
	for z := int32(7); z <= 14; z++ {
		b.set(15, 7, z, rail)
		b.set(31, 7, z, rail)
	}
	for _, x := range []int32{16, 30} { // columns holding the gallery
		for _, z := range []int32{14} {
			b.post(x, z, 1, 5, p.pillar)
		}
	}
	b.chandelier(C, 12, 9, 2, 3, "dark_oak")
	b.chandelier(18, 12, 10, 1, 1, "dark_oak")
	b.chandelier(28, 12, 10, 1, 1, "dark_oak")
	b.rug(C-1, 1, 12, C+1, 16, p.cloth, p.cloth2)
	for _, x := range []int32{14, 32} {
		b.set(x, 1, 17, "decorated_pot[facing=north]")
		b.set(x, 1, 9, p.wood+"_stairs[facing="+map[bool]string{true: "west", false: "east"}[x < C]+"]")
		b.set(x, 1, 10, p.wood+"_stairs[facing="+map[bool]string{true: "west", false: "east"}[x < C]+"]")
		b.set(x, 1, 15, p.trim)
		b.set(x, 2, 15, "potted_azalea_bush")
	}
	for _, q := range [][2]int32{{14, 2}, {32, 2}, {14, 16}, {32, 16}, {18, 2}, {28, 2}, {18, 16}, {28, 16}} {
		b.set(q[0], 5, q[1], "lantern[hanging=true]")
		b.set(q[0], 11, q[1], "lantern[hanging=true]")
	}
	// west wing: a library behind, the drawing room in front
	b.fill(1, 1, 9, 11, 5, 9, p.trim)
	b.fill(5, 1, 9, 7, 3, 9, "air")
	b.door(12, 1, 6, "east", p.wood, 1)
	b.door(12, 1, 12, "east", p.wood, 1)
	b.set(12, 3, 6, p.trim)
	b.set(12, 3, 12, p.trim)
	b.shelves(1, 1, 3, "north", 1, 5, p.wood)
	for _, x := range []int32{3, 4, 7, 8, 11} {
		b.shelves(x, 1, 3, "north", 1, 5, p.wood)
	}
	b.shelves(1, 1, 8, "west", 5, 5, p.wood)
	b.shelves(11, 1, 8, "south", 4, 5, p.wood)
	b.shelves(4, 1, 8, "south", 3, 5, p.wood)
	b.set(4, 1, 6, p.wood+"_slab[type=top]")
	b.set(5, 1, 6, p.wood+"_slab[type=top]")
	b.set(6, 1, 6, p.wood+"_slab[type=top]")
	b.set(5, 1, 5, p.wood+"_stairs[facing=north]")
	b.set(4, 2, 6, "candle[candles=3,lit=true]")
	b.set(6, 2, 6, "decorated_pot[facing=south]")
	b.set(9, 1, 6, "lectern[facing=west,has_book=false]")
	b.hang(6, 6, 6, 1)
	b.hearth(1, 1, 14, "west", 5, 6, "polished_blackstone_bricks*3|polished_blackstone", "polished_blackstone_brick")
	b.fill(1, 7, 11, 1, 11, 13, p.trim)
	b.chimney(2, 11, 15, 23, 2, 2, p.wall, st)
	b.rug(4, 1, 11, 9, 14, p.cloth, p.cloth2)
	b.sofa(8, 1, 15, "south", 4, p.wood)
	b.set(6, 1, 13, p.wood+"_slab[type=top]")
	b.set(7, 1, 13, p.wood+"_slab[type=top]")
	b.set(6, 2, 13, "candle[candles=3,lit=true]")
	b.set(4, 1, 10, p.wood+"_stairs[facing=north]")
	b.set(8, 1, 10, p.wood+"_stairs[facing=north]")
	b.set(9, 1, 10, p.wood+"_stairs[facing=north]")
	b.set(11, 1, 15, "note_block")
	b.set(10, 1, 15, "jukebox")
	b.set(11, 1, 10, "decorated_pot[facing=west]")
	b.set(1, 1, 15, "barrel[facing=up]")
	b.set(1, 2, 15, "potted_fern")
	b.chandelier(7, 6, 12, 0, 1, "dark_oak")
	// east wing: kitchen behind, dining room in front
	b.fill(35, 1, 9, 45, 5, 9, p.trim)
	b.door(40, 1, 9, "south", p.wood, 1)
	b.door(34, 1, 6, "west", p.wood, 1)
	b.door(34, 1, 12, "west", p.wood, 1)
	b.set(34, 3, 6, p.trim)
	b.set(34, 3, 12, p.trim)
	b.fill(35, 0, 3, 45, 0, 8, "smooth_stone*3|polished_andesite")
	b.kitchen(37, 1, 3, "north", 8, p.wood, false)
	b.hearth(45, 1, 5, "east", 4, 5, "bricks*4|granite", "brick")
	b.fill(38, 1, 6, 41, 1, 6, p.wood+"_slab[type=top]")
	b.set(38, 2, 6, "cake")
	b.set(40, 2, 6, "decorated_pot[facing=south]")
	b.set(41, 2, 6, "candle[candles=2,lit=true]")
	for x := int32(35); x <= 38; x++ {
		b.set(x, 1, 8, "barrel[facing=north]")
		if x != 37 {
			b.set(x, 2, 8, "barrel[facing=north]")
		}
	}
	b.set(37, 2, 8, "decorated_pot[facing=north]")
	b.hang(39, 6, 5, 0)
	b.hang(43, 6, 7, 0)
	b.table(37, 1, 12, 43, 13, p.wood, p.wood, true)
	b.rug(36, 1, 15, 44, 15, p.cloth, p.cloth)
	b.set(45, 1, 12, "barrel[facing=west]")
	b.set(45, 1, 11, "barrel[facing=west]")
	b.set(45, 2, 11, "candle[candles=3,lit=true]")
	b.set(45, 2, 12, "potted_white_tulip")
	b.set(35, 1, 15, "decorated_pot[facing=north]")
	b.set(45, 1, 15, "decorated_pot[facing=north]")
	b.chandelier(38, 6, 12, 0, 1, "dark_oak")
	b.chandelier(42, 6, 13, 0, 1, "dark_oak")
	// upstairs west: the best bedroom and its dressing room and bath
	b.fill(1, 7, 8, 11, 10, 8, p.trim)
	b.door(12, 7, 12, "east", p.wood, 1)
	b.door(12, 7, 5, "east", p.wood, 1)
	b.door(8, 7, 8, "south", p.wood, 1)
	b.fill(12, 9, 5, 12, 9, 5, p.trim)
	b.double(4, 7, 9, "north", p.cloth, p.wood)
	b.fill(4, 7, 9, 4, 7, 9, "barrel[facing=south]")
	b.rug(3, 7, 12, 9, 14, p.cloth, p.cloth2)
	b.wardrobe(1, 7, 14, "west", p.wood)
	b.set(1, 7, 10, "chest[facing=east]")
	b.set(1, 7, 9, "decorated_pot[facing=east]")
	b.sofa(8, 7, 15, "south", 3, p.wood)
	b.desk(11, 7, 9, "east", p.wood)
	b.bathroom(2, 7, 3, "north", st)
	b.fill(1, 6, 3, 11, 6, 7, "polished_diorite")
	b.fill(4, 7, 5, 6, 7, 6, "white_carpet")
	b.wardrobe(11, 7, 6, "south", p.wood)
	b.set(10, 7, 3, p.wood+"_slab[type=top]")
	b.set(10, 8, 3, "candle[candles=3,lit=true]")
	b.set(10, 7, 4, p.wood+"_stairs[facing=south]")
	for _, q := range [][2]int32{{4, 12}, {9, 12}, {5, 5}, {10, 5}, {37, 12}, {43, 12}, {37, 5}, {43, 5}} {
		b.hang(q[0], 11, q[1], 0)
	}
	// upstairs east: two bedrooms and a nursery
	b.fill(35, 7, 9, 45, 10, 9, p.trim)
	b.fill(40, 7, 3, 40, 10, 8, p.trim)
	b.door(34, 7, 12, "west", p.wood, 1)
	b.door(34, 7, 5, "west", p.wood, 1)
	b.door(40, 7, 6, "west", p.wood, 1)
	b.double(38, 7, 10, "north", p.cloth2, p.wood)
	b.rug(37, 7, 13, 43, 14, p.cloth2, p.cloth)
	b.wardrobe(45, 7, 13, "east", p.wood)
	b.set(45, 7, 10, "chest[facing=west]")
	b.set(44, 7, 10, "bookshelf")
	b.set(44, 8, 10, "candle[candles=3,lit=true]")
	b.sofa(42, 7, 15, "south", 3, p.wood)
	b.set(35, 7, 15, "decorated_pot[facing=north]")
	b.set(35, 7, 10, "bookshelf")
	b.set(36, 7, 10, "bookshelf")
	b.set(36, 8, 10, "potted_allium")
	b.double(36, 7, 3, "north", p.cloth, p.wood)
	b.set(35, 7, 3, "chest[facing=south]")
	b.desk(39, 7, 8, "south", p.wood)
	b.rug(36, 7, 6, 38, 6, p.cloth2, p.cloth2)
	b.single(42, 7, 3, "north", p.cloth2, p.wood)
	b.single(44, 7, 3, "north", p.cloth, p.wood)
	b.set(45, 7, 8, "chest[facing=north]")
	b.set(44, 7, 8, p.cloth+"_wool")
	b.set(43, 7, 8, p.cloth2+"_wool")
	b.set(41, 7, 3, "bookshelf")
	b.rug(42, 7, 6, 44, 7, p.cloth, p.cloth2)
	// the gallery, with a sitting place over the front door and a stair to the attics
	b.set(20, 7, 17, p.wood+"_stairs[facing=south]")
	b.set(19, 7, 17, p.wood+"_stairs[facing=south]")
	b.set(26, 7, 17, p.wood+"_stairs[facing=south]")
	b.set(27, 7, 17, p.wood+"_stairs[facing=south]")
	b.fill(18, 7, 16, 28, 7, 16, p.cloth+"_carpet")
	b.set(13, 7, 17, "decorated_pot[facing=north]")
	b.set(33, 7, 17, "decorated_pot[facing=north]")
	b.set(20, 9, 1, p.cloth+"_wall_banner[facing=south]")
	b.set(26, 9, 1, p.cloth+"_wall_banner[facing=south]")
	for y := int32(7); y <= 12; y++ {
		b.set(13, y, 2, "ladder[facing=east]")
	}
	b.set(12, 12, 2, p.trim)
	b.set(12, 11, 2, p.trim)
	for i, q := range [][2]int32{{16, 5}, {30, 5}, {16, 13}, {30, 13}} { // the servants sleep under the roof
		b.single(q[0], 13, q[1], map[bool]string{true: "north", false: "south"}[i < 2], p.cloth2, p.wood)
	}
	b.set(20, 13, 5, "chest[facing=south]")
	b.set(26, 13, 5, "chest[facing=south]")
	for _, q := range [][3]int32{{23, 13, 9}, {18, 13, 9}, {28, 13, 9}, {6, 12, 8}, {40, 12, 8}, {6, 12, 11}, {40, 12, 11}, {8, 12, 6}, {38, 12, 6}} {
		b.set(q[0], q[1], q[2], "barrel[facing=up]")
		b.set(q[0], q[1]+1, q[2], "lantern[hanging=false]")
	}
	for _, q := range [][2]int32{{5, 6}, {41, 7}, {7, 12}, {42, 11}} {
		b.set(q[0], 12, q[1], "hay_block|barrel[facing=up]")
	}
	b.chimney(43, 11, 15, 23, 2, 2, p.wall, st)
	b.chimney(16, 8, 18, 27, 2, 2, p.wall, st)
	b.chimney(29, 8, 18, 27, 2, 2, p.wall, st)
	b.fill(16, 13, 8, 17, 18, 9, p.wall)
	b.fill(29, 13, 8, 30, 18, 9, p.wall)
	// a garden room on the west end
	b.fill(-8, 0, 4, -1, 0, 14, "polished_andesite*2|smooth_stone*2")
	b.fill(-8, 1, 4, 0, 6, 14, "")
	b.walls(-8, 1, 4, 0, 1, 14, p.wall)
	b.walls(-8, 2, 4, 0, 5, 14, "glass")
	for _, x := range []int32{-8, -4} {
		for _, z := range []int32{4, 14} {
			b.post(x, z, 1, 5, p.trim)
		}
	}
	for _, z := range []int32{4, 7, 11, 14} {
		b.post(-8, z, 1, 5, p.trim)
	}
	b.walls(-8, 5, 4, -1, 5, 14, p.trim)
	for k := int32(0); k < 3; k++ {
		b.walls(-8+k, 6+k, 4+k, -1, 6+k, 14-k, "glass")
		b.fill(-7+k, 6+k, 5+k, -1, 6+k, 13-k, "air")
	}
	b.fill(-5, 8, 7, -1, 8, 11, "glass")
	b.fill(0, 1, 4, 0, 5, 14, p.wall)
	b.fill(1, 1, 10, 1, 3, 10, "air")
	b.door(0, 1, 15, "west", p.wood, 1)
	b.fill(0, 1, 15, 0, 2, 15, p.wall)
	b.door(0, 1, 10, "west", p.wood, 1)
	b.door(-5, 1, 14, "south", p.wood, 1)
	for z := int32(5); z <= 13; z++ {
		if z < 9 || z > 11 {
			b.set(-7, 1, z, "moss_block|podzol|grass_block")
			b.set(-7, 2, z, "fern|azalea|flowering_azalea|pink_tulip|blue_orchid")
		}
	}
	b.set(-1, 1, 6, "terracotta")
	b.set(-1, 2, 6, "flowering_azalea_leaves")
	b.cafe(-4, 1, 8, p.wood, p.wood, 4)
	b.hang(-4, 8, 9, 1)
	// the drive: gravel, clipped hedges and a fountain
	b.fill(8, 0, 24, 38, 0, 40, "grass_block")
	b.path([][3]int32{{C, 0, 24}, {C, 0, 41}}, "gravel*4|andesite", 5, false)
	b.disc(C, 0, 32, 7, 6, 0, "gravel*4|andesite")
	b.disc(C, 0, 32, 3.4, 3.4, 0, p.trim)
	b.disc(C, 1, 32, 3.4, 3.4, 1, p.trim)
	b.disc(C, 1, 32, 2.4, 2.4, 0, "water")
	b.post(C, 32, 1, 3, p.pillar)
	b.set(C, 4, 32, "sea_lantern")
	b.set(C, 5, 32, st+"_slab")
	for _, s := range []int32{-1, 1} {
		for k := int32(0); k < 2; k++ {
			x, z := C+s*11, 28+k*8
			b.walls(x-3, 1, z-3, x+3, 1, z+3, "azalea_leaves*4|oak_leaves")
			b.fill(x-2, 0, z-2, x+2, 0, z+2, "grass_block")
			b.fill(x-2, 1, z-2, x+2, 1, z+2, "poppy|allium|cornflower|white_tulip|pink_tulip")
			b.set(x, 1, z, "oak_log")
			b.ball(float64(x), 3, float64(z), 1.3, 1.6, 1.3, 0, false, "oak_leaves")
		}
	}
	for z := int32(26); z <= 40; z += 7 {
		b.at(C-4, 0, z, 0, func() { lampPost(b, 0) })
		b.at(C+4, 0, z, 0, func() { lampPost(b, 0) })
	}
}

func cathedral(b *bld, o Opt) {
	p := []struct{ wall, trim, stair, roof, roofTrim, rib, floor2, wood, cloth string }{
		{"stone_bricks*7|andesite*2|cracked_stone_bricks", "polished_andesite", "stone_brick", "deepslate_tile*6|cobbled_deepslate", "polished_deepslate", "chiseled_stone_bricks", "polished_deepslate", "dark_oak", "red"},
		{"calcite*5|diorite|smooth_quartz*2", "smooth_quartz", "quartz", "waxed_oxidized_cut_copper*5|waxed_weathered_cut_copper", "waxed_cut_copper", "quartz_pillar", "polished_andesite", "spruce", "blue"},
		{"deepslate_bricks*7|polished_deepslate*2|cracked_deepslate_bricks", "polished_blackstone", "deepslate_brick", "red_nether_brick*5|nether_brick", "polished_blackstone", "chiseled_deepslate", "polished_blackstone", "dark_oak", "purple"},
	}[o.Style]
	const C, L = 17, 64
	ss, sl := p.stair+"_stairs", p.stair+"_slab"
	post := p.stair + "_wall"
	if p.stair == "quartz" {
		post = "diorite_wall"
	}
	pane := func(x, y, z int32) string {
		return []string{"red_stained_glass", "blue_stained_glass", "yellow_stained_glass", "blue_stained_glass", "purple_stained_glass", "light_blue_stained_glass", "red_stained_glass", "orange_stained_glass"}[int(uint32(x*3+y*5+z*3)%8)]
	}
	lancet := func(x, y, z int32, alongZ bool, w, h int32) { // a pointed window, w either side of its middle
		for d := -w; d <= w; d++ {
			for k := int32(0); k <= h-abs(d)*3/2; k++ {
				X, Z := x+d, z
				if alongZ {
					X, Z = x, z+d
				}
				b.set(X, y+k, Z, pane(X, y+k, Z))
			}
		}
	}
	b.fill(0, 0, 18, 34, 0, 34, "stone_bricks*3|andesite")
	b.fill(4, 0, -1, 30, 0, L+2, "stone_bricks*3|andesite")
	// aisles, then the taller nave
	b.walls(6, 1, 6, 28, 10, L-6, p.wall)
	b.fill(7, 1, 7, 27, 10, L-7, "air")
	for z := int32(6); z <= L-4; z++ { // nave walls stand on arches
		for _, x := range []int32{12, 22} {
			for y := int32(1); y <= 22; y++ {
				m := (z - 4) % 6 // piers every six
				open := m != 0 && (y <= 6 || y == 7 && m != 1 && m != 5 || y == 8 && m == 3)
				if !open {
					b.set(x, y, z, p.wall)
				}
			}
			if (z-4)%6 == 0 {
				b.post(x, z, 1, 22, p.trim)
				in := int32(1)
				if x == 22 {
					in = -1
				}
				b.post(x+in, z, 1, 16, p.trim)
				b.set(x+in, 1, z, p.rib)
				b.set(x+in, 17, z, ss+"[facing="+map[bool]string{true: "west", false: "east"}[in > 0]+",half=top]")
			}
		}
	}
	b.fill(13, 1, 6, 21, 22, L-5, "air")
	for z := int32(6); z <= L-5; z++ {
		if (z-4)%6 == 0 {
			b.post(13, z, 1, 17, p.trim)
			b.post(21, z, 1, 17, p.trim)
			b.set(13, 18, z, ss+"[facing=west,half=top]")
			b.set(21, 18, z, ss+"[facing=east,half=top]")
		}
	}
	// the vault, a pointed barrel with a rib at each pier
	for z := int32(5); z <= L-5; z++ {
		rib := (z-4)%6 == 0
		for d := int32(0); d <= 4; d++ {
			y := 17 + int32(math.Round(4.6*math.Sqrt(1-float64(d*d)/29)))
			for _, x := range []int32{C - d, C + d} {
				for h := y; h <= 22; h++ {
					m := p.wall
					if h == y {
						m = map[bool]string{true: p.trim, false: p.trim}[rib]
						if !rib {
							m = p.wall
						}
					}
					b.set(x, h, z, m)
				}
				if rib && d > 0 {
					b.set(x, y-1, z, ss+"[facing="+map[bool]string{true: "west", false: "east"}[x < C]+",half=top]")
				}
			}
		}
	}
	b.pitched(12, 5, 22, L-5, 23, "z", p.roof, p.roofTrim, p.wall, 1, 1)
	b.fill(13, 23, 6, 21, 23, L-6, p.wall)
	for y := int32(24); y < 28; y++ {
		b.fill(12+y-22, y, 6, 22-y+22, y, L-6, p.wall)
	}
	mat, _, _ := strings.Cut(p.roof, "*")
	rs, rl, rf := family(mat)
	for z := int32(5); z <= L-5; z++ { // aisle roofs lean on the nave
		for k := int32(0); k <= 6; k++ {
			b.set(5+k, 11+k/2, z, map[bool]string{true: rl, false: rl + "[type=top]"}[k%2 == 0])
			b.set(29-k, 11+k/2, z, map[bool]string{true: rl, false: rl + "[type=top]"}[k%2 == 0])
		}
		b.fill(7, 10, z, 11, 10, z, p.trim)
		b.fill(23, 10, z, 27, 10, z, p.trim)
		for k := int32(2); k <= 6; k++ {
			b.fill(5+k, 11, z, 5+k, 10+k/2, z, p.wall)
			b.fill(29-k, 11, z, 29-k, 10+k/2, z, p.wall)
		}
	}
	_ = rs
	// windows, buttresses and flyers
	for z := int32(13); z <= L-9; z += 6 {
		if z > 17 && z < 35 {
			continue
		}
		lancet(6, 3, z, true, 1, 5)
		lancet(28, 3, z, true, 1, 5)
	}
	for z := int32(7); z <= L-9; z += 6 {
		if z > 19 && z < 33 {
			continue
		}
		lancet(12, 15, z, true, 1, 5)
		lancet(22, 15, z, true, 1, 5)
	}
	for z := int32(10); z <= L-12; z += 6 {
		if z > 16 && z < 36 {
			continue
		}
		for _, q := range [][2]int32{{5, 1}, {29, -1}} {
			x, d := q[0], q[1]
			b.fill(x, 0, z, x-d, 9, z, p.wall)
			b.fill(x, 10, z, x-d, 13, z, p.trim)
			b.set(x-d, 14, z, sl)
			b.set(x, 14, z, p.trim)
			b.set(x, 15, z, post)
			b.set(x, 16, z, "lightning_rod[facing=up]")
			for k := int32(1); k <= 6; k++ {
				f := map[bool]string{true: "east", false: "west"}[d > 0]
				b.set(x+d*k, 13+k*2/3, z, ss+"[facing="+f+"]")
				b.set(x+d*k, 12+k*2/3, z, ss+"[facing="+opposite[f]+",half=top]")
			}
		}
	}
	// transepts
	for _, t := range [][2]int32{{0, 12}, {22, 34}} {
		b.walls(t[0], 1, 21, t[1], 22, 31, p.wall)
		b.fill(t[0]+1, 1, 22, t[1]-1, 21, 30, "air")
		b.fill(t[0]+1, 22, 22, t[1]-1, 22, 30, p.wall)
		b.pitched(t[0], 21, t[1], 31, 23, "x", p.roof, p.roofTrim, p.wall, 1, 1)
		for y := int32(23); y < 28; y++ {
			b.fill(t[0]+1, y, y-1, t[1]-1, y, 53-y, p.wall)
		}
	}
	b.fill(11, 1, 22, 23, 9, 30, "air")
	for _, x := range []int32{0, 34} {
		lancet(x, 4, 26, true, 1, 13)
		lancet(x, 4, 23, true, 0, 9)
		lancet(x, 4, 29, true, 0, 9)
		for _, z := range []int32{21, 31} {
			b.fill(x-1+b2(x == 0)*0, 0, z, x+1, 20, z, p.wall)
			b.set(x, 24, z, p.trim)
			b.set(x, 25, z, post)
		}
	}
	for _, x := range []int32{6, 28} {
		for _, z := range []int32{21, 31} {
			lancet(x, 13, z, false, 1, 6)
		}
	}
	// the crossing opens right up into the tower
	b.fill(12, 1, 21, 22, 34, 31, "air")
	for _, x := range []int32{12, 22} {
		for _, z := range []int32{21, 31} {
			b.fill(x-b2(x == 22), 1, z-b2(z == 31), x+b2(x == 12), 22, z+b2(z == 21), p.trim)
		}
	}
	b.walls(12, 17, 21, 22, 23, 31, p.wall)
	for d := int32(-4); d <= 4; d++ { // four great arches
		y := 17 + int32(math.Round(4.6*math.Sqrt(1-float64(d*d)/29))) - 1
		b.fill(C+d, 17, 21, C+d, y, 21, "air")
		b.fill(C+d, 17, 31, C+d, y, 31, "air")
		b.fill(12, 17, 26+d, 12, y, 26+d, "air")
		b.fill(22, 17, 26+d, 22, y, 26+d, "air")
	}
	b.walls(12, 24, 21, 22, 38, 31, p.wall)
	b.fill(13, 24, 22, 21, 37, 30, "air")
	b.box(12, 24, 21, 22, 40, 31, p.trim, "corners")
	for _, x := range []int32{13, 21} { // lamps on the springing of the arches
		for _, z := range []int32{22, 30} {
			b.set(x, 23, z, "lantern[hanging=false]")
			if b.empty(x, 17, z-1+(z-22)/4) {
				b.set(x, 17, z-1+(z-22)/4, "lantern[hanging=false]")
			}
		}
	}
	for _, x := range []int32{12, 22} {
		for _, z := range []int32{22, 30} {
			if b.empty(x, 17, z) {
				b.set(x, 17, z, "lantern[hanging=false]")
			}
		}
	}
	for _, x := range []int32{C - 2, C + 2} {
		lancet(x, 29, 21, false, 1, 7)
		lancet(x, 29, 31, false, 1, 7)
	}
	for _, z := range []int32{24, 28} {
		lancet(12, 29, z, true, 1, 7)
		lancet(22, 29, z, true, 1, 7)
	}
	b.fill(12, 38, 21, 22, 38, 31, p.trim)
	b.cornice(12, 21, 22, 31, 38, p.stair)
	for _, x := range []int32{12, 22} {
		for _, z := range []int32{21, 31} {
			b.post(x, z, 39, 42, p.trim)
			b.set(x, 43, z, post)
			b.set(x, 44, z, "lightning_rod[facing=up]")
		}
	}
	for y := 0; y < 27; y++ { // the spire
		r := 5.2 * (1 - float64(y)/27)
		b.disc(C, float64(39+y), 26, r, r, 0, p.roof)
	}
	b.post(C, 26, 62, 66, p.roofTrim)
	b.set(C, 67, 26, "gold_block")
	b.set(C, 68, 26, "lightning_rod[facing=up]")
	b.chandelier(C, 38, 26, 29, 3, "dark_oak")
	// the rounded east end
	for y := int32(1); y <= 22; y++ {
		for x := int32(11); x <= 23; x++ {
			for z := int32(-1); z <= 5; z++ {
				q := math.Hypot(float64(x)-C, float64(z)-5)
				if q <= 5.6 && q > 4.6 {
					b.set(x, y, z, p.wall)
				} else if q <= 4.6 {
					b.set(x, y, z, "air")
				}
			}
		}
	}
	b.fill(13, 1, 5, 21, 17, 7, "air")
	b.disc(C, 0, 5, 5.6, 5.6, 0, p.floor2)
	b.disc(C, 22, 5, 4.6, 4.6, 0, p.trim)
	for k := int32(0); k < 7; k++ {
		r := 6.4 - float64(k)
		for x := int32(10); x <= 24; x++ {
			for z := int32(-2); z <= 5; z++ {
				if q := math.Hypot(float64(x)-C, float64(z)-5); q <= r && b.empty(x, 23+k, z) {
					b.set(x, 23+k, z, p.roof[:0]+rf)
				}
			}
		}
	}
	for i := 0; i < 5; i++ {
		a := math.Pi + float64(i+1)*math.Pi/6
		x, z := int32(math.Round(C+math.Cos(a)*5.1)), int32(math.Round(5+math.Sin(a)*5.1))
		for y := int32(5); y < 16; y++ {
			b.set(x, y, z, pane(x, y, z))
		}
	}
	// the west front, which faces south here: two towers and a rose window
	for _, x := range []int32{4, 22} {
		b.walls(x, 1, L-8, x+8, 38, L, p.wall)
		b.fill(x+1, 1, L-7, x+7, 38, L-1, "air")
		b.box(x, 1, L-8, x+8, 40, L, p.trim, "corners")
		b.fill(x+1, 0, L-7, x+7, 0, L-1, p.floor2)
		for _, y := range []int32{12, 24} {
			b.walls(x, y, L-8, x+8, y, L, p.trim)
			b.cornice(x, L-8, x+8, L, y, p.stair)
			b.fill(x+1, y, L-7, x+7, y, L-1, p.wood+"_planks")
		}
		b.fill(x+1, 34, L-7, x+7, 34, L-1, p.wood+"_planks")
		lancet(x+4, 15, L, false, 1, 7)
		lancet(x+4, 26, L, false, 1, 6)
		b.fill(x+3, 35, L, x+5, 37, L, "air")
		b.fill(x+3, 35, L-8, x+5, 37, L-8, "air")
		b.fill(x, 35, L-5, x, 37, L-3, "air")
		b.fill(x+8, 35, L-5, x+8, 37, L-3, "air")
		for _, q := range [][2]int32{{x + 4, L}, {x + 4, L - 8}} {
			b.set(q[0], 35, q[1], p.wood+"_fence")
			b.set(q[0]-1, 35, q[1], p.wood+"_fence")
			b.set(q[0]+1, 35, q[1], p.wood+"_fence")
		}
		for _, q := range []int32{L - 5, L - 4, L - 3} {
			b.set(x, 35, q, p.wood+"_fence")
			b.set(x+8, 35, q, p.wood+"_fence")
		}
		b.walls(x, 39, L-8, x+8, 39, L, p.trim)
		b.cornice(x, L-8, x+8, L, 39, p.stair)
		b.fill(x+1, 39, L-7, x+7, 39, L-1, p.trim)
		for _, X := range []int32{x, x + 8} {
			for _, Z := range []int32{L - 8, L} {
				b.post(X, Z, 40, 42, p.trim)
				b.set(X, 43, Z, post)
			}
		}
		for y := 0; y < 17; y++ {
			r := 4.3 * (1 - float64(y)/17)
			b.disc(float64(x+4), float64(40+y), L-4, r, r, 0, p.roof)
		}
		b.set(x+4, 57, L-4, "lightning_rod[facing=up]")
		b.beam(x+1, 38, L-4, x+7, L-4, p.wood+"_log")
		b.set(x+3, 37, L-4, "bell[attachment=ceiling,facing=north]")
		b.set(x+5, 37, L-4, "bell[attachment=ceiling,facing=north]")
		// a ladder to the bells
		for y := int32(1); y <= 34; y++ {
			b.set(x+7, y, L-7, "ladder[facing=south]")
			b.set(x+7, y, L-8, p.wall)
		}
		for _, y := range []int32{11, 23, 33} {
			b.set(x+4, y, L-4, "lantern[hanging=true]")
		}
		for _, y := range []int32{1, 13, 25} {
			b.set(x+1, y, L-1, p.trim)
			b.set(x+1, y+1, L-1, "lantern[hanging=false]")
			b.set(x+7, y, L-1, p.trim)
			b.set(x+7, y+1, L-1, "lantern[hanging=false]")
		}
		b.set(x+2, 13, L-2, "barrel[facing=up]")
		b.set(x+3, 13, L-2, "barrel[facing=up]")
		b.set(x+2, 25, L-2, "hay_block")
		b.set(x+2, 35, L-6, "lantern[hanging=false]")
		// way in from the aisle
		b.fill(x+3, 1, L-8, x+5, 4, L-8, "air")
		b.set(x+3, 4, L-8, ss+"[facing=west,half=top]")
		b.set(x+5, 4, L-8, ss+"[facing=east,half=top]")
	}
	b.fill(13, 1, L-1, 21, 28, L-1, p.wall)
	b.fill(13, 1, L-4, 21, 22, L-2, "")
	b.fill(13, 23, L-4, 21, 28, L-2, p.wall)
	for y := int32(29); y < 35; y++ {
		b.fill(13+y-29, y, L-1, 21-y+29, y, L-1, p.wall)
	}
	for x := int32(13); x <= 21; x++ { // the rose
		for y := int32(14); y <= 23; y++ {
			dx, dy := float64(x-C), float64(y)-18.5
			q := math.Hypot(dx, dy)
			if q > 4.4 {
				continue
			}
			s := []string{"yellow_stained_glass", "red_stained_glass", "blue_stained_glass", "purple_stained_glass"}[min(3, int(q))]
			a := math.Mod(math.Atan2(dy, dx)/math.Pi*4+8, 1)
			if q < 1.2 {
				s = "yellow_stained_glass"
			} else if q > 3.7 {
				s = p.trim
			} else if a < .12 || a > .88 {
				s = p.trim
			}
			for z := int32(L - 4); z <= L-1; z++ {
				if z == L-1 {
					b.set(x, y, z, s)
				} else {
					b.set(x, y, z, "air")
				}
			}
		}
	}
	for k := int32(0); k < 4; k++ { // a doorway of nested arches
		b.fill(C-1-k, 1, L-1+k, C+1+k, 7+k, L-1+k, p.trim)
		w := k + 1
		b.fill(C-w+1, 1, L-1+k, C+w-1, 5+k, L-1+k, "air")
		if k == 0 {
			b.fill(C, 1, L-1, C, 5, L-1, p.trim)
		}
	}
	b.fill(C-1, 1, L-1, C+1, 6, L-1, p.trim)
	b.fill(C-1, 3, L-1, C+1, 5, L-1, pane(0, 0, 0))
	b.set(C, 4, L-1, "yellow_stained_glass")
	b.door(C-1, 1, L-1, "south", p.wood, 2)
	b.set(C+1, 1, L-1, p.trim)
	b.set(C+1, 2, L-1, p.trim)
	b.fill(12, 0, L+1, 22, 0, L+5, "stone_bricks*3|andesite*2|polished_andesite")
	b.set(C-2, 1, L+3, "")
	// floors
	for x := int32(1); x <= 33; x++ {
		for z := int32(1); z <= L-2; z++ {
			if x >= 7 && x <= 27 && z >= 6 || z >= 22 && z <= 30 {
				b.set(x, 0, z, map[bool]string{true: "polished_diorite", false: p.floor2}[(x/2+z/2)%2 == 0])
			}
		}
	}
	b.fill(C-1, 1, 34, C+1, 1, L-3, p.cloth+"_carpet")
	b.fill(C-1, 1, 17, C+1, 1, 33, p.cloth+"_carpet")
	// pews, with the aisle clear
	for z := int32(35); z <= L-10; z += 3 {
		for x := int32(14); x <= 20; x++ {
			if abs(x-C) > 1 {
				b.set(x, 1, z, p.wood+"_stairs[facing=south]")
			}
		}
	}
	for z := int32(10); z <= L-12; z += 6 { // lamps between the piers, candles in the aisles
		if z < 18 || z > 34 {
			b.hang(C, 21, z+3, 12)
			for _, x := range []int32{9, 25} {
				b.hang(x, 10, z+3, 3)
			}
		}
	}
	for _, q := range [][2]int32{{3, 26}, {8, 26}, {26, 26}, {31, 26}} {
		b.hang(q[0], 22, q[1], 13)
	}
	// the choir: stalls, an organ and the high altar up three steps
	for z := int32(10); z <= 16; z++ {
		b.set(14, 1, z, p.wood+"_stairs[facing=west]")
		b.set(20, 1, z, p.wood+"_stairs[facing=east]")
	}
	b.fill(13, 1, 2, 21, 1, 7, p.trim)
	b.disc(C, 1, 5, 4.4, 4.4, 0, p.trim)
	b.fill(13, 1, 8, 21, 1, 8, ss+"[facing=north]")
	b.fill(C-3, 2, 2, C+3, 2, 4, p.floor2)
	b.fill(C-3, 2, 5, C+3, 2, 5, ss+"[facing=north]")
	b.fill(C-1, 3, 2, C+1, 3, 2, "smooth_quartz")
	b.set(C, 4, 2, "candle[candles=4,lit=true]")
	b.set(C-1, 4, 2, "candle[candles=3,lit=true]")
	b.set(C+1, 4, 2, "candle[candles=3,lit=true]")
	b.set(C-3, 3, 3, "gold_block")
	b.set(C+3, 3, 3, "gold_block")
	b.set(C-3, 4, 3, "lantern[hanging=false]")
	b.set(C+3, 4, 3, "lantern[hanging=false]")
	b.set(C-3, 2, 7, p.trim)
	b.set(C-3, 3, 7, "lectern[facing=south,has_book=false]")
	for i := int32(0); i < 5; i++ { // organ pipes in the north transept
		b.post(2+i*2-b2(i > 2)*0, 22, 1, 3, p.wood+"_planks")
		b.post(2+i*2, 22, 4, 9+3-abs(i-2)*2, "waxed_cut_copper")
	}
	b.fill(2, 1, 22, 10, 2, 22, p.wood+"_planks")
	b.fill(5, 1, 23, 7, 1, 23, p.wood+"_stairs[facing=south,half=top]")
	b.set(6, 1, 25, p.wood+"_stairs[facing=south]")
	b.set(5, 2, 23, "candle[candles=3,lit=true]")
	b.set(7, 2, 23, "candle[candles=3,lit=true]")
	for z := int32(10); z <= L-4; z += 6 { // tall candlesticks by the piers
		if z > 17 && z < 34 {
			continue
		}
		for _, x := range []int32{10, 24} {
			if b.empty(x, 1, z) {
				b.set(x, 1, z, post)
				b.set(x, 2, z, "lantern[hanging=false]")
			}
		}
	}
	for _, q := range [][2]int32{{13, 23}, {21, 23}, {13, 29}, {21, 29}, {1, 30}, {33, 30}, {1, 23}, {33, 24}, {14, 18}, {20, 18}, {14, 9}, {20, 9}, {14, L - 5}, {20, L - 5}, {11, L - 2}, {23, L - 2}} {
		if b.empty(q[0], 1, q[1]) {
			b.set(q[0], 1, q[1], post)
			b.set(q[0], 2, q[1], "lantern[hanging=false]")
		}
	}
	// side chapels and the font
	b.fill(29, 1, 22, 32, 1, 22, "smooth_quartz")
	b.set(30, 2, 22, "candle[candles=4,lit=true]")
	b.set(31, 2, 22, "candle[candles=3,lit=true]")
	b.set(29, 2, 22, "potted_white_tulip")
	b.set(32, 2, 22, "potted_lily_of_the_valley")
	for _, z := range []int32{25, 27, 29} {
		b.fill(29, 1, z, 32, 1, z, p.wood+"_stairs[facing=south]")
	}
	b.set(9, 1, L-11, p.trim)
	b.set(9, 2, L-11, "water_cauldron[level=3]")
	for _, z := range []int32{13, 43} {
		for _, x := range []int32{7, 27} {
			b.fill(x, 1, z-1, x, 1, z+1, "smooth_quartz")
			b.set(x, 2, z, "candle[candles=4,lit=true]")
			b.set(x, 2, z-1, "candle[candles=2,lit=true]")
			b.set(x, 2, z+1, "potted_white_tulip")
		}
	}
	for _, x := range []int32{14, 20} {
		b.at(x, 0, L+4, 0, func() { lampPost(b, 0) })
	}
}
