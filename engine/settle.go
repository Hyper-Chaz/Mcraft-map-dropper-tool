package main

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
)

// letGo lets go of a build that was stopped partway, and works out what that means for each thing in it. What Brickie got
// through counts as built, what he hadn't reached goes back to how it was, and only what's really half there is marked so.
func (s *studio) letGo(w *World) {
	q := w.Queue
	if w.Queue = nil; q == nil || q.Hands || len(q.Parts) == 0 {
		return
	}
	last := make([]int, len(q.Parts)) // the last job that changes blocks in each part
	begun := make([]bool, len(q.Parts))
	for i, j := range q.Jobs {
		if j.Pass == passDetails {
			continue
		}
		last[j.Part] = i
		begun[j.Part] = begun[j.Part] || i < q.At || i == q.At && q.Done > 0 || j.Part < len(q.Kept) && q.Kept[j.Part]
	}
	const none, some, all = 0, 1, 2
	reached := func(b, room Box) int {
		n, done, started := 0, 0, 0
		for i, p := range q.Parts {
			ring := i < len(q.Ring) && q.Ring[i]
			if !ring && !p.hits(b) || ring && !p.hits(room) {
				continue
			}
			if n++; last[i] < q.At {
				done++
			}
			if begun[i] {
				started++
			}
		}
		switch {
		case n == 0, done == n:
			return all
		case started > 0:
			return some
		}
		return none
	}
	was := map[int]*Item{}
	var old past
	known := false
	if b, err := os.ReadFile(s.pastFile(q.Set)); q.Set != "" && err == nil {
		known = json.Unmarshal(b, &old) == nil
	}
	for _, it := range old.Items {
		was[it.ID] = it
	}
	var land *saved
	if known {
		land = readSaved(s.pastLand(q.Set))
	}
	sv := s.saved(w).copy()
	changed := false
	for _, it := range w.Items {
		if it.Built == nil || !it.Partial {
			continue
		}
		b := it.Built.Box
		room := b
		if it.fits() {
			room = b.join(it.room())
		}
		for _, o := range it.Stale {
			b, room = b.join(o), room.join(o)
		}
		switch reached(b, room) {
		case all:
			it.Partial, it.Stale, it.Tidy = false, nil, !w.Report.left()
			for i, p := range q.Parts { // signs and the like can still be to do
				if p.hits(it.Built.Box) && (i >= len(q.Tended) || !q.Tended[i]) {
					it.Tidy = false
				}
			}
		case none:
			if !known {
				continue
			}
			it.Built, it.Partial, it.Stale = nil, false, nil
			if o := was[it.ID]; o != nil {
				it.Built, it.Partial, it.Stale = o.Built, o.Partial, o.Stale
			}
			changed = true // nothing under it was touched, so what was noted about it goes back as well
			delete(sv.Layers, it.ID)
			delete(sv.Marks, it.ID)
			delete(sv.Hash, it.ID)
			if land != nil {
				if l := land.Layers[it.ID]; l != nil {
					sv.Layers[it.ID] = l
				}
				if m := land.Marks[it.ID]; m != nil {
					sv.Marks[it.ID] = m
				}
				if h, ok := land.Hash[it.ID]; ok {
					sv.Hash[it.ID] = h
				}
			}
		}
	}
	if changed {
		_ = s.store(w.ID, sv)
	}
	// What was being taken out, or cleared, and has gone.
	gone := func(b Box) bool { return reached(b, b) == all }
	w.Left = slices.DeleteFunc(w.Left, func(it *Item) bool {
		l := append([]Box{it.Built.Box}, it.Stale...)
		if slices.ContainsFunc(l, func(b Box) bool { return !gone(b) }) {
			return false
		}
		w.Gone = slices.DeleteFunc(w.Gone, func(b Box) bool { return slices.Contains(l, b) })
		return true
	})
}

// stopHere ends a build that's paused, and leaves what's there.
func (s *studio) stopHere() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.on {
		return errors.New("Pause Brickie first.")
	}
	w := s.world()
	if w.Queue == nil {
		return nil
	}
	if w.Queue.details() {
		s.finish(w)
	} else {
		s.letGo(w)
	}
	s.prog, s.done, s.ask, s.wary, s.twin = Progress{}, "", nil, nil, nil
	_ = os.RemoveAll(s.planDir(w))
	s.save()
	return nil
}
