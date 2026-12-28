package main

import "math"

var treeStyles = []style{
	{name: "Jungle", base: "jungle_wood", wall: "stripped_jungle_wood*3|jungle_planks*2", upper: "stripped_jungle_wood*3|jungle_planks*2", frame: "jungle_log", roof: "dark_oak*5|spruce", trim: "spruce", floor: "spruce_planks", wood: "spruce", glass: "glass_pane", cloth: "green", cloth2: "yellow", stone: "stone_bricks*4|mossy_stone_bricks*2|cobblestone", stoneStair: "stone_brick", leaf: "jungle", inner: "birch_planks"},
	{name: "Oak", base: "oak_wood", wall: "oak_planks*4|stripped_oak_wood", upper: "oak_planks*4|stripped_oak_wood", frame: "stripped_dark_oak_log", roof: "spruce*5|dark_oak", trim: "dark_oak", floor: "spruce_planks", wood: "dark_oak", glass: "glass_pane", cloth: "red", cloth2: "white", stone: "cobblestone*3|andesite*2|mossy_cobblestone", stoneStair: "cobblestone", leaf: "oak", inner: "birch_planks"},
	{name: "Dark oak", base: "dark_oak_wood", wall: "birch_planks*4|stripped_birch_wood", upper: "birch_planks*4|stripped_birch_wood", frame: "dark_oak_log", roof: "warped*5|dark_prismarine", trim: "dark_oak", floor: "dark_oak_planks", wood: "dark_oak", glass: "glass_pane", cloth: "cyan", cloth2: "white", stone: "deepslate_bricks*4|cobbled_deepslate", stoneStair: "deepslate_brick", leaf: "dark_oak", inner: "birch_planks"},
}

// greatTreehouse has its rooms beside the trunk rather than round it, so there's space to walk everywhere: at least two
// blocks between anything, and three to five on the decks.
func greatTreehouse(b *bld, o Opt) {
	s := treeStyles[o.Style]
	b.calm = true
	log := s.leaf + "_log"
	bark := s.leaf + "_wood"
	leaves := map[string]string{"jungle": "jungle_leaves*5|oak_leaves", "oak": "oak_leaves*6|azalea_leaves", "dark_oak": "dark_oak_leaves*5|oak_leaves"}[s.leaf]
	rail := s.wood + "_fence"
	H := []int32{9, 12, 14}[o.Size]
	F := H + 1
	trunk := func(cx, cz, r float64, top int32) {
		for y := int32(-1); y <= top; y++ {
			q := r - .5*float64(max(0, y))/float64(top)
			if y < 5 {
				q += 1.5 * math.Pow(1-float64(max(0, y))/5, 2)
			}
			b.disc(cx, float64(y), cz, q, q, 0, log)
		}
		ring(7, func(i int, c, n float64) { // roots
			l := r + 2.4 + 1.4*b.rnd(int32(i), 71, int32(cx))
			b.limb(cx+c*(r+.4), 1, cz+n*(r+.4), cx+c*l, 0, cz+n*l, bark)
		})
	}
	bough := func(x1, y1, z1, x2, y2, z2, r, ry float64) {
		b.limb(x1, y1, z1, x2, y2, z2, bark)
		b.puff(x2, y2+1, z2, r, ry, leaves)
	}
	fence := func(x1, z1, x2, z2, y int32) { // a rail with a stout post every so often
		for x := x1; x <= x2; x++ {
			for z := z1; z <= z2; z++ {
				b.set(x, y, z, rail)
			}
		}
	}
	post := func(x, z, y int32, lamp bool) {
		b.set(x, y, z, "stripped_"+log)
		if lamp {
			b.set(x, y+1, z, "lantern[hanging=false]")
		} else {
			b.set(x, y+1, z, s.wood+"_slab")
		}
	}
	const tx, tz = 22, 13
	trunk(tx, tz, 2.5, H+15)
	// stilts and braces
	for _, q := range [][2]int32{{38, 8}, {38, 18}, {38, 24}, {27, 8}} {
		b.post(q[0], q[1], 0, H-1, log)
	}
	for _, q := range [][6]float64{{24, 0, 15, 30, 0, 22}, {21, 0, 15, 18, 0, 22}, {24, 0, 13, 31, 0, 13}, {38, 0, 18, 33, 0, 18}, {38, 0, 8, 33, 0, 8}, {38, 0, 12, 38, 0, 9}} {
		b.limb(q[0], float64(H-6), q[2], q[3], float64(H-1), q[5], bark)
	}
	for _, z := range []int32{8, 18, 24} {
		b.beam(18+9*b2(z == 8), H-1, z, 38, z, log)
	}
	for _, x := range []int32{18, 26, 38} {
		b.beam(x, H-1, 18-10*b2(x > 18), x, 24, log)
	}
	// the deck, five blocks deep in front of the cabin
	b.fill(18, H, 16, 38, H, 24, s.floor)
	fence(18, 24, 38, 24, F)
	fence(38, 19, 38, 24, F)
	fence(18, 16, 18, 24, F)
	for _, x := range []int32{19, 20, 24, 25} {
		b.set(x, F, 16, rail)
	}
	for _, q := range [][2]int32{{18, 24}, {24, 24}, {30, 24}, {33, 24}, {38, 24}, {18, 16}} {
		post(q[0], q[1], F, true)
	}
	// up from the ground: two flights, two blocks wide, with a landing where they turn
	n1 := H / 2
	n2 := H - n1
	a := 29 - n2 // where the landing meets the stairs
	flight := func(x, y, z int32, west bool, n int32) {
		f, d := "east", int32(1)
		if west {
			f, d = "west", -1
		}
		for i := int32(0); i < n; i++ {
			X, Y := x+d*i, y+i
			for k := int32(0); k < 2; k++ {
				b.set(X, Y, z+k, s.trim+"_stairs[facing="+f+"]")
				if i > 0 {
					b.set(X, Y-1, z+k, s.trim+"_stairs[facing="+opposite[f]+",half=top]")
				}
			}
			for _, k := range []int32{-1, 2} {
				b.set(X, Y, z+k, s.wood+"_planks")
				b.set(X, Y+1, z+k, rail)
			}
		}
	}
	flight(a+n1, 1, 29, true, n1)
	b.fill(a-4, n1, 25, a, n1, 31, s.floor)
	flight(a+1, n1+1, 26, false, n2)
	b.fill(30, H, 25, 33, H, 28, s.floor)
	fence(a-4, 25, a, 25, n1+1)
	fence(a-4, 31, a, 31, n1+1)
	fence(a-4, 25, a-4, 31, n1+1)
	post(a-4, 25, n1+1, true)
	post(a-4, 31, n1+1, true)
	fence(30, 28, 33, 28, F)
	fence(33, 25, 33, 28, F)
	b.set(30, F, 25, rail)
	post(33, 28, F, true)
	b.fill(31, F, 24, 32, F, 24, "air") // the gap in the rail
	for _, q := range [][3]int32{{a - 4, 25, n1}, {a - 4, 31, n1}, {33, 28, H}, {30, 28, H}} {
		b.post(q[0], q[1], 0, q[2]-1, log)
	}
	b.fill(a, n1+1, 28, a, n1+1, 28, rail)
	// the cabin
	b.shell(26, 8, 38, 18, F, 4, s, s.wall, 4)
	b.beam(26, H, 8, 38, 8, s.frame)
	b.beam(26, H, 18, 38, 18, s.frame)
	b.beam(38, H, 8, 38, 18, s.frame)
	peak := b.pitched(26, 8, 38, 18, F+4, "x", s.roof, s.trim, s.upper, 1, 1)
	b.door(31, F, 18, "south", s.wood, 2)
	b.set(30, F+2, 19, "lantern[hanging=true]")
	b.set(30, F+3, 19, s.trim+"_slab[type=top]")
	b.set(33, F+2, 19, "lantern[hanging=true]")
	b.set(33, F+3, 19, s.trim+"_slab[type=top]")
	b.opening(28, F+1, 18, "south", 2, 2, s, true)
	b.opening(35, F+1, 18, "south", 2, 2, s, true)
	b.opening(28, F+1, 8, "north", 4, 2, s, false)
	b.opening(34, F+1, 8, "north", 3, 2, s, false)
	b.opening(38, F+1, 10, "east", 1, 2, s, false)
	b.opening(38, F+1, 16, "east", 1, 2, s, false)
	b.fill(38, F+5, 12, 38, F+6, 14, s.glass)
	b.fill(38, F, 12, 38, F+9, 14, s.stone)
	b.hearth(37, F, 12, "east", 3, F+3, s.stone, s.stoneStair)
	b.fill(37, F+4, 13, 37, F+9, 13, s.stone)
	b.chimney(38, 12, F+9, F+13, 1, 3, s.stone, s.stoneStair)
	b.rug(33, F, 11, 35, 15, s.cloth, s.cloth2)
	b.sofa(34, F, 9, "north", 3, s.wood)
	b.sofa(36, F, 17, "south", 3, s.wood)
	b.set(37, F, 9, "barrel[facing=up]")
	b.set(37, F+1, 9, "potted_fern")
	b.set(37, F, 17, "barrel[facing=up]")
	b.set(37, F+1, 17, "candle[candles=3,lit=true]")
	b.kitchen(27, F, 9, "north", 5, s.wood, false)
	b.table(28, F, 13, 29, 13, s.wood, s.wood, true)
	b.shelves(27, F, 17, "west", 3, 3, s.wood)
	b.set(27, F, 11, "decorated_pot[facing=east]")
	b.set(28, F, 17, s.wood+"_stairs[facing=south]")
	b.set(29, F, 17, s.wood+"_stairs[facing=south]")
	for _, x := range []int32{29, 35} { // rafters
		b.beam(x, F+4, 9, x, 17, s.frame)
		b.hang(x, F+4, 11, 0)
		b.hang(x, F+4, 15, 0)
	}
	_ = peak
	b.beam(32, F+4, 9, 32, 17, s.frame)
	b.chandelier(32, F+4, 13, 0, 1, s.wood)
	// the porch: a bench under the window and a table in the corner, both clear of the way through
	b.set(27, F, 19, s.wood+"_stairs[facing=north]")
	b.set(28, F, 19, s.wood+"_stairs[facing=north]")
	b.set(29, F, 19, "barrel[facing=up]")
	b.set(29, F+1, 19, "potted_red_tulip")
	b.windowBox(35, F-1, 18, "south", 2, s.wood)
	if o.Size > 0 {
		treehouseHut(b, s, log, bark, rail, H, fence, post)
	} else {
		b.set(19, F, 18, s.wood+"_stairs[facing=west]")
		b.set(19, F, 19, s.wood+"_stairs[facing=west]")
		b.set(19, F, 20, "barrel[facing=up]")
		b.set(19, F+1, 20, "potted_oxeye_daisy")
	}
	if o.Size > 1 {
		b.fill(38, F, 20, 38, F, 22, "air")
		trunk(54, 21, 2.2, H+7)
		treehouseLookout(b, s, log, bark, leaves, rail, H, bough)
	}
	// the crown
	t := float64(H)
	bough(22, t+10, 13, 12, t+17, 9, 5.4, 2.9)
	bough(22, t+11, 13, 32, t+17, 8, 5.6, 2.8)
	bough(22, t+11, 13, 21, t+16, 3, 5.2, 2.7)
	bough(22, t+12, 13, 14, t+17, 19, 5.2, 2.8)
	bough(22, t+12, 13, 30, t+18, 19, 5.4, 2.9)
	bough(22, t+13, 13, 22, t+19, 14, 7, 3.4)
	bough(22, t+13, 13, 23, t+17, 23, 4.8, 2.5)
	bough(21, t-3, 11, 16, t, 5, 3.4, 1.9)
	b.fill(18, F, 17, 37, F+3, 23, "") // nothing hanging in the way
	for _, y := range []int32{F, F + 1, F + 2, F + 3} {
		for x := int32(18); x <= 38; x++ {
			for z := int32(16); z <= 24; z++ {
				if n := b.nameAt(x, y, z); n == "jungle_leaves" || n == "oak_leaves" || n == "azalea_leaves" || n == "dark_oak_leaves" {
					b.set(x, y, z, "air")
				}
			}
		}
	}
	// the ground
	b.path([][3]int32{{a + n1 + 1, 0, 30}, {a + n1 + 4, 0, 33}}, "dirt_path*4|gravel|coarse_dirt", 3, true)
	for i := int32(0); i < 46; i++ {
		x, z := int32(12+b.rnd(i, 81, 1)*24), int32(3+b.rnd(i, 82, 1)*20)
		if b.empty(x, 1, z) && b.empty(x, 0, z) {
			b.set(x, 0, z, "grass_block*3|podzol|moss_block")
			b.set(x, 1, z, pick(b.rnd(i, 83, 1), "fern", "fern", "short_grass", "short_grass", "azalea", "large_fern[half=lower]", "red_tulip"))
			if b.nameAt(x, 1, z) == "large_fern" {
				b.set(x, 2, z, "large_fern[half=upper]")
			}
		}
	}
}

// treehouseHut is the bedroom, four steps up from the main deck on the other side of the trunk.
func treehouseHut(b *bld, s style, log, bark, rail string, H int32, fence func(x1, z1, x2, z2, y int32), post func(x, z, y int32, lamp bool)) {
	h, f := H+4, H+5
	b.fill(3, h, 8, 17, h, 22, s.floor)
	for _, q := range [][2]int32{{3, 8}, {3, 18}, {3, 22}, {13, 8}, {17, 22}} {
		b.post(q[0], q[1], 0, h-1, log)
	}
	for _, z := range []int32{8, 18, 22} {
		b.beam(3, h-1, z, 17, z, log)
	}
	for _, x := range []int32{3, 13, 17} {
		b.beam(x, h-1, 8, x, 22, log)
	}
	for _, q := range [][6]float64{{3, 0, 18, 8, 0, 18}, {3, 0, 8, 8, 0, 8}, {13, 0, 8, 8, 0, 8}, {20, 0, 13, 17, 0, 13}, {17, 0, 22, 12, 0, 22}, {3, 0, 22, 8, 0, 22}} {
		b.limb(q[0], float64(h-6), q[2], q[3], float64(h-1), q[5], bark)
	}
	fence(17, 8, 17, 22, f)
	fence(14, 8, 17, 8, f)
	fence(3, 22, 17, 22, f)
	fence(3, 19, 3, 22, f)
	for _, q := range [][2]int32{{17, 8}, {17, 22}, {10, 22}, {3, 22}, {17, 16}} {
		post(q[0], q[1], f, true)
	}
	// the steps up, along the back rail
	for i := int32(0); i < 4; i++ {
		for z := int32(17); z <= 18; z++ {
			b.set(21-i, H+1+i, z, s.trim+"_stairs[facing=west]")
			for y := H + 1; y < H+1+i; y++ {
				b.set(21-i, y, z, s.wood+"_planks")
			}
			b.fill(21-i, H+2+i, z, 21-i, H+4+i, z, "air")
		}
	}
	b.fill(17, f, 17, 17, f, 18, "air")
	b.set(18, H+1, 16, s.wood+"_planks")
	// the hut
	b.shell(3, 8, 13, 18, f, 4, s, s.wall, 4)
	b.beam(3, h, 8, 13, 8, s.frame)
	b.beam(3, h, 18, 13, 18, s.frame)
	b.pitched(3, 8, 13, 18, f+4, "z", s.roof, s.trim, s.upper, 1, 1)
	b.door(13, f, 13, "east", s.wood, 2)
	b.opening(7, f+1, 18, "south", 3, 2, s, true)
	b.windowBox(7, f-1, 18, "south", 3, s.wood)
	b.opening(5, f+1, 8, "north", 2, 2, s, true)
	b.opening(3, f+1, 9, "west", 2, 2, s, false)
	b.opening(3, f+1, 16, "west", 2, 2, s, false)
	b.fill(7, f+5, 18, 9, f+6, 18, s.glass)
	b.double(4, f, 15, "west", s.cloth, s.wood)
	b.rug(7, f, 11, 10, 15, s.cloth2, s.cloth)
	b.wardrobe(8, f, 9, "north", s.wood)
	b.shelves(10, f, 9, "north", 3, 3, s.wood)
	b.desk(12, f, 17, "south", s.wood)
	b.set(4, f, 17, "chest[facing=north]")
	b.set(5, f, 17, "barrel[facing=up]")
	b.set(5, f+1, 17, "potted_fern")
	b.beam(4, f+4, 13, 12, 13, s.frame)
	b.hang(6, f+4, 13, 0)
	b.hang(10, f+4, 13, 0)
	// a seat on the balcony, looking out
	b.set(4, f, 20, s.wood+"_stairs[facing=west]")
	b.set(4, f, 21, s.wood+"_stairs[facing=west]")
	b.set(14, f, 9, s.wood+"_stairs[facing=north]")
	b.set(15, f, 9, s.wood+"_stairs[facing=north]")
	b.set(16, f, 9, "barrel[facing=up]")
	b.set(16, f+1, 9, "potted_azalea_bush")
}

// treehouseLookout is the second tree: a round deck over a rope bridge, and a crow's nest above it.
func treehouseLookout(b *bld, s style, log, bark, leaves, rail string, H int32, bough func(x1, y1, z1, x2, y2, z2, r, ry float64)) {
	F := H + 1
	const cx, cz = 54, 21
	b.disc(cx, float64(H), cz, 6.6, 6.6, 0, s.floor)
	b.disc(cx, float64(H-1), cz, 5, 5, 1, bark)
	b.disc(cx, float64(F), cz, 6.6, 6.6, 1, rail)
	ring(8, func(i int, c, n float64) {
		b.limb(cx+c*2, float64(H-5), cz+n*2, cx+c*5, float64(H-1), cz+n*5, bark)
	})
	// the bridge: three blocks to walk on between its ropes, sagging in the middle
	for x := int32(39); x <= 48; x++ {
		for z := int32(20); z <= 22; z++ {
			m := s.wood + "_planks"
			if x >= 41 && x <= 46 {
				m = s.wood + "_slab"
			}
			if b.empty(x, H, z) || x < 48 {
				b.set(x, H, z, m)
			}
			b.fill(x, F, z, x, F+2, z, "air")
		}
		for _, z := range []int32{19, 23} {
			if b.empty(x, H, z) {
				b.set(x, H, z, "stripped_"+log+"[axis=x]")
			}
			b.set(x, F, z, rail)
		}
	}
	for _, z := range []int32{19, 23} {
		for _, x := range []int32{38, 48} {
			b.set(x, F, z, "stripped_"+log)
			b.set(x, F+1, z, "stripped_"+log)
			b.set(x, F+2, z, "lantern[hanging=false]")
		}
	}
	// seats round the rim, with room to pass inside them
	ring(16, func(i int, c, n float64) {
		x, z := int32(math.Round(cx+c*5.6)), int32(math.Round(cz+n*5.6))
		if x < 51 || !b.empty(x, F, z) {
			return
		}
		switch i % 4 {
		case 0:
			b.set(x, F, z, "barrel[facing=up]")
			b.set(x, F+1, z, "lantern[hanging=false]")
		case 2:
			f := "east"
			if math.Abs(n) > math.Abs(c) {
				f = map[bool]string{true: "south", false: "north"}[n > 0]
			}
			b.set(x, F, z, s.wood+"_stairs[facing="+f+"]")
		}
	})
	// the crow's nest
	N := H + 8
	b.disc(cx, float64(N), cz, 4.6, 4.6, 0, s.floor)
	b.disc(cx, float64(N+1), cz, 4.6, 4.6, 1, rail)
	ring(6, func(i int, c, n float64) {
		b.limb(cx+c*1.6, float64(N-4), cz+n*1.6, cx+c*3.6, float64(N-1), cz+n*3.6, bark)
	})
	for y := F; y <= N; y++ {
		b.set(cx-3, y, cz, "ladder[facing=west]")
		if y < N {
			b.fill(cx-2, y, cz, cx-2, y, cz, log)
		}
	}
	for _, q := range [][2]int32{{-3, -3}, {3, -3}, {-3, 3}, {3, 3}} {
		b.post(cx+q[0], cz+q[1], N+1, N+4, "stripped_"+log)
	}
	b.roof("hip", cx-3, cz-3, cx+3, cz+3, N+5, s.trim, "", "", 1)
	b.hang(cx, N+7, cz, 0)
	b.set(cx, N+7, cz, s.trim+"_planks")
	b.set(cx+3, N+1, cz-1, s.wood+"_stairs[facing=east]")
	b.set(cx+3, N+1, cz, s.wood+"_stairs[facing=east]")
	b.set(cx+3, N+1, cz+1, s.wood+"_stairs[facing=east]")
	b.set(cx+1, N+1, cz-3, "barrel[facing=up]")
	b.set(cx+1, N+2, cz-3, "lightning_rod[facing=north]") // a spyglass on its stand
	t := float64(H)
	bough(56, t+3, 19, 62, t+7, 14, 3.8, 2)
	bough(56, t+3, 23, 61, t+6.5, 28, 3.7, 1.9)
	bough(53, t+3, 23, 49, t+7, 29, 3.6, 1.9)
	bough(53, t+3, 19, 50, t+7, 13, 3.6, 1.9)
}
