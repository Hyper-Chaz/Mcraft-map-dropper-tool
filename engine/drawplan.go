package main

import (
	"errors"
	"slices"
	"strings"
)

// Drawing on the plan, while MapDrop can't see the player's world. The line is worked out on the planned land and kept
// with the map. It isn't part of a build: once the player is joined it's worked out again on the real land, and goes up
// the same way as a line that's drawn there.

// Line is something that was drawn on the plan.
type Line struct {
	ID  string  `json:"id"`
	Ask drawAsk `json:"ask"`
	Say string  `json:"say"`

	Path [][2]float64 `json:"path,omitempty"` // where it goes once it's been smoothed

	Shot string `json:"shot,omitempty"` // the copy that takes it back out, or puts it in again
	Up   bool   `json:"up,omitempty"`   // it's in the player's world
}

const linesMost = 40

// waiting lists the lines that aren't in the world.
func (w *World) waiting() []Line {
	out := []Line{}
	for _, l := range w.Lines {
		if !l.Up {
			out = append(out, l)
		}
	}
	return out
}

func boxOfChunks(near map[[2]int32]bool) Box {
	b := Box{1 << 30, 1 << 30, -1 << 30, -1 << 30, 0}
	for c := range near {
		b = b.join(Box{c[0] << 4, c[1] << 4, c[0]<<4 + 15, c[1]<<4 + 15, 0})
	}
	return b
}

// plannedLand is the land a line crosses as the plan has it, with every line that was drawn before it.
func (s *studio) plannedLand(w *World, before []Line, near map[[2]int32]bool) (*Volume, error) {
	if !w.Flat { // nobody has seen the hills yet, so it's worked out on level grass
		w.Flat, w.Kind, w.ID, w.Dug = true, "", "", nil
	}
	b := boxOfChunks(near)
	var cross []Line
	for _, l := range before {
		t, err := trace(l.Ask, l.Ask.softness())
		if err != nil {
			continue
		}
		c := t.chunks(drawNear + 16)
		for k := range c {
			if near[k] {
				if o := b.join(boxOfChunks(c)); o.X2-o.X1 < 2*drawAcross && o.Z2-o.Z1 < 2*drawAcross {
					b, cross = o, append(cross, l)
				}
				break
			}
		}
	}
	v, _, err := s.compose(w, b)
	if err != nil {
		return nil, err
	}
	bare := func() {
		dig := make([]bool, len(v.States))
		for i, st := range v.States {
			dig[i] = st.Name == digName
		}
		for _, sec := range v.Sections {
			for i, id := range sec.B {
				if dig[id] {
					sec.B[i] = 0
				}
			}
		}
	}
	bare()
	for _, l := range cross {
		if o, err := planDraw(l.Ask, v, max(-63, w.floor())); err == nil {
			overlay(o.to, v, b, nil)
			bare()
		}
	}
	return v, nil
}

// planOnPlan works out a line on the planned land. It needs no console.
func (s *studio) planOnPlan(q drawAsk) (*sketch, error) {
	l, err := trace(q, q.softness())
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	w := s.world().copyWorld()
	before := w.waiting()
	s.mu.Unlock()
	if i := slices.IndexFunc(before, func(l Line) bool { return l.ID == q.ID }); i >= 0 {
		before = before[:i]
	}
	have, err := s.plannedLand(w, before, l.chunks(drawNear+16))
	if err != nil {
		return nil, err
	}
	o, err := planDraw(q, have, max(-63, w.floor()))
	if err != nil {
		return nil, err
	}
	if o.hit >= 12 {
		var names []string
		for _, it := range w.Items {
			if !it.Terrain && slices.ContainsFunc(o.hits, func(c [2]int32) bool { return it.box().has(c[0], c[1]) }) {
				names = append(names, it.Name)
			}
		}
		o.warn = o.runsInto(names, "something you've drawn")
	}
	k := &sketch{id: newID(), ask: q, have: have, o: o}
	s.mu.Lock()
	s.sketch = k
	s.mu.Unlock()
	return k, nil
}

// runsInto says what a line would go through.
func (o *laid) runsInto(names []string, what string) string {
	if len(names) == 1 {
		what = names[0]
	} else if len(names) > 1 && len(names) < 4 {
		what = strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	}
	return strings.TrimSpace("It runs through " + what + " and would replace " + blocks(o.hit) + " of it. " + o.warn)
}

// path is where a line goes, for the map.
func (o *laid) path() (p [][2]float64) {
	for i, a := range o.line {
		if i%2 == 0 || i == len(o.line)-1 {
			p = append(p, [2]float64{a[0], a[1]})
		}
	}
	return
}

// keepLine puts the line that was just worked out on the plan, in place of the one it was changed from.
func (s *studio) keepLine(sketch string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k, w := s.sketch, s.world()
	switch {
	case s.on:
		return errors.New("Brickie is busy. Wait for him to finish first.")
	case k == nil || k.id != sketch:
		return errors.New("That line has changed since. Tap See how it fits again.")
	}
	q := k.ask
	q.Do, q.ID, q.Plan = "", "", false
	n := Line{ID: k.ask.ID, Ask: q, Say: k.o.say, Path: k.o.path()}
	lines := slices.Clone(w.Lines)
	if i := slices.IndexFunc(lines, func(l Line) bool { return l.ID == n.ID }); n.ID != "" && i >= 0 {
		lines[i] = n
	} else {
		if len(w.waiting()) >= linesMost {
			return errors.New("There are 40 drawings waiting on this map already. Build or remove some first.")
		}
		lines = slices.DeleteFunc(lines, func(l Line) bool { return l.Up && s.shot(l.Shot) == nil }) // built, and past undoing
		n.ID = newID()
		lines = append(lines, n)
	}
	w.Lines, s.sketch = lines, nil
	s.save()
	return nil
}

func (s *studio) dropLine(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.on {
		return errors.New("Brickie is busy. Wait for him to finish first.")
	}
	w := s.world()
	w.Lines, s.sketch = slices.DeleteFunc(slices.Clone(w.Lines), func(l Line) bool { return l.ID == id }), nil
	s.save()
	return nil
}

// lineUp notes that a line from the plan is in the world now, and which copy takes it back out.
func (s *studio) lineUp(w *World, q drawAsk, o *laid, shot string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range w.Lines {
		if l := &w.Lines[i]; q.ID != "" && l.ID == q.ID {
			l.Up, l.Shot, l.Ask, l.Say, l.Path = true, shot, q, o.say, o.path()
			l.Ask.Do, l.Ask.ID, l.Ask.Plan = "", "", false
			s.save()
		}
	}
}

// lineTurned follows a line through Undo and Redo, so one that's taken out of the world is back on the plan.
func (s *studio) lineTurned(w *World, from, to string) {
	for i := range w.Lines {
		if l := &w.Lines[i]; from != "" && l.Shot == from {
			l.Up, l.Shot = !l.Up, to
			s.save()
		}
	}
}
