package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
)

// Building on ordinary, hilly land. A flat world has one ground height, and a build sits on that. On natural land every
// spot has its own, so the builder looks at the ground where each build is going and picks the height that needs the
// least digging. The land then slopes to meet it (see fit.go), and what was there is saved whole, so it can come back.

// Site is what the ground is like where a build goes.
type Site struct {
	Low  int32 `json:"low"` // leaving out the odd hole or pinnacle
	High int32 `json:"high"`
	Wet  int   `json:"wet"` // how much of it is under water, in hundredths
	OK   bool  `json:"ok"`  // the player has seen that it's steep, or wet, and wants it there
}

// tall is how much the ground rises and falls there.
func (t *Site) tall() int32 { return t.High - t.Low }

// rough says whether a build's place is worth asking about: a big step in the land for its size, or mostly water.
func (it *Item) rough() bool {
	t := it.Site
	return t != nil && !t.OK && (t.tall() > max(12, min(it.W, it.D)/6) || t.Wet > 45)
}

// spotted is the ground at one column.
type spotted struct {
	x, z, y int32
	wet     bool
}

// surface looks at the top of the land in a box, a sample of it if it's big. Trees, plants and buildings are looked
// through. Only land that's been read counts, and miss is the share of it that hasn't been.
func (l *live) surface(b Box, most int) (out []spotted, miss float64) {
	if l == nil {
		return nil, 1
	}
	each, all, none := int32(3), 0, 0
	if int64(b.X2-b.X1+1)*int64(b.Z2-b.Z1+1) < 400 {
		each = 1
	}
	defer func() { miss = float64(none) / float64(max(1, all)) }()
	cx1, cz1, cx2, cz2 := b.X1>>4, b.Z1>>4, b.X2>>4, b.Z2>>4
	step := int32(1)
	for int((cx2-cx1)/step+1)*int((cz2-cz1)/step+1) > most {
		step++
	}
	for cx := cx1; cx <= cx2; cx += step {
		for cz := cz1; cz <= cz2; cz += step {
			all++
			v := newVolume()
			l.mu.Lock()
			col := l.cols[[2]int32{cx, cz}]
			if col != nil && col.got {
				l.fill(v, [2]int32{cx, cz}, col, 0, 0, map[uint32]uint16{})
			}
			l.mu.Unlock()
			if len(v.Sections) == 0 {
				none++
				continue
			}
			kinds := make([]uint8, len(v.States))
			for i, st := range v.States {
				if kinds[i] = kindOf(st); i == 0 {
					kinds[i] = kAir
				}
			}
			for z := cz<<4 + each/2; z < cz<<4+16; z += each {
				for x := cx<<4 + each/2; x < cx<<4+16; x += each {
					if !b.has(x, z) {
						continue
					}
				down:
					for y := int32(319); y >= -64; y-- {
						sec := v.Sections[[3]int32{cx, (y >> 4) - liveLow, cz}]
						if sec == nil {
							y &^= 15
							continue
						}
						switch kinds[sec.B[(y&15)<<8|(z&15)<<4|(x&15)]] {
						case kLand:
							out = append(out, spotted{x, z, y, false})
							break down
						case kWater:
							out = append(out, spotted{x, z, y, true})
							break down
						}
					}
				}
			}
		}
	}
	return
}

// siteOf picks a height for a build from the ground where it's going.
func siteOf(l []spotted) (int32, *Site) {
	hs := make([]int32, len(l))
	wet := 0
	for i, p := range l {
		hs[i] = p.y
		wet += b2i(p.wet)
	}
	slices.Sort(hs)
	at := func(f float64) int32 { return hs[int(f*float64(len(hs)-1))] }
	return at(.5), &Site{Low: at(.05), High: at(.95), Wet: 100 * wet / len(hs)}
}

// seat finds the ground height for an item, from land that's been read already. sure is for when all of it has just been
// read. It reports false if there isn't enough to go by. s.mu is held.
func (s *studio) seat(w *World, it *Item, sure bool) bool {
	if w.Flat {
		return true
	}
	if o := w.within(it); o != nil { // it stands inside something else on the map, on that thing's own ground
		if o.At == nil && !s.seat(w, o, sure) {
			return false
		}
		y := s.level(w, o)
		it.At, it.Site = &y, nil
		return true
	}
	l := s.a.land()
	if l == nil {
		return false
	}
	b := it.box()
	all, miss := l.surface(b, 100)
	if len(all) == 0 || !sure && miss > .2 {
		return false
	}
	// Something that's on its way elsewhere takes its slopes with it, and the land that was there before comes back.
	sv := s.saved(w)
	var gone []*layer
	for _, o := range append(slices.Clone(w.Items), w.Left...) {
		if l := sv.layer(o.ID); l != nil && l.Dense && (w.item(o.ID) == nil || o.Built != nil && !o.Built.same(s.snap(w, o))) {
			gone = append(gone, l)
		}
	}
	kinds := make([][]uint8, len(gone))
	for i, l := range gone {
		kinds[i] = make([]uint8, len(l.V.States))
		for j, st := range l.V.States {
			if j > 0 {
				kinds[i][j] = kindOf(st)
			}
		}
	}
	was := map[[2]int32]bool{}
	for n, p := range all {
	layers:
		for i, l := range gone {
			if !l.Box.has(p.x, p.z) {
				continue
			}
			for y := int32(319); y >= l.Low; y-- {
				if k := kinds[i][l.V.At(p.x, y, p.z)]; k == kLand || k == kWater {
					all[n].y, all[n].wet, was[[2]int32{p.x, p.z}] = y, k == kWater, true
					break layers
				}
			}
		}
	}
	// Where something of ours stands, and nothing says what was there before, what's to be seen isn't the land.
	var ours []Box
	for _, o := range append(slices.Clone(w.Items), w.Left...) {
		if o.Built != nil && !o.Loose {
			ours = append(ours, o.Built.Box)
		}
		ours = append(ours, o.Stale...)
	}
	ours = append(ours, w.Gone...)
	open := slices.DeleteFunc(slices.Clone(all), func(p spotted) bool {
		return !was[[2]int32{p.x, p.z}] && slices.ContainsFunc(ours, func(b Box) bool { return b.has(p.x, p.z) })
	})
	if len(open)*4 < len(all) {
		if it.Built != nil && it.Built.At != nil { // it's hardly moved
			y := *it.Built.At
			it.At = &y
			return true
		}
		open = all
	}
	y, t := siteOf(open)
	if it.Site != nil {
		t.OK = it.Site.OK
	}
	it.At, it.Site = &y, t
	return true
}

// within is the build whose footprint an item stands wholly inside, if there is one.
func (w *World) within(it *Item) *Item {
	if it.Terrain {
		return nil
	}
	var in *Item
	for _, o := range w.layered() {
		if o.ID == it.ID {
			break
		}
		if !o.Terrain && !o.Loose && it.box().within(o.box()) {
			in = o
		}
	}
	return in
}

// unseat forgets where an item sat, because it's been moved or turned. Going back to where it's built is going back to the
// same height.
func (it *Item) unseat() {
	it.At, it.Site = nil, nil
	if b := it.Built; b != nil && b.At != nil && b.X == it.X && b.Z == it.Z && b.Rot == it.Rot {
		y := *b.At
		it.At = &y
	}
}

// sense works out whether the world is flat, from the land round a spot, before anything's been built in it. It does
// nothing if that land hasn't been read. s.mu is held.
func (s *studio) sense(w *World, x, z int32) {
	if w.Fixed || w.begun() {
		return
	}
	l := s.a.land()
	if l == nil {
		return
	}
	p, _ := l.surface(Box{x - senseReach, z - senseReach, x + senseReach, z + senseReach, 0}, 100)
	if len(p) < 400 {
		return
	}
	n, best := map[int32]int{}, 0
	for _, q := range p {
		if n[q.y]++; n[q.y] > best {
			best = n[q.y]
		}
	}
	switch flat := best*100 >= 88*len(p); {
	case flat && !w.Flat:
		w.Flat, w.Ground, w.Kind = true, flatGround, ""
	case !flat && best*100 < 70*len(p) && w.Flat:
		w.Flat = false
	default:
		return
	}
	for _, it := range w.Items {
		it.At, it.Site = nil, nil
		s.seat(w, it, false)
	}
	s.save()
}

const senseReach = 48

// sites makes sure the height is known for everything about to go up, going there to look where it has to.
func (s *studio) sites(ctx context.Context, bot *Bot, w *World) error {
	if w.Flat {
		return nil
	}
	s.mu.Lock()
	var l []*Item
	for _, it := range w.layered() {
		if it.At == nil && (it.Built == nil || !it.Built.same(s.snap(w, it))) {
			l = append(l, it)
		}
	}
	s.mu.Unlock()
	for _, it := range l {
		s.phase("Looking at the ground where %s goes", it.Name)
		b := it.box()
		looks := []Box{b}
		if it.W > 400 || it.D > 400 { // a few places in it are enough
			looks = nil
			for i := range int32(3) {
				for j := range int32(3) {
					x, z := b.X1+(it.W-48)*i/2, b.Z1+(it.D-48)*j/2
					looks = append(looks, Box{x, z, min(b.X2, x+47), min(b.Z2, z+47), 0})
				}
			}
		}
		for _, q := range looks {
			if err := bot.live.glance(ctx, bot, q, func(int, int) {}); errors.Is(err, errNoLand) {
				return fmt.Errorf("Brickie can't see the ground where %s goes, so nothing has been built.\nStand near the spot in the game, tap Bring Brickie to me, and try again. If it keeps happening, press Copy report and paste it into the chat.", it.Name)
			} else if err != nil {
				return err
			}
		}
		s.mu.Lock()
		ok := s.seat(w, it, true)
		s.mu.Unlock()
		if !ok {
			return fmt.Errorf("Brickie couldn't find any ground where %s goes, so nothing has been built.\nTry another spot.", it.Name)
		}
	}
	s.mu.Lock()
	s.save()
	s.mu.Unlock()
	return nil
}

// Steep is a build whose spot is worth another thought.
type Steep struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Low  int32  `json:"low"`
	High int32  `json:"high"`
	Y    int32  `json:"y"`
	Wet  int    `json:"wet"`
	Near bool   `json:"near"` // there's flatter ground close by
	X    int32  `json:"x"`
	Z    int32  `json:"z"`
	Far  int32  `json:"far"` // and how far off it is
}

// steep finds the first build on ground that's worth asking about. s.mu is held.
func (s *studio) steep(w *World) *Steep {
	if w.Flat {
		return nil
	}
	for _, it := range w.layered() {
		if !it.rough() || it.Terrain || it.Built != nil && it.Built.same(s.snap(w, it)) {
			continue
		}
		q := &Steep{ID: it.ID, Name: it.Name, Low: it.Site.Low, High: it.Site.High, Y: s.level(w, it), Wet: it.Site.Wet}
		q.X, q.Z, q.Near = s.flatter(w, it)
		q.Far = int32(math.Hypot(float64(q.X-it.X), float64(q.Z-it.Z)))
		return q
	}
	return nil
}

// flatter looks through the land that's been read for a better spot near an item: flatter, drier and clear of other
// builds.
func (s *studio) flatter(w *World, it *Item) (int32, int32, bool) {
	l := s.a.land()
	if l == nil || it.Site == nil {
		return 0, 0, false
	}
	const cell, reach = 8, 240 // cells are found by shifting, which rounds down on both sides of nought
	b := it.box()
	b.X1, b.Z1, b.X2, b.Z2 = b.X1-reach, b.Z1-reach, b.X2+reach, b.Z2+reach
	type sum struct{ lo, hi, n, wet int32 }
	grid := map[[2]int32]*sum{}
	seen, _ := l.surface(b, 1600)
	for _, p := range seen {
		k := [2]int32{p.x >> 3, p.z >> 3}
		c := grid[k]
		if c == nil {
			c = &sum{lo: p.y, hi: p.y}
			grid[k] = c
		}
		c.lo, c.hi, c.n, c.wet = min(c.lo, p.y), max(c.hi, p.y), c.n+1, c.wet+int32(b2i(p.wet))
	}
	type find struct {
		x, z  int32
		score float64
	}
	var best *find
	for dx := int32(-reach); dx <= reach; dx += cell {
		for dz := int32(-reach); dz <= reach; dz += cell {
			x, z := it.X+dx, it.Z+dz
			q := Box{x, z, x + it.W - 1, z + it.D - 1, 0}
			lo, hi, n, wet, miss := int32(1<<20), int32(-1<<20), int32(0), int32(0), false
			for i := q.X1 >> 3; i <= q.X2>>3 && !miss; i++ {
				for j := q.Z1 >> 3; j <= q.Z2>>3; j++ {
					c := grid[[2]int32{i, j}]
					if c == nil {
						miss = true
						break
					}
					lo, hi, n, wet = min(lo, c.lo), max(hi, c.hi), n+c.n, wet+c.wet
				}
			}
			if miss || n == 0 {
				continue
			}
			score := float64(hi-lo) + 30*float64(wet)/float64(n) + math.Hypot(float64(dx), float64(dz))/40
			if best != nil && score >= best.score || slices.ContainsFunc(w.Items, func(o *Item) bool {
				r := o.box()
				r.X1, r.Z1, r.X2, r.Z2 = r.X1-6, r.Z1-6, r.X2+6, r.Z2+6
				return o.ID != it.ID && r.hits(q)
			}) {
				continue
			}
			best = &find{x, z, score}
		}
	}
	now := float64(it.Site.tall()) + 30*float64(it.Site.Wet)/100
	if best == nil || best.score > now*.6 {
		return 0, 0, false
	}
	return best.x, best.z, true
}

// settleSteep takes the answer: build it there anyway, or move it to the flatter spot.
func (s *studio) settleSteep(w *World, id int, move bool, x, z int32) error {
	it := w.item(id)
	if it == nil {
		return errors.New("That build isn't on the map any more.")
	}
	if !move {
		if it.Site != nil {
			it.Site.OK = true
		}
		return nil
	}
	it.X, it.Z, it.Meet = x, z, nil
	it.unseat()
	s.seat(w, it, false)
	return nil
}

// siteReport adds the heights that were chosen to the report.
func (s *studio) siteReport(w *World) string {
	var l []string
	for _, it := range w.Items {
		switch {
		case it.At == nil:
			l = append(l, it.Name+" not measured")
		case it.Site != nil:
			l = append(l, fmt.Sprintf("%s at Y %d on ground from %d to %d, %d%% wet", it.Name, *it.At, it.Site.Low, it.Site.High, it.Site.Wet))
		default:
			l = append(l, fmt.Sprintf("%s at Y %d", it.Name, *it.At))
		}
	}
	sort.Strings(l)
	return strings.Join(l, "; ")
}

// room is how many layers there are between the ground and the bottom of the world.
func (w *World) room() int32 {
	if !w.Flat {
		return 120 // about what there is under an ordinary hill
	}
	return w.Ground - w.floor()
}

// baseHere is base on natural land, where every build has a height of its own.
func (w *World) baseHere(b Box) int32 {
	y := int32(320)
	for _, it := range append(slices.Clone(w.Items), w.Left...) {
		under := max(2, it.Base, it.Src.Down) + 1
		if it.room().hits(b) {
			g := w.Ground
			if it.At != nil {
				g = *it.At
			}
			y = min(y, g+it.Lift-under)
		}
		if o := it.Built; o != nil && o.Box.hits(b) {
			y = min(y, o.Y-max(under, o.Src.Down+1))
		}
	}
	if w.Dug != nil {
		y = min(y, *w.Dug-1)
	}
	if y == 320 {
		y = w.Ground - 3
	}
	return max(-64, y)
}
