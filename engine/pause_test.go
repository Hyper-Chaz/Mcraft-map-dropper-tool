package main

import (
	"testing"
	"time"
)

func TestPauseUndo(t *testing.T) {
	h := startHost(t)
	h.flatten(130)
	h.land = true
	before := h.copyBlocks()
	s := testStudio(t, h)
	s.put(t, Source{Kind: "preset", ID: "castle"}, 0, 0, 0)
	if err := s.build(false, false); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3000; i++ {
		s.mu.Lock()
		q := s.world().Queue
		far := q != nil && q.Done > 200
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
	x := s.newest(t)
	v, _, err := s.openShot(x.ID)
	if err != nil {
		t.Fatal(err)
	}
	n := map[string]int{}
	for k, b := range h.blocks {
		if before[k] != b {
			n[b+" shot "+v.States[v.At(k[0], k[1], k[2])].Name]++
		}
	}
	t.Log("changed so far:", n)
	time.Sleep(time.Second)
	s.undo(t)
	h.matches(t, "undone", before)
}
