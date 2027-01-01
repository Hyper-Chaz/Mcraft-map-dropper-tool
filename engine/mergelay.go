package main

import (
	"container/heap"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Laying the land of two maps along the join between them.

// mergeOut is a join that's been worked out.
type mergeOut struct {
	id      string
	of      int // the merged map it's a change to, if it is one
	items   [2]Item
	ask     mergeAsk
	r       *room
	own     []int8 // 1 for the first map's ground and 2 for the second's
	line    [][][2]float64
	paths   []mergePath
	clashes []mergeClash
	v       *Volume // the room, with its corner at 0, 0 and heights as in the world
	ex      []Extra
	say     string
	warn    string
}

// joint is the work in progress.
type joint struct {
	*room
	q    *mergeAsk
	own  []int8
	off  []float32 // how far from the join, with the first map's side below nought
	h    []float64 // how high the surface will be
	free []bool    // whether it can change
	bank []float64 // and the least it can be, beside water
	way  []int32   // the path a column is on, counted from 1
	lift []bool    // the loose end of an old path
	dam  []int32   // water that's been made into ground, up to this height
	top  []int32
	like [2][]int32 // for each map, the nearest plain ground it has
	far  [2][]float32
	laid []*strand
	o    *mergeOut
	ids  [2][]uint16
	rag  float64
}

func (r *room) merge(q mergeAsk) *mergeOut {
	q.Soft = max(4, min(mergeSoft, q.Soft))
	o := &mergeOut{ask: q, r: r, v: newVolume()}
	own, clashes, lost := r.split(&q)
	o.own, o.clashes, o.line = own, clashes, r.seam(own)
	j := &joint{room: r, q: &q, own: own, o: o, off: make([]float32, r.A), h: make([]float64, r.A), free: make([]bool, r.A), bank: make([]float64, r.A),
		way: make([]int32, r.A), lift: make([]bool, r.A), dam: make([]int32, r.A), top: make([]int32, r.A), rag: max(1.5, min(7, float64(q.Soft)*.32))}
	to1, _ := r.nearest(func(c int32) bool { return own[c] == 1 })
	to2, _ := r.nearest(func(c int32) bool { return own[c] == 2 })
	for i, h := range r.h {
		j.far[i], j.like[i] = r.nearest(func(c int32) bool { return h.real(c) && h.plain(c) })
		j.ids[i] = make([]uint16, len(h.u.States))
		for k, st := range h.u.States {
			if k > 0 {
				j.ids[i][k] = o.v.intern(st)
			}
		}
	}
	for c := int32(0); c < r.A; c++ {
		j.dam[c], j.bank[c] = noGround, -1e9
		if own[c] == 0 {
			continue
		}
		if j.off[c] = to1[c]; own[c] == 1 {
			j.off[c] = -to2[c]
		}
		h := j.mine(c)
		j.h[c] = float64(h.s[c])
		x, z := r.at(c)
		gap := h.dull[c] && r.in.has(x, z)
		j.free[c] = !h.fat[c] && !h.wet[c] && !(h.dull[c] && r.brim(own, c)) && ( // a level outer edge stays level
		j.near(c) < float64(q.Soft)*(.8+.4*r.noise(c, 21, 43)) || gap)
	}
	for c := int32(0); c < r.A; c++ {
		if own[c] != 0 && j.mine(c).wet[c] {
			r.round(c, 1, func(d int32) { j.bank[d] = max(j.bank[d], float64(j.mine(c).p.wl[c])) })
		}
	}
	j.relax()
	j.roll()
	j.paths()
	j.relax()
	j.level()
	j.seal()
	for c := int32(0); c < r.A; c++ {
		if own[c] != 0 {
			j.column(c)
		}
	}
	j.plant()
	j.details()
	j.words(lost)
	return o
}

func (j *joint) mine(c int32) *half   { return j.room.h[j.own[c]-1] }
func (j *joint) near(c int32) float64 { return math.Abs(float64(j.off[c])) }
func (j *joint) half(i int) *half     { return j.room.h[i] }
func (j *joint) put(c, y int32, i int, id uint16) {
	if id != 0 {
		j.o.v.Set(c%j.W, y, c/j.W, j.ids[i][id])
	}
}

// relax draws the land near the join into one surface, as a sheet settles between the things that hold it up. Away from
// the join it keeps more and more of its own bumps.
func (j *joint) relax() {
	type spot struct {
		c    int32
		n    int32
		next [4]int32
		pull float64
	}
	var l []spot
	for c := int32(0); c < j.A; c++ {
		if !j.free[c] || j.way[c] != 0 {
			continue
		}
		s, h := spot{c: c}, j.mine(c)
		keep := smooth(.2*float64(j.q.Soft), float64(j.q.Soft), j.near(c))
		if h.dull[c] {
			keep = 0
		}
		j.sides(c, func(d int32) {
			if j.own[d] == 0 {
				return
			}
			s.next[s.n] = d
			s.n++
			if h.real(d) {
				s.pull += keep * float64(max(-1, min(1, h.s[d]-h.s[c])))
			}
		})
		if s.n > 0 {
			l = append(l, s)
		}
	}
	for k := range 500 {
		most := 0.
		for i := range l {
			s := &l[i]
			sum := 0.
			for _, d := range s.next[:s.n] {
				sum += j.h[d]
			}
			was := j.h[s.c]
			now := was + 1.75*((sum-s.pull)/float64(s.n)-was)
			now = max(now, j.bank[s.c])
			j.h[s.c] = now
			most = max(most, math.Abs(now-was))
		}
		if k > 20 && most < .02 {
			break
		}
	}
}

// roll gives the new land a little shape of its own, so a wide gap isn't a plain slope.
func (j *joint) roll() {
	hold, _ := j.nearest(func(c int32) bool { return !j.free[c] })
	for c := int32(0); c < j.A; c++ {
		if j.free[c] {
			big := 1.2 + 1.8*b2f(j.mine(c).dull[c])
			j.h[c] = max(j.bank[c], j.h[c]+(j.noise(c, 19, 44)-.5)*big*smooth(2, 13, float64(hold[c])))
		}
	}
}

// strand is the end of a path that runs up to the join.
type strand struct {
	side       int
	tip, base  [2]float64
	dir        [2]float64
	wide       float64
	lift       []int32
	mix        map[State]int
	slab       State
	done, mine bool

	to   *strand // the other end, once they're joined
	pts  [][2]float64
	y    []float64
	both float64
}

func sub(a, b [2]float64) [2]float64 { return [2]float64{a[0] - b[0], a[1] - b[1]} }
func size(a [2]float64) float64      { return math.Hypot(a[0], a[1]) }

func (j *joint) centre(l []int32) (p [2]float64) {
	for _, c := range l {
		x, z := j.at(c)
		p[0], p[1] = p[0]+float64(x)+.5, p[1]+float64(z)+.5
	}
	return [2]float64{p[0] / float64(len(l)), p[1] / float64(len(l))}
}

// made notes what a path is made of in some columns.
func (j *joint) made(s *strand, l []int32) {
	h := j.half(s.side)
	if s.mix == nil {
		s.mix = map[State]int{}
	}
	for _, c := range l {
		if !h.path[c] {
			continue
		}
		st := h.u.States[h.cell(c, h.s[c])]
		if strings.Contains(st.Name, "slab") {
			if strings.Contains(st.Props, "bottom") {
				s.slab = st
			}
			continue
		}
		s.mix[st]++
	}
}

// strands finds the paths on one side that come up to the join.
func (j *joint) strands(i int) (out []*strand) {
	h, seen := j.half(i), make([]bool, j.A)
	is := func(c int32) bool { return j.own[c] == int8(i+1) && h.path[c] && j.near(c) <= 36 }
	for c := int32(0); c < j.A; c++ {
		if seen[c] || !is(c) {
			continue
		}
		l, tip := []int32{c}, c
		seen[c] = true
		for k := 0; k < len(l); k++ {
			if j.near(l[k]) < j.near(tip) {
				tip = l[k]
			}
			j.round(l[k], 1, func(d int32) {
				if !seen[d] && is(d) {
					seen[d] = true
					l = append(l, d)
				}
			})
		}
		d0 := j.near(tip)
		if len(l) < 10 || d0 > 28 {
			continue
		}
		in := func(a, b, r float64, from [2]float64) (o []int32) {
			for _, c := range l {
				x, z := j.at(c)
				if d := j.near(c); d >= d0+a && d < d0+b && math.Hypot(float64(x)+.5-from[0], float64(z)+.5-from[1]) <= r {
					o = append(o, c)
				}
			}
			return
		}
		s := &strand{side: i}
		s.tip = j.centre([]int32{tip})
		s.tip = j.centre(in(0, 2, 6, s.tip))
		if s.base = s.tip; len(in(5, 8, 14, s.tip)) > 2 {
			s.base = j.centre(in(5, 8, 14, s.tip))
			s.lift = in(0, 6, 12, s.tip)
		}
		if b := in(9, 13, 20, s.tip); len(b) > 2 {
			s.dir = sub(s.base, j.centre(b))
		} else {
			s.dir = sub(s.tip, s.base)
		}
		ring := in(3, 9, 15, s.tip)
		s.wide = max(3, min(9, float64(len(ring))/6))
		j.made(s, append(ring, in(0, 14, 20, s.tip)...))
		if len(s.mix) > 0 {
			out = append(out, s)
		}
	}
	return
}

// spot is the end of a path the player asked for.
func (j *joint) spot(x, z int32, to [2]float64) *strand {
	c := j.col(x, z)
	if c < 0 || j.own[c] == 0 {
		return nil
	}
	s := &strand{side: int(j.own[c] - 1), mine: true, wide: 3}
	h := j.half(s.side)
	var close, wide []int32
	j.round(c, 12, func(d int32) {
		if h.path[d] && j.own[d] == j.own[c] {
			if wide = append(wide, d); max(d%j.W-c%j.W, c%j.W-d%j.W, d/j.W-c/j.W, c/j.W-d/j.W) <= 3 {
				close = append(close, d)
			}
		}
	})
	s.base = [2]float64{float64(x) + .5, float64(z) + .5}
	if len(close) > 2 {
		s.base = j.centre(close)
		s.wide = max(3, min(9, float64(len(wide))/16))
		if d := sub(s.base, j.centre(wide)); size(d) > 2.5 {
			s.dir = d
		}
	}
	s.tip = s.base
	j.made(s, wide)
	if way := sub(to, s.base); size(s.dir) == 0 || s.dir[0]*way[0]+s.dir[1]*way[1] < 0 {
		s.dir = way
	}
	return s
}

// paths carries paths over the join.
func (j *joint) paths() {
	var l []*strand
	join := func(a, b *strand) {
		a.to, a.done, b.done = b, true, true
		if j.run(a) {
			l = append(l, a)
		}
	}
	for _, k := range j.q.Links {
		a, b := j.spot(k.X1, k.Z1, [2]float64{float64(k.X2), float64(k.Z2)}), j.spot(k.X2, k.Z2, [2]float64{float64(k.X1), float64(k.Z1)})
		if a != nil && b != nil && size(sub(a.base, b.base)) > 2 && size(sub(a.base, b.base)) < 220 {
			join(a, b)
		}
	}
	if j.q.Paths {
		type pair struct {
			a, b *strand
			d    float64
		}
		var ps []pair
		for _, a := range j.strands(0) {
			for _, b := range j.strands(1) {
				d := sub(b.tip, a.tip)
				if n := size(d); n < 64 {
					n += 12*b2f(a.dir[0]*d[0]+a.dir[1]*d[1] < 0) + 12*b2f(b.dir[0]*d[0]+b.dir[1]*d[1] > 0)
					ps = append(ps, pair{a, b, n})
				}
			}
		}
		slices.SortFunc(ps, func(a, b pair) int { return int(1000 * (a.d - b.d)) })
		taken := func(s *strand) bool {
			for _, o := range l {
				if o == s || o.to == s || size(sub(o.base, s.tip)) < 12 || size(sub(o.to.base, s.tip)) < 12 {
					return true
				}
			}
			return false
		}
		for _, p := range ps {
			x, z := (p.a.tip[0]+p.b.tip[0])/2, (p.a.tip[1]+p.b.tip[1])/2
			skip := slices.ContainsFunc(j.q.Skip, func(s [2]int32) bool { return math.Hypot(float64(s[0])-x, float64(s[1])-z) < 12 })
			if !skip && !taken(p.a) && !taken(p.b) {
				join(p.a, p.b)
			}
		}
	}
	j.laid = l
	for _, a := range l {
		m := a.pts[len(a.pts)/2]
		p := mergePath{X: int32(m[0]), Z: int32(m[1]), Mine: a.mine}
		if !a.mine {
			p.X, p.Z = int32((a.tip[0]+a.to.tip[0])/2), int32((a.tip[1]+a.to.tip[1])/2)
		}
		for i := 0; i < len(a.pts); i += 6 {
			p.Pts = append(p.Pts, [2]float64{math.Round(a.pts[i][0]*10) / 10, math.Round(a.pts[i][1]*10) / 10})
		}
		p.Pts = append(p.Pts, a.pts[len(a.pts)-1])
		j.o.paths = append(j.o.paths, p)
	}
	for i := range j.o.paths {
		j.o.paths[i].N = i
	}
}

// shut says whether a path can't go through a column. Under an arch it can.
func (j *joint) shut(c int32) bool {
	return c < 0 || j.own[c] == 0 || j.mine(c).fat[c] && !j.mine(c).over[c]
}

// run lays one path, from a strand to the one it's joined to.
func (j *joint) run(a *strand) bool {
	b := a.to
	gap := size(sub(b.base, a.base))
	u, v := a.dir, b.dir
	for _, d := range []*[2]float64{&u, &v} {
		if n := size(*d); n > 0 {
			d[0], d[1] = d[0]/n*gap, d[1]/n*gap
		}
	}
	n := max(4, int(gap*2.4))
	hits := 0
	for i := range n + 1 {
		t := float64(i) / float64(n)
		t2, t3 := t*t, t*t*t
		var p [2]float64
		for k := range p {
			p[k] = (2*t3-3*t2+1)*a.base[k] + (t3-2*t2+t)*u[k] + (3*t2-2*t3)*b.base[k] - (t3-t2)*v[k]
		}
		c := j.col(int32(math.Floor(p[0])), int32(math.Floor(p[1])))
		hits += b2i(j.shut(c) || j.mine(c).wet[c])
		a.pts = append(a.pts, p)
	}
	if hits > 1 {
		if l := j.route(a.base, b.base); l != nil {
			a.pts = l
		}
	}
	n = len(a.pts) - 1
	where := make([]int32, n+1)
	a.y = make([]float64, n+1)
	held := make([]bool, n+1)
	for i, p := range a.pts {
		c := j.col(int32(math.Floor(p[0])), int32(math.Floor(p[1])))
		if where[i] = c; c < 0 || j.own[c] == 0 {
			return false
		}
		a.y[i] = j.h[c]
		if h := j.mine(c); h.over[c] {
			a.y[i], held[i] = float64(h.p.g[c]), true
		} else if h.wet[c] {
			a.y[i] = float64(h.p.wl[c] + 1)
		}
	}
	held[0], held[n] = true, true
	for range 260 {
		o := slices.Clone(a.y)
		for i := 1; i < n; i++ {
			if !held[i] {
				a.y[i] = (o[i-1] + o[i+1]) / 2
			}
		}
	}
	for _, s := range []*strand{a, b} {
		for _, c := range s.lift {
			j.lift[c] = true
		}
	}
	j.o.paths = j.o.paths[:len(j.o.paths):len(j.o.paths)]
	no := int32(1)
	for _, w := range j.way {
		no = max(no, w+1)
	}
	best := map[int32]float64{}
	for i, p := range a.pts {
		t := float64(i) / float64(n)
		half := (a.wide*(1-t) + b.wide*t) / 2
		c := where[i]
		j.round(c, int32(half+2), func(d int32) {
			x, z := j.at(d)
			r := math.Hypot(float64(x)+.5-p[0], float64(z)+.5-p[1])
			if r > half+(j.noise(d, 4, 45)-.5)*1.3 || j.shut(d) || j.own[d] == 0 {
				return
			}
			if was, ok := best[d]; ok && was <= r || j.way[d] != 0 && !ok {
				return
			}
			h := j.mine(d)
			if h.path[d] && !j.lift[d] && !j.free[d] { // the path that's there already
				return
			}
			best[d], j.way[d], j.h[d] = r, no, a.y[i]
			if h.over[d] {
				j.h[d] = float64(h.p.g[d])
			}
		})
	}
	return true
}

// route finds a way between two spots that goes round buildings and water.
func (j *joint) route(a, b [2]float64) [][2]float64 {
	from, to := j.col(int32(a[0]), int32(a[1])), j.col(int32(b[0]), int32(b[1]))
	if from < 0 || to < 0 {
		return nil
	}
	cost, back := map[int32]float64{from: 0}, map[int32]int32{from: -1}
	f := &fronts{{0, from, 0}}
	done := map[int32]bool{}
	tight := func(c int32) (k float64) {
		k = 1 + j.noise(c, 9, 46)
		j.round(c, 2, func(d int32) {
			if j.own[d] == 0 || j.mine(d).fat[d] && !j.mine(d).over[d] {
				k += 1.5
			} else if j.mine(d).wet[d] {
				k += .8
			}
		})
		return
	}
	for f.Len() > 0 {
		t := heap.Pop(f).(reach)
		if done[t.c] {
			continue
		}
		if done[t.c] = true; t.c == to {
			break
		}
		j.round(t.c, 1, func(d int32) {
			if done[d] || d != to && j.shut(d) {
				return
			}
			k := t.cost + tight(d)*math.Hypot(float64(d%j.W-t.c%j.W), float64(d/j.W-t.c/j.W))
			if was, ok := cost[d]; !ok || k < was {
				cost[d], back[d] = k, t.c
				heap.Push(f, reach{k, d, 0})
			}
		})
	}
	if !done[to] {
		return nil
	}
	var l [][2]float64
	for c := to; c >= 0; c = back[c] {
		x, z := j.at(c)
		l = append(l, [2]float64{float64(x) + .5, float64(z) + .5})
	}
	slices.Reverse(l)
	l[0], l[len(l)-1] = a, b
	for range 10 {
		o := slices.Clone(l)
		for i := 1; i < len(l)-1; i++ {
			p := [2]float64{(o[i-1][0] + o[i][0] + o[i+1][0]) / 3, (o[i-1][1] + o[i][1] + o[i+1][1]) / 3}
			if !j.shut(j.col(int32(math.Floor(p[0])), int32(math.Floor(p[1])))) {
				l[i] = p
			}
		}
	}
	if len(l) < 3 {
		return nil
	}
	return evenly(l, false, .5)
}

// level settles on whole blocks.
func (j *joint) level() {
	for c := int32(0); c < j.A; c++ {
		switch {
		case j.own[c] == 0:
			j.top[c] = noGround
		case j.way[c] != 0:
			j.top[c] = int32(math.Floor(j.h[c] + .25))
		case j.free[c]:
			j.top[c] = int32(math.Round(j.h[c]))
		default:
			j.top[c] = j.mine(c).s[c]
		}
	}
}

// seal makes a bank wherever water would run out over lower ground that wasn't beside it before.
func (j *joint) seal() {
	wet := func(c int32) bool { return j.own[c] != 0 && j.mine(c).wet[c] && j.dam[c] == noGround }
	for again := true; again; {
		again = false
		for c := int32(0); c < j.A; c++ {
			if !wet(c) {
				continue
			}
			wl, out := j.mine(c).p.wl[c], false
			j.sides(c, func(d int32) {
				if j.own[d] == 0 || j.own[d] == j.own[c] && !j.free[d] && j.way[d] == 0 {
					return
				}
				if wet(d) {
					out = out || j.mine(d).p.wl[d] < wl
				} else {
					out = out || j.top[d] < wl
				}
			})
			if out {
				j.dam[c], j.top[c], again = wl, wl, true
			}
		}
	}
}

// from says which map's ground shows in a column near the join, and where on that map it's taken from. The two run into
// each other in patches. Bare ground is filled with what grows nearby, as if in a mirror.
func (j *joint) from(c int32) (int, int32) {
	side := int(j.own[c] - 1)
	if !j.free[c] || !j.mine(c).plain(c) && !j.lift[c] {
		return side, c
	}
	want := side
	if k := float64(j.off[c]) + (j.noise(c, 8, 42)-.5)*2.6*j.rag; j.near(c) < j.rag {
		want = b2i(k > 0)
	}
	for _, i := range [2]int{want, side} {
		h := j.half(i)
		if h.real(c) && h.plain(c) {
			return i, c
		}
		f := j.like[i][c]
		if f < 0 || j.far[i][c] > 44 {
			continue
		}
		x, z := 2*(f%j.W)-c%j.W, 2*(f/j.W)-c/j.W
		if x >= 0 && z >= 0 && x < j.W && z < j.D {
			if m := z*j.W + x; h.real(m) && h.plain(m) {
				return i, m
			}
		}
		return i, f
	}
	return side, c
}

// soil is what goes under the top of a column.
func (j *joint) soil(i int, c, y int32) uint16 {
	h := j.half(i)
	if id := h.cell(c, y); id != 0 && h.p.kinds[id] == kLand {
		return j.ids[i][id]
	}
	n := topSoil[bare(h.turf)]
	if n == "" {
		n = "dirt"
	}
	return j.o.v.intern(State{Name: "minecraft:" + n})
}

func (j *joint) column(c int32) {
	side := int(j.own[c] - 1)
	o, v := j.half(side), j.o.v
	x, z, p := c%j.W, c/j.W, o.p
	set := func(y int32, id uint16) {
		if id != 0 {
			v.Set(x, y, z, id)
		}
	}
	wet := func(h *half, d, y int32) bool {
		s := h.u.Sections[[3]int32{d % j.W >> 4, y >> 4, d / j.W >> 4}]
		if s == nil || len(s.Water) == 0 {
			return false
		}
		_, ok := s.Water[uint16((y&15)<<8|(d/j.W&15)<<4|d%j.W&15)]
		return ok
	}
	// over copies what stands on a column, except for trees.
	over := func(i int, d, y1, up int32) {
		h := j.half(i)
		for y := max(y1, h.p.low); y <= h.p.top; y++ {
			a := (y-h.p.low)*h.p.A + d
			if id := h.p.cell[a]; id != 0 && (h.p.owner[a] == 0 || !h.p.tree(h.p.owner[a])) {
				if set(y+up, j.ids[i][id]); wet(h, d, y) {
					v.logWater(x, y+up, z)
				}
			}
		}
	}
	// under fills a column up to just below a height, leaving anything deep down as it was.
	under := func(t int32) {
		g := p.g[c]
		for y := o.low; y <= min(g, t)-4; y++ {
			if id := o.cell(c, y); id != 0 {
				if set(y, j.ids[side][id]); wet(o, c, y) {
					v.logWater(x, y, z)
				}
			}
		}
		for y := max(o.low, g-3); y <= t-4; y++ {
			set(y, j.soil(side, c, g-4))
		}
	}
	turf := func(t int32) {
		under(t)
		for y := t - 3; y < t; y++ {
			set(y, j.soil(side, c, 1<<20))
		}
		set(t, v.intern(o.turf))
	}
	t := j.top[c]
	switch {
	case j.dam[c] != noGround:
		turf(j.dam[c])
		return
	case j.way[c] != 0:
		j.pave(c, t, set, under, over)
		return
	}
	i, d := j.from(c)
	if i == side && d == c && !j.lift[c] && t == o.s[c] {
		for y := o.low; y < p.low; y++ {
			if id := o.cell(c, y); id != 0 {
				if set(y, j.ids[side][id]); wet(o, c, y) {
					v.logWater(x, y, z)
				}
			}
		}
		over(side, c, p.low, 0)
		return
	}
	h := j.half(i)
	if !h.plain(d) && j.lift[c] {
		turf(t)
		return
	}
	g := h.p.g[d]
	up := t - h.s[d]
	under(g + up)
	for y := g - 3; y < g; y++ {
		set(y+up, j.soil(i, d, y))
	}
	over(i, d, g, up)
}

var halfStep = map[string]string{"grass_path": "mud_brick_slab", "packed_mud": "mud_brick_slab", "coarse_dirt": "mud_brick_slab", "cobblestone": "cobblestone_slab", "mossy_cobblestone": "mossy_cobblestone_slab", "stone_bricks": "stone_brick_slab",
	"andesite": "andesite_slab", "polished_andesite": "polished_andesite_slab", "smooth_stone": "smooth_stone_slab", "deepslate_bricks": "deepslate_brick_slab", "deepslate_tiles": "deepslate_tile_slab", "brick_block": "brick_slab", "mud_bricks": "mud_brick_slab", "oak_planks": "oak_slab", "spruce_planks": "spruce_slab", "gray_concrete": "deepslate_tile_slab", "light_gray_concrete": "smooth_stone_slab"}

// pave puts a path down in a column, in the same blocks as the path it carries on from.
func (j *joint) pave(c, t int32, set func(int32, uint16), under func(int32), over func(int, int32, int32, int32)) {
	var a *strand
	n := int32(0)
	for _, l := range j.laid {
		if n++; n == j.way[c] {
			a = l
		}
	}
	o, v := j.mine(c), j.o.v
	x, z := j.at(c)
	if a == nil {
		return
	}
	// The blocks of one end give way to those of the other.
	d1, d2 := math.Hypot(float64(x)-a.base[0], float64(z)-a.base[1]), math.Hypot(float64(x)-a.to.base[0], float64(z)-a.to.base[1])
	s := a
	if len(a.mix) == 0 || len(a.to.mix) > 0 && d1/(d1+d2+.01)+(j.noise(c, 5, 47)-.5)*.5 > .5 {
		s = a.to
	}
	type part struct {
		st State
		n  int
	}
	var l []part
	all := 0
	for st, n := range s.mix {
		l, all = append(l, part{st, n}), all+n
	}
	if all == 0 {
		b := j.b
		for n, w := range map[string]int{"dirt_path": 7, "coarse_dirt": 2, "gravel": 1} {
			l, all = append(l, part{b.v.States[b.id(n)], w}), all+w
		}
	}
	slices.SortFunc(l, func(a, b part) int {
		if a.n != b.n {
			return b.n - a.n
		}
		return strings.Compare(a.st.Name+a.st.Props, b.st.Name+b.st.Props)
	})
	u := j.b.rnd(x>>1, 5, z>>1)
	if j.b.rnd(x, 6, z) < .45 {
		u = j.b.rnd(x, 7, z)
	}
	top, k := l[0].st, u*float64(all)
	for _, p := range l {
		if k -= float64(p.n); k < 0 {
			top = p.st
			break
		}
	}
	if o.wet[c] { // a low deck over the water
		over(int(j.own[c]-1), c, o.p.low, 0)
		for y := o.low; y < o.p.low; y++ {
			set(y, j.ids[j.own[c]-1][o.cell(c, y)])
		}
		set(max(t, o.p.wl[c]+1), v.intern(State{Name: "minecraft:spruce_planks"}))
		return
	}
	half := State{}
	if j.h[c]-float64(t) >= .25 {
		if half = s.slab; half.Name == "" {
			if n := halfStep[bare(l[0].st)]; n != "" {
				half = j.b.v.States[j.b.id(n)]
			}
		}
	}
	under(t)
	for y := t - 3; y < t; y++ {
		set(y, j.soil(int(j.own[c]-1), c, 1<<20))
	}
	if half.Name != "" {
		set(t, j.soil(int(j.own[c]-1), c, 1<<20))
		set(t+1, v.intern(half))
	} else {
		set(t, v.intern(top))
	}
	if o.over[c] {
		over(int(j.own[c]-1), c, o.p.g[c]+4, 0)
	}
}

// plant puts the trees back, whole. One goes where its trunk does, and up or down with the ground there.
func (j *joint) plant() {
	type trunk struct {
		x, z int32
		side int
	}
	var up []trunk
	room := func(c int32, side int, gap float64, wild bool) bool {
		if j.own[c] == 0 || j.way[c] != 0 || j.dam[c] != noGround {
			return false
		}
		ok := true
		j.round(c, 2, func(d int32) { ok = ok && j.way[d] == 0 })
		if !wild {
			j.round(c, 3, func(d int32) { ok = ok && (j.own[d] == 0 || int(j.own[d]-1) == side || !j.mine(d).fat[d]) })
		}
		for _, t := range up {
			if t.side != side || gap > 4 {
				ok = ok && math.Hypot(float64(t.x-c%j.W), float64(t.z-c/j.W)) > gap
			}
		}
		return ok
	}
	grow := func(h *half, i int, cells []int32, dx, dz, rise int32) {
		for _, a := range cells {
			x, z, y := a%h.p.A%j.W+dx, a%h.p.A/j.W+dz, a/h.p.A+h.p.low+rise
			if x >= 0 && z >= 0 && x < j.W && z < j.D && j.own[z*j.W+x] != 0 && j.o.v.At(x, y, z) == 0 {
				j.o.v.Set(x, y, z, j.ids[i][h.p.cell[a]])
			}
		}
	}
	kinds := make([]uint8, len(j.o.v.States))
	for i, st := range j.o.v.States {
		if i > 0 {
			kinds[i] = kindOf(st)
		}
	}
	// A tree half buried in a bank is better left out.
	fits := func(h *half, cells []int32, dx, dz, rise int32) bool {
		n := 0
		for _, a := range cells {
			x, z, y := a%h.p.A%j.W+dx, a%h.p.A/j.W+dz, a/h.p.A+h.p.low+rise
			if k := kinds[j.o.v.At(x, y, z)]; k == kLand || k == kMade || k == kWater {
				n++
			}
		}
		return n*7 <= len(cells)
	}
	type more struct {
		side int
		n    int16
		at   int32
	}
	var extra []more
	for i, h := range j.room.h {
		t := h.trees()
		for n := int16(1); int(n) < len(h.p.seeds); n++ {
			cells := t[n]
			if len(cells) == 0 {
				continue
			}
			cols := h.p.seeds[n].cols
			c, rise, still := cols[0], int32(1<<20), true
			for _, d := range cols {
				if j.own[d] != int8(i+1) {
					still = false
					break
				}
				rise = min(rise, j.top[d]-h.s[d])
			}
			if !still {
				continue
			}
			changed := rise != 0 || j.free[c]
			if changed && !room(c, i, 4, h.p.seeds[n].wild) || !fits(h, cells, 0, 0, rise) && !j.stood(c) {
				continue
			}
			grow(h, i, cells, 0, 0, rise)
			up = append(up, trunk{c % j.W, c / j.W, i})
		}
	}
	// Bare ground gets trees too, like those beside it.
	first := [2]map[int32]int16{{}, {}}
	for i, h := range j.room.h {
		for n := range h.trees() {
			if s := h.p.seeds[n]; h.real(s.cols[0]) && h.plain(s.cols[0]) {
				first[i][s.cols[0]] = n
			}
		}
	}
	for c := int32(0); c < j.A; c++ {
		if j.own[c] == 0 || !j.free[c] || !j.mine(c).dull[c] {
			continue
		}
		if i, d := j.from(c); d != c {
			if n, ok := first[i][d]; ok {
				extra = append(extra, more{i, n, c})
			}
		}
	}
	for _, e := range extra {
		h := j.half(e.side)
		s := h.p.seeds[e.n]
		c := s.cols[0]
		gap := 5.5
		if s.wild {
			gap = 3
		}
		if !room(e.at, e.side, gap, false) {
			continue
		}
		dx, dz := e.at%j.W-c%j.W, e.at/j.W-c/j.W
		if !fits(h, h.trees()[e.n], dx, dz, j.top[e.at]-h.s[c]) {
			continue
		}
		grow(h, e.side, h.trees()[e.n], dx, dz, j.top[e.at]-h.s[c])
		up = append(up, trunk{e.at % j.W, e.at / j.W, e.side})
	}
}

// stood says whether nothing near a column has changed, so that whatever's there is as its maker left it.
func (j *joint) stood(c int32) bool {
	ok := true
	j.round(c, 9, func(d int32) { ok = ok && !j.free[d] && j.own[d] == j.own[c] })
	return ok
}

// details carries signs, chests, beds and pots over with the blocks they belong to.
func (j *joint) details() {
	for i, h := range j.room.h {
		for _, e := range h.ex {
			c := e.Z*j.W + e.X
			if j.own[c] != int8(i+1) || j.dam[c] != noGround || j.way[c] != 0 && !h.over[c] || j.lift[c] {
				continue
			}
			if i2, d := j.from(c); i2 != i || d != c {
				continue
			}
			if e.Y += j.top[c] - h.s[c]; h.over[c] {
				e.Y -= j.top[c] - h.s[c]
			}
			if j.o.v.At(e.X, e.Y, e.Z) != 0 {
				j.o.ex = append(j.o.ex, e)
			}
		}
	}
}

// words says what came of it.
func (j *joint) words(lost [2]int) {
	o := j.o
	n, steep, dams := 0, 0, 0
	for c := int32(0); c < j.A; c++ {
		if dams += b2i(j.dam[c] != noGround); j.own[c] == 0 {
			continue
		}
		j.sides(c, func(d int32) {
			if d > c && j.own[d] != 0 && j.own[d] != j.own[c] {
				n++
			}
			if d > c && j.own[d] != 0 && (j.free[c] || j.free[d]) && !j.mine(c).fat[c] && !j.mine(d).fat[d] {
				if k := j.top[c] - j.top[d]; k > 2 || k < -2 {
					steep++
				}
			}
		})
	}
	long := 0.
	for _, l := range o.line {
		for i := 1; i < len(l); i++ {
			long += size(sub(l[i], l[i-1]))
		}
	}
	o.say = fmt.Sprintf("Joined along %d blocks.", int(math.Round(long)))
	if k := len(o.paths); k > 0 {
		o.say += " " + plural(k, "path carries", "paths carry") + " on across."
	}
	var w []string
	for i, k := range lost {
		if k > 0 {
			w = append(w, fmt.Sprintf("%s from %s %s left out. Drag the join past %s to keep %s.", plural(k, "thing that was built", "things that were built"), j.half(i).it.Name, [2]string{"is", "are"}[b2i(k > 1)], [2]string{"it", "them"}[b2i(k > 1)], [2]string{"it", "them"}[b2i(k > 1)]))
		}
	}
	if steep*6 > n && n > 0 {
		w = append(w, "The land is steep here, as the two maps are at very different heights. Make the join softer, or overlap them more.")
	}
	if dams > 10 {
		w = append(w, "The join cuts across some water, which stops at a bank there.")
	}
	o.warn = strings.Join(w, " ")
}
