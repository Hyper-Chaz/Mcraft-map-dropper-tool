package main

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Merging on the plan: trying a join in different places, keeping the result as a map in the Library, and taking the two
// apart again.

// recipe is how a merged map was made, so that the join can be changed, or the two maps put back. It's all as it stood
// when it was merged. The merged map may have been moved or turned since.
type recipe struct {
	Items [2]Item  `json:"items"`
	Ask   mergeAsk `json:"ask"`
	X     int32    `json:"x"`
	Z     int32    `json:"z"`
	W     int32    `json:"w"`
	D     int32    `json:"d"`
	Lift  int32    `json:"lift"`
}

func (s *studio) recipeFile(id string) string {
	return filepath.Join(s.dir, "lib", filepath.Base(id)+".merge.json")
}

func (s *studio) recipe(id string) (*recipe, error) {
	b, err := os.ReadFile(s.recipeFile(id))
	k := &recipe{}
	if err != nil || json.Unmarshal(b, k) != nil {
		return nil, errors.New("MapDrop has no record of how that map was put together.")
	}
	return k, nil
}

// stoodAt moves and turns a recipe to where its map is now.
func (k *recipe) stoodAt(it *Item) {
	w, d := float64(k.W), float64(k.D)
	turn := func(x, z float64) (float64, float64) { // a place, counted from the corner of the map
		a, b := w, d
		for range it.Rot {
			x, z = b-z, x
			a, b = b, a
		}
		return x, z
	}
	spot := func(x, z float64) (float64, float64) {
		x, z = turn(x-float64(k.X), z-float64(k.Z))
		return x + float64(it.X), z + float64(it.Z)
	}
	col := func(x, z int32) (int32, int32) {
		a, b := spot(float64(x)+.5, float64(z)+.5)
		return int32(math.Floor(a)), int32(math.Floor(b))
	}
	for i := range k.Items {
		o := &k.Items[i]
		x1, z1 := spot(float64(o.X), float64(o.Z))
		x2, z2 := spot(float64(o.X+o.W), float64(o.Z+o.D))
		if it.Rot%2 == 1 {
			o.W, o.D = o.D, o.W
		}
		o.X, o.Z, o.Rot, o.Lift, o.Meet = int32(min(x1, x2)), int32(min(z1, z2)), (o.Rot+it.Rot)%4, o.Lift+it.Lift-k.Lift, nil
	}
	for i := range k.Ask.Pins {
		p := &k.Ask.Pins[i]
		p.X, p.Z = spot(p.X, p.Z)
		p.FX, p.FZ = spot(p.FX, p.FZ)
	}
	for i := range k.Ask.Links {
		l := &k.Ask.Links[i]
		l.X1, l.Z1 = col(l.X1, l.Z1)
		l.X2, l.Z2 = col(l.X2, l.Z2)
	}
	for i := range k.Ask.Skip {
		k.Ask.Skip[i][0], k.Ask.Skip[i][1] = col(k.Ask.Skip[i][0], k.Ask.Skip[i][1])
	}
	for i := range k.Ask.Keep {
		k.Ask.Keep[i].X, k.Ask.Keep[i].Z = col(k.Ask.Keep[i].X, k.Ask.Keep[i].Z)
	}
	k.X, k.Z, k.Lift = it.X, it.Z, it.Lift
	if it.Rot%2 == 1 {
		k.W, k.D = k.D, k.W
	}
}

// model is the merged map. Only the ground near the join is held here. The rest is read from the two maps as it's asked
// for. alone gives just that ground, for a picture of it on the plan.
func (o *mergeOut) model(alone bool) (*Model, [3]int32) {
	r := o.r
	all, low, high := r.h[0].box.join(r.h[1].box), int32(1<<20), int32(-1<<20)
	if alone {
		all = r.box
	}
	for _, h := range r.h {
		if !alone {
			low, high = min(low, h.y0), max(high, h.y0+h.m.H-1)
		}
	}
	for k, sec := range o.v.Sections {
		for i, id := range sec.B {
			if id != 0 {
				y := k[1]<<4 | int32(i>>8)
				low, high = min(low, y), max(high, y)
			}
		}
	}
	m := &Model{Name: o.items[0].Name + " and " + o.items[1].Name, W: all.X2 - all.X1 + 1, D: all.Z2 - all.Z1 + 1, H: high - low + 1}
	m.Ground = r.h[0].y0 + r.h[0].m.Ground - low
	m.src = func(x1, z1, x2, z2 int32) (Win, error) {
		v := newVolume()
		v.Name, v.Format = m.Name, "Bedrock"
		want := Box{all.X1 + x1, all.Z1 + z1, all.X1 + x2, all.Z1 + z2, 0}
		lay := func(from *Volume, dx, dy, dz int32, ok func(x, z int32) bool) {
			ids := make([]uint16, len(from.States))
			for k, sec := range from.Sections {
				if b := (Box{k[0]<<4 + dx, k[2]<<4 + dz, k[0]<<4 + dx + 15, k[2]<<4 + dz + 15, 0}); !b.hits(want) {
					continue
				}
				for i, id := range sec.B {
					if id == 0 {
						continue
					}
					x, y, z := (k[0]<<4|int32(i&15))+dx, (k[1]<<4|int32(i>>8))+dy, (k[2]<<4|int32(i>>4&15))+dz
					if !want.has(x, z) || !ok(x, z) {
						continue
					}
					if ids[id] == 0 {
						ids[id] = v.intern(from.States[id])
					}
					x, y, z = x-want.X1, y-low, z-want.Z1
					if v.Set(x, y, z, ids[id]); len(sec.Water) > 0 {
						if _, wet := sec.Water[uint16(i)]; wet {
							v.logWater(x, y, z)
						}
					}
				}
			}
		}
		for _, h := range r.h {
			b := h.box
			if alone || !b.hits(want) || want.within(r.box) {
				continue
			}
			pc, err := h.m.win(want.X1-b.X1, want.Z1-b.Z1, want.X2-b.X1, want.Z2-b.Z1)
			if err != nil {
				return Win{}, err
			}
			lay(pc.V, pc.X+b.X1, h.y0, pc.Z+b.Z1, func(x, z int32) bool { return b.has(x, z) && !r.box.has(x, z) })
		}
		if r.box.hits(want) {
			lay(o.v, r.box.X1, 0, r.box.Z1, func(x, z int32) bool { return true })
		}
		return Win{v, x1, z1}, nil
	}
	m.ext = func(x1, z1, x2, z2 int32) (out []Extra) {
		want := Box{all.X1 + x1, all.Z1 + z1, all.X1 + x2, all.Z1 + z2, 0}
		for _, h := range r.h {
			if alone || !h.box.hits(want) {
				continue
			}
			for _, e := range h.m.extras(want.X1-h.box.X1, want.Z1-h.box.Z1, want.X2-h.box.X1, want.Z2-h.box.Z1) {
				if x, z := e.X+h.box.X1, e.Z+h.box.Z1; !r.box.has(x, z) {
					e.X, e.Y, e.Z = x-all.X1, e.Y+h.y0-low, z-all.Z1
					out = append(out, e)
				}
			}
		}
		for _, e := range o.ex {
			if x, z := e.X+r.box.X1, e.Z+r.box.Z1; want.has(x, z) {
				e.X, e.Y, e.Z = x-all.X1, e.Y-low, z-all.Z1
				out = append(out, e)
			}
		}
		return
	}
	return m, [3]int32{all.X1, low, all.Z1}
}

// mergeable says why two things on the plan can't be merged, if they can't.
func mergeable(a, b *Item) error {
	if a == nil || b == nil || a.ID == b.ID {
		return errors.New("Those builds aren't both on the map any more.")
	}
	for _, it := range []*Item{a, b} {
		if it.Terrain || it.Loose || it.Src.Kind != "lib" {
			return errors.New("MapDrop can merge two maps. " + it.Name + " isn't one.")
		}
	}
	return nil
}

// planMerge works a join out. of is a merged map to change, if it's not two that are still apart.
func (s *studio) planMerge(a, b, of int, q mergeAsk, again bool) (*mergeOut, error) {
	s.mu.Lock()
	w := s.world().copyWorld()
	was := s.join
	s.mu.Unlock()
	var items [2]Item
	if of > 0 {
		it := w.item(of)
		if it == nil {
			return nil, errors.New("That build isn't on the map any more.")
		}
		k, err := s.recipe(it.Src.ID)
		if err != nil {
			return nil, err
		}
		if k.stoodAt(it); again {
			q = k.Ask
		}
		items = k.Items
		for i := range items {
			if it.At != nil {
				items[i].At = it.At
			}
		}
		w.Items = slices.DeleteFunc(w.Items, func(o *Item) bool { return o.ID == of })
	} else {
		x, y := w.item(a), w.item(b)
		if err := mergeable(x, y); err != nil {
			return nil, err
		}
		items = [2]Item{*x, *y}
	}
	// The look at the two maps is kept, so moving the join about is quick.
	same := func(a, b *Item) bool {
		return a.Src == b.Src && a.X == b.X && a.Z == b.Z && a.Rot == b.Rot && a.Lift == b.Lift
	}
	var r *room
	if was != nil && was.of == of && same(&was.items[0], &items[0]) && same(&was.items[1], &items[1]) {
		r = was.r
	} else {
		s.mu.Lock()
		s.join = nil
		s.mu.Unlock()
		var err error
		if r, err = s.takeRoom(w, &items[0], &items[1]); err != nil {
			return nil, err
		}
	}
	o := r.merge(q)
	o.id, o.of, o.items = newID(), of, items
	s.mu.Lock()
	s.join = o
	s.mu.Unlock()
	return o, nil
}

// joined is the join that's being tried, as a model.
func (s *studio) joined(id string, alone bool) (*Model, *[3]int32, error) {
	s.mu.Lock()
	o := s.join
	s.mu.Unlock()
	if o == nil || o.id != id {
		return nil, nil, errors.New("The join has changed since.")
	}
	m, at := o.model(alone)
	return m, &at, nil
}

const mergeTiled = 384 // maps bigger than this are kept in tiles

// saveMerge puts a merged map in the Library.
func (s *studio) saveMerge(o *mergeOut, name string) (*Entry, error) {
	m, at := o.model(false)
	m.Name = name
	e := &Entry{ID: newID(), Name: name, Kind: "map", W: m.W, H: m.H, D: m.D, Ground: m.Ground, From: "Copied", Added: time.Now().Unix(), Merge: true}
	dir := filepath.Join(s.dir, "lib", e.ID)
	fail := func(err error) (*Entry, error) {
		_ = os.RemoveAll(dir)
		_ = os.Remove(dir + ".vol")
		_ = os.Remove(s.recipeFile(e.ID))
		return nil, errors.New("The phone couldn't save the merged map. It may be out of storage.\n" + err.Error())
	}
	if m.W <= mergeTiled && m.D <= mergeTiled {
		pc, err := m.win(0, 0, m.W-1, m.D-1)
		if err != nil {
			return fail(err)
		}
		n := *m
		n.V, n.src, n.ext, n.Extras = pc.V, nil, nil, m.extras(0, 0, m.W-1, m.D-1)
		e.Has = hasWords(tally(n.Extras))
		if err := n.save(dir + ".vol"); err != nil {
			return fail(err)
		}
	} else {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fail(err)
		}
		t := &tileStore{dir: dir, W: m.W, H: m.H, D: m.D, Ground: m.Ground, Name: name, Format: "Bedrock", Tiles: map[string]bool{}, Has: map[string]int{}}
		for z := int32(0); z < m.D; z += tileSize {
			for x := int32(0); x < m.W; x += tileSize {
				x2, z2 := min(m.W, x+tileSize)-1, min(m.D, z+tileSize)-1
				pc, err := m.win(x, z, x2, z2)
				if err != nil {
					return fail(err)
				}
				if len(pc.V.Sections) == 0 {
					continue
				}
				v := newVolume()
				v.Name, v.Format, v.States, v.index = name, "Bedrock", pc.V.States, pc.V.index
				for k, sec := range pc.V.Sections { // tiles and sections are both counted from the corner, so they line up
					v.Sections[[3]int32{k[0] + x>>4, k[1], k[2] + z>>4}] = sec
				}
				p := &Model{V: v, Extras: m.extras(x, z, x2, z2)}
				for _, x := range p.Extras {
					t.Has[x.Kind]++
				}
				key := tileKey(x>>7, z>>7)
				if err := p.save(filepath.Join(dir, key+".vol")); err != nil {
					return fail(err)
				}
				t.Tiles[key] = true
			}
		}
		if err := t.save(); err != nil {
			return fail(err)
		}
		e.Big, e.Has = true, hasWords(t.Has)
	}
	k := &recipe{Items: o.items, Ask: o.ask, X: at[0], Z: at[2], W: m.W, D: m.D, Lift: o.items[0].Lift}
	for i := range k.Items {
		k.Items[i].Built, k.Items[i].Stale, k.Items[i].Partial = nil, nil, false
	}
	if err := writeJSON(s.recipeFile(e.ID), k); err != nil {
		return fail(err)
	}
	return e, nil
}

// freeToPlan says why the plan can't be changed just now, if it can't. s.mu is held.
func (s *studio) freeToPlan() error {
	if s.on {
		return errors.New("Brickie is busy. Pause it before you change the map.")
	}
	return nil
}

// planned clears anything that was asked about the plan as it was. s.mu is held.
func (s *studio) planned() {
	s.done, s.ask, s.fresh, s.sunk = "", nil, false, nil
	s.wary, s.twin, s.short, s.clashed, s.slope = nil, nil, nil, nil, nil
	s.save()
}

// keepMerge puts the join that's being tried on the plan, in place of the two maps.
func (s *studio) keepMerge(id string) (int, error) {
	s.mu.Lock()
	o, err := s.join, s.freeToPlan()
	name := ""
	if o == nil || o.id != id {
		err = errors.New("The join has changed since. Look at it again first.")
	} else if name = o.items[0].Name + " and " + o.items[1].Name; o.of > 0 {
		if it := s.world().item(o.of); it != nil {
			name = it.Name
		}
	}
	s.mu.Unlock()
	if err != nil {
		return 0, err
	}
	if r := []rune(name); len(r) > 60 {
		name = string(r[:60])
	}
	e, err := s.saveMerge(o, name)
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	s.lib = append([]*Entry{e}, s.lib...)
	s.saveLib()
	s.mu.Unlock()
	src := Source{Kind: "lib", ID: e.ID}
	if err := s.settleSource(&src); err != nil {
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.world()
	gone := func(err error) (int, error) {
		s.drop(e.ID)
		return 0, err
	}
	if err := s.freeToPlan(); err != nil {
		return gone(err)
	}
	k, err := s.recipe(e.ID)
	if err != nil {
		return gone(err)
	}
	var it *Item
	if o.of > 0 {
		if it = w.item(o.of); it == nil {
			return gone(errors.New("That build isn't on the map any more."))
		}
		s.letGo(w)
		old := it.Src.ID
		it.Src, it.X, it.Z, it.Rot, it.Meet = src, k.X, k.Z, 0, nil
		if it.Built == nil && !s.inUse(old) {
			s.drop(old)
		}
	} else {
		a, b := w.item(o.items[0].ID), w.item(o.items[1].ID)
		if err := mergeable(a, b); err != nil {
			return gone(err)
		}
		s.letGo(w)
		it = &Item{ID: w.Next, Name: name, Src: src, X: k.X, Z: k.Z, Lift: a.Lift, Fit: 1, At: a.At, Site: a.Site}
		w.Next++
		s.takeOff(w, a.ID)
		s.takeOff(w, b.ID)
		w.Items = append(w.Items, it)
	}
	if err := s.measure(it); err != nil {
		return 0, err
	}
	s.added, s.join = it.ID, nil
	s.planned()
	return it.ID, nil
}

// inUse says whether a library entry is on any plan. s.mu is held.
func (s *studio) inUse(id string) bool {
	for _, w := range s.W {
		for _, l := range [][]*Item{w.Items, w.Left} {
			for _, it := range l {
				if it.Src.Kind == "lib" && it.Src.ID == id || it.Built != nil && it.Built.Src.ID == id {
					return true
				}
			}
		}
	}
	return false
}

// splitMerge takes a merged map off the plan and puts the two it was made from back, as they stood.
func (s *studio) splitMerge(id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.freeToPlan(); err != nil {
		return err
	}
	w := s.world()
	it := w.item(id)
	if it == nil {
		return errors.New("That build isn't on the map any more.")
	}
	k, err := s.recipe(it.Src.ID)
	if err != nil {
		return err
	}
	for _, o := range k.Items {
		if s.entry(o.Src.ID) == nil {
			return errors.New(o.Name + " isn't in the Library any more, so MapDrop can't split them.")
		}
	}
	k.stoodAt(it)
	s.letGo(w)
	built := it.Built != nil
	s.takeOff(w, id)
	for i := range k.Items {
		o := k.Items[i]
		if slices.ContainsFunc(w.Left, func(l *Item) bool { return l.ID == o.ID }) { // it's still in the world
			s.keepIt(w, o.ID, 0)
			continue
		}
		if w.item(o.ID) != nil || built {
			o.ID = w.Next
			w.Next++
		}
		o.At = it.At
		w.Items = append(w.Items, &o)
	}
	if !built && !s.inUse(it.Src.ID) {
		s.drop(it.Src.ID)
	}
	s.join = nil
	s.planned()
	return nil
}

func (s *studio) mergePost(w http.ResponseWriter, r *http.Request) {
	reply := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	bad := func(err error) { reply(map[string]any{"error": friendly(err)}) }
	var q struct {
		mergeAsk
		Do    string
		A, B  int    // the two maps
		Of    int    // or the merged one
		Again bool   // start from how it was merged before
		ID    string // the join that was worked out
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q); err != nil {
		bad(err)
		return
	}
	switch q.Do {
	case "plan":
		o, err := s.planMerge(q.A, q.B, q.Of, q.mergeAsk, q.Again)
		if err != nil {
			bad(err)
			return
		}
		b, in := o.r.box, o.r.in
		names := [2]string{o.items[0].Name, o.items[1].Name}
		up := false
		s.mu.Lock()
		for _, it := range s.world().Items {
			up = up || it.Built != nil && (it.ID == q.Of || q.Of == 0 && (it.ID == q.A || it.ID == q.B))
		}
		s.mu.Unlock()
		m, at := o.model(false)
		if (m.W > fitMax || m.D > fitMax) && o.items[0].canFit() && o.items[1].canFit() {
			o.warn = strings.TrimSpace(o.warn + " Merged, they're too big to blend into the land, so the outer edge stays straight.")
		}
		reply(map[string]any{"id": o.id, "x": b.X1, "z": b.Z1, "w": o.r.W, "d": o.r.D, "in": in, "line": o.line, "paths": append([]mergePath{}, o.paths...), "clashes": append([]mergeClash{}, o.clashes...),
			"say": o.say, "warn": o.warn, "names": names, "ask": o.ask, "built": up, "all": [4]int32{at[0], at[2], m.W, m.D}})
	case "keep":
		id, err := s.keepMerge(q.ID)
		if err != nil {
			bad(err)
			return
		}
		reply(map[string]any{"item": id})
	case "split":
		if err := s.splitMerge(q.Of); err != nil {
			bad(err)
			return
		}
		reply(map[string]any{})
	case "drop":
		s.mu.Lock()
		s.join = nil
		s.mu.Unlock()
		reply(map[string]any{})
	default:
		bad(errors.New("MapDrop doesn't know that tool."))
	}
}
