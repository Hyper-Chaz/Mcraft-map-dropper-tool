package main

import (
	"compress/gzip"
	"context"
	"encoding/gob"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

// The player's own blocks. Before anything new goes up, the builder reads what's standing there and keeps whatever the
// plan didn't already know about, so it can be put back when the build is moved or taken away.

// layer is what the world had where an item went, wherever that wasn't what the plan expected. digName marks a place that
// was empty. It lies just under its item.
type layer struct {
	Terrain bool
	Box     Box
	Low     int32 // in a natural world the land is kept whole, from here up
	Dense   bool
	V       *Volume
	Extras  []Extra // signs, beds and pots, in world coordinates
	serial  int64   // tells one from another, as they never change
}

var serials atomic.Int64

// saved is everything kept for one map. It's never changed once it's in use: a changed copy takes its place.
type saved struct {
	Layers map[int]*layer
	Marks  map[int]*Volume // blocks round each build that fitting it in has changed, which must be put back one day
	Hash   map[int]uint64  // the patch each build was last fitted in with
	Todo   *Volume         // which of those the build in progress has to set
	Keep   *Volume         // what the build in progress has to leave as it is
}

func (v *saved) layer(id int) *layer {
	if v == nil {
		return nil
	}
	return v.Layers[id]
}

func (v *saved) copy() *saved {
	c := &saved{Layers: map[int]*layer{}, Marks: map[int]*Volume{}, Hash: map[int]uint64{}}
	if v != nil {
		c.Todo, c.Keep = v.Todo, v.Keep
		maps.Copy(c.Layers, v.Layers)
		maps.Copy(c.Marks, v.Marks)
		maps.Copy(c.Hash, v.Hash)
	}
	return c
}

type packedLayer struct {
	Terrain, Dense bool
	Box            Box
	Low            int32
	V              packedVolume
	Extras         []Extra
}

type packedSaved struct {
	Layers map[int]packedLayer
	Marks  map[int]packedVolume
	Hash   map[int]uint64
	Todo   packedVolume
	Keep   packedVolume
}

func pack(v *Volume) (p packedVolume) {
	if v == nil {
		return
	}
	p.States = v.States
	for _, k := range sortedSections(v) {
		s := v.Sections[k]
		var w map[uint16]bool
		if len(s.Water) > 0 {
			w = map[uint16]bool{}
			for i := range s.Water {
				w[i] = true
			}
		}
		p.Keys, p.Blocks, p.Water = append(p.Keys, k), append(p.Blocks, s.B), append(p.Water, w)
	}
	return
}

func (p packedVolume) open() *Volume {
	v := newVolume()
	if len(p.States) == 0 {
		return v
	}
	v.States = p.States
	for i, s := range p.States {
		v.index[s.Name+s.Props] = uint16(i)
	}
	for i, k := range p.Keys {
		s := &Section{B: p.Blocks[i]}
		if len(p.Water[i]) > 0 {
			s.Water = map[uint16]struct{}{}
			for j := range p.Water[i] {
				s.Water[j] = struct{}{}
			}
		}
		v.Sections[k] = s
	}
	return v
}

func (s *studio) savedFile(id string) string { return filepath.Join(s.dir, "saved-"+id+".gz") }

// saved gives what's kept for a map, or nil.
func (s *studio) saved(w *World) *saved {
	if w.sv != nil || w.ID == "" || s.dir == "" {
		return w.sv
	}
	s.savedMu.Lock()
	defer s.savedMu.Unlock()
	if v, ok := s.savedAll[w.ID]; ok {
		return v
	}
	v := readSaved(s.savedFile(w.ID))
	if s.savedAll == nil {
		s.savedAll = map[string]*saved{}
	}
	s.savedAll[w.ID] = v
	return v
}

func readSaved(file string) (v *saved) {
	if f, err := os.Open(file); err == nil {
		defer f.Close()
		var p packedSaved
		if z, err := gzip.NewReader(f); err == nil && gob.NewDecoder(z).Decode(&p) == nil {
			v = &saved{Layers: map[int]*layer{}, Marks: map[int]*Volume{}, Hash: p.Hash, Todo: p.Todo.open()}
			if v.Hash == nil {
				v.Hash = map[int]uint64{}
			}
			for id, l := range p.Layers {
				v.Layers[id] = &layer{Terrain: l.Terrain, Dense: l.Dense, Box: l.Box, Low: l.Low, V: l.V.open(), Extras: l.Extras, serial: serials.Add(1)}
			}
			for id, m := range p.Marks {
				v.Marks[id] = m.open()
			}
			if len(p.Keep.States) > 0 {
				v.Keep = p.Keep.open()
			}
		}
	}
	return v
}

// store keeps a changed copy, or forgets everything about a map if v is nil.
func (s *studio) store(id string, v *saved) error {
	s.savedMu.Lock()
	defer s.savedMu.Unlock()
	if s.savedAll == nil {
		s.savedAll = map[string]*saved{}
	}
	s.savedAll[id] = v
	return writeSaved(s.savedFile(id), v)
}

func writeSaved(file string, v *saved) error {
	if v == nil || len(v.Layers)+len(v.Marks)+len(v.Hash) == 0 && v.Keep == nil {
		_ = os.Remove(file)
		return nil
	}
	p := packedSaved{Layers: map[int]packedLayer{}, Marks: map[int]packedVolume{}, Hash: v.Hash, Todo: pack(v.Todo), Keep: pack(v.Keep)}
	for id, l := range v.Layers {
		p.Layers[id] = packedLayer{l.Terrain, l.Dense, l.Box, l.Low, pack(l.V), l.Extras}
	}
	for id, m := range v.Marks {
		p.Marks[id] = pack(m)
	}
	f, err := os.Create(file + ".tmp")
	if err != nil {
		return err
	}
	z, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
	err = gob.NewEncoder(z).Encode(&p)
	if e := z.Close(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}

// stand is one step in putting a world together: first what was saved from under an item, then the item. Something that's
// been taken off the map has only the first, until its place has been put right.
type stand struct {
	id      int
	terrain bool
	l       *layer
	it      *Item
}

func (s *studio) stands(w *World) []stand {
	sv := s.saved(w)
	var l []stand
	for _, it := range w.layered() {
		l = append(l, stand{it.ID, it.Terrain, sv.layer(it.ID), it})
	}
	if sv == nil {
		return l
	}
	n := len(l)
	for id, k := range sv.Layers {
		if w.item(id) == nil {
			l = append(l, stand{id, k.Terrain, k, nil})
		}
	}
	if len(l) > n {
		sort.SliceStable(l, func(i, j int) bool {
			if l[i].terrain != l[j].terrain {
				return l[i].terrain
			}
			return l[i].id < l[j].id
		})
	}
	return l
}

// shifted lists the old places of terrain that's on its way somewhere else. What stood on it goes with it.
func (w *World) shifted(s *studio) (l []Box) {
	for _, it := range w.Items {
		if it.Terrain && it.Built != nil && !it.Built.same(s.snap(w, it)) {
			l = append(l, it.Built.Box)
		}
	}
	for _, it := range w.Left {
		if it.Terrain {
			l = append(l, it.Built.Box)
		}
	}
	return
}

// without drops whatever a layer holds inside some boxes. It gives nil if nothing's left.
func (l *layer) without(drop func(x, z int32) bool) *layer {
	c := *l
	c.V, c.Extras, c.serial = newVolume(), nil, serials.Add(1)
	n := 0
	eachBlock(l.V, func(x, y, z int32, id uint16, wet bool) {
		if drop(x, z) {
			return
		}
		n++
		c.V.Set(x, y, z, c.V.intern(l.V.States[id]))
		if wet {
			c.V.logWater(x, y, z)
		}
	})
	for _, e := range l.Extras {
		if !drop(e.X, e.Z) {
			c.Extras = append(c.Extras, e)
		}
	}
	if n == 0 {
		return nil
	}
	return &c
}

// eachBlock visits every block that's set in a volume.
func eachBlock(v *Volume, f func(x, y, z int32, id uint16, wet bool)) {
	if v == nil {
		return
	}
	for k, sec := range v.Sections {
		for i, id := range sec.B {
			if id != 0 {
				_, wet := sec.Water[uint16(i)]
				f(k[0]<<4|int32(i&15), k[1]<<4|int32(i>>8), k[2]<<4|int32(i>>4&15), id, wet)
			}
		}
	}
}

// bounds is the ground a set of blocks covers.
func bounds(v *Volume) Box {
	b := Box{1 << 30, 1 << 30, -1 << 30, -1 << 30, -65}
	eachBlock(v, func(x, y, z int32, _ uint16, _ bool) { b = b.join(Box{x, z, x, z, y}) })
	return b
}

const markName = "mapdrop:mark"

// mark adds every block a patch changes to a set.
func mark(to *Volume, from *Volume) {
	id := to.intern(State{Name: markName, Pass: passSkip})
	for k, sec := range from.Sections {
		var t *Section
		for i, b := range sec.B {
			if b != 0 {
				if t == nil {
					t = to.section(k[0], k[1], k[2])
				}
				t.B[i] = id
			}
		}
	}
}

// place finds a block in the game's own list, so the same block spelled two ways still counts as the same.
func (b *stateBook) idx(st State) int32 {
	if st.Name == "minecraft:air" || st.Name == digName {
		return -1
	}
	if i, ok := b.number(st, false); ok {
		return int32(i)
	}
	return -2
}

var errNoLand = errors.New("the land can't be read here")

// errBig is errNoLand for land that could be read, but not all at once.
var errBig = fmt.Errorf("%w, as it's too big", errNoLand)

// gatherMax is the most land one box can hold, in chunks: a little over 1024 by 1024 blocks.
var gatherMax = 5000

// gather reads the land in a box afresh, whatever is known about it already.
func (l *live) gather(ctx context.Context, bot *Bot, b Box, say func(done, of int)) error {
	return l.look(ctx, bot, b, true, say)
}

// glance makes sure the land in a box is known. What the job in hand has read already, and what the console has kept the
// builder up to date about, isn't read again.
func (l *live) glance(ctx context.Context, bot *Bot, b Box, say func(done, of int)) error {
	return l.look(ctx, bot, b, false, say)
}

// look reads land, moving the builder over what's out of his sight. It works during a build and with live data off.
func (l *live) look(ctx context.Context, bot *Bot, b Box, afresh bool, say func(done, of int)) error {
	if l == nil {
		return errNoLand
	}
	cx1, cz1, cx2, cz2 := b.X1>>4, b.Z1>>4, b.X2>>4, b.Z2>>4
	of := int(cx2-cx1+1) * int(cz2-cz1+1)
	need := map[[2]int32]bool{}
	l.mu.Lock()
	if len(l.want) == 0 || l.dim != 0 {
		l.mu.Unlock()
		return errNoLand
	}
	if of > gatherMax {
		l.mu.Unlock()
		return errBig
	}
	for cx := cx1; cx <= cx2; cx++ {
		for cz := cz1; cz <= cz2; cz++ {
			c := [2]int32{cx, cz}
			if col := l.cols[c]; !afresh && col != nil && (l.run[c] && col.got || l.whole(c) && l.sees(c)) {
				if l.held > 0 {
					l.run[c] = true
				}
				continue
			}
			need[c] = true
			if col := l.cols[c]; col != nil {
				col.have = 0
			} else {
				l.cols[c] = &liveCol{}
			}
			delete(l.asked, c)
			delete(l.tries, c)
			delete(l.run, c)
		}
	}
	l.sought += len(need)
	if len(need) == 0 {
		l.mu.Unlock()
		return nil
	}
	step := int32(10) // how much to read from one spot, which has to fit in the circle he can see
	if l.view.r > 0 {
		step = max(8, min(18, l.view.r*7/5-1))
	}
	l.focus = need
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.focus = nil
		l.mu.Unlock()
	}()
	push, went := false, false // whether to go there even if it's in sight, and whether he did
	for {
		// The nearest square with something still to read.
		me := chunkOf(l.where())
		var to [2]int32
		best, all := int32(math.MaxInt32), true
		l.mu.Lock()
		for c := range need {
			k := [2]int32{(c[0] - cx1) / step, (c[1] - cz1) / step}
			d := sq(cx1+k[0]*step+step/2-me[0]) + sq(cz1+k[1]*step+step/2-me[1])
			if d < best || d == best && (k[0] < to[0] || k[0] == to[0] && k[1] < to[1]) {
				best, to = d, k
			}
		}
		left := len(need)
		if left == 0 {
			l.mu.Unlock()
			return nil
		}
		at := [4]int32{math.MaxInt32, math.MaxInt32, math.MinInt32, math.MinInt32}
		for c := range need {
			if (c[0]-cx1)/step == to[0] && (c[1]-cz1)/step == to[1] {
				at = [4]int32{min(at[0], c[0]), min(at[1], c[1]), max(at[2], c[0]), max(at[3], c[1])}
				all = all && l.sees(c)
			}
		}
		l.first = at
		l.mu.Unlock()
		say(of-left, of)
		if went = push || !all; went { // what's in sight can be read from here
			if _, err := bot.Do(ctx, fmt.Sprintf("/tp @s %d 200 %d", (at[0]+at[2]+1)*8, (at[1]+at[3]+1)*8), 5*time.Second); err != nil && !errors.Is(err, errNoReply) {
				return err
			}
		}
		push = false
		for since := time.Now(); ; {
			n, here := 0, false
			l.mu.Lock()
			for c := range need {
				if l.whole(c) {
					if delete(need, c); l.held > 0 {
						l.run[c] = true
					}
					n++
				} else if c[0] >= at[0] && c[1] >= at[1] && c[0] <= at[2] && c[1] <= at[3] {
					here = true
				}
			}
			left = len(need)
			l.mu.Unlock()
			if !here {
				break
			}
			if n > 0 {
				since = time.Now()
				say(of-left, of)
			}
			if wait := time.Since(since); wait > 8*time.Second || step > 4 && wait > 5*time.Second || !went && wait > 2*time.Second {
				if went && step <= 4 {
					return errNoLand
				}
				if went { // it may be farther than this console shows, so go closer
					step = max(4, step/2)
				}
				push = true
				break
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(20 * time.Millisecond):
			}
			if bot.Err() != nil {
				return bot.Err()
			}
		}
	}
}

// volume copies the land in a box out, in world coordinates, along with its signs, beds and pots.
func (l *live) volume(b Box) (*Volume, []Extra) { return l.volumeOf(b, nil) }

// volumeOf is volume for only some of the chunks in a box.
func (l *live) volumeOf(b Box, some map[[2]int32]bool) (*Volume, []Extra) {
	v := newVolume()
	known := map[uint32]uint16{}
	l.mu.Lock()
	for cx := b.X1 >> 4; cx <= b.X2>>4; cx++ {
		for cz := b.Z1 >> 4; cz <= b.Z2>>4; cz++ {
			if col := l.cols[[2]int32{cx, cz}]; col != nil && (some == nil || some[[2]int32{cx, cz}]) {
				l.fill(v, [2]int32{cx, cz}, col, 0, 0, known)
			}
		}
	}
	l.mu.Unlock()
	o := newVolume()
	o.States, o.index = v.States, v.index
	for k, s := range v.Sections {
		o.Sections[[3]int32{k[0], k[1] + liveLow, k[2]}] = s
	}
	ox, oz := b.X1&^15, b.Z1&^15
	m := l.model(ox, oz, b.X2-ox+16, b.Z2-oz+16)
	var ex []Extra
	for _, e := range m.ext(0, 0, m.W-1, m.D-1) {
		if e.X, e.Y, e.Z = e.X+ox, e.Y-64, e.Z+oz; b.has(e.X, e.Z) && (some == nil || some[[2]int32{e.X >> 4, e.Z >> 4}]) {
			ex = append(ex, e)
		}
	}
	return o, ex
}

// some says whether any of a box is known.
func (l *live) some(b Box) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for c, col := range l.cols {
		if col.got && c[0] >= b.X1>>4 && c[0] <= b.X2>>4 && c[1] >= b.Z1>>4 && c[1] <= b.Z2>>4 {
			return true
		}
	}
	return false
}

// forget lets go of what gather read, for when the player has live data off.
func (l *live) forget() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.off && l.held == 0 { // a job lets go of it all when it's done
		l.cols, l.shown = map[[2]int32]*liveCol{}, map[[2]int32]uint32{}
	}
}

// readied is what was found out before a build.
type readied struct {
	sv     *saved
	rings  []Box
	hit    []string          // builds that will land on something the player made
	full   []string          // and those where there are containers
	chests int               // how many, as their contents can't be kept
	blind  []*Item           // builds whose ground couldn't be read
	read   map[int]bool      // builds whose ground was looked at, and whether that worked
	keep   *Volume           // what isn't MapDrop's, where the build would clear
	boxed  map[[2]int32]bool // columns of chunks with chests in, which may be emptied before the next try
}

// ready reads the ground under everything that's about to go up, saves what the plan doesn't know about, and works out
// which blocks round the builds have to change. Nothing in the world is touched and nothing is stored yet.
func (s *studio) ready(ctx context.Context, bot *Bot, w *World, cores []Box) (*readied, error) {
	r := &readied{read: map[int]bool{}, boxed: map[[2]int32]bool{}}
	sv := s.saved(w).copy()
	sv.Todo, sv.Keep = nil, nil
	r.sv = sv
	c := w.copyWorld() // the plan, with what's being saved now
	c.sv = sv
	changed := func(it *Item) bool {
		return it.Built == nil || it.Partial || len(it.Stale) > 0 || !it.Built.same(s.snap(w, it))
	}
	// What stood on terrain that's moving goes with it.
	if gone := w.shifted(s); len(gone) > 0 {
		s.strip(sv, gone)
	}
	// Ground where the world isn't what the plan says, because something there is half built or on its way out.
	var messy []Box
	messy = append(messy, w.Gone...)
	mess := map[[2]int32]bool{}
	stir := func(id int) {
		eachBlock(sv.Marks[id], func(x, _, z int32, _ uint16, _ bool) { mess[[2]int32{x, z}] = true })
	}
	settled := w.copyWorld()
	settled.sv, settled.Items = sv, nil
	for _, it := range w.Items {
		messy = append(messy, it.Stale...)
		if it.Built != nil && changed(it) {
			messy = append(messy, it.Built.Box)
			stir(it.ID)
		}
		if !changed(it) {
			settled.Items = append(settled.Items, it)
		}
	}
	for id := range sv.Marks {
		if w.item(id) == nil {
			stir(id)
		}
	}
	var known []Box
	for _, it := range w.Items {
		if it.Built != nil {
			known = append(known, it.Built.Box)
		}
		known = append(known, it.Stale...)
	}
	known = append(known, w.Gone...)
	in := func(l []Box, x, z int32) bool {
		return slices.ContainsFunc(l, func(b Box) bool { return b.has(x, z) })
	}
	book := theBook()
	took := map[[2]int32]bool{}
	type find struct {
		x, y, z int32
		st      State
	}
	var finds []find // blocks the plan didn't expect
	for _, it := range w.layered() {
		if it.Built != nil && it.Built.same(s.snap(w, it)) && !(it.Partial && sv.Layers[it.ID] == nil && it.fits()) {
			continue
		}
		room := it.room()
		err := bot.live.glance(ctx, bot, room, func(done, of int) {
			if of > 100 {
				s.phase("Reading the ground, so it can be put back, %d%%", done*100/of)
			} else {
				s.phase("Reading the ground, so it can be put back")
			}
		})
		if err != nil {
			if !errors.Is(err, errNoLand) {
				return nil, err
			}
			if r.read[it.ID] = false; !errors.Is(err, errBig) { // big land is read and copied a section at a time, as it's built
				r.blind = append(r.blind, it)
			} else if it.Built == nil { // though chests near by can be seen, and what's in them can't be copied
				n := 0
				for _, p := range yards(it.box()) {
					if bot.live.some(p) {
						have, _ := bot.live.volume(p)
						n += containers(have, p, r.boxed)
					}
				}
				if n > 0 {
					r.chests, r.full = r.chests+n, append(r.full, it.Name)
				}
			}
			continue
		}
		s.phase("Working out what changes")
		parts := yards(room) // a piece at a time, as big land takes a lot of memory
		y0 := s.level(c, it)
		low := max(-64, min(w.base(room), y0-3))
		if !w.Flat {
			low = y0 - it.Base
			for _, p := range parts {
				have, _ := bot.live.volume(p)
				low = min(low, lowland(have, p))
			}
			low = max(-64, low-3)
		} else if w.Ground-3 < low {
			low = max(-64, w.Ground-3)
		}
		e := *settled
		if w.Flat {
			d := low + 1
			if e.Dug != nil {
				d = min(d, *e.Dug)
			}
			e.Dug = &d
		}
		l := &layer{Terrain: it.Terrain, Box: room, Low: low, Dense: !w.Flat, V: newVolume(), serial: serials.Add(1)}
		if o := sv.Layers[it.ID]; o != nil { // it's moving, and what was under its old place is still needed
			l.V, l.Extras, l.Box = clone(o.V), slices.Clone(o.Extras), room.join(o.Box)
			l.Low = min(low, o.Low)
		}
		dig := l.V.intern(State{Name: digName, Pass: passSkip})
		n, chests := 0, 0
		for _, part := range parts {
			have, extras := bot.live.volume(part)
			chests += containers(have, it.box(), r.boxed)
			want, _, err := s.composeTo(&e, part, 0)
			if err != nil {
				return nil, err
			}
			a, b := make([]int32, len(want.States)), make([]int32, len(have.States))
			for i, st := range want.States {
				a[i] = book.idx(st)
			}
			for i, st := range have.States {
				b[i] = book.idx(st)
			}
			ids := make([]uint16, len(have.States))
			skip := make([]int8, 256)
			same := func(h, k uint16) bool {
				if a[h] == b[k] && a[h] != -2 {
					return true
				}
				hn, kn := want.States[h], have.States[k]
				if kn.Name == "minecraft:unknown" { // a block newer than this app, which couldn't be put back anyway
					return true
				}
				if kn.Pass == passSkip || kn.Pass == passLiquid && !strings.Contains(kn.Props, `"liquid_depth"=0`) && strings.Contains(kn.Name, "water") { // running water comes back from its source
					return h == 0 || hn.Pass == passLiquid
				}
				return (a[h] == -2 || b[k] == -2) && hn.Name == kn.Name
			}
			for cx := part.X1 >> 4; cx <= part.X2>>4; cx++ {
				for cz := part.Z1 >> 4; cz <= part.Z2>>4; cz++ {
					for i := range skip { // which columns of this chunk to leave out
						x, z := cx<<4|int32(i&15), cz<<4|int32(i>>4)
						skip[i] = 0
						if !room.has(x, z) || took[[2]int32{x, z}] {
							skip[i] = 1
						} else if mess[[2]int32{x, z}] || in(messy, x, z) {
							skip[i] = 1
							if l.Dense && !slices.ContainsFunc(s.stands(&e), func(o stand) bool { return o.l != nil && o.l.Dense && o.l.Box.has(x, z) }) {
								l.Dense = false
							}
						}
					}
					for sy := low >> 4; sy < liveHigh+liveLow; sy++ {
						k := [3]int32{cx, sy, cz}
						p, q := want.Sections[k], have.Sections[k]
						if p == nil && q == nil {
							continue
						}
						if p == nil {
							p = &Section{}
						}
						if q == nil {
							q = &Section{}
						}
						for i := range p.B {
							if skip[i&255] != 0 || sy<<4|int32(i>>8) < low {
								continue
							}
							_, w1 := p.Water[uint16(i)]
							_, w2 := q.Water[uint16(i)]
							if same(p.B[i], q.B[i]) && (w1 == w2 || q.B[i] == 0) {
								continue
							}
							t := l.V.section(cx, sy, cz)
							id := q.B[i]
							n++
							if st := have.States[id]; id == 0 || st.Pass == passSkip {
								t.B[i] = dig
								delete(t.Water, uint16(i))
								continue
							}
							if ids[id] == 0 {
								ids[id] = l.V.intern(have.States[id])
							}
							if want.States[p.B[i]].Name != have.States[id].Name {
								finds = append(finds, find{cx<<4 | int32(i&15), sy<<4 | int32(i>>8), cz<<4 | int32(i>>4&15), have.States[id]})
							}
							t.B[i] = ids[id]
							if w2 {
								if t.Water == nil {
									t.Water = map[uint16]struct{}{}
								}
								t.Water[uint16(i)] = struct{}{}
							} else {
								delete(t.Water, uint16(i))
							}
						}
					}
					for i, v := range skip {
						if x, z := cx<<4|int32(i&15), cz<<4|int32(i>>4); v == 0 {
							took[[2]int32{x, z}] = true
						}
					}
				}
			}
			for _, x := range extras {
				if id := l.V.At(x.X, x.Y, x.Z); id != 0 && l.V.States[id].Name != digName && x.Kind != "other" && x.Kind != "items" {
					l.Extras = append(l.Extras, x)
				}
			}
		}
		if it.Built == nil && chests > 0 {
			r.chests, r.full = r.chests+chests, append(r.full, it.Name)
		}
		if n > 0 || l.Dense || sv.Layers[it.ID] != nil {
			sv.Layers[it.ID] = l
		}
		r.read[it.ID] = true
	}
	bot.live.forget()

	// Would anything land on what the player made?
	for _, it := range w.layered() {
		if !r.read[it.ID] {
			continue
		}
		hit, b, y0 := false, it.box(), s.level(c, it)
		for _, f := range finds {
			if !b.has(f.x, f.z) {
				continue
			}
			own := kindOf(f.st) == kMade && (w.Flat || !strings.HasSuffix(f.st.Name, "cobblestone"))
			switch {
			case w.Flat && it.Built == nil && !in(known, f.x, f.z): // open ground should be bare
				hit = hit || f.y > w.Ground && !(w.Kind == "grass" && f.y == w.Ground+1 && f.st.Name == "minecraft:snow_layer")
			case w.Flat:
				hit = hit || own && f.y > w.Ground
			default:
				hit = hit || own && f.y >= y0-it.Base
			}
		}
		if hit {
			r.hit = append(r.hit, it.Name)
		}
	}

	// Which builds' slopes change, and which blocks that comes to.
	near := slices.Clone(cores)
	for _, it := range c.Items {
		if changed(it) {
			near = append(near, it.room())
		}
	}
	for id, m := range sv.Marks { // the old slopes of what's moving or going
		if it := c.item(id); it == nil || changed(it) {
			near = append(near, bounds(m))
		}
	}
	todo, inCore := newVolume(), func(x, z int32) bool { return in(cores, x, z) }
	ring := func(v *Volume) {
		m, b := newVolume(), Box{1 << 30, 1 << 30, -1 << 30, -1 << 30, -65}
		id := m.intern(State{Name: markName, Pass: passSkip})
		eachBlock(v, func(x, y, z int32, _ uint16, _ bool) {
			if !inCore(x, z) {
				m.Set(x, y, z, id)
				b = b.join(Box{x, z, x, z, y})
			}
		})
		if len(m.Sections) > 0 {
			mark(todo, m)
			r.rings = append(r.rings, b)
		}
	}
	for _, it := range c.layered() {
		if !it.fits() || !changed(it) && !slices.ContainsFunc(near, func(b Box) bool { return b.hits(it.room()) }) {
			continue
		}
		p, err := s.patch(c, it)
		if err != nil {
			return nil, err
		}
		if !changed(it) && sv.Hash[it.ID] == p.hash {
			continue
		}
		near = append(near, it.room())
		all := newVolume()
		if o := sv.Marks[it.ID]; o != nil {
			mark(all, o)
		}
		mark(all, p.v)
		if len(all.Sections) > 0 {
			sv.Marks[it.ID] = all
			ring(all)
		}
		sv.Hash[it.ID] = p.hash
	}
	for id, m := range sv.Marks {
		if it := w.item(id); it == nil || !it.fits() {
			ring(m)
		}
	}
	for joined := true; joined; { // slopes that meet are done together
		joined = false
		for i := 0; i < len(r.rings) && !joined; i++ {
			for j := i + 1; j < len(r.rings); j++ {
				if r.rings[i].hits(r.rings[j]) {
					r.rings[i] = r.rings[i].join(r.rings[j])
					r.rings = slices.Delete(r.rings, j, j+1)
					joined = true
					break
				}
			}
		}
	}
	sv.Todo = todo
	return r, nil
}

// yards cuts a box along chunk edges into pieces of at most 384 blocks a side.
func yards(b Box) (out []Box) {
	const side = 384
	for x := b.X1; x <= b.X2; x = x&^15 + side {
		for z := b.Z1; z <= b.Z2; z = z&^15 + side {
			out = append(out, Box{x, z, min(b.X2, x&^15+side-1), min(b.Z2, z&^15+side-1), b.Top})
		}
	}
	return
}

// containers counts chests and the like in a box, and notes which columns of chunks they're in.
func containers(v *Volume, b Box, in map[[2]int32]bool) (n int) {
	is := make([]bool, len(v.States))
	for i, st := range v.States {
		is[i] = i > 0 && isContainer(bare(st))
	}
	if !slices.Contains(is, true) {
		return
	}
	eachBlock(v, func(x, _, z int32, id uint16, _ bool) {
		if is[id] && b.has(x, z) {
			n++
			in[[2]int32{x >> 4, z >> 4}] = true
		}
	})
	return
}

func clone(v *Volume) *Volume {
	c := newVolume()
	c.States = slices.Clone(v.States)
	c.index = maps.Clone(v.index)
	for k, s := range v.Sections {
		c.Sections[k] = &Section{B: s.B, Water: maps.Clone(s.Water)}
	}
	return c
}

// strip takes what was saved from on top of some terrain out again, once that terrain has gone.
func (s *studio) strip(sv *saved, gone []Box) {
	for id, l := range sv.Layers {
		if l.Terrain {
			continue
		}
		if n := l.without(func(x, z int32) bool {
			return slices.ContainsFunc(gone, func(b Box) bool { return b.has(x, z) })
		}); n != nil {
			sv.Layers[id] = n
		} else {
			delete(sv.Layers, id)
		}
	}
}

// lowland is the lowest the ground gets in a box.
func lowland(v *Volume, b Box) int32 {
	k := make([]uint8, len(v.States))
	for i, st := range v.States {
		k[i] = kindOf(st)
	}
	low := int32(math.MaxInt32)
	for x := b.X1; x <= b.X2; x += 2 {
		for z := b.Z1; z <= b.Z2; z += 2 {
			for y := int32(319); y >= -64; y-- {
				if y&15 == 15 && v.Sections[[3]int32{x >> 4, y >> 4, z >> 4}] == nil {
					y -= 15
					continue
				}
				if k[v.At(x, y, z)] == kLand {
					low = min(low, y)
					break
				}
			}
		}
	}
	if low == math.MaxInt32 {
		return 319
	}
	return low
}

// tidySaved lets go of what's no longer needed once a build is finished: only what's under something still standing is
// kept, and it's handed to whatever that is.
func (s *studio) tidySaved(w *World) {
	old := s.saved(w)
	if old == nil {
		return
	}
	sv := old.copy()
	sv.Todo, sv.Keep = nil, nil
	order := s.stands(w)
	for i, st := range order {
		if st.l == nil {
			continue
		}
		var room Box
		if st.it != nil {
			room = st.it.room()
			if st.l.Box == room {
				continue
			}
		}
		next := func(x, z int32) int {
			for _, o := range order[i+1:] {
				if o.it != nil && o.it.room().has(x, z) {
					return o.id
				}
			}
			return 0
		}
		give := map[int]*layer{}
		eachBlock(st.l.V, func(x, y, z int32, id uint16, wet bool) {
			if st.it != nil && room.has(x, z) {
				return
			}
			n := next(x, z)
			if n == 0 {
				return
			}
			if give[n] == nil {
				give[n] = &layer{V: newVolume()}
			}
			v := give[n].V
			v.Set(x, y, z, v.intern(st.l.V.States[id]))
			if wet {
				v.logWater(x, y, z)
			}
		})
		for n, g := range give {
			it := w.item(n)
			to := &layer{Terrain: it.Terrain, Box: it.room(), Low: st.l.Low, Dense: st.l.Dense, V: g.V, serial: serials.Add(1)}
			if o := sv.Layers[n]; o != nil { // what was saved later lies on top
				overlay2(o.V, to.V)
				to.Low, to.Extras = min(to.Low, o.Low), slices.Clone(o.Extras)
			}
			for _, e := range st.l.Extras {
				if next(e.X, e.Z) == n && !(st.it != nil && room.has(e.X, e.Z)) {
					to.Extras = append(to.Extras, e)
				}
			}
			sv.Layers[n] = to
			for j := range order {
				if order[j].id == n {
					order[j].l = to
				}
			}
		}
		delete(sv.Layers, st.id)
		if st.it != nil {
			if l := st.l.without(func(x, z int32) bool { return !room.has(x, z) }); l != nil {
				l.Box = room
				sv.Layers[st.id] = l
			}
		}
	}
	c := *w
	c.sv = sv
	for id := range sv.Marks {
		if it := w.item(id); it == nil || !it.fits() {
			delete(sv.Marks, id)
			delete(sv.Hash, id)
		}
	}
	for _, it := range w.Items {
		if !it.fits() || sv.Marks[it.ID] == nil {
			continue
		}
		p, err := s.patch(&c, it)
		if err != nil {
			continue
		}
		delete(sv.Marks, it.ID)
		if sv.Hash[it.ID] = p.hash; p.n > 0 {
			m := newVolume()
			mark(m, p.v)
			sv.Marks[it.ID] = m
		}
	}
	_ = s.store(w.ID, sv)
}

// overlay2 copies every block of one volume over another as it is, marks of emptiness included.
func overlay2(from, to *Volume) {
	eachBlock(from, func(x, y, z int32, id uint16, wet bool) {
		to.Set(x, y, z, to.intern(from.States[id]))
		if wet {
			to.logWater(x, y, z)
		} else if t := to.Sections[[3]int32{x >> 4, y >> 4, z >> 4}]; len(t.Water) > 0 {
			delete(t.Water, uint16((y&15)<<8|(z&15)<<4|(x&15)))
		}
	})
}

// planRing turns the blocks round a build that have to change into steps. Everything else there is left alone, so what the
// player put nearby isn't touched.
func (s *studio) planRing(w *World, b Box) (*Plan, *Volume, error) {
	sv := s.saved(w)
	if sv == nil || sv.Todo == nil {
		return &Plan{}, newVolume(), nil
	}
	low := int32(320)
	eachBlock(sv.Todo, func(x, y, z int32, _ uint16, _ bool) {
		if b.has(x, z) {
			low = min(low, y)
		}
	})
	c := *w
	if d := low; w.Flat {
		if w.Dug != nil {
			d = min(d, *w.Dug)
		}
		c.Dug = &d
	}
	v, _, err := s.composeTo(&c, b, 0)
	if err != nil {
		return nil, nil, err
	}
	only := newVolume()
	only.Name, only.Format, only.States, only.index = v.Name, v.Format, v.States, v.index
	type reg = [2]int32
	fd := func(a int32) int32 { return int32(math.Floor(float64(a) / regionSize)) }
	type hole struct{ x, y, z int32 }
	holes := map[reg][]hole{}
	n, hi := 0, int32(-65)
	eachBlock(sv.Todo, func(x, y, z int32, _ uint16, _ bool) {
		if !b.has(x, z) {
			return
		}
		hi = max(hi, y)
		id := v.At(x, y, z)
		if id == 0 {
			k := reg{fd(x), fd(z)}
			holes[k] = append(holes[k], hole{x, y, z})
			return
		}
		if v.States[id].Pass == passSkip {
			return
		}
		n++
		only.Set(x, y, z, id)
		if t := v.Sections[[3]int32{x >> 4, y >> 4, z >> 4}]; len(t.Water) > 0 {
			if _, wet := t.Water[uint16((y&15)<<8|(z&15)<<4|(x&15))]; wet {
				only.logWater(x, y, z)
			}
		}
	})
	p := &Plan{Lo: [3]int32{b.X1, low, b.Z1}, Hi: [3]int32{b.X2, hi, b.Z2}, States: v.States}
	if n > 0 {
		if p, err = makePlan(only, Options{}, func(string) {}); err != nil {
			return nil, nil, err
		}
	}
	clears := map[reg][]Op{}
	var order []reg
	for k := range holes {
		order = append(order, k)
	}
	slices.SortFunc(order, func(a, b reg) int {
		if a[0] != b[0] {
			return int(a[0] - b[0])
		}
		return int(a[1] - b[1])
	})
	h := hi - low + 1
	for _, k := range order {
		work := make([]uint16, regionSize*regionSize*h)
		for _, q := range holes[k] {
			work[(q.y-low)*regionSize*regionSize+(q.z-k[1]*regionSize)*regionSize+q.x-k[0]*regionSize] = 1
		}
		ops := mesh(work, h, k, low, nil)
		for i := range ops {
			ops[i].State = 0
		}
		slices.Reverse(ops) // from the top down, so nothing drops into what's just been emptied
		clears[k] = ops
	}
	p.addClears(clears, order)
	return p, v, nil
}

// addClears puts the emptying of each region before its blocks.
func (p *Plan) addClears(clears map[[2]int32][]Op, order [][2]int32) {
	for i := range p.Steps {
		st := &p.Steps[i]
		k := [2]int32{st.RX, st.RZ}
		if ops := clears[k]; st.Pass == passSolid && ops != nil {
			st.Ops = append(append([]Op{}, ops...), st.Ops...)
			p.Total += len(ops)
			delete(clears, k)
		}
	}
	var first []Step
	for _, k := range order {
		if ops := clears[k]; ops != nil {
			first = append(first, Step{RX: k[0], RZ: k[1], Pass: passSolid, Ops: ops})
			p.Total += len(ops)
		}
	}
	p.Steps = append(first, p.Steps...)
}

// wholeLand is how far down the land in a box was saved whole, in a natural world. ok is false if some of it wasn't.
func (s *studio) wholeLand(w *World, b Box) (low int32, ok bool) {
	low = -64
	l := s.stands(w)
	for x := b.X1; x <= b.X2; x++ {
		for z := b.Z1; z <= b.Z2; z++ {
			y := int32(math.MaxInt32)
			for _, st := range l {
				if st.l != nil && st.l.Dense && st.l.Box.has(x, z) {
					y = min(y, st.l.Low)
				}
			}
			if y == math.MaxInt32 {
				return 0, false
			}
			low = max(low, y)
		}
	}
	return low, true
}

// digLow is the lowest layer that putting a box right has to touch, in a natural world whose land was saved.
func (s *studio) digLow(w *World, b Box) (int32, bool) {
	low, ok := s.wholeLand(w, b)
	if !ok {
		return 0, false
	}
	y := int32(319)
	if w.Dug != nil {
		y = *w.Dug
	}
	for _, it := range w.Items {
		if it.box().hits(b) {
			y = min(y, s.level(w, it)-it.Base)
		}
	}
	for _, m := range s.saved(w).Marks {
		eachBlock(m, func(x, h, z int32, _ uint16, _ bool) {
			if b.has(x, z) {
				y = min(y, h)
			}
		})
	}
	return max(low, y), true
}
