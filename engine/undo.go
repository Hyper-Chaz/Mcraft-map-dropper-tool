package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// Looking before clearing, and taking a build back. A plan only knows what MapDrop put in the world. Anything else that's
// come to stand there since, by hand or from another plan, has to be noticed, kept and asked about before it's cleared.

// past is how a plan stood before a build, so that undoing the build puts the plan right too.
type past struct {
	Items  []*Item `json:"items"`
	Ground int32   `json:"ground"`
	Kind   string  `json:"kind,omitempty"`
}

func (s *studio) pastFile(set string) string { return filepath.Join(s.dir, "past-"+set+".json") }
func (s *studio) pastLand(set string) string { return filepath.Join(s.dir, "past-"+set+".gz") }

// stood lists everything MapDrop has put in the world, where it really is, whatever the plan now wants. What's been
// taken off the map is still there until the next build.
func (s *studio) stood(w *World) []*Item {
	e := w.copyWorld()
	e.Items = nil
	for _, it := range slices.Concat(w.Items, w.Left) {
		if it.Built == nil {
			continue
		}
		c := *it
		b := it.Built
		c.Src, c.X, c.Z, c.Rot, c.At = b.Src, b.X, b.Z, b.Rot, b.At
		if err := s.measure(&c); err != nil {
			c = *it
		}
		if c.fits() != b.Fit {
			c.Fit = map[bool]int{true: 1, false: -1}[b.Fit]
		}
		if !c.Partial {
			c.Stale = nil
		}
		e.Items = append(e.Items, &c)
	}
	sort.SliceStable(e.Items, func(i, j int) bool { return e.Items[i].ID < e.Items[j].ID })
	for _, it := range e.layered() { // the land first, as the rest stands on it
		it.Lift += it.Built.Y - s.level(e, it)
	}
	return e.Items
}

// old lists places waiting to be cleared that nothing says what stood on. Only plans from before 0.13 have them.
func (w *World) old() (l []Box) {
	for _, b := range w.Gone {
		if !slices.ContainsFunc(w.Left, func(it *Item) bool { return it.Built.Box == b || slices.Contains(it.Stale, b) }) {
			l = append(l, b)
		}
	}
	return
}

// takeOff takes an item off the map. It stays in the world until the next build.
func (s *studio) takeOff(w *World, id int) {
	for i, it := range w.Items {
		if it.ID != id {
			continue
		}
		if it.Built != nil {
			w.Gone = append(w.Gone, it.Built.Box)
			w.Left = append(w.Left, it)
			w.dug(it)
		}
		w.Gone = append(w.Gone, it.Stale...)
		w.Items = append(w.Items[:i:i], w.Items[i+1:]...)
		return
	}
}

// keepIt drops a change that hasn't been made yet: what was moved or taken off goes back on the map as it stands in the
// world. With no id, it's the nth place in old.
func (s *studio) keepIt(w *World, id, n int) {
	if id == 0 {
		if l := w.old(); n >= 0 && n < len(l) {
			if i := slices.Index(w.Gone, l[n]); i >= 0 {
				w.Gone = slices.Delete(w.Gone, i, i+1)
			}
		}
	} else if l := s.stood(w); true {
		for _, it := range l {
			if it.ID != id {
				continue
			}
			if i := slices.IndexFunc(w.Left, func(o *Item) bool { return o.ID == id }); i >= 0 {
				for _, b := range append([]Box{it.Built.Box}, w.Left[i].Stale...) {
					if j := slices.Index(w.Gone, b); j >= 0 {
						w.Gone = slices.Delete(w.Gone, j, j+1)
					}
				}
				w.Left = slices.Delete(w.Left, i, i+1)
				w.Items = append(w.Items, it)
				sort.SliceStable(w.Items, func(i, j int) bool { return w.Items[i].ID < w.Items[j].ID })
			} else if o := w.item(id); o != nil {
				*o = *it
				o.Partial, o.Stale = false, nil // half built is as it's to be, then
			}
		}
	}
	if len(w.Gone) == 0 && len(w.Left) == 0 {
		w.Dug = nil
	}
}

// wary is what stands where the next build would clear, that isn't MapDrop's own.
type wary struct {
	N      int      `json:"n"` // blocks
	Chests int      `json:"chests"`
	Names  []string `json:"names"`           // what's being moved or taken out there
	Boxes  []Box    `json:"boxes"`           // where
	Old    bool     `json:"old,omitempty"`   // nothing says what MapDrop had there
	Blind  bool     `json:"blind,omitempty"` // it couldn't be read, so no copy can be kept either
}

const (
	fewMade    = 20  // this many blocks of somebody else's are worth asking about
	manyBlocks = 600 // or this many of any kind
)

func squares(b Box) (l []Box) {
	for x := b.X1; x <= b.X2; x += buildPiece {
		for z := b.Z1; z <= b.Z2; z += buildPiece {
			l = append(l, Box{x, z, min(b.X2, x+buildPiece-1), min(b.Z2, z+buildPiece-1), b.Top})
		}
	}
	return
}

// running says whether a block comes and goes by itself.
func running(st State) bool {
	return st.Pass == passSkip || st.Pass == passLiquid && !strings.Contains(st.Props, `"liquid_depth"=0`)
}

// check reads every place the next build would clear, and finds what isn't MapDrop's. Those blocks go in keep, so that
// they can be left alone. Nothing in the world is touched.
func (s *studio) check(ctx context.Context, bot *Bot, w *World, rd *readied) (*wary, error) {
	type spot struct {
		b    Box
		name string
		old  bool
	}
	var spots []spot
	for _, it := range w.Left {
		for _, b := range append([]Box{it.Built.Box}, it.Stale...) {
			spots = append(spots, spot{b, it.Name, false})
		}
	}
	for _, b := range w.old() {
		spots = append(spots, spot{b, "", true})
	}
	for _, it := range w.Items {
		if it.Built == nil || it.Built.same(s.snap(w, it)) && len(it.Stale) == 0 {
			continue
		}
		for _, b := range append([]Box{it.Built.Box}, it.Stale...) {
			spots = append(spots, spot{b, it.Name, false})
		}
	}
	if len(spots) == 0 {
		return nil, nil
	}
	is := w.copyWorld() // as MapDrop left it
	is.Items, is.Left, is.Gone, is.sv = s.stood(w), nil, nil, s.saved(w).copy()
	bare := is.copyWorld() // and without what was only half built
	bare.Items = slices.DeleteFunc(bare.Items, func(it *Item) bool { return it.Partial })
	half := len(bare.Items) < len(is.Items)
	var midway []Box // where a build was stopped, blocks of its own can be somewhere they don't end up
	for _, it := range is.Items {
		if it.Partial {
			midway = append(append(midway, it.Built.Box), it.Stale...)
		}
	}
	to := w.copyWorld() // and as it's to become
	to.sv = rd.sv
	r := &wary{}
	keep := newVolume()
	mk := keep.intern(State{Name: markName, Pass: passSkip})
	var done []Box
	for _, sp := range spots {
		n, chests := 0, 0
		made := 0
		for _, b := range squares(sp.b) {
			if slices.ContainsFunc(done, func(d Box) bool { return b.within(d) }) {
				continue
			}
			s.phase("Checking what's there")
			if err := bot.live.glance(ctx, bot, b, func(int, int) {}); errors.Is(err, errNoLand) {
				r.Blind = true
				continue
			} else if err != nil {
				return nil, err
			}
			have, _ := bot.live.volume(b)
			if w.Flat { // a plan says nothing about the ground under it, but that's the world's own
				d := min(w.base(b), is.base(b)) + 1
				is.Dug, bare.Dug = &d, &d
			}
			var plans []*Volume
			var names [][]string
			for _, x := range []*World{is, bare, to} {
				if x == bare && !half {
					continue
				}
				v, _, err := s.composeTo(x, b, 0)
				if err != nil {
					return nil, err
				}
				plans, names = append(plans, v), append(names, spelled(v))
			}
			low := min(w.base(b), is.base(b))
			kinds := make([]uint8, len(have.States))
			for i, st := range have.States {
				if kinds[i] = kindOf(st); i == 0 || running(st) || st.Name == "minecraft:unknown" {
					kinds[i] = kAir
				}
			}
			resting := make([]string, len(have.States))
			for i, st := range have.States {
				resting[i] = calm(st).Name
			}
			for _, l := range names {
				for i := range l {
					l[i] = calm(State{Name: l[i]}).Name
				}
			}
			eachBlock(have, func(x, y, z int32, id uint16, _ bool) {
				k := kinds[id]
				if k == kAir || y <= low || !b.has(x, z) || slices.ContainsFunc(done, func(d Box) bool { return d.has(x, z) }) {
					return
				}
				st, soil := have.States[id], false
				if half && slices.Contains(names[0], resting[id]) && slices.ContainsFunc(midway, func(d Box) bool { return d.has(x, z) }) {
					return
				}
				for i, v := range plans {
					o := v.At(x, y, z)
					if names[i][o] == resting[id] {
						return
					}
					soil = soil || kindOf(v.States[o]) == kLand
				}
				if soil && k == kLand || k == kPlant { // grass spreads, dies back and grows
					return
				}
				keep.Set(x, y, z, mk)
				if n++; k == kMade {
					made++
				}
				if isContainer(bareName(st)) {
					chests++
				}
			})
		}
		done = append(done, sp.b)
		if made >= fewMade || n >= manyBlocks || chests > 0 {
			r.N, r.Chests, r.Old, r.Boxes = r.N+n, r.Chests+chests, r.Old || sp.old, append(r.Boxes, sp.b)
			if sp.name != "" && !slices.Contains(r.Names, sp.name) {
				r.Names = append(r.Names, sp.name)
			}
		}
	}
	bot.live.forget()
	rd.keep = keep
	if r.N == 0 && !r.Blind {
		return nil, nil
	}
	return r, nil
}

// spelled gives a volume's block names the way the game's own list has them, as that's how the world is read.
func spelled(v *Volume) []string {
	l, book := make([]string, len(v.States)), theBook()
	for i, st := range v.States {
		if l[i] = st.Name; i > 0 {
			if n, ok := book.number(st, false); ok {
				l[i] = book.list[n].Name
			}
		}
	}
	return l
}

func bareName(s State) string { return strings.TrimPrefix(s.Name, "minecraft:") }

// newSet begins the record of a build, with how the plan stood before it.
func (s *studio) newSet(w *World, items []*Item, land *saved) string {
	set := newID()
	if writeJSON(s.pastFile(set), past{items, w.Ground, w.Kind}) != nil {
		return ""
	}
	if err := writeSaved(s.pastLand(set), land); err != nil {
		_ = os.Remove(s.pastFile(set))
		return ""
	}
	return set
}

// keepPiece stores every block that one part of a build is about to change.
func (s *studio) keepPiece(ctx context.Context, bot *Bot, w *World, q *Queue, i int, p *savedPlan) error {
	b := q.Parts[i]
	err := bot.live.glance(ctx, bot, b, func(int, int) { s.phase("Keeping a copy, so you can undo this") })
	if errors.Is(err, errNoLand) {
		return nil // it was agreed to go on without
	} else if err != nil {
		return err
	}
	have, ex := bot.live.volume(b)
	bot.live.forget()
	undo, n := before(have, p.v, b, p.low, max(p.top, p.Plan.Hi[1]), p.only, passing(p.Plan, have))
	if n == 0 {
		return nil
	}
	var kept []Extra
	for _, e := range ex {
		if undo.At(e.X, e.Y, e.Z) != 0 && (e.Kind == "sign" || e.Kind == "bed" || e.Kind == "pot") {
			kept = append(kept, e)
		}
	}
	host := ""
	s.a.mu.Lock()
	if s.a.host != nil {
		host = s.a.host.World
	}
	s.a.mu.Unlock()
	return s.keepShot(&Shot{Name: q.Why, World: w.ID, Host: host, Box: bounds(undo), N: n, Why: q.Why, Set: q.Set, Plan: true}, undo, kept)
}

// passing marks every block that a plan's steps make different at some point, even if a later step puts it back. A floor
// is laid in one go, for instance, before the gaps in it are filled.
func passing(p *Plan, have *Volume) *Volume {
	m := newVolume()
	mk := m.intern(State{Name: markName, Pass: passSkip})
	alike := map[uint16][]bool{} // for each block in the plan, which of the blocks there are the same
	for _, st := range p.Steps {
		for _, o := range st.Ops {
			air := o.State == 0 || p.States[o.State].Name == "minecraft:air"
			same := alike[o.State]
			if same == nil {
				same = make([]bool, len(have.States))
				alike[o.State] = same
				for i, h := range have.States {
					none := i == 0 || h.Pass == passSkip || h.Name == "minecraft:air"
					same[i] = air && none || !air && !none && h.Name == p.States[o.State].Name && h.Props == p.States[o.State].Props
				}
			}
			for cx := o.X1 >> 4; cx <= o.X2>>4; cx++ {
				for cz := o.Z1 >> 4; cz <= o.Z2>>4; cz++ {
					for cy := int32(o.Y1) >> 4; cy <= int32(o.Y2)>>4; cy++ {
						k := [3]int32{cx, cy, cz}
						h, t := have.Sections[k], m.Sections[k]
						if h == nil && air {
							continue
						}
						for y := max(int32(o.Y1), cy<<4); y <= min(int32(o.Y2), cy<<4+15); y++ {
							for z := max(o.Z1, cz<<4); z <= min(o.Z2, cz<<4+15); z++ {
								for x := max(o.X1, cx<<4); x <= min(o.X2, cx<<4+15); x++ {
									i := (y&15)<<8 | (z&15)<<4 | x&15
									if h != nil && same[h.B[i]] || h == nil && air {
										continue
									}
									if t == nil {
										t = m.section(cx, cy, cz)
									}
									t.B[i] = mk
								}
							}
						}
					}
				}
			}
		}
	}
	return m
}

// before copies out the blocks that will be different once v is there. Everything between low and high that v leaves
// empty is emptied, unless only lists the blocks that change. Blocks in over are different for a while on the way there,
// which matters if the build is stopped partway.
func before(have, v *Volume, b Box, low, high int32, only, over *Volume) (*Volume, int) {
	undo := newVolume()
	dig := digIn(undo)
	n := 0
	was := func(x, y, z int32) bool {
		if undo.At(x, y, z) != 0 {
			return false
		}
		st := have.States[have.At(x, y, z)]
		if st.Name == "minecraft:unknown" { // it can't be put back
			return false
		}
		if have.At(x, y, z) == 0 || st.Pass == passSkip || st.Name == "minecraft:air" {
			undo.put(x, y, z, dig, false)
		} else {
			undo.put(x, y, z, undo.intern(st), wetAt(have, x, y, z))
		}
		return true
	}
	empty := func(o *Volume, id uint16) bool {
		return id == 0 || o.States[id].Pass == passSkip || o.States[id].Name == "minecraft:air"
	}
	keys := map[[3]int32]bool{}
	for k := range have.Sections {
		keys[k] = true
	}
	for k := range v.Sections {
		keys[k] = true
	}
	if over != nil {
		for k := range over.Sections {
			keys[k] = true
		}
	}
	var changed [][3]int32
	for k := range keys {
		p, q := have.Sections[k], v.Sections[k]
		if p == nil {
			p = &Section{}
		}
		if q == nil {
			q = &Section{}
		}
		var o *Section
		if over != nil {
			o = over.Sections[k]
		}
		for i := range p.B {
			x, y, z := k[0]<<4|int32(i&15), k[1]<<4|int32(i>>8), k[2]<<4|int32(i>>4&15)
			if o != nil && o.B[i] != 0 && b.has(x, z) {
				if was(x, y, z) {
					n++
					changed = append(changed, [3]int32{x, y, z})
				}
				continue
			}
			if !b.has(x, z) || y < -64 || y > 319 || only != nil && only.At(x, y, z) == 0 {
				continue
			}
			h, t := empty(have, p.B[i]), empty(v, q.B[i])
			if h && t || t && only == nil && (y < low || y > high) {
				continue
			}
			if !h && !t {
				a, c := have.States[p.B[i]], v.States[q.B[i]]
				_, w1 := p.Water[uint16(i)]
				_, w2 := q.Water[uint16(i)]
				if a.Name == c.Name && a.Props == c.Props && w1 == w2 {
					continue
				}
			}
			if was(x, y, z) {
				n++
				changed = append(changed, [3]int32{x, y, z})
			}
		}
	}
	for _, c := range changed { // and what hangs on them, or rests on them
		x, y, z := c[0], c[1], c[2]
		for _, q := range [][3]int32{{x + 1, y, z}, {x - 1, y, z}, {x, y, z + 1}, {x, y, z - 1}, {x, y - 1, z}} {
			if id := have.At(q[0], q[1], q[2]); id != 0 && have.States[id].Pass == passAttached && b.has(q[0], q[2]) {
				was(q[0], q[1], q[2])
			}
		}
		for up := y + 1; up < 320 && hangs(have.States[have.At(x, up, z)]); up++ {
			was(x, up, z)
		}
	}
	return undo, n
}

// careful is the plan for a part where some blocks are to be left as they are: only what differs is touched.
func (s *studio) careful(ctx context.Context, bot *Bot, w *World, b Box, v *Volume, low, high int32, keep *Volume) (*Plan, *Volume, error) {
	if err := bot.live.gather(ctx, bot, b, func(int, int) { s.phase("Reading what's there") }); err != nil {
		if errors.Is(err, errNoLand) {
			err = errors.New("MapDrop couldn't read that part of your world, so nothing more has been changed.\nBring Brickie there, wait a few seconds, then try again.")
		}
		return nil, nil, err
	}
	have, _ := bot.live.volume(b)
	bot.live.forget()
	undo, _ := before(have, v, b, low, high, nil, nil)
	only, todo := newVolume(), newVolume()
	mk, dig := only.intern(State{Name: markName, Pass: passSkip}), digIn(todo)
	lo, hi := int32(320), int32(-65)
	is, to := calmed(have.States), calmed(v.States)
	eachBlock(undo, func(x, y, z int32, _ uint16, _ bool) {
		h, id := have.At(x, y, z), v.At(x, y, z)
		if keep != nil && keep.At(x, y, z) != 0 || h != 0 && id != 0 && have.States[h] != v.States[id] && is[h].Name == to[id].Name && is[h].Props == to[id].Props && wetAt(have, x, y, z) == wetAt(v, x, y, z) {
			return // a lamp that's on, or a button that's down, is still the same block
		}
		only.Set(x, y, z, mk)
		lo, hi = min(lo, y), max(hi, y)
		if id == 0 || v.States[id].Pass == passSkip {
			todo.put(x, y, z, dig, false)
		} else {
			todo.put(x, y, z, todo.intern(v.States[id]), wetAt(v, x, y, z))
		}
	})
	if lo > hi {
		return &Plan{Lo: [3]int32{b.X1, 0, b.Z1}, Hi: [3]int32{b.X2, 0, b.Z2}, States: v.States}, only, nil
	}
	p, err := cellPlan(todo, lo, hi)
	return p, only, err
}

// undoBuild puts back everything a build changed, and the plan with it. What it does can itself be undone.
func (s *studio) undoBuild(x *Shot) error {
	s.mu.Lock()
	w := s.world()
	var set []*Shot // newest first
	first := ""
	for _, o := range s.shots {
		if o.World != w.ID || o.Why == "" || o.redo() != x.redo() {
			continue
		}
		if first == "" {
			first = o.key()
		}
		if o.key() == x.key() {
			set = append(set, o)
		}
	}
	mine := w.Queue != nil && w.Queue.Set == x.Set
	s.mu.Unlock()
	if first != x.key() {
		return errors.New("Something else was changed after this. Undo that first.")
	}
	var was past
	b, err := os.ReadFile(s.pastFile(x.Set))
	if err == nil {
		err = json.Unmarshal(b, &was)
	}
	if err != nil {
		return errors.New("That copy is missing from your phone.")
	}
	land := readSaved(s.pastLand(x.Set))
	why := "undoing " + strings.TrimPrefix(x.Why, "undoing ")
	if strings.HasPrefix(x.Why, "undoing ") {
		why = strings.TrimPrefix(x.Why, "undoing ")
	}
	return s.jobIn("Putting it back", mine, func(ctx context.Context, bot *Bot, w *World) (d did, err error) {
		s.stepping(true)
		defer s.stepping(false)
		s.mu.Lock()
		now := s.newSet(w, s.stood(w), s.saved(w))
		s.mu.Unlock()
		if now == "" {
			return d, errors.New("Your phone couldn't store a copy of what's there now, so nothing has been changed.\nFree up some space on it, then try again.")
		}
		total := 0
		for i, o := range set {
			s.mu.Lock()
			s.jobName = "Putting it back"
			if len(set) > 1 {
				s.jobName = fmt.Sprintf("Putting it back, part %d of %d", i+1, len(set))
			}
			s.mu.Unlock()
			old, ox, err := s.openShot(o.ID)
			if err == nil {
				var n int
				_, n, err = s.changeIn(ctx, bot, w, why, now, o.Box, false, restoring(old, ox, o.Box, true))
				total += n
			}
			if err != nil { // the copies are still there, so the same button finishes the job
				s.mu.Lock()
				s.dropSet(now)
				s.mu.Unlock()
				return did{Text: "Stopped partway. "}, err
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		w.Items, w.Ground, w.Kind = was.Items, was.Ground, was.Kind
		w.Gone, w.Left, w.Queue, w.Dug, w.Report = nil, nil, nil, nil, nil
		_ = s.store(w.ID, land)
		_ = os.RemoveAll(s.planDir(w))
		s.done, s.ask, s.wary = "", nil, nil
		s.dropSet(x.Set)
		s.save()
		return did{Text: "Put back " + blocks(total) + ".", Undo: "set"}, nil
	})
}

// redo says whether a copy was kept while undoing, so that putting it back does the thing again.
func (x *Shot) redo() bool { return strings.HasPrefix(x.Why, "undoing ") }

// stepping marks the changes that are made by undoing and doing again. Any other change ends what could be done again.
func (s *studio) stepping(on bool) {
	s.mu.Lock()
	s.steps = on
	s.mu.Unlock()
}

// key is what the copies kept for one change have in common.
func (x *Shot) key() string {
	if x.Set != "" {
		return x.Set
	}
	return x.ID
}

func (s *studio) dropSet(set string) {
	for _, o := range slices.Clone(s.shots) {
		if o.Set == set {
			s.dropShot(o.ID)
		}
	}
	_ = os.Remove(s.pastFile(set))
	_ = os.Remove(s.pastLand(set))
}

// forgetIt takes an item off the map and leaves it standing in the world, where it's no longer MapDrop's.
func (s *studio) forgetIt(w *World, id int) {
	s.takeOff(w, id)
	s.keepIt(w, id, 0)
	w.Items = slices.DeleteFunc(w.Items, func(it *Item) bool { return it.ID == id })
	if sv := s.saved(w); sv != nil {
		sv = sv.copy()
		delete(sv.Layers, id)
		delete(sv.Marks, id)
		delete(sv.Hash, id)
		_ = s.store(w.ID, sv)
	}
}

// todo is a change the next build will make, in words the map can show.
type todoItem struct {
	Do   string `json:"do"` // new, finish, move, out or old
	ID   int    `json:"id"`
	N    int    `json:"n"` // which of the old places
	Name string `json:"name"`
	Box  Box    `json:"box"`
}

func (s *studio) pending(w *World) []todoItem {
	l := []todoItem{}
	for _, it := range w.layered() {
		b := it.box()
		switch s.status(w, it) {
		case "new":
			l = append(l, todoItem{"new", it.ID, 0, it.Name, b})
		case "part":
			l = append(l, todoItem{"finish", it.ID, 0, it.Name, b})
		case "moved":
			l = append(l, todoItem{"move", it.ID, 0, it.Name, it.Built.Box})
		}
	}
	for _, it := range w.Left {
		l = append(l, todoItem{"out", it.ID, 0, it.Name, it.Built.Box})
	}
	for i, b := range w.old() {
		l = append(l, todoItem{"old", 0, i, "", b})
	}
	return l
}

// say puts what a build does in a few words, for undoing it.
func saying(l []todoItem) string {
	if len(l) != 1 {
		return fmt.Sprintf("%d changes", len(l))
	}
	return map[string]string{"new": "building ", "finish": "finishing ", "move": "changing ", "out": "taking out ", "old": "clearing an old spot"}[l[0].Do] + l[0].Name
}

// planReport is the open plan in a few lines, for Copy report. It holds no names of players.
func (s *studio) planReport(w io.Writer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.world()
	fmt.Fprintf(w, "Plan: %d builds, ground Y %d, flat %v, paused %v\n", len(m.Items), m.Ground, m.Flat, m.Queue != nil && !s.on)
	if !m.Flat {
		fmt.Fprintln(w, "Sites:", s.siteReport(m))
	}
	for _, it := range m.Items {
		fmt.Fprintf(w, "  %s (%s %s) at %d %d, %d by %d, %s\n", it.Name, it.Src.Kind, it.Src.ID, it.X, it.Z, it.W, it.D, s.status(m, it))
	}
	for _, t := range s.pending(m) {
		fmt.Fprintf(w, "  waiting: %s %s X %d to %d, Z %d to %d\n", t.Do, t.Name, t.Box.X1, t.Box.X2, t.Box.Z1, t.Box.Z2)
	}
	for _, x := range s.shots {
		if x.World == m.ID {
			fmt.Fprintf(w, "  copy: %s, %d blocks, X %d to %d, Z %d to %d\n", x.Why+map[bool]string{true: x.Name}[x.Why == ""], x.N, x.Box.X1, x.Box.X2, x.Box.Z1, x.Box.Z2)
		}
	}
	fmt.Fprintln(w)
}
