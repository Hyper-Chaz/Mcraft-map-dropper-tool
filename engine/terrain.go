package main

import (
	"math"
	"strings"
)

// Biome terrain: hills, water, trees and plants in the look of a biome. It slopes back to flat ground at its edges, so
// it can sit in the middle of a flat world. Commands can't change the game's own biome, so grass colour and weather stay.

type grove struct {
	kind string
	size int32
	per  float64 // trees per 1000 blocks of ground
}

type biome struct {
	ID, Name string
	top      string
	under    string
	core     string // deep inside hills
	amp      float64
	scale    float64
	sharp    float64 // over 1 makes flats with peaks
	water    float64 // share of the ground that's under water
	liquid   string
	bed      string
	shore    string
	trees    []grove
	plants   string
	density  float64
	rocks    string
	rockPer  float64
	snowAt   int32 // height where snow starts, 0 for never
	kind     string
	wild     *wild // for natural land, which has its own ways of doing all this
}

var biomes = []biome{
	{ID: "plains", Name: "Plains", top: "grass_block", under: "dirt", core: "stone", amp: 5, scale: 46, sharp: 1.2, water: .07, trees: []grove{{"oak", 1, 1.2}, {"bush", 0, 1.5}}, plants: "short_grass*14|tall_grass*2|poppy|dandelion*2|cornflower|oxeye_daisy|azure_bluet", density: .22, rocks: "stone|andesite|cobblestone", rockPer: .4},
	{ID: "forest", Name: "Oak forest", top: "grass_block*12|podzol", under: "dirt", core: "stone", amp: 8, scale: 40, sharp: 1.1, water: .04, trees: []grove{{"oak", 1, 7}, {"oak", 0, 6}, {"birch", 0, 3}, {"bush", 1, 3}}, plants: "short_grass*12|fern*3|lily_of_the_valley|poppy|leaf_litter*2", density: .28, rocks: "mossy_cobblestone|stone|andesite", rockPer: 1},
	{ID: "birch_forest", Name: "Birch forest", top: "grass_block", under: "dirt", core: "stone", amp: 7, scale: 42, sharp: 1.1, water: .05, trees: []grove{{"birch", 1, 9}, {"birch", 0, 6}}, plants: "short_grass*12|lily_of_the_valley|wildflowers*3|dandelion", density: .26, rocks: "diorite|stone", rockPer: .7},
	{ID: "dark_forest", Name: "Dark forest", top: "grass_block*6|podzol*2|moss_block", under: "dirt", core: "stone", amp: 7, scale: 38, sharp: 1.1, water: .03, trees: []grove{{"dark_oak", 2, 9}, {"dark_oak", 1, 7}, {"mushroom", 0, 1.2}}, plants: "short_grass*8|fern*4|brown_mushroom|red_mushroom|leaf_litter*3", density: .25, rocks: "mossy_cobblestone|cobblestone", rockPer: 1.2},
	{ID: "meadow", Name: "Flower meadow", top: "grass_block", under: "dirt", core: "stone", amp: 11, scale: 52, sharp: 1.4, water: .05, trees: []grove{{"oak", 1, .8}, {"azalea", 0, 1}}, plants: "short_grass*8|allium*2|cornflower*2|poppy*2|oxeye_daisy*2|azure_bluet|dandelion*2|pink_tulip|orange_tulip|lilac|peony", density: .42, rocks: "stone|calcite|andesite", rockPer: .8},
	{ID: "taiga", Name: "Spruce forest", top: "grass_block*4|podzol*3|coarse_dirt", under: "dirt", core: "stone", amp: 13, scale: 40, sharp: 1.3, water: .05, trees: []grove{{"spruce", 1, 8}, {"spruce", 0, 7}, {"spruce", 2, 2}}, plants: "fern*8|short_grass*4|large_fern*2|sweet_berry_bush[age=2]", density: .24, rocks: "mossy_cobblestone|stone", rockPer: 1.6},
	{ID: "snowy_taiga", Name: "Snowy forest", top: "snow_block", under: "dirt", core: "stone", amp: 14, scale: 40, sharp: 1.3, water: .06, liquid: "ice", trees: []grove{{"snowy_spruce", 1, 8}, {"snowy_spruce", 0, 7}, {"snowy_spruce", 2, 2}}, plants: "snow[layers=1]*4|snow[layers=2]*2|snow[layers=3]", density: .5, rocks: "stone|packed_ice", rockPer: 1},
	{ID: "mountains", Name: "Snowy mountains", top: "grass_block*3|stone|gravel", under: "stone", core: "stone*8|andesite|granite", amp: 54, scale: 58, sharp: 1.9, water: .04, trees: []grove{{"spruce", 1, 3}, {"spruce", 0, 4}}, plants: "short_grass*4|fern", density: .12, rocks: "stone|andesite", rockPer: 1, snowAt: 26},
	{ID: "cherry_grove", Name: "Cherry grove", top: "grass_block", under: "dirt", core: "stone", amp: 14, scale: 46, sharp: 1.3, water: .08, trees: []grove{{"cherry", 1, 5}, {"cherry", 2, 1.5}, {"cherry", 0, 2}}, plants: "pink_petals[flower_amount=4]*5|pink_petals[flower_amount=2]*3|short_grass*5", density: .45, rocks: "stone|calcite|diorite", rockPer: .8},
	{ID: "jungle", Name: "Jungle", top: "grass_block*8|moss_block|podzol", under: "dirt", core: "stone", amp: 14, scale: 36, sharp: 1.2, water: .1, trees: []grove{{"jungle", 2, 2.5}, {"jungle", 1, 6}, {"jungle", 0, 6}, {"bush", 1, 14}}, plants: "short_grass*8|fern*6|large_fern*2|melon*.3|blue_orchid", density: .42, rocks: "mossy_cobblestone|moss_block", rockPer: 1.6},
	{ID: "savanna", Name: "Savanna", top: "grass_block*9|coarse_dirt", under: "dirt", core: "stone", amp: 9, scale: 54, sharp: 1.5, water: .03, trees: []grove{{"acacia", 1, 2.4}, {"acacia", 0, 1.6}}, plants: "short_grass*10|tall_grass*5", density: .38, rocks: "granite|stone", rockPer: .8},
	{ID: "desert", Name: "Desert", top: "sand", under: "sandstone", core: "sandstone", amp: 11, scale: 44, sharp: 1.2, water: .012, bed: "sand", shore: "grass_block", trees: []grove{{"cactus", 1, 3.4}, {"palm", 0, .25}}, plants: "dead_bush", density: .012, rocks: "sandstone|smooth_sandstone", rockPer: .6},
	{ID: "badlands", Name: "Badlands", top: "red_sand", under: "terracotta", core: "terracotta", amp: 34, scale: 44, sharp: 1.5, water: 0, trees: []grove{{"dead", 0, .5}, {"cactus", 1, 1}}, plants: "dead_bush", density: .02, kind: "mesa"},
	{ID: "swamp", Name: "Swamp", top: "grass_block*5|mud*2|moss_block", under: "mud", core: "dirt", amp: 3, scale: 26, sharp: 1, water: .42, bed: "mud|clay*.3|dirt", trees: []grove{{"mangrove", 1, 3}, {"oak", 0, 3}, {"mushroom", 0, .6}}, plants: "short_grass*8|blue_orchid|fern*2|brown_mushroom", density: .26, kind: "lilies"},
	{ID: "island", Name: "Tropical island", top: "grass_block", under: "sand", core: "stone", amp: 13, scale: 60, sharp: 1.1, water: 0, bed: "sand", shore: "sand", trees: []grove{{"palm", 1, 3.5}, {"palm", 0, 3}, {"jungle", 0, 1.5}, {"bush", 1, 4}}, plants: "short_grass*8|fern*2|orange_tulip|red_tulip", density: .25, rocks: "stone|andesite", rockPer: .6, kind: "island"},
	{ID: "mushroom", Name: "Mushroom fields", top: "mycelium", under: "dirt", core: "stone", amp: 10, scale: 40, sharp: 1.2, water: .06, trees: []grove{{"mushroom", 1, 4}, {"mushroom", 0, 3}, {"mushroom", 2, 1}}, plants: "red_mushroom|brown_mushroom", density: .07},
	{ID: "nether", Name: "Nether wastes", top: "netherrack*12|soul_sand|gravel*.5", under: "netherrack", core: "netherrack*20|nether_quartz_ore", amp: 26, scale: 30, sharp: 1.5, water: .16, liquid: "lava", bed: "magma_block|netherrack", shore: "blackstone|basalt|magma_block", trees: []grove{{"glowstone", 0, 1}}, plants: "crimson_roots|red_mushroom*.4", density: .02, rocks: "blackstone|basalt", rockPer: 1.2},
	{ID: "crimson", Name: "Crimson forest", top: "crimson_nylium*10|netherrack", under: "netherrack", core: "netherrack", amp: 14, scale: 34, sharp: 1.3, water: .06, liquid: "lava", bed: "magma_block|netherrack", shore: "netherrack|nether_wart_block", trees: []grove{{"crimson", 1, 5}, {"crimson", 0, 4}}, plants: "crimson_roots*6|crimson_fungus|warped_fungus*.2", density: .3},
	{ID: "warped", Name: "Warped forest", top: "warped_nylium*10|netherrack", under: "netherrack", core: "netherrack", amp: 14, scale: 34, sharp: 1.3, water: .05, liquid: "lava", bed: "magma_block|netherrack", shore: "netherrack|warped_wart_block", trees: []grove{{"warped", 1, 5}, {"warped", 0, 4}}, plants: "warped_roots*6|nether_sprouts*5|warped_fungus", density: .34},
	{ID: "end", Name: "The End", top: "end_stone", under: "end_stone", core: "end_stone", amp: 12, scale: 40, sharp: 1.4, water: 0, trees: []grove{{"chorus", 1, 1.6}, {"pillar", 1, .25}}, density: 0},
}

func findBiome(s string) *biome {
	s = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", "_"))
	for i := range biomes {
		if biomes[i].ID == s || strings.ToLower(strings.ReplaceAll(biomes[i].Name, " ", "_")) == s {
			return &biomes[i]
		}
	}
	for _, a := range [][2]string{{"snowy_t", "snowy_taiga"}, {"snow", "mountains"}, {"mount", "mountains"}, {"peak", "mountains"}, {"hill", "meadow"}, {"cherry", "cherry_grove"}, {"mesa", "badlands"}, {"canyon", "badlands"}, {"beach", "island"}, {"ocean", "island"}, {"tropic", "island"}, {"mangrove", "swamp"}, {"mushroom", "mushroom"}, {"nether", "nether"}, {"flower", "meadow"}, {"birch", "birch_forest"}, {"dark", "dark_forest"}, {"spruce", "taiga"}, {"ice", "snowy_taiga"}, {"end", "end"}, {"wood", "forest"}, {"desert", "desert"}} {
		if strings.Contains(s, a[0]) {
			return findBiome(a[1])
		}
	}
	return nil
}

func (b *bld) noise(x, z, scale float64, salt int32) float64 {
	fx, fz := x/scale, z/scale
	ix, iz := math.Floor(fx), math.Floor(fz)
	u, w := fx-ix, fz-iz
	u, w = u*u*u*(u*(u*6-15)+10), w*w*w*(w*(w*6-15)+10)
	at := func(a, c float64) float64 { return b.rnd(int32(ix+a), 7919+salt, int32(iz+c)) }
	return (at(0, 0)*(1-u)+at(1, 0)*u)*(1-w) + (at(0, 1)*(1-u)+at(1, 1)*u)*w
}

func (b *bld) fbm(x, z, scale float64, salt int32) float64 {
	return b.noise(x, z, scale, salt)*.55 + b.noise(x, z, scale/2.1, salt+1)*.28 + b.noise(x, z, scale/4.3, salt+2)*.17
}

func smooth(a, c, x float64) float64 {
	t := max(0, min(1, (x-a)/(c-a)))
	return t * t * (3 - 2*t)
}

// land is the plan of a patch of terrain: every height and every tree, but no blocks yet. It's small, so a very big
// patch can be planned once and then laid a piece at a time.
type land struct {
	bi                 *biome
	x1, z1, w, d       int32
	hs                 []int32
	wet                []bool
	liquid, bed, shore string
	trees              []sprouting
	rocks              [][3]int32
	keep               map[[2]int32]bool // where nothing may grow
	snow               int32
	hills              float64
	bare               bool // no grass or flowers
	terra              *terra
}

type sprouting struct {
	kind          string
	x, y, z, size int32
}

// terrain covers a rectangle with a biome. hills scales its height. blendEdges slopes it to flat ground at the sides.
func (b *bld) terrain(name string, x1, z1, x2, z2 int32, hills float64, blendEdges bool) {
	l := b.layout(name, x1, z1, x2, z2, hills, blendEdges)
	b.lay(l, x1, z1, x2, z2)
}

func (b *bld) layout(name string, x1, z1, x2, z2 int32, hills float64, blendEdges bool) *land {
	bi := findBiome(name)
	if bi == nil {
		b.note("there's no biome called %q; plains was used", name)
		bi = &biomes[0]
	}
	hills = max(0, min(3, hills))
	w, d := x2-x1+1, z2-z1+1
	if bi.wild != nil {
		return b.wildLayout(bi, x1, z1, w, d, hills, blendEdges)
	}
	l := &land{bi: bi, x1: x1, z1: z1, w: w, d: d, liquid: bi.liquid, bed: bi.bed, shore: bi.shore, hills: hills, hs: make([]int32, w*d), wet: make([]bool, w*d)}
	if l.liquid == "" {
		l.liquid = "water"
	}
	if l.bed == "" {
		l.bed = "sand|gravel|clay*.4|dirt"
	}
	if l.shore == "" {
		l.shore = "sand|gravel*.4|grass_block"
	}
	hs, wet := l.hs, l.wet
	rim := min(14, float64(min(w, d))/4)
	// Land wider than 256 blocks gets a geography of its own: ranges, lowlands, and a river winding through a valley.
	broad, turns := max(w, d) > 256, int32(173)
	if broad {
		rim = min(34, float64(min(w, d))/5)
		for _, c := range bi.ID { // so two biomes side by side don't share a river
			turns = (turns*7 + c) & 0xffff
		}
	}
	cx, cz := float64(w-1)/2, float64(d-1)/2
	for z := int32(0); z < d; z++ {
		for x := int32(0); x < w; x++ {
			fx, fz := float64(x+x1), float64(z+z1)
			n := b.fbm(fx, fz, bi.scale, 0)
			n = smooth(.18, .86, n)
			h := math.Pow(n, bi.sharp) * bi.amp * hills
			river := 1.0
			if broad && bi.kind != "island" {
				r := math.Pow(smooth(.3, .7, b.fbm(fx, fz, 230, 150)), 1.3)
				h = h*(.3+1.35*r) + r*bi.amp*hills*.4
				if h > 90 { // very high peaks flatten off, so they stay inside the world
					h = 90 + 120*(1-math.Exp((90-h)/120))
				}
				if bi.water > 0 || bi.kind == "mesa" {
					gx, gz := fx+(b.fbm(fx, fz, 95, 171)-.5)*120, fz+(b.fbm(fx, fz, 95, 172)-.5)*120 // bends
					river = math.Abs(b.fbm(gx, gz, 330, turns) - .5)
					h *= smooth(.014, .1, river)
				}
			}
			e := 1.0
			if blendEdges {
				q := float64(min(x, z, w-1-x, d-1-z))
				e = smooth(0, rim, q+(b.noise(fx, fz, 9, 40)-.5)*5)
				if q == 0 {
					e = 0
				}
			}
			padded := b.padded(x+x1, z+z1)
			e *= smooth(1, 11, padded)
			switch bi.kind {
			case "mesa":
				if !broad {
					h = math.Pow(n, 1.2) * bi.amp * hills
				}
				step := 7.0
				k := math.Floor(h / step)
				h = (k + smooth(.55, .95, h/step-k)) * step
			case "island":
				coast, tall := 26.0, 1.0
				if broad {
					coast, tall = float64(min(w, d))/7, 1.9
				}
				r := math.Hypot((float64(x)-cx)/max(1, cx), (float64(z)-cz)/max(1, cz)) + (b.fbm(fx, fz, coast, 60)-.5)*.5
				h = (1 - smooth(.12, .74, r)) * (bi.amp*hills*tall*(.45+n*.7) + 2)
				if r > .7 {
					wet[z*w+x] = min(x, z, w-1-x, d-1-z) > 0 // sea right up to the edge
				}
				e = smooth(1, 11, padded)
				if padded < 4 {
					wet[z*w+x] = false
				}
			}
			h *= e
			i := z*w + x
			hs[i] = int32(math.Round(h))
			if bi.water > 0 && e > .6 {
				p := b.fbm(fx, fz, 24, 90)
				if p < .3+bi.water*.42 && hs[i] <= max(1, int32(bi.amp*.12)) {
					wet[i], hs[i] = true, 0
				}
			}
			if river < .017 && bi.water > 0 && padded > 5 && min(x, z, w-1-x, d-1-z) > 0 { // rivers run right to the edge
				wet[i], hs[i] = true, 0
			}
		}
	}
	// Trees and rocks go on a loose grid, so they never crowd each other.
	taken := make([]bool, w*d)
	for k := range b.reserve {
		if x, z := k[0]-b.ox-x1, k[1]-b.oz-z1; x >= 0 && z >= 0 && x < w && z < d {
			taken[z*w+x] = true
		}
	}
	if len(b.pads) > 0 { // nothing grows where a building is going to stand
		for z := int32(0); z < d; z++ {
			for x := int32(0); x < w; x++ {
				if b.padded(x+x1, z+z1) < 2 {
					b.reserve[[2]int32{b.ox + x + x1, b.oz + z + z1}] = true
					taken[z*w+x] = true
				}
			}
		}
	}
	l.keep = b.reserve
	plant := func(per float64, salt int32, gap int32, f func(x, y, z int32)) {
		if per <= 0 {
			return
		}
		cell := max(gap, int32(math.Round(math.Sqrt(1000/per))))
		for z := int32(0); z < d; z += cell {
			for x := int32(0); x < w; x += cell {
				px, pz := x+int32(b.rnd(x+x1, salt, z+z1)*float64(cell)), z+int32(b.rnd(x+x1, salt+1, z+z1)*float64(cell))
				if px < 4 || pz < 4 || px >= w-4 || pz >= d-4 || l.isWet(px, pz) || b.rnd(x+x1, salt+2, z+z1) > .9 {
					continue
				}
				if taken[pz*w+px] {
					continue
				}
				h := l.height(px, pz)
				if max(abs(h-l.height(px+1, pz)), abs(h-l.height(px-1, pz)), abs(h-l.height(px, pz+1)), abs(h-l.height(px, pz-1))) > 3 {
					continue
				}
				for a := -gap / 2; a <= gap/2; a++ {
					for c := -gap / 2; c <= gap/2; c++ {
						if X, Z := px+a, pz+c; X >= 0 && Z >= 0 && X < w && Z < d {
							taken[Z*w+X] = true
						}
					}
				}
				f(px+x1, h, pz+z1)
			}
		}
	}
	for i, g := range bi.trees {
		gap := int32(3 + g.size*2)
		if g.kind == "bush" || g.kind == "cactus" {
			gap = 2
		}
		plant(g.per, int32(200+i*10), gap, func(x, y, z int32) {
			if bi.snowAt > 0 && y > bi.snowAt+4 {
				return
			}
			if bi.kind == "island" && y <= 2 && g.kind != "palm" {
				return
			}
			l.trees = append(l.trees, sprouting{g.kind, x, y, z, g.size})
		})
	}
	clear(taken) // rocks may sit among the trees
	for k := range b.reserve {
		if x, z := k[0]-b.ox-x1, k[1]-b.oz-z1; x >= 0 && z >= 0 && x < w && z < d {
			taken[z*w+x] = true
		}
	}
	plant(bi.rockPer, 400, 4, func(x, y, z int32) {
		l.rocks = append(l.rocks, [3]int32{x, y, z})
		for a := int32(-2); a <= 2; a++ { // flowers keep clear of rocks
			for c := int32(-2); c <= 2; c++ {
				b.reserve[[2]int32{b.ox + x + a, b.oz + z + c}] = true
			}
		}
	})
	l.snow = int32(float64(bi.snowAt) * max(.4, hills))
	if broad {
		l.snow = l.snow * 3 / 2
	}
	return l
}

func (l *land) height(x, z int32) int32 {
	if x < 0 || z < 0 || x >= l.w || z >= l.d {
		return 0
	}
	return l.hs[z*l.w+x]
}

func (l *land) isWet(x, z int32) bool {
	return x >= 0 && z >= 0 && x < l.w && z < l.d && l.wet[z*l.w+x]
}

var mesaBands = []string{"terracotta", "orange_terracotta", "terracotta", "yellow_terracotta", "orange_terracotta", "white_terracotta", "terracotta", "red_terracotta", "brown_terracotta", "orange_terracotta", "light_gray_terracotta"}

// lay puts down the part of the land between two corners. Laid in pieces, it comes out the same as all at once.
func (b *bld) lay(l *land, ax, az, cx, cz int32) {
	if l.terra != nil {
		b.layWild(l, ax, az, cx, cz)
		return
	}
	bi, x1, z1 := l.bi, l.x1, l.z1
	ax, az, cx, cz = max(ax, x1), max(az, z1), min(cx, x1+l.w-1), min(cz, z1+l.d-1)
	// Water must be held in, so ground beside a pond is never lower than its surface.
	hidden, _, _ := strings.Cut(bi.core, "|")
	hidden, _, _ = strings.Cut(hidden, "*")
	for Z := az; Z <= cz; Z++ {
		for X := ax; X <= cx; X++ {
			x, z := X-x1, Z-z1
			h := l.height(x, z)
			if l.isWet(x, z) {
				deep := l.isWet(x-1, z) && l.isWet(x+1, z) && l.isWet(x, z-1) && l.isWet(x, z+1)
				b.set(X, -2, Z, l.bed)
				if deep || l.liquid == "ice" {
					b.set(X, -1, Z, strings.Replace(l.liquid, "ice", "water", 1))
				} else {
					b.set(X, -1, Z, l.bed)
				}
				b.set(X, 0, Z, l.liquid)
				if bi.kind == "lilies" && b.rnd(X, 61, Z) < .12 {
					b.set(X, 1, Z, "lily_pad")
				}
				continue
			}
			near := h <= 1 && (l.isWet(x-1, z) || l.isWet(x+1, z) || l.isWet(x, z-1) || l.isWet(x, z+1) || l.isWet(x-1, z-1) || l.isWet(x+1, z+1) || l.isWet(x+2, z) || l.isWet(x, z+2))
			low := min(l.height(x-1, z), l.height(x+1, z), l.height(x, z-1), l.height(x, z+1))
			steep := h - low
			if l.isWet(x-1, z) || l.isWet(x+1, z) || l.isWet(x, z-1) || l.isWet(x, z+1) {
				low = -3
			}
			for y := int32(-2); y < h-3; y++ {
				switch {
				case bi.kind == "mesa":
					b.set(X, y, Z, mesaBands[int(y+22)%len(mesaBands)])
				case y <= low: // nobody will ever see it, and one plain block builds far quicker than a blend
					b.set(X, y, Z, hidden)
				default:
					b.set(X, y, Z, bi.core)
				}
			}
			for y := max(-2, h-3); y < h; y++ {
				if bi.kind == "mesa" {
					b.set(X, y, Z, mesaBands[int(y+22)%len(mesaBands)])
				} else {
					b.set(X, y, Z, bi.under)
				}
			}
			top := bi.top
			switch {
			case near:
				top = l.shore
			case bi.kind == "mesa" && h > 6:
				top = mesaBands[int(h+22)%len(mesaBands)]
				if steep < 2 && h > 20 {
					top = "coarse_dirt*2|grass_block|orange_terracotta"
				}
			case bi.kind == "island" && h <= 3:
				top = "sand"
			case bi.snowAt > 0 && float64(h) > float64(bi.snowAt)*max(.4, l.hills)+(b.noise(float64(X), float64(Z), 11, 70)-.5)*10:
				top = "snow_block"
				if steep > 3 {
					top = "stone*3|snow_block"
				}
			case steep > 3 && bi.amp > 9 && top != "end_stone" && !strings.Contains(top, "nylium"):
				top = bi.core
			}
			b.set(X, h, Z, top)
		}
	}
	const reach = 18 // no tree is wider than this from its trunk
	for _, t := range l.trees {
		if t.x >= ax-reach && t.x <= cx+reach && t.z >= az-reach && t.z <= cz+reach {
			b.sprout(t.kind, t.x, t.y, t.z, t.size)
		}
	}
	for _, q := range l.rocks {
		if x, y, z := q[0], q[1], q[2]; x >= ax-4 && x <= cx+4 && z >= az-4 && z <= cz+4 {
			r := 1 + b.rnd(x, 3, z)*1.6
			b.ball(float64(x), float64(y), float64(z), r, r*.8, r*.9, 0, false, bi.rocks)
		}
	}
	if bi.density > 0 && bi.plants != "" && !l.bare {
		b.plants(l, max(ax, x1+1), max(az, z1+1), min(cx, x1+l.w-2), min(cz, z1+l.d-2))
	}
}

// sprout is tree plus the odd growths only terrain uses.
func (b *bld) sprout(kind string, x, y, z, size int32) {
	switch kind {
	case "cactus":
		for i := int32(1); i <= 1+int32(b.rnd(x, 8, z)*3); i++ {
			b.set(x, y+i, z, "cactus")
		}
	case "glowstone":
		b.ball(float64(x), float64(y+1), float64(z), 1.6, 1.3, 1.6, 0, false, "glowstone*3|shroomlight")
	case "crimson", "warped":
		h := 5 + size*4 + int32(b.rnd(x, 9, z)*4)
		for i := int32(1); i <= h; i++ {
			b.set(x, y+i, z, kind+"_stem")
		}
		wart := map[string]string{"crimson": "nether_wart_block", "warped": "warped_wart_block"}[kind]
		r := 2.3 + float64(size)
		for k := 0.0; k < 3+float64(size); k++ {
			b.disc(float64(x), float64(y+h+1)-k, float64(z), r+.6-math.Abs(k-1.5)*.4, r+.6-math.Abs(k-1.5)*.4, max(0, k*2), wart+"*14|shroomlight")
		}
		b.disc(float64(x), float64(y+h+2), float64(z), r-.9, r-.9, 0, wart)
	case "chorus":
		h := 5 + int32(b.rnd(x, 9, z)*6)
		for i := int32(1); i <= h; i++ {
			b.set(x, y+i, z, "purpur_pillar")
		}
		b.set(x, y+h+1, z, "chorus_flower")
		for i, q := range [][2]int32{{1, 0}, {-1, 0}, {0, 1}} {
			k := y + h - 2 - int32(i)
			b.set(x+q[0], k, z+q[1], "purpur_block")
			b.set(x+q[0]*2, k, z+q[1]*2, "purpur_block")
			b.set(x+q[0]*2, k+1, z+q[1]*2, "purpur_block")
			b.set(x+q[0]*2, k+2, z+q[1]*2, "chorus_flower")
		}
	case "pillar":
		b.cylinder(float64(x), float64(y), float64(z), 3, 3, 22+b.rnd(x, 9, z)*14, 0, "obsidian*14|crying_obsidian")
	default:
		b.tree(kind, x, y, z, size)
	}
}

func (b *bld) plants(l *land, x1, z1, x2, z2 int32) {
	m, density := parseMix(l.bi.plants), l.bi.density
	hs, wet, w, ox, oz, snow := l.hs, l.wet, l.w, l.x1, l.z1, l.snow
	for z := z1; z <= z2; z++ {
		for x := x1; x <= x2; x++ {
			i := (z-oz)*w + x - ox
			if wet[i] || l.keep[[2]int32{b.ox + x, b.oz + z}] || b.rnd(x+b.ox, 977, z+b.oz) >= density*(.45+1.1*b.noise(float64(x), float64(z), 13, 120)) {
				continue
			}
			y := hs[i]
			if snow > 0 && y >= snow-5 || !b.empty(x, y+1, z) || !b.empty(x, y+2, z) {
				continue
			}
			g := b.nameAt(x, y, z)
			if !soil(g) && g != "sand" && g != "red_sand" && g != "snow" && g != "netherrack" && g != "soul_sand" && !strings.HasSuffix(g, "terracotta") {
				continue
			}
			r, k := b.rnd(x+b.ox, 311, z+b.oz), 0
			for k < len(m.upTo)-1 && r >= m.upTo[k] {
				k++
			}
			n := m.names[k]
			base, _ := splitState(n)
			if (g == "sand" || g == "red_sand" || strings.HasSuffix(g, "terracotta")) != (base == "dead_bush") {
				continue
			}
			if isTall(base) {
				b.set(x, y+1, z, base+"[half=lower]")
				b.set(x, y+2, z, base+"[half=upper]")
			} else {
				b.set(x, y+1, z, n)
			}
		}
	}
}

// padded is how far a spot is from the nearest patch that has to stay level.
func (b *bld) padded(x, z int32) float64 {
	best := 99.0
	for _, p := range b.pads {
		dx, dz := max(p[0]-x, 0, x-p[2]), max(p[1]-z, 0, z-p[3])
		best = min(best, math.Hypot(float64(dx), float64(dz)))
	}
	return best
}
