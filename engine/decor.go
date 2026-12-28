package main

import "math"

// Small pieces to dress a garden, a street or a landscape.

const worn = "stone_bricks*5|cracked_stone_bricks*2|mossy_stone_bricks*3|cobblestone"
const paving = "stone_bricks*4|andesite*2|cobblestone*2|gravel"

func gazebo(b *bld, o Opt) {
	c := []struct{ post, deck, step, roof, trim, rail, table, floor string }{
		{"stripped_birch_log", "birch_planks", "quartz", "deepslate_tile", "polished_deepslate", "birch_fence", "birch", "smooth_quartz"},
		{"dark_oak_log", "spruce_planks", "stone_brick", "warped", "dark_oak", "dark_oak_fence", "dark_oak", "stone_bricks*4|mossy_stone_bricks"},
		{"cherry_log", "cherry_planks", "polished_granite", "cherry", "dark_oak", "cherry_fence", "cherry", "polished_granite*4|granite"},
	}[o.Style]
	n := int32(8 + o.Size*2)
	m := n / 2
	in := func(x, z, e int32) bool { // a square with its corners cut off
		return x >= e && z >= e && x <= n-e && z <= n-e && min(x, n-x)+min(z, n-z) >= 2+e
	}
	for x := int32(0); x <= n; x++ {
		for z := int32(0); z <= n; z++ {
			if in(x, z, 0) {
				b.set(x, 0, z, c.floor)
				b.set(x, 1, z, c.floor)
			}
			if in(x, z, 1) {
				b.set(x, 1, z, c.deck)
			}
		}
	}
	posts := [][2]int32{{0, 2}, {2, 0}, {n - 2, 0}, {n, 2}, {n, n - 2}, {n - 2, n}, {2, n}, {0, n - 2}}
	for x := int32(0); x <= n; x++ {
		for z := int32(0); z <= n; z++ {
			if in(x, z, 0) && !in(x, z, 1) && !(z == n && abs(x-m) < 2) {
				b.set(x, 2, z, c.rail)
			}
		}
	}
	st, sl, _ := family(c.trim)
	for i, q := range posts {
		b.post(q[0], q[1], 2, 5, c.post)
		b.set(q[0], 1, q[1], c.post)
		if i%2 == 1 {
			b.set(q[0], 6, q[1], c.post)
		}
	}
	for x := int32(0); x <= n; x++ {
		for z := int32(0); z <= n; z++ {
			if in(x, z, 0) && !in(x, z, 1) {
				b.set(x, 6, z, c.post+"[axis="+map[bool]string{true: "x", false: "z"}[z == 0 || z == n]+"]")
			}
		}
	}
	for _, q := range [][3]int32{{3, 0, 0}, {n - 3, 0, 1}, {3, n, 0}, {n - 3, n, 1}} { // brackets under the beam
		b.set(q[0], 5, q[1], st+"[half=top,facing="+[]string{"west", "east"}[q[2]]+"]")
	}
	for _, q := range [][3]int32{{0, 3, 0}, {0, n - 3, 1}, {n, 3, 0}, {n, n - 3, 1}} {
		b.set(q[0], 5, q[1], st+"[half=top,facing="+[]string{"north", "south"}[q[2]]+"]")
	}
	top := b.roof("hip", 1, 1, n-1, n-1, 7, c.roof, "", "x", 1)
	b.fill(m-1, top, m-1, m+1, top, m+1, c.post)
	b.box(m-1, top+1, m-1, m+1, top+1, m+1, c.rail, "corners")
	b.set(m, top+1, m, "lantern[hanging=false]")
	b.fill(m-1, top+2, m-1, m+1, top+2, m+1, sl)
	b.set(m, top+3, m, sl)
	// steps, seats and a table
	b.climb(m-1, 1, n+1, "north", c.step, 3, 1, true)
	b.fill(m-1, 1, n, m+1, 1, n, c.floor)
	for i := int32(2); i <= n-2; i++ {
		if i < m-1 || i > m+1 || true {
			b.set(i, 2, 1, c.table+"_stairs[facing=north]")
		}
	}
	for i := int32(3); i <= n-3; i++ {
		b.set(1, 2, i, c.table+"_stairs[facing=west]")
		b.set(n-1, 2, i, c.table+"_stairs[facing=east]")
	}
	b.set(m, 2, m, c.table+"_fence")
	b.set(m, 3, m, c.table+"_pressure_plate")
	b.set(m, 7, m, c.post+"[axis=x]")
	b.beam(1, 6, m, n-1, m, c.post)
	b.hang(m, 6, m, 0)
	// flowers round the foot and roses up the posts
	for x := int32(-1); x <= n+1; x++ {
		for z := int32(-1); z <= n+1; z++ {
			if x >= -1 && !in(x, z, 0) && (in(x-1, z, 0) || in(x+1, z, 0) || in(x, z-1, 0) || in(x, z+1, 0)) && !(z > n && abs(x-m) < 3) && b.rnd(x, 3, z) < .72 {
				b.set(x, 0, z, "grass_block")
				b.set(x, 1, z, "azalea_leaves|flowering_azalea_leaves*2")
			}
		}
	}
	for i, q := range posts {
		if i%3 != 1 {
			for y := int32(2); y < 5+int32(i%2); y++ {
				for _, d := range [][2]int32{{0, 1}, {1, 0}, {0, -1}, {-1, 0}} {
					if X, Z := q[0]+d[0], q[1]+d[1]; !in(X, Z, 0) && b.empty(X, y, Z) && b.rnd(X, y, Z) < .6 && !(Z > n && abs(X-m) < 3) {
						b.set(X, y, Z, "flowering_azalea_leaves*2|azalea_leaves")
					}
				}
			}
		}
	}
}

func arbour(b *bld, o Opt) {
	c := [][2]string{{"dark_oak", "stripped_dark_oak_log"}, {"birch", "stripped_birch_log"}, {"spruce", "stripped_spruce_log"}}[o.Style]
	bays := int32(3 + o.Size*2)
	d := bays * 3
	b.fill(1, 0, 0, 5, 0, d, paving)
	for z := int32(0); z <= d; z++ {
		b.set(1, 0, z, "polished_andesite")
		b.set(5, 0, z, "polished_andesite")
		for _, x := range []int32{0, 6} {
			b.set(x, 0, z, "grass_block")
		}
	}
	for i := int32(0); i <= bays; i++ {
		z := i * 3
		for _, x := range []int32{1, 5} {
			b.set(x, 1, z, "stone_brick_wall")
			b.post(x, z, 2, 4, c[1])
		}
		b.beam(0, 5, z, 6, z, c[1])
		b.set(-1, 5, z, c[0]+"_trapdoor[facing=west,half=top,open=false]")
		b.set(7, 5, z, c[0]+"_trapdoor[facing=east,half=top,open=false]")
		b.set(2, 4, z, c[0]+"_stairs[facing=west,half=top]")
		b.set(4, 4, z, c[0]+"_stairs[facing=east,half=top]")
	}
	for _, x := range []int32{1, 3, 5} {
		for z := int32(-1); z <= d+1; z++ {
			b.set(x, 6, z, c[0]+"_slab")
		}
	}
	for i := int32(0); i < bays; i++ {
		z := i*3 + 1
		if i%2 == 1 { // a seat on each side
			for _, k := range []int32{0, 1} {
				b.set(1, 1, z+k, c[0]+"_stairs[facing=west]")
				b.set(5, 1, z+k, c[0]+"_stairs[facing=east]")
			}
		} else {
			for _, k := range []int32{0, 1} {
				b.set(1, 1, z+k, c[0]+"_fence")
				b.set(5, 1, z+k, c[0]+"_fence")
			}
			b.hang(3, 6, z, 0)
		}
	}
	for z := int32(-1); z <= d+1; z++ { // roses climbing the sides and over the top
		for _, x := range []int32{0, 6} {
			if z >= 0 && z <= d {
				b.set(x, 1, z, "flowering_azalea_leaves*2|azalea_leaves|poppy*2|allium|oxeye_daisy")
			}
		}
		for x := int32(0); x <= 6; x++ {
			n := b.noise(float64(x), float64(z), 3.1, 140)
			if n > .36 && b.empty(x, 6, z) && z >= 0 && z <= d {
				b.set(x, 6, z, "flowering_azalea_leaves*3|azalea_leaves*2|cherry_leaves*.6")
			}
			if n > .66 && !b.empty(x, 6, z) {
				b.set(x, 7, z, "flowering_azalea_leaves*2|azalea_leaves")
			}
		}
		for _, x := range []int32{0, 6} {
			if z%3 == 0 && z >= 0 && z <= d {
				for y := int32(1); y < 5; y++ {
					b.set(x, y, z, "flowering_azalea_leaves*2|azalea_leaves")
				}
			}
		}
	}
	for z := int32(0); z <= d; z++ {
		for _, x := range []int32{0, 6} {
			if n := b.nameAt(x, 1, z); n == "rose_bush" {
				b.set(x, 2, z, "rose_bush[half=upper]")
			}
		}
	}
}

func lampPost(b *bld, style int) {
	switch style {
	case 0: // iron
		b.set(0, 0, 0, "polished_andesite")
		b.set(0, 1, 0, "polished_blackstone_brick_wall")
		for y := int32(2); y < 5; y++ {
			b.set(0, y, 0, "nether_brick_fence")
		}
		b.set(0, 5, 0, "polished_blackstone")
		for d, q := range dirXZ {
			b.set(q[0], 5, q[1], "dark_oak_trapdoor[facing="+d+",half=top,open=false]")
			b.set(q[0], 6, q[1], "dark_oak_trapdoor[facing="+d+",half=bottom,open=true]")
		}
		b.set(0, 6, 0, "shroomlight")
		b.set(0, 7, 0, "polished_blackstone_slab")
	case 1: // timber
		b.set(0, 0, 0, "cobblestone")
		b.set(0, 1, 0, "cobblestone_wall")
		for y := int32(2); y < 6; y++ {
			b.set(0, y, 0, "spruce_fence")
		}
		b.set(1, 5, 0, "spruce_fence")
		b.set(1, 4, 0, "lantern[hanging=true]")
		b.set(0, 6, 0, "spruce_slab")
	case 2: // a Japanese stone lantern
		b.set(0, 0, 0, "stone_bricks")
		b.set(0, 1, 0, "stone_brick_wall")
		b.set(0, 2, 0, "chiseled_stone_bricks")
		b.set(0, 3, 0, "ochre_froglight")
		b.set(0, 4, 0, "stone_brick_slab")
		for d, q := range dirXZ {
			b.set(q[0], 3, q[1], "dark_oak_trapdoor[facing="+d+",half=bottom,open=true]")
			b.set(q[0], 4, q[1], "andesite_slab")
		}
		b.set(0, 5, 0, "stone_brick_wall")
	case 3: // copper
		b.set(0, 0, 0, "waxed_cut_copper")
		b.set(0, 1, 0, "waxed_cut_copper")
		for y := int32(2); y < 6; y++ {
			b.set(0, y, 0, "lightning_rod[facing=up]")
		}
		b.set(0, 6, 0, "waxed_copper_bulb[lit=true]")
		for d, q := range dirXZ {
			b.set(q[0], 6, q[1], "waxed_exposed_copper_trapdoor[facing="+d+",half=bottom,open=true]")
		}
		b.set(0, 7, 0, "waxed_oxidized_cut_copper_slab")
	}
}

func lamps(b *bld, o Opt) {
	n := []int32{1, 2, 6}[o.Size]
	for i := int32(0); i < n; i++ {
		x, z, r := int32(2), int32(2), int32(0)
		if n > 1 {
			x, z = 2+(i%2)*8, 2+(i/2)*9
			r = (i % 2) * 2
		}
		b.at(x, 0, z, r, func() { lampPost(b, o.Style) })
	}
}

func parkCorner(b *bld, o Opt) {
	leaf := []string{"cherry", "birch", "oak"}[o.Style]
	seat := []string{"dark_oak", "spruce", "warped"}[o.Style]
	b.fill(0, 0, 0, 12, 0, 8, "grass_block")
	b.disc(6, 0, 4, 6, 4, 0, paving)
	b.disc(6, 0, 4, 6, 4, 1, "polished_andesite")
	b.path([][3]int32{{6, 0, 7}, {6, 0, 9}}, paving, 3, false)
	// a tree in a raised bed
	b.fill(5, 0, 2, 7, 0, 4, "dirt")
	b.walls(4, 1, 1, 8, 1, 5, "stone_bricks*3|mossy_stone_bricks")
	b.fill(5, 1, 2, 7, 1, 4, "grass_block")
	b.tree(leaf, 6, 1, 3, 0)
	for _, q := range [][2]int32{{5, 2}, {7, 2}, {5, 4}, {7, 4}} {
		b.set(q[0], 2, q[1], "azure_bluet|pink_tulip|white_tulip|allium")
	}
	for i := int32(4); i <= 8; i++ { // seats round the bed
		b.set(i, 1, 6, seat+"_stairs[facing=north]")
	}
	for i := int32(2); i <= 4; i++ {
		b.set(3, 1, i, seat+"_stairs[facing=east]")
		b.set(9, 1, i, seat+"_stairs[facing=west]")
	}
	b.at(1, 0, 6, 0, func() { lampPost(b, 0) })
	b.at(11, 0, 6, 0, func() { lampPost(b, 0) })
	for _, x := range []int32{0, 12} {
		b.fill(x, 1, 0, x, 1, 3, "azalea_leaves*2|flowering_azalea_leaves")
	}
	b.fill(1, 1, 0, 3, 1, 0, "azalea_leaves*2|flowering_azalea_leaves")
	b.fill(9, 1, 0, 11, 1, 0, "azalea_leaves*2|flowering_azalea_leaves")
	b.set(10, 1, 2, "composter")
	b.scatter(0, 0, 12, 8, "short_grass*3|dandelion|oxeye_daisy|cornflower", .3)
}

func statue(b *bld, o Opt) {
	p := [][5]string{{"polished_andesite", "stone_bricks", "stone_brick", "chiseled_stone_bricks", "andesite"}, {"polished_diorite", "smooth_quartz", "quartz", "chiseled_quartz_block", "polished_diorite"}, {"waxed_weathered_cut_copper", "waxed_oxidized_cut_copper", "waxed_oxidized_cut_copper", "chiseled_deepslate", "deepslate_bricks"}}[o.Style]
	// the plinth
	b.fill(0, 0, 0, 10, 0, 10, "stone_bricks*4|andesite|cobblestone")
	b.fill(2, 1, 2, 8, 1, 8, p[4])
	b.walls(1, 1, 1, 9, 1, 9, "stone_brick_slab")
	b.fill(3, 2, 3, 7, 3, 7, p[4])
	b.box(3, 2, 3, 7, 3, 7, p[3], "corners")
	b.walls(3, 4, 3, 7, 4, 7, "stone_bricks")
	b.fill(3, 4, 3, 7, 4, 7, "polished_andesite")
	b.sign(5, 3, 8, "south", "spruce", []string{"\nThe Knight\nof the Vale", "\nThe White\nHart", "\nThe Heavens"}[o.Size], true)
	for _, q := range [][2]int32{{0, 0}, {10, 0}, {0, 10}, {10, 10}} {
		b.set(q[0], 1, q[1], "stone_brick_wall")
		b.set(q[0], 2, q[1], "lantern[hanging=false]")
	}
	S, st := p[1], p[2]+"_stairs"
	k := map[byte]string{'#': S, 'P': p[0], 'n': st + "[facing=north]", 's': st + "[facing=south]", 'e': st + "[facing=east]", 'w': st + "[facing=west]", 'N': st + "[facing=north,half=top]", 'S': st + "[facing=south,half=top]", 'E': st + "[facing=east,half=top]", 'W': st + "[facing=west,half=top]",
		'|': "cobblestone_wall", '_': p[2] + "_slab", '=': p[2] + "_slab[type=top]", 'i': "iron_bars", 'I': "iron_block", 'g': "gold_block", 'c': "cobbled_deepslate_wall"}
	if o.Style == 1 {
		k['|'] = "diorite_wall"
	} else if o.Style == 2 {
		k['|'] = "polished_blackstone_wall"
	}
	switch o.Size {
	case 0: // a knight leaning on his sword. Seven wide, five deep
		cape := []string{"red_terracotta", "white_concrete", "waxed_oxidized_copper"}[o.Style]
		b.fill(3, 5, 3, 7, 11, 3, cape)
		b.fill(4, 12, 3, 6, 12, 3, cape)
		b.layers(2, 5, 3, k,
			"       /  # #  /  # #  /  n n  /   i   ",
			"       /  # #  /  P P  /       /   i   ",
			"       /  # #  /  # #  /  S S  /   i   ",
			"       /  ###  /  ###  /  S S  /   i   ",
			"       /  ###  /  PPP  /       /  =i=  ",
			"       / ##### / #PPP# / |   | / _|I|_ ",
			"       / ##### /##PPP##/N     N",
			"       / ##### /e#####w",
			"       /  ###  /   #   ",
			"       /  ###  /  ###  /  i#i  ",
			"       /  ###  /  ###  /  nnn  ",
			"       /   #   /   _   ",
			"       /   _   ")
	case 1: // a stag, standing side on
		b.at(0, 5, 0, 0, func() {
			for _, q := range [][2]int32{{2, 4}, {2, 6}, {7, 4}, {7, 6}} {
				b.set(q[0], 0, q[1], k['|'])
				b.set(q[0], 1, q[1], k['|'])
				b.set(q[0], 2, q[1], S)
			}
			b.fill(2, 3, 4, 7, 5, 6, S)
			b.fill(2, 5, 4, 3, 5, 6, S)
			b.set(1, 5, 5, st+"[facing=east]")
			b.set(1, 4, 5, st+"[facing=east,half=top]")
			for z := int32(4); z <= 6; z++ {
				b.set(2, 3, z, st+"[facing=east,half=top]")
				b.set(5, 3, z, st+"[facing=east,half=top]")
				b.set(4, 3, z, S)
				b.set(2, 6, z, "")
			}
			b.fill(7, 5, 4, 8, 6, 6, S)
			b.fill(8, 7, 5, 8, 9, 5, S)
			b.fill(7, 7, 5, 7, 8, 5, S)
			b.set(7, 7, 4, st+"[facing=south]")
			b.set(7, 7, 6, st+"[facing=north]")
			b.fill(8, 9, 5, 9, 10, 5, S)
			b.set(10, 9, 5, p[2]+"_slab")
			b.set(10, 10, 5, "")
			b.set(8, 10, 4, p[2]+"_slab")
			b.set(8, 10, 6, p[2]+"_slab")
			for _, d := range []int32{-1, 1} { // antlers
				z := 5 + d
				b.set(8, 11, z, k['|'])
				b.set(8, 12, z+d, k['|'])
				b.set(8, 11, z+d, k['|'])
				b.set(8, 13, z+d, k['|'])
				b.set(9, 12, z+d, k['|'])
				b.set(8, 13, z+d*2, k['|'])
				b.set(8, 14, z+d*2, k['|'])
				b.set(7, 13, z+d, k['|'])
				b.set(7, 14, z+d, k['|'])
			}
			b.set(8, 11, 5, p[2]+"_slab")
		})
	case 2: // an armillary sphere
		b.post(5, 5, 5, 7, "polished_deepslate")
		b.set(5, 8, 5, "polished_deepslate_wall")
		cy := 14.0
		at := func(x, y, z float64, s string) {
			b.set(int32(math.Round(5+x)), int32(math.Round(cy+y)), int32(math.Round(5+z)), s)
		}
		ring(64, func(_ int, c, s float64) {
			at(c*5, s*5, 0, "waxed_cut_copper")
			at(c*5*.92, s*5*.39, s*5*.92, "gold_block")
			at(c*4.4*.38, s*4.4, c*4.4*.92, "waxed_oxidized_cut_copper")
		})
		b.ball(5, cy, 5, 1.2, 1.2, 1.2, 0, false, "sea_lantern")
		for y := int32(9); y < 20; y++ {
			if b.empty(5, y, 5) {
				b.set(5, y, 5, "lightning_rod[facing=up]")
			}
		}
	}
}

func standingStones(b *bld, o Opt) {
	r := float64(8 + o.Size*4)
	n := 8 + o.Size*3
	c := r + 3
	rock := []string{"stone*5|andesite*3|mossy_cobblestone*2|cobblestone", "tuff*5|deepslate*2|cobbled_deepslate*2|moss_block*.6", "granite*4|dripstone_block*3|terracotta"}[o.Style]
	b.disc(c, 0, c, r+2, r+2, 0, "grass_block*7|coarse_dirt*1.4|moss_block")
	b.disc(c, 0, c, r*.42, r*.42, 0, "grass_block*3|coarse_dirt*2|gravel")
	block := func(x1, y1, z1, x2, y2, z2 float64) {
		for y := y1; y <= y2; y++ {
			k := max(1, math.Ceil(max(math.Abs(x2-x1), math.Abs(z2-z1))))
			for i := 0.0; i <= k; i++ {
				X, Z := int32(math.Round(x1+(x2-x1)*i/k)), int32(math.Round(z1+(z2-z1)*i/k))
				b.set(X, int32(y), Z, b.oneOf(rock, X, int32(y), Z))
			}
		}
	}
	tall := float64(5 + o.Size)
	ring(n, func(i int, co, si float64) {
		if b.rnd(int32(i), 21, 4) < .16 { // fallen
			b.limb(c+co*r, 1, c+si*r, c+co*(r+4)-si*2, 1, c+si*(r+4)+co*2, "basalt")
			block(c+co*r, 1, c+si*r, c+co*(r+3), 1, c+si*(r+3))
			return
		}
		h := tall - math.Round(b.rnd(int32(i), 22, 4)*1.4)
		if i%3 != 2 {
			h = tall
		}
		tx, tz := -si*.9, co*.9
		block(c+co*r-tx, 0, c+si*r-tz, c+co*r+tx, h, c+si*r+tz)
		block(c+co*(r+.8), 0, c+si*(r+.8), c+co*(r+.8), h-1, c+si*(r+.8))
		if i%3 == 0 && b.rnd(int32(i+1), 21, 4) >= .16 && i+1 < n { // a lintel to the next
			a := float64(i+1) * 2 * math.Pi / float64(n)
			block(c+co*r, tall+1, c+si*r, c+math.Cos(a)*r, tall+1, c+math.Sin(a)*r)
		}
	})
	// the altar
	b.fill(int32(c)-1, 1, int32(c), int32(c)+1, 1, int32(c), "smooth_stone")
	b.set(int32(c)-1, 1, int32(c), "chiseled_stone_bricks")
	b.set(int32(c)+1, 1, int32(c), "chiseled_stone_bricks")
	b.set(int32(c), 2, int32(c), "candle[candles=3,lit=true]")
	b.set(int32(c)-1, 2, int32(c), "candle[candles=2,lit=true]")
	for i := int32(0); i < 26; i++ {
		a, l := b.rnd(i, 23, 1)*6.28, r*(.5+b.rnd(i, 24, 1)*.75)
		X, Z := int32(c+math.Cos(a)*l), int32(c+math.Sin(a)*l)
		if b.empty(X, 1, Z) && soil(b.nameAt(X, 0, Z)) {
			b.set(X, 1, Z, "short_grass*5|fern*2|allium|azure_bluet|oxeye_daisy|cornflower")
		}
	}
	x2 := int32(c * 2)
	for x := int32(0); x <= x2; x++ { // moss on the tops
		for z := int32(0); z <= x2; z++ {
			if y, ok := b.surface(x, z); ok && y >= 2 && y <= int32(tall)+1 && b.rnd(x, 25, z) < .3 && b.nameAt(x, y, z) != "candle" {
				b.set(x, y+1, z, "moss_carpet")
			}
		}
	}
}

func ruins(b *bld, o Opt) {
	w, d := int32(12+o.Size*2), int32(16+o.Size*8)
	wall := []string{worn, "sandstone*5|smooth_sandstone*2|cut_sandstone*2|chiseled_sandstone*.4", "deepslate_bricks*5|cracked_deepslate_bricks*2|cobbled_deepslate*2|polished_deepslate"}[o.Style]
	pier := []string{"polished_andesite", "cut_sandstone", "polished_deepslate"}[o.Style]
	stair := []string{"stone_brick", "sandstone", "deepslate_brick"}[o.Style]
	leaf := []string{"oak", "acacia", "dark_oak"}[o.Style]
	left := func(x, z int32) int32 { // how much of the wall is still standing
		q := b.fbm(float64(x), float64(z), 9, 150)
		return int32(max(0, 11*smooth(.3, .66, q)+2*(1-float64(z)/float64(d))*4-2))
	}
	b.fill(0, 0, 0, w, 0, d, "grass_block*4|stone_bricks*2|mossy_cobblestone*2|coarse_dirt|gravel")
	for z := int32(0); z <= d; z++ {
		for _, x := range []int32{0, w} {
			h := left(x, z)
			for y := int32(1); y <= h; y++ {
				if m := z % 4; m != 0 && y >= 3 && y <= 7 && (m != 2 && y < 7 || m == 2) && z > 1 && z < d-1 { // pointed windows
					continue
				}
				b.set(x, y, z, b.oneOf(wall, x, y, z))
			}
			if z%4 == 0 {
				for y := int32(1); y <= min(h+1, 12); y++ {
					b.set(x, y, z, pier)
					if x == 0 {
						b.set(-1, min(y, 5), z, b.oneOf(wall, -1, y, z))
					} else {
						b.set(w+1, min(y, 5), z, b.oneOf(wall, w+1, y, z))
					}
				}
			}
		}
	}
	// the great window at the end, its stone tracery still up
	m := w / 2
	for x := int32(0); x <= w; x++ {
		h := 15 - abs(x-m)*3/2 + int32(b.rnd(x, 31, 0)*2)
		for y := int32(1); y <= h; y++ {
			span := float64(m) - 2
			arch := y >= 3 && float64(y) <= 6+math.Sqrt(max(0, span*span-float64((x-m)*(x-m))))*1.15 && abs(x-m) < int32(span)+1
			if arch {
				if x == m && y < 11 || (abs(x-m) == 2) && y < 9 {
					b.set(x, y, 0, pier+"")
				}
				continue
			}
			b.set(x, y, 0, b.oneOf(wall, x, y, 0))
		}
	}
	// two rows of columns, broken off at different heights, with one arch left
	for z := int32(4); z < d-1; z += 4 {
		for _, x := range []int32{3, w - 3} {
			h := 2 + int32(b.rnd(x, 32, z)*7)
			if z == 4 {
				h = 7
			}
			b.set(x, 1, z, "chiseled_stone_bricks")
			b.post(x, z, 2, h, pier)
			for _, q := range dirXZ {
				if b.rnd(x+q[0], 33, z+q[1]) < .7 {
					b.set(x+q[0], 1, z+q[1], stair+"_slab")
				}
			}
			if h > 6 {
				b.set(x-1, h, z, stair+"_stairs[facing=east,half=top]")
				b.set(x+1, h, z, stair+"_stairs[facing=west,half=top]")
			}
		}
	}
	for x := int32(3); x <= w-3; x++ {
		y := int32(8)
		if x == 3 || x == w-3 {
			y = 8
		} else if x == 4 || x == w-4 {
			y = 9
		} else {
			y = 10
		}
		b.set(x, y, 4, b.oneOf(wall, x, y, 4))
		b.set(x, y+1, 4, b.oneOf(wall, x, y+1, 4))
	}
	b.fill(m-1, 1, 2, m+1, 1, 2, pier)
	b.set(m, 2, 2, "candle[candles=3,lit=true]")
	for _, z := range []int32{3, 7, d - 3} { // someone still comes to light the lamps
		for _, x := range []int32{2, w - 2} {
			b.set(x, 1, z, "cobblestone_wall")
			b.set(x, 2, z, "lantern[hanging=false]")
		}
	}
	// nature moving back in
	b.tree(leaf, m+int32(1+o.Size), 0, d*2/3, 1)
	for i := int32(0); i < 14+int32(o.Size)*8; i++ {
		x, z := 1+int32(b.rnd(i, 34, 1)*float64(w-1)), 1+int32(b.rnd(i, 35, 1)*float64(d-1))
		if b.empty(x, 1, z) && abs(x-m) > 1 {
			b.set(x, 1, z, b.oneOf(wall+"|"+stair+"_slab*3|"+leaf+"_leaves*4", x, 1, z))
		}
	}
	for _, x := range []int32{0, w} {
		out, in := "west", "east"
		X := x - 1
		if x > 0 {
			out, in, X = "east", "west", x+1
		}
		b.ivy(1, d-1, 1, 9, X, out, .8)
		b.ivy(1, d-1, 1, 9, x*2-X, in, .6)
	}
	b.scatter(0, 0, w, d, "short_grass*6|fern*3|tall_grass|poppy|dandelion|oxeye_daisy", .34)
}

func cart(b *bld, o Opt) {
	wood := "spruce"
	wheel := func(x, y, z int32) { // on the side of the cart, facing along X
		b.set(x, y, z, "stripped_dark_oak_log[axis=x]")
		b.set(x, y+1, z, "dark_oak_stairs[facing=south]")
		b.set(x, y+1, z, "dark_oak_slab")
		b.set(x, y-1, z, "dark_oak_slab[type=top]")
		b.set(x, y, z-1, "dark_oak_stairs[facing=south,half=bottom]")
		b.set(x, y, z+1, "dark_oak_stairs[facing=north,half=bottom]")
		b.set(x, y-1, z-1, "dark_oak_stairs[facing=south,half=top]")
		b.set(x, y-1, z+1, "dark_oak_stairs[facing=north,half=top]")
	}
	big := int32(o.Size)
	d := 5 + big*2
	b.fill(1, 2, 0, 3, 2, d-1, wood+"_planks")
	b.fill(1, 1, 0, 3, 1, d-1, wood+"_slab[type=top]")
	for z := int32(0); z < d; z++ {
		b.set(1, 3, z, wood+"_trapdoor[facing=west,half=bottom,open=true]")
		b.set(3, 3, z, wood+"_trapdoor[facing=east,half=bottom,open=true]")
	}
	wheel(0, 2, 1)
	wheel(4, 2, 1)
	if big > 0 {
		wheel(0, 2, d-2)
		wheel(4, 2, d-2)
	}
	b.beam(2, 2, d, 2, d+2, "stripped_spruce_log") // the shaft, resting on a prop
	b.set(2, 1, d+2, wood+"_fence")
	b.set(1, 2, d+2, wood+"_fence")
	b.set(3, 2, d+2, wood+"_fence")
	load := []string{"flowers", "hay", "barrels", "pumpkins"}[o.Style]
	for z := int32(0); z < d; z++ {
		switch load {
		case "flowers":
			b.set(2, 3, z, "grass_block")
			b.set(2, 4, z, "poppy|allium|oxeye_daisy|cornflower|pink_tulip|orange_tulip")
			b.set(1, 3, z, "flowering_azalea_leaves*2|cherry_leaves|azalea_leaves")
			b.set(3, 3, z, "flowering_azalea_leaves|cherry_leaves*2|azalea_leaves")
		case "hay":
			b.fill(1, 3, z, 3, 3, z, "hay_block[axis=z]")
			if z > 0 && z < d-1 {
				b.set(2, 4, z, "hay_block[axis=x]")
			}
		case "barrels":
			b.set(1+(z%2)*2, 3, z, "barrel[facing=up]")
			b.set(2, 3, z, "barrel[facing=north]|composter")
			if z%2 == 0 {
				b.set(2, 4, z, "barrel[facing=up]")
			}
		case "pumpkins":
			b.fill(1, 3, z, 3, 3, z, "pumpkin*3|melon|hay_block|carved_pumpkin[facing=south]")
			if z > 0 && z < d-1 {
				b.set(2, 4, z, "pumpkin*2|melon")
			}
		}
	}
	b.set(0, 1, d, "hay_block[axis=x]")
	b.set(4, 1, d, "barrel[facing=up]")
	b.set(4, 2, d, "lantern[hanging=false]")
}

func camp(b *bld, o Opt) {
	c := [][3]string{{"white", "light_gray", "red"}, {"green", "lime", "white"}, {"orange", "red", "yellow"}}[o.Style]
	n := 2 + o.Size
	r := 7.5 + float64(o.Size)*1.6
	m := int32(r) + 4
	b.disc(float64(m), 0, float64(m), r+1, r+1, 0, "grass_block*6|coarse_dirt*2|podzol")
	b.disc(float64(m), 0, float64(m), 3.4, 3.4, 0, "coarse_dirt*4|dirt_path*2|gravel")
	tent := func() { // opens to the south, which is turned towards the fire
		for z := int32(-3); z <= 2; z++ {
			for k := int32(0); k < 4; k++ {
				col := c[0]
				if (z+3)%3 == 2 {
					col = c[1]
				}
				b.set(-3+k, 1+k, z, col+"_wool")
				b.set(3-k, 1+k, z, col+"_wool")
				for y := int32(1); y <= k; y++ {
					b.set(-3+k, y, z, "air")
					b.set(3-k, y, z, "air")
				}
			}
			b.fill(-1, 1, z, 1, 1, z, "air")
		}
		for k := int32(1); k < 4; k++ {
			b.fill(-3+k, 1, -3, 3-k, k, -3, c[1]+"_wool")
		}
		b.set(0, 5, 2, "spruce_fence")
		b.fill(-1, 0, -2, 1, 0, 1, "spruce_planks")
		b.bed(-1, 1, -1, "north", c[2])
		b.set(1, 1, -2, "barrel[facing=up]")
		b.set(1, 2, -2, "lantern[hanging=false]")
		b.set(0, 1, 0, c[2]+"_carpet")
		b.set(0, 1, 1, c[2]+"_carpet")
	}
	for i := 0; i < n; i++ { // round three sides, leaving the south open
		q := []int32{0, 1, 3, 0}[min(i, 3)]
		if i == 0 {
			q = 0
		}
		d := int32(r) - 1
		x, z := []int32{0, d, 0, -d}[q], []int32{-d, 0, d, 0}[q]
		if n == 2 {
			x, z, q = []int32{-d, d}[i], 0, []int32{3, 1}[i]
		}
		if i == 3 {
			x, z, q = 0, d, 2
		}
		b.at(m+x, 0, m+z, q, tent)
	}
	b.set(m, 0, m, "netherrack")
	b.set(m, 1, m, "campfire[lit=true]")
	ring(8, func(i int, co, si float64) {
		X, Z := m+int32(math.Round(co*1.5)), m+int32(math.Round(si*1.5))
		if b.empty(X, 1, Z) {
			b.set(X, 0, Z, "cobblestone|andesite|gravel")
		}
	})
	b.set(m-1, 1, m, "cobblestone_wall")
	b.set(m+1, 1, m, "cobblestone_wall")
	b.fill(m-1, 2, m, m+1, 2, m, "spruce_fence")
	b.set(m, 2, m, "iron_chain[axis=x]")
	for i, q := range [][2]int32{{-3, 3}, {3, 3}, {3, -3}, {-3, -3}} { // logs to sit on
		ax := "x"
		dx, dz := int32(1), int32(0)
		if i%2 == 1 {
			ax, dx, dz = "z", 0, 1
		}
		b.set(m+q[0], 1, m+q[1], "stripped_oak_log[axis="+ax+"]")
		b.set(m+q[0]-dx*sign(q[0]), 1, m+q[1]-dz*sign(q[1]), "stripped_oak_log[axis="+ax+"]")
	}
	e := m + int32(r) - 1
	b.fill(e-2, 1, e-1, e, 1, e-1, "oak_log[axis=x]") // woodpile
	b.fill(e-2, 1, e, e, 1, e, "spruce_log[axis=x]")
	b.fill(e-1, 2, e, e-1, 2, e, "oak_log[axis=x]")
	k := m - int32(r) + 1
	b.set(k, 1, e, "crafting_table")
	b.set(k+1, 1, e, "barrel[facing=up]")
	b.set(k+1, 2, e, "lantern[hanging=false]")
	b.set(k, 1, e-1, "water_cauldron[level=3]")
	b.scatter(0, 0, m*2, m*2, "short_grass*6|fern|dandelion", .18)
}

func sign(a int32) int32 {
	if a < 0 {
		return -1
	}
	return 1
}

func torii(b *bld, o Opt) {
	c := [][4]string{{"red_concrete", "stripped_mangrove_log", "polished_blackstone", "mangrove"}, {"dark_oak_planks", "dark_oak_log", "deepslate_tile", "dark_oak"}, {"smooth_stone", "andesite", "stone_brick", "stone_brick"}}[o.Style]
	n := []int32{1, 3, 7}[o.Size]
	gap := []int32{6, 5, 3}[o.Size]
	d := 6 + (n-1)*gap
	b.fill(4, 0, 0, 8, 0, d, "stone_bricks*3|andesite*2|polished_andesite|mossy_stone_bricks")
	for z := int32(0); z <= d; z++ {
		b.set(3, 0, z, "moss_block*2|gravel|grass_block*2")
		b.set(9, 0, z, "moss_block*2|gravel|grass_block*2")
	}
	st, sl, _ := family(c[2])
	for i := int32(0); i < n; i++ {
		z := 3 + i*gap
		for _, x := range []int32{3, 9} {
			b.set(x, 0, z, "stone_bricks")
			b.set(x, 1, z, "polished_blackstone")
			b.post(x, z, 2, 7, c[0])
		}
		b.fill(2, 6, z, 10, 6, z, c[0]) // the lower beam runs through
		b.set(6, 7, z, c[0])
		b.fill(1, 8, z, 11, 8, z, c[0])
		b.fill(1, 9, z, 11, 9, z, sl)
		b.set(0, 8, z, st+"[facing=east,half=top]")
		b.set(12, 8, z, st+"[facing=west,half=top]")
		b.set(0, 9, z, func() string { _, _, f := family(c[2]); return f }())
		b.set(12, 9, z, func() string { _, _, f := family(c[2]); return f }())
		b.set(-1, 9, z, st+"[facing=east,half=top]")
		b.set(13, 9, z, st+"[facing=west,half=top]")
		b.set(-1, 10, z, sl)
		b.set(13, 10, z, sl)
		if i%2 == 0 {
			b.set(5, 5, z, "lantern[hanging=true]")
			b.set(7, 5, z, "lantern[hanging=true]")
		}
	}
	for _, z := range []int32{1, d - 1} {
		b.at(1, 0, z, 0, func() { lampPost(b, 2) })
		b.at(11, 0, z, 0, func() { lampPost(b, 2) })
	}
	for z := int32(3); z < d-1; z += 2 {
		for _, x := range []int32{1, 2, 10, 11} {
			if b.rnd(x, 41, z) < .45 && b.empty(x, 1, z) {
				b.set(x, 0, z, "moss_block")
				b.set(x, 1, z, "fern*2|azalea|pink_petals[flower_amount=4]*2|short_grass")
			}
		}
	}
}

func zenGarden(b *bld, o Opt) {
	w, d := int32(20+o.Size*6), int32(16+o.Size*4)
	b.fill(0, 0, 0, w, 0, d, "grass_block")
	b.walls(0, 1, 0, w, 1, d, "stone_bricks*3|mossy_stone_bricks")
	b.walls(0, 2, 0, w, 3, d, "bamboo_fence")
	for x := int32(0); x <= w; x += 4 {
		for _, z := range []int32{0, d} {
			b.post(x, z, 2, 4, "stripped_dark_oak_log")
		}
	}
	for z := int32(0); z <= d; z += 4 {
		for _, x := range []int32{0, w} {
			b.post(x, z, 2, 4, "stripped_dark_oak_log")
		}
	}
	b.walls(0, 4, 0, w, 4, d, "deepslate_tile_slab")
	// the gate
	m := w / 2
	b.fill(m-1, 1, d, m+1, 4, d, "air")
	b.set(m, 0, d, "stone_bricks")
	b.fill(m-2, 1, d, m-2, 5, d, "stripped_dark_oak_log")
	b.fill(m+2, 1, d, m+2, 5, d, "stripped_dark_oak_log")
	b.beam(m-3, 6, d, m+3, d, "dark_oak_log")
	b.pitched(m-3, d-1, m+3, d+1, 7, "x", "deepslate_tile", "dark_oak", "", 1, 0)
	b.hang(m, 6, d, 0)
	// raked gravel, ringing round the rocks like ripples
	rocks := [][3]float64{{5, 5, 2.1}, {9.5, 8, 1.3}, {4.5, 10.5, 1.5}}
	gx := w*3/5 - 1
	for x := int32(2); x <= gx; x++ {
		for z := int32(2); z <= d-3; z++ {
			q := 99.0
			for _, r := range rocks {
				q = min(q, math.Hypot(float64(x)-r[0], float64(z)-r[1])-r[2])
			}
			s := "white_concrete_powder"
			if q > 1.7 && z%2 == 0 {
				s = "light_gray_concrete_powder"
			}
			b.set(x, 0, z, s)
		}
	}
	b.walls(1, 0, 1, gx+1, 0, d-2, "stone_bricks*3|andesite")
	for i, r := range rocks {
		b.boulder(r[0], .4, r[1], r[2], []float64{3.2, 1.6, 2}[i], r[2]*.85, "stone*3|andesite*2|mossy_cobblestone")
		b.disc(r[0], 0, r[1], r[2]+.3, r[2]+.3, 0, "moss_block")
		for a := -3.0; a <= 3; a++ {
			for c := -3.0; c <= 3; c++ {
				X, Z := int32(r[0]+a), int32(r[1]+c)
				if y, ok := b.surface(X, Z); ok && y > 0 && b.rnd(X, 51, Z) < .4 && math.Hypot(a, c) < r[2]+1 {
					b.set(X, y+1, Z, "moss_carpet")
				}
			}
		}
	}
	// the pond, with a red bridge over it
	px, pz := float64(gx+w)/2+1, float64(d)*.42
	rx, rz := float64(w-gx)/2-1.6, float64(d)*.34
	b.disc(px, 0, pz, rx+.8, rz+.8, 0, "stone*2|mossy_cobblestone*2|andesite|moss_block")
	b.disc(px, -1, pz, rx+.8, rz+.8, 0, "stone")
	b.disc(px, 0, pz, rx, rz, 0, "water")
	b.disc(px, -1, pz, rx-1, rz-1, 0, "water")
	b.disc(px, -2, pz, rx, rz, 0, "gravel*2|sand|clay")
	bz := int32(pz)
	x1, x2 := int32(px-rx)-1, int32(px+rx)+1
	for x := x1; x <= x2; x++ {
		e := min(x-x1, x2-x)
		for z := bz; z <= bz+1; z++ {
			switch e {
			case 0:
				f := "east"
				if x == x2 {
					f = "west"
				}
				b.set(x, 1, z, "mangrove_stairs[facing="+f+"]")
			default:
				b.set(x, 1, z, "mangrove_planks")
				if e > 1 {
					b.set(x, 1, z, "mangrove_slab[type=top]")
				}
			}
			for y := int32(2); y < 5; y++ {
				b.set(x, y, z, "air")
			}
		}
		if e > 0 && e%2 == 1 {
			b.set(x, 2, bz-1, "mangrove_fence")
			b.set(x, 1, bz-1, "mangrove_fence")
			b.set(x, 2, bz+2, "mangrove_fence")
			b.set(x, 1, bz+2, "mangrove_fence")
		} else if e > 0 {
			b.set(x, 2, bz-1, "mangrove_fence")
			b.set(x, 2, bz+2, "mangrove_fence")
			b.set(x, 1, bz-1, "mangrove_slab[type=top]")
			b.set(x, 1, bz+2, "mangrove_slab[type=top]")
		}
	}
	for i := int32(0); i < 9; i++ {
		X, Z := int32(px-rx+b.rnd(i, 52, 1)*rx*2), int32(pz-rz+b.rnd(i, 53, 1)*rz*2)
		if b.nameAt(X, 0, Z) == "water" && b.empty(X, 1, Z) {
			b.set(X, 1, Z, "lily_pad")
		}
	}
	// stepping stones from the gate, a maple, bamboo and lanterns
	b.path([][3]int32{{m, 0, d - 1}, {m, 0, d - 1}}, "stone_bricks", 3, false)
	for i := int32(0); i < w-gx; i += 1 {
		if i%2 == 0 {
			b.set(m+1+i, 0, d-2-(i/5), "smooth_stone|polished_andesite")
		}
	}
	b.tree("cherry", w-4, 0, d-3, 0)
	b.at(gx+3, 0, 2, 0, func() { lampPost(b, 2) })
	b.at(w-2, 0, d-2, 0, func() { lampPost(b, 2) })
	for i := int32(0); i < 9; i++ {
		x := w - 2 - i%5
		if z := 2 + i/5; b.empty(x, 1, z) && soil(b.nameAt(x, 0, z)) && i%2 == 0 {
			h := 4 + int32(b.rnd(x, 54, z)*4)
			for y := int32(1); y <= h; y++ {
				l := "none"
				if y > h-2 {
					l = "large"
				} else if y > h-4 {
					l = "small"
				}
				b.set(x, y, z, "bamboo[age=1,leaves="+l+"]")
			}
		}
	}
	b.scatter(gx+2, 1, w-1, d-1, "fern*2|short_grass*2|pink_petals[flower_amount=4]*3|azalea", .34)
}

func jetty(b *bld, o Opt) {
	l := int32(12 + o.Size*6)
	wood := []string{"spruce", "oak", "dark_oak"}[o.Style]
	for x := int32(-3); x <= 17; x++ { // the water it stands in, scooped out of the shore
		for z := int32(-3); z <= l; z++ {
			e := math.Hypot(float64(x-7)/11.2, float64(z-l*2/5)/(float64(l)*.62)) + (b.noise(float64(x), float64(z), 5, 160)-.5)*.3
			if e < 1 {
				b.set(x, 0, z, "water")
				b.set(x, -1, z, "water")
				b.set(x, -2, z, "sand*2|gravel|clay")
				if e > .85 {
					b.set(x, -1, z, "sand*2|gravel")
				}
			} else if e < 1.22 {
				b.set(x, 0, z, "sand*3|gravel|grass_block")
			}
		}
	}
	for z := int32(2); z <= l; z++ {
		for x := int32(6); x <= 8; x++ {
			b.set(x, 1, z, wood+"_slab")
		}
		if (z-2)%4 == 0 {
			for _, x := range []int32{5, 9} {
				for y := int32(-2); y <= 1; y++ {
					b.set(x, y, z, "stripped_"+wood+"_log")
				}
				b.set(x, 2, z, wood+"_fence")
			}
			b.beam(5, 0, z, 9, z, wood+"_log")
		}
	}
	for x := int32(3); x <= 11; x++ { // the landing stage at the end
		for z := int32(2); z <= 4; z++ {
			b.set(x, 1, z, wood+"_slab")
		}
	}
	for _, x := range []int32{3, 11} {
		for y := int32(-2); y <= 1; y++ {
			b.set(x, y, 2, "stripped_"+wood+"_log")
			b.set(x, y, 4, "stripped_"+wood+"_log")
		}
		b.set(x, 2, 2, wood+"_fence")
		b.set(x, 2, 4, wood+"_fence")
	}
	b.post(3, 2, 2, 4, wood+"_fence")
	b.set(3, 5, 2, "lantern[hanging=false]")
	b.set(10, 2, 2, "barrel[facing=up]")
	b.set(9, 2, 2, "barrel[facing=north]")
	b.set(10, 3, 2, "barrel[facing=up]")
	b.set(4, 2, 2, "composter")
	// a rowing boat tied up alongside
	bx, bz := int32(11), l/2-1
	for z := int32(0); z < 5; z++ {
		b.set(bx, 0, bz+z, wood+"_slab[type=top]")
		b.set(bx+1, 0, bz+z, wood+"_slab[type=top]")
		b.set(bx-1, 1, bz+z, wood+"_trapdoor[facing=east,half=bottom,open=true]")
		b.set(bx+2, 1, bz+z, wood+"_trapdoor[facing=west,half=bottom,open=true]")
	}
	b.set(bx, 1, bz-1, wood+"_stairs[facing=north]")
	b.set(bx+1, 1, bz-1, wood+"_stairs[facing=north]")
	b.set(bx, 1, bz+5, wood+"_stairs[facing=south]")
	b.set(bx+1, 1, bz+5, wood+"_stairs[facing=south]")
	b.set(bx, 1, bz+1, wood+"_slab")
	b.set(bx+1, 1, bz+1, wood+"_slab")
	b.set(bx, 1, bz+3, "barrel[facing=up]")
	for i := int32(0); i < 12; i++ {
		x, z := int32(b.rnd(i, 55, 1)*15), int32(b.rnd(i, 56, 1)*float64(l))
		if b.nameAt(x, 0, z) == "water" && b.empty(x, 1, z) && (x < 4 || x > 13) {
			b.set(x, 1, z, "lily_pad")
		} else if g := b.nameAt(x, 0, z); (g == "sand" || g == "grass_block") && b.empty(x, 1, z) && b.nameAt(x+1, 0, z) == "water" {
			b.set(x, 1, z, "sugar_cane")
			b.set(x, 2, z, "sugar_cane")
		}
	}
}

func beeGarden(b *bld, o Opt) {
	n := int32(12 + o.Size*4)
	wood := []string{"oak", "birch", "cherry"}[o.Style]
	b.fill(0, 0, 0, n, 0, n, "grass_block")
	b.walls(0, 1, 0, n, 1, n, "cobblestone*3|mossy_cobblestone*2|stone")
	for i := int32(0); i <= n; i++ {
		for _, q := range [][2]int32{{i, 0}, {i, n}, {0, i}, {n, i}} {
			if b.rnd(q[0], 57, q[1]) < .4 {
				b.set(q[0], 2, q[1], "cobblestone_slab|mossy_cobblestone_slab")
			}
		}
	}
	m := n / 2
	b.fill(m-1, 1, n, m+1, 2, n, "air")
	b.fill(m-1, 0, n, m+1, 0, n, "dirt_path")
	for _, x := range []int32{m - 2, m + 2} { // an arch over the way in
		b.post(x, n, 1, 4, "stripped_"+wood+"_log")
	}
	b.beam(m-2, 5, n, m+2, n, "stripped_"+wood+"_log")
	b.fill(m-2, 6, n, m+2, 6, n, "flowering_azalea_leaves*2|azalea_leaves")
	b.set(m-1, 5, n+1, "azalea_leaves")
	b.set(m+2, 4, n+1, "flowering_azalea_leaves")
	b.hang(m, 5, n, 0)
	b.path([][3]int32{{m, 0, n}, {m, 0, m}, {m - 2, 0, 3}}, "dirt_path*4|coarse_dirt|gravel", 3, true)
	for i := int32(0); i < 3+int32(o.Size); i++ { // hives on stands, each with a little roof
		x, z := 2+i*3, int32(3)
		if x > n-3 {
			break
		}
		b.set(x, 1, z, wood+"_fence")
		b.set(x, 2, z, "beehive[facing=south,honey_level="+string(rune('0'+(i*2)%6))+"]")
		b.set(x, 3, z, wood+"_slab")
		b.reserve[[2]int32{b.ox + x, b.oz + z}] = true
	}
	b.tree(wood, n-3, 0, 4, 0)
	b.set(n-2, 4, 4, "bee_nest[facing=east,honey_level=5]")
	b.set(n-3, 4, 4, wood+"_log")
	b.table(2, 1, n-3, 3, n-3, wood, wood, false)
	b.set(2, 2, n-3, "honey_block")
	b.set(3, 2, n-3, "candle[candles=3,lit=true]")
	b.set(n-2, 1, n-2, "barrel[facing=up]")
	b.set(n-2, 2, n-2, "lantern[hanging=false]")
	b.set(n-3, 1, n-2, "honeycomb_block")
	for x := int32(1); x < n; x++ { // flowers in drifts
		for z := int32(1); z < n; z++ {
			if !b.empty(x, 1, z) || !b.empty(x, 2, z) || b.nameAt(x, 0, z) != "grass_block" || b.rnd(x, 58, z) > .68 {
				continue
			}
			q := []string{"cornflower", "oxeye_daisy", "poppy", "allium", "dandelion", "azure_bluet", "pink_tulip", "orange_tulip"}
			v := b.fbm(float64(x), float64(z), 6, 59)
			b.set(x, 1, z, q[max(0, min(7, int32((v-.2)/.6*8)))])
		}
	}
}
