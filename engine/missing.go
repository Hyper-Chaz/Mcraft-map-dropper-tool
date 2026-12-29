package main

import (
	"context"
	"errors"
	"slices"
	"sort"
)

// Something that's partly there already, such as a map with a piece missing, can be filled in. The rest is left alone,
// along with anything that's been changed by hand.

// twin is a build that was found standing in the world already.
type twin struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	X       int32  `json:"x"`
	Z       int32  `json:"z"`
	Missing int    `json:"missing"` // columns of it that are bare ground now
}

type topKey struct {
	name string
	up   int32
}

// tops is the highest solid block of every column that's been read, counted from the ground up.
func (l *live) tops(ground int32) map[[2]int32]topKey {
	l.mu.Lock()
	var cs [][2]int32
	for c, col := range l.cols {
		if l.whole(c) || col.got && l.run[c] { // read whole earlier in this job counts, though the game has let go of it since
			cs = append(cs, c)
		}
	}
	l.mu.Unlock()
	out := make(map[[2]int32]topKey, len(cs)*256)
	for _, c := range cs {
		v := newVolume()
		l.mu.Lock()
		if col := l.cols[c]; col != nil {
			l.fill(v, c, col, 0, 0, map[uint32]uint16{})
		}
		l.mu.Unlock()
		topsOf(v, func(x, y, z int32, name string) { out[[2]int32{x, z}] = topKey{name, y + liveLow*16 - ground} })
	}
	return out
}

func topsOf(v *Volume, f func(x, y, z int32, name string)) {
	solid, names := make([]bool, len(v.States)), spelled(v)
	for i, st := range v.States {
		k := kindOf(st)
		solid[i] = i > 0 && k != kAir && k != kPlant && !running(st)
	}
	high := map[[2]int32][]int32{}
	for k := range v.Sections {
		c := [2]int32{k[0], k[2]}
		high[c] = append(high[c], k[1])
	}
	for c, ys := range high {
		slices.SortFunc(ys, func(a, b int32) int { return int(b - a) })
		for i := int32(0); i < 256; i++ {
			x, z := i&15, i>>4
		column:
			for _, sy := range ys {
				sec := v.Sections[[3]int32{c[0], sy, c[1]}]
				for y := int32(15); y >= 0; y-- {
					if id := sec.B[y<<8|z<<4|x]; id != 0 && solid[id] {
						f(c[0]<<4|x, sy<<4|y, c[1]<<4|z, names[id])
						break column
					}
				}
			}
		}
	}
}

// seek looks for something that's about to be built in what's there already, wherever it stands. It's how a map that
// lost a piece is recognised, even if it was put on the plan a little way off.
func (s *studio) seek(bot *Bot, w *World, hit []string) *twin {
	s.mu.Lock()
	todo := s.pending(w)
	var it *Item
	if len(todo) == 1 && todo[0].Do == "new" && len(hit) == 1 {
		it = w.item(todo[0].ID)
	}
	flat, ground := w.Flat, w.Ground
	s.mu.Unlock()
	if it == nil || !flat || it.Lift != 0 || bot.live == nil || it.W*it.D < 1000 {
		return nil
	}
	m, err := s.model(it.Src, it.Rot)
	if err != nil {
		return nil
	}
	s.phase("Checking whether it's here already")
	mine := map[[2]int32]topKey{}
	for x := int32(0); x < m.W; x += buildPiece {
		for z := int32(0); z < m.D; z += buildPiece {
			pc, err := m.win(x, z, min(m.W, x+buildPiece)-1, min(m.D, z+buildPiece)-1)
			if err != nil {
				return nil
			}
			topsOf(pc.V, func(a, y, b int32, name string) {
				if a < m.W && b < m.D {
					mine[[2]int32{a, b}] = topKey{name, y - m.Ground}
				}
			})
		}
	}
	there := bot.live.tops(ground)
	plain := topKey{"minecraft:" + w.under(ground), 0}
	at := func(l map[[2]int32]topKey) map[topKey][][2]int32 {
		o := map[topKey][][2]int32{}
		for p, k := range l {
			if k != plain {
				o[k] = append(o[k], p)
			}
		}
		return o
	}
	a, b := at(mine), at(there)
	type pair struct {
		k topKey
		n int
	}
	var ks []pair // the rarest blocks say most about where it is
	for k, l := range a {
		if n := len(l) * len(b[k]); n > 0 {
			ks = append(ks, pair{k, n})
		}
	}
	sort.Slice(ks, func(i, j int) bool { return ks[i].n < ks[j].n || ks[i].n == ks[j].n && ks[i].k.name < ks[j].k.name })
	votes, spent := map[[2]int32]int{}, 0
	for _, p := range ks {
		if spent += p.n; spent > 3000000 && spent > p.n {
			break
		}
		for _, q := range a[p.k] {
			for _, r := range b[p.k] {
				votes[[2]int32{r[0] - q[0], r[1] - q[1]}]++
			}
		}
	}
	var best [2]int32
	n := 0
	for p, v := range votes {
		if v > n || v == n && (p[0] < best[0] || p[0] == best[0] && p[1] < best[1]) {
			best, n = p, v
		}
	}
	good, bad, gone := 0, 0, 0
	for p, k := range mine {
		q, ok := there[[2]int32{p[0] + best[0], p[1] + best[1]}]
		switch {
		case !ok || k == plain:
		case q == k:
			good++
		case q == plain:
			gone++
		default:
			bad++
		}
	}
	b0 := it.box()
	if good < 60 || good < 2*bad || good*20 < gone || gone < 20 || !b0.hits(Box{best[0], best[1], best[0] + it.W - 1, best[1] + it.D - 1, 0}) {
		return nil // nothing like it, or nothing missing, or it's another one somewhere else
	}
	return &twin{it.ID, it.Name, best[0], best[1], gone}
}

// mend moves the build to where most of it already stands, and marks all that's still there to be left alone.
func (s *studio) mend(ctx context.Context, bot *Bot, w *World, rd *readied) error {
	s.mu.Lock()
	t := s.twin
	var it *Item
	if t != nil {
		it = w.item(t.ID)
	}
	if it == nil || it.Built != nil || !w.Flat {
		s.mu.Unlock()
		return errors.New("That's changed since MapDrop looked. Tap Build again.")
	}
	it.X, it.Z = t.X, t.Z
	if it.Fit > 0 {
		it.Fit = -1 // the land round it is as it should be
	}
	boxes, _ := s.changes(w)
	s.twin = nil
	s.save()
	s.mu.Unlock()
	n, err := s.ready(ctx, bot, w, boxes)
	if err != nil {
		return err
	}
	if len(n.blind) > 0 {
		return errors.New("MapDrop couldn't read that part of your world, so nothing has been changed.\nBring Brickie there, wait a few seconds, then try again.")
	}
	delete(n.sv.Layers, it.ID) // it was there all along, so there's nothing under it to put back
	n.hit = nil
	*rd = *n
	c := w.copyWorld()
	c.sv = rd.sv
	keep := newVolume()
	mk := keep.intern(State{Name: markName, Pass: passSkip})
	for _, b := range squares(it.box()) {
		b.Top = 0
		v, top, err := s.composeTo(c, b, 0)
		if err != nil {
			return err
		}
		wide := b.grow(1)
		if err := bot.live.glance(ctx, bot, wide, func(int, int) { s.phase("Finding what's missing") }); err != nil {
			return err
		}
		have, _ := bot.live.volume(wide)
		bare := w.bareColumns(have, wide)
		undo, _ := before(have, v, b, w.lowest(s, b), top, nil, nil)
		eachBlock(undo, func(x, y, z int32, _ uint16, _ bool) {
			if bare[[2]int32{x, z}] {
				return
			}
			for dx := int32(-1); dx <= 1; dx++ { // what hung on the missing part fell off with it
				for dz := int32(-1); dz <= 1; dz++ {
					if h := have.At(x, y, z); bare[[2]int32{x + dx, z + dz}] && (h == 0 || running(have.States[h])) && v.At(x, y, z) != 0 {
						return
					}
				}
			}
			keep.Set(x, y, z, mk)
		})
	}
	bot.live.forget()
	rd.sv.Keep = keep
	return nil
}

// bareColumns finds the columns that are nothing but the flat world's own ground. Water that has run over it doesn't count.
func (w *World) bareColumns(v *Volume, b Box) map[[2]int32]bool {
	kinds := make([]uint8, len(v.States))
	for i, st := range v.States {
		if kinds[i] = kindOf(st); i == 0 || kinds[i] == kPlant || running(st) {
			kinds[i] = kAir
		}
	}
	out := map[[2]int32]bool{}
	for x := b.X1; x <= b.X2; x++ {
		for z := b.Z1; z <= b.Z2; z++ {
			ok := true
			for y := max(-64, w.Ground-3); y <= w.Ground && ok; y++ {
				ok = kinds[v.At(x, y, z)] == kLand
			}
			if ok {
				out[[2]int32{x, z}] = true
			}
		}
	}
	for k, sec := range v.Sections {
		for i, id := range sec.B {
			if id != 0 && kinds[id] != kAir && k[1]<<4|int32(i>>8) > w.Ground {
				delete(out, [2]int32{k[0]<<4 | int32(i&15), k[2]<<4 | int32(i>>4&15)})
			}
		}
	}
	return out
}
