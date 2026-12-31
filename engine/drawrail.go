package main

import (
	"container/heap"
	"errors"
	"fmt"
	"math"
	"slices"
)

// Railways and roller coasters. Rails only run along the grid, so the line becomes short straights and corners that keep
// close to it. How the rails join, climb and are powered follows a coaster that's been ridden on a real Xbox.

var railWays = [4][2]int32{{1, 0}, {0, 1}, {-1, 0}, {0, -1}}
var railNames = [4]string{"east", "south", "west", "north"}

type railCell struct {
	x, z int32
	in   int // which way it's entered, and which way it's left
	out  int
	y    int32
	kind byte // f is level, u climbs from here, d comes down to here
}

func (c railCell) turns() bool { return c.in != c.out }

var railLooks = []drawLook{
	{name: "Country railway", top: "gravel*4|andesite*2|coarse_dirt", edge: "gravel*3|coarse_dirt*2|andesite", base: "spruce_planks", arch: stoneMix, wall: "stone_brick_wall", post: "chiseled_stone_bricks", deck: "spruce_planks", lining: "cobblestone*3|andesite*2|stone*3|mossy_cobblestone", rib: "stone_bricks"},
	{name: "Timber trestle", top: "coarse_dirt*3|gravel*2|packed_mud", edge: "coarse_dirt*3|gravel", base: "dark_oak_planks", arch: "spruce_planks", wall: "spruce_fence", post: "spruce_log", deck: "spruce_planks", timber: true, lining: "stone*3|andesite*2|cobblestone", rib: "stripped_spruce_log"},
}

// rideLook is what a coaster is made of.
type rideLook struct{ name, bed, tie, leg, brace, floor, post, roof, roof2, trim string }

var rideLooks = []rideLook{
	{"Red steel", "red_concrete", "smooth_quartz_slab", "smooth_quartz", "light_gray_concrete", "polished_andesite", "smooth_quartz", "red_wool", "white_wool", "iron_bars"},
	{"Old timber", "stripped_spruce_log", "spruce_slab", "stripped_spruce_log", "spruce_planks", "spruce_planks", "dark_oak_log", "green_terracotta", "white_terracotta", "spruce_fence"},
	{"Night flight", "purple_concrete", "polished_blackstone_slab", "polished_blackstone", "black_concrete", "polished_blackstone_bricks", "polished_blackstone", "purple_wool", "black_wool", "iron_bars"},
}

// ---- finding a way along the grid

type gridState struct {
	x, z int32
	way  uint8
	run  uint8
	k    int16
}

type gridItem struct {
	s    gridState
	cost float64
}
type gridHeap []gridItem

func (h gridHeap) Len() int           { return len(h) }
func (h gridHeap) Less(i, j int) bool { return h[i].cost < h[j].cost }
func (h gridHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *gridHeap) Push(x any)        { *h = append(*h, x.(gridItem)) }
func (h *gridHeap) Pop() any {
	o := *h
	x := o[len(o)-1]
	*h = o[:len(o)-1]
	return x
}

const straightest = 4 // rails between one corner and the next

// gridEnd is a cell where a way may begin or finish: which way the rail there goes, the nearest point of the line, and what
// choosing it costs.
type gridEnd struct {
	p      [2]int32
	way, k int
	cost   float64
}

// gridWay finds the cheapest way from one of some cells to one of some others that keeps close to a line, with no two
// corners close together. It gives which it began and finished at, the cells after the first, and which way each was entered.
func gridWay(px, pz []float64, from, to []gridEnd) (a, b int, cells [][2]int32, ways []int) {
	near := func(x, z int32, k int) (int, float64) {
		best, d := k, math.Inf(1)
		for j := k; j <= min(len(px)-1, k+4); j++ {
			if q := math.Hypot(px[j]-float64(x)-.5, pz[j]-float64(z)-.5); q < d {
				best, d = j, q
			}
		}
		return best, d
	}
	cost := map[gridState]float64{}
	prev := map[gridState]gridState{}
	begun := map[gridState]int{}
	h := &gridHeap{}
	for i, e := range from { // no corner right outside a station
		s := gridState{e.p[0], e.p[1], uint8(e.way), 1, int16(e.k)}
		if o, ok := cost[s]; !ok || e.cost < o {
			cost[s], begun[s] = e.cost, i
			heap.Push(h, gridItem{s, e.cost})
		}
	}
	least := math.Inf(1)
	for _, e := range to {
		least = min(least, e.cost)
	}
	best, last := math.Inf(1), gridState{}
	b = -1
	for h.Len() > 0 && len(cost) < 1500000 {
		it := heap.Pop(h).(gridItem)
		s := it.s
		if it.cost > cost[s] {
			continue
		}
		if it.cost+least >= best {
			break
		}
		if s.run == straightest {
			for i, e := range to {
				if s.x == e.p[0] && s.z == e.p[1] && int(s.way) == e.way && int(s.k) >= e.k-8 && it.cost+e.cost < best {
					best, last, b = it.cost+e.cost, s, i
				}
			}
			if it.cost+least >= best {
				break
			}
		}
		for t := range 4 {
			c := 1.0
			run := min(straightest, s.run+1)
			if d := (t - int(s.way) + 4) % 4; d == 2 {
				continue
			} else if d != 0 {
				if s.run < straightest {
					continue
				}
				c, run = 2.2, 1
			}
			n := gridState{s.x + railWays[t][0], s.z + railWays[t][1], uint8(t), run, 0}
			k, d := near(n.x, n.z, int(s.k))
			if d > 14 {
				continue
			}
			n.k = int16(k)
			c += .09 * d * d
			if o, ok := cost[n]; !ok || it.cost+c < o {
				cost[n], prev[n] = it.cost+c, s
				delete(begun, n)
				heap.Push(h, gridItem{n, it.cost + c})
			}
		}
	}
	if b < 0 {
		return 0, -1, nil, nil
	}
	for s := last; ; s = prev[s] {
		if i, ok := begun[s]; ok {
			a = i
			break
		}
		cells, ways = append(cells, [2]int32{s.x, s.z}), append(ways, int(s.way))
	}
	slices.Reverse(cells)
	slices.Reverse(ways)
	return a, b, cells, ways
}

// mainWay is the compass direction nearest to the way a line is going.
func mainWay(l *lane, a, b int) int {
	dx, dz := l.x[l.at(b)]-l.x[l.at(a)], l.z[l.at(b)]-l.z[l.at(a)]
	if math.Abs(dx) >= math.Abs(dz) {
		if dx >= 0 {
			return 0
		}
		return 2
	} else if dz >= 0 {
		return 1
	}
	return 3
}

// berth turns a loop round so that it begins on its straightest part, where the station goes.
func (l *lane) berth(head, tail int) *lane {
	if !l.loop || l.n() < head+tail+16 {
		return l
	}
	best, at := math.Inf(-1), 0
	for i := range l.n() {
		dx, dz := l.x[l.at(i+head)]-l.x[l.at(i-tail)], l.z[l.at(i+head)]-l.z[l.at(i-tail)]
		if v := max(math.Abs(dx), math.Abs(dz)) - math.Min(math.Abs(dx), math.Abs(dz)); v > best+.5 {
			best, at = v, i
		}
	}
	return &lane{x: append(slices.Clone(l.x[at:]), l.x[:at]...), z: append(slices.Clone(l.z[at:]), l.z[:at]...), loop: true}
}

// track lays out the rails: head of them in a straight line at the start, and tail at the end. On a loop the two ends meet
// at the station, a block apart. It zigzags along each glide, and gives them back as the rails they run between.
func track(l *lane, glides []glide, head, tail int) ([]railCell, []glide, error) {
	n := l.n()
	if n < head+tail+16 {
		return nil, nil, fmt.Errorf("That line is too short for a station and some track. Draw it at least %d blocks long.", head+tail+16)
	}
	way := mainWay(l, 0, head)
	if l.loop {
		way = mainWay(l, -tail, head)
	}
	cell := func(i int) [2]int32 { return [2]int32{int32(math.Floor(l.x[i])), int32(math.Floor(l.z[i]))} }
	var out []railCell
	c := cell(0)
	first := c
	for range head {
		out = append(out, railCell{x: c[0], z: c[1], in: way, out: way})
		c = [2]int32{c[0] + railWays[way][0], c[1] + railWays[way][1]}
	}
	last, end := way, [2]int32{first[0] - railWays[way][0]*2, first[1] - railWays[way][1]*2}
	if !l.loop {
		last, end = mainWay(l, n-1-tail, n-1), cell(n-1)
	}
	to := [2]int32{end[0] - railWays[last][0]*int32(tail-1), end[1] - railWays[last][1]*int32(tail-1)}
	// ends are the ways the track so far could stop: a zigzag may finish on either foot, or a little sooner. reach carries the
	// best of them on to the best of some places.
	ends, k := [][]railCell{out}, head-1
	reach := func(goals []gridEnd) ([]railCell, int) {
		var from []gridEnd
		for _, e := range ends {
			h := e[len(e)-1]
			from = append(from, gridEnd{[2]int32{h.x, h.z}, h.in, k, float64(len(e))})
		}
		a, b, cells, in := gridWay(l.x, l.z, from, goals)
		if b < 0 {
			return nil, b
		}
		c := slices.Clone(ends[a])
		for i, q := range cells {
			c[len(c)-1].out = in[i]
			c = append(c, railCell{x: q[0], z: q[1], in: in[i], out: in[i]})
		}
		return c, b
	}
	var on []glide
	for _, g := range glides {
		x, z := 0, 1
		if l.x[g.b] < l.x[g.a] {
			x = 2
		}
		if l.z[g.b] < l.z[g.a] {
			z = 3
		}
		var goals []gridEnd // it joins the diagonal wherever that's shortest, so it never doubles back
		for d := 0; d < 8 && g.a+d+glideLast <= g.b; d++ {
			for _, w := range [2]int{x, z} {
				goals = append(goals, gridEnd{cell(g.a + d), w, g.a + d, -math.Sqrt2 * float64(d)})
			}
		}
		if out, _ = reach(goals); out == nil {
			return nil, nil, errNoRoom
		}
		g.a, k = len(out)-1, g.b-6
		long := int(2 * math.Abs(l.x[g.b]-out[g.a].mid(0)))
		ends = nil
		for d := range 9 {
			if long+1-d > 4 {
				ends = append(ends, zigzag(out, x, z, long+1-d))
			}
		}
		if len(ends) == 0 {
			return nil, nil, errNoRoom
		}
		on = append(on, g)
	}
	if out, _ = reach([]gridEnd{{to, last, n - tail, 0}}); out == nil {
		return nil, nil, errNoRoom
	}
	for i := 1; i < tail; i++ {
		to = [2]int32{to[0] + railWays[last][0], to[1] + railWays[last][1]}
		out = append(out, railCell{x: to[0], z: to[1], in: last, out: last})
	}
	for j := range on { // how far each zigzag ended up going
		g := &on[j]
		g.b = g.a
		for i := g.a + 1; i <= g.b+2 && i < len(out); i++ {
			if out[i].turns() {
				g.b = i
			}
		}
	}
	return out, on, nil
}

// meets lists the pairs of rails, not next to each other along the track, that are side by side or one above the other.
func meets(c []railCell) (out [][2]int) {
	at := map[[2]int32][]int{}
	for i, q := range c {
		at[[2]int32{q.x, q.z}] = append(at[[2]int32{q.x, q.z}], i)
	}
	for i, q := range c {
		for dx := int32(-1); dx <= 1; dx++ {
			for dz := int32(-1); dz <= 1; dz++ {
				for _, j := range at[[2]int32{q.x + dx, q.z + dz}] {
					if j > i+2 {
						out = append(out, [2]int{i, j})
					}
				}
			}
		}
	}
	return
}

// climb gives every rail its height. It keeps as close as it can to want, never changes height on a corner or in a station,
// and gets back to the height of the last station in time. gap is how many rails there are between one step and the next.
func climb(c []railCell, want []float64, head, tail, gap int, start, end int32) error {
	n := len(c)
	fixed := func(i int) bool { return i < head || i >= n-tail }
	room := make([]int, n+1) // how many more steps could still be made from here
	for i := n - 2; i >= 0; i-- {
		if room[i] = room[i+1]; !fixed(i) && !fixed(i+1) && !c[i].turns() && !c[i+1].turns() {
			room[i]++
		}
	}
	y, since := start, 99
	for i := range c {
		if c[i].y = y; c[i].kind == 0 {
			c[i].kind = 'f'
		}
		if i == n-1 {
			break
		}
		since++
		if fixed(i) || fixed(i+1) || c[i].turns() || c[i+1].turns() {
			continue
		}
		off := want[i+1] - float64(y)
		must := int(math.Abs(float64(end-y))) >= room[i]*4/5-2
		if must {
			off = float64(end - y)
		}
		if since < gap && !must || math.Abs(off) < .6 {
			continue
		}
		if off > 0 && c[i].kind != 'd' {
			c[i].kind = 'u'
			y++
			since = 0
		} else if off < 0 && c[i].kind != 'u' {
			c[i+1].kind = 'd'
			y--
			since = 0
		}
	}
	if y != end {
		return errNoRoom
	}
	return nil
}

func (c railCell) shape() string {
	switch {
	case c.turns():
		a, b := (c.in+2)%4, c.out
		if a == 0 || a == 2 {
			a, b = b, a
		}
		return railNames[a] + "_" + railNames[b]
	case c.kind == 'u':
		return "ascending_" + railNames[c.in]
	case c.kind == 'd':
		return "ascending_" + railNames[(c.in+2)%4]
	case c.in%2 == 0:
		return "east_west"
	}
	return "north_south"
}

// power decides which rails push the cart: on, off for those that stop it, or plain.
func power(c []railCell) []string {
	n := len(c)
	out := make([]string, n)
	last := -9
	for i := range c {
		k := "rail"
		switch {
		case i == 0 || i >= n-1:
			k = "off"
		case i < 4 || i >= n-4 || c[i].turns():
		case c[i].kind == 'u':
			if i%3 != 0 || c[i-1].kind != 'u' {
				k = "on"
			}
		case c[i].kind == 'd':
			if i-last > 4 || c[i-1].kind != 'd' {
				k = "on"
			}
		default:
			soon := false
			for j := i + 1; j <= min(n-1, i+3); j++ {
				soon = soon || c[j].kind == 'u'
			}
			if i-last >= 8 || i-last == 1 && (last < 1 || out[last-1] != "on") || i <= 8 || soon || c[min(n-1, i+1)].turns() && i-last > 3 {
				k = "on"
			}
		}
		if out[i] = k; k == "on" {
			last = i
		}
	}
	return out
}

// beside is the cell to the right of a rail, or to its left, and so far on.
func (c railCell) beside(right, on int32) (int32, int32) {
	a, r := railWays[c.in], railWays[(c.in+1)%4]
	return c.x + a[0]*on + r[0]*right, c.z + a[1]*on + r[1]*right
}

func planRail(q drawAsk, have *Volume, floor int32) (*laid, error) {
	l, err := trace(q, q.softness())
	if err != nil {
		return nil, err
	}
	ride := q.Kind == "coaster"
	head, tail := 14, 14
	if l.loop {
		head, tail = 12, 9
	}
	if l = l.berth(head, tail); l.n() < head+tail+16 {
		_, _, err := track(l, nil, head, tail)
		return nil, err
	}
	if d := l.diagonals(); len(d) > 0 {
		s, err := survey(q, l, have, floor)
		if err != nil {
			return nil, err
		}
		var g []glide
		s.lie(1.5)
		if ride {
			for i := range s.g {
				s.g[i] = max(s.g[i], s.wet[i]+1)
			}
			g = flats(l, d, s.g, min([]float64{16, 28, 46}[max(0, min(2, q.Wide))], float64(l.n())*.2), head+6, l.n()-tail-6)
		} else {
			s.grade(9, 1./6, 2)
			g = levels(d, s.h, head+6, l.n()-tail-6)
		}
		if len(g) > 0 { // if it doesn't work out, the diagonals go in steps
			if o, err := layRail(q, l, g, have, floor, head, tail); err == nil {
				return o, nil
			}
		}
	}
	return layRail(q, l, nil, have, floor, head, tail)
}

// layRail lays the track along a line, with a zigzag along each glide.
func layRail(q drawAsk, l *lane, glides []glide, have *Volume, floor int32, head, tail int) (*laid, error) {
	ride := q.Kind == "coaster"
	c, glides, err := track(l, glides, head, tail)
	if err != nil {
		return nil, err
	}
	close := meets(c)
	if !ride && len(close) > 0 {
		return nil, errors.New("The track crosses itself, or runs right beside itself. Leave at least 3 blocks between, or draw it without crossing.")
	}
	g := &lane{}
	for _, p := range c {
		g.x, g.z = append(g.x, float64(p.x)+.5), append(g.z, float64(p.z)+.5)
	}
	s, err := survey(q, g, have, floor)
	if err != nil {
		return nil, err
	}
	n := len(c)
	s.half = 1.6
	s.lie(1.5)
	level := func(a, b int) float64 { // the ground a station stands on
		t := 0.0
		for i := a; i < b; i++ {
			t += max(s.g[i], s.wet[i]+1)
		}
		return math.Round(t / float64(b-a))
	}
	y0, y1 := level(0, head), level(n-tail, n)
	if l.loop {
		y0 = math.Round((y0*float64(head) + y1*float64(tail)) / float64(head+tail))
		y1 = y0
	}
	for i := range s.g {
		if i < head {
			s.g[i], s.wet[i] = y0, dry
		} else if i >= n-tail {
			s.g[i], s.wet[i] = y1, dry
		}
	}
	station := func(i int) bool { return i < head || i >= n-tail }
	s.broad = func(i int) float64 {
		if station(i) {
			return 5.2
		}
		return 2.3
	}
	if ride {
		want := s.thrills(c, glides, q.Wide, head, tail, y0)
		for try := 0; ; try++ {
			d := slices.Clone(c)
			if err = climb(d, want, head, tail, 0, int32(y0)+1, int32(y1)+1); err != nil {
				return nil, err
			}
			bad := false
			for _, p := range close { // where it passes over itself, one of them goes higher
				if a, b := d[p[0]].y, d[p[1]].y; max(a-b, b-a) < 6 {
					bad = true
					i := p[1]
					if a > b && !station(p[0]) || station(p[1]) {
						i = p[0]
					}
					for j := max(0, i-14); j < min(n, i+15); j++ {
						want[j] = max(want[j], float64(min(a, b)+8)-max(0, math.Abs(float64(j-i))-3)*.7)
					}
				}
			}
			if !bad {
				c = d
				break
			} else if try == 12 {
				return nil, errors.New("The track crosses itself without room for one part to go over the other. Try crossing further from the station, or not at all.")
			}
		}
		return s.coaster(c, head, tail, l.loop)
	}
	s.grade(9, 1./6, 2)
	want := make([]float64, n)
	for i := range want {
		want[i] = s.h[i]
	}
	flattened(want, glides, 1./5)
	for i := range want {
		want[i]++
	}
	if err := climb(c, want, head, tail, 3, int32(y0)+1, int32(y1)+1); err != nil {
		return nil, err
	}
	for i := range c {
		s.h[i] = float64(c[i].y - 1)
	}
	s.runs(4, 7)
	for i := range c {
		if station(i) {
			s.how[i] = onLand
		}
	}
	return s.railway(c, head, tail, l.loop)
}

// lay puts the rails down, once whatever they lie on is there.
func (s *strip) rails(c []railCell, bed string) {
	pw := power(c)
	for i, q := range c {
		s.room(q.x, q.z, q.y, q.y+3)
		under := bed
		if pw[i] == "on" {
			under = "redstone_block"
		}
		s.put(q.x, q.y-1, q.z, under)
		if !s.solid(q.x, q.y-2, q.z) && s.how[i] == onLand {
			s.put(q.x, q.y-2, q.z, "stone")
		}
	}
	for i, q := range c {
		switch pw[i] {
		case "rail":
			s.put(q.x, q.y, q.z, "rail[shape="+q.shape()+"]")
		case "on":
			s.put(q.x, q.y, q.z, "powered_rail[powered=true,shape="+q.shape()+"]")
		default:
			s.put(q.x, q.y, q.z, "powered_rail[powered=false,shape="+q.shape()+"]")
		}
	}
}

func (s *strip) railway(c []railCell, head, tail int, loop bool) (*laid, error) {
	k := pickLook(railLooks, s.q.Style)
	s.look = k
	n := len(c)
	s.bank(2.3, 1, .8)
	if err := s.clear(func(o int32) bool {
		i := int(s.near[o])
		return s.how[i] != inTunnel && float64(s.far[o]) <= s.broad(i)+1 || s.how[i] == onLand && s.to[o] != s.land[o]
	}); err != nil {
		return nil, err
	}
	s.shape()
	s.bore(1.6, 4)
	s.bridge(1.6)
	b := s.b
	for o := range s.near {
		i := int(s.near[o])
		if i < 0 || s.land[o] == noLand || float64(s.far[o]) > 1.7 {
			continue
		}
		x, z := s.xz(int32(o))
		y := c[i].y - 1
		if s.how[i] == onBridge {
			s.put(x, y, z, k.deck)
			continue
		}
		s.put(x, y, z, b.oneOf(k.top, x, 0, z))
		if !s.solid(x, y-1, z) {
			s.put(x, y-1, z, "stone")
		}
		s.room(x, z, y+1, y+4)
	}
	for i, q := range c { // sleepers
		if q.turns() || i%2 == 1 {
			continue
		}
		for _, w := range []int32{-1, 1} {
			x, z := q.beside(w, 0)
			s.put(x, q.y-1, z, k.base)
		}
	}
	s.stop(c, 0, head, 1, loop, nil)
	s.stop(c, n-tail, tail, -1, loop, nil)
	s.rails(c, k.base)
	for i := head + 9; i < n-tail-4; i += 21 { // the wires that ran beside every railway
		if s.how[i] != onLand || c[i].turns() {
			i -= 20
			continue
		}
		x, z := c[i].beside(-5, 0)
		o := s.col(x, z)
		if o < 0 || s.land[o] == noLand || s.made[o] || s.pond[o] > s.land[o] || s.far[o] < 3.5 {
			i -= 20
			continue
		}
		y := s.to[o]
		s.room(x, z, y+1, y+8)
		for h := int32(1); h <= 6; h++ {
			s.put(x, y+h, z, "stripped_spruce_log")
		}
		for _, w := range []int32{-6, -4} {
			ax, az := c[i].beside(w, 0)
			if s.kind(ax, y+6, az) == kAir || s.mine(ax, y+6, az) == b.dig {
				s.put(ax, y+6, az, "spruce_fence")
			}
		}
	}
	s.seal("stone")
	s.Say = append(s.Say, tallyOf(map[bool]int{true: 1, false: 2}[loop], "station", "stations"))
	return s.finish(), nil
}

// stop builds a station along some of the track. way is 1 where carts set off from its first rail, and -1 where they
// arrive at its last. A coaster has its own colours.
func (s *strip) stop(c []railCell, from, long, way int, loop bool, r *rideLook) {
	b := s.b
	floor, post, roof, roof2 := "polished_andesite*3|andesite|smooth_stone", "stripped_spruce_log", "dark_oak_slab", "dark_oak_planks"
	if r != nil {
		floor, post, roof, roof2 = r.floor, r.post, r.roof, r.roof2
	}
	a := c[from]
	y := a.y
	lo, hi := int32(0), int32(long-1)
	if loop && way > 0 { // the platform carries on across the gap between the last rail and the first
		lo = -1
	}
	if s.Marks["station"] = append(s.Marks["station"], [3]int32{a.x, y, a.z}); long < 6 {
		return
	}
	for on := lo; on <= hi; on++ {
		for w := int32(-3); w <= 5; w++ {
			x, z := a.beside(w, on)
			o := s.col(x, z)
			if o < 0 {
				continue
			}
			if w != 0 {
				s.room(x, z, y, y+7)
			}
			if w >= 1 && w <= 4 {
				for q := y - 1; q > y-5 && !s.solid(x, q, z); q-- {
					s.put(x, q, z, "stone_bricks|cobblestone")
				}
				if w == 4 {
					s.put(x, y, z, map[bool]string{true: "polished_andesite_slab", false: "smooth_stone_slab"}[r == nil])
				} else {
					s.put(x, y, z, b.oneOf(floor, x, 0, z))
				}
			} else if w == -2 && r != nil && !(on == lo || on == hi) {
				s.put(x, y, z, r.trim)
			}
		}
		// The roof: two slopes, on posts along the back edge.
		for w := int32(0); w <= 5; w++ {
			x, z := a.beside(w, on)
			h := y + 5
			n := roof
			if r != nil {
				n = roof
				if (on+20)/2%2 == 0 {
					n = roof2
				}
				if w == 0 || w == 5 {
					h--
				}
				s.put(x, h, z, n)
				continue
			}
			switch w {
			case 0, 5:
				s.put(x, h, z, n)
			case 1, 4:
				s.put(x, h, z, n+"[type=top]")
			default:
				s.put(x, h+1, z, n)
			}
			_ = roof2
		}
	}
	for on := lo + 1; on <= hi; on += 5 {
		x, z := a.beside(3, on)
		for q := y + 1; q <= y+4; q++ {
			s.put(x, q, z, post)
		}
		s.put(x, y+5, z, post)
		if s.q.Lamps && (on-lo-1)/5%2 == 1 {
			lx, lz := a.beside(2, on)
			s.put(lx, y+5, lz, map[bool]string{true: "dark_oak_planks", false: roof}[r == nil])
			s.put(lx, y+4, lz, "lantern[hanging=true]")
		}
	}
	// The end of the line: something solid for the cart to stop against, or push off from, and a button to set off.
	end, back := c[from], int32(-1)
	if way < 0 {
		end, back = c[from+long-1], 1
	}
	if !(loop && way < 0) {
		x, z := end.beside(0, back)
		s.room(x, z, y, y+3)
		s.put(x, y-1, z, "stone_bricks")
		s.put(x, y, z, map[bool]string{true: "polished_andesite", false: "lime_concrete"}[r == nil])
	}
	if loop && way < 0 {
		return
	}
	x, z := end.beside(1, 0)
	s.put(x, y+1, z, "stone_button[face=floor,facing="+railNames[end.in]+"]")
	x, z = end.beside(2, -2*back)
	s.put(x, y+1, z, "barrel[facing=up]")
	e := Extra{Kind: "items"}
	for i := uint8(0); i < 6; i++ {
		e.Items = append(e.Items, Stack{Slot: i, Name: "minecart", Count: 1})
	}
	s.b.jot(x-s.at0.X1, y+1+drawUp, z-s.at0.Z1, e)
	if way > 0 {
		s.Carts = append(s.Carts, [3]int32{end.x, y, end.z})
	}
}

// thrills is the height a coaster would like to be at each rail: up a lift hill, down a drop, then over smaller hills.
func (s *strip) thrills(c []railCell, glides []glide, size, head, tail int, ground float64) []float64 {
	n := len(c)
	base := make([]float64, n)
	for i := range base {
		base[i] = max(s.g[i], s.wet[i]+1) + 4
	}
	base = hold(blur(base, 5, false), .4, false, true)
	for range 12 { // a glide is as high as the highest land it crosses, and what's either side leads up to it
		for _, g := range glides {
			h := slices.Max(base[g.a : g.b+1])
			for i := g.a; i <= g.b; i++ {
				base[i] = h
			}
		}
		if len(glides) > 0 {
			base = hold(base, .4, false, true)
		}
	}
	free, room := 0, n-head-tail
	for i, k := head, 0; i < n-tail; i++ {
		for k < len(glides) && i > glides[k].b {
			k++
		}
		if k < len(glides) && i >= glides[k].a {
			room--
		} else if !c[i].turns() && !c[i+1].turns() {
			free++
		}
	}
	ease := max(.35, .92*float64(free)/float64(max(1, room))) // corners can't climb, so hills are longer where there are more of them
	top := min([]float64{16, 28, 46}[max(0, min(2, size))], float64(n-head-tail)*ease/4.2)
	if len(glides) > 0 {
		top = min(top, float64(glides[0].a-head-5-12)*ease/2)
	}
	type point struct{ i, h float64 }
	at := float64(head + 5)
	pts := []point{{0, 0}, {at, 0}}
	add := func(d, h float64) { at += d; pts = append(pts, point{at, h}) }
	stop := float64(n - tail - 6)
	add(top/ease, top)
	add(4, top)
	add(top/ease, 0)
	add(4, 0)
	for a := top * .66; ; a *= .74 {
		if a < 5 {
			a = max(5, top*.3)
		}
		h := a
		for len(glides) > 0 && at+2*h/ease+8 > float64(glides[0].a) { // a smaller hill before the glide, or none
			if b := (float64(glides[0].a) - at - 8) * ease / 2; b >= 5 {
				h = b
				break
			}
			at, glides = max(at, float64(glides[0].b+4)), glides[1:]
			pts = append(pts, point{at, 0})
		}
		if at+2*h/ease+10 > stop {
			break
		}
		add(h/ease, h)
		add(3, h)
		add(h/ease, 0)
		add(5, 0)
	}
	out := make([]float64, n)
	j := 0
	for i := range out {
		for j+1 < len(pts) && pts[j+1].i <= float64(i) {
			j++
		}
		h := pts[j].h
		if j+1 < len(pts) && pts[j+1].i > pts[j].i {
			h += (pts[j+1].h - pts[j].h) * (float64(i) - pts[j].i) / (pts[j+1].i - pts[j].i)
		}
		out[i] = base[i] + h
		if i < head+5 {
			out[i] = ground + 1
		}
	}
	return out
}

func (s *strip) coaster(c []railCell, head, tail int, loop bool) (*laid, error) {
	k := &rideLooks[0]
	for i := range rideLooks {
		if rideLooks[i].name == s.q.Style {
			k = &rideLooks[i]
		}
	}
	n := len(c)
	s.how, s.left, s.run, s.h = make([]uint8, n), make([]float64, n), make([]float64, n), make([]float64, n)
	for i := range c {
		if s.h[i] = float64(c[i].y - 1); i >= head && i < n-tail {
			s.how[i] = onBridge // it stands on legs, so the land stays as it is
		}
	}
	s.bank(2.3, 1, .8)
	if err := s.clear(func(o int32) bool {
		i := int(s.near[o])
		return float64(s.far[o]) <= s.broad(i)+1 && c[i].y-s.land[o] < 16 || s.to[o] != s.land[o]
	}); err != nil {
		return nil, err
	}
	s.shape()
	taken := map[[3]int32]bool{} // the space carts and riders need
	for _, q := range c {
		for w := int32(-1); w <= 1; w++ {
			for v := int32(-1); v <= 1; v++ {
				if v != 0 && !q.turns() {
					continue
				}
				x, z := q.beside(w, v)
				for h := int32(0); h <= 4; h++ {
					taken[[3]int32{x, q.y + h, z}] = true
				}
			}
		}
	}
	for p := range taken {
		if s.have.At(p[0], p[1], p[2]) != 0 {
			s.dig(p[0], p[1], p[2])
		}
	}
	turned := func(n string, q railCell, across bool) string {
		if !hasAny(n, "_log") {
			return n
		}
		if (q.in%2 == 0) != across {
			return n + "[axis=x]"
		}
		return n + "[axis=z]"
	}
	legs := func(i int) bool {
		q := c[i]
		type part struct {
			p [3]int32
			n string
		}
		var l []part
		foot := int32(noLand)
		for _, w := range []int32{-1, 1} {
			for d := int32(0); ; d++ {
				off := w * (1 + d/9)
				x, z := q.beside(off, 0)
				y := q.y - 2 - d
				o := s.col(x, z)
				if o < 0 || s.land[o] == noLand {
					return false
				}
				if y <= s.to[o] {
					foot = max(foot, y)
					break
				}
				if taken[[3]int32{x, y, z}] || s.kind(x, y, z) == kMade {
					return false
				}
				l = append(l, part{[3]int32{x, y, z}, k.leg})
				if d > 0 && d%9 == 0 { // where it steps out
					x, z = q.beside(w*(d/9), 0)
					l = append(l, part{[3]int32{x, y, z}, k.leg})
				}
			}
		}
		for d := int32(0); q.y-2-d > foot+1; d += 6 {
			for off := -(d / 9); off <= d/9; off++ {
				x, z := q.beside(off, 0)
				if y := q.y - 2 - d; !taken[[3]int32{x, y, z}] {
					l = append(l, part{[3]int32{x, y, z}, turned(k.brace, q, true)})
				}
			}
		}
		for _, p := range l {
			s.put(p.p[0], p.p[1], p.p[2], p.n)
		}
		return true
	}
	last := -9
	for i := head; i < n-tail; i++ {
		if q := c[i]; !q.turns() && i-last >= 7 && legs(i) {
			last = i
		}
	}
	for i, q := range c {
		if i < head || i >= n-tail {
			continue
		}
		if x, z := q.x, q.z; !taken[[3]int32{x, q.y - 2, z}] && !s.solid(x, q.y-2, z) && (q.kind != 'f' || q.turns()) {
			s.put(x, q.y-2, z, turned(k.bed, q, false))
		}
		for _, w := range []int32{-1, 1} {
			x, z := q.beside(w, 0)
			if p := [3]int32{x, q.y - 1, z}; i%2 == 0 && !q.turns() && !taken[p] && !s.solid(x, q.y-1, z) {
				s.put(x, q.y-1, z, k.tie+"[type=top]")
			}
		}
	}
	s.stop(c, 0, head, 1, loop, k)
	s.stop(c, n-tail, tail, -1, loop, k)
	s.rails(c, k.bed)
	if hasAny(k.bed, "_log") {
		for i, q := range c {
			if id := s.mine(q.x, q.y-1, q.z); id != 0 && bare(s.b.v.States[id]) == k.bed && i > 0 {
				s.put(q.x, q.y-1, q.z, turned(k.bed, q, false))
			}
		}
	}
	hi, lo := c[0].y, c[0].y
	drop, from := int32(0), c[0].y
	for i, q := range c {
		hi, lo = max(hi, q.y), min(lo, q.y)
		if q.kind == 'u' || i == 0 {
			from = q.y
		}
		if q.kind == 'f' && i > 0 && c[i-1].kind == 'u' {
			from = q.y
		}
		drop = max(drop, from-q.y)
	}
	s.Say = append(s.Say, fmt.Sprintf("a %d block drop", drop), fmt.Sprintf("about a %d second ride", n/8+4))
	for i := range s.how {
		s.how[i] = onLand
	}
	return s.finish(), nil
}
