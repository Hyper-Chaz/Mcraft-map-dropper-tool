package main

import (
	"errors"
	"slices"
)

// Builds that run into each other. Two things can't stand in one place, so before anything is built, MapDrop looks for a
// build that would wipe out part of another, and asks. Setting a cottage down on a map's meadow isn't that: only what
// somebody built counts.

const clashMost = 5000 // enough counting to make the point

// Clash is one build that would take out part of another.
type Clash struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	With  int    `json:"with"`
	Other string `json:"other"`
	Loses string `json:"loses"` // the one that's damaged
	N     int    `json:"n"`     // how many of its blocks go
	More  bool   `json:"more"`  // and there were more to count
	Built bool   `json:"built"` // the damaged one already stands in the world
	X     int32  `json:"x"`     // where the first would be clear of everything
	Z     int32  `json:"z"`
	Clear bool   `json:"clear"` // whether there's such a place
}

// stays says whether an item stands where it already did, so there's nothing new to ask about it.
func (s *studio) stays(w *World, it *Item) bool {
	b := it.Built
	return b != nil && b.Src == it.Src && b.X == it.X && b.Z == it.Z && b.Rot == it.Rot && b.Y == s.level(w, it)
}

// clash finds the first pair that hasn't been agreed to.
func (s *studio) clash(w *World) (*Clash, error) {
	l := w.layered()
	for i, over := range l {
		for _, under := range l[:i] {
			if over.Terrain || under.Terrain || over.Loose || under.Loose || !over.box().hits(under.box()) ||
				slices.Contains(over.Meet, under.ID) || slices.Contains(under.Meet, over.ID) || s.stays(w, over) && s.stays(w, under) {
				continue
			}
			n, err := s.ruins(w, under, over)
			if err != nil {
				return nil, err
			}
			if n == 0 {
				continue
			}
			it, o := over, under // the one that's just been put there is the one to move
			if s.stays(w, over) {
				it, o = under, over
			}
			c := &Clash{ID: it.ID, Name: it.Name, With: o.ID, Other: o.Name, Loses: under.Name, N: min(n, clashMost), More: n > clashMost, Built: under.Built != nil}
			c.X, c.Z, c.Clear = s.apart(w, it)
			return c, nil
		}
	}
	return nil, nil
}

// ruins counts the blocks somebody built in one item that go when another is laid over it.
func (s *studio) ruins(w *World, under, over *Item) (n int, err error) {
	a, b := under.box(), over.box()
	both := Box{max(a.X1, b.X1), max(a.Z1, b.Z1), min(a.X2, b.X2), min(a.Z2, b.Z2), 0}
	t := w.copyWorld()
	t.sv, t.ID = nil, ""
	t.Items = slices.DeleteFunc(t.Items, func(it *Item) bool { return !it.Terrain && it.ID != under.ID && it.ID != over.ID })
	for _, it := range t.Items {
		if !it.Terrain {
			it.Fit = -1
		}
	}
	for _, p := range yards(both) {
		was, _, err := s.composeTo(t, p, over.ID)
		if err != nil {
			return 0, err
		}
		now, _, err := s.composeTo(t, p, 0)
		if err != nil {
			return 0, err
		}
		kinds := make([]uint8, len(was.States))
		for i, st := range was.States {
			if kinds[i] = kindOf(st); i == 0 {
				kinds[i] = kAir
			}
		}
		bare := make([]bool, len(was.States)) // ground that MapDrop itself puts under things isn't anybody's
		for i, st := range was.States {
			bare[i] = st.Name == "minecraft:dirt" || st.Name == "minecraft:grass_block"
		}
		eachBlock(was, func(x, y, z int32, id uint16, _ bool) {
			if kinds[id] != kMade || bare[id] || n > clashMost {
				return
			}
			q := now.States[now.At(x, y, z)]
			if o := was.States[id]; q.Name != o.Name || q.Props != o.Props {
				n++
			}
		})
		if n > clashMost {
			break
		}
	}
	return n, nil
}

// apart finds the nearest place to where an item is now that's clear of every other build, slopes and all.
func (s *studio) apart(w *World, it *Item) (x, z int32, ok bool) {
	t := *w
	t.Items = slices.DeleteFunc(slices.Clone(w.Items), func(o *Item) bool { return o.ID == it.ID })
	up := s.level(w, it) - w.Ground
	if !w.Flat {
		up = it.Lift
	}
	gap := int32(4) + min(fitReach, max(up, -up)*2)
	x, z = t.spot(it.W, it.D, it.X+it.W/2, it.Z+it.D/2, gap, it.Terrain)
	b := Box{x, z, x + it.W - 1, z + it.D - 1, 0}
	return x, z, !slices.ContainsFunc(t.Items, func(o *Item) bool { return !o.Terrain && o.box().hits(b) })
}

// settleClash moves a build clear of another, or notes that the two are meant to meet.
func (s *studio) settleClash(w *World, id, with int, move bool) error {
	it, o := w.item(id), w.item(with)
	if it == nil || o == nil && !move {
		return errors.New("That build isn't on the map any more.")
	}
	if !move {
		it.Meet = append(it.Meet, with)
		return nil
	}
	x, z, ok := s.apart(w, it)
	if !ok {
		return errors.New("There's no clear space near here. Drag it somewhere with more room.")
	}
	it.X, it.Z, it.Meet = x, z, nil
	it.unseat()
	s.seat(w, it, false)
	return nil
}
