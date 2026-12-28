package main

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestReadOnce checks that the ground under a build is read no more than once, that what's known already isn't read
// again, and that undoing is still exact, on a console that takes its time.
func TestReadOnce(t *testing.T) {
	h := startHost(t)
	h.flatten(200)
	h.land = true
	h.lag, h.slow, h.near = 40*time.Millisecond, 12, 9
	put := func(x, y, z int32, b string) { h.blocks[[3]int32{x, y, z}] = plain(t, b) }
	for x := int32(-100); x < -90; x++ { // the player's own wall, in the way
		for y := int32(-60); y < -55; y++ {
			put(x, y, -100, "minecraft:oak_planks")
		}
	}
	before := h.copyBlocks()
	s := testStudio(t, h)
	time.Sleep(3 * time.Second)
	reads := func() int { l := s.a.bot.live; l.mu.Lock(); defer l.mu.Unlock(); return l.sought }
	it := s.put(t, Source{Kind: "biome", ID: "meadow", W: 256, D: 256}, -128, -128, 0)
	r := it.room()
	area := int((r.X2>>4 - r.X1>>4 + 1) * (r.Z2>>4 - r.Z1>>4 + 1))
	n := reads()
	s.do(t, false)
	if got := reads() - n; got > area {
		t.Errorf("read %d columns for %d on the map", got, area)
	} else {
		t.Logf("read %d columns for %d on the map", got, area)
	}
	s.undo(t)
	h.matches(t, "undone", before)

	// Something small beside the builder is known already.
	time.Sleep(4 * time.Second)
	n = reads()
	b := s.put(t, Source{Kind: "preset", ID: "cottage"}, h.seat[0]<<4, h.seat[1]<<4, 0)
	s.do(t, false)
	if got := reads() - n; got > 4 { // a door is hung by looking at what it stands on
		t.Errorf("read %d columns that were in sight", got)
	}
	// What the player changes in sight is noticed all the same.
	h.mu.Lock()
	for i := int32(0); i < 40; i++ {
		put(b.X+i%10, -50+i/10, b.Z+3, "minecraft:gold_block")
	}
	h.mu.Unlock()
	b = s.world().item(b.ID)
	b.X += 30
	if q := s.answer(t, answers{}); !strings.HasPrefix(q, "wary") {
		t.Error("the player's gold wasn't noticed:", q)
	}
}

// TestHuge builds something too big to read in one go. It isn't tested square by square, a chest in sight is still
// mentioned, and undoing is exact.
func TestHuge(t *testing.T) {
	defer func(n int) { gatherMax = n }(gatherMax)
	gatherMax = 350
	h := startHost(t)
	h.flatten(200)
	h.land = true
	h.blocks[[3]int32{5, -60, 5}] = `minecraft:chest["minecraft:cardinal_direction"="north"]`
	before := h.copyBlocks()
	s := testStudio(t, h)
	time.Sleep(3 * time.Second)
	s.put(t, Source{Kind: "biome", ID: "meadow", W: 384, D: 336}, -192, -168, 0)
	var checks atomic.Int32
	done := make(chan bool)
	go func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(10 * time.Millisecond):
			}
			s.mu.Lock()
			if strings.HasPrefix(s.prog.Phase, "Checking the ground") {
				checks.Add(1)
			}
			s.mu.Unlock()
		}
	}()
	if q := s.answer(t, answers{}); !strings.HasPrefix(q, "ask") || s.chests != 1 {
		t.Fatal("the chest wasn't mentioned:", q, s.chests)
	}
	if q := s.answer(t, answers{Over: true}); q != "" {
		t.Fatal(q)
	}
	done <- true
	if checks.Load() > 0 {
		t.Error("it was checked square by square")
	}
	sv, un := s.shotList()
	t.Log("copies:", len(sv), len(un), "steps", h.count, "asked", s.fresh, s.sunk, s.short, "part", s.world().Queue)
	s.undo(t)
	h.matches(t, "undone", before)
}
