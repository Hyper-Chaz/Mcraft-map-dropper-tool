package main

import (
	"math"
	"strings"
)

func grandLibrary(b *bld, o Opt) {
	p := nobles[[]int{1, 2, 0}[o.Style]]
	b.calm = true
	st := p.stair
	const W, D, H, C = 40, 30, 17, 20
	b.fill(-2, 0, -2, W+2, 0, D+2, "stone_bricks*3|andesite*2")
	b.wing(0, 0, W, D, 1, H, p)
	b.walls(0, 1, 0, W, 1, D, p.trim)
	for _, y := range []int32{7, 12} {
		b.walls(0, y, 0, W, y, D, p.trim)
	}
	b.cornice(0, 0, W, D, H, st)
	for x := int32(1); x < W; x++ {
		for z := int32(1); z < D; z++ {
			b.set(x, 0, z, map[bool]string{true: "polished_diorite", false: "polished_deepslate"}[(x+z)%2 == 0])
		}
	}
	// two galleries run all the way round, one above the other
	rail := p.wood + "_fence"
	for _, y := range []int32{7, 12} {
		b.fill(1, y, 1, W-1, y, D-1, p.floor)
		b.fill(7, y, 7, W-7, y, D-7, "air")
		b.walls(6, y+1, 6, W-6, y+1, D-6, rail)
		b.walls(6, y, 6, W-6, y, D-6, p.trim)
		for x := int32(6); x <= W-6; x += 7 {
			b.set(x, y+1, 6, p.trim)
			b.set(x, y+1, D-6, p.trim)
		}
	}
	for _, x := range []int32{6, 13, 27, 34} { // columns carry them
		for _, z := range []int32{6, D - 6} {
			b.post(x, z, 1, H, p.pillar)
			b.set(x, 1, z, p.trim)
			for _, y := range []int32{6, 11, H - 1} {
				for d, q := range dirXZ {
					if b.empty(x+q[0], y, z+q[1]) {
						b.set(x+q[0], y, z+q[1], st+"_stairs[facing="+opposite[d]+",half=top]")
					}
				}
			}
		}
	}
	// a flat roof with a balustrade, and a dome over the reading room
	b.fill(0, H+1, 0, W, H+1, D, p.trim)
	b.walls(0, H+2, 0, W, H+2, D, p.trim)
	for i := int32(0); i <= W; i += 4 {
		b.set(i, H+3, 0, p.trim)
		b.set(i, H+3, D, p.trim)
	}
	const cz = 15.0
	b.disc(C, H+1, cz, 10, 10, 0, "air")
	for y := int32(H + 1); y <= H+5; y++ { // the drum
		b.disc(C, float64(y), cz, 11, 11, 1, p.wall)
		b.disc(C, float64(y), cz, 10, 10, 0, "air")
	}
	ring(16, func(i int, co, si float64) {
		x, z := int32(math.Round(C+co*11)), int32(math.Round(cz+si*11))
		for y := int32(H + 2); y <= H+5; y++ {
			if i%2 == 0 {
				b.set(x, y, z, p.trim)
			} else if y > H+2 {
				b.set(x, y, z, "glass")
			}
		}
	})
	b.disc(C, H+6, cz, 12, 12, 1.4, p.trim)
	mat, _, _ := strings.Cut(p.roof, "*")
	_, _, full := family(mat)
	b.ball(C, H+6, cz, 11, 10, 11, 1, true, full)
	b.ball(C, H+6, cz, 10, 9, 10, 0, true, "air")
	b.disc(C, H+6, cz, 10, 10, 0, "air")
	ring(8, func(_ int, co, si float64) { // ribs
		for t := 0.0; t <= 1; t += .04 {
			b.set(int32(math.Round(C+co*11*math.Cos(t*math.Pi/2))), int32(math.Round(H+6+10*math.Sin(t*math.Pi/2))), int32(math.Round(cz+si*11*math.Cos(t*math.Pi/2))), p.accent)
		}
	})
	b.disc(C, H+16, cz, 2.4, 2.4, 0, p.trim)
	b.cylinder(C, H+17, cz, 2, 2, 3, 1, "glass")
	b.disc(C, H+20, cz, 2.4, 2.4, 0, p.trim)
	b.set(C, H+21, 15, p.accent)
	b.set(C, H+22, 15, "lightning_rod[facing=up]")
	b.set(C, H+16, 15, "sea_lantern")
	b.chandelier(C, H+15, 15, 17, 3, "dark_oak")
	b.set(C, H+15, 15, p.trim)
	b.chandelier(C-6, H+13, 15, 12, 2, "dark_oak")
	b.chandelier(C+6, H+13, 15, 12, 2, "dark_oak")
	b.set(C-6, H+13, 15, full)
	b.set(C+6, H+13, 15, full)
	// the front: steps, six columns and a pediment
	b.fill(8, 0, D+1, 32, 0, D+9, p.trim)
	b.fill(8, 1, D+1, 32, 1, D+6, p.trim)
	b.fill(8, 1, D+7, 32, 1, D+7, st+"_stairs[facing=north]")
	for x := int32(9); x <= 31; x += 4 {
		if x == 21 || x == 17 {
		}
		b.set(x, 2, D+6, p.trim)
		b.post(x, D+6, 3, 12, p.pillar)
		b.set(x, 13, D+6, p.trim)
		for d, q := range dirXZ {
			b.set(x+q[0], 13, D+6+q[1], st+"_stairs[facing="+opposite[d]+",half=top]")
		}
	}
	b.fill(8, 14, D+1, 32, 15, D+7, p.trim)
	b.pitched(9, D, 31, D+7, 16, "z", mat, st, p.trim, 1, 1)
	for y := int32(16); y < 27; y++ {
		if 9+y-16 <= 31-y+16 {
			b.fill(9+y-16, y, D+1, 31-y+16, y, D+6, p.trim)
		}
	}
	b.disc3(C, 20, D+7, 2.2, p.accent)
	b.sign(C, 12, D+1, "south", p.wood, "", true)
	b.set(C, 12, D+1, "air")
	b.fill(C-1, 1, D, C+1, 1, D, p.trim)
	b.fill(C-1, 1, D-1, C+1, 1, D-1, st+"_stairs[facing=south]")
	b.fill(C-2, 2, D, C+2, 6, D, p.trim)
	b.fill(C-1, 5, D, C+1, 5, D, p.glass)
	b.door(C, 2, D, "south", p.wood, 1)
	b.set(C, 4, D, p.trim)
	b.door(C-1, 2, D, "south", p.wood, 1)
	b.door(C+1, 2, D, "south", p.wood, 1)
	b.fill(C-1, 1, D+1, C+1, 1, D+6, p.trim)
	b.fill(C-1, 2, D+1, C+1, 2, D+6, p.cloth+"_carpet")
	for _, x := range []int32{13, 27} {
		b.hang(x, 14, D+3, 5)
	}
	// tall windows between the shelves, all round
	for _, x := range []int32{5, 11, 29, 35} {
		b.sash(x, 2, D, "south", 1, 4, p)
	}
	for _, y := range []int32{8, 13} {
		for x := int32(5); x <= 35; x += 6 {
			b.sash(x, y+1, 0, "north", 1, 2, p)
			if x < 14 || x > 26 || y == 8 {
				b.sash(x, y+1, D, "south", 1, 2, p)
			}
		}
		for z := int32(6); z <= D-6; z += 6 {
			b.sash(0, y+1, z, "west", 1, 2, p)
			b.sash(W, y+1, z, "east", 1, 2, p)
		}
	}
	// shelves line every wall, leaving the windows clear
	for i, y := range []int32{1, 8, 13} {
		h := []int32{6, 4, 4}[i]
		for x := int32(1); x < W; x++ {
			if (x-5)%6 != 0 && x > 0 {
				b.shelves(x, y, 1, "north", 1, h, p.wood)
				if y > 1 || abs(x-C) > 3 {
					b.shelves(x, y, D-1, "south", 1, h, p.wood)
				}
			}
		}
		for z := int32(2); z < D-1; z++ {
			if z%6 != 0 {
				b.shelves(1, y, z, "west", 1, h, p.wood)
				b.shelves(W-1, y, z, "east", 1, h, p.wood)
			}
		}
	}
	// stacks jut out below the galleries and make quiet corners
	for _, z := range []int32{6, 11, 19, 24} {
		for _, q := range [][2]int32{{2, 5}, {W - 5, W - 2}} {
			if z != 11 && z != 19 {
				continue
			}
			b.fill(q[0], 1, z, q[1]-b2(q[0] == 2)*0, 4, z, "bookshelf*6|chiseled_bookshelf[facing=south]")
		}
	}
	for _, x := range []int32{4, W - 4} {
		for _, z := range []int32{8, 15, 22} {
			b.set(x, 1, z, p.wood+"_slab[type=top]")
			b.set(x, 2, z, "candle[candles=3,lit=true]")
			b.set(x, 1, z-1, p.wood+"_stairs[facing=north]")
			b.set(x, 1, z+1, p.wood+"_stairs[facing=south]")
		}
	}
	// the reading room
	for _, z := range []int32{10, 15, 20} {
		for _, x := range []int32{10, 24} {
			b.table(x, 1, z, x+6, z, p.wood, p.wood, false)
			for i := int32(1); i < 6; i += 2 {
				b.set(x+i, 2, z, []string{"lantern[hanging=false]", "candle[candles=2,lit=true]", "lantern[hanging=false]"}[i/2])
			}
		}
	}
	b.fill(C-1, 1, 5, C+1, 1, D-3, p.cloth+"_carpet")
	b.disc(C, 1, 15, 2.4, 2.4, 0, p.trim)
	b.set(C, 2, 15, p.wood+"_fence") // a globe
	b.ball(C, 4, 15, 1.2, 1.2, 1.2, 0, false, "blue_concrete*2|lime_concrete|light_blue_concrete")
	// the librarians' desk faces the door
	for x := int32(C - 4); x <= C+4; x++ {
		if abs(x-C) > 1 {
			b.set(x, 1, 25, p.wood+"_stairs[facing=north,half=top]")
		}
	}
	b.set(C-3, 2, 25, "lantern[hanging=false]")
	b.set(C+3, 2, 25, "decorated_pot[facing=south]")
	b.set(C-3, 1, 24, p.wood+"_stairs[facing=north]")
	b.set(C+3, 1, 24, "lectern[facing=south,has_book=false]")
	// stairs in the back corners, from the ground to the top gallery
	for _, s := range []int32{0, 1} {
		x := int32(9)
		f := "west"
		if s == 1 {
			x, f = W-9, "east"
		}
		z := int32(3)
		if s == 1 {
			z = 2
		}
		b.fill(min(x, x+(1-2*s)*-5), 1, 2, max(x, x+(1-2*s)*-5), 3, 3, "air")
		b.stairwell(x+(1-2*s)*3, 1, z, f, p.wood, 2, 7, "")
		b.stairwell(x+(1-2*s)*2, 8, z, f, p.wood, 2, 5, "")
	}
	for _, y := range []int32{7, 12} {
		for i := int32(4); i <= W-4; i += 8 {
			b.set(i, y-1, 4, "lantern[hanging=true]")
			b.set(i, y-1, D-4, "lantern[hanging=true]")
		}
		for _, z := range []int32{9, 15, 21} {
			b.set(3, y-1, z, "lantern[hanging=true]")
			b.set(W-3, y-1, z, "lantern[hanging=true]")
		}
	}
	for i := int32(4); i <= W-4; i += 8 {
		b.set(i, H, 4, "lantern[hanging=true]")
		b.set(i, H, D-4, "lantern[hanging=true]")
	}
	for _, z := range []int32{9, 15, 21} {
		b.set(3, H, z, "lantern[hanging=true]")
		b.set(W-3, H, z, "lantern[hanging=true]")
	}
	for _, y := range []int32{8, 13} { // armchairs on the galleries
		for _, z := range []int32{12, 18} {
			b.set(3, y, z, p.wood+"_stairs[facing=west]")
			b.set(W-3, y, z, p.wood+"_stairs[facing=east]")
			b.set(3, y, z+1, "barrel[facing=up]")
			b.set(W-3, y, z+1, "barrel[facing=up]")
			b.set(3, y+1, z+1, "candle[candles=2,lit=true]")
			b.set(W-3, y+1, z+1, "candle[candles=2,lit=true]")
		}
	}
	for _, x := range []int32{6, 34} {
		b.at(x, 0, D+8, 0, func() { lampPost(b, 0) })
	}
	b.path([][3]int32{{C, 0, D + 10}, {C, 0, D + 12}}, "stone_bricks*3|andesite", 7, false)
}

// disc3 is a disc standing upright, facing along Z.
func (b *bld) disc3(cx, cy, z int32, r float64, s string) {
	for x := -int32(r) - 1; x <= int32(r)+1; x++ {
		for y := -int32(r) - 1; y <= int32(r)+1; y++ {
			if math.Hypot(float64(x), float64(y)) <= r+.3 {
				b.set(cx+x, cy+y, z, s)
			}
		}
	}
}

// carriage is one coach, five wide, with its floor level with the platform. Its doors are on both sides.
func carriage(b *bld, z1, z2 int32, body, wood, seat string) {
	b.fill(0, 1, z1, 4, 1, z2, wood+"_planks")
	b.walls(0, 2, z1, 4, 5, z2, body)
	b.fill(1, 2, z1+1, 3, 5, z2-1, "air")
	for z := z1 + 1; z < z2; z++ {
		if (z-z1)%4 != 0 {
			b.set(0, 3, z, "glass_pane")
			b.set(4, 3, z, "glass_pane")
			b.set(0, 4, z, "glass_pane")
			b.set(4, 4, z, "glass_pane")
		}
	}
	b.fill(0, 6, z1, 4, 6, z2, "dark_oak_slab")
	b.fill(1, 6, z1, 3, 6, z2, "dark_oak_planks")
	b.fill(1, 7, z1, 3, 7, z2, "dark_oak_slab")
	m := (z1 + z2) / 2
	for _, x := range []int32{0, 4} {
		b.fill(x, 2, m, x, 3, m, "air")
		b.set(x, 4, m, body)
	}
	for z := z1 + 2; z < z2-1; z += 3 {
		if abs(z-m) < 2 {
			continue
		}
		b.set(1, 2, z, seat+"_stairs[facing=north]")
		b.set(3, 2, z, seat+"_stairs[facing=north]")
		b.set(1, 2, z+1, seat+"_stairs[facing=south]")
		b.set(3, 2, z+1, seat+"_stairs[facing=south]")
	}
	b.set(2, 5, m, "lantern[hanging=true]")
	b.set(2, 5, z1+2, "lantern[hanging=true]")
	b.set(2, 5, z2-2, "lantern[hanging=true]")
}

func railwayStation(b *bld, o Opt) {
	p := nobles[o.Style]
	b.calm = true
	st := p.stair
	engine := []string{"green", "blue", "red"}[o.Style]
	const W, S = 40, 44 // the train shed runs from 0 to S, with the station building in front of it
	// two tracks between three platforms
	b.fill(0, 0, 0, W, 0, S, "gravel*4|andesite|coarse_dirt")
	for _, x := range []int32{14, 26} {
		for z := int32(-4); z <= S-3; z++ {
			b.fill(x-1, 0, z, x+1, 0, z, "gravel*4|andesite")
			if z%2 == 0 {
				b.fill(x-1, 0, z, x+1, 0, z, "spruce_planks")
			}
			b.set(x, 1, z, "rail[shape=north_south]")
		}
		b.fill(x-1, 1, S-2, x+1, 1, S-2, "polished_blackstone") // buffers
		b.set(x-1, 2, S-2, "red_concrete")
		b.set(x+1, 2, S-2, "red_concrete")
	}
	for _, q := range [][2]int32{{3, 11}, {17, 23}, {29, 37}} {
		b.fill(q[0], 1, 0, q[1], 1, S, "smooth_stone*3|polished_andesite")
		b.fill(q[0], 1, 0, q[0], 1, S, "stone_bricks")
		b.fill(q[1], 1, 0, q[1], 1, S, "stone_bricks")
	}
	b.fill(3, 1, S-1, 37, 1, S, "smooth_stone*3|polished_andesite")
	for z := int32(0); z < S-2; z++ { // a pale line along each edge
		for _, x := range []int32{11, 17, 23, 29} {
			b.set(x, 1, z, map[bool]string{true: "sea_lantern", false: "polished_diorite"}[z%6 == 3])
		}
	}
	// the great curved roof, on iron ribs
	for z := int32(0); z <= S; z++ {
		rib := z%6 == 0 || z == S
		last := int32(9)
		for i := int32(0); i <= 18; i++ {
			y := 9 + int32(math.Round(12*math.Sqrt(1-float64((18-i)*(18-i))/(18.6*18.6))))
			for h := min(last+1, y); h <= y; h++ {
				m := "glass"
				if rib {
					m = p.accent
				} else if i < 4 || i > 15 {
					m, _, _ = strings.Cut(p.roof, "*")
					_, _, m = family(m)
				}
				b.set(2+i, h, z, m)
				b.set(38-i, h, z, m)
			}
			last = y
		}
		for _, x := range []int32{2, 38} {
			b.fill(x, 1, z, x, 9, z, p.wall)
			if m := z % 6; m == 2 || m == 3 || m == 4 {
				b.fill(x, 4, z, x, 7, z, p.glass)
			} else if m == 0 {
				b.fill(x, 0, z, x, 9, z, p.trim)
			}
		}
		if z%6 == 3 {
			b.hang(8, 17, z, 7)
			b.set(8, 17, z, p.accent)
			b.hang(32, 17, z, 7)
			b.set(32, 17, z, p.accent)
			b.hang(20, 21, z, 11)
		}
	}
	for z := int32(6); z < S-4; z += 6 { // iron columns down the middle platform
		b.post(20, z, 2, 9, "polished_blackstone_wall")
		b.set(20, 2, z, "polished_blackstone")
		for d, q := range dirXZ {
			b.set(20+q[0], 9, z+q[1], "polished_blackstone_stairs[facing="+opposite[d]+",half=top]")
		}
	}
	// benches, trolleys and lamps
	for z := int32(5); z < S-6; z += 9 {
		for _, x := range []int32{4, 36} {
			f := map[bool]string{true: "west", false: "east"}[x == 4]
			b.fill(x, 2, z, x, 2, z+2, p.wood+"_stairs[facing="+f+"]")
			b.set(x, 2, z+4, "barrel[facing=up]")
			b.set(x, 3, z+4, "lantern[hanging=false]")
		}
		b.set(19, 2, z+3, p.wood+"_stairs[facing=east]")
		b.set(21, 2, z+3, p.wood+"_stairs[facing=west]")
		b.set(19, 2, z+4, p.wood+"_stairs[facing=east]")
		b.set(21, 2, z+4, p.wood+"_stairs[facing=west]")
		b.set(20, 2, z+3, p.wood+"_planks")
		b.set(20, 2, z+4, p.wood+"_planks")
		b.set(20, 3, z+4, "potted_red_tulip")
	}
	b.set(33, 2, 12, "barrel[facing=up]")
	b.set(34, 2, 12, "barrel[facing=east]")
	b.set(33, 2, 13, "chest[facing=west]")
	b.set(33, 3, 12, "chest[facing=west]")
	// the train on the first track: two coaches, a tender and the engine
	b.at(12, 0, 0, 0, func() {
		carriage(b, 28, 40, engine+"_terracotta", "spruce", p.wood)
		carriage(b, 15, 27, engine+"_terracotta", "spruce", p.wood)
		b.fill(0, 1, 11, 4, 1, 14, "black_concrete")
		b.walls(0, 2, 11, 4, 3, 14, engine+"_concrete")
		b.fill(1, 2, 12, 3, 3, 13, "coal_block")
		b.fill(1, 4, 12, 3, 4, 13, "coal_block")
		b.fill(2, 5, 12, 2, 5, 13, "coal_block")
		b.fill(0, 1, 7, 4, 1, 10, "black_concrete") // the cab
		b.walls(0, 2, 7, 4, 5, 10, engine+"_concrete")
		b.fill(1, 2, 8, 3, 5, 10, "air")
		b.fill(0, 2, 9, 4, 4, 9, "air")
		b.set(0, 4, 8, "glass_pane")
		b.set(4, 4, 8, "glass_pane")
		b.fill(0, 6, 7, 4, 6, 10, "polished_blackstone_slab")
		b.set(2, 2, 8, "furnace[facing=south,lit=true]")
		b.set(1, 2, 8, "lever[face=floor,facing=south]")
		b.set(2, 5, 9, "lantern[hanging=true]")
		b.fill(2, 6, 9, 2, 6, 9, "polished_blackstone")
		for z := int32(0); z < 7; z++ { // the boiler
			for x := int32(0); x <= 4; x++ {
				for y := int32(2); y <= 5; y++ {
					if q := math.Hypot(float64(x-2), float64(y)-3.5); q < 2.2 {
						m := engine + "_concrete"
						if z == 0 || z == 3 {
							m = p.accent
						}
						b.set(x, y, z, m)
					}
				}
			}
			b.fill(1, 1, z, 3, 1, z, "black_concrete")
		}
		b.set(2, 3, -1, "polished_blackstone")
		b.set(2, 4, -1, "lantern[hanging=false]")
		b.fill(0, 1, -1, 4, 1, -1, "red_concrete")
		b.fill(1, 1, -2, 3, 1, -2, "polished_blackstone_stairs[facing=south]")
		b.post(2, 1, 6, 7, "polished_blackstone")
		b.set(2, 8, 1, "campfire[lit=true]")
		b.set(2, 6, 4, p.accent)
		for _, z := range []int32{1, 3, 5, 8, 12} {
			for _, x := range []int32{0, 4} {
				b.set(x, 1, z, "gray_concrete")
			}
		}
	})
	// goods wagons on the second
	b.at(24, 0, 0, 0, func() {
		for i, z := range []int32{4, 13, 22} {
			b.fill(0, 1, z, 4, 1, z+7, "dark_oak_planks")
			b.walls(0, 2, z, 4, 2, z+7, "spruce_planks")
			switch i {
			case 0:
				b.fill(1, 2, z+1, 3, 2, z+6, "coal_block")
				b.fill(2, 3, z+2, 2, 3, z+5, "coal_block")
			case 1:
				b.fill(1, 2, z+1, 3, 3, z+6, "barrel[facing=up]*2|hay_block|barrel[facing=north]")
			case 2:
				for x := int32(1); x < 4; x++ {
					b.fill(x, 2, z, x, 2, z+7, "spruce_log[axis=z]")
				}
				b.fill(2, 3, z, 2, 3, z+7, "spruce_log[axis=z]")
			}
		}
	})
	// the station building: a tall booking hall between two lower wings
	z1, z2 := int32(S), int32(S+13)
	for _, x := range []int32{0, 28} {
		b.wing(x, z1, x+12, z2, 1, 11, p)
		b.walls(x, 6, z1, x+12, 6, z2, p.trim)
		b.fill(x+1, 0, z1+1, x+11, 1, z2-1, p.floor)
		b.fill(x+1, 6, z1+1, x+11, 6, z2-1, p.floor)
		b.fill(x+1, 11, z1+1, x+11, 11, z2-1, p.floor)
		b.cornice(x, z1, x+12, z2, 11, st)
		mat, _, _ := strings.Cut(p.roof, "*")
		b.fill(x, 12, z1, x+12, 12, z2, p.trim)
		for k := int32(0); k < 4; k++ { // a steep low roof with a flat top
			rs, _, rf := family(mat)
			b.fill(x+k, 13+k, z1+k, x+12-k, 13+k, z2-k, rf)
			for i := x + k; i <= x+12-k; i++ {
				b.set(i, 13+k, z1+k, rs+"[facing=south]")
				b.set(i, 13+k, z2-k, rs+"[facing=north]")
			}
			for i := z1 + k; i <= z2-k; i++ {
				b.set(x+k, 13+k, i, rs+"[facing=east]")
				b.set(x+12-k, 13+k, i, rs+"[facing=west]")
			}
		}
		b.walls(x+4, 17, z1+4, x+8, 17, z2-4, "iron_bars")
		for _, i := range []int32{2, 6, 10} {
			b.sash(x+i, 3, z2, "south", 1, 2, p)
			b.sash(x+i, 8, z2, "south", 1, 2, p)
		}
		for _, z := range []int32{z1 + 3, z1 + 8} {
			if x == 0 {
				b.sash(0, 3, z, "west", 2, 2, p)
				b.sash(0, 8, z, "west", 2, 2, p)
			} else {
				b.sash(W, 3, z, "east", 2, 2, p)
				b.sash(W, 8, z, "east", 2, 2, p)
			}
		}
	}
	b.wing(12, z1-0, 28, z2+2, 1, 15, p)
	b.fill(13, 0, z1+1, 27, 1, z2+1, "polished_diorite")
	for x := int32(13); x < 28; x++ {
		for z := z1 + 1; z < z2+2; z++ {
			if (x+z)%2 == 0 {
				b.set(x, 1, z, "polished_deepslate")
			}
		}
	}
	b.fill(12, 16, z1, 28, 16, z2+2, p.trim)
	b.cornice(12, z1, 28, z2+2, 16, st)
	for _, x := range []int32{14, 19, 24} { // three arches to the street and three to the trains
		for _, z := range []int32{z1, z2 + 2} {
			b.fill(x-1+1, 2, z, x+2, 6, z, "air")
			b.set(x, 7, z, "glass")
			b.set(x+1, 7, z, "glass")
			b.set(x+2, 7, z, "glass")
			b.set(x+1, 8, z, "glass")
			b.fill(x, 5, z, x+2, 6, z, "glass")
			b.set(x, 4, z, st+"_stairs[facing=west,half=top]")
			b.set(x+2, 4, z, st+"_stairs[facing=east,half=top]")
			b.fill(x, 11, z, x+2, 13, z, p.glass)
		}
	}
	b.fill(13, 1, z2+2, 27, 1, z2+2, p.trim)
	b.fill(12, 0, z2+3, 28, 0, z2+5, "stone_bricks*3|andesite")
	b.fill(13, 1, z2+3, 27, 1, z2+3, st+"_stairs[facing=north]")
	// the clock tower rides on the hall
	b.wing(16, z2-4, 24, z2+2, 17, 30, p)
	b.fill(16, 17, z2-4, 24, 17, z2+2, p.trim)
	b.cornice(16, z2-4, 24, z2+2, 22, st)
	b.cornice(16, z2-4, 24, z2+2, 30, st)
	for _, z := range []int32{z2 - 4, z2 + 2} {
		b.disc3(20, 26, z, 3, "smooth_quartz")
		for a := 0; a < 12; a++ {
			q := float64(a) * math.Pi / 6
			if a%3 == 0 {
				b.set(20+int32(math.Round(3*math.Cos(q))), 26+int32(math.Round(3*math.Sin(q))), z, "polished_blackstone")
			}
		}
		b.fill(20, 26, z, 20, 28, z, "black_concrete")
		b.fill(20, 26, z, 21, 26, z, "black_concrete")
	}
	b.fill(17, 30, z2-3, 23, 30, z2+1, p.trim)
	b.fill(17, 18, z2-3, 23, 29, z2+1, p.trim)
	mat, _, _ := strings.Cut(p.roof, "*")
	b.fill(16, 31, z2-4, 24, 31, z2+2, p.trim)
	b.roof("hip", 16, z2-4, 24, z2+2, 32, mat, "", "x", 0)
	b.fill(17, 32, z2-3, 23, 33, z2+1, p.trim)
	b.set(20, 36, z2-1, p.accent)
	b.set(20, 37, z2-1, "lightning_rod[facing=up]")
	// the booking hall
	b.fill(16, 2, z1+6, 16, 5, z1+9, "")
	for z := z1 + 4; z <= z1+11; z++ { // ticket windows down one side
		b.set(26, 2, z, p.wood+"_planks")
		b.set(26, 5, z, p.wood+"_planks")
		if (z-z1)%2 == 1 {
			b.set(26, 3, z, p.wood+"_planks")
			b.set(26, 4, z, p.wood+"_planks")
		} else {
			b.set(26, 4, z, "iron_bars")
			b.set(25, 2, z, p.wood+"_slab[type=top]")
		}
	}
	b.fill(26, 6, z1+4, 27, 6, z1+11, p.wood+"_slab")
	b.fill(26, 2, z1+3, 27, 5, z1+3, p.wood+"_planks")
	b.fill(26, 2, z1+12, 27, 5, z1+12, p.wood+"_planks")
	b.set(27, 5, z1+7, "lantern[hanging=true]")
	b.set(27, 6, z1+7, p.wood+"_planks")
	b.door(28, 2, z1+7, "west", p.wood, 1)
	for _, z := range []int32{z1 + 5, z1 + 9} {
		b.fill(18, 2, z, 21, 2, z, p.wood+"_stairs[facing=south]")
		b.fill(18, 2, z+1, 21, 2, z+1, p.wood+"_stairs[facing=north]")
	}
	b.chandelier(20, 16, z1+7, 5, 3, "dark_oak")
	b.set(14, 2, z1+2, "decorated_pot[facing=south]")
	b.set(14, 2, z2, p.trim)
	b.set(14, 3, z2, "potted_azalea_bush")
	b.set(24, 2, z2, p.trim)
	b.set(24, 3, z2, "potted_azalea_bush")
	for _, q := range [][2]int32{{13, z1 + 1}, {23, z1 + 1}, {13, z2 + 1}, {27, z2 + 1}} {
		b.set(q[0], 2, q[1], p.trim)
		b.set(q[0], 3, q[1], "lantern[hanging=false]")
	}
	// a café in the west wing, with a waiting room above
	b.door(12, 2, z1+7, "east", p.wood, 1)
	b.kitchen(3, 2, z1+1, "north", 5, p.wood, false)
	for x := int32(2); x <= 8; x++ {
		b.set(x, 2, z1+4, p.wood+"_stairs[facing=north,half=top]")
	}
	b.set(3, 3, z1+4, "cake")
	b.set(5, 3, z1+4, "candle[candles=3,lit=true]")
	b.set(7, 3, z1+4, "cake")
	b.cafe(3, 2, z1+8, p.wood, p.wood, 3)
	b.cafe(8, 2, z1+8, p.wood, p.wood, 3)
	b.cafe(3, 2, z1+11, p.wood, p.wood, 2)
	b.hang(4, 6, z1+3, 0)
	b.hang(4, 6, z1+9, 0)
	b.hang(9, 6, z1+9, 0)
	b.stairwell(11, 2, z1+6, "north", p.wood, 1, 5, "")
	b.set(10, 7, z1+3, p.wood+"_fence")
	b.fill(10, 7, z1+3, 10, 7, z1+6, p.wood+"_fence")
	b.set(11, 7, z1+7, p.wood+"_fence")
	b.fill(1, 7, z1+8, 11, 10, z1+8, p.trim)
	b.door(6, 7, z1+8, "north", p.wood, 1)
	b.sofa(2, 7, z1+1, "north", 3, p.wood)
	b.shelves(6, 7, z1+1, "north", 2, 3, p.wood)
	b.rug(2, 7, z1+3, 7, z1+6, p.cloth, p.cloth2)
	b.cafe(4, 7, z1+5, p.wood, p.wood, 4)
	b.desk(2, 7, z1+9, "north", p.wood)
	b.desk(9, 7, z1+9, "north", p.wood)
	b.set(1, 7, z2-1, "chest[facing=east]")
	b.set(11, 7, z2-1, "chest[facing=west]")
	b.fill(4, 7, z2-1, 8, 7, z2-1, "bookshelf")
	b.set(6, 8, z2-1, "lantern[hanging=false]")
	b.hang(5, 11, z1+4, 0)
	b.hang(6, 11, z1+11, 0)
	// luggage and the ticket office to the east, the stationmaster's flat above
	b.fill(29, 2, z1+8, 39, 5, z1+8, p.trim)
	b.door(28, 2, z1+1, "west", p.wood, 1)
	b.door(33, 2, z1+8, "north", p.wood, 1)
	b.set(30, 2, z1+1, "chest[facing=south]")
	for _, q := range [][3]int32{{31, 2, 1}, {32, 2, 1}, {32, 3, 1}, {34, 2, 1}, {35, 2, 1}, {39, 2, 2}, {39, 2, 5}} {
		b.set(q[0], q[1], z1+q[2], "barrel[facing=up]")
	}
	b.set(33, 2, z1+1, "chest[facing=south]")
	b.set(31, 3, z1+1, "lantern[hanging=false]")
	b.desk(37, 2, z1+7, "south", p.wood)
	b.hang(33, 6, z1+4, 0)
	b.table(33, 2, z1+10, 36, z1+10, p.wood, p.wood, true)
	b.set(39, 2, z2-1, "bookshelf")
	b.set(38, 2, z2-1, "bookshelf")
	b.set(38, 3, z2-1, "candle[candles=3,lit=true]")
	b.set(29, 2, z2-1, "barrel[facing=up]")
	b.set(29, 3, z2-1, "potted_fern")
	b.hang(34, 6, z1+11, 0)
	b.stairwell(39, 2, z1+7, "north", p.wood, 1, 5, "")
	b.fill(39, 2, z1+1, 39, 2, z1+2, "air")
	b.set(39, 2, z1+5, p.wood+"_stairs[facing=north,half=top]")
	b.set(39, 3, z1+6, p.wood+"_stairs[facing=north]")
	b.fill(38, 7, z1+4, 38, 7, z1+7, p.wood+"_fence")
	b.set(39, 7, z1+8, p.wood+"_fence")
	b.fill(29, 7, z1+8, 38, 10, z1+8, p.trim)
	b.fill(39, 7, z1+8, 39, 10, z1+8, p.trim)
	b.door(33, 7, z1+8, "north", p.wood, 1)
	b.kitchen(29, 7, z1+1, "north", 4, p.wood, true)
	b.cafe(31, 7, z1+5, p.wood, p.wood, 4)
	b.double(29, 7, z2-1, "west", p.cloth, p.wood)
	b.wardrobe(36, 7, z1+9, "north", p.wood)
	b.set(39, 7, z2-1, "chest[facing=west]")
	b.rug(32, 7, z1+10, 36, z1+12, p.cloth, p.cloth2)
	b.hang(33, 11, z1+4, 0)
	b.hang(34, 11, z1+11, 0)
	// the forecourt
	b.path([][3]int32{{20, 0, z2 + 5}, {20, 0, z2 + 9}}, "stone_bricks*3|andesite", 7, false)
	for _, x := range []int32{10, 30} {
		b.at(x, 0, z2+5, 0, func() { lampPost(b, 0) })
	}
	for _, x := range []int32{2, 5, 8, 32, 35, 38} {
		b.set(x, 1, z2+2, "azalea_leaves*2|flowering_azalea_leaves")
		b.set(x+1, 1, z2+2, "azalea_leaves*2|flowering_azalea_leaves")
	}
}

func decoTower(b *bld, o Opt) {
	p := []struct{ pier, wall, spandrel, glass, metal, stair, floor, wood, cloth string }{
		{"smooth_sandstone", "smooth_quartz", "waxed_oxidized_cut_copper", "light_blue_stained_glass", "gold_block", "quartz", "birch_planks", "dark_oak", "red"},
		{"polished_deepslate", "deepslate_tiles", "waxed_cut_copper", "gray_stained_glass", "waxed_copper_block", "deepslate_tile", "spruce_planks", "spruce", "orange"},
		{"bricks", "bricks*6|granite", "chiseled_stone_bricks", "white_stained_glass", "waxed_oxidized_copper", "brick", "oak_planks", "oak", "green"},
	}[o.Style]
	floors := []int32{8, 14, 22}[o.Size]
	const C = 14
	half := func(f int32) int32 { // it steps in as it rises
		switch {
		case f < floors*2/5 || f == 0:
			return 13
		case f < floors*3/4:
			return 11
		}
		return 9
	}
	b.fill(-2, 0, -2, 30, 0, 31, "smooth_stone*3|polished_andesite")
	core := func(y, f int32) { // stairs climb one side then the other, inside a stone core
		b.walls(C-3, y, C-4, C+3, y+4, C+4, p.pier)
		b.fill(C-2, y, C-3, C+2, y+3, C+3, "air")
		b.fill(C-1, y, C-4, C+1, y+1, C-4, "air")
		b.door(C, y, C-4, "north", p.wood, 1)
		b.set(C-1, y, C-4, p.pier)
		b.set(C-1, y+1, C-4, p.pier)
		b.set(C+1, y, C-4, p.pier)
		b.set(C+1, y+1, C-4, p.pier)
		b.door(C, y, C+4, "south", p.wood, 1)
		b.set(C, y+3, C, "lantern[hanging=true]")
	}
	bed := func(x, z int32, wall string) { b.double(x, 0, z, wall, p.cloth, p.wood) }
	for f := int32(0); f < floors; f++ {
		y, h := 1+f*5, half(f)
		a, e := C-h, C+h
		b.fill(a, y-1, a, e, y-1, e, map[bool]string{true: "polished_diorite", false: p.floor}[f == 0])
		b.fill(a+1, y, a+1, e-1, y+3, e-1, "air")
		b.fill(a, y+4, a, e, y+4, e, p.wall)
		for i := int32(0); i <= 2*h; i++ { // piers stand proud, with windows and a metal panel between them
			for _, q := range [][3]int32{{a + i, a, 0}, {a + i, e, 1}, {a, a + i, 2}, {e, a + i, 3}} {
				pier := (i-h)%4 == 2 || (i-h)%4 == -2 || i == 0 || i == 2*h
				for k := int32(0); k < 5; k++ {
					m := p.glass
					switch {
					case pier:
						m = p.pier
					case k == 4:
						m = p.spandrel
					case k == 0:
						m = p.wall
					}
					b.set(q[0], y+k, q[1], m)
					if pier {
						d := [][2]int32{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}[q[2]]
						b.set(q[0]+d[0], y+k, q[1]+d[1], p.pier)
					}
				}
			}
		}
		if f > 0 && half(f) != half(f-1) { // a terrace on each step
			g := half(f - 1)
			b.walls(C-g, y-1, C-g, C+g, y, C+g, p.pier)
			b.walls(C-g+1, y, C-g+1, C+g-1, y, C+g-1, "azalea_leaves*2|flowering_azalea_leaves|moss_block")
			b.fill(C-h, y-1, C-h, C+h, y-1, C+h, p.floor)
		}
		core(y, f)
	}
	// every floor has something going on
	for f := int32(0); f < floors; f++ {
		y, h := 1+f*5, half(f)
		b.at(0, y, 0, 0, func() {
			a, e := C-h+1, C+h-1
			lamp := func(x, z int32) { b.set(x, 3, z, "lantern[hanging=true]") }
			for _, q := range [][2]int32{{a + 3, a + 3}, {e - 3, a + 3}, {a + 3, e - 3}, {e - 3, e - 3}, {C, a + 2}, {C, e - 2}, {a + 2, C}, {e - 2, C}} {
				lamp(q[0], q[1])
			}
			switch {
			case f == 0: // the lobby
				b.rug(C-2, 0, C+6, C+2, e-1, p.cloth, "yellow")
				for x := int32(C + 5); x <= e-2; x++ {
					b.set(x, 0, C+7, p.wood+"_stairs[facing=south,half=top]")
				}
				b.set(C+6, 1, C+7, "lantern[hanging=false]")
				b.set(C+8, 1, C+7, "potted_blue_orchid")
				b.set(C+7, 0, C+5, p.wood+"_stairs[facing=north]")
				b.sofa(a+3, 0, e, "south", 3, p.wood)
				b.sofa(a, 0, e-3, "west", 3, p.wood)
				b.set(a+2, 0, e-3, p.wood+"_slab[type=top]")
				b.set(a+2, 1, e-3, "candle[candles=3,lit=true]")
				b.cafe(a+3, 0, a+3, p.wood, p.wood, 4)
				b.cafe(e-3, 0, a+3, p.wood, p.wood, 4)
				b.cafe(a+3, 0, a+8, p.wood, p.wood, 4)
				b.cafe(e-3, 0, a+8, p.wood, p.wood, 4)
				for _, q := range [][2]int32{{a, a}, {e, a}, {a, e}, {e, e}} {
					b.set(q[0], 0, q[1], "terracotta")
					b.set(q[0], 1, q[1], "flowering_azalea_leaves")
				}
			case f == 1: // a restaurant with its kitchen
				b.kitchen(a+1, 0, a, "north", 8, p.wood, false)
				b.kitchen(a+11, 0, a, "north", 8, p.wood, false)
				b.fill(a, 0, a+4, e, 2, a+4, p.wood+"_planks")
				b.fill(a, 1, a+4, e, 1, a+4, "glass")
				b.fill(C-1, 0, a+4, C+1, 1, a+4, "air")
				for _, x := range []int32{a + 3, e - 4} {
					for _, z := range []int32{a + 8, a + 13, a + 18} {
						b.table(x, 0, z, x+1, z, p.wood, p.wood, true)
					}
				}
				b.table(C-3, 0, e-2, C+3, e-2, p.wood, p.wood, true)
			case f == floors-1: // the penthouse
				b.double(a, 0, a+4, "west", p.cloth, p.wood)
				b.wardrobe(a+1, 0, a, "north", p.wood)
				b.shelves(C-2, 0, a, "north", 5, 3, p.wood)
				b.kitchen(e-5, 0, a, "north", 5, p.wood, false)
				b.table(e-2, 0, a+4, e-1, a+5, p.wood, p.wood, true)
				b.sofa(C+2, 0, e, "south", 5, p.wood)
				b.rug(a+1, 0, e-3, a+4, e-1, p.cloth, "white")
				b.desk(a, 0, e, "west", p.wood)
				b.set(e, 0, e, "jukebox")
				b.set(e, 0, e-1, "decorated_pot[facing=west]")
				b.set(e, 0, e-2, "terracotta")
				b.set(e, 1, e-2, "flowering_azalea_leaves")
			case f%2 == 0 && f < floors/2 || f == 2: // offices
				for _, z := range []int32{a + 1, e - 2} {
					for x := a + 1; x <= e-3; x += 5 {
						if abs(x+1-C) < 2 && false {
							continue
						}
						b.fill(x, 0, z, x+2, 0, z, p.wood+"_slab[type=top]")
						b.set(x, 1, z, "candle[candles=2,lit=true]")
						b.set(x+2, 1, z, "decorated_pot[facing=south]")
						b.set(x+1, 0, z+1, p.wood+"_stairs[facing=south]")
					}
				}
				for z := int32(C - 4); z <= C+4; z += 4 {
					b.shelves(a, 0, z+1, "west", 2, 2, p.wood)
					b.shelves(e, 0, z, "east", 2, 2, p.wood)
				}
				b.table(a+3, 0, C-1, a+4, C+2, p.wood, p.wood, false)
				b.set(a+3, 1, C, "lantern[hanging=false]")
				b.table(e-4, 0, C-1, e-3, C+2, p.wood, p.wood, false)
				b.set(e-3, 1, C, "lantern[hanging=false]")
			default: // four flats, one in each corner
				b.fill(a, 0, C, C-4, 3, C, p.wall)
				b.fill(C+4, 0, C, e, 3, C, p.wall)
				b.fill(C, 0, a, C, 3, a+0, p.wall)
				b.fill(C, 0, a, C, 3, C-7, p.wall)
				b.fill(C, 0, C+7, C, 3, e, p.wall)
				b.fill(C-4, 0, C-7, C-4, 3, C-1, p.wall) // a shared landing by each door
				b.fill(C+4, 0, C-7, C+4, 3, C-1, p.wall)
				b.fill(C-4, 0, C+1, C-4, 3, C+7, p.wall)
				b.fill(C+4, 0, C+1, C+4, 3, C+7, p.wall)
				b.fill(C-4, 0, C-7, C+4, 3, C-7, p.wall)
				b.fill(C-4, 0, C+7, C+4, 3, C+7, p.wall)
				for _, z := range []int32{C - 5, C + 5} {
					b.door(C-4, 0, z, "east", p.wood, 1)
					b.door(C+4, 0, z, "west", p.wood, 1)
					lamp(C-2, z)
					lamp(C+2, z)
				}
				for _, q := range [][2]int32{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					zw, z := "north", a
					if q[1] == 1 {
						zw, z = "south", e
					}
					// the bed against the window wall, the kitchen by the party wall
					bx := a + 1
					if q[1] == 1 {
						bx = a + 4
					}
					if q[0] == 1 {
						bx = e - 4
						if q[1] == 1 {
							bx = e - 1
						}
					}
					bed(bx, z, zw)
					kx, kw := int32(C-1), "east"
					if q[0] == 1 {
						kx, kw = C+1, "west"
					}
					kz := a
					if q[1] == 1 {
						kz = e - 2
					}
					if q[0] == 1 {
						kz += 2
					}
					if h > 9 {
						b.kitchen(kx, 0, kz, kw, 3, p.wood, false)
					}
					sx := a
					if q[0] == 1 {
						sx = e
					}
					sz := int32(C - 2)
					if q[1] == 1 {
						sz = C + 2
					}
					b.set(sx, 0, sz, "bookshelf")
					b.set(sx, 1, sz, "lantern[hanging=false]")
					cx := a + 3
					if q[0] == 1 {
						cx = e - 3
					}
					cz := int32(C - 3)
					if q[1] == 1 {
						cz = C + 3
					}
					if h > 9 {
						b.cafe(cx, 0, cz, p.wood, p.wood, 2)
					}
				}
			}
		})
		y0 := y
		if f+1 < floors {
			b.at(0, 0, 0, 0, func() {})
		}
		_ = y0
	}
	for f := int32(0); f < floors; f++ { // the stairs, last of all, so nothing stands in their way
		y := 1 + f*5
		if f%2 == 0 {
			b.stairwell(C-2, y, C+2, "north", p.wood, 1, 5, "")
		} else {
			b.stairwell(C+2, y, C-2, "south", p.wood, 1, 5, "")
		}
	}
	// street doors under a canopy
	b.fill(C-2, 1, C+13, C+2, 4, C+14, p.pier)
	b.fill(C-1, 1, C+13, C+1, 3, C+14, "air")
	b.fill(C-1, 3, C+13, C+1, 3, C+13, p.glass)
	b.door(C-1, 1, C+13, "south", p.wood, 2)
	b.door(C+1, 1, C+13, "south", p.wood, 1)
	b.fill(C-4, 5, C+14, C+4, 5, C+17, p.metal)
	b.fill(C-3, 5, C+15, C+3, 5, C+16, p.spandrel)
	for _, x := range []int32{C - 4, C + 4} {
		b.post(x, C+17, 1, 4, p.pier)
	}
	b.hang(C, 5, C+16, 0)
	b.fill(C-1, 0, C+14, C+1, 0, C+17, p.cloth+"_concrete")
	// a roof garden with a pool, then the crown
	y := 1 + floors*5
	h := half(floors - 1)
	b.walls(C-h, y, C-h, C+h, y, C+h, p.pier)
	b.fill(C-h+1, y-1, C-h+1, C+h-1, y-1, C+h-1, p.floor)
	if (floors-1)%2 == 0 { // reopen the top of the last flight
		b.fill(C-2, y-1, C-1, C-2, y-1, C+1, "air")
		b.stairwell(C-2, y-5, C+2, "north", p.wood, 1, 5, "")
	} else {
		b.fill(C+2, y-1, C-1, C+2, y-1, C+1, "air")
		b.stairwell(C+2, y-5, C-2, "south", p.wood, 1, 5, "")
	}
	b.walls(C-3, y, C-4, C+3, y+3, C+4, p.pier)
	b.door(C, y, C-4, "north", p.wood, 1)
	b.door(C, y, C+4, "south", p.wood, 1)
	b.fill(C-3, y+4, C-4, C+3, y+4, C+4, p.wall)
	b.set(C, y+3, C, "lantern[hanging=true]")
	b.fill(C-h+2, y-1, C+5+1, C-2, y-1, C+h-1, "smooth_quartz")
	b.fill(C-h+3, y-1, C+h-2, C-3, y-1, C+h-2, "water")
	b.fill(C+2, y, C+h-1, C+4, y, C+h-1, p.wood+"_stairs[facing=south]")
	for _, q := range [][2]int32{{C - h + 1, C - h + 1}, {C + h - 1, C - h + 1}, {C + h - 1, C + h - 1}, {C - h + 1, C}, {C + h - 1, C}} {
		b.set(q[0], y, q[1], "terracotta")
		b.set(q[0], y+1, q[1], "flowering_azalea_leaves*2|azalea_leaves|cherry_leaves")
	}
	for _, q := range [][2]int32{{C - 5, C - h + 1}, {C + 5, C - h + 1}, {C + h - 1, C + 4}, {C - h + 1, C - 5}} {
		b.set(q[0], y, q[1], p.pier)
		b.set(q[0], y+1, q[1], "lantern[hanging=false]")
	}
	for k, r := range []int32{5, 4, 3, 2, 1} { // sunburst crown
		q := y + 5 + int32(k)*3
		b.fill(C-r, q, C-r, C+r, q+2, C+r, p.wall)
		b.box(C-r, q, C-r, C+r, q+2, C+r, p.metal, "corners")
		b.walls(C-r, q+2, C-r, C+r, q+2, C+r, p.metal)
		for _, d := range [][2]int32{{0, -r}, {0, r}, {-r, 0}, {r, 0}} {
			b.fill(C+d[0], q, C+d[1], C+d[0], q+1, C+d[1], "sea_lantern")
		}
	}
	b.fill(C-5, y+4, C-5, C+5, y+4, C+5, p.metal)
	b.post(C, C, y+20, y+28, "waxed_cut_copper")
	for k := int32(29); k < 33; k++ {
		b.set(C, y+k, C, "lightning_rod[facing=up]")
	}
	for _, x := range []int32{0, 28} {
		b.at(x, 0, 30, 0, func() { lampPost(b, 0) })
	}
}

func marbleTemple(b *bld, o Opt) {
	p := []struct{ stone, pillar, stair, roof, accent, floor, cloth string }{
		{"smooth_quartz", "quartz_pillar", "quartz", "terracotta*4|orange_terracotta", "gold_block", "polished_diorite", "blue"},
		{"smooth_sandstone", "stripped_birch_log", "smooth_sandstone", "waxed_weathered_cut_copper*3|waxed_oxidized_cut_copper*2", "waxed_copper_block", "cut_sandstone", "red"},
		{"polished_blackstone", "polished_basalt", "polished_blackstone", "purpur_block*3|purple_terracotta", "gold_block", "polished_deepslate", "purple"},
	}[o.Style]
	const W, D = 32, 52
	st := p.stair
	for k := int32(0); k < 3; k++ { // three great steps, with smaller ones in front of the door
		b.fill(k*2, k+0, k*2, W-k*2, k+1, D-k*2, p.stone)
	}
	for k := int32(0); k < 3; k++ {
		b.fill(12, 1+k, D+1-k*2, 20, 1+k, D+1-k*2, st+"_stairs[facing=north]")
	}
	// columns all round
	col := func(x, z, y1, y2 int32) {
		b.fill(x-1, y1, z-1, x+1, y1, z+1, st+"_slab")
		b.set(x, y1, z, p.stone)
		b.post(x, z, y1+1, y2-1, p.pillar)
		b.set(x, y2, z, p.stone)
		for d, q := range dirXZ {
			b.set(x+q[0], y2, z+q[1], st+"_stairs[facing="+opposite[d]+",half=top]")
		}
	}
	for x := int32(6); x <= W-6; x += 4 {
		col(x, 6, 4, 14)
		col(x, D-6, 4, 14)
	}
	for z := int32(10); z <= D-10; z += 4 {
		col(6, z, 4, 14)
		col(W-6, z, 4, 14)
	}
	// the beams, a painted frieze and a low tiled roof
	b.walls(5, 15, 5, W-5, 15, D-5, p.stone)
	b.walls(6, 15, 6, W-6, 15, D-6, p.stone)
	b.walls(7, 15, 7, W-7, 15, D-7, p.stone)
	b.walls(5, 16, 5, W-5, 16, D-5, p.cloth+"_terracotta")
	for i := int32(5); i <= D-5; i += 3 {
		b.set(5, 16, i, p.accent)
		b.set(W-5, 16, i, p.accent)
		if i <= W-5 {
			b.set(i, 16, 5, p.accent)
			b.set(i, 16, D-5, p.accent)
		}
	}
	b.fill(6, 16, 6, W-6, 16, D-6, p.stone)
	b.cornice(5, 5, W-5, D-5, 17, st)
	b.fill(5, 17, 5, W-5, 17, D-5, p.stone)
	for k := int32(0); k <= 12; k++ { // half a block up for each one in
		y := 18 + k/2
		half := k%2 == 0
		for z := int32(4); z <= D-4; z++ {
			for _, x := range []int32{4 + k, W - 4 - k} {
				m := b.shingle(p.roof, x, y, z)
				b.set(x, y, z, m)
				if half {
					b.set(x, y, z, func() string { _, sl, _ := family(m); return sl }())
					if _, sl, _ := family(m); strings.HasPrefix(sl, "oak") { // clay has no slab of its own
						b.set(x, y, z, "brick_slab")
					}
				}
				if y > 18 {
					b.fill(x, 18, z, x, y-1, z, p.stone)
				}
			}
		}
	}
	for z := int32(4); z <= D-4; z++ {
		b.set(W/2, 24, z, p.accent)
	}
	for _, z := range []int32{5, D - 5} { // figures in the gables
		for x := int32(8); x <= W-8; x++ {
			if h := (12 - abs(x-W/2)) / 2; h > 1 {
				b.fill(x, 18, z, x, 17+h, z, p.cloth+"_terracotta")
			}
		}
		for i, x := range []int32{W/2 - 5, W/2 - 2, W / 2, W/2 + 2, W/2 + 5} {
			b.fill(x, 18, z, x, 18+[]int32{0, 2, 3, 2, 0}[i], z, p.stone)
		}
		b.set(W/2, 22, z, p.accent)
	}
	// the inner hall
	const x1, x2, z1, z2 = 9, W - 9, 9, D - 10
	b.fill(x1, 4, z1, x2, 14, z2, "air")
	b.walls(x1, 4, z1, x2, 15, z2, p.stone)
	b.fill(6, 3, 6, W-6, 3, D-6, p.floor)
	for x := int32(6); x <= W-6; x++ {
		for z := int32(6); z <= D-6; z++ {
			if (x+z)%4 == 0 {
				b.set(x, 3, z, p.stone)
			}
		}
	}
	b.walls(x1, 13, z1, x2, 13, z2, p.cloth+"_terracotta")
	b.fill(14, 4, z2, 18, 11, z2, p.stone)
	b.fill(15, 4, z2, 17, 10, z2, "air")
	b.fill(14, 11, z2, 18, 11, z2, p.accent)
	for _, x := range []int32{12, W - 12} { // two storeys of columns inside
		for z := int32(z1 + 13); z <= z2-3; z += 4 {
			col(x, z, 4, 9)
			b.post(x, z, 10, 14, p.pillar)
		}
		b.fill(x, 9, z1+13, x, 9, z2-3, p.stone)
	}
	for z := int32(z1 + 9); z <= z2-3; z += 4 {
		b.beam(x1+1, 14, z, x2-1, z, "stripped_dark_oak_log")
		for _, x := range []int32{10, W - 10} {
			b.set(x, 7, z+2, "polished_blackstone_stairs[facing="+map[bool]string{true: "west", false: "east"}[x == 10]+",half=top]") // up out of the way
			b.set(x, 8, z+2, "lantern[hanging=false]")
		}
	}
	// a goddess in white and gold, over a long pool
	g := int32(z1 + 5)
	b.fill(12, 4, g-2, 20, 5, g+3, p.stone)
	b.walls(12, 5, g-2, 20, 5, g+3, p.accent)
	b.fill(14, 6, g-1, 18, 8, g+1, p.stone) // robes
	b.fill(14, 6, g+1, 18, 6, g+2, p.stone)
	b.fill(15, 9, g-1, 17, 12, g, p.stone)
	b.fill(14, 11, g-1, 18, 11, g, p.stone)
	b.fill(14, 8, g+1, 14, 10, g+1, p.stone)
	b.fill(18, 8, g+1, 18, 11, g+1, p.stone)
	b.fill(15, 10, g+1, 17, 10, g+1, p.accent)
	b.fill(16, 13, g-1, 16, 13, g, p.stone)
	b.fill(15, 13, g, 17, 13, g, p.stone)
	b.set(16, 14, g, p.accent)
	b.set(15, 14, g, p.accent)
	b.set(17, 14, g, p.accent)
	b.set(16, 15, g, "sea_lantern")
	b.hang(14, 16, g+1, 0)
	b.hang(18, 16, g+1, 0)
	b.post(19, g+2, 6, 12, p.accent) // her spear
	b.set(19, 13, g+2, "lightning_rod[facing=up]")
	b.fill(13, 6, g+2, 13, 8, g+2, p.accent)
	b.fill(12, 7, g+2, 14, 7, g+2, p.accent)
	for z := g + 6; z <= g+17; z++ {
		b.fill(14, 3, z, 18, 3, z, p.stone)
		if z > g+6 && z < g+17 {
			b.fill(15, 3, z, 17, 3, z, "water")
			b.fill(15, 2, z, 17, 2, z, "prismarine_bricks*3|dark_prismarine")
			if z%4 == 0 {
				b.set(16, 2, z, "sea_lantern")
			}
		}
	}
	for _, q := range [][2]int32{{13, g + 4}, {19, g + 4}} { // offerings
		b.set(q[0], 4, q[1], "decorated_pot[facing=south]")
	}
	b.fill(14, 4, g+4, 18, 4, g+4, st+"_stairs[facing=north]")
	b.set(15, 6, g+3, "candle[candles=4,lit=true]")
	b.set(17, 6, g+3, "candle[candles=4,lit=true]")
	// the treasury behind the statue
	b.fill(x1, 4, g-3, x2, 14, g-3, p.stone)
	b.fill(x1+1, 4, z1+1, x2-1, 9, g-4, "air")
	b.door(10, 4, g-3, "south", "dark_oak", 1)
	b.fill(11, 4, z1+1, 13, 4, z1+1, "chest[facing=south]")
	b.set(15, 4, z1+1, "gold_block")
	b.set(16, 4, z1+1, "gold_block")
	b.set(16, 5, z1+1, "gold_block")
	b.set(17, 4, z1+1, "lapis_block")
	b.set(19, 4, z1+1, "barrel[facing=up]")
	b.set(20, 4, z1+1, "barrel[facing=up]")
	b.set(21, 4, z1+1, "emerald_block")
	b.set(20, 5, z1+1, "lantern[hanging=false]")
	b.set(12, 5, z1+1, "lantern[hanging=false]")
	// fires by the steps, and olive trees
	for _, x := range []int32{9, W - 9} {
		b.fill(x-1, 0, D+1, x+1, 1, D+3, p.stone)
		b.set(x, 2, D+2, "campfire[lit=true]")
	}
	b.path([][3]int32{{16, 0, D + 1}, {16, 0, D + 7}}, "smooth_stone*3|polished_andesite|gravel", 7, false)
	for i, z := range []int32{D + 5, D + 5} {
		b.tree("azalea", []int32{6, W - 6}[i], 0, z, 0)
	}
	for _, x := range []int32{7, W - 7} {
		for z := int32(8); z < D-6; z += 8 {
			b.set(x, 14, z+2, "lantern[hanging=true]")
		}
	}
	for x := int32(8); x < W-6; x += 8 {
		b.set(x+2, 14, 7, "lantern[hanging=true]")
		b.set(x+2, 14, D-7, "lantern[hanging=true]")
	}
}
