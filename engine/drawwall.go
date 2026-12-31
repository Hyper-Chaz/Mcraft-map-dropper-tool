package main

import (
	"math"
	"sort"
)

// wallLook is what a wall is made of. Castle walls have a walk along the top; the others don't, or have it behind them.
type wallLook struct {
	name               string
	low, mid, high     string // from the foot of the wall to the top
	walk, slab         string
	rail, cap          string
	trim               string
	roof, roofSlab     string
	tread              string
	timber, garden     bool
	floor, beam, stair string
}

var wallLooks = []wallLook{
	{name: "Grey castle", low: "cobblestone*3|mossy_cobblestone*2|stone_bricks*2|andesite", mid: "stone_bricks*6|cracked_stone_bricks*1.500|mossy_stone_bricks|andesite", high: "stone_bricks*8|andesite*2|cracked_stone_bricks", walk: "stone_bricks*3|andesite*2|polished_andesite", slab: "stone_brick_slab", rail: "stone_brick_wall", cap: "stone_brick_slab", trim: "polished_andesite",
		roof: "deepslate_tiles*5|deepslate_bricks*2|cracked_deepslate_tiles", roofSlab: "deepslate_tile_slab", tread: "stone_brick_slab", floor: "spruce_planks", stair: "stone_brick"},
	{name: "Dark castle", low: "cobbled_deepslate*3|blackstone*2|deepslate*2", mid: "deepslate_bricks*6|cracked_deepslate_bricks*1.500|cobbled_deepslate|polished_deepslate", high: "deepslate_bricks*5|deepslate_tiles*3", walk: "polished_deepslate*2|deepslate_bricks*2|deepslate_tiles", slab: "deepslate_brick_slab", rail: "deepslate_brick_wall", cap: "deepslate_brick_slab", trim: "polished_blackstone",
		roof: "dark_oak_planks*4|spruce_planks", roofSlab: "dark_oak_slab", tread: "deepslate_brick_slab", floor: "dark_oak_planks", stair: "deepslate_brick"},
	{name: "Desert fort", low: "sandstone*4|smooth_sandstone|packed_mud", mid: "sandstone*4|smooth_sandstone*2|cut_sandstone*2", high: "cut_sandstone*3|sandstone*3|smooth_sandstone", walk: "smooth_sandstone*3|sandstone*2", slab: "sandstone_slab", rail: "sandstone_wall", cap: "smooth_sandstone_slab", trim: "chiseled_sandstone",
		roof: "terracotta*3|orange_terracotta*2|brown_terracotta", roofSlab: "mud_brick_slab", tread: "sandstone_slab", floor: "acacia_planks", stair: "sandstone"},
	{name: "Timber stockade", low: "spruce_log", mid: "spruce_log*3|stripped_spruce_log", high: "stripped_spruce_log", walk: "spruce_planks*3|oak_planks", slab: "spruce_slab", rail: "spruce_fence", cap: "spruce_slab", trim: "dark_oak_log",
		roof: "dark_oak_planks*3|spruce_planks*2", roofSlab: "dark_oak_slab", tread: "spruce_slab", floor: "spruce_planks", stair: "spruce", timber: true},
	{name: "Garden wall", low: "cobblestone*3|mossy_cobblestone*2|andesite", mid: "bricks*7|granite|mud_bricks", high: "bricks", slab: "brick_slab", rail: "brick_wall", cap: "stone_brick_slab", trim: "stone_bricks", garden: true},
}

type tower struct {
	i     int
	x, z  int32
	r     float64
	roof  bool
	top   int32
	level int32 // the walk
	foot  int32
}

func planWall(q drawAsk, have *Volume, floor int32) (*laid, error) {
	l, err := trace(q, q.softness())
	if err != nil {
		return nil, err
	}
	s, err := survey(q, l, have, floor)
	if err != nil {
		return nil, err
	}
	k := &wallLooks[0]
	for i := range wallLooks {
		if wallLooks[i].name == q.Style {
			k = &wallLooks[i]
		}
	}
	size := max(0, min(2, q.Wide))
	b, n := s.b, s.n()
	if k.garden {
		return s.gardenWall(k, size)
	}
	body := []float64{1.6, 1.6, 2.1}[size]
	high := []float64{7, 9, 13}[size]
	if k.timber {
		body, high = 1.6, []float64{5, 6, 8}[size]
	}
	deck := body + 1
	s.half = deck
	s.lie(body)
	s.grade(5, .5, 3)
	for i := range s.h {
		s.h[i] += high
	}
	s.how, s.left, s.run = make([]uint8, n), make([]float64, n), make([]float64, n)
	out := 0.0 // which side is outside: both, unless it goes all the way round
	if s.loop {
		in := 0
		for i := 0; i < n; i += max(1, n/16) {
			if x, z := s.spot(i, 4); s.holds(float64(x), float64(z)) {
				in++
			} else {
				in--
			}
		}
		out = 1
		if in > 0 {
			out = -1
		}
	}
	// Towers go at the ends, at sharp bends, and wherever there'd otherwise be a long bare stretch.
	r := []float64{4.4, 4.8, 5.6}[size]
	var spots []int
	apart := func(a, b int) int {
		d := max(a-b, b-a)
		if s.loop {
			d = min(d, n-d)
		}
		return d
	}
	room := int(3.2 * r)
	add := func(i int) {
		for _, o := range spots {
			if apart(o, i) < room {
				return
			}
		}
		if x, z := s.spot(i, 0); s.col(x, z) >= 0 && s.wet[i] == dry && s.land[s.col(x, z)] != noLand {
			spots = append(spots, i)
		}
	}
	if !s.loop && n > room {
		add(0)
		add(n - 1)
	}
	type bend struct {
		i int
		a float64
	}
	var bends []bend
	for i := 0; i < n; i++ {
		ax, az := s.ahead(i - 6)
		bx, bz := s.ahead(i + 6)
		bends = append(bends, bend{i, math.Abs(math.Atan2(ax*bz-az*bx, ax*bx+az*bz))})
	}
	sort.SliceStable(bends, func(i, j int) bool { return bends[i].a > bends[j].a })
	for _, o := range bends {
		if o.a > .75 {
			add(o.i)
		}
	}
	for i := 0; i < n && len(spots) == 0; i++ { // the first dry spot
		add(i)
	}
	sort.Ints(spots)
	for g, m := 0, len(spots); g < m; g++ {
		a, z := spots[g], 0
		if g+1 < m {
			z = spots[g+1]
		} else if s.loop && m > 0 {
			z = spots[0] + n
		} else {
			break
		}
		if parts := (z - a + 20) / 46; parts > 1 {
			for p := 1; p < parts; p++ {
				w := int(4 * (b.rnd(int32(a), 1, int32(p)) - .5) * 2) // not all the same distance apart
				add(s.lane.at(a + (z-a)*p/parts + w))
			}
		}
	}
	sort.Ints(spots)
	var towers []*tower
	for g, i := range spots {
		x, z := s.spot(i, 0)
		t := &tower{i: i, x: x, z: z, r: r, level: s.half2(i) >> 1, foot: 400}
		t.top = t.level + 6
		t.roof = g%2 == 1 || len(spots) < 3 && g == 0
		towers = append(towers, t)
	}
	// A way through, on the most level stretch near the middle and clear of the towers.
	gate := -1
	if q.Gate && n > 40 {
		best := math.Inf(1)
		for i := 8; i < n-8; i++ {
			near := false
			for _, t := range towers {
				near = near || apart(t.i, i) < int(r)+8
			}
			lo, hi := math.Inf(1), math.Inf(-1)
			for a := i - 4; a <= i+4; a++ {
				for _, o := range []float64{-5, 0, 5} {
					if c := s.col(s.spot(a, o)); c >= 0 && s.land[c] != noLand {
						lo, hi = min(lo, float64(s.land[c])), max(hi, float64(s.land[c]))
					}
				}
			}
			if v := (hi-lo)*3 + math.Abs(float64(i)/float64(n)-.5)*14; !near && s.wet[i] == dry && hi-lo <= 2 && v < best {
				best, gate = v, i
			}
		}
	}
	keepOff := func(c int32) bool {
		d := float64(s.far[c])
		return d <= deck+1.5 || k.timber && d <= body+3.6
	}
	discs := map[int32]bool{}
	for _, t := range towers {
		for z := t.z - 8; z <= t.z+8; z++ {
			for x := t.x - 8; x <= t.x+8; x++ {
				if c := s.col(x, z); c >= 0 && s.land[c] != noLand && math.Hypot(float64(x-t.x), float64(z-t.z)) <= t.r+1.6 {
					discs[c] = true
				}
			}
		}
	}
	if err := s.clear(func(c int32) bool { return keepOff(c) || discs[c] }); err != nil {
		return nil, err
	}
	s.shape()
	from := func(c int32) int32 { return max(s.floor, s.land[c]-1) }
	if k.timber {
		s.boards(out, body)
	}
	for c := range s.near {
		i := int(s.near[c])
		d := float64(s.far[c])
		if i < 0 || s.land[c] == noLand || d > deck+1 && (!k.timber || s.board[c] == 0) {
			continue
		}
		x, z := s.xz(int32(c))
		h2 := s.half2(i)
		y, foot := h2>>1, from(int32(c))
		side := s.side(int32(c))
		outer := out == 0 || side*out > 0
		face := func(q int32) string {
			f := float64(q-s.land[c]) / float64(max(1, y-s.land[c]))
			f += (b.clump(x, q, z) - .5) * .5
			switch {
			case f < .3:
				return b.oneOf(k.low, x, q, z)
			case f < .78:
				return b.oneOf(k.mid, x, q, z)
			}
			return b.oneOf(k.high, x, q, z)
		}
		if k.timber {
			s.stockade(k, int32(c), i, side, out, h2)
			continue
		}
		if d <= body {
			arch := s.wet[i] != dry && i%7 > 1
			for q := foot; q < y; q++ {
				if arch && q <= int32(s.wet[i])+1 {
					continue
				}
				s.put(x, q, z, face(q))
			}
			s.pave(x, z, h2, b.oneOf(k.walk, x, y, z), k.slab, b.oneOf(k.walk, x, y, z))
			continue
		}
		if d <= deck || s.elbow(x, z, body) {
			for q := s.land[c] + 1; q < y-1; q++ { // it's wider at the foot
				if q-s.land[c] > 2 && !(outer && i%11 < 2 && q < y-2) {
					break
				}
				s.put(x, q, z, face(q))
			}
			s.put(x, s.land[c], z, face(s.land[c]))
			s.put(x, y-1, z, k.slab+"[type=top]")
			t := (s.kerb(x, z, h2, body) + 1) >> 1
			for q := y; q <= t; q++ {
				s.put(x, q, z, b.oneOf(k.high, x, y, z))
			}
			s.room(x, z, t+1, t+4)
			if outer {
				s.put(x, t+1, z, b.oneOf(k.high, x, t+1, z))
				if i%5 < 3 {
					s.put(x, t+2, z, b.oneOf(k.high, x, t+2, z))
				} else {
					s.put(x, t+2, z, "air")
				}
			} else {
				s.put(x, t+1, z, k.rail)
				if q.Lamps && i%23 == 11 {
					s.put(x, t+2, z, "lantern[hanging=false]")
				}
			}
			continue
		}
		if outer && i%11 < 2 { // buttresses
			for q := foot; q < y-4; q++ {
				s.put(x, q, z, face(q))
			}
			s.put(x, max(foot, y-4), z, k.slab)
		}
	}
	if gate >= 0 {
		s.gateway(k, gate, body, out)
	}
	for _, t := range towers {
		s.tower(k, t, body, out)
	}
	s.Say = append(s.Say, tallyOf(len(towers), "tower", "towers"))
	if gate >= 0 {
		s.Say = append(s.Say, "a gateway")
	}
	return s.finish(), nil
}

// holds says whether a spot is inside a loop.
func (s *strip) holds(x, z float64) bool {
	in := false
	for i, j := 0, s.n()-1; i < s.n(); j, i = i, i+1 {
		if (s.z[i] > z) != (s.z[j] > z) && x < (s.x[j]-s.x[i])*(z-s.z[i])/(s.z[j]-s.z[i])+s.x[i] {
			in = !in
		}
	}
	return in
}

// boards works out where the walk behind a stockade goes: 1 for its floor and 2 for its railing.
func (s *strip) boards(out, body float64) {
	if out == 0 {
		out = 1
	}
	s.board = make([]uint8, len(s.near))
	for c := range s.near {
		if s.near[c] < 0 || s.land[c] == noLand || float64(s.far[c]) <= .75 || s.side(int32(c))*out > 0 {
			continue
		}
		dx, dz := s.ahead(int(s.near[c]))
		dx, dz = math.Abs(dx), math.Abs(dz)
		switch walk := body + 1.3 + .75*min(dx, dz)/max(dx, dz); { // blocks are further apart on a diagonal
		case float64(s.far[c]) <= walk:
			s.board[c] = 1
		case float64(s.far[c]) <= walk+1:
			s.board[c] = 2
		}
	}
	kind := func(x, z int32) uint8 {
		if c := s.col(x, z); c >= 0 {
			return s.board[c]
		}
		return 0
	}
	for c, b := range s.board { // two posts that only meet at a corner get one between them, or there's a gap to fall through
		if b != 1 {
			continue
		}
		x, z := s.xz(int32(c))
		for _, k := range [4][2]int32{{1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
			if o := s.col(x+k[0], z+k[1]); o >= 0 && s.board[o] == 0 && s.near[o] >= 0 && s.land[o] != noLand && kind(x+k[0], z) == 2 && kind(x, z+k[1]) == 2 {
				s.board[o] = 2
			}
		}
	}
}

// stockade is a row of trunks with a plank walk behind it.
func (s *strip) stockade(k *wallLook, c int32, i int, side, out float64, h2 int32) {
	x, z := s.xz(c)
	y, d := h2>>1, math.Abs(side)
	if out == 0 {
		out = 1
	}
	b := s.b
	if d <= .75 {
		top := y + 2 + int32(b.hash(x, 0, z)%3)/2
		for q := max(s.floor, s.land[c]-1); q <= top; q++ {
			s.put(x, q, z, map[bool]string{true: "stripped_spruce_log", false: b.oneOf("spruce_log*4|dark_oak_log", x, 0, z)}[q == top])
		}
		return
	}
	if s.board[c] == 0 { // the walk is on the inside
		if d <= 1.9 && side*out > 0 && b.rnd(x, 2, z) < .25 && s.solid(x, s.land[c], z) {
			s.put(x, s.land[c]+1, z, "mossy_cobblestone|cobblestone|coarse_dirt")
		}
		return
	}
	last := s.board[c] == 2
	s.pave(x, z, h2, b.oneOf(k.walk, x, y, z), k.slab, b.oneOf(k.walk, x, y, z))
	if last {
		t := (s.kerb(x, z, h2, 3.7) + 1) >> 1
		for q := h2>>1 + 1 + h2&1; q <= t+1; q++ {
			s.put(x, q, z, k.rail)
		}
		if i%6 == 0 {
			for q := s.land[c]; q < y; q++ {
				s.put(x, q, z, "stripped_spruce_log")
			}
			if s.q.Lamps && i%24 == 12 {
				s.put(x, t+2, z, "lantern[hanging=false]")
			}
		}
	}
}

func (s *strip) gateway(k *wallLook, g int, body, out float64) {
	b := s.b
	ax, az := s.ahead(g)
	cx, cz := s.x[s.lane.at(g)], s.z[s.lane.at(g)]
	mid := s.col(s.spot(g, 0))
	if mid < 0 {
		return
	}
	y := s.land[mid]
	deck := s.half2(g) >> 1
	s.Marks["gate"] = append(s.Marks["gate"], [3]int32{int32(cx), y, int32(cz)})
	deep := body + 2.3
	for z := int32(cz) - 9; z <= int32(cz)+9; z++ {
		for x := int32(cx) - 9; x <= int32(cx)+9; x++ {
			c := s.col(x, z)
			if c < 0 || s.land[c] == noLand {
				continue
			}
			px, pz := float64(x)+.5-cx, float64(z)+.5-cz
			u, v := px*ax+pz*az, math.Abs(-px*az+pz*ax)
			if math.Abs(u) > 5.1 || v > deep+3 {
				continue
			}
			tall := int32(5)
			if math.Abs(u) > 1.5 {
				tall = 4
			}
			tall = min(tall, deck-y-1)
			if math.Abs(u) <= 2.5 { // the way through, and a little ground outside it
				if v <= deep+3 && s.land[c]-y <= 3 {
					for q := y + 1; q <= y+tall; q++ {
						s.dig(x, q, z)
					}
					for q := s.land[c] + 1; q < y; q++ {
						s.soil(x, q, z, "dirt")
					}
					s.put(x, y, z, b.oneOf("cobblestone*3|gravel*2|andesite*2|dirt_path", x, 0, z))
				}
				if v <= body+.2 && v > body-.8 && y+tall+1 < deck && !k.timber {
					s.put(x, y+tall, z, "iron_bars")
				}
				if v <= deep && v > body {
					for q := y + tall + 1; q <= deck; q++ {
						s.put(x, q, z, k.trim)
					}
				}
				if k.timber && v <= .8 {
					for q := y + tall + 1; q <= deck+2; q++ {
						s.put(x, q, z, k.trim)
					}
				}
				continue
			}
			if v <= deep {
				n := k.mid
				if math.Abs(u) < 3.6 {
					n = k.trim
				}
				if k.timber {
					if v > 1.9 {
						continue
					}
					n = k.trim
				}
				for q := max(s.floor, min(y, s.land[c])-1); q < deck; q++ {
					s.put(x, q, z, b.oneOf(n, x, q, z))
				}
				if v > body {
					s.put(x, deck, z, b.oneOf(k.high, x, deck, z))
				}
			}
		}
	}
	if s.q.Lamps { // a lantern on a post each side, outside and in
		for _, w := range []float64{-1, 1} {
			for _, u := range []int{-4, 4} {
				x, z := s.spot(g+u, w*(deep+1.5))
				if c := s.col(x, z); c >= 0 && s.land[c] != noLand && s.solid(x, s.land[c], z) && s.land[c] >= y-2 && s.land[c] <= y+2 {
					s.room(x, z, s.land[c]+1, s.land[c]+3)
					s.put(x, s.land[c]+1, z, k.rail)
					s.put(x, s.land[c]+2, z, "lantern[hanging=false]")
				}
			}
		}
	}
}

func (s *strip) tower(k *wallLook, t *tower, body, out float64) {
	b := s.b
	r := t.r
	each := func(r float64, f func(x, z int32, d, a float64)) {
		m := int32(math.Ceil(r))
		for z := t.z - m; z <= t.z+m; z++ {
			for x := t.x - m; x <= t.x+m; x++ {
				if d := math.Hypot(float64(x-t.x), float64(z-t.z)); d <= r {
					f(x, z, d, math.Atan2(float64(z-t.z), float64(x-t.x)))
				}
			}
		}
	}
	// The door is on the side away from trouble.
	way := -1.0
	if out != 0 {
		way = -out
	}
	ax, az := s.ahead(t.i)
	nx, nz := -az*way, ax*way
	step := func(u, v float64) (int32, int32) { // v out through the door, u across it
		return t.x + int32(math.Round(nx*v+ax*u)), t.z + int32(math.Round(nz*v+az*u))
	}
	ground := t.level - 5
	if c := s.col(step(0, r+1.5)); c >= 0 && s.land[c] != noLand {
		ground = min(ground, s.land[c])
	} else if c := s.col(t.x, t.z); c >= 0 && s.land[c] != noLand {
		ground = min(ground, s.land[c])
	}
	wall := func(x, q, z int32) string {
		f := float64(q-ground)/float64(t.top-ground) + (b.clump(x, q, z)-.5)*.4
		if k.timber {
			return b.oneOf("spruce_log*4|dark_oak_log", x, 0, z)
		}
		switch {
		case f < .25:
			return b.oneOf(k.low, x, q, z)
		case f < .75:
			return b.oneOf(k.mid, x, q, z)
		}
		return b.oneOf(k.high, x, q, z)
	}
	s.Marks["tower"] = append(s.Marks["tower"], [3]int32{t.x, ground, t.z}, [3]int32{t.x, t.level, t.z})
	each(r+.45, func(x, z int32, d, a float64) {
		c := s.col(x, z)
		foot := ground - 1
		if c >= 0 && s.land[c] != noLand {
			foot = min(foot, s.land[c]-1)
		}
		foot = max(s.floor, foot)
		ring := d > r-.95
		for q := foot; q < t.top; q++ {
			switch {
			case ring:
				s.put(x, q, z, wall(x, q, z))
			case q == ground:
				s.put(x, q, z, b.oneOf(k.walk, x, q, z))
			case q == t.level:
				s.put(x, q, z, k.floor)
			case q > ground:
				s.dig(x, q, z)
			default:
				s.put(x, q, z, b.oneOf(k.low, x, q, z))
			}
		}
		s.room(x, z, t.top+1, t.top+12)
		s.put(x, t.top, z, b.oneOf(k.walk, x, t.top, z))
	})
	// The walk goes straight through at its own height.
	for c := range s.near {
		i := int(s.near[c])
		if i < 0 || float64(s.far[c]) > 1.1 {
			continue
		}
		x, z := s.xz(int32(c))
		if d := math.Hypot(float64(x-t.x), float64(z-t.z)); d > r-1.6 && d <= r+.5 {
			if w := s.half2(i); !s.loop && (t.i == 0 && i < 2 || t.i == s.n()-1 && i > s.n()-3) {
				continue // nothing beyond the end
			} else if w >= t.level*2-3 && w <= t.level*2+3 {
				s.pave(x, z, max(t.level*2, w), b.oneOf(k.walk, x, 0, z), k.slab, b.oneOf(k.walk, x, 0, z))
				s.put(x, t.level+4, z, wall(x, t.level+4, z))
				s.put(x, t.level+5, z, wall(x, t.level+5, z))
			}
		}
	}
	// Stairs up the inside: to the walk, then to the top.
	from := math.Atan2(nz, nx)*180/math.Pi + 60
	in := r - 1.9
	b.at(t.x-s.at0.X1, drawUp, t.z-s.at0.Z1, 0, func() {
		if t.level > ground+1 {
			from = b.spiral(0, 0, in, ground+1, t.level+1, from, false, k.tread, k.floor) + 40
		}
		b.spiral(0, 0, in, t.level+1, t.top+1, from, false, k.tread, b.oneOf(k.walk, 0, 0, 0))
	})
	for u := 0.0; u <= 1; u += .5 {
		for v := r - 2; v <= r+1.6; v += .5 {
			x, z := step(u, v)
			for q := ground + 1; q <= ground+3; q++ {
				s.dig(x, q, z)
			}
			if d := math.Hypot(float64(x-t.x), float64(z-t.z)); d > r-1 {
				s.put(x, ground, z, b.oneOf(k.walk, x, 0, z))
			}
		}
	}
	if s.q.Lamps {
		x, z := step(2.6, 0)
		if s.mine(x, t.level+4, z) == b.dig && s.solid(x, t.top, z) && s.mine(x, t.level+5, z) == b.dig {
			s.put(x, t.level+5, z, "lantern[hanging=true]")
		}
	}
	each(r+1.45, func(x, z int32, d, a float64) { // a wider top, with teeth
		if d <= r+.45 {
			if d > r-.6 && d <= r+.45 {
				return
			}
			return
		}
		s.room(x, z, t.top+1, t.top+6)
		s.put(x, t.top-1, z, k.slab+"[type=top]")
		s.put(x, t.top, z, b.oneOf(k.high, x, t.top, z))
		s.put(x, t.top+1, z, b.oneOf(k.high, x, t.top+1, z))
		tooth := int(math.Floor((a+math.Pi)/(2*math.Pi)*10*2))%2 == 0
		if t.roof {
			if tooth {
				for q := t.top + 2; q <= t.top+4; q++ {
					s.put(x, q, z, map[bool]string{true: k.trim, false: k.rail}[k.timber])
				}
			}
		} else if tooth {
			s.put(x, t.top+2, z, b.oneOf(k.high, x, t.top+2, z))
		}
	})
	if t.roof { // a tall cap, steeper towards the point
		h := int32(math.Round(r*2)) + 2
		for y := int32(0); y <= h; y++ {
			f := float64(y) / float64(h)
			w := (r + 2.3) * (1 - math.Pow(f, .8))
			under := (r + 2.3) * (1 - math.Pow(float64(y+1)/float64(h), .8))
			each(max(w, .4), func(x, z int32, d, a float64) {
				if d < under-1.1 && y > 0 || y == 0 && d < w-1.6 {
					return
				}
				n := b.oneOf(k.roof, x, y, z)
				if y == 0 && d > w-1 {
					n = k.roofSlab + "[type=top]"
				}
				s.put(x, t.top+5+y, z, n)
			})
		}
		s.put(t.x, t.top+6+h, t.z, k.rail)
		s.put(t.x, t.top+7+h, t.z, "lightning_rod[facing=up]")
	}
}

// gardenWall is a low wall with a pier every few blocks.
func (s *strip) gardenWall(k *wallLook, size int) (*laid, error) {
	s.half = 1.3
	s.lie(.5)
	s.grade(3, .5, 1)
	n := s.n()
	s.how, s.left, s.run = make([]uint8, n), make([]float64, n), make([]float64, n)
	high := int32(size + 2)
	every := 7
	pier := func(i int) bool { return i%every == every/2 && i < n-2 || !s.loop && (i == 1 || i == n-2) }
	gate := -1
	if s.q.Gate && n > 24 {
		gate = n/2/every*every + every/2 + every/2 + 1
	}
	if err := s.clear(func(c int32) bool { return float64(s.far[c]) <= 2 }); err != nil {
		return nil, err
	}
	b := s.b
	for c := range s.near {
		i := int(s.near[c])
		if d := float64(s.far[c]); i < 0 || s.land[c] == noLand || d > .72 {
			continue
		}
		x, z := s.xz(int32(c))
		if gate >= 0 && i >= gate-1 && i <= gate+1 {
			for y := s.land[c] + 1; y <= s.land[c]+4; y++ {
				s.room(x, z, y, y)
			}
			s.put(x, s.land[c], z, "gravel|dirt_path*2")
			continue
		}
		top := int32(math.Round(s.h[i])) + high
		for y := max(s.floor, s.land[c]-1); y <= top; y++ {
			m := k.mid
			if y <= s.land[c]+1 {
				m = k.low
			}
			s.put(x, y, z, b.oneOf(m, x, y, z))
		}
		s.room(x, z, top+2, top+4)
		s.put(x, top+1, z, k.cap)
	}
	for i := 0; i < n; i++ {
		if !pier(i) {
			continue
		}
		x, z := s.spot(i, 0)
		c := s.col(x, z)
		if c < 0 || s.land[c] == noLand {
			continue
		}
		top := int32(math.Round(s.h[i])) + high + 1
		for y := max(s.floor, s.land[c]-1); y <= top; y++ {
			s.put(x, y, z, b.oneOf("stone_bricks*4|andesite|mossy_stone_bricks", x, y, z))
		}
		if s.q.Lamps && i/every%4 == 1 {
			s.put(x, top+1, z, "lantern[hanging=false]")
		} else {
			s.put(x, top+1, z, k.cap)
		}
	}
	return s.finish(), nil
}
