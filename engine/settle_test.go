package main

import (
	"slices"
	"testing"
	"time"
)

// TestStopHalfway pauses a build of three things partway, changes the map, and checks that each is known for what it is.
func TestStopHalfway(t *testing.T) {
	h := startHost(t)
	h.flatten(330)
	h.land = true
	before := h.copyBlocks()
	s := testStudio(t, h)
	a := s.put(t, Source{Kind: "preset", ID: "cottage"}, -300, -300, 0)
	b := s.put(t, Source{Kind: "preset", ID: "castle"}, 0, 0, 0)
	c := s.put(t, Source{Kind: "preset", ID: "cottage"}, 280, 280, 0)
	stopIn := func(part int) {
		t.Helper()
		if err := s.build(false, false); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 3000; i++ {
			s.mu.Lock()
			q := s.world().Queue
			far := q != nil && (q.At > part || q.At == part && q.Done > 200)
			s.mu.Unlock()
			if far {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		s.a.mu.Lock()
		s.a.stop()
		s.a.mu.Unlock()
		if e := s.wait(t); e != "" {
			t.Fatal(e)
		}
	}
	states := func() (l []string) {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, o := range []*Item{a, b, c} {
			if it := s.world().item(o.ID); it != nil {
				l = append(l, s.status(s.world(), it))
			} else {
				l = append(l, "off")
			}
		}
		return
	}
	stopIn(1)
	if got := states(); !slices.Equal(got, []string{"part", "part", "part"}) || s.world().Queue == nil {
		t.Fatal("paused:", got)
	}
	if err := s.stopHere(); err != nil {
		t.Fatal(err)
	}
	if got := states(); !slices.Equal(got, []string{"built", "part", "new"}) {
		t.Fatal("stopped:", got)
	}
	for k := range h.blocks {
		if c.box().has(k[0], k[2]) && h.blocks[k] != before[k] {
			t.Fatal("the last one was touched")
		}
	}

	// Leaving the half-built one alone takes it off the list, and only what's left gets built.
	s.mu.Lock()
	s.keepIt(s.world(), b.ID, 0)
	todo := s.pending(s.world())
	s.mu.Unlock()
	if got := states(); !slices.Equal(got, []string{"built", "built", "new"}) || len(todo) != 1 || todo[0].ID != c.ID {
		t.Fatal("left alone:", got, todo)
	}
	mid := h.copyBlocks()
	s.do(t, false)
	for k, v := range mid {
		if !c.room().has(k[0], k[2]) && h.blocks[k] != v {
			t.Fatal("something else changed at", k)
		}
	}
	s.undo(t)
	h.matches(t, "undone", mid)
	t.Log("undone:", states())
	s.undo(t)
	h.matches(t, "all undone", before)
	t.Log("all undone:", states())

	// Moved, but stopped before it was reached: it's still where it was.
	if n := len(s.world().Items); n != 3 {
		for _, it := range slices.Clone(s.world().Items) {
			s.takeOff(s.world(), it.ID)
		}
		a = s.put(t, a.Src, -300, -300, 0)
		b = s.put(t, b.Src, 0, 0, 0)
		c = s.put(t, c.Src, 280, 280, 0)
	}
	a, b, c = s.world().item(a.ID), s.world().item(b.ID), s.world().item(c.ID)
	s.do(t, false)
	s.compare(t, h, before)
	c.X, c.Z = 240, 240
	b.X = 20
	stopIn(0)
	_ = s.stopHere()
	if got := states(); !slices.Equal(got, []string{"built", "part", "moved"}) || c.Built.X != 280 {
		t.Fatal("moved and stopped:", got, c.Built)
	}
	if q := s.answer(t, answers{}); q != "" {
		t.Error("finishing it asked:", q, s.wary)
	}
	t.Log("finished?", s.done == s.world().ID, s.fresh, s.sunk, s.short, s.world().Queue != nil, states(), h.count, s.prog)
	s.compare(t, h, before)
	s.away(a.ID)
	s.away(b.ID)
	s.away(c.ID)
	if q := s.answer(t, answers{}); q != "" {
		t.Error("taking them out asked:", q, s.wary)
	}
	h.matches(t, "all taken out", before)
}
