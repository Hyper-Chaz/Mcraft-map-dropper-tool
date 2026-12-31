package main

import (
	"errors"
	"math"
	"slices"
)

// drawLook is what a road or a railway is made of.
type drawLook struct {
	name                   string
	top, slab, base        string // its surface, the half steps on a slope, and what lies under those
	edge                   string // the last block each side
	line                   string // down the middle
	path                   string // a raised path each side, as a block
	pathSlab               string
	arch, wall, post, deck string // its bridges
	timber                 bool
	lining, rib            string // its tunnels
	lamp                   func(s *strip, x, y, z int32)
	ragged                 float64
	slope                  float64
}

const stoneMix = "stone_bricks*6|cracked_stone_bricks*1.500|mossy_stone_bricks*1.500|andesite*1.500|cobblestone"

var roadLooks = []drawLook{
	{name: "Country lane", top: "dirt_path*7|coarse_dirt*2|gravel*1.500|packed_mud", slab: "mud_brick_slab", base: "coarse_dirt", edge: "coarse_dirt*3|gravel|dirt_path*2|rooted_dirt*.600", arch: "spruce_planks", wall: "spruce_fence", post: "spruce_log", deck: "spruce_planks*4|oak_planks", timber: true,
		lining: "cobblestone*3|andesite*2|stone*3|mossy_cobblestone", rib: "stripped_spruce_log", lamp: wayLamp("spruce_fence"), ragged: .8, slope: 1. / 3},
	{name: "Cobbled street", top: "cobblestone*4|andesite*3|stone_bricks*2|gravel|mossy_cobblestone", slab: "cobblestone_slab", base: "cobblestone", edge: "stone_bricks*4|polished_andesite*2|cracked_stone_bricks", arch: stoneMix, wall: "stone_brick_wall", post: "chiseled_stone_bricks", deck: "stone_bricks",
		lining: stoneMix, rib: "polished_andesite", lamp: wayLamp("cobblestone_wall"), slope: .25},
	{name: "Modern road", top: "gray_concrete", slab: "deepslate_tile_slab", base: "gray_concrete", edge: "light_gray_concrete", line: "white_concrete", path: "smooth_stone", pathSlab: "smooth_stone_slab", arch: "light_gray_concrete*3|smooth_stone*2", wall: "polished_deepslate_wall", post: "polished_andesite", deck: "smooth_stone",
		lining: "light_gray_concrete*4|smooth_stone*2", rib: "polished_deepslate", lamp: streetLamp, slope: .25},
}

func wayLamp(post string) func(s *strip, x, y, z int32) {
	return func(s *strip, x, y, z int32) {
		s.put(x, y+1, z, "cobblestone_wall")
		s.put(x, y+2, z, post)
		s.put(x, y+3, z, post)
		s.put(x, y+4, z, "lantern[hanging=false]")
	}
}

func streetLamp(s *strip, x, y, z int32) {
	for k := int32(1); k <= 5; k++ {
		s.put(x, y+k, z, "polished_deepslate_wall")
	}
	s.put(x, y+6, z, "sea_lantern")
	s.put(x, y+7, z, "polished_deepslate_slab")
}

func pickLook(l []drawLook, name string) *drawLook {
	for i := range l {
		if l[i].name == name {
			return &l[i]
		}
	}
	return &l[0]
}

// half2 is the height of the way at a point, counted in half blocks.
func (s *strip) half2(i int) int32 { return int32(math.Round(2 * s.h[s.lane.at(i)])) }

// pave lays a surface at a height in half blocks.
func (s *strip) pave(x, z, h2 int32, block, slab, base string) {
	y := h2 >> 1
	if h2&1 == 0 {
		s.put(x, y, z, block)
		s.room(x, z, y+1, y+5)
		return
	}
	s.put(x, y, z, base)
	s.room(x, z, y+2, y+6)
	s.put(x, y+1, z, slab)
}

// span is where a point stands between two piers of a bridge: how far it is from the middle, half the gap, and how far
// from the nearest pier.
func (s *strip) span(i int, usual float64) (mid, half, pier float64) {
	run := s.run[i]
	n := max(1, math.Round(run/usual))
	gap := run / n
	k := math.Floor((s.left[i] + .5) / gap)
	mid = s.left[i] + .5 - (k+.5)*gap
	return mid, gap / 2, gap/2 - math.Abs(mid)
}

// elbow says whether a column just outside a railing joins two posts that only meet at a corner. Without it there's a gap to
// fall through.
func (s *strip) elbow(x, z int32, half float64) bool {
	d := func(x, z int32) float64 {
		if c := s.col(x, z); c >= 0 && s.near[c] >= 0 {
			return float64(s.far[c])
		}
		return math.Inf(1)
	}
	post := func(v float64) bool { return v > half && v <= half+1 }
	for _, k := range [4][2]int32{{1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
		if post(d(x+k[0], z)) && post(d(x, z+k[1])) && d(x+k[0], z+k[1]) <= half {
			return true
		}
	}
	return false
}

// kerb is how high a railing has to start, in half blocks: as high as the way beside it, wherever that's going up.
func (s *strip) kerb(x, z, h2 int32, half float64) int32 {
	for a := x - 1; a <= x+1; a++ {
		for b := z - 1; b <= z+1; b++ {
			if c := s.col(a, b); c >= 0 && s.near[c] >= 0 && float64(s.far[c]) <= half {
				h2 = max(h2, s.half2(int(s.near[c])))
			}
		}
	}
	return h2
}

// bridge holds up everything between banks. The way across is laid separately. top gives its height in half blocks.
func (s *strip) bridge(half float64) {
	k := s.look
	var lit [][2]int32
	for c := range s.near {
		i := int(s.near[c])
		if i < 0 || s.how[i] != onBridge || s.land[c] == noLand {
			continue
		}
		d := float64(s.far[c])
		x, z := s.xz(int32(c))
		if d > half+1 && !s.elbow(x, z, half) {
			continue
		}
		h2 := s.half2(i)
		y, bed := h2>>1, s.land[c]
		s.room(x, z, y+1, y+5)
		if k.timber {
			_, _, pier := s.span(i, 7)
			if d > half {
				s.put(x, y, z, k.post)
				t := (s.kerb(x, z, h2, half)+1)>>1 + 1
				for q := y + 1; q <= t; q++ {
					s.put(x, q, z, k.wall)
				}
				if h2&1 == 0 && int(s.left[i])%7 == 3 {
					s.put(x, y+2, z, k.wall)
				}
			}
			if d > half-1 && d <= half+.2 {
				s.put(x, y-1, z, k.post)
				if pier < .55 {
					for q := y - 2; q > bed-2; q-- {
						s.put(x, q, z, k.post)
					}
				} else if pier < 1.6 {
					s.put(x, y-2, z, k.wall)
				}
			} else if d <= half && pier < .55 {
				s.put(x, y-1, z, k.deck)
				if (y-1-bed)%5 == 0 || y-3 > bed {
					s.put(x, y-3, z, k.wall)
				}
			}
			continue
		}
		mid, gap, pier := s.span(i, 13)
		under := bed - 1
		if a := gap - 1.2; pier >= 1.2 && a > .5 {
			rise := min(a, max(1.5, float64(y-2-bed)*.8))
			t := min(1, math.Abs(mid)/a)
			under = max(bed+1, int32(math.Round(float64(y-2)-rise*(1-math.Sqrt(1-t*t)))))
		}
		for q := under; q < y; q++ {
			s.put(x, q, z, k.arch)
		}
		if d > half {
			way := s.kerb(x, z, h2, half)
			if k.path != "" && half > 3.4 { // the pavement is half a block up
				way++
			}
			t := (way + 1) >> 1
			for q := y; q <= t; q++ {
				s.put(x, q, z, k.arch)
			}
			if pier < .8 {
				s.put(x, t+1, z, k.post)
				if int(math.Round((s.left[i]+.5)/(2*gap)))%2 == 0 && s.q.Lamps && !slices.ContainsFunc(lit, func(p [2]int32) bool { return max(p[0]-x, x-p[0], p[1]-z, z-p[1]) < 3 }) {
					lit = append(lit, [2]int32{x, z}) // one on each post
					s.put(x, t+2, z, "lantern[hanging=false]")
				}
			} else {
				s.put(x, t+1, z, k.wall)
			}
		}
	}
}

// bore lines the tunnels and puts a frame round each end.
func (s *strip) bore(half float64, tall int32) {
	k := s.look
	arch := func(d float64) int32 {
		return tall + int32(math.Round(math.Sqrt(max(0, (half+.5)*(half+.5)-d*d))*.55))
	}
	type cell struct {
		p [3]int32
		n string
	}
	var skin []cell
	for c := range s.near {
		i := int(s.near[c])
		if i < 0 || s.how[i] != inTunnel || s.land[c] == noLand {
			continue
		}
		d := float64(s.far[c])
		mouth := s.left[i] < 1.5 || s.run[i]-s.left[i] < 2.500
		if d > half+1.7 && !(mouth && d <= half+2.7) {
			continue
		}
		x, z := s.xz(int32(c))
		y := int32(math.Floor(s.h[i] + .01))
		n := k.lining
		if int(s.left[i])%8 == 0 || mouth {
			n = k.rib
		}
		if d <= half+.5 {
			t := arch(d)
			for q := y + 1; q <= y+t; q++ {
				s.dig(x, q, z)
			}
			for q := y + t + 1; q <= y+t+2; q++ {
				if mouth || s.kind(x, q, z) != kAir {
					skin = append(skin, cell{[3]int32{x, q, z}, n})
				}
			}
			if d < .72 && int(s.left[i])%16 == 8 && s.q.Lamps {
				s.put(x, y+t, z, "lantern[hanging=true]")
			}
			continue
		}
		t := tall + 2
		if mouth {
			t = tall + 3
			if d > half+1.7 {
				t = tall + 1
			}
		}
		for q := y - 1; q <= y+t; q++ {
			if mouth || s.kind(x, q, z) != kAir {
				skin = append(skin, cell{[3]int32{x, q, z}, n})
			}
		}
	}
	for _, c := range skin {
		s.put(c.p[0], c.p[1], c.p[2], c.n)
	}
}

// posts stands something beside the way every so often, on alternate sides.
func (s *strip) posts(every int, out float64, f func(s *strip, x, y, z int32)) {
	for i, side := every/2, 1.0; i < s.n()-3; i++ {
		x, z := s.spot(i, side*out)
		c := s.col(x, z)
		if c < 0 || s.how[i] != onLand || s.land[c] == noLand || s.made[c] || s.pond[c] > s.land[c] || float64(s.far[c]) < out-.8 || !s.solid(x, s.to[c], z) {
			continue // try the next block along
		}
		s.room(x, z, s.to[c]+1, s.to[c]+7)
		f(s, x, s.to[c], z)
		i, side = i+every-1, -side
	}
}

func planRoad(q drawAsk, have *Volume, floor int32) (*laid, error) {
	l, err := trace(q, q.softness())
	if err != nil {
		return nil, err
	}
	s, err := survey(q, l, have, floor)
	if err != nil {
		return nil, err
	}
	k := pickLook(roadLooks, q.Style)
	s.look = k
	half := float64(max(3, min(11, q.Wide))) / 2
	s.half = half
	s.lie(half)
	s.grade(7, k.slope, 2)
	s.runs(4, 7)
	s.bank(half+1, 1, .75)
	if err := s.clear(func(c int32) bool {
		return s.how[s.near[c]] != inTunnel && float64(s.far[c]) <= half+3 || s.how[s.near[c]] == onLand && s.to[c] != s.land[c]
	}); err != nil {
		return nil, err
	}
	s.shape()
	s.bore(half, 4)
	s.bridge(half)
	b := s.b
	for c := range s.near {
		i := int(s.near[c])
		if i < 0 || s.land[c] == noLand {
			continue
		}
		x, z := s.xz(int32(c))
		d, h2 := float64(s.far[c]), s.half2(i)
		edge := half
		if k.ragged > 0 && s.how[i] == onLand {
			edge += ripple(x, z) * k.ragged
		}
		if d > edge {
			if s.how[i] == onLand && d < edge+5 && k.ragged > 0 { // what grows along a lane
				s.verge(int32(c), x, z, d-edge)
			}
			continue
		}
		base := k.base
		if s.how[i] == onBridge {
			base = k.deck
		}
		switch side := s.side(int32(c)); {
		case k.path != "" && d > half-2 && half > 3.4:
			if s.pave(x, z, h2+1, k.path, k.pathSlab, k.path); h2&1 == 1 {
				s.put(x, h2>>1, z, k.path)
			}
		case k.path != "" && d > half-3 && half > 3.4, k.path == "" && d > edge-1:
			s.pave(x, z, h2, b.oneOf(k.edge, x, 0, z), k.slab, base)
		case k.line != "" && math.Abs(side) < .55 && i%7 < 4 && h2&1 == 0:
			s.pave(x, z, h2, k.line, k.slab, base)
		case k.timber && s.how[i] == onBridge:
			s.pave(x, z, h2, k.deck, "spruce_slab", k.deck)
		default:
			s.pave(x, z, h2, b.oneOf(k.top, x, 0, z), k.slab, base)
		}
	}
	if q.Lamps {
		s.posts(22, half+1.6, k.lamp)
	}
	s.seal("stone")
	return s.finish(), nil
}

// verge scatters flowers, long grass and the odd stone beside a lane, where there's grass for them.
func (s *strip) verge(c, x, z int32, out float64) {
	if s.made[c] || s.pond[c] > s.land[c] {
		return
	}
	y := s.to[c]
	n := s.names[s.have.At(x, s.land[c], z)]
	if n != "grass_block" || s.kind(x, y+1, z) != kAir && s.mine(x, y+1, z) != s.b.dig {
		return
	}
	r, m := s.b.rnd(x, 3, z), s.b.clump(x, 40, z)
	switch {
	case out < 1.1 && r < .02:
		s.put(x, y+1, z, "mossy_cobblestone|cobblestone|andesite")
	case out > .6 && r < .03+.2*m*m:
		s.put(x, y+1, z, s.b.oneOf("short_grass*8|fern*2|oxeye_daisy|cornflower|poppy*.700|azure_bluet", x, 9, z))
	}
}

var errNoRoom = errors.New("There isn't room for that along this line. Draw it longer, or straighter.")
