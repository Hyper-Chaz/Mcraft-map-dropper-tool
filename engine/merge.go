package main

import (
	"container/heap"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"
)

// Merging two maps that overlap into one. A join runs across the ground they share, going round what's been built. Each
// side of it keeps its own map. Near it the land is drawn into one surface, the two kinds of ground are mixed in patches,
// and paths are carried across. Buildings and trees are never cut: each one stays whole, or goes.
//
// None of this touches how a build is put together. What comes out is an ordinary map for the Library.

const (
	mergeRoom  = 42       // how far past the shared ground is looked at, so that nothing changes at the edge of it
	mergeSoft  = 32       // the furthest from the join the land can change
	mergeCells = 26 << 20 // the most blocks looked at on each side
	mergeMost  = 4000     // the longest a merged map can be
	mergeWhole = 72       // anything built that's longer than this, such as a town wall, can be cut
)

type mergeAsk struct {
	Soft  int         `json:"soft"`            // how far each side of the join the land changes
	Pins  []mergePin  `json:"pins,omitempty"`  // where the join was dragged to
	Links []mergeLink `json:"links,omitempty"` // spots the player wants a path between
	Paths bool        `json:"paths"`           // carry paths across where they meet the join
	Skip  [][2]int32  `json:"skip,omitempty"`  // but not these
	Keep  []mergeKeep `json:"keep,omitempty"`  // which of two buildings in one spot stays
}

// mergePin is one drag of the join, from where it was to where it was let go.
type mergePin struct {
	FX float64 `json:"fx"`
	FZ float64 `json:"fz"`
	X  float64 `json:"x"`
	Z  float64 `json:"z"`
}

type mergeLink struct {
	X1 int32 `json:"x1"`
	Z1 int32 `json:"z1"`
	X2 int32 `json:"x2"`
	Z2 int32 `json:"z2"`
}

type mergeKeep struct {
	X    int32 `json:"x"`
	Z    int32 `json:"z"`
	Side int   `json:"side"` // 0 for the first map, 1 for the second
}

// mergeClash is a spot both maps have a building on.
type mergeClash struct {
	X    int32  `json:"x"`
	Z    int32  `json:"z"`
	Box  Box    `json:"box"`
	Keep int    `json:"keep"`
	Size [2]int `json:"size"` // how much ground each one covers
}

type mergePath struct {
	Pts  [][2]float64 `json:"pts"`
	X    int32        `json:"x"` // the middle, which stands for it
	Z    int32        `json:"z"`
	Mine bool         `json:"mine"` // the player asked for it
	N    int          `json:"n"`    // and where it is in the list
}

// half is one of the two maps, as it stands in the shared ground. Columns are counted by Z, then X.
type half struct {
	it   *Item
	m    *Model
	box  Box
	y0   int32 // what to add to a layer of the map to get its height in the world
	u    *Volume
	p    *plot
	ex   []Extra
	land []bool
	dull []bool  // bare, dead flat ground running in from the map's edge, as round a map that was saved from a flat world
	s    []int32 // the top of the land, or of a path on it
	path []bool
	slim []bool // fences, torches and the like, which can go up and down with the ground
	fat  []bool // anything else that's been built, and crops
	over []bool // something built overhead, with room to walk under it
	wet  []bool
	part []int32 // which building, counted from 1
	all  []mbuilding
	low  int32 // the lowest block here
	turf State // its commonest ground
	tree map[int16][]int32
}

// mbuilding is something that's been built, with whatever it closes in.
type mbuilding struct {
	cols  []int32
	box   Box // within the room
	fat   int
	fixed bool // some of it is on ground that only its own map has
}

// room is the ground the two maps share and what's round it, ready for a join to be tried in different places.
type room struct {
	h       [2]*half
	box     Box // in the world
	in      Box // the shared ground itself
	all     Box // both maps
	W, D, A int32
	b       *bld // for its noise

	first []int8 // who has what before the player moves anything
	sure  []bool // ground that only one of them has
}

func (r *room) at(c int32) (x, z int32) { return r.box.X1 + c%r.W, r.box.Z1 + c/r.W }

// col is the column at a place in the world, or -1.
func (r *room) col(x, z int32) int32 {
	if !r.box.has(x, z) {
		return -1
	}
	return (z-r.box.Z1)*r.W + x - r.box.X1
}

func (r *room) noise(c int32, scale float64, salt int32) float64 {
	x, z := r.at(c)
	return r.b.fbm(float64(x), float64(z), scale, salt)
}

// round visits the columns within n of one.
func (r *room) round(c, n int32, f func(d int32)) {
	x, z := c%r.W, c/r.W
	for b := max(0, z-n); b <= min(r.D-1, z+n); b++ {
		for a := max(0, x-n); a <= min(r.W-1, x+n); a++ {
			f(b*r.W + a)
		}
	}
}

// sides visits the four columns next to one.
func (r *room) sides(c int32, f func(d int32)) {
	if x := c % r.W; x > 0 {
		f(c - 1)
	}
	if c%r.W < r.W-1 {
		f(c + 1)
	}
	if c >= r.W {
		f(c - r.W)
	}
	if c < r.A-r.W {
		f(c + r.W)
	}
}

// brim says whether a column is at the outer edge of the two maps together.
func (r *room) brim(own []int8, c int32) bool {
	x, z := r.at(c)
	out := x == r.all.X1 || z == r.all.Z1 || x == r.all.X2 || z == r.all.Z2
	r.sides(c, func(d int32) { out = out || own[d] == 0 })
	return out
}

// nearest gives how far each column is from the closest one that's chosen, and which that is. Far off it's -1.
func (r *room) nearest(is func(c int32) bool) ([]float32, []int32) {
	far, from := make([]float32, r.A), make([]int32, r.A)
	for c := range from {
		if from[c], far[c] = -1, 1e6; is(int32(c)) {
			from[c], far[c] = int32(c), 0
		}
	}
	try := func(c, d int32) {
		if f := from[d]; f >= 0 {
			if l := float32(math.Hypot(float64(c%r.W-f%r.W), float64(c/r.W-f/r.W))); l < far[c] {
				far[c], from[c] = l, f
			}
		}
	}
	for range 2 {
		for c := int32(0); c < r.A; c++ {
			x := c % r.W
			if x > 0 {
				try(c, c-1)
			}
			if c >= r.W {
				try(c, c-r.W)
				if x > 0 {
					try(c, c-r.W-1)
				}
				if x < r.W-1 {
					try(c, c-r.W+1)
				}
			}
		}
		for c := r.A - 1; c >= 0; c-- {
			x := c % r.W
			if x < r.W-1 {
				try(c, c+1)
			}
			if c < r.A-r.W {
				try(c, c+r.W)
				if x > 0 {
					try(c, c+r.W-1)
				}
				if x < r.W-1 {
					try(c, c+r.W+1)
				}
			}
		}
	}
	return far, from
}

var (
	slimName = regexp.MustCompile(`fence|_wall$|torch|lantern|candle|button|flower_pot|sign|chain|carpet|lightning_rod|end_rod|skull|head$`)
	wayName  = regexp.MustCompile(`path|cobble|brick|polished|smooth|concrete|planks|slab|tiles|paving|deepslate|blackstone|wool`)
	fatLand  = regexp.MustCompile(`terracotta|hardened_clay|sandstone|packed_mud|calcite|tuff|blackstone|basalt|obsidian`)
)

// takeRoom reads the ground two maps share.
func (s *studio) takeRoom(w *World, a, b *Item) (*room, error) {
	p, q := a.box(), b.box()
	in := Box{max(p.X1, q.X1), max(p.Z1, q.Z1), min(p.X2, q.X2), min(p.Z2, q.Z2), 0}
	if in.X2-in.X1 < 7 || in.Z2-in.Z1 < 7 {
		return nil, errors.New("These two maps need to share some ground first. Drag one until they overlap by about 40 blocks.")
	}
	all := p.join(q)
	if all.X2-all.X1 >= mergeMost || all.Z2-all.Z1 >= mergeMost {
		return nil, errors.New("Together these two maps are too big to merge.")
	}
	g := in.grow(mergeRoom)
	r := &room{in: in, all: all, box: Box{max(g.X1, all.X1), max(g.Z1, all.Z1), min(g.X2, all.X2), min(g.Z2, all.Z2), 0}, b: newBld("merge", 20270101)}
	r.W, r.D = r.box.X2-r.box.X1+1, r.box.Z2-r.box.Z1+1
	r.A = r.W * r.D
	for i, it := range []*Item{a, b} {
		h, err := s.takeHalf(w, it, r)
		if err != nil {
			return nil, err
		}
		r.h[i] = h
	}
	return r, nil
}

func (s *studio) takeHalf(w *World, it *Item, r *room) (*half, error) {
	m, err := s.model(it.Src, it.Rot)
	if err != nil {
		return nil, err
	}
	h := &half{it: it, m: m, box: it.box(), y0: s.level(w, it) - m.Ground, u: newVolume(), low: 1 << 20}
	x1, z1, x2, z2 := max(r.box.X1, h.box.X1)-it.X, max(r.box.Z1, h.box.Z1)-it.Z, min(r.box.X2, h.box.X2)-it.X, min(r.box.Z2, h.box.Z2)-it.Z
	pc, err := m.win(x1, z1, x2, z2)
	if err != nil {
		return nil, err
	}
	kinds, ids := make([]uint8, len(pc.V.States)), make([]uint16, len(pc.V.States))
	for i, st := range pc.V.States {
		if i > 0 {
			kinds[i], ids[i] = kindOf(st), h.u.intern(st)
		}
	}
	// What's far underground stays as it is, so the close look only starts a little below the lowest land.
	tops := make([]int32, r.A)
	for c := range tops {
		tops[c] = noGround
	}
	high := noGround
	eachBlock(pc.V, func(x, y, z int32, id uint16, wet bool) {
		if x, z = x+pc.X, z+pc.Z; x < x1 || x > x2 || z < z1 || z > z2 || y < 0 || y >= m.H {
			return
		}
		x, y, z = x+it.X-r.box.X1, y+h.y0, z+it.Z-r.box.Z1
		h.u.put(x, y, z, ids[id], wet)
		h.low, high = min(h.low, y), max(high, y)
		if kinds[id] == kLand {
			tops[z*r.W+x] = max(tops[z*r.W+x], y)
		}
	})
	if high == noGround {
		return nil, errors.New(it.Name + " has nothing in the ground they share.")
	}
	deep := high
	for _, y := range tops {
		if y != noGround {
			deep = min(deep, y)
		}
	}
	close, cut := h.u, max(h.low, deep-12)
	if cut > h.low {
		close = newVolume()
		close.States, close.index = h.u.States, h.u.index
		for k, sec := range h.u.Sections {
			if k[1] >= cut>>4 {
				close.Sections[k] = sec
			}
		}
	}
	if int64(r.A)*int64(high-cut+16) > mergeCells {
		return nil, errors.New("These two maps share too much ground to merge in one go. Drag one further out, so they overlap in a strip.")
	}
	if h.p, err = lookOver(close, Box{0, 0, r.W - 1, r.D - 1, 0}, func() (*Volume, error) { return nil, nil }); err != nil {
		return nil, err
	}
	for _, e := range m.extras(x1, z1, x2, z2) {
		e.X, e.Y, e.Z = e.X+it.X-r.box.X1, e.Y+h.y0, e.Z+it.Z-r.box.Z1
		h.ex = append(h.ex, e)
	}
	h.sort(r)
	h.gather(r)
	h.edge(r)
	return h, nil
}

// name is the block at a height in a column.
func (h *half) name(c, y int32) string { return h.p.names[h.cell(c, y)] }

func (h *half) cell(c, y int32) uint16 {
	if p := h.p; y >= p.low && y <= p.top {
		return p.cell[(y-p.low)*p.A+c]
	}
	return h.u.At(c%h.p.W, y, c/h.p.W)
}

// sort says what each column is: land, water, a path, or something built.
func (h *half) sort(r *room) {
	p, A := h.p, r.A
	h.land, h.path, h.slim, h.fat, h.over, h.wet, h.s = make([]bool, A), make([]bool, A), make([]bool, A), make([]bool, A), make([]bool, A), make([]bool, A), make([]int32, A)
	turf := map[uint16]int{}
	for c := int32(0); c < A; c++ {
		g := p.g[c]
		if g == noGround {
			h.s[c] = noGround
			continue
		}
		// Land with nothing under it is a roof.
		for y := g; y > p.low; y-- {
			if p.kind(c, y-1) == kLand {
				if y != g {
					h.fat[c] = true
					p.g[c] = y
				}
				break
			}
		}
		g = p.g[c]
		h.land[c], h.wet[c] = true, p.wl[c] != noGround && p.wl[c] > g
		top, slim, n := noGround, true, 0
		for y := g + 1; y <= p.top; y++ {
			if id := p.cell[(y-p.low)*A+c]; id != 0 && p.kinds[id] == kMade {
				top, n = y, n+1
				slim = slim && slimName.MatchString(p.names[id])
			}
		}
		h.s[c] = g
		switch {
		case n == 0:
			h.fat[c] = h.fat[c] || p.names[p.cell[(g-p.low)*A+c]] == "farmland"
		case top == g+1 && !slim && !h.wet[c] && wayName.MatchString(h.name(c, top)):
			h.path[c], h.s[c] = true, top
		case slim && !h.wet[c]:
			h.slim[c] = true
		default:
			h.fat[c] = true
			h.over[c] = p.kinds[h.cell(c, g+1)] != kMade && p.kinds[h.cell(c, g+2)] != kMade && p.kinds[h.cell(c, g+3)] != kMade && p.kinds[h.cell(c, g+4)] != kLand
		}
		if n == 0 && !h.wet[c] {
			turf[p.cell[(g-p.low)*A+c]]++
		}
	}
	best := 0
	h.turf = State{Name: "minecraft:grass_block"}
	for id, n := range turf {
		if nm := p.names[id]; topSoil[nm] != "" && n > best {
			best, h.turf = n, h.u.States[id]
		}
	}
	// A wall or a roof of sandstone or terracotta looks like land, but land isn't that thin. Opening the heights up, lowest
	// first and then highest, leaves hills and takes off anything under a dozen blocks across.
	low := h.sweep(r, h.s, 6, func(a, b int32) bool { return a < b })
	low = h.sweep(r, low, 6, func(a, b int32) bool { return a > b })
	for c := int32(0); c < A; c++ {
		if h.land[c] && h.s[c]-low[c] > 3 && fatLand.MatchString(h.name(c, p.g[c])) {
			h.fat[c] = true
		}
	}
}

// sweep gives each column the best of the heights within n of it.
func (h *half) sweep(r *room, v []int32, n int32, better func(a, b int32) bool) []int32 {
	for _, step := range []int32{1, r.W} {
		o := make([]int32, r.A)
		for c := int32(0); c < r.A; c++ {
			if o[c] = v[c]; !h.land[c] {
				continue
			}
			for k := -n; k <= n; k++ {
				d := c + k*step
				if d < 0 || d >= r.A || step == 1 && d/r.W != c/r.W || !h.land[d] {
					continue
				}
				if better(v[d], o[c]) {
					o[c] = v[d]
				}
			}
		}
		v = o
	}
	return v
}

// gather puts built columns together into buildings. A yard and its barn are one thing, if it isn't too big.
func (h *half) gather(r *room) {
	h.part = make([]int32, r.A)
	join := func(is func(c int32) bool, most int32) {
		for c := int32(0); c < r.A; c++ {
			if h.part[c] != 0 || !is(c) {
				continue
			}
			b := mbuilding{box: Box{c % r.W, c / r.W, c % r.W, c / r.W, 0}}
			n := int32(len(h.all) + 1)
			todo := []int32{c}
			h.part[c] = n
			for len(todo) > 0 {
				c := todo[len(todo)-1]
				todo = todo[:len(todo)-1]
				b.cols = append(b.cols, c)
				b.box = b.box.join(Box{c % r.W, c / r.W, c % r.W, c / r.W, 0})
				if h.fat[c] {
					b.fat++
				}
				r.round(c, 1+int32(b2i(h.fat[c])), func(d int32) {
					near := max(d%r.W-c%r.W, c%r.W-d%r.W, d/r.W-c/r.W, c/r.W-d/r.W) < 2
					if h.part[d] == 0 && is(d) && (near || h.fat[d]) {
						h.part[d] = n
						todo = append(todo, d)
					}
				})
			}
			if b.box.X2-b.box.X1 >= most || b.box.Z2-b.box.Z1 >= most {
				for _, c := range b.cols {
					h.part[c] = -1
				}
				continue
			}
			h.all = append(h.all, b)
		}
	}
	again := func() {
		for c, n := range h.part {
			h.part[c] = max(0, n)
		}
	}
	join(func(c int32) bool { return h.fat[c] || h.slim[c] }, mergeWhole)
	again()
	join(func(c int32) bool { return h.fat[c] }, mergeWhole)
	again()
	// What a building or a pen closes in goes with it.
	for i := range h.all {
		b := &h.all[i]
		q := b.box
		w, d := q.X2-q.X1+3, q.Z2-q.Z1+3
		out := make([]bool, w*d)
		shut := make([]bool, w*d)
		for _, c := range b.cols {
			shut[(c/r.W-q.Z1+1)*w+c%r.W-q.X1+1] = true
		}
		todo := []int32{0}
		out[0] = true
		for len(todo) > 0 {
			c := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			for _, k := range [4][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				x, z := c%w+k[0], c/w+k[1]
				if x >= 0 && z >= 0 && x < w && z < d && !out[z*w+x] && !shut[z*w+x] {
					out[z*w+x] = true
					todo = append(todo, z*w+x)
				}
			}
		}
		for j := range out {
			if x, z := int32(j)%w-1+q.X1, int32(j)/w-1+q.Z1; !out[j] && !shut[j] {
				if c := z*r.W + x; h.part[c] == 0 {
					h.part[c] = int32(i + 1)
					b.cols = append(b.cols, c)
				}
			}
		}
	}
}

// edge finds the bare, flat border that comes with a map saved from a flat world. The other map's land shows through it.
func (h *half) edge(r *room) {
	p := h.p
	h.dull = make([]bool, r.A)
	plain := func(c int32) bool {
		return h.land[c] && !h.path[c] && !h.slim[c] && !h.fat[c] && !h.wet[c] && p.kind(c, p.g[c]+1) == kAir && p.cell[min(p.H-1, p.g[c]+2-p.low)*p.A+c] == 0
	}
	flat := make([]bool, r.A)
	for c := range flat {
		ok := plain(int32(c))
		if ok {
			r.round(int32(c), 2, func(d int32) { ok = ok && (!h.land[d] || plain(d) && h.s[d] == h.s[c]) })
		}
		flat[c] = ok
	}
	var todo []int32
	add := func(c int32) {
		if !h.dull[c] && flat[c] {
			h.dull[c] = true
			todo = append(todo, c)
		}
	}
	for c := int32(0); c < r.A; c++ {
		if x, z := r.at(c); h.box.has(x, z) && (x == h.box.X1 || z == h.box.Z1 || x == h.box.X2 || z == h.box.Z2) {
			add(c)
		}
	}
	for i := 0; i < len(todo); i++ {
		r.sides(todo[i], add)
	}
	for _, c := range todo {
		r.round(c, 2, func(d int32) { h.dull[d] = h.dull[d] || plain(d) && h.s[d] == h.s[c] })
	}
}

// real says whether a map has something to show in a column.
func (h *half) real(c int32) bool { return h.land[c] && !h.dull[c] }

// plain is ground with nothing on it but what grows there.
func (h *half) plain(c int32) bool {
	return h.land[c] && !h.path[c] && !h.slim[c] && !h.fat[c] && !h.wet[c]
}

// reach is a front spreading over the shared ground from one of the maps.
type reach struct {
	cost float64
	c    int32
	side int8
}
type fronts []reach

func (f fronts) Len() int           { return len(f) }
func (f fronts) Less(i, j int) bool { return f[i].cost < f[j].cost }
func (f fronts) Swap(i, j int)      { f[i], f[j] = f[j], f[i] }
func (f *fronts) Push(x any)        { *f = append(*f, x.(reach)) }
func (f *fronts) Pop() any {
	o := *f
	x := o[len(o)-1]
	*f = o[:len(o)-1]
	return x
}

// share is the first guess at which map each column belongs to: 1, 2, or 0 where there's nothing. Both maps spread in from the ground only
// they have, and the join is where they meet. Each runs quickly through its own buildings and water and slowly through the
// other's, so the join goes round them.
func (r *room) share() (own []int8, sure []bool) {
	own, sure = make([]int8, r.A), make([]bool, r.A)
	a, b := r.h[0], r.h[1]
	for c := int32(0); c < r.A; c++ {
		if x, y := a.land[c], b.land[c]; x != y {
			own[c], sure[c] = int8(1+b2i(y)), true
		}
	}
	halo := [2][]bool{}
	for i, h := range r.h {
		far, _ := r.nearest(func(c int32) bool { return h.part[c] > 0 && h.land[c] })
		halo[i] = make([]bool, r.A)
		for c, f := range far {
			halo[i][c] = f <= 2
		}
	}
	got := make([]bool, r.A)
	f := &fronts{}
	start := func(c int32, side int8) {
		if c >= 0 && a.land[c] && b.land[c] && !sure[c] {
			heap.Push(f, reach{0, c, side})
		}
	}
	some := [2]bool{}
	for c := int32(0); c < r.A; c++ {
		if sure[c] {
			some[own[c]-1] = true
			r.sides(c, func(d int32) { start(d, own[c]) })
		}
	}
	for i, h := range r.h {
		if some[i] {
			continue
		}
		// It lies wholly on the other one, so it spreads from what's built on it, or from its middle.
		n := 0
		for c := int32(0); c < r.A; c++ {
			if h.part[c] > 0 {
				start(c, int8(i+1))
				n++
			}
		}
		if n == 0 {
			start(r.col((h.box.X1+h.box.X2)/2, (h.box.Z1+h.box.Z2)/2), int8(i+1))
		}
	}
	for f.Len() > 0 {
		t := heap.Pop(f).(reach)
		if got[t.c] {
			continue
		}
		got[t.c], own[t.c] = true, t.side
		r.round(t.c, 1, func(d int32) {
			if d == t.c || got[d] || sure[d] || !a.land[d] || !b.land[d] {
				return
			}
			mine, its := t.side-1, 2-t.side
			k, lean := .55+.9*r.noise(d, 18, 41), 1.
			if x, y := halo[mine][d], halo[its][d]; x != y {
				lean = [2]float64{.25, 4}[b2i(y)]
			} else if x, y := r.h[mine].wet[d], r.h[its].wet[d]; x != y {
				lean = [2]float64{.5, 2}[b2i(y)]
			}
			if k *= lean; r.h[mine].dull[d] != r.h[its].dull[d] {
				k *= [2]float64{.12, 8}[b2i(r.h[mine].dull[d])]
			}
			if d%r.W != t.c%r.W && d/r.W != t.c/r.W {
				k *= math.Sqrt2
			}
			heap.Push(f, reach{t.cost + k, d, t.side})
		})
	}
	return
}

// drag moves the join as the player did: the ground near where it was taken hold of goes along with the finger, and less
// so further away.
func (r *room) drag(own []int8, p mergePin) []int8 {
	// What's drawn goes round buildings, so look for the join itself near there.
	best, fx, fz := 30., p.FX, p.FZ
	for c := int32(0); c < r.A; c++ {
		r.sides(c, func(d int32) {
			if d < c || own[c] == 0 || own[d] == 0 || own[c] == own[d] {
				return
			}
			x1, z1 := r.at(c)
			x2, z2 := r.at(d)
			x, z := float64(x1+x2+1)/2, float64(z1+z2+1)/2
			if l := math.Hypot(x-p.FX, z-p.FZ); l < best {
				best, fx, fz = l, x, z
			}
		})
	}
	dx, dz := p.X-fx, p.Z-fz
	far := max(18, 1.2*math.Hypot(dx, dz))
	o := slices.Clone(own)
	for c := int32(0); c < r.A; c++ {
		if own[c] == 0 {
			continue
		}
		x, z := r.at(c)
		px, pz := float64(x)+.5, float64(z)+.5
		qx, qz := px, pz
		for range 8 { // where this ground came from
			l := math.Hypot(qx-fx, qz-fz) / far
			k := math.Exp(-l * l)
			qx, qz = px-dx*k, pz-dz*k
		}
		if d := r.col(int32(math.Floor(qx)), int32(math.Floor(qz))); d >= 0 && own[d] != 0 {
			o[c] = own[d]
		}
	}
	return o
}

// split says which map each column belongs to, once the join's been dragged about and the buildings settled.
func (r *room) split(q *mergeAsk) (own []int8, clashes []mergeClash, lost [2]int) {
	if r.first == nil {
		r.first, r.sure = r.share()
	}
	sure := r.sure
	a, b := r.h[0], r.h[1]
	own = slices.Clone(r.first)
	for _, p := range q.Pins {
		own = r.drag(own, p)
		for c, ok := range sure {
			if ok {
				own[c] = r.first[c]
			}
		}
	}
	for range 3 { // take the jags off
		o := slices.Clone(own)
		for c := int32(0); c < r.A; c++ {
			if sure[c] || o[c] == 0 {
				continue
			}
			n := [3]int{}
			r.round(c, 2, func(d int32) { n[o[d]]++ })
			if n[1] != n[2] {
				own[c] = int8(1 + b2i(n[2] > n[1]))
			}
		}
	}

	// Each building goes with whichever side has the most of it.
	stay := [2][]bool{}
	for i, h := range r.h {
		stay[i] = make([]bool, len(h.all))
		for j := range h.all {
			b, n := &h.all[j], 0
			b.fixed = false
			for _, c := range b.cols {
				n += b2i(own[c] == int8(i+1))
				b.fixed = b.fixed || sure[c] && own[c] == int8(i+1)
			}
			stay[i][j] = b.fixed || 2*n >= len(b.cols)
		}
	}
	// Two can't stand in one spot. The bigger one stays, unless the player has picked.
	matters := func(k *mbuilding) bool { return len(k.cols) >= 24 } // and not just a lamp post
	swapped := [2]map[int]bool{{}, {}}
	for j := range b.all {
		over := []int32{}
		for _, c := range b.all[j].cols {
			r.round(c, 1, func(d int32) {
				if n := a.part[d]; n > 0 && !slices.Contains(over, n-1) {
					over = append(over, n-1)
				}
			})
		}
		slices.Sort(over)
		for _, i := range over {
			x, y := &a.all[i], &b.all[j]
			if !stay[0][i] && !stay[1][j] {
				continue
			}
			bx := x.box.join(y.box)
			k := mergeClash{Box: Box{bx.X1 + r.box.X1, bx.Z1 + r.box.Z1, bx.X2 + r.box.X1, bx.Z2 + r.box.Z1, 0}, Size: [2]int{len(x.cols), len(y.cols)}, Keep: b2i(len(y.cols) > len(x.cols))}
			if k.X, k.Z = (k.Box.X1+k.Box.X2)/2, (k.Box.Z1+k.Box.Z2)/2; x.fixed != y.fixed {
				k.Keep = b2i(y.fixed)
			} else if stay[0][i] != stay[1][j] {
				k.Keep = b2i(stay[1][j])
			}
			for _, w := range q.Keep {
				if abs32(w.X-k.X) <= 3 && abs32(w.Z-k.Z) <= 3 {
					k.Keep = w.Side
				}
			}
			at := [2]int{int(i), j}
			stay[k.Keep][at[k.Keep]], stay[1-k.Keep][at[1-k.Keep]] = true, false
			if matters(x) && matters(y) {
				clashes = append(clashes, k)
				swapped[1-k.Keep][at[1-k.Keep]] = true
			}
		}
	}
	slices.SortFunc(clashes, func(a, b mergeClash) int { return int((a.X-b.X)*4096 + a.Z - b.Z) })
	for _, gone := range []bool{true, false} {
		for i, h := range r.h {
			o := r.h[1-i]
			for j, k := range h.all {
				if stay[i][j] == gone {
					continue
				}
				side := int8(i + 1)
				if gone {
					if side = int8(2 - i); matters(&h.all[j]) && !swapped[i][j] {
						lost[i]++
					}
				}
				for _, c := range k.cols {
					r.round(c, 1, func(d int32) {
						if gone && o.land[d] && (d == c || !sure[d]) || !gone && h.land[d] && (d == c || !sure[d] && o.part[d] <= 0) {
							own[d] = side
						}
					})
				}
			}
		}
	}
	r.tidy(own, sure, stay)
	return
}

// tidy gives scraps of one map that are cut off inside the other to the other.
func (r *room) tidy(own []int8, sure []bool, stay [2][]bool) {
	seen := make([]bool, r.A)
	for c := int32(0); c < r.A; c++ {
		if seen[c] || own[c] == 0 {
			continue
		}
		todo, held, can := []int32{c}, false, true
		seen[c] = true
		for i := 0; i < len(todo); i++ {
			d := todo[i]
			side := own[d] - 1
			n := r.h[side].part[d]
			held = held || sure[d] || n > 0 && stay[side][n-1]
			can = can && r.h[1-side].land[d]
			r.sides(d, func(e int32) {
				if !seen[e] && own[e] == own[d] {
					seen[e] = true
					todo = append(todo, e)
				}
			})
		}
		if !held && can && len(todo) < 400 {
			for _, d := range todo {
				own[d] = 3 - own[d]
			}
		}
	}
}

// seam follows the join, for drawing it on the map. The first map is always on the same hand, so the way across it from
// the first to the second is the way along it turned a quarter: along (x, z) is across (z, -x).
func (r *room) seam(own []int8) (out [][][2]float64) {
	type pt = [2]int32
	next := map[pt][]pt{}
	total := 0
	put := func(a, b pt) { next[a] = append(next[a], b); total++ }
	for c := int32(0); c < r.A; c++ {
		x, z := r.at(c)
		if own[c] == 0 {
			continue
		}
		if x < r.box.X2 && own[c+1] != 0 && own[c+1] != own[c] {
			if own[c] == 1 {
				put(pt{x + 1, z}, pt{x + 1, z + 1})
			} else {
				put(pt{x + 1, z + 1}, pt{x + 1, z})
			}
		}
		if z < r.box.Z2 && own[c+r.W] != 0 && own[c+r.W] != own[c] {
			if own[c] == 1 {
				put(pt{x + 1, z + 1}, pt{x, z + 1})
			} else {
				put(pt{x, z + 1}, pt{x + 1, z + 1})
			}
		}
	}
	into := map[pt]int{}
	for _, l := range next {
		for _, b := range l {
			into[b]++
		}
	}
	walk := func(a pt) {
		l := [][2]float64{{float64(a[0]), float64(a[1])}}
		for len(next[a]) > 0 {
			b := next[a][len(next[a])-1]
			next[a] = next[a][:len(next[a])-1]
			l = append(l, [2]float64{float64(b[0]), float64(b[1])})
			a = b
		}
		if len(l) < 14 {
			return
		}
		loop := l[0] == l[len(l)-1]
		for range 3 {
			o := slices.Clone(l)
			for i := range l {
				if p, n := i-1, i+1; p >= 0 && n < len(l) {
					l[i] = [2]float64{(o[p][0] + 2*o[i][0] + o[n][0]) / 4, (o[p][1] + 2*o[i][1] + o[n][1]) / 4}
				}
			}
		}
		thin := [][2]float64{}
		for i, p := range l {
			if i%3 == 0 || i == len(l)-1 {
				thin = append(thin, [2]float64{math.Round(p[0]*10) / 10, math.Round(p[1]*10) / 10})
			}
		}
		if loop {
			thin[len(thin)-1] = thin[0]
		}
		out = append(out, thin)
	}
	starts := make([]pt, 0, len(next))
	for a := range next {
		starts = append(starts, a)
	}
	slices.SortFunc(starts, func(a, b pt) int { return int((a[0]-b[0])*8192 + a[1] - b[1]) })
	for _, a := range starts {
		if len(next[a]) > into[a] {
			walk(a)
		}
	}
	for _, a := range starts {
		for len(next[a]) > 0 {
			walk(a)
		}
	}
	slices.SortStableFunc(out, func(a, b [][2]float64) int { return len(b) - len(a) })
	return
}

// trees lists the blocks of each tree.
func (h *half) trees() map[int16][]int32 {
	if h.tree == nil {
		h.tree = map[int16][]int32{}
		ok := make([]bool, len(h.p.seeds))
		for n := range ok {
			ok[n] = n > 0 && h.p.tree(int16(n))
		}
		for a, o := range h.p.owner {
			if o != 0 && ok[o] {
				h.tree[o] = append(h.tree[o], int32(a))
			}
		}
	}
	return h.tree
}

func plural(n int, one, many string) string { return strings.TrimSpace(tallyOf(n, one, many)) }
