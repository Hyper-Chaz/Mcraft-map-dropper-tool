package main

import (
	"math"
	"slices"
)

// Nobody draws a dead straight line with a finger. straighten finds the parts of a line that were meant to be straight and
// makes them so, square to the blocks where they're close to it. Bends that were meant are left as they were drawn.

const (
	straightLeast = 16                 // the shortest part that counts, in blocks
	straightSway  = 12 * math.Pi / 180 // how far off its direction a straight may wander, once the wobble's gone
)

// stretch is part of a line: either straight, along d from c, or as it was drawn.
type stretch struct {
	i, j     int // the points it runs between
	straight bool
	c, d     [2]float64
}

func (s *stretch) onto(p [2]float64) [2]float64 {
	t := (p[0]-s.c[0])*s.d[0] + (p[1]-s.c[1])*s.d[1]
	return [2]float64{s.c[0] + s.d[0]*t, s.c[1] + s.d[1]*t}
}

func apart(a, b [2]float64) float64 { return math.Hypot(a[0]-b[0], a[1]-b[1]) }

// squarest lists slopes that repeat evenly in blocks, as so many across for so many along. The first few are the best.
var squarest = [][2]float64{{0, 1}, {1, 1}, {1, 2}, {1, 3}, {1, 4}, {2, 3}, {1, 5}, {1, 6}, {1, 7}, {1, 8}, {2, 5}, {3, 4}, {3, 5}}

// square turns a direction to the nearest one that suits the blocks, unless that would swing its ends too far.
func square(d [2]float64, long, give float64) [2]float64 {
	x, z := math.Abs(d[0]), math.Abs(d[1])
	flip := z > x
	if flip {
		x, z = z, x
	}
	a := math.Atan2(z, x)
	pick := func(l [][2]float64, within, swing float64) (float64, bool) {
		best, by := 0.0, math.Inf(1)
		for _, s := range l {
			t := math.Atan2(s[0], s[1])
			if q := math.Abs(t - a); q < by && q <= within*math.Pi/180 && math.Sin(q)*long/2 <= swing*give {
				best, by = t, q
			}
		}
		return best, !math.IsInf(by, 1)
	}
	t, ok := pick(squarest[:2], 9.500, 14)
	if !ok {
		t, ok = pick(squarest[2:6], 90, 6)
	}
	if !ok {
		t, ok = pick(squarest, 90, 6)
	}
	if !ok {
		return d
	}
	o := [2]float64{math.Cos(t), math.Sin(t)}
	if t == 0 {
		o = [2]float64{1, 0}
	}
	if flip {
		o[0], o[1] = o[1], o[0]
	}
	return [2]float64{math.Copysign(o[0], d[0]), math.Copysign(o[1], d[1])}
}

// straighten takes points a block apart, and gives them back the same way.
func straighten(p [][2]float64, loop bool) [][2]float64 {
	n := len(p)
	if n < straightLeast {
		return p
	}
	if loop { // begin at the sharpest corner, so no straight is cut in two
		best, at := -1.0, 0
		for i := range p {
			a, b, c := p[(i+n-6)%n], p[i], p[(i+6)%n]
			if t := math.Abs(veer(math.Atan2(b[1]-a[1], b[0]-a[0]), math.Atan2(c[1]-b[1], c[0]-b[0]))); t > best+.01 {
				best, at = t, i
			}
		}
		p = append(append(slices.Clone(p[at:]), p[:at]...), p[at])
		n++
	}
	l := stretches(p, loop)
	for range l { // one that doesn't work out is put back as it was drawn
		out, bad := rejoin(p, l, loop)
		if bad < 0 {
			if loop {
				out = out[:len(out)-1]
			}
			return evenly(out, loop, 1)
		}
		l[bad].straight = false
		l = merged(l)
	}
	if loop {
		p = p[:n-1]
	}
	return p
}

// meander lets a line wander a little to either side, by so much at most, as water does. It keeps its ends.
func meander(p [][2]float64, loop bool, by float64) [][2]float64 {
	n := len(p)
	turn := math.Mod(math.Abs(p[0][0]*.37+p[0][1]*.73), 2*math.Pi) // so two rivers don't wander alike
	wave := func(i int, long float64) float64 {
		if loop { // it has to meet itself
			long = float64(n) / math.Max(1, math.Round(float64(n)/long))
		}
		return math.Sin(2*math.Pi*float64(i)/long + turn)
	}
	out := make([][2]float64, n)
	for i, a := range p {
		b, c := p[max(0, i-3)], p[min(n-1, i+3)]
		d := math.Max(1e-6, apart(b, c))
		off := by * (.62*wave(i, 52) + .38*wave(i, 23))
		if !loop {
			off *= smooth(0, 12, float64(min(i, n-1-i)))
		}
		out[i] = [2]float64{a[0] - (c[1]-b[1])/d*off, a[1] + (c[0]-b[0])/d*off}
	}
	return out
}

func veer(a, b float64) float64 { return math.Remainder(b-a, 2*math.Pi) }

// stretches decides which parts were meant to be straight.
func stretches(p [][2]float64, loop bool) []stretch {
	n := len(p)
	// Which way it's heading at each point, without the wobble.
	xs, zs := make([]float64, n), make([]float64, n)
	for i, a := range p {
		xs[i], zs[i] = a[0], a[1]
	}
	xs, zs = blur(xs, min(3, float64(n)/8), false), blur(zs, min(3, float64(n)/8), false)
	way := make([]float64, n)
	for i := range way {
		a, b := max(0, i-2), min(n-1, i+2)
		w := math.Atan2(zs[b]-zs[a], xs[b]-xs[a])
		if way[i] = w; i > 0 {
			way[i] = way[i-1] + veer(way[i-1], w)
		}
	}
	heading := func(i int) float64 { return way[max(0, min(n-1, i))] }
	fits := func(i, j int) bool {
		long := apart(p[i], p[j])
		if long < straightLeast*.95 || float64(j-i) > long*1.12 {
			return false
		}
		most := max(1.1, min(7, .05*long))
		dx, dz := (p[j][0]-p[i][0])/long, (p[j][1]-p[i][1])/long
		lo, hi := 0.0, 0.0
		step := max(1, (j-i)/60)
		for k := i + 1; k < j; k += step {
			d := (p[k][0]-p[i][0])*-dz + (p[k][1]-p[i][1])*dx
			if lo, hi = min(lo, d), max(hi, d); hi-lo > 2*most || max(hi, -lo) > 1.6*most {
				return false
			}
		}
		for k, w := i+3, math.Atan2(dz, dx); k <= j-3; k += max(1, step/2) { // it has to hold its direction all the way
			if math.Abs(veer(w, way[k])) > straightSway {
				return false
			}
		}
		// A piece of a wide bend is nearly straight too. It gives itself away by going on turning the same way, as
		// steadily, past its end.
		in := (j - i) / 8
		bow := heading(j-in) - heading(i+in)
		if rate := bow / float64(j-i-2*in); math.Abs(bow) > 5*math.Pi/180 {
			for _, e := range [][2]int{{j, min(n-1, j+max(14, (j-i)/2))}, {max(0, i-max(14, (j-i)/2)), i}} {
				if e[1]-e[0] < 5 {
					continue
				}
				if r := (heading(e[1]) - heading(e[0])) / float64(e[1]-e[0]) / rate; r > .4 && r < 2.6 {
					return false
				}
			}
		}
		return true
	}
	// The fewest straights that cover the most. What isn't covered costs a little for each block.
	step := max(1, n/400)
	var at []int
	for i := 0; i < n-1; i += step {
		at = append(at, i)
	}
	at = append(at, n-1)
	cost, from, by := make([]float64, len(at)), make([]int, len(at)), make([]bool, len(at))
	for j := 1; j < len(at); j++ {
		cost[j], from[j] = cost[j-1]+float64(at[j]-at[j-1])/12, j-1
		for i := range j {
			if c := cost[i] + 1; c < cost[j] && fits(at[i], at[j]) {
				cost[j], from[j], by[j] = c, i, true
			}
		}
	}
	var l []stretch
	for j := len(at) - 1; j > 0; j = from[j] {
		l = append(l, stretch{i: at[from[j]], j: at[j], straight: by[j]})
	}
	slices.Reverse(l)
	l = merged(l)
	for k := range l {
		if s := &l[k]; s.straight {
			s.fit(p, 1)
		}
	}
	// Two straights share a sharp corner if that's how it was drawn. If it was a wide bend, the bend stays, and each gives
	// way to it where it begins. Two at next to no angle have a gentle shift between them.
	var out []stretch
	for k := range l {
		s := l[k]
		if m := len(out) - 1; m >= 0 && out[m].straight && s.straight {
			o := &out[m]
			x, ok := o.meets(&s)
			if !ok || apart(x, p[s.i]) > max(4, .08*float64(min(s.j-s.i, o.j-o.i))) {
				a, b := s.i-min(8, (o.j-o.i)/4), s.i+min(8, (s.j-s.i)/4)
				if ok {
					for a = s.i; a > o.i && !o.along(p[a], heading(a)); a-- {
					}
					for b = s.i; b < s.j && !s.along(p[b], heading(b)); b++ {
					}
				}
				out = append(out, stretch{i: a, j: b})
				out[m].j, s.i = a, b
			}
		}
		out = append(out, s)
	}
	for k := range out {
		if s := &out[k]; s.straight && s.j-s.i < straightLeast*3/4 {
			s.straight = false
		}
	}
	out = merged(out)
	for k := 1; k < len(out)-1; k++ { // a straight between two bends is part of a flowing line, so it hardly turns
		if s := &out[k]; s.straight && out[k-1].j-out[k-1].i > 9 && out[k+1].j-out[k+1].i > 9 && !out[k-1].straight && !out[k+1].straight {
			s.fit(p, .3)
		}
	}
	return out
}

// along says whether a point of the line still keeps to a straight.
func (s *stretch) along(p [2]float64, way float64) bool {
	return apart(p, s.onto(p)) < 2.5 && math.Abs(veer(math.Atan2(s.d[1], s.d[0]), way)) < straightSway
}

func merged(l []stretch) (out []stretch) {
	for _, s := range l {
		if m := len(out) - 1; m >= 0 && !s.straight && !out[m].straight {
			out[m].j = s.j
		} else {
			out = append(out, s)
		}
	}
	return
}

// fit lays a straight along its points, square to the blocks and through the middle of one. give is how freely it may turn
// to manage that.
func (s *stretch) fit(p [][2]float64, give float64) {
	in := (s.j - s.i) / 12 // the ends may be going round a corner already
	q := p[s.i+in : s.j-in+1]
	var c [2]float64
	for _, a := range q {
		c[0], c[1] = c[0]+a[0]/float64(len(q)), c[1]+a[1]/float64(len(q))
	}
	var xx, xz, zz float64
	for _, a := range q {
		x, z := a[0]-c[0], a[1]-c[1]
		xx, xz, zz = xx+x*x, xz+x*z, zz+z*z
	}
	t := math.Atan2(2*xz, xx-zz) / 2
	d := [2]float64{math.Cos(t), math.Sin(t)}
	if a, b := p[s.i], p[s.j]; (b[0]-a[0])*d[0]+(b[1]-a[1])*d[1] < 0 {
		d[0], d[1] = -d[0], -d[1]
	}
	s.d = square(d, apart(p[s.i], p[s.j]), give)
	s.c = [2]float64{math.Floor(c[0]) + .5, math.Floor(c[1]) + .5}
}

// meets is where two straights cross.
func (s *stretch) meets(o *stretch) (x [2]float64, ok bool) {
	k := s.d[0]*o.d[1] - s.d[1]*o.d[0]
	if math.Abs(k) < math.Sin(12*math.Pi/180) || s.d[0]*o.d[0]+s.d[1]*o.d[1] < -.9 {
		return x, false
	}
	t := ((o.c[0]-s.c[0])*o.d[1] - (o.c[1]-s.c[1])*o.d[0]) / k
	return [2]float64{s.c[0] + s.d[0]*t, s.c[1] + s.d[1]*t}, true
}

// rejoin puts the stretches back together. It says which one couldn't be done, or -1.
func rejoin(p [][2]float64, l []stretch, loop bool) ([][2]float64, int) {
	n := len(l)
	meet := func(a, b *stretch, q [2]float64) [2]float64 {
		switch {
		case a != nil && a.straight && b != nil && b.straight:
			if x, ok := a.meets(b); ok {
				return x
			}
			return a.onto(q)
		case a != nil && a.straight:
			return a.end(q)
		case b != nil && b.straight:
			return b.end(q)
		}
		return q
	}
	js := make([][2]float64, n+1)
	for k := 1; k < n; k++ {
		js[k] = meet(&l[k-1], &l[k], p[l[k].i])
	}
	if loop {
		js[0] = meet(&l[n-1], &l[0], p[0])
		js[n] = js[0]
	} else {
		js[0], js[n] = meet(nil, &l[0], p[0]), meet(&l[n-1], nil, p[len(p)-1])
	}
	out := [][2]float64{js[0]}
	for k, s := range l {
		a, b := js[k], js[k+1]
		if s.straight {
			if along := (b[0]-a[0])*s.d[0] + (b[1]-a[1])*s.d[1]; along < 4 || math.Abs((b[0]-a[0])*s.d[1]-(b[1]-a[1])*s.d[0]) > .1 {
				return nil, k
			}
			out = append(out, b)
			continue
		}
		oa, ob := [2]float64{a[0] - p[s.i][0], a[1] - p[s.i][1]}, [2]float64{b[0] - p[s.j][0], b[1] - p[s.j][1]}
		for i := s.i + 1; i <= s.j; i++ {
			t := float64(i-s.i) / float64(s.j-s.i)
			out = append(out, [2]float64{p[i][0] + oa[0]*(1-t) + ob[0]*t, p[i][1] + oa[1]*(1-t) + ob[1]*t})
		}
	}
	return out, -1
}

// end is where a straight stops: beside where it was drawn to, in the middle of a block if it's square to them.
func (s *stretch) end(p [2]float64) [2]float64 {
	q := s.onto(p)
	if s.d[0] == 0 {
		q[1] = math.Floor(q[1]) + .5
	} else if s.d[1] == 0 {
		q[0] = math.Floor(q[0]) + .5
	}
	return q
}
