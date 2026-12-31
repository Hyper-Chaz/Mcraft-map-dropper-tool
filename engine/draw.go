package main

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Draw it: a line drawn on the Live Map becomes a road, a river, a wall, a railway or a roller coaster. The line is
// smoothed, given a height all the way along that suits the land, and only then built. Only the land near it is touched.

type drawAsk struct {
	Do    string       `json:"do"`
	Kind  string       `json:"kind"`
	Style string       `json:"style"`
	Wide  int          `json:"wide"` // how wide it is, or how big the hills are on a coaster
	Pts   [][2]float64 `json:"pts"`
	Loop  bool         `json:"loop"`
	Lamps bool         `json:"lamps"`
	Gate  bool         `json:"gate"` // a gateway in a wall

	Snap string `json:"snap,omitempty"` // off builds it as it was drawn. Anything else tidies it
	ID   string `json:"id,omitempty"`   // the line on the plan it is, if it's one of those
	Plan bool   `json:"plan,omitempty"` // it's worked out on the plan, as MapDrop can't see the world
}

const (
	drawLong   = 1500 // the longest line, in blocks
	drawAcross = 640  // and the most ground it can cover from side to side
	drawNear   = 24   // how far from the line the land can be reshaped
	drawUp     = 4    // the toolkit's heights are this much more than the world's
)

const (
	onLand = iota
	onBridge
	inTunnel
)

// lane is the line once it's been smoothed, as points a block apart.
type lane struct {
	x, z, g, h []float64 // where it goes, how high the land is there, and how high the thing being built is
	wet        []float64 // the height of any water it crosses, or dry
	how        []uint8   // onLand, onBridge or inTunnel
	loop       bool
	left       []float64 // for each run of bridge or tunnel: how far along it this is
	run        []float64 // and how long it is
}

const dry = -1000.0

func (l *lane) n() int { return len(l.x) }

// at wraps round a loop, and stops at the ends of anything else.
func (l *lane) at(i int) int {
	n := l.n()
	if l.loop {
		return ((i % n) + n) % n
	}
	return max(0, min(n-1, i))
}

// ahead is the way the line is going at a point.
func (l *lane) ahead(i int) (float64, float64) {
	a, b := l.at(i-2), l.at(i+2)
	dx, dz := l.x[b]-l.x[a], l.z[b]-l.z[a]
	if d := math.Hypot(dx, dz); d > 1e-6 {
		return dx / d, dz / d
	}
	return 1, 0
}

// evenly puts points a set distance apart along a line.
func evenly(p [][2]float64, loop bool, step float64) [][2]float64 {
	if loop {
		p = append(slices.Clone(p), p[0])
	}
	all := 0.0
	for i := 1; i < len(p); i++ {
		all += math.Hypot(p[i][0]-p[i-1][0], p[i][1]-p[i-1][1])
	}
	n := max(1, int(math.Round(all/step)))
	step = all / float64(n)
	out := [][2]float64{p[0]}
	gone, want := 0.0, step
	for i := 1; i < len(p) && len(out) <= n; i++ {
		d := math.Hypot(p[i][0]-p[i-1][0], p[i][1]-p[i-1][1])
		for d > 0 && want <= gone+d+1e-9 && len(out) <= n {
			t := (want - gone) / d
			out = append(out, [2]float64{p[i-1][0] + (p[i][0]-p[i-1][0])*t, p[i-1][1] + (p[i][1]-p[i-1][1])*t})
			want += step
		}
		gone += d
	}
	if loop && len(out) > 1 {
		out = out[:len(out)-1]
	}
	return out
}

// blur evens out a list of numbers, keeping its ends where they are unless it's a loop.
func blur(v []float64, by float64, loop bool) []float64 {
	n := len(v)
	r := int(math.Ceil(by * 3))
	w := make([]float64, 2*r+1)
	all := 0.0
	for i := range w {
		d := float64(i - r)
		w[i] = math.Exp(-d * d / (2 * by * by))
		all += w[i]
	}
	get := func(i int) float64 {
		if loop {
			return v[((i%n)+n)%n]
		}
		if i < 0 { // turned about the end, which holds it still
			return 2*v[0] - v[min(n-1, -i)]
		} else if i >= n {
			return 2*v[n-1] - v[max(0, 2*n-2-i)]
		}
		return v[i]
	}
	out := make([]float64, n)
	for i := range v {
		t := 0.0
		for k, q := range w {
			t += q * get(i+k-r)
		}
		out[i] = t / all
	}
	return out
}

// trace turns what a finger drew into a lane. soft is how gentle its bends have to be.
func trace(q drawAsk, soft float64) (*lane, error) {
	var p [][2]float64
	for _, a := range q.Pts {
		if math.IsNaN(a[0]+a[1]) || math.Abs(a[0]) > 3e7 || math.Abs(a[1]) > 3e7 {
			return nil, errors.New("That line is off the map.")
		}
		if len(p) == 0 || math.Hypot(a[0]-p[len(p)-1][0], a[1]-p[len(p)-1][1]) > .3 {
			p = append(p, a)
		}
	}
	if len(p) < 2 {
		return nil, errors.New("Draw a longer line.")
	}
	if q.Loop && math.Hypot(p[0][0]-p[len(p)-1][0], p[0][1]-p[len(p)-1][1]) < 2 {
		p = p[:len(p)-1]
	}
	p = evenly(p, q.Loop, 1)
	if len(p) < 12 {
		return nil, errors.New("That line is too short. Draw it at least 12 blocks long.")
	}
	if len(p) > drawLong {
		return nil, fmt.Errorf("That line is about %d blocks long. The most is %d, so draw it in two goes.", len(p), drawLong)
	}
	if q.Snap != "off" {
		p = straighten(p, q.Loop)
		if q.Kind == "river" { // water looks wrong dead straight
			p = meander(p, q.Loop, .9+float64(q.Wide)*.12)
		}
	}
	l := &lane{loop: q.Loop}
	x, z := make([]float64, len(p)), make([]float64, len(p))
	for i, a := range p {
		x[i], z[i] = a[0], a[1]
	}
	soft = min(soft, float64(len(p))/8)
	x, z = blur(x, soft, q.Loop), blur(z, soft, q.Loop)
	for i := range p {
		p[i] = [2]float64{x[i], z[i]}
	}
	lo, hi := p[0], p[0]
	for _, a := range evenly(p, q.Loop, 1) {
		l.x, l.z = append(l.x, a[0]), append(l.z, a[1])
		lo, hi = [2]float64{min(lo[0], a[0]), min(lo[1], a[1])}, [2]float64{max(hi[0], a[0]), max(hi[1], a[1])}
	}
	if hi[0]-lo[0] > drawAcross || hi[1]-lo[1] > drawAcross {
		return nil, fmt.Errorf("That line covers too much ground. It can go up to %d blocks from side to side.", drawAcross)
	}
	return l, nil
}

// box is the ground a lane could touch.
func (l *lane) box(r int32) Box {
	b := Box{1 << 30, 1 << 30, -1 << 30, -1 << 30, 0}
	for i := range l.x {
		x, z := int32(math.Floor(l.x[i])), int32(math.Floor(l.z[i]))
		b = b.join(Box{x - r, z - r, x + r, z + r, 0})
	}
	return b
}

// chunks lists the pieces of the world within reach of the line.
func (l *lane) chunks(r int32) map[[2]int32]bool {
	out := map[[2]int32]bool{}
	for i := range l.x {
		x, z := int32(math.Floor(l.x[i])), int32(math.Floor(l.z[i]))
		for a := (x - r) >> 4; a <= (x+r)>>4; a++ {
			for b := (z - r) >> 4; b <= (z+r)>>4; b++ {
				out[[2]int32{a, b}] = true
			}
		}
	}
	return out
}

// strip is the land either side of a lane, and what's being made of it.
type strip struct {
	*lane
	q     drawAsk
	b     *bld
	have  *Volume
	kinds []uint8
	names []string
	at0   Box
	w, d  int32
	near  []int32   // the nearest point of the line to each column, or -1
	far   []float32 // and how far off it is
	land  []int32   // the top of the ground in each column
	pond  []int32   // the top of any water over it
	made  []bool    // something's been built there
	to    []int32   // how high the ground is to be
	floor int32     // the lowest layer that may be touched
	half  float64
	look  *drawLook
	dug   *Volume // trees to come out
	trees int
	Say   []string
	Carts [][3]int32
	Marks map[string][][3]int32 // where the gateway, towers and stations are
	spans []int                 // where each pier of a bridge stands, along the line
	board []uint8               // the walk behind a stockade
	broad func(i int) float64   // how wide it is at a point, where that changes
}

const noLand = -1000

func (s *strip) col(x, z int32) int32 {
	if !s.at0.has(x, z) {
		return -1
	}
	return (z-s.at0.Z1)*s.w + x - s.at0.X1
}

func (s *strip) xz(c int32) (int32, int32) { return s.at0.X1 + c%s.w, s.at0.Z1 + c/s.w }

// side is how far a column is to the right of the line, or to the left if it's less than nothing.
func (s *strip) side(c int32) float64 {
	i := int(s.near[c])
	x, z := s.xz(c)
	dx, dz := s.ahead(i)
	if (float64(x)+.5-s.x[i])*-dz+(float64(z)+.5-s.z[i])*dx < 0 {
		return -float64(s.far[c])
	}
	return float64(s.far[c])
}

// spot is the column beside a point of the line.
func (s *strip) spot(i int, side float64) (int32, int32) {
	i = s.lane.at(i)
	dx, dz := s.ahead(i)
	return int32(math.Floor(s.x[i] - dz*side)), int32(math.Floor(s.z[i] + dx*side))
}

func (s *strip) put(x, y, z int32, n string) {
	if y > -64 && y < 320 && y >= s.floor {
		s.b.set(x-s.at0.X1, y+drawUp, z-s.at0.Z1, n)
	}
}

func (s *strip) dig(x, y, z int32) { s.put(x, y, z, "air") }

// soil lays a block of ground by its own name in the game.
func (s *strip) soil(x, y, z int32, n string) {
	if st, ok := chosen(n); ok && y > -64 && y < 320 && y >= s.floor {
		s.b.v.Set(x-s.at0.X1, y+drawUp, z-s.at0.Z1, s.b.v.intern(st))
	}
}

func (s *strip) mine(x, y, z int32) uint16 { return s.b.v.At(x-s.at0.X1, y+drawUp, z-s.at0.Z1) }

func (s *strip) kind(x, y, z int32) uint8 { return s.kinds[s.have.At(x, y, z)] }

// solid says whether a spot will hold something up once everything's been built.
func (s *strip) solid(x, y, z int32) bool {
	if id := s.mine(x, y, z); id == s.b.dig {
		return false
	} else if id != 0 {
		return s.b.v.States[id].Pass == passSolid
	}
	k := s.kind(x, y, z)
	return k == kLand || k == kMade && s.have.States[s.have.At(x, y, z)].Pass == passSolid
}

// survey finds the ground along the line.
func survey(q drawAsk, l *lane, have *Volume, floor int32) (*strip, error) {
	r := int32(drawNear)
	s := &strip{lane: l, q: q, have: have, at0: l.box(r), floor: floor, Marks: map[string][][3]int32{}}
	s.w, s.d = s.at0.X2-s.at0.X1+1, s.at0.Z2-s.at0.Z1+1
	s.b = newBld("Drawn", 7)
	s.b.calm = true
	a := s.w * s.d
	s.near, s.far, s.land, s.pond, s.made, s.to = make([]int32, a), make([]float32, a), make([]int32, a), make([]int32, a), make([]bool, a), make([]int32, a)
	for c := range s.near {
		s.near[c], s.far[c], s.land[c], s.pond[c], s.to[c] = -1, 1e6, noLand, noLand, noLand
	}
	for i := range l.x {
		cx, cz := int32(math.Floor(l.x[i])), int32(math.Floor(l.z[i]))
		for z := cz - r; z <= cz+r; z++ {
			for x := cx - r; x <= cx+r; x++ {
				if c := s.col(x, z); c >= 0 {
					if d := float32(math.Hypot(float64(x)+.5-l.x[i], float64(z)+.5-l.z[i])); d < s.far[c] && d <= float32(r) {
						s.near[c], s.far[c] = int32(i), d
					}
				}
			}
		}
	}
	for c, i := range s.near { // how far it is from the line itself, not from the points along it, so straight edges come out even
		if i < 0 {
			continue
		}
		x, z := s.xz(int32(c))
		for _, a := range [2]int{int(i) - 1, int(i)} {
			a, b := l.at(a), l.at(a+1)
			dx, dz := l.x[b]-l.x[a], l.z[b]-l.z[a]
			t := ((float64(x)+.5-l.x[a])*dx + (float64(z)+.5-l.z[a])*dz) / max(1e-9, dx*dx+dz*dz)
			t = max(0, min(1, t))
			s.far[c] = min(s.far[c], float32(math.Hypot(float64(x)+.5-l.x[a]-dx*t, float64(z)+.5-l.z[a]-dz*t)))
		}
	}
	s.kinds, s.names = make([]uint8, len(have.States)), make([]string, len(have.States))
	for i, st := range have.States {
		s.kinds[i], s.names[i] = kindOf(st), bare(st)
	}
	s.kinds[0] = kAir
	stacks := map[[2]int32][]int32{}
	for k := range have.Sections {
		c := [2]int32{k[0], k[2]}
		stacks[c] = append(stacks[c], k[1])
	}
	for _, l := range stacks {
		slices.SortFunc(l, func(a, b int32) int { return int(b - a) })
	}
	seen := false
	for c := range s.near {
		if s.near[c] < 0 {
			continue
		}
		x, z := s.xz(int32(c))
		top, thick := int32(noLand), int32(0)
	down:
		for _, k := range stacks[[2]int32{x >> 4, z >> 4}] {
			sec := have.Sections[[3]int32{x >> 4, k, z >> 4}]
			for y := int32(15); y >= 0; y-- {
				id := sec.B[y<<8|(z&15)<<4|(x&15)]
				if id == 0 {
					continue
				}
				h := k<<4 | y
				switch s.kinds[id] {
				case kLand:
					s.land[c] = h
					break down
				case kWater:
					s.pond[c] = max(s.pond[c], h)
				case kMade, kLog:
					if s.kinds[id] == kMade && have.States[id].Pass == passSolid {
						if thick++; top == noLand {
							top = h
						}
					}
				}
			}
		}
		if s.land[c] == noLand {
			continue
		}
		seen = true
		if top == s.land[c]+1 && thick == 1 { // a path or paving lying on the ground
			s.land[c] = top
		} else if top != noLand {
			s.made[c] = true
		}
		s.to[c] = s.land[c]
	}
	if !seen {
		return nil, errors.New("MapDrop couldn't see any ground along that line.")
	}
	return s, nil
}

// lie works out how high the land and any water are along the middle of the line.
func (s *strip) lie(half float64) {
	n := s.n()
	s.g, s.wet = make([]float64, n), make([]float64, n)
	last := math.NaN()
	for i := range s.g {
		t, k, w, wl := 0.0, 0.0, 0.0, dry
		for o := -half; o <= half+.01; o += max(.5, half/3) {
			c := s.col(s.spot(i, o))
			if c < 0 || s.land[c] == noLand {
				continue
			}
			k++
			t += float64(s.land[c])
			if s.pond[c] > s.land[c] {
				w++
				wl = max(wl, float64(s.pond[c]))
			}
		}
		if s.wet[i] = dry; k > 0 {
			if last = t / k; w/k > .3 {
				s.wet[i] = wl
			}
		}
		s.g[i] = last
	}
	for i := n - 1; i >= 0; i-- { // a gap in what's known takes the height beside it
		if math.IsNaN(s.g[i]) {
			s.g[i] = s.g[min(n-1, i+1)]
		}
	}
}

// hold limits how fast a list can rise and fall. up keeps the high spots and fills in the low ones; otherwise it's the reverse.
func hold(v []float64, slope float64, loop, up bool) []float64 {
	o, n := slices.Clone(v), len(v)
	pick := func(a, b float64) float64 {
		if up {
			return max(a, b-slope)
		}
		return min(a, b+slope)
	}
	turns := 1
	if loop {
		turns = 2
	}
	for range turns {
		for i := range n {
			if i > 0 || loop {
				o[i] = pick(o[i], o[(i+n-1)%n])
			}
		}
		for i := n - 1; i >= 0; i-- {
			if i < n-1 || loop {
				o[i] = pick(o[i], o[(i+1)%n])
			}
		}
	}
	return o
}

// grade gives the line a height that follows the land without being too steep, and keeps it clear of water.
func (s *strip) grade(soft, slope, over float64) {
	g := slices.Clone(s.g)
	for i, w := range s.wet {
		if w != dry {
			g[i] = max(g[i], w+over)
		}
	}
	g = blur(g, soft, s.loop)
	hi, lo := hold(g, slope, s.loop, true), hold(g, slope, s.loop, false)
	n := len(g)
	s.h = make([]float64, n)
	for i := range g {
		s.h[i] = (hi[i] + lo[i]) / 2
		if !s.loop { // it starts and ends on the ground
			a, b := float64(i)*slope, float64(n-1-i)*slope
			s.h[i] = max(s.g[0]-a, min(s.g[0]+a, s.h[i]))
			s.h[i] = max(s.g[n-1]-b, min(s.g[n-1]+b, s.h[i]))
		}
	}
	need := make([]float64, n)
	for i, w := range s.wet {
		if need[i] = -900; w != dry {
			need[i] = w + over
		}
	}
	for i, v := range hold(need, slope, s.loop, true) {
		s.h[i] = max(s.h[i], v)
	}
}

// runs decides where it's on a bridge and where it's in a tunnel.
func (s *strip) runs(bridge, tunnel float64) {
	n := s.n()
	s.how, s.left, s.run = make([]uint8, n), make([]float64, n), make([]float64, n)
	for i := range s.how {
		low, high := math.Inf(1), math.Inf(1)
		for o := -s.half - 1; o <= s.half+1.01; o++ {
			if c := s.col(s.spot(i, o)); c >= 0 && s.land[c] != noLand {
				low, high = min(low, float64(s.land[c])), min(high, float64(s.land[c]))
			}
		}
		if s.wet[i] != dry && s.h[i] > s.wet[i] || s.h[i]-low >= bridge {
			s.how[i] = onBridge
		} else if high-s.h[i] >= tunnel {
			s.how[i] = inTunnel
		}
	}
	// Join up short gaps, then drop anything too short to be worth it.
	each := func(f func(from, to int, how uint8)) {
		start := 0
		if s.loop {
			for start < n && s.how[start] == s.how[(start+n-1)%n] {
				start++
			}
			start %= n
		}
		for a := 0; a < n; {
			b := a
			for b+1 < n && s.how[(start+b+1)%n] == s.how[(start+a)%n] {
				b++
			}
			f(start+a, start+b, s.how[(start+a)%n])
			a = b + 1
		}
	}
	set := func(a, b int, how uint8) {
		for i := a; i <= b; i++ {
			s.how[i%n] = how
		}
	}
	each(func(a, b int, how uint8) {
		if p, q := s.how[(a+n-1)%n], s.how[(b+1)%n]; how == onLand && b-a < 6 && p == q && p != onLand && b-a < n-2 && (s.loop || a > 0 && b < n-1) {
			set(a, b, p)
		}
	})
	each(func(a, b int, how uint8) {
		if how == inTunnel && b-a < 9 || how == onBridge && b-a < 5 && !slices.ContainsFunc(s.wet[min(a, n-1):min(b+1, n)], func(w float64) bool { return w != dry }) {
			set(a, b, onLand)
		}
	})
	each(func(a, b int, how uint8) {
		for i := a; i <= b; i++ {
			s.left[i%n], s.run[i%n] = float64(i-a), float64(b-a+1)
		}
	})
}

func (s *strip) count(how uint8) (n int) {
	for i := range s.how {
		if s.how[i] == how && (s.left[i] == 0) {
			n++
		}
	}
	return
}

// bank works out the slopes either side of something half wide: up to the land where it's cut in, down to it where it's
// built up. reach is how far they may go.
func (s *strip) bank(half, cut, fill float64) {
	for c := range s.near {
		i := s.near[c]
		if i < 0 || s.land[c] == noLand || s.how[i] != onLand || s.pond[c] > s.land[c] || s.made[c] && float64(s.far[c]) > half {
			continue
		}
		x, z := s.xz(int32(c))
		g, h, d := float64(s.land[c]), math.Floor(s.h[i]+.01), float64(s.far[c])
		wide := half
		if s.broad != nil {
			wide = s.broad(int(i))
		}
		out := max(0, d-wide)
		if out > 0 {
			out = max(0, out+ripple(x, z)*.6*min(1, out/3))
		}
		if g > h {
			s.to[c] = int32(math.Round(min(g, h+out*cut)))
		} else {
			s.to[c] = int32(math.Round(max(g, h-out*fill)))
		}
	}
}

// clear takes out the trees that are in the way, whole.
func (s *strip) clear(hit func(c int32) bool) error {
	tiles := map[[2]int32]Box{}
	low := int32(319)
	for c := range s.near {
		if s.near[c] < 0 || s.land[c] == noLand {
			continue
		}
		low = min(low, s.land[c])
		if hit(int32(c)) {
			x, z := s.xz(int32(c))
			k := [2]int32{x >> 6, z >> 6}
			if b, ok := tiles[k]; ok {
				tiles[k] = b.join(Box{x, z, x, z, 0})
			} else {
				tiles[k] = Box{x, z, x, z, 0}
			}
		}
	}
	gone := map[[2]int32]bool{}
	for _, b := range tiles {
		room := b.grow(10)
		sub := newVolume()
		sub.States, sub.index = s.have.States, s.have.index
		for k, sec := range s.have.Sections {
			if k[0] >= room.X1>>4 && k[0] <= room.X2>>4 && k[2] >= room.Z1>>4 && k[2] <= room.Z2>>4 && k[1] >= (low-8)>>4 {
				sub.Sections[k] = sec
			}
		}
		set, trunks, err := fell(sub, b, false, func(x, z int32) bool { c := s.col(x, z); return c >= 0 && s.near[c] >= 0 && hit(c) })
		if err != nil {
			return err
		}
		eachBlock(set, func(x, y, z int32, _ uint16, _ bool) { s.dig(x, y, z) })
		for _, t := range trunks {
			gone[t] = true
		}
	}
	s.trees = len(gone)
	return nil
}

// shape moves the land to where bank put it.
func (s *strip) shape() {
	for c := range s.near {
		if s.near[c] < 0 || s.land[c] == noLand || s.to[c] == s.land[c] {
			continue
		}
		x, z := s.xz(int32(c))
		g, t := s.land[c], s.to[c]
		skin := s.names[s.have.At(x, g, z)]
		if skin == "grass_path" || skin == "farmland" || topSoil[skin] == "" && !bareRock[skin] {
			skin = "grass_block"
		}
		under := topSoil[skin]
		if under == "" {
			under = skin
		}
		if bareRock[skin] && t > g { // build up with one kind of rock, whatever happened to be on top
			skin, under = "stone", "stone"
		}
		for y := max(g, t) + 1; ; y++ { // what grew there
			if k := s.kind(x, y, z); k != kPlant && k != kLeaf {
				break
			}
			s.dig(x, y, z)
		}
		if t < g {
			for y := t + 1; y <= g; y++ {
				s.dig(x, y, z)
			}
			rock := bareRock[s.names[s.have.At(x, t, z)]]
			if !rock || g-t < 4 || s.b.clump(x, 5, z) < .62 {
				s.soil(x, t, z, skin)
				if t > s.floor && s.kind(x, t-1, z) == kLand && s.names[s.have.At(x, t-1, z)] != "bedrock" {
					s.soil(x, t-1, z, under)
				}
			}
			continue
		}
		if livingTop[s.names[s.have.At(x, g, z)]] || s.names[s.have.At(x, g, z)] == "grass_path" {
			s.soil(x, g, z, under)
		}
		for y := g + 1; y < t; y++ {
			s.soil(x, y, z, under)
		}
		s.soil(x, t, z, skin)
	}
}

// room empties the space above a column up to a height.
func (s *strip) room(x, z, y1, y2 int32) {
	for y := y1; y <= y2; y++ {
		if s.have.At(x, y, z) != 0 || s.mine(x, y, z) != 0 {
			s.dig(x, y, z)
		}
	}
	for y := y2 + 1; s.kind(x, y, z) == kPlant; y++ { // the top half of something tall
		s.dig(x, y, z)
	}
}

// seal stops water pouring into anything that's been dug out beside it.
func (s *strip) seal(with string) {
	var leaks [][3]int32
	eachBlock(s.b.v, func(x, y, z int32, id uint16, _ bool) {
		if id != s.b.dig {
			return
		}
		x, y, z = x+s.at0.X1, y-drawUp, z+s.at0.Z1
		for _, d := range [][3]int32{{1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}, {0, 1, 0}} {
			p := [3]int32{x + d[0], y + d[1], z + d[2]}
			if s.kind(p[0], p[1], p[2]) == kWater && s.mine(p[0], p[1], p[2]) == 0 {
				leaks = append(leaks, p)
				if d[1] == 0 {
					leaks[len(leaks)-1] = [3]int32{x, y, z}
				}
			}
		}
	})
	for _, p := range leaks {
		if c := s.col(p[0], p[2]); c >= 0 && s.near[c] >= 0 && float64(s.far[c]) <= s.half+.5 && s.how[s.near[c]] != inTunnel {
			continue // not across the way through
		}
		s.put(p[0], p[1], p[2], with)
	}
}

// laid is a drawn line, ready to build.
type laid struct {
	to    *Volume // the blocks to set, where they go in the world
	ex    []Extra
	line  [][3]float64 // for the map: where it goes, and whether it's on a bridge or in a tunnel
	say   string
	warn  string
	long  int
	carts [][3]int32
	marks map[string][][3]int32
	hits  [][2]int32 // columns where something built would be cut into
	hit   int        // and how many of its blocks
	chest int
}

// tally says how many of something there are, or nothing if there are none.
func tallyOf(n int, one, many string) string {
	if n == 0 {
		return ""
	} else if n == 1 {
		return "1 " + one
	}
	return fmt.Sprint(n, " ", many)
}

// settle puts right what the game wouldn't leave alone: sand and gravel with nothing under them, and plants on paving.
func (s *strip) settle() {
	type cell [3]int32
	var loose, weeds []cell
	eachBlock(s.b.v, func(x, y, z int32, id uint16, _ bool) {
		if id == s.b.dig {
			return
		}
		x, y, z = x+s.at0.X1, y-drawUp, z+s.at0.Z1
		n := bare(s.b.v.States[id])
		if falls(s.b.v.States[id].Name) && !s.solid(x, y-1, z) {
			loose = append(loose, cell{x, y, z})
		}
		if topSoil[n] == "" && s.kind(x, y+1, z) == kPlant && s.mine(x, y+1, z) == 0 {
			weeds = append(weeds, cell{x, y + 1, z})
		}
	})
	for _, p := range loose {
		s.put(p[0], p[1], p[2], "cobblestone")
	}
	for _, p := range weeds {
		for y := p[1]; s.kind(p[0], y, p[2]) == kPlant; y++ {
			s.dig(p[0], y, p[2])
		}
	}
}

func (s *strip) finish() *laid {
	s.settle()
	s.b.v.connect()
	o := &laid{to: newVolume(), long: s.n(), carts: s.Carts, marks: s.Marks}
	ids := make([]uint16, len(s.b.v.States))
	dig := digIn(o.to)
	struck := map[[2]int32]bool{}
	eachBlock(s.b.v, func(x, y, z int32, id uint16, _ bool) {
		x, y, z = x+s.at0.X1, y-drawUp, z+s.at0.Z1
		h := s.have.At(x, y, z)
		if c := s.col(x, z); h == 0 || c < 0 || s.kinds[h] != kMade || !s.made[c] {
			return
		}
		if isContainer(s.names[h]) {
			o.chest++
		}
		if s.have.States[h].Pass == passSolid && (id == s.b.dig || s.b.v.States[id].Name != s.have.States[h].Name) {
			o.hit++
			if k := [2]int32{x, z}; !struck[k] {
				struck[k] = true
				o.hits = append(o.hits, k)
			}
		}
	})
	eachBlock(s.b.v, func(x, y, z int32, id uint16, wet bool) {
		if id == s.b.dig {
			o.to.Set(x+s.at0.X1, y-drawUp, z+s.at0.Z1, dig)
			return
		}
		if ids[id] == 0 {
			ids[id] = o.to.intern(s.b.v.States[id])
		}
		o.to.put(x+s.at0.X1, y-drawUp, z+s.at0.Z1, ids[id], wet)
	})
	for _, e := range s.b.extras {
		e.X, e.Y, e.Z = e.X+s.at0.X1, e.Y-drawUp, e.Z+s.at0.Z1
		o.ex = append(o.ex, e)
	}
	for i := range s.x {
		o.line = append(o.line, [3]float64{math.Round(s.x[i]*10) / 10, math.Round(s.z[i]*10) / 10, float64(s.how[i])})
	}
	var l []string
	add := func(t string) {
		if t != "" {
			l = append(l, t)
		}
	}
	add(fmt.Sprintf("%d blocks long", s.n()))
	for _, t := range s.Say {
		add(t)
	}
	add(tallyOf(s.count(onBridge), "bridge", "bridges"))
	add(tallyOf(s.count(inTunnel), "tunnel", "tunnels"))
	if s.trees > 0 {
		add(tallyOf(s.trees, "tree comes out", "trees come out"))
	}
	o.say = strings.Join(l, ", ") + "."
	return o
}

// planDraw works out everything a drawn line will change. have is the land round it.
func planDraw(q drawAsk, have *Volume, floor int32) (*laid, error) {
	switch q.Kind {
	case "road":
		return planRoad(q, have, floor)
	case "river":
		return planRiver(q, have, floor)
	case "wall":
		return planWall(q, have, floor)
	case "rail", "coaster":
		return planRail(q, have, floor)
	}
	return nil, errors.New("MapDrop doesn't know how to draw that.")
}

// softness is how gently each kind of line has to bend.
func (q drawAsk) softness() float64 {
	switch q.Kind {
	case "wall":
		return 1.6
	case "river":
		return 4
	case "coaster":
		return 5
	case "rail":
		return 6
	}
	return 2.5 + float64(q.Wide)*.35
}
