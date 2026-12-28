package main

import (
	"math"
	"strings"
)

// Natural land. The biomes in terrain.go are hills of noise. This land is worn into shape instead: rain runs down it and
// gathers into streams, the streams cut valleys and join into rivers, slopes slip where they get too steep, and what
// grows depends on how high, how steep and how damp each spot is. It's planned whole, then laid a piece at a time.

type wild struct {
	about  string
	amp    float64 // height of the highest ground, on land about 500 blocks across
	wear   int     // rounds of rain
	bite   float64 // how hard each one cuts
	creep  float64 // how much hilltops round off
	talus  float64 // the steepest a slope gets before it slips, in blocks up for each block along
	rough  float64 // small bumps, in blocks
	stream float64 // how many blocks of ground must drain through a spot for a stream to run there. 0 for none
	wide   float64
	bank   float64 // width of the level ground beside a stream
	lakes  float64 // for every 100,000 blocks of land
	lakeR  float64
	sea    string  // "", south or round
	main   float64 // half the width of a river, or an arm of the sea, that crosses the whole land. 0 for none
	loops  float64 // how much it winds
	raw    func(t *terra, x, z float64) float64
	shape  func(t *terra, x, z, h float64) float64
	paint  func(t *terra, s *spot) (top, under, rock string)
	grow   func(t *terra, s *spot, r float64) string
	growth []growth
	bed    string
	open   bool    // keeps its height at every size
	thaw   float64 // how much higher the snow starts on very big land, which is higher all over
}

// growth is one layer of trees, bushes or rocks. Layers go down biggest first, so small things fit round big ones.
type growth struct {
	kind string
	size int32
	gap  int32 // blocks each one keeps to itself
	per  func(t *terra, s *spot) float64
}

// spot is what the land is like at one place.
type spot struct {
	x, z  int32
	h     int32
	steep int32   // drop to the lowest block beside it
	slope float64 // over a few blocks, 1 being 45 degrees
	near  float64 // blocks to the nearest water, up to 24
	wood  float64 // 0 in open country, 1 in deep forest
	damp  float64
	patch float64 // changes every few steps
	high  float64 // 0 at the bottom, 1 at the highest peaks
	edge  float64 // blocks to the side of the land
}

// terra is a piece of natural land while it's being planned, and what's needed afterwards to lay it.
type terra struct {
	b     *bld
	l     *land
	w     *wild
	top   float64 // height of the peaks
	size  float64 // the shorter side
	W, D  float64
	level []int16 // the bed under water
	near  []uint8 // quarter blocks to water
	line  [][2]float64
	turn  bool
	wells [][3]float64
}

type channel struct {
	x, z, hw float64
	lv       int32
}

func (t *terra) rim(x, z float64) float64 {
	q := min(x, z, t.W-1-x)
	if t.w.sea != "south" {
		q = min(q, t.D-1-z)
	}
	return q
}

func (b *bld) wildLayout(bi *biome, x1, z1, w, d int32, hills float64, blend bool) *land {
	k := bi.wild
	l := &land{bi: bi, x1: x1, z1: z1, w: w, d: d, liquid: "water", hills: hills, hs: make([]int32, w*d), wet: make([]bool, w*d)}
	t := &terra{b: b, l: l, w: k, W: float64(w), D: float64(d), size: float64(min(w, d)), level: make([]int16, w*d), near: make([]uint8, w*d)}
	l.terra = t
	scale := max(.16, min(1.3, math.Pow(t.size/460, .8)))
	if k.open {
		scale = max(.45, min(1.1, math.Pow(t.size/300, .5)))
	}
	t.top = max(2, k.amp*max(.08, hills)*scale)
	if t.top > 190 {
		t.top = 190 + 70*(1-math.Exp((190-t.top)/70))
	}
	// The river that crosses the land, if there is one.
	if k.main > 0 {
		t.cross()
	}
	// A coarse copy of the land for the rain to work on.
	s := max(1, (max(w, d)+255)/256)
	gw, gd := (w-1)/s+2, (d-1)/s+2
	n := gw * gd
	up, h := make([]float64, n), make([]float64, n)
	fixed := make([]bool, n)
	skirt := min(t.size/3.6, 10+t.top*.62)
	for z := int32(0); z < gd; z++ {
		for x := int32(0); x < gw; x++ {
			i, fx, fz := z*gw+x, float64(x*s), float64(z*s)
			e := 1.0
			if blend && k.sea != "round" {
				q := t.rim(fx, fz) + (b.noise(fx, fz, 26, 41)-.5)*skirt*.7
				e = smooth(0, skirt, q)
			}
			r := k.raw(t, fx, fz)
			if r <= 0 && k.sea != "" {
				fixed[i] = true
			}
			up[i] = max(0, r) * e
			if x == 0 || z == 0 || x == gw-1 || z == gd-1 {
				fixed[i] = true
			}
		}
	}
	for _, q := range t.line {
		x, z := int32(math.Round(q[0]/float64(s))), int32(math.Round(q[1]/float64(s)))
		if x >= 0 && z >= 0 && x < gw && z < gd {
			fixed[z*gw+x] = true
		}
	}
	for i := range h {
		h[i] = up[i] * .35
		if fixed[i] {
			h[i] = 0
		}
	}
	area, down := make([]float64, n), make([]int32, n)
	order := make([]int32, 0, n)
	if k.wear > 0 {
		tmp := make([]float64, n)
		for it := 0; it < k.wear; it++ {
			order = b.drain(h, area, down, fixed, gw, gd, order)
			for _, i := range order {
				if fixed[i] {
					continue
				}
				j := down[i]
				run := 1.0
				if j/gw != i/gw && j%gw != i%gw {
					run = math.Sqrt2
				}
				v := h[i] + up[i]/float64(k.wear)
				f := k.bite * math.Sqrt(area[i]) / run
				if v > h[j] {
					v = (v + f*h[j]) / (1 + f)
				} else {
					v = h[j] + 1e-6
				}
				h[i] = v
			}
			if k.creep > 0 {
				copy(tmp, h)
				for z := int32(1); z < gd-1; z++ {
					for x := int32(1); x < gw-1; x++ {
						if i := z*gw + x; !fixed[i] {
							h[i] = tmp[i] + k.creep*((tmp[i-1]+tmp[i+1]+tmp[i-gw]+tmp[i+gw])*.25-tmp[i])
						}
					}
				}
			}
		}
	} else {
		copy(h, up)
	}
	// Stretch it to the height it should be, then let anything too steep slip.
	hi := 0.0
	{
		var bins [512]int
		most := 1e-9
		for _, v := range h {
			most = max(most, v)
		}
		for _, v := range h {
			bins[int(v/most*511)]++
		}
		for i, c := 511, 0; i >= 0; i-- {
			if c += bins[i]; c > len(h)/400 {
				hi = most * float64(i+1) / 512
				break
			}
		}
	}
	if k.wear == 0 {
		hi = 1
	}
	for i := range h {
		h[i] = h[i] / max(hi, 1e-9) * t.top
		if h[i] > t.top {
			h[i] = t.top + (h[i]-t.top)*.5
		}
	}
	order = b.drain(h, area, down, fixed, gw, gd, order)
	if k.talus > 0 {
		for _, i := range order {
			if fixed[i] {
				continue
			}
			j := down[i]
			run := float64(s)
			if j/gw != i/gw && j%gw != i%gw {
				run *= math.Sqrt2
			}
			h[i] = max(h[j], min(h[i], h[j]+k.talus*run))
		}
	}
	rivers := t.rivers(h, area, down, fixed, order, gw, gd, s)
	t.wet(rivers)
	t.surface(h, gw, gd, s, blend)
	t.plantUp()
	return l
}

// drain works out which way water leaves every spot, lowest first, and how much ground drains through it. Hollows fill
// and spill over their lowest side.
func (b *bld) drain(h, area []float64, down []int32, fixed []bool, w, d int32, order []int32) []int32 {
	type node struct {
		h float64
		i int32
	}
	heap := make([]node, 0, len(h)/4)
	push := func(q node) {
		heap = append(heap, q)
		for i := len(heap) - 1; i > 0; {
			p := (i - 1) / 2
			if heap[p].h <= heap[i].h {
				break
			}
			heap[p], heap[i] = heap[i], heap[p]
			i = p
		}
	}
	pop := func() node {
		q := heap[0]
		n := len(heap) - 1
		heap[0] = heap[n]
		heap = heap[:n]
		for i := 0; ; {
			c := 2*i + 1
			if c >= n {
				break
			}
			if c+1 < n && heap[c+1].h < heap[c].h {
				c++
			}
			if heap[i].h <= heap[c].h {
				break
			}
			heap[c], heap[i] = heap[i], heap[c]
			i = c
		}
		return q
	}
	for i := range down {
		down[i] = -1
		area[i] = 1
		if fixed[i] {
			down[i] = int32(i)
			push(node{h[i], int32(i)})
		}
	}
	order = order[:0]
	for len(heap) > 0 {
		q := pop()
		order = append(order, q.i)
		x, z := q.i%w, q.i/w
		for dz := int32(-1); dz <= 1; dz++ {
			for dx := int32(-1); dx <= 1; dx++ {
				X, Z := x+dx, z+dz
				if X < 0 || Z < 0 || X >= w || Z >= d {
					continue
				}
				if j := Z*w + X; down[j] < 0 {
					down[j] = q.i
					push(node{max(h[j], q.h+1e-7*(1+b.rnd(X, 6, Z))), j})
				}
			}
		}
	}
	for i := len(order) - 1; i >= 0; i-- {
		if c := order[i]; down[c] != c {
			area[down[c]] += area[c]
		}
	}
	return order
}

// cross draws a river from one side of the land to the other, bending the way real ones do.
func (t *terra) cross() {
	b := t.b
	t.turn = b.rnd(3, 51, 9) < .5
	W, D := t.W, t.D
	if t.turn {
		W, D = D, W
	}
	if t.w.sea == "south" {
		t.turn, W, D = false, t.W, t.D
	}
	k := t.w.main * t.wideness()
	x, z := -6.0, D*(.34+.32*b.rnd(5, 52, 9))
	wave, turn := k*20+26, 4*b.noise(0, 3, 40, 54)
	for i := 0; i < int(W*9) && x < W+6; i++ {
		s := float64(i)
		mid := D*.5 + (b.noise(x, 7, W*.42+40, 53)-.5)*D*.62
		steer := max(-.7, min(.7, (mid-z)/(D*.16+12)))
		turn += 2 * math.Pi / (wave * (.62 + 1.1*b.noise(s, 3, wave*2.6, 54))) // no two bends the same length
		reach := .4 + .95*smooth(.2, .7, b.noise(s, 21, wave*4.5, 56))         // and quiet stretches between the winding ones
		a := min(1.5, t.w.loops*(.5+.75*b.noise(s, 9, wave*2.3, 55))*reach)*math.Sin(turn) + steer
		x += math.Cos(a)
		z += math.Sin(a)
		z = max(D*.1, min(D*.9, z))
		if t.turn {
			t.line = append(t.line, [2]float64{z, x})
		} else {
			t.line = append(t.line, [2]float64{x, z})
		}
	}
}

func (t *terra) wideness() float64 { return max(.35, min(1.25, math.Pow(t.size/420, .6))) }

// fromLine is how far a spot is from the river that crosses the land.
func (t *terra) fromLine(x, z float64) float64 {
	best := 1e9
	for i := 0; i < len(t.line); i += 6 {
		q := t.line[i]
		best = min(best, (q[0]-x)*(q[0]-x)+(q[1]-z)*(q[1]-z))
	}
	return math.Sqrt(best)
}

// rivers follows the water uphill from where it leaves, and turns the wide-enough parts into curving streams with level
// pools and falls between them.
func (t *terra) rivers(h, area []float64, down []int32, fixed []bool, order []int32, gw, gd, s int32) []channel {
	k, b := t.w, t.b
	var out []channel
	hw := k.main * t.wideness()
	for i, q := range t.line {
		out = append(out, channel{q[0], q[1], hw * (.78 + .5*b.noise(float64(i), 1, 60, 57)), 0})
	}
	if k.stream <= 0 {
		return out
	}
	cell := float64(s * s)
	least := k.stream * max(.12, min(1, t.size/420))
	n := int32(len(h))
	main := make([]int32, n)
	for i := range main {
		main[i] = -1
	}
	is := func(i int32) bool { return area[i]*cell >= least }
	for _, i := range order {
		if j := down[i]; j != i && is(i) && (main[j] < 0 || area[i] > area[main[j]]) {
			main[j] = i
		}
	}
	at := func(i int32) (float64, float64) {
		x, z := float64(i%gw*s), float64(i/gw*s)
		q, w := float64(s)*1.6, 7+float64(s)*1.5 // the grid it was worked out on mustn't show
		return x + (b.noise(x, z, float64(s)*3+5, 58)-.5)*q + (b.noise(x, z, 27, 60)-.5)*w, z + (b.noise(x, z, float64(s)*3+5, 59)-.5)*q + (b.noise(x, z, 27, 67)-.5)*w
	}
	level := make([]int32, n)
	done := make([]bool, n)
	for _, i := range order {
		j := down[i]
		if done[i] || i == j || !is(i) || !(fixed[j] || done[j]) || main[j] == i && !fixed[j] {
			continue
		}
		// A new stream starts here and runs up to its spring.
		var pts []channel
		jx, jz := at(j)
		if fixed[j] {
			jx, jz = float64(j%gw*s), float64(j/gw*s)
		}
		pts = append(pts, channel{jx, jz, 0, level[j]})
		cur := level[j]
		for c := i; c >= 0; c = main[c] {
			done[c] = true
			x, z := at(c)
			want := int32(math.Floor(h[c] - .7))
			step := int32(1)
			if h[c]-h[down[c]] > .3*float64(s) {
				step = 3
			}
			if want-cur >= step {
				cur = want
			}
			level[c] = cur
			pts = append(pts, channel{x, z, k.wide * .62 * math.Pow(area[c]*cell/2000, .42), cur})
		}
		pts[0].hw = pts[min(1, len(pts)-1)].hw
		for r := 0; r < 5; r++ {
			for q := 1; q+1 < len(pts); q++ {
				pts[q].x = (pts[q-1].x + 2*pts[q].x + pts[q+1].x) / 4
				pts[q].z = (pts[q-1].z + 2*pts[q].z + pts[q+1].z) / 4
			}
		}
		for q := 0; q+1 < len(pts); q++ {
			a, c := pts[q], pts[q+1]
			m := max(1, math.Ceil(math.Hypot(c.x-a.x, c.z-a.z)*1.4))
			for f := 0.0; f < m; f++ {
				u := f / m
				lv := a.lv
				if u > .5 {
					lv = c.lv
				}
				out = append(out, channel{a.x + (c.x-a.x)*u, a.z + (c.z-a.z)*u, a.hw + (c.hw-a.hw)*u, lv})
			}
		}
	}
	return out
}

const noWater = -9999

// wet marks where streams, rivers and lakes lie, and how far everything near them is from the bank. For now near holds
// quarter blocks from the bank plus 96, so that the middle of a wide river is well below it.
func (t *terra) wet(cs []channel) {
	l, b := t.l, t.b
	dist := make([]float32, l.w*l.d)
	lv := make([]int16, l.w*l.d)
	for i := range dist {
		dist[i] = 1e6
	}
	mark := func(x, z, r float64, f func(i int32, X, Z float64)) {
		for Z := max(0, int32(z-r)); Z <= min(l.d-1, int32(z+r)+1); Z++ {
			for X := max(0, int32(x-r)); X <= min(l.w-1, int32(x+r)+1); X++ {
				f(Z*l.w+X, float64(X), float64(Z))
			}
		}
	}
	const reach = 24
	for _, c := range cs {
		r := c.hw + max(8, min(reach, t.w.bank+6))
		mark(c.x, c.z, r, func(i int32, X, Z float64) {
			q := float32(math.Hypot(X-c.x, Z-c.z) - c.hw)
			if q < dist[i]-.01 || q < dist[i]+.01 && int16(c.lv) < lv[i] {
				dist[i], lv[i] = q, int16(c.lv)
			}
		})
	}
	// Lakes sit on the streams, at the level of the water flowing in.
	if n := int(t.w.lakes*t.W*t.D/100000 + b.rnd(7, 61, 7)); n > 0 && len(cs) > len(t.line) {
		var got [][3]float64
		run := cs[len(t.line):]
		for try := 0; try < n*14 && len(got) < n; try++ {
			c := run[int(b.rnd(int32(try), 62, 5)*float64(len(run)))]
			r := t.w.lakeR * (.55 + .9*b.rnd(int32(try), 63, 5)) * max(.4, min(1.2, t.size/420))
			ok := min(c.x, c.z, t.W-c.x, t.D-c.z) > r*1.5+8
			for _, g := range got {
				ok = ok && math.Hypot(g[0]-c.x, g[1]-c.z) > (g[2]+r)*1.4
			}
			for _, q := range t.line {
				ok = ok && math.Hypot(q[0]-c.x, q[1]-c.z) > r*1.3+14
			}
			if !ok {
				continue
			}
			got = append(got, [3]float64{c.x, c.z, r})
			long, turn := 1.15+.7*b.rnd(int32(try), 64, 5), b.rnd(int32(try), 65, 5)*math.Pi
			co, si := math.Cos(turn), math.Sin(turn)
			mark(c.x, c.z, r*long*1.35+10, func(i int32, X, Z float64) {
				u, v := ((X-c.x)*co+(Z-c.z)*si)/(r*long), (-(X-c.x)*si+(Z-c.z)*co)/(r/long*1.15)
				q := float32((math.Hypot(u, v) + (b.fbm(X, Z, r*1.1+6, 66)-.5)*.9 - 1) * r * .8)
				if q <= 0 {
					dist[i], lv[i] = min(q, dist[i]), int16(c.lv)
				} else if q < dist[i] {
					dist[i], lv[i] = q, int16(c.lv)
				}
			})
		}
	}
	if l.bi.ID == "dunes" {
		for _, p := range t.pools() {
			mark(p[0], p[1], p[2]+14, func(i int32, X, Z float64) {
				if q := float32(math.Hypot(X-p[0], Z-p[1]) + (b.noise(X, Z, 7, 76)-.5)*4 - p[2]); q < dist[i] {
					dist[i], lv[i] = q, 0
				}
			})
		}
	}
	for i, q := range dist {
		t.near[i] = uint8(max(1, min(255, q*4+96)))
		t.level[i] = noWater
		if q < 99 {
			t.level[i] = lv[i]
		}
	}
}

// surface settles the final height of every block, with the streams let into it.
func (t *terra) surface(h []float64, gw, gd, s int32, blend bool) {
	l, b, k := t.l, t.b, t.w
	S := float64(s)
	sea := k.sea != ""
	for z := int32(0); z < l.d; z++ {
		for x := int32(0); x < l.w; x++ {
			i := z*l.w + x
			fx, fz := float64(x), float64(z)
			// a smooth surface through the coarse heights
			gx, gz := fx/S, fz/S
			ix, iz := int32(math.Round(gx)), int32(math.Round(gz))
			u, v := gx-float64(ix), gz-float64(iz)
			wx := [3]float64{(.5 - u) * (.5 - u) / 2, .75 - u*u, (.5 + u) * (.5 + u) / 2}
			wz := [3]float64{(.5 - v) * (.5 - v) / 2, .75 - v*v, (.5 + v) * (.5 + v) / 2}
			H, lo, hi := 0.0, 1e9, -1e9
			for a := int32(-1); a <= 1; a++ {
				for c := int32(-1); c <= 1; c++ {
					q := h[max(0, min(gd-1, iz+a))*gw+max(0, min(gw-1, ix+c))]
					H += q * wx[c+1] * wz[a+1]
					lo, hi = min(lo, q), max(hi, q)
				}
			}
			if k.rough > 0 {
				tilt := min(1, (hi-lo)/(S*1.6))
				H += (b.fbm(fx, fz, 17, 70) - .5) * 2 * k.rough * (.25 + tilt) * smooth(0, 5, H)
			}
			if k.shape != nil {
				H = k.shape(t, fx, fz, H)
			}
			edge := 1.0
			if blend && k.sea != "round" {
				edge = smooth(0, 7, t.rim(fx, fz))
			}
			pad := b.padded(x+l.x1, z+l.z1)
			H *= edge * smooth(1, 11, pad)
			out := (float64(t.near[i]) - 96) / 4 // blocks from the bank, less than 0 in the water
			lv := t.level[i]
			raw := 1.0
			if sea {
				raw = k.raw(t, fx, fz)
			}
			switch {
			case pad < 4:
				lv = noWater
			case sea && raw <= 0 && H < .6:
				lv, out = 0, -6
			case lv != noWater && out > 0:
				reach := max(3, k.bank)
				H = float64(lv) + .55 + (H-float64(lv)-.55)*smooth(0, reach, out-.4)
				lv = noWater
			case lv == noWater || out > 0:
				lv = noWater
			}
			if lv == noWater {
				l.hs[i] = max(0, int32(math.Round(H)))
				t.level[i] = noWater
				continue
			}
			l.wet[i] = true
			l.hs[i] = int32(lv)
			t.level[i] = int16(max(-2, int32(lv)-1-int32(min(6, -out*.55+b.noise(fx, fz, 6, 71)*.8))))
			t.near[i] = uint8(max(1, min(95, out*4+96)))
		}
	}
	defer t.shores()
	// Banks hold their water in.
	for z := int32(0); z < l.d; z++ {
		for x := int32(0); x < l.w; x++ {
			i := z*l.w + x
			if !l.wet[i] {
				continue
			}
			shallow := false
			for _, q := range [4][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				X, Z := x+q[0], z+q[1]
				if X < 0 || Z < 0 || X >= l.w || Z >= l.d {
					continue
				}
				if j := Z*l.w + X; !l.wet[j] {
					l.hs[j] = max(l.hs[j], l.hs[i])
					shallow = true
				}
			}
			if shallow {
				t.level[i] = int16(l.hs[i] - 1)
			}
			t.level[i] = max(-2, t.level[i])
		}
	}
}

// shores works out how far every dry spot is from water.
func (t *terra) shores() {
	l := t.l
	n := make([]float32, l.w*l.d)
	for i := range n {
		if n[i] = 60; l.wet[i] {
			n[i] = 0
		}
	}
	look := func(x, z int32, q [4][3]float32) {
		i := z*l.w + x
		for _, k := range q {
			if X, Z := x+int32(k[0]), z+int32(k[1]); X >= 0 && Z >= 0 && X < l.w && Z < l.d {
				n[i] = min(n[i], n[Z*l.w+X]+k[2])
			}
		}
	}
	for z := int32(0); z < l.d; z++ {
		for x := int32(0); x < l.w; x++ {
			look(x, z, [4][3]float32{{-1, 0, 1}, {0, -1, 1}, {-1, -1, 1.41}, {1, -1, 1.41}})
		}
	}
	for z := l.d - 1; z >= 0; z-- {
		for x := l.w - 1; x >= 0; x-- {
			look(x, z, [4][3]float32{{1, 0, 1}, {0, 1, 1}, {1, 1, 1.41}, {-1, 1, 1.41}})
		}
	}
	for i, q := range n {
		if !l.wet[i] {
			t.near[i] = uint8(min(255, q*4+96))
		}
	}
}

// floor is the solid ground at a spot, under the water if there is any.
func (t *terra) floor(x, z int32) int32 {
	l := t.l
	if x < 0 || z < 0 || x >= l.w || z >= l.d {
		return 0
	}
	if i := z*l.w + x; l.wet[i] {
		return int32(t.level[i])
	} else {
		return l.hs[i]
	}
}

func (t *terra) spot(x, z int32) (s spot) {
	l, b := t.l, t.b
	fx, fz := float64(x), float64(z)
	h := l.height(x, z)
	s = spot{x: x, z: z, h: h, edge: float64(min(x, z, l.w-1-x, l.d-1-z))}
	s.steep = h - min(t.floor(x-1, z), t.floor(x+1, z), t.floor(x, z-1), t.floor(x, z+1))
	a := func(X, Z int32) float64 { return float64(l.height(max(0, min(l.w-1, X)), max(0, min(l.d-1, Z)))) }
	s.slope = math.Hypot(a(x+3, z)-a(x-3, z), a(x, z+3)-a(x, z-3)) / 6
	s.near = max(0, float64(t.near[z*l.w+x])-96) / 4
	if t.near[z*l.w+x] == 255 {
		s.near = 40
	}
	s.wood = smooth(.38, .62, b.fbm(fx, fz, 62, 80))
	s.damp = b.fbm(fx, fz, 90, 84)
	s.patch = b.fbm(fx, fz, 11, 88)
	s.high = float64(h) / t.top * (1 - t.w.thaw*smooth(450, 1700, t.size))
	return
}

// spread is how far a plant reaches from where it stands.
func spread(kind string) int32 {
	switch kind {
	case "oldoak", "emergent":
		return 13
	case "redwood", "pine", "acacia", "paleoak":
		return 9
	case "willow", "rainforest", "cherry", "mangrove", "palm":
		return 8
	case "beech", "fir", "snowfir", "birch":
		return 6
	}
	return 4
}

// plantUp decides where everything big grows.
func (t *terra) plantUp() {
	l, b := t.l, t.b
	taken := make([]uint8, l.w*l.d)
	for k := range b.reserve {
		if x, z := k[0]-b.ox-l.x1, k[1]-b.oz-l.z1; x >= 0 && z >= 0 && x < l.w && z < l.d {
			taken[z*l.w+x] = 1
		}
	}
	if len(b.pads) > 0 {
		for z := int32(0); z < l.d; z++ {
			for x := int32(0); x < l.w; x++ {
				if b.padded(x+l.x1, z+l.z1) < 2 {
					b.reserve[[2]int32{b.ox + x + l.x1, b.oz + z + l.z1}] = true
					taken[z*l.w+x] = 1
				}
			}
		}
	}
	l.keep = b.reserve
	for n, g := range t.w.growth {
		salt := int32(500 + n*7)
		for z := int32(0); z < l.d; z += g.gap {
			for x := int32(0); x < l.w; x += g.gap {
				px, pz := x+int32(b.rnd(x, salt, z)*float64(g.gap)), z+int32(b.rnd(x, salt+1, z)*float64(g.gap))
				if m := spread(g.kind); px < m || pz < m || px >= l.w-m || pz >= l.d-m || l.wet[pz*l.w+px] || taken[pz*l.w+px] != 0 {
					continue
				}
				s := t.spot(px, pz)
				if b.rnd(x, salt+2, z) >= g.per(t, &s) {
					continue
				}
				r := g.gap * 2 / 5
				free := true
				for a := -r / 2; a <= r/2 && free; a++ {
					for c := -r / 2; c <= r/2; c++ {
						X, Z := px+a, pz+c
						if X < 0 || Z < 0 || X >= l.w || Z >= l.d || taken[Z*l.w+X] != 0 {
							free = false
							break
						}
					}
				}
				if !free {
					continue
				}
				for a := -r; a <= r; a++ {
					for c := -r; c <= r; c++ {
						if X, Z := px+a, pz+c; X >= 0 && Z >= 0 && X < l.w && Z < l.d && a*a+c*c <= r*r+1 {
							taken[Z*l.w+X] = 1
						}
					}
				}
				l.trees = append(l.trees, sprouting{g.kind, px + l.x1, s.h, pz + l.z1, g.size})
			}
		}
	}
}

// layWild puts down the part of the land between two corners.
func (b *bld) layWild(l *land, ax, az, cx, cz int32) {
	t := l.terra
	x1, z1 := l.x1, l.z1
	ax, az, cx, cz = max(ax, x1), max(az, z1), min(cx, x1+l.w-1), min(cz, z1+l.d-1)
	bed := t.w.bed
	if bed == "" {
		bed = "gravel*3|sand|dirt|clay*.4"
	}
	type green struct {
		x, y, z int32
		n       string
	}
	var plants []green
	stone, water := b.id("stone"), b.id(l.liquid)
	for Z := az; Z <= cz; Z++ {
		for X := ax; X <= cx; X++ {
			x, z := X-x1, Z-z1
			i := z*l.w + x
			low := min(t.floor(x-1, z), t.floor(x+1, z), t.floor(x, z-1), t.floor(x, z+1))
			if l.wet[i] {
				f := t.floor(x, z)
				for y := max(-2, low); y < f; y++ { // the side of a step under water
					b.drift(X, y, Z, bed)
				}
				b.pillar(X, -2, min(f, max(-2, low))-1, Z, stone)
				b.drift(X, f, Z, bed)
				b.pillar(X, f+1, l.hs[i], Z, water)
				if t.w.grow != nil && !l.bare && x > 0 && z > 0 && x < l.w-1 && z < l.d-1 {
					s := t.spot(x, z)
					s.near = -1 - float64(l.hs[i]-f)
					if n := t.w.grow(t, &s, b.rnd(X, 977, Z)); n != "" {
						plants = append(plants, green{X, s.h, Z, n})
					}
				}
				continue
			}
			s := t.spot(x, z)
			top, under, rock := t.w.paint(t, &s)
			from := max(-2, min(s.h-2, low-1))
			b.pillar(X, -2, from-1, Z, stone)
			for y := from; y < s.h; y++ {
				switch {
				case y >= s.h-2 && s.steep < 4:
					b.drift(X, y, Z, under)
				default:
					b.drift(X, y, Z, bands(t, rock, x, y, z))
				}
			}
			if top == "\x00lava" {
				b.fill(X, s.h-2, Z, X, s.h, Z, "lava")
				continue
			}
			b.drift(X, s.h, Z, top)
			if t.w.grow != nil && !l.bare && x > 0 && z > 0 && x < l.w-1 && z < l.d-1 && !l.keep[[2]int32{b.ox + X, b.oz + Z}] {
				if n := t.w.grow(t, &s, b.rnd(X, 977, Z)); n != "" {
					plants = append(plants, green{X, s.h, Z, n})
				}
			}
		}
	}
	const reach = 18
	for _, q := range l.trees {
		if q.x >= ax-reach && q.x <= cx+reach && q.z >= az-reach && q.z <= cz+reach {
			b.flora(t, q.kind, q.x, q.y, q.z, q.size)
		}
	}
	b.trim()
	for _, p := range plants {
		if !b.empty(p.x, p.y+1, p.z) {
			continue
		}
		n, _ := splitState(p.n)
		g := b.nameAt(p.x, p.y, p.z)
		switch {
		case n == "lily_pad":
			if g != "water" {
				continue
			}
		case n == "sugar_cane":
			x, z, edge := p.x-x1, p.z-z1, false
			for _, q := range [4][2]int32{{1, 0}, {0, 1}, {-1, 0}, {0, -1}} { // it needs water right beside its roots
				i := (z+q[1])*l.w + x + q[0]
				edge = edge || l.wet[i] && l.hs[i] == p.y
			}
			if !edge {
				continue
			}
			if !soil(g) && !strings.HasSuffix(g, "sand") {
				b.set(p.x, p.y, p.z, "grass_block")
			}
			for k := int32(1); k <= 2+int32(b.rnd(p.x, 8, p.z)*2); k++ {
				b.set(p.x, p.y+k, p.z, p.n)
			}
			continue
		case n == "dead_bush" || strings.HasSuffix(n, "dry_grass"):
			if !soil(g) && !strings.HasSuffix(g, "sand") && !strings.HasSuffix(g, "terracotta") {
				continue
			}
		case n == "snow" || strings.HasSuffix(n, "carpet"):
			if strings.HasSuffix(g, "ice") || g == "water" {
				continue
			}
		case !soil(g):
			continue
		}
		if isTall(n) {
			if b.empty(p.x, p.y+2, p.z) {
				b.set(p.x, p.y+1, p.z, n+"[half=lower]")
				b.set(p.x, p.y+2, p.z, n+"[half=upper]")
			}
			continue
		}
		b.set(p.x, p.y+1, p.z, p.n)
	}
}

// bands gives rock that lies in level layers its colour at a height.
func bands(t *terra, rock string, x, y, z int32) string {
	switch rock {
	case "\x00red":
		return t.strata(x, y, z, redBands)
	case "\x00grey":
		return t.strata(x, y, z, greyBands)
	case "\x00chalk":
		return t.strata(x, y, z, chalkBands)
	}
	return rock
}

// pillar fills part of a column with one block, quickly.
func (b *bld) pillar(x, y1, y2, z int32, id uint16) {
	dx, dz := turnXZ(x, z, b.rot)
	wx, wz := b.ox+dx, b.oz+dz
	for y := y1; y <= y2; y++ {
		if b.n++; b.n > maxDesign || wx < -512 || wz < -512 || wx > 1023 && !b.wide || wz > 1023 && !b.wide {
			return
		}
		b.v.Set(wx, b.oy+y, wz, id)
	}
}

// drift sets one block of a blend, but keeps the same kind together in patches a few blocks across.
func (b *bld) drift(x, y, z int32, s string) {
	if strings.IndexByte(s, '|') < 0 {
		b.set(x, y, z, s)
		return
	}
	m := parseMix(s)
	fx, fy, fz := float64(x+b.ox), float64(y+b.oy), float64(z+b.oz)
	r := smooth(.12, .88, b.noise(fx+fy*1.7, fz-fy*1.3, 5.3, 98)*.72+b.noise(fx-fy, fz+fy, 2.2, 99)*.28)
	k := 0
	for k < len(m.upTo)-1 && r >= m.upTo[k] {
		k++
	}
	b.set(x, y, z, m.names[k])
}
