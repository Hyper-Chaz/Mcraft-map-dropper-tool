package main

import "math"

// The natural lands themselves. Each says how its ground starts out before the rain gets to it, what it's made of, and
// what grows where.

func init() { biomes = append(biomes, naturalLand...) }

// ridge turns noise into sharp crests.
func (b *bld) ridge(x, z, scale float64, salt int32) float64 {
	return 1 - math.Abs(2*b.fbm(x, z, scale, salt)-1)*1.9
}

func pick(r float64, l ...string) string { return l[min(len(l)-1, int(r*float64(len(l))))] }

// drift gives one kind of flower to each part of a meadow, so they grow in patches.
func (t *terra) drift(s *spot, l ...string) string {
	n := t.b.fbm(float64(s.x), float64(s.z), 26, 96)
	return pick(max(0, min(.999, (n-.24)/.52)), l...)
}

// turf is grassland: mostly grass, with worn patches that follow the lie of the land instead of speckling it.
func (t *terra) turf(s *spot) string {
	switch {
	case s.patch > .69:
		return "coarse_dirt*2|grass_block"
	case s.patch < .27 && s.damp > .5:
		return "moss_block*3|grass_block"
	}
	return "grass_block"
}

// mould is a forest floor.
func (t *terra) mould(s *spot) string {
	switch {
	case s.patch > .6:
		return "podzol*5|coarse_dirt"
	case s.patch < .36:
		return "moss_block*4|grass_block*2"
	case s.patch < .44:
		return "grass_block*2|podzol"
	}
	return "grass_block"
}

func (t *terra) shore(s *spot) (string, bool) {
	if s.near < 1.3+2.2*(1-s.patch) && s.slope < .8 {
		if s.patch > .5 {
			return "gravel*3|coarse_dirt|sand", true
		}
		if s.patch > .4 {
			return "sand*3|gravel", true
		}
	}
	return "", false
}

// strata colours a cliff in level bands that rise and dip a little.
func (t *terra) strata(x, y, z int32, l []string) string {
	k := int(float64(y) + t.b.noise(float64(x), float64(z), 80, 97)*7)
	return l[(k%len(l)+len(l))%len(l)]
}

func thicket(f float64) func(*terra, *spot) float64 { // more where the wood is deep, and none on cliffs
	return func(t *terra, s *spot) float64 {
		if s.slope > 1.1 || s.near < 2 {
			return 0
		}
		return f * s.wood
	}
}

func glades(f float64) func(*terra, *spot) float64 {
	return func(t *terra, s *spot) float64 {
		if s.slope > 1 {
			return 0
		}
		return f * (1 - s.wood)
	}
}

func anywhere(f float64) func(*terra, *spot) float64 {
	return func(t *terra, s *spot) float64 { return f }
}

func waterside(f float64) func(*terra, *spot) float64 {
	return func(t *terra, s *spot) float64 {
		if s.near < 2.2 || s.near > 9 || s.slope > .7 {
			return 0
		}
		return f
	}
}

func below(line float64, g func(*terra, *spot) float64) func(*terra, *spot) float64 {
	return func(t *terra, s *spot) float64 {
		return g(t, s) * (1 - smooth(line-.12, line+.03, s.high+(s.patch-.5)*.16))
	}
}

// reedy is what grows in and beside slow water.
func reedy(s *spot, r float64) string {
	if s.near < 0 {
		if s.near > -4 && s.patch > .55 && r < .3 {
			return "lily_pad"
		}
		return ""
	}
	if s.near < 1.2 && s.patch < .47 && r < .5 {
		return "sugar_cane"
	}
	return ""
}

var redBands = []string{"red_sandstone", "red_sandstone", "smooth_red_sandstone", "orange_terracotta", "red_sandstone", "terracotta", "terracotta", "white_terracotta", "orange_terracotta", "red_sandstone", "cut_red_sandstone", "brown_terracotta", "terracotta", "orange_terracotta", "smooth_sandstone", "red_sandstone", "red_terracotta", "terracotta"}
var greyBands = []string{"stone", "stone", "stone*3|andesite", "andesite", "stone", "tuff*2|stone", "stone", "cobblestone*2|stone", "stone", "andesite*2|stone", "stone"}
var chalkBands = []string{"calcite", "calcite", "calcite*3|diorite", "calcite", "diorite*2|calcite", "calcite", "calcite", "calcite*4|smooth_sandstone", "calcite", "tuff*.4|calcite*3"}

var naturalLand = []biome{
	{ID: "ancient_woodland", Name: "Ancient woodland", wild: &wild{
		about: "Huge old oaks, mossy hollows, fallen trunks and streams that join into a lake",
		amp:   27, wear: 16, bite: .16, creep: .3, talus: .9, rough: 1.4, stream: 5200, wide: 1.05, bank: 4, lakes: .45, lakeR: 17,
		raw: func(t *terra, x, z float64) float64 {
			return .25 + t.b.fbm(x, z, 120, 1)*.75 + t.b.ridge(x, z, 60, 5)*.15
		},
		paint: func(t *terra, s *spot) (string, string, string) {
			if q, ok := t.shore(s); ok {
				return q, "dirt", "stone"
			}
			if s.steep > 3 || s.slope > 1.25 {
				return "stone*3|mossy_cobblestone*2|moss_block", "stone", "stone*5|mossy_cobblestone*2|andesite"
			}
			if s.wood > .3 {
				return t.mould(s), "dirt", "stone*4|mossy_cobblestone"
			}
			return t.turf(s), "dirt", "stone*4|mossy_cobblestone"
		},
		grow: func(t *terra, s *spot, r float64) string {
			if q := reedy(s, r); q != "" || s.near < 0 {
				return q
			}
			if s.wood > .35 {
				switch {
				case s.damp > .52 && r < .22:
					return "fern"
				case s.damp > .56 && r < .27:
					return "large_fern"
				case r > .72 && s.patch > .48:
					return "leaf_litter[segment_amount=4]*2|leaf_litter[segment_amount=2]"
				case r > .5 && r < .5+.35*s.damp*s.damp && s.patch < .42:
					return "lily_of_the_valley*3|white_tulip"
				case r > .45 && r < .5:
					return "short_grass"
				}
				return ""
			}
			switch {
			case r < .3:
				return "short_grass"
			case r < .36:
				return "tall_grass"
			case r < .47 && s.patch > .42:
				return t.drift(s, "cornflower", "oxeye_daisy", "poppy", "allium", "azure_bluet")
			}
			return ""
		},
		growth: []growth{
			{"oldoak", 1, 19, thicket(.95)}, {"oldoak", 3, 21, func(t *terra, s *spot) float64 { return thicket(.8)(t, s) * smooth(.45, .6, s.damp) }},
			{"oldoak", 0, 23, glades(.35)}, {"willow", 0, 12, waterside(.3)}, {"beech", 1, 8, thicket(.62)}, {"birch", 1, 9, glades(.12)}, {"beech", 0, 6, thicket(.4)},
			{"mossrock", 1, 15, thicket(.24)}, {"log", 0, 13, thicket(.34)}, {"stump", 0, 12, thicket(.25)}, {"snag", 0, 22, thicket(.3)}, {"tuft", 0, 26, thicket(.3)},
			{"shrub", 0, 6, thicket(.3)}, {"shrub", 1, 10, glades(.28)}, {"mossrock", 0, 9, thicket(.14)}, {"azaleashrub", 0, 16, thicket(.2)},
		}}},
	{ID: "river_valley", Name: "River valley", wild: &wild{
		about: "A wide river winding through water meadows, with wooded hills on both sides",
		amp:   44, wear: 18, bite: .14, creep: .4, talus: .85, rough: 1, stream: 7000, wide: 1, bank: 6, main: 9, loops: 1.25,
		raw: func(t *terra, x, z float64) float64 {
			q := t.fromLine(x, z) / (t.size * .42)
			return smooth(.1, 1, q)*(.62+t.b.fbm(x, z, 130, 1)*.7) + .05*t.b.fbm(x, z, 60, 5)
		},
		paint: func(t *terra, s *spot) (string, string, string) {
			if s.near < 2.6 && s.patch > .46 && s.h <= 2 {
				return "gravel*3|sand*2|coarse_dirt", "gravel", "stone"
			}
			if s.near < 2 && s.patch < .4 {
				return "sand*3|grass_block", "dirt", "stone"
			}
			if s.steep > 3 || s.slope > 1.2 {
				return "stone*2|coarse_dirt|grass_block", "dirt", "stone*4|andesite"
			}
			if s.wood > .5 && s.high > .16 {
				return t.mould(s), "dirt", "stone*4|andesite"
			}
			return t.turf(s), "dirt", "stone*4|andesite"
		},
		grow: func(t *terra, s *spot, r float64) string {
			if q := reedy(s, r); q != "" || s.near < 0 {
				return q
			}
			if s.wood > .5 && s.high > .16 {
				switch {
				case r < .13:
					return "fern"
				case r > .8 && s.patch > .45:
					return "leaf_litter[segment_amount=3]"
				}
				return ""
			}
			switch {
			case r < .32:
				return "short_grass"
			case r < .39:
				return "tall_grass"
			case r < .58 && s.patch > .44:
				return t.drift(s, "poppy", "oxeye_daisy", "dandelion", "cornflower", "allium", "azure_bluet", "pink_tulip")
			case r > .985:
				return pick(s.damp, "peony", "lilac", "rose_bush")
			}
			return ""
		},
		growth: []growth{
			{"willow", 1, 14, func(t *terra, s *spot) float64 { return waterside(.42)(t, s) }}, {"oldoak", 0, 34, func(t *terra, s *spot) float64 { return b2f(s.high < .3 && s.near > 8) * .4 }},
			{"beech", 1, 8, func(t *terra, s *spot) float64 { return thicket(.75)(t, s) * smooth(.08, .26, s.high) }}, {"oldoak", 1, 19, func(t *terra, s *spot) float64 { return thicket(.5)(t, s) * smooth(.1, .3, s.high) }},
			{"birch", 1, 7, waterside(.16)}, {"fir", 1, 7, func(t *terra, s *spot) float64 { return thicket(.7)(t, s) * smooth(.45, .75, s.high) }}, {"beech", 0, 6, func(t *terra, s *spot) float64 { return thicket(.42)(t, s) * smooth(.08, .26, s.high) }},
			{"shrub", 1, 9, glades(.16)}, {"shrub", 0, 7, thicket(.3)}, {"rock", 0, 17, anywhere(.2)}, {"log", 0, 19, thicket(.35)}, {"log", 0, 24, waterside(.35)},
		}}},
	{ID: "highlands", Name: "Highlands", wild: &wild{
		about: "Bare rocky tops over long lochs, with heather, burns and windblown pines",
		amp:   62, wear: 26, bite: .21, creep: .2, talus: 1.25, rough: 2.4, stream: 5200, wide: .95, bank: 3, lakes: .9, lakeR: 27,
		raw: func(t *terra, x, z float64) float64 {
			return .2 + t.b.fbm(x, z, 150, 1)*.7 + t.b.ridge(x, z, 95, 5)*.35
		},
		paint: func(t *terra, s *spot) (string, string, string) {
			rock := "stone*5|andesite*2|cobblestone|tuff"
			if q, ok := t.shore(s); ok {
				return q, "gravel", rock
			}
			if s.steep > 3 || s.slope > 1.2+.7*s.patch {
				return "stone*4|andesite*2|cobblestone|moss_block*.6", "stone", rock
			}
			if s.high > .6 && s.patch > .5 {
				return "stone*3|gravel|andesite|grass_block", "stone", rock
			}
			switch {
			case s.patch > .62:
				return "coarse_dirt*3|podzol|grass_block", "dirt", rock
			case s.damp > .57 && s.slope < .35:
				return "moss_block*3|grass_block|mud*.5", "dirt", rock
			}
			return "grass_block*7|podzol", "dirt", rock
		},
		grow: func(t *terra, s *spot, r float64) string {
			if q := reedy(s, r*2.5); q != "" || s.near < 0 {
				return q
			}
			heath := t.b.fbm(float64(s.x), float64(s.z), 34, 93)
			switch {
			case heath > .52 && s.high < .8 && r < .52: // heather
				return "allium*3|pink_petals[flower_amount=4]|short_grass"
			case heath < .4 && r < .34:
				return "fern*3|large_fern|short_grass"
			case r < .22:
				return "short_grass*3|tall_grass|bush"
			}
			return ""
		},
		growth: []growth{
			{"pine", 1, 10, func(t *terra, s *spot) float64 { return below(.5, thicket(.8))(t, s) }}, {"birch", 0, 9, func(t *terra, s *spot) float64 { return waterside(.22)(t, s) }},
			{"rock", 2, 23, anywhere(.42)}, {"rock", 1, 13, anywhere(.24)}, {"rock", 0, 7, func(t *terra, s *spot) float64 { return .1 + .3*smooth(.5, 1.1, s.slope) }},
			{"fir", 0, 8, below(.42, thicket(.35))}, {"snag", 0, 26, below(.5, thicket(.4))}, {"log", 1, 22, below(.45, thicket(.4))}, {"shrub", 0, 11, below(.5, glades(.14))},
		}}},
	{ID: "alpine", Name: "Alpine valleys", wild: &wild{
		about: "High snowy ridges, deep valleys, fir forest, flower meadows and cold lakes",
		amp:   118, wear: 34, bite: .17, creep: .16, talus: 1.3, rough: 3.2, stream: 6500, wide: 1, bank: 9, lakes: .45, lakeR: 24, thaw: .3,
		raw: func(t *terra, x, z float64) float64 {
			return .28 + t.b.fbm(x, z, 190, 1)*.62 + t.b.ridge(x, z, 130, 5)*.45
		},
		paint: func(t *terra, s *spot) (string, string, string) {
			rock := "stone*7|andesite*2|tuff|cobblestone"
			line := .5 + (s.patch-.5)*.2
			switch q, ok := t.shore(s); {
			case ok:
				return q, "gravel", rock
			case s.high > line && s.slope < 1.65+1.2*(s.high-line):
				return "snow_block", "snow_block", rock
			case s.high > line-.1 && s.slope < 1.2 && s.patch > .5:
				return "snow_block*2|stone|gravel", "stone", rock
			case s.steep > 3 || s.slope > 1.42:
				return "stone*5|andesite*2|cobblestone", "stone", rock
			case s.high > .36 && s.slope > .85 || s.high > .44: // scree and bare tops
				return "gravel*2|stone*2|andesite|coarse_dirt|grass_block", "gravel", rock
			case s.wood > .45 && s.high < .45:
				return "podzol*4|grass_block*2|coarse_dirt", "dirt", rock
			}
			return t.turf(s), "dirt", rock
		},
		grow: func(t *terra, s *spot, r float64) string {
			if s.near < 0 {
				return ""
			}
			switch {
			case s.high > .52:
				if s.slope < 1 && r < .3 {
					return "snow[layers=2]*2|snow[layers=1]*2|snow[layers=3]"
				}
				return ""
			case s.high > .42:
				return ""
			case s.wood > .45:
				if r < .14 {
					return "fern*3|sweet_berry_bush[age=2]*.4|short_grass"
				}
				return ""
			case r < .28:
				return "short_grass"
			case r < .5 && s.patch > .36:
				return t.drift(s, "cornflower", "oxeye_daisy", "dandelion", "azure_bluet", "allium", "poppy")
			}
			return ""
		},
		growth: []growth{
			{"fir", 2, 8, below(.34, thicket(.75))}, {"fir", 1, 6, below(.38, thicket(.72))}, {"fir", 0, 5, below(.43, thicket(.45))}, {"fir", 1, 15, below(.42, glades(.24))}, {"birch", 0, 9, func(t *terra, s *spot) float64 { return waterside(.2)(t, s) * b2f(s.high < .3) }},
			{"rock", 2, 25, func(t *terra, s *spot) float64 { return .35 * b2f(s.slope < 1) }}, {"rock", 1, 12, func(t *terra, s *spot) float64 { return .08 + .25*smooth(.35, .55, s.high)*b2f(s.high < .62) }}, {"log", 1, 19, below(.42, thicket(.4))}, {"sprucelet", 0, 9, below(.5, glades(.2))},
		}}},
	{ID: "redwoods", Name: "Giant redwoods", wild: &wild{
		about: "Trees over 40 blocks tall above ferns, creeks and great fallen trunks",
		amp:   32, wear: 18, bite: .18, creep: .3, talus: 1, rough: 1.6, stream: 5200, wide: 1, bank: 4, lakes: .2, lakeR: 15,
		raw: func(t *terra, x, z float64) float64 { return .2 + t.b.fbm(x, z, 125, 1)*.85 },
		paint: func(t *terra, s *spot) (string, string, string) {
			if q, ok := t.shore(s); ok {
				return q, "dirt", "stone"
			}
			if s.steep > 3 || s.slope > 1.3 {
				return "stone*2|mossy_cobblestone*2|moss_block", "stone", "stone*4|mossy_cobblestone*2|andesite"
			}
			switch {
			case s.patch > .56:
				return "podzol*6|coarse_dirt", "dirt", "stone*4|mossy_cobblestone"
			case s.patch < .38:
				return "moss_block*4|podzol", "dirt", "stone*4|mossy_cobblestone"
			}
			return "podzol*3|grass_block*2|rooted_dirt*.6", "dirt", "stone*4|mossy_cobblestone"
		},
		grow: func(t *terra, s *spot, r float64) string {
			if q := reedy(s, r*2); q != "" || s.near < 0 {
				return q
			}
			switch {
			case s.damp > .46 && r < .3:
				return "fern"
			case s.damp > .5 && r < .42:
				return "large_fern"
			case r < .12:
				return "fern*2|short_grass"
			case r > .96:
				return "brown_mushroom"
			case r > .82 && s.patch > .5:
				return "leaf_litter[segment_amount=3]"
			}
			return ""
		},
		growth: []growth{
			{"redwood", 1, 15, func(t *terra, s *spot) float64 {
				return b2f(s.near > 5 && s.slope < 1 && s.edge > 9) * (.3 + .6*s.wood)
			}},
			{"redwood", 0, 10, func(t *terra, s *spot) float64 {
				return b2f(s.near > 4 && s.slope < 1 && s.edge > 8) * (.18 + .45*s.wood)
			}},
			{"log", 3, 30, func(t *terra, s *spot) float64 { return .75 * b2f(s.slope < .5) }}, {"fir", 0, 8, anywhere(.16)}, {"treefern", 0, 9, func(t *terra, s *spot) float64 { return .4 * smooth(.45, .6, s.damp) }},
			{"stump", 2, 15, anywhere(.24)}, {"log", 3, 17, func(t *terra, s *spot) float64 { return .2 * b2f(s.slope < .6) }}, {"mossrock", 1, 15, anywhere(.26)}, {"mossrock", 0, 8, anywhere(.12)}, {"shrub", 0, 7, anywhere(.2)}, {"azaleashrub", 1, 15, glades(.3)}, {"sprucelet", 0, 9, anywhere(.13)},
		}}},
	{ID: "rainforest", Name: "Rainforest", wild: &wild{
		about: "Steep green hills, giant trees hung with vines, waterfalls and a brown river",
		amp:   58, wear: 26, bite: .2, creep: .2, talus: 1.7, rough: 2.4, stream: 4200, wide: 1.15, bank: 3, lakes: .3, lakeR: 15, main: 6, loops: 1.3, bed: "mud*3|clay|dirt|sand",
		raw: func(t *terra, x, z float64) float64 {
			return (.35 + t.b.fbm(x, z, 105, 1)*.8) * (.18 + .82*smooth(.06, .7, t.fromLine(x, z)/(t.size*.42)))
		},
		paint: func(t *terra, s *spot) (string, string, string) {
			rock := "stone*3|mossy_cobblestone*3|moss_block|andesite"
			if s.near < 2.4 && s.patch > .5 {
				return "mud*3|sand|clay", "dirt", rock
			}
			if s.steep > 4 || s.slope > 1.6 {
				return "moss_block*3|mossy_cobblestone*2|stone", "stone", rock
			}
			switch {
			case s.patch > .6:
				return "podzol*3|rooted_dirt|grass_block", "dirt", rock
			case s.patch < .36:
				return "moss_block*5|grass_block", "dirt", rock
			}
			return "grass_block", "dirt", rock
		},
		grow: func(t *terra, s *spot, r float64) string {
			if q := reedy(s, r); q != "" || s.near < 0 {
				return q
			}
			switch {
			case r < .24:
				return "fern*3|short_grass*2"
			case r < .36:
				return "large_fern*3|tall_grass"
			case r < .39:
				return t.drift(s, "blue_orchid", "red_tulip", "orange_tulip", "allium")
			case r < .392:
				return "melon"
			case r > .97:
				return "azalea*2|flowering_azalea"
			}
			return ""
		},
		growth: []growth{
			{"emergent", 1, 21, func(t *terra, s *spot) float64 { return .75 * b2f(s.slope < 1.2 && s.near > 4 && s.edge > 10) }}, {"rainforest", 2, 9, func(t *terra, s *spot) float64 { return .72 * b2f(s.slope < 1.5 && s.near > 2) }},
			{"bamboo", 0, 11, func(t *terra, s *spot) float64 { return .5 * smooth(.55, .64, s.damp) * b2f(s.slope < .9) }}, {"palm", 1, 10, waterside(.3)}, {"rainforest", 0, 6, func(t *terra, s *spot) float64 { return .55 * b2f(s.slope < 1.6 && s.near > 2) }},
			{"treefern", 0, 7, anywhere(.24)}, {"junglelet", 1, 7, anywhere(.4)}, {"mossrock", 1, 14, anywhere(.25)}, {"log", 0, 17, anywhere(.3)}, {"junglelet", 0, 5, anywhere(.28)}, {"azaleashrub", 1, 14, anywhere(.2)},
		}}},
	{ID: "wetland", Name: "Wetland", wild: &wild{
		about: "Winding channels, reed beds, willows, mud banks and lily pads",
		amp:   7, wear: 0, rough: .6, open: true, sea: "round", bed: "mud*3|clay|dirt",
		raw: func(t *terra, x, z float64) float64 {
			b := t.b
			q := min(x, z, t.W-1-x, t.D-1-z)
			wx, wz := x+(b.fbm(x, z, 60, 31)-.5)*70, z+(b.fbm(x, z, 60, 32)-.5)*70
			thin := math.Abs(b.fbm(wx, wz, 74, 33)-.5) * 3.4 // the channels
			pool := smooth(.52, .7, b.fbm(x, z, 48, 36)) * .5
			h := min(1, thin*1.4) - .13 - pool
			if h > 0 {
				h = h * (.25 + b.fbm(x, z, 70, 39)*1.1)
			}
			rim := smooth(3, 12+min(16, t.size/14), q+(b.noise(x, z, 17, 42)-.5)*9)
			return h*rim + .05*(1-rim)
		},
		shape: func(t *terra, x, z, h float64) float64 { return min(h, 1.2+h*.55) },
		paint: func(t *terra, s *spot) (string, string, string) {
			if s.near < 2 {
				return "mud*4|moss_block|grass_block", "mud", "dirt"
			}
			switch {
			case s.patch > .6 && s.h < 3:
				return "mud*2|grass_block*2|rooted_dirt", "mud", "dirt"
			case s.patch < .38:
				return "moss_block*3|grass_block", "dirt", "dirt"
			}
			return "grass_block", "dirt", "dirt"
		},
		grow: func(t *terra, s *spot, r float64) string {
			if s.near < 0 {
				if s.near > -5 && t.b.fbm(float64(s.x), float64(s.z), 15, 94) > .55 && r < .34 {
					return "lily_pad"
				}
				return ""
			}
			switch reeds := t.b.fbm(float64(s.x), float64(s.z), 19, 95); {
			case s.near <= 1.1 && reeds > .4 && r < .8:
				return "sugar_cane"
			case r < .34:
				return "short_grass*3|fern"
			case r < .5 && reeds > .45:
				return "tall_grass*3|large_fern"
			case r < .56:
				return t.drift(s, "blue_orchid", "white_tulip", "azure_bluet", "blue_orchid")
			case r > .985:
				return "firefly_bush"
			}
			return ""
		},
		growth: []growth{
			{"willow", 1, 13, func(t *terra, s *spot) float64 { return .55 * b2f(s.near > 1.6) }}, {"mangrove", 1, 15, func(t *terra, s *spot) float64 { return .22 * b2f(s.near > 1 && s.near < 6) }}, {"birch", 0, 9, func(t *terra, s *spot) float64 { return .22 * b2f(s.near > 4) }},
			{"snag", 0, 14, anywhere(.16)}, {"log", 0, 15, anywhere(.24)}, {"shrub", 1, 9, func(t *terra, s *spot) float64 { return .28 * b2f(s.near > 1.5) }}, {"shrub", 0, 7, anywhere(.16)}, {"mossrock", 0, 19, anywhere(.18)},
		}}},
	{ID: "sea_cliffs", Name: "Sea cliffs", wild: &wild{
		about: "Chalk cliffs, coves with sandy beaches, sea stacks and windswept downs",
		amp:   34, wear: 16, bite: .11, creep: .35, talus: 7, rough: 1, stream: 9000, wide: .8, bank: 5, sea: "south", open: true, bed: "sand*4|gravel",
		raw: func(t *terra, x, z float64) float64 {
			q := t.coast(x, z)
			if q <= 0 {
				return 0
			}
			lift := smooth(0, t.size*.4, q)*.3 + t.b.fbm(x, z, 105, 1)*.5
			return min(.2+lift+.24, .02+q*.35)
		},
		shape: func(t *terra, x, z, h float64) float64 {
			b, q := t.b, t.coast(x, z)
			if q <= 0 { // stacks left standing in the sea
				g := 27.0
				ix, iz := math.Floor(x/g), math.Floor(z/g)
				for a := -1.0; a <= 1; a++ {
					for c := -1.0; c <= 1; c++ {
						i, k := int32(ix+a), int32(iz+c)
						cx, cz := (ix+a+.2+.6*b.rnd(i, 45, k))*g, (iz+c+.2+.6*b.rnd(i, 46, k))*g
						if d := -t.coast(cx, cz); d > 5 && d < 34 && b.rnd(i, 47, k) < .4 && t.rim(cx, cz) > 14 && t.D-cz > 12 {
							r := 2.4 + b.rnd(i, 48, k)*3.6
							if v := math.Hypot(x-cx, z-cz) + (b.noise(x, z, 4, 49)-.5)*2.4; v < r {
								return (8 + b.rnd(i, 50, k)*15) * min(1, t.top/28) * (1 - .25*v/r)
							}
						}
					}
				}
				return 0
			}
			cove := smooth(.53, .63, b.fbm(x, 40, 62, 43)) // where the cliff gives way to a beach
			brink := t.top * (.42 + .5*b.fbm(x, z, 74, 44))
			h = brink + (h-brink)*smooth(6, 60, q)
			slope := max(1, min(h, 1+q*.13+max(0, q-9-13*cove)*.8))
			cliff := min(h, 1+q*q*2.6)
			return cliff*(1-cove) + slope*cove
		},
		paint: func(t *terra, s *spot) (string, string, string) {
			q := t.coast(float64(s.x), float64(s.z))
			rock := t.strata(s.x, s.h, s.z, chalkBands)
			switch {
			case s.h <= 5 && q < 24:
				return "sand*9|gravel", "sandstone", "sandstone"
			case s.steep > 3 || s.slope > 1.7:
				return rock, "calcite", "\x00chalk"
			case q <= 0:
				return "grass_block*3|coarse_dirt", "dirt", "\x00chalk"
			case s.near < 2:
				return "gravel|sand|grass_block", "dirt", "\x00chalk"
			}
			return t.turf(s), "dirt", "\x00chalk"
		},
		grow: func(t *terra, s *spot, r float64) string {
			if s.near < 0 || s.h <= 5 && t.coast(float64(s.x), float64(s.z)) < 24 {
				return ""
			}
			switch {
			case r < .4:
				return "short_grass*7|tall_grass"
			case r < .56 && s.patch > .4:
				return t.drift(s, "oxeye_daisy", "pink_petals[flower_amount=3]", "dandelion", "cornflower", "pink_petals[flower_amount=4]", "poppy")
			}
			return ""
		},
		growth: []growth{
			{"oldoak", 0, 24, func(t *terra, s *spot) float64 {
				return thicket(.7)(t, s) * smooth(40, 90, t.coast(float64(s.x), float64(s.z)))
			}},
			{"beech", 0, 7, func(t *terra, s *spot) float64 {
				return thicket(.7)(t, s) * smooth(30, 80, t.coast(float64(s.x), float64(s.z)))
			}},
			{"shrub", 1, 8, func(t *terra, s *spot) float64 {
				return .2 * b2f(t.coast(float64(s.x), float64(s.z)) > 12 && s.slope < 1)
			}}, {"azaleashrub", 0, 13, func(t *terra, s *spot) float64 {
				return .25 * b2f(t.coast(float64(s.x), float64(s.z)) > 12 && s.slope < 1)
			}},
			{"chalkrock", 1, 12, func(t *terra, s *spot) float64 {
				return .3 * b2f(s.h < 5 && t.coast(float64(s.x), float64(s.z)) < 16)
			}}, {"rock", 0, 21, anywhere(.2)},
		}}},
	{ID: "volcano", Name: "Volcanic island", wild: &wild{
		about: "A smoking crater of lava, gullied slopes, jungle below and black beaches",
		amp:   112, wear: 24, bite: .12, creep: .1, talus: 1.5, rough: 2.6, stream: 0, sea: "round", bed: "gravel*2|tuff|sand",
		raw: func(t *terra, x, z float64) float64 {
			b := t.b
			u, v := (x-t.W/2)/(t.W/2), (z-t.D/2)/(t.D/2)
			far := math.Hypot(u, v) + (b.fbm(x, z, t.size*.17+20, 31)-.5)*.62
			land := 1 - far/.86
			if min(x, z, t.W-1-x, t.D-1-z) < 6 || land <= 0 {
				return 0
			}
			cx, cz := t.cone()
			q := math.Hypot(x-cx, z-cz) / (t.size * .36)
			return .006 + math.Pow(min(1, land*2.2), 1.7)*.13*(.4+b.fbm(x, z, 60, 34)) + 1.05*math.Pow(max(0, 1-q), 1.55)
		},
		shape: func(t *terra, x, z, h float64) float64 {
			cx, cz := t.cone()
			mouth := t.crater()
			q := math.Hypot(x-cx, z-cz) + (t.b.noise(x, z, 9, 35)-.5)*2.6
			brim := t.top * .8
			switch {
			case q < mouth*.62:
				return brim - mouth*.62
			case q < mouth:
				return brim - (mouth-q)*1.5
			case q < mouth*1.9:
				return min(h, brim+(q-mouth)*.1)
			}
			return h
		},
		paint: func(t *terra, s *spot) (string, string, string) {
			rock := "basalt*4|blackstone*2|tuff*2|smooth_basalt"
			cx, cz := t.cone()
			q := math.Hypot(float64(s.x)-cx, float64(s.z)-cz)
			flow := math.Abs(t.b.fbm(math.Atan2(float64(s.z)-cz, float64(s.x)-cx)*60+300, q*.35, 21, 36) - .5)
			switch {
			case q < t.crater()*.55:
				return "\x00lava", "blackstone", "blackstone"
			case q < t.crater()*1.25:
				return "blackstone*3|basalt*2|magma_block", "blackstone", rock
			case flow < .022 && s.high > .2: // old flows, still warm underneath
				return "magma_block|blackstone*3|basalt*2", "blackstone", rock
			case s.h <= 3 && s.near < 14:
				return "black_concrete_powder*5|gravel*2|tuff", "blackstone", rock
			case s.high > .5+(s.patch-.5)*.22 || s.slope > 1.5:
				return "tuff*4|basalt*2|gravel*2|smooth_basalt", "tuff", rock
			case s.high > .38+(s.patch-.5)*.2:
				return "coarse_dirt*3|gravel|grass_block|tuff", "tuff", rock
			case s.patch < .4:
				return "moss_block*3|grass_block", "dirt", rock
			}
			return "grass_block*7|podzol", "dirt", rock
		},
		grow: func(t *terra, s *spot, r float64) string {
			if s.near < 0 || s.high > .46 || s.h <= 3 && s.near < 14 {
				return ""
			}
			switch {
			case r < .3:
				return "fern*3|short_grass*3|large_fern"
			case r < .36:
				return t.drift(s, "red_tulip", "orange_tulip", "blue_orchid", "allium")
			}
			return ""
		},
		growth: []growth{
			{"palm", 1, 8, func(t *terra, s *spot) float64 { return .55 * b2f(s.h <= 4 && s.slope < .8 && s.near > 3) }}, {"emergent", 0, 23, func(t *terra, s *spot) float64 { return below(.3, anywhere(.5))(t, s) * b2f(s.h > 5 && s.slope < 1.1) }},
			{"rainforest", 1, 8, func(t *terra, s *spot) float64 {
				return below(.36, anywhere(.62))(t, s) * b2f(s.h > 4 && s.slope < 1.4)
			}}, {"rainforest", 0, 6, func(t *terra, s *spot) float64 { return below(.4, anywhere(.4))(t, s) * b2f(s.h > 3 && s.slope < 1.4) }},
			{"snag", 0, 11, func(t *terra, s *spot) float64 { return .3 * b2f(s.high > .36 && s.high < .5) }}, {"blackrock", 2, 21, func(t *terra, s *spot) float64 { return .4 * b2f(s.high < .75) }}, {"blackrock", 0, 9, func(t *terra, s *spot) float64 { return .2 * b2f(s.high < .75) }}, {"treefern", 0, 8, below(.36, anywhere(.22))}, {"junglelet", 1, 8, below(.4, anywhere(.4))},
		}}},
	{ID: "canyon", Name: "Red canyon", wild: &wild{
		about: "A river far below banded red cliffs, with ledges, side gorges and buttes",
		amp:   62, wear: 11, bite: .2, creep: .06, talus: 5, rough: 1.2, stream: 8000, wide: .7, bank: 5, main: 5.5, loops: 1.45, open: true, bed: "red_sand*3|gravel|sand",
		raw: func(t *terra, x, z float64) float64 {
			b := t.b
			q := t.fromLine(x, z)/(t.size*.3) + (b.fbm(x, z, 46, 31)-.5)*.75
			return smooth(.05, .75, q)*(.82+.3*b.fbm(x, z, 120, 1)) + .04
		},
		shape: func(t *terra, x, z, h float64) float64 { // hard bands stand up as cliffs and soft ones lie back as ledges
			step := max(5, t.top/6.5)
			v := h + (t.b.fbm(x, z, 30, 37)-.5)*step*.9
			k := math.Floor(v / step)
			f := v/step - k
			return max(0, (k+smooth(.42, .72, f)*.86+f*.14)*step)
		},
		paint: func(t *terra, s *spot) (string, string, string) {
			switch {
			case s.near < 2.5 && s.h < 4:
				return "red_sand*3|coarse_dirt|gravel", "red_sandstone", "\x00red"
			case s.steep > 2 || s.slope > 1.2:
				return t.strata(s.x, s.h, s.z, redBands), "red_sandstone", "\x00red"
			case s.near < 10 && s.h < 6 && s.patch > .4:
				return "grass_block*4|coarse_dirt", "dirt", "\x00red"
			case s.patch > .57:
				return "coarse_dirt*3|red_sand*2", "red_sandstone", "\x00red"
			}
			return "red_sand*8|coarse_dirt", "red_sandstone", "\x00red"
		},
		grow: func(t *terra, s *spot, r float64) string {
			if q := reedy(s, r*1.4); q != "" || s.near < 0 {
				return q
			}
			if s.near < 10 && s.h < 6 {
				if r < .35 {
					return "short_grass*3|tall_grass|bush"
				}
				return ""
			}
			if r < .035 {
				return "dead_bush*2|short_dry_grass*3|tall_dry_grass*2"
			}
			return ""
		},
		growth: []growth{
			{"beech", 0, 8, func(t *terra, s *spot) float64 { return .4 * b2f(s.near > 2 && s.near < 11 && s.h < 6) }}, {"azaleashrub", 1, 13, func(t *terra, s *spot) float64 { return .22 * b2f(s.high > .55 && s.slope < .6) }}, {"acacia", 0, 17, func(t *terra, s *spot) float64 { return .3 * b2f(s.high > .55 && s.slope < .5) }},
			{"cactus", 1, 9, func(t *terra, s *spot) float64 { return .2 * b2f(s.slope < .4 && s.near > 8) }}, {"redrock", 1, 13, func(t *terra, s *spot) float64 { return .22 }}, {"redrock", 0, 7, func(t *terra, s *spot) float64 { return .12 }}, {"snag", 0, 27, func(t *terra, s *spot) float64 { return .3 * b2f(s.slope < .6) }},
		}}},
	{ID: "dunes", Name: "Sand dunes", wild: &wild{
		about: "Sweeping crescent dunes with knife-edge crests, and palm-ringed pools",
		amp:   30, wear: 0, rough: .3, open: true, bed: "sand", bank: 6,
		raw: func(t *terra, x, z float64) float64 {
			b := t.b
			dune := func(turn, wave float64, salt int32) float64 {
				co, si := math.Cos(turn), math.Sin(turn)
				u, v := x*co+z*si, -x*si+z*co
				u += (b.fbm(u, v, wave*1.9, salt)-.5)*wave*2.4 + (b.noise(u*.5, v, wave*.7, salt+3)-.5)*wave*.5
				f := u / wave
				f -= math.Floor(f)
				if f < .76 { // a long windward slope, then a short steep drop
					return math.Pow(math.Sin(f/.76*math.Pi/2), 1.5)
				}
				return 1 - (f-.76)/.24
			}
			turn := b.rnd(1, 70, 1) * 3
			field := smooth(.28, .66, b.fbm(x, z, 120, 11))
			big := dune(turn, 104, 1) * (.3 + .7*field)
			small := dune(turn+.35, 41, 21) * (.3 - .16*field) * (.35 + b.noise(x, z, 60, 12))
			return .05 + max(big*.95, small+big*.5)
		},
		shape: func(t *terra, x, z, h float64) float64 {
			for _, p := range t.pools() { // level the sand round each pool
				q := math.Hypot(x-p[0], z-p[1]) + (t.b.noise(x, z, 8, 44)-.5)*4
				h = 1.2 + (h-1.2)*smooth(p[2]+5, p[2]+26, q)
			}
			return h
		},
		paint: func(t *terra, s *spot) (string, string, string) {
			if q := t.toPool(s); q < 5+4*s.patch {
				return "grass_block*5|coarse_dirt", "dirt", "sandstone"
			}
			return "sand", "sand", "sandstone*4|smooth_sandstone"
		},
		grow: func(t *terra, s *spot, r float64) string {
			if s.near < 0 {
				return ""
			}
			switch q := t.toPool(s); {
			case q < 1.3 && r < .5:
				return "sugar_cane"
			case q < 9 && r < .45:
				return "short_grass*3|fern|tall_grass"
			case q < 9 && r < .5:
				return "orange_tulip|red_tulip"
			case r < .004:
				return "dead_bush*2|short_dry_grass"
			}
			return ""
		},
		growth: []growth{
			{"palm", 1, 6, func(t *terra, s *spot) float64 { q := t.toPool(s); return .6 * b2f(q > 2 && q < 11) }}, {"shrub", 0, 6, func(t *terra, s *spot) float64 { q := t.toPool(s); return .3 * b2f(q > 2 && q < 10) }},
			{"cactus", 1, 13, func(t *terra, s *spot) float64 { return .09 * b2f(s.slope < .5 && t.toPool(s) > 12) }}, {"rock", 1, 31, func(t *terra, s *spot) float64 { return 0 }},
		}}},
	{ID: "karst", Name: "Karst peaks", wild: &wild{
		about: "Sheer green towers of rock standing over a slow river and bamboo groves",
		amp:   66, wear: 0, rough: 1.6, open: true, main: 7, loops: 1.2, bank: 5, bed: "gravel*2|sand|clay*.5",
		raw: func(t *terra, x, z float64) float64 {
			b := t.b
			away := t.fromLine(x, z)
			h := .035 + .06*b.fbm(x, z, 50, 1)*smooth(6, 30, away)
			for n, g := range [2]float64{46, 29} {
				g *= max(.5, min(1, t.size/300))
				ix, iz := math.Floor(x/g), math.Floor(z/g)
				for a := -1.0; a <= 1; a++ {
					for c := -1.0; c <= 1; c++ {
						i, k := int32(ix+a)+int32(n)*4600, int32(iz+c)
						cx, cz := (ix+a+.15+.7*b.rnd(i, 45, k))*g, (iz+c+.15+.7*b.rnd(i, 46, k))*g
						tall := (.3 + .75*b.rnd(i, 47, k)) * (.45 + .75*b.fbm(cx, cz, 130, 48)) * g / 40
						r := g * (.2 + .2*b.rnd(i, 48, k))
						if b.rnd(i, 49, k) < .3 || t.fromLine(cx, cz) < r+g*.28 || t.rim(cx, cz) < r+g*.18 {
							continue
						}
						d := (math.Hypot(x-cx, z-cz) + (b.fbm(x, z, 13, 50)-.5)*r*1.1) / r
						h = max(h, tall*(1-smooth(.55, 1.12, d))*(1-.16*d*d)+.05)
					}
				}
			}
			return h
		},
		shape: func(t *terra, x, z, h float64) float64 { // ledges in the rock
			if h < t.top*.12 {
				return h
			}
			return h + math.Sin(h*.9+t.b.noise(x, z, 14, 51)*6)*1.3
		},
		paint: func(t *terra, s *spot) (string, string, string) {
			switch {
			case s.near < 2.2:
				return "gravel*2|sand|grass_block", "dirt", "\x00grey"
			case s.steep > 4 || s.slope > 2:
				return "stone*4|andesite|moss_block*2|mossy_cobblestone", "stone", "\x00grey"
			case s.patch < .4:
				return "moss_block*3|grass_block", "dirt", "\x00grey"
			}
			return "grass_block", "dirt", "\x00grey"
		},
		grow: func(t *terra, s *spot, r float64) string {
			if q := reedy(s, r); q != "" || s.near < 0 {
				return q
			}
			switch {
			case s.slope > 2.4:
				return ""
			case r < .34:
				return "short_grass*3|fern*2|tall_grass"
			case r < .42:
				return t.drift(s, "azure_bluet", "pink_petals[flower_amount=3]", "white_tulip", "lily_of_the_valley")
			}
			return ""
		},
		growth: []growth{
			{"pine", 0, 8, func(t *terra, s *spot) float64 { return .7 * b2f(s.high > .28 && s.slope < 2.6) }}, {"bamboo", 0, 8, func(t *terra, s *spot) float64 {
				return .8 * b2f(s.high < .16 && s.near > 3) * smooth(.48, .58, s.damp)
			}},
			{"cherry", 1, 14, func(t *terra, s *spot) float64 { return .28 * b2f(s.high < .16 && s.near > 3) }}, {"beech", 0, 8, func(t *terra, s *spot) float64 { return .3 * b2f(s.high < .2 && s.near > 3) * s.wood }}, {"willow", 0, 14, waterside(.4)},
			{"shrub", 1, 5, func(t *terra, s *spot) float64 { return .5 * b2f(s.high > .14) }}, {"azaleashrub", 1, 9, anywhere(.2)}, {"mossrock", 1, 14, func(t *terra, s *spot) float64 { return .3 * b2f(s.high < .16) }}, {"mossrock", 0, 9, func(t *terra, s *spot) float64 { return .15 * b2f(s.high < .16) }},
		}}},
	{ID: "fjord", Name: "Fjord", wild: &wild{
		about: "An arm of the sea between snowy mountain walls, with waterfalls and fir woods",
		amp:   104, wear: 30, bite: .17, creep: .12, talus: 1.9, rough: 3.4, stream: 6000, wide: .9, bank: 3, main: 23, loops: .55, lakes: .15, lakeR: 16, thaw: .2, bed: "gravel*3|stone|sand",
		raw: func(t *terra, x, z float64) float64 {
			q := t.fromLine(x, z) / (t.size * .34)
			return (.3 + t.b.fbm(x, z, 150, 1)*.6 + t.b.ridge(x, z, 110, 5)*.4) * (.2 + .8*smooth(.1, .75, q))
		},
		paint: func(t *terra, s *spot) (string, string, string) {
			rock := "stone*6|andesite*2|tuff|deepslate*.7"
			line := .5 + (s.patch-.5)*.2
			switch q, ok := t.shore(s); {
			case ok:
				return q, "gravel", rock
			case s.high > line && s.slope < 1.85:
				return "snow_block", "snow_block", rock
			case s.steep > 4 || s.slope > 1.6:
				return "stone*5|andesite*2|cobblestone|moss_block*.5", "stone", rock
			case s.high > line-.1:
				return "gravel|stone*2|snow_block|coarse_dirt", "stone", rock
			case s.wood > .4:
				return "podzol*3|grass_block*2|moss_block", "dirt", rock
			}
			return t.turf(s), "dirt", rock
		},
		grow: func(t *terra, s *spot, r float64) string {
			switch {
			case s.near < 0:
				return ""
			case s.high > .5:
				if s.slope < 1 && r < .3 {
					return "snow[layers=2]*2|snow[layers=1]*2|snow[layers=4]"
				}
				return ""
			case r < .2:
				return "short_grass*3|fern*2"
			case r < .27 && s.wood < .4:
				return t.drift(s, "oxeye_daisy", "cornflower", "azure_bluet", "allium")
			}
			return ""
		},
		growth: []growth{
			{"snowfir", 1, 7, func(t *terra, s *spot) float64 { return thicket(.7)(t, s) * b2f(s.high > .36 && s.high < .54) }}, {"fir", 2, 8, below(.36, thicket(.7))}, {"fir", 1, 6, below(.4, thicket(.72))}, {"birch", 1, 9, below(.2, glades(.25))}, {"fir", 0, 6, below(.42, thicket(.4))},
			{"rock", 2, 25, func(t *terra, s *spot) float64 { return .35 * b2f(s.slope < 1) }}, {"rock", 1, 11, func(t *terra, s *spot) float64 { return .12 + .3*b2f(s.near < 4) }}, {"log", 1, 19, below(.38, thicket(.4))},
		}}},
	{ID: "pale_forest", Name: "Pale forest", wild: &wild{
		about: "Ashen oaks trailing moss over a silent grey floor and still black pools",
		amp:   20, wear: 14, bite: .15, creep: .35, talus: .9, rough: 1.2, stream: 6500, wide: 1, bank: 4, lakes: .8, lakeR: 13, bed: "clay*2|gravel|mud",
		raw: func(t *terra, x, z float64) float64 { return .2 + t.b.fbm(x, z, 100, 1)*.8 },
		paint: func(t *terra, s *spot) (string, string, string) {
			rock := "tuff*3|stone*2|andesite"
			if s.near < 2 && s.patch > .5 {
				return "gravel*2|clay|pale_moss_block", "clay", rock
			}
			if s.steep > 3 || s.slope > 1.2 {
				return "tuff*3|andesite*2|pale_moss_block", "tuff", rock
			}
			switch {
			case s.patch < .47:
				return "pale_moss_block", "dirt", rock
			case s.patch > .62:
				return "podzol*2|coarse_dirt|pale_moss_block", "dirt", rock
			}
			return "grass_block*3|pale_moss_block*2", "dirt", rock
		},
		grow: func(t *terra, s *spot, r float64) string {
			if s.near < 0 {
				return ""
			}
			switch {
			case r < .16:
				return "pale_moss_carpet"
			case r < .2 && s.patch > .45:
				return "open_eyeblossom*2|closed_eyeblossom*3"
			case r < .32:
				return "short_grass*2|fern"
			}
			return ""
		},
		growth: []growth{
			{"paleoak", 1, 9, func(t *terra, s *spot) float64 { return (.12 + .8*s.wood) * b2f(s.near > 2.5 && s.slope < 1) }}, {"snag", 0, 15, anywhere(.24)}, {"palelet", 1, 9, anywhere(.24)}, {"rock", 1, 15, anywhere(.24)}, {"log", 2, 21, anywhere(.3)}, {"palelet", 0, 7, anywhere(.15)}, {"rock", 0, 9, anywhere(.1)},
		}}},
}

func b2f(v bool) float64 {
	if v {
		return 1
	}
	return 0
}

// coast is how far inland a spot is on land with the sea to its south. It's less than 0 out at sea.
func (t *terra) coast(x, z float64) float64 {
	b := t.b
	line := t.D * .66
	line += (b.fbm(x, 11, t.size*.36+20, 23)-.5)*t.D*.42 + (b.fbm(x, z, 38, 25)-.5)*30 + (b.fbm(x, z, 15, 27)-.5)*9
	return min(line, t.D-9) - z
}

func (t *terra) cone() (float64, float64) {
	return t.W * (.5 + (t.b.rnd(1, 71, 1)-.5)*.12), t.D * (.5 + (t.b.rnd(1, 72, 1)-.5)*.12)
}

func (t *terra) crater() float64 { return max(4, t.size*.043) }

// pools are the places in the desert where water comes up.
func (t *terra) pools() [][3]float64 {
	if t.wells != nil {
		return t.wells
	}
	t.wells = [][3]float64{}
	n := int32(1 + t.W*t.D/90000)
	for i := int32(0); i < n*6 && int32(len(t.wells)) < n; i++ {
		r := (5 + 6*t.b.rnd(i, 73, 1)) * max(.5, min(1.2, t.size/300))
		x, z := t.W*(.15+.7*t.b.rnd(i, 74, 1)), t.D*(.15+.7*t.b.rnd(i, 75, 1))
		ok := t.rim(x, z) > r+12
		for _, p := range t.wells {
			ok = ok && math.Hypot(p[0]-x, p[1]-z) > 110
		}
		if ok {
			t.wells = append(t.wells, [3]float64{x, z, r})
		}
	}
	return t.wells
}

func (t *terra) toPool(s *spot) float64 {
	best := 99.0
	for _, p := range t.pools() {
		best = min(best, math.Hypot(float64(s.x)-p[0], float64(s.z)-p[1])+(t.b.noise(float64(s.x), float64(s.z), 7, 76)-.5)*4-p[2])
	}
	return best
}
