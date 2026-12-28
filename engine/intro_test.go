package main

import (
	"math"
	"os"
	"testing"
)

// TestIntroScenes writes the block scenes on the first-launch screens for tools/intro.py to draw: RAY=file SCENE=wifi
func TestIntroScenes(t *testing.T) {
	file := os.Getenv("RAY")
	if file == "" || os.Getenv("SCENE") == "" {
		t.Skip()
	}
	b := newBld(os.Getenv("SCENE"), 5)
	b.calm = true
	map[string]func(*bld){"brickie": brickieScene, "wifi": wifiScene, "world": worldScene, "done": doneScene}[b.v.Name](b)
	m, err := b.finish()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, m.forRay(10), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Log("SIZE", b.v.Name, m.W, m.H, m.D, m.Ground)
}

// island is a piece of land hanging in the sky, its grass at y.
func island(b *bld, cx, cz, rx, rz float64, y int32, deep float64) {
	for x := int32(cx - rx - 2); x <= int32(cx+rx+2); x++ {
		for z := int32(cz - rz - 2); z <= int32(cz+rz+2); z++ {
			dx, dz := (float64(x)-cx)/rx, (float64(z)-cz)/rz
			d := math.Hypot(dx, dz) + .16*(b.noise(float64(x), float64(z), 5, 71)-.5)
			if d > 1 {
				continue
			}
			n := int32(1.5 + deep*math.Pow(1-d, .62)*(.55+.75*b.noise(float64(x), float64(z), 4, 72)))
			b.set(x, y, z, "grass_block")
			for k := int32(1); k <= n; k++ {
				m := "stone*5|andesite*2|cobblestone"
				if k <= 2 {
					m = "dirt*4|coarse_dirt"
				}
				b.set(x, y-k, z, m)
			}
			if r := b.rnd(x, 73, z); r > .86 && b.rnd(x, 74, z) > .3 && d < .93 {
				b.set(x, y+1, z, pick(b.rnd(x, 75, z), "short_grass", "short_grass", "poppy", "dandelion", "oxeye_daisy", "cornflower", "short_grass"))
			}
		}
	}
}

// brickieFigure is the builder himself: a body of bricks, a hard hat and a high-vis vest. He faces south and reaches east.
func brickieFigure(b *bld) {
	for _, x := range []int32{3, 7} {
		b.fill(x, 0, 1, x+2, 5, 3, "light_blue_terracotta")
		b.fill(x, 0, 1, x+2, 1, 4, "gray_concrete")
	}
	b.fill(6, 2, 1, 6, 5, 3, "blue_terracotta")
	b.fill(3, 6, 1, 9, 12, 4, "orange_concrete")
	b.fill(3, 8, 1, 9, 8, 4, "yellow_concrete")
	b.fill(4, 9, 4, 4, 12, 4, "yellow_concrete")
	b.fill(8, 9, 4, 8, 12, 4, "yellow_concrete")
	b.fill(3, 6, 1, 9, 6, 4, "brown_terracotta")
	b.set(6, 6, 4, "yellow_concrete")
	// one arm at his side, the other holding a block up to the house
	b.fill(1, 6, 2, 2, 12, 4, "orange_concrete")
	b.fill(1, 8, 2, 2, 8, 4, "yellow_concrete")
	b.fill(1, 4, 2, 2, 6, 4, "bricks")
	b.fill(10, 11, 2, 13, 12, 4, "orange_concrete")
	b.fill(12, 11, 2, 12, 12, 4, "yellow_concrete")
	b.fill(14, 11, 2, 15, 12, 4, "bricks")
	b.fill(14, 13, 2, 16, 15, 4, "gold_block")
	// his face
	b.fill(3, 13, 0, 9, 18, 5, "bricks")
	for _, x := range []int32{4, 7} {
		b.fill(x, 15, 5, x+1, 16, 5, "white_concrete")
		b.fill(x+1, 15, 5, x+1, 16, 5, "black_concrete")
	}
	b.fill(5, 13, 5, 7, 13, 5, "white_concrete")
	b.set(4, 14, 5, "white_concrete")
	b.set(8, 14, 5, "white_concrete")
	b.fill(2, 18, 0, 10, 18, 7, "yellow_concrete") // the brim
	b.fill(3, 18, 0, 9, 20, 5, "yellow_concrete")
	b.fill(4, 21, 1, 8, 21, 4, "yellow_concrete")
	b.fill(6, 19, 0, 6, 21, 5, "yellow_terracotta")
}

func brickieScene(b *bld) {
	const G = 24
	island(b, 25, 13, 26, 14, G, 18)
	// a house he's halfway through: finished at the far end, still low at his
	p := findPreset("farmhouse")
	b.at(22, G, 2, 0, func() {
		p.Build(b, p.options(0, "", 0))
		for x := int32(-3); x <= 26; x++ {
			for z := int32(-4); z <= 22; z++ {
				for y := int32(1); y <= 26; y++ {
					if y > max(3, 2*x-2)+int32(b.hash(x, 7, z)%2) {
						b.set(x, y, z, "air")
					}
				}
			}
		}
	})
	b.at(3, G+1, 11, 0, func() { brickieFigure(b) })
	for i, q := range [][3]int32{{1, 19, 0}, {2, 19, 0}, {1, 20, 0}, {2, 20, 0}, {1, 19, 1}, {2, 20, 1}, {1, 20, 1}} { // bricks and planks to hand
		b.set(q[0]+4, G+1+q[2], q[1], []string{"bricks", "bricks", "spruce_planks", "bricks", "bricks", "bricks", "spruce_planks"}[i])
	}
}

func wifiScene(b *bld) {
	const G = 24
	island(b, 24, 10, 26, 11, G, 17)
	b.at(4, G+1, 9, 0, func() { // a phone, showing a map
		b.fill(0, 0, 0, 10, 20, 1, "black_concrete")
		b.fill(1, 2, 1, 9, 18, 1, "lime_concrete")
		for x := int32(1); x <= 9; x++ {
			for y := int32(2); y <= 18; y++ {
				v := b.noise(float64(x), float64(y), 5, 31)
				r := math.Abs(float64(x) - 5 - 2.4*math.Sin(float64(y)*.42))
				c := "lime_terracotta"
				if v > .56 {
					c = "green_concrete"
				}
				if r < 1 {
					c = "light_blue_concrete"
				}
				b.set(x, y, 1, c)
			}
		}
		b.fill(1, 2, 1, 9, 4, 1, "cyan_terracotta")
		b.fill(2, 3, 1, 8, 3, 1, "yellow_concrete")
		b.fill(4, 11, 1, 6, 13, 1, "yellow_concrete")
		b.set(5, 12, 1, "orange_concrete")
		b.fill(4, 20, 1, 6, 20, 1, "gray_concrete")
	})
	b.at(22, G+1, 8, 0, func() { // a television and a console
		b.fill(0, 5, 0, 22, 18, 1, "black_concrete")
		b.fill(1, 6, 1, 21, 17, 1, "light_blue_concrete")
		for x := int32(1); x <= 21; x++ {
			g := 9 + int32(2.2*math.Sin(float64(x)*.35))
			b.fill(x, 6, 1, x, g, 1, "lime_concrete")
			b.fill(x, 6, 1, x, g-2, 1, "brown_terracotta")
		}
		b.fill(17, 14, 1, 18, 15, 1, "yellow_concrete")
		b.fill(5, 10, 1, 9, 13, 1, "stone_bricks") // a little castle on the screen
		b.set(5, 14, 1, "stone_bricks")
		b.set(7, 14, 1, "stone_bricks")
		b.set(9, 14, 1, "stone_bricks")
		b.fill(7, 10, 1, 7, 11, 1, "dark_oak_planks")
		b.fill(9, 3, 0, 13, 4, 1, "gray_concrete")
		b.fill(1, 0, -1, 21, 2, 4, "stripped_oak_wood")
		b.fill(1, 2, -1, 21, 2, 4, "oak_planks")
		b.fill(4, 3, 1, 9, 4, 4, "black_concrete")
		b.set(8, 3, 4, "verdant_froglight")
	})
	// the signal between them
	cx, cy := 17.5, float64(G+17)
	for x := int32(2); x <= 34; x++ {
		for y := int32(G + 14); y <= G+40; y++ {
			dx, dy := float64(x)-cx, float64(y)-cy
			d, a := math.Hypot(dx, dy), math.Atan2(dy, math.Abs(dx))
			if a > .72 && (math.Abs(d-6) < .8 || math.Abs(d-11) < .8 || math.Abs(d-16) < .8) || d < 1.7 {
				b.set(x, y, 9, "sea_lantern")
			}
		}
	}
}

// worldScene is MapDrop's own sign: the arrow and the pad a map lands on.
func worldScene(b *bld) {
	const G = 22
	island(b, 24, 15, 25, 16, G, 14)
	b.disc(24, G+1, 15, 26, 17, 0, "air")
	b.fill(13, G, 5, 35, G, 25, "stone_bricks*3|polished_andesite")
	b.fill(15, G, 7, 33, G, 23, "blue_concrete")
	b.fill(16, G, 8, 32, G, 22, "light_blue_concrete")
	b.fill(19, G, 11, 29, G, 19, "blue_concrete")
	b.fill(20, G, 12, 28, G, 18, "light_blue_concrete")
	half := func(y int32) int32 { // of the arrow, from its point up
		if y < 8 {
			return y
		}
		return 3
	}
	for y := int32(0); y <= 16; y++ {
		for x := -half(y); x <= half(y); x++ {
			edge := y == 16 || y == 7 && abs(x) > 2 || abs(x) >= half(y)-0 || y == 0
			c := "light_blue_concrete"
			if edge {
				c = "blue_concrete"
			}
			b.fill(24+x, G+5+y, 14, 24+x, G+5+y, 16, c)
		}
	}
	for i, q := range [][2]int32{{4, 12}, {11, 27}, {43, 9}, {45, 18}, {8, 6}, {40, 25}} {
		b.tree(pick(float64(i%3)/3, "oak", "birch", "oak"), q[0], G+1, q[1], 0)
	}
}

// doneScene is the house again, finished, with Brickie pleased about it.
func doneScene(b *bld) {
	const G = 24
	island(b, 25, 13, 26, 14, G, 18)
	p := findPreset("farmhouse")
	b.at(22, G, 2, 0, func() { p.Build(b, p.options(0, "", 0)) })
	b.at(4, G+1, 11, 0, func() {
		brickieFigure(b)
		b.fill(10, 11, 2, 16, 15, 4, "air") // both arms up
		b.fill(1, 4, 2, 2, 12, 4, "air")
		for i, x := range []int32{1, -1, -2, 10, 12, 13} { // stepping out as they go up
			k := int32(i % 3)
			b.fill(x, 11+2*k, 2, x+1, 12+2*k, 4, pick(float64(k)/3, "orange_concrete", "orange_concrete", "yellow_concrete"))
			b.fill(x, 13, 2, x+1, 13, 4, map[bool]string{true: "orange_concrete"}[k == 1])
		}
		b.fill(-3, 17, 2, -2, 18, 4, "bricks")
		b.fill(14, 17, 2, 15, 18, 4, "bricks")
	})
	b.tree("oak", 47, G+1, 22, 0)
}
