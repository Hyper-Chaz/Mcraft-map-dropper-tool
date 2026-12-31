package main

import (
	"math"
	"slices"
)

// Track on a diagonal. Rails can't lie across a block from corner to corner, so on a dead diagonal every rail is a corner,
// turning one way and then the other. A cart runs along that as smoothly as on a straight. Corners can't climb or be
// powered, so it's kept to the level parts, with one straight rail every so often to push the cart.

// glide is a level part of a line where the track zigzags: which points of the lane it runs between, and how high it is.
type glide struct {
	a, b int
	h    float64
}

const (
	zigMost   = 9  // corners in a row before a rail that pushes. That's under 7 blocks, about the same as between pushes on a straight
	glideLast = 14 // the shortest glide worth having, in blocks along the line
)

// diagonals finds the parts of a lane that go dead diagonally.
func (l *lane) diagonals() (out [][2]int) {
	n, start := l.n(), -1
	for k := 0; k <= n; k++ {
		ok := false
		if k >= 4 && k < n-4 {
			dx, dz := math.Abs(l.x[k+4]-l.x[k-4]), math.Abs(l.z[k+4]-l.z[k-4])
			ok = math.Abs(math.Atan2(dz, dx)-math.Pi/4) < 2*math.Pi/180
		}
		if ok && start < 0 {
			start = k
		} else if !ok && start >= 0 {
			if k-start >= glideLast {
				out = append(out, [2]int{start, k - 1})
			}
			start = -1
		}
	}
	return
}

// levels cuts the diagonals of a railway into glides that keep near a wanted height, with room between them to climb.
func levels(d [][2]int, want []float64, from, to int) (out []glide) {
	for _, q := range d {
		a, end := max(q[0], from), min(q[1], to)
		for a+glideLast <= end {
			lo, hi, b := want[a], want[a], a
			for b < end {
				l, h := min(lo, want[b+1]), max(hi, want[b+1])
				if h-l > 4 {
					break
				}
				lo, hi, b = l, h, b+1
			}
			if b-a < glideLast { // too steep here
				a += 4
				continue
			}
			g := glide{a, b, math.Round((lo + hi) / 2)}
			if len(out) > 0 {
				if o := out[len(out)-1]; float64(g.a-o.b) < 5+4*math.Abs(g.h-o.h) {
					a += 2
					continue
				}
			}
			out = append(out, g)
			a = b + 6
		}
	}
	return
}

// flats picks where a coaster glides along its diagonals, after its first drop. If it's nearly all diagonal, the glides are
// broken up, so there's still somewhere for the hills.
func flats(l *lane, d [][2]int, land []float64, top float64, from, to int) (out []glide) {
	along, all := 0, 0
	at := func(k int) bool {
		for _, q := range d {
			if k >= q[0] && k <= q[1] {
				return true
			}
		}
		return false
	}
	for climbed := 0.0; from < to && climbed < 2.2*top; from++ { // how far it takes to go up the first hill and down again
		if dx, dz := math.Abs(l.x[from+1]-l.x[from]), math.Abs(l.z[from+1]-l.z[from]); min(dx, dz) < .1 {
			climbed += .9
		} else {
			climbed += .62
		}
	}
	from += 8
	if len(d) > 0 { // a slightly lower first hill leaves room for one
		if e := min(d[len(d)-1][1], to) - 28; from > e && from-e < 36 {
			from = max(e, d[len(d)-1][0])
		}
	}
	for k := from; k < to; k++ {
		if all++; at(k) {
			along++
		}
	}
	broken := along*2 > all
	for _, q := range d {
		a, end := max(q[0], from), min(q[1], to)
		for a+glideLast <= end {
			b := end
			if broken && end-a > 48 {
				b = a + 30
			}
			lo, hi := land[a], land[a]
			for k := a; k <= b; k++ {
				if l, h := min(lo, land[k]), max(hi, land[k]); h-l > 10 {
					b = k - 1
					break
				} else {
					lo, hi = l, h
				}
			}
			if b-a < glideLast {
				a += 4
				continue
			}
			out = append(out, glide{a, b, hi})
			a = b + 36
		}
	}
	return
}

// zigzag carries a track on for so many rails, turning at each between one way and the other.
func zigzag(c []railCell, x, z, long int) []railCell {
	c = slices.Clone(c)
	for i, corners := 0, 0; i < long; i++ {
		at := &c[len(c)-1]
		if corners == zigMost { // an odd number, so the straights go each way in turn and it keeps to the line
			corners = 0
		} else {
			at.out = x + z - at.in
			corners++
		}
		w := railWays[at.out]
		c = append(c, railCell{x: at.x + w[0], z: at.z + w[1], in: at.out, out: at.out})
	}
	return c
}

// mid is the middle of a rail's block, east to west or north to south.
func (c railCell) mid(k int) float64 {
	return float64([2]int32{c.x, c.z}[k]) + .5
}

// flattened holds the height along each glide, and leads up or down to it from either side.
func flattened(want []float64, g []glide, slope float64) {
	n := len(want)
	for i := range n {
		for _, q := range g {
			off := float64(max(0, q.a-3-i, i-q.b-3)) * slope
			want[i] = max(q.h-off, min(q.h+off, want[i]))
		}
	}
	for _, q := range g { // the last word is the glide's own
		for i := q.a; i <= q.b; i++ {
			want[i] = q.h
		}
	}
}
