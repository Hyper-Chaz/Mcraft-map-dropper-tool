package main

import (
	"fmt"
	"math"
	"slices"
)

// The edge of a map. A map cut from a world brings its own land, and that land isn't always at the height the map is set
// down at: its hills may run off the edge, or it may have been raised or sunk. The world's ground slopes to meet the land
// where it really ends, so there's never a wall of earth round a map, or a ditch.

const (
	fitPiece = 128
	rimDeep  = 16 // the furthest below its own ground that a map's edge is followed. Lower than that it's a ravine
	rimHigh  = 64 // and above it
	rimSoft  = 8  // passes that take the corners off
)

// fitWhole is the size up to which a build is fitted in one go. Bigger ones are done a piece at a time.
var fitWhole int32 = 320

// pieced says whether an item is one of those.
func (it *Item) pieced() bool { return it.W > fitWhole || it.D > fitWhole }

// outline is which columns of a model have anything in them, and how high its land ends at each side.
type outline struct {
	W, D  int32
	own   []bool  // columns with anything in them
	open  []bool  // columns with nothing in them that can be walked to from outside
	land  bool    // the edge is land, not walls
	rim   []int32 // for each column at the edge, the layer its land ends at, or noGround
	brink []int32 // and the layer of water there, which mustn't get out
}

// level says whether the edge is at one height all the way round.
func (o *outline) level(g int32) bool {
	if !o.land {
		return true
	}
	for i, h := range o.rim {
		if h != noGround && (h != g || o.brink[i] > g) {
			return false
		}
	}
	return true
}

// ends says how high the land is at the two ends of a cut, for the ground view. A build with walls at its edge has none.
func (o *outline) ends(along string, at int32) string {
	a, b, step, n := at*o.W, at*o.W+o.W-1, int32(1), o.W
	if along == "z" {
		a, b, step, n = at, (o.D-1)*o.W+at, o.W, o.D
	}
	if !o.land || a < 0 || b >= o.W*o.D {
		return "-,-"
	}
	in := func(c, by int32) string { // the first column with anything in it
		for i := int32(0); i < n; i, c = i+1, c+by {
			if o.own[c] {
				if o.rim[c] != noGround {
					return fmt.Sprint(o.rim[c])
				}
				break
			}
		}
		return "-"
	}
	return in(a, step) + "," + in(b, -step)
}

// outlineOf looks at every column of a model. world says it was cut from a world, so bare rock counts as land too.
func outlineOf(m *Model, world, follow bool) (*outline, error) {
	W, D := m.W, m.D
	o := &outline{W: W, D: D, own: make([]bool, W*D)}
	const (
		none = int16(-1)
		wall = int16(-2)
	)
	var top, wet []int16
	soil := make([]bool, 0)
	if follow {
		top, wet, soil = make([]int16, W*D), make([]int16, W*D), make([]bool, W*D)
	}
	for tz := int32(0); tz < D; tz += tileSize {
		for tx := int32(0); tx < W; tx += tileSize {
			x2, z2 := min(W, tx+tileSize)-1, min(D, tz+tileSize)-1
			w, err := m.win(tx, tz, x2, z2)
			if err != nil {
				return nil, err
			}
			kinds, soft := make([]uint8, len(w.V.States)), make([]bool, len(w.V.States))
			for i, st := range w.V.States {
				if i > 0 {
					kinds[i], soft[i] = kindOf(st), openGround[bare(st)]
				}
			}
			for z := tz; z <= z2; z++ {
				for x := tx; x <= x2; x++ {
					c := z*W + x
					if !follow {
						for y := int32(0); y < m.H; y++ {
							if w.At(x, y, z) != 0 {
								o.own[c] = true
								break
							}
						}
						continue
					}
					top[c], wet[c] = none, none
				down:
					for y := m.H - 1; y >= 0; y-- {
						id := w.At(x, y, z)
						if id == 0 {
							continue
						}
						o.own[c] = true
						switch kinds[id] {
						case kLand:
							top[c], soil[c] = int16(y), soft[id]
							break down
						case kWater:
							if wet[c] == none {
								wet[c] = int16(y)
							}
						case kMade:
							if wet[c] == none { // a wall or a road. What's beside it says how high the land is
								top[c] = wall
							}
							break down
						}
					}
				}
			}
		}
	}
	// The columns at the edge are those that can be walked round to from outside.
	W2, D2 := W+2, D+2
	out := make([]bool, W2*D2)
	todo := []int32{0}
	out[0] = true
	for len(todo) > 0 {
		c := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		x, z := c%W2, c/W2
		for _, q := range [4][2]int32{{x - 1, z}, {x + 1, z}, {x, z - 1}, {x, z + 1}} {
			if q[0] < 0 || q[1] < 0 || q[0] >= W2 || q[1] >= D2 || out[q[1]*W2+q[0]] {
				continue
			}
			if q[0] > 0 && q[1] > 0 && q[0] <= W && q[1] <= D && o.own[(q[1]-1)*W+q[0]-1] {
				continue
			}
			out[q[1]*W2+q[0]] = true
			todo = append(todo, q[1]*W2+q[0])
		}
	}
	o.open = make([]bool, W*D)
	for z := int32(0); z < D; z++ {
		copy(o.open[z*W:(z+1)*W], out[(z+1)*W2+1:])
	}
	if !follow {
		return o, nil
	}
	o.rim, o.brink = make([]int32, W*D), make([]int32, W*D)
	var edge, known []int32
	good := 0
	for c := range o.rim {
		o.rim[c], o.brink[c] = noGround, noGround
	}
	is := make([]bool, W*D)
	for z := int32(0); z < D; z++ {
		for x := int32(0); x < W; x++ {
			c := z*W + x
			if !o.own[c] {
				continue
			}
			at := false
			for dz := int32(-1); dz <= 1 && !at; dz++ {
				for dx := int32(-1); dx <= 1 && !at; dx++ {
					at = out[(z+1+dz)*W2+x+1+dx]
				}
			}
			if !at {
				continue
			}
			is[c] = true
			edge = append(edge, c)
			if wet[c] != none {
				o.brink[c] = int32(wet[c])
			}
			if top[c] >= 0 {
				o.rim[c] = int32(top[c])
				if wet[c] != none { // the bank comes up to the water
					o.rim[c] = int32(wet[c])
				}
				known = append(known, c)
				if world || soil[c] || wet[c] != none {
					good++
				}
			}
		}
	}
	if len(edge) == 0 || good*2 < len(edge) {
		o.rim, o.brink = nil, nil
		return o, nil
	}
	o.land = true
	for i := 0; i < len(known); i++ { // walls and roads at the edge go by the land beside them
		c := known[i]
		x, z := c%W, c/W
		for dz := int32(-1); dz <= 1; dz++ {
			for dx := int32(-1); dx <= 1; dx++ {
				if nx, nz := x+dx, z+dz; nx >= 0 && nz >= 0 && nx < W && nz < D {
					if n := nz*W + nx; is[n] && o.rim[n] == noGround {
						o.rim[n] = o.rim[c]
						known = append(known, n)
					}
				}
			}
		}
	}
	return o, nil
}

// outline gives the outline of what an item is made from. Only maps from elsewhere have an edge to follow: everything
// MapDrop makes itself is drawn to stand on level ground.
func (s *studio) outline(it *Item) (*outline, error) {
	s.mu2.Lock()
	world, mapped := false, false
	if it.Src.Kind == "lib" {
		world, mapped = s.kinds[it.Src.ID], s.maps[it.Src.ID]
	}
	s.mu2.Unlock()
	src := it.Src
	if src.Kind == "lib" {
		src = Source{Kind: src.Kind, ID: src.ID}
	}
	k := outlineKey{src, (it.Rot%4 + 4) % 4}
	s.fitMu.Lock()
	o := s.edges[k]
	s.fitMu.Unlock()
	if o != nil {
		return o, nil
	}
	m, err := s.model(src, it.Rot)
	if err != nil {
		return nil, err
	}
	if o, err = outlineOf(m, world, mapped); err != nil {
		return nil, err
	}
	s.fitMu.Lock()
	if s.edges == nil || len(s.edges) > 24 {
		s.edges = map[outlineKey]*outline{}
	}
	s.edges[k] = o
	s.fitMu.Unlock()
	return o, nil
}

type outlineKey struct {
	src Source
	rot int
}

// forgetEdge drops what's known of a library entry's edge.
func (s *studio) forgetEdge(id string) {
	s.fitMu.Lock()
	defer s.fitMu.Unlock()
	for k := range s.edges {
		if k.src.ID == id {
			delete(s.edges, k)
		}
	}
}

// lie is how the ground round an item should go, worked out once for all of it. Cells are counted by Z, then X.
type lie struct {
	room    Box
	W, D    int32
	own     []bool
	outside []bool
	dist    []float32 // how far each cell is from the build
	from    []int32   // and from which cell of it
	rim     []int32   // how high the build's land ends there, in the world, or noGround
	brink   []int32
}

func (s *studio) lieOf(it *Item, room Box, y0 int32) (*lie, error) {
	o, err := s.outline(it)
	if err != nil {
		return nil, err
	}
	W, D := room.X2-room.X1+1, room.Z2-room.Z1+1
	A := W * D
	l := &lie{room: room, W: W, D: D, own: make([]bool, A), outside: make([]bool, A), dist: make([]float32, A)}
	if o.land {
		l.rim, l.brink, l.from = make([]int32, A), make([]int32, A), make([]int32, A)
		for c := range l.rim {
			l.rim[c], l.brink[c], l.from[c] = noGround, noGround, -1
		}
	}
	for z := int32(0); z < o.D; z++ {
		for x := int32(0); x < o.W; x++ {
			c, n := (it.Z+z-room.Z1)*W+it.X+x-room.X1, z*o.W+x
			l.own[c] = o.own[n]
			if o.land && o.rim[n] != noGround {
				l.rim[c] = y0 + o.rim[n] - it.Base
				if o.brink[n] != noGround {
					l.brink[c] = y0 + o.brink[n] - it.Base
				}
			}
		}
	}
	todo := make([]int32, 0, A)
	for c := int32(0); c < A; c++ {
		if x, z := c%W, c/W; x == 0 || z == 0 || x == W-1 || z == D-1 {
			l.outside[c] = true
			todo = append(todo, c)
		}
	}
	for len(todo) > 0 {
		c := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		x, z := c%W, c/W
		for _, q := range [][2]int32{{x - 1, z}, {x + 1, z}, {x, z - 1}, {x, z + 1}} {
			if n := q[1]*W + q[0]; q[0] >= 0 && q[1] >= 0 && q[0] < W && q[1] < D && !l.outside[n] && !l.own[n] {
				l.outside[n] = true
				todo = append(todo, n)
			}
		}
	}
	for c := range l.dist {
		if l.outside[c] {
			l.dist[c] = 1e6
		} else if l.from != nil {
			l.from[c] = int32(c)
		}
	}
	near := func(c, x, z int32, by float32) {
		if x >= 0 && z >= 0 && x < W && z < D {
			if d := l.dist[z*W+x] + by; d < l.dist[c] {
				l.dist[c] = d
				if l.from != nil {
					l.from[c] = l.from[z*W+x]
				}
			}
		}
	}
	for c := int32(0); c < A; c++ {
		x, z := c%W, c/W
		near(c, x-1, z, 1)
		near(c, x, z-1, 1)
		near(c, x-1, z-1, 1.414)
		near(c, x+1, z-1, 1.414)
	}
	for c := A - 1; c >= 0; c-- {
		x, z := c%W, c/W
		near(c, x+1, z, 1)
		near(c, x, z+1, 1)
		near(c, x+1, z+1, 1.414)
		near(c, x-1, z+1, 1.414)
	}
	return l, nil
}

// pieces cuts the ground that has to be worked out into parts that fit in a phone's memory. Each is looked at with some
// of what's round it, so the parts meet exactly.
func (l *lie) pieces(whole, all bool) (cores []Box) {
	if whole {
		return []Box{l.room}
	}
	for x := l.room.X1; x <= l.room.X2; x = x&^15 + fitPiece {
		for z := l.room.Z1; z <= l.room.Z2; z = z&^15 + fitPiece {
			b := Box{x, z, min(l.room.X2, x&^15+fitPiece-1), min(l.room.Z2, z&^15+fitPiece-1), l.room.Top}
			need := all
			for q := b.Z1; q <= b.Z2 && !need; q++ {
				i := (q-l.room.Z1)*l.W - l.room.X1
				need = slices.Contains(l.outside[i+b.X1:i+b.X2+1], true)
			}
			if need {
				cores = append(cores, b)
			}
		}
	}
	return
}

// end is how high the build's own land ends at a cell of its edge, or level if there's nothing to go by.
func (l *lie) end(n, level, floor int32) int32 {
	if l.rim == nil || l.rim[n] == noGround || l.rim[n] < level-rimDeep {
		return level
	}
	return max(floor, min(level+rimHigh, l.rim[n]))
}

// follow says how high the build's land ends nearest to a cell, if that isn't simply the level it's set down at.
func (l *lie) follow(n, level, floor int32) (int32, bool) {
	if l.rim == nil || !l.outside[n] || l.from[n] < 0 {
		return level, false
	}
	e := l.end(l.from[n], level, floor)
	return e, e != level
}

// soften takes the corners off slopes that run from an uneven edge. fixed gives the height of a cell that belongs to the
// build, and skip says which others to take no notice of.
func soften(to []int32, soft []bool, W, D int32, fixed func(c int32) (int32, bool), skip func(c int32) bool) {
	h := make([]float32, len(to))
	for c := range h {
		h[c] = float32(to[c])
		if v, ok := fixed(int32(c)); ok {
			h[c] = float32(v)
		}
	}
	next := make([]float32, len(h))
	for n := 0; n < rimSoft; n++ {
		copy(next, h)
		for c := range h {
			if !soft[c] {
				continue
			}
			x, z := int32(c)%W, int32(c)/W
			sum, k := h[c]*2, float32(2)
			for _, q := range [4][2]int32{{x - 1, z}, {x + 1, z}, {x, z - 1}, {x, z + 1}} {
				if q[0] < 0 || q[1] < 0 || q[0] >= W || q[1] >= D {
					continue
				}
				if i := q[1]*W + q[0]; !skip(i) {
					sum, k = sum+h[i], k+1
				}
			}
			next[c] = sum / k
		}
		h, next = next, h
	}
	for c := range h {
		if soft[c] {
			to[c] = int32(math.Round(float64(h[c])))
		}
	}
}
