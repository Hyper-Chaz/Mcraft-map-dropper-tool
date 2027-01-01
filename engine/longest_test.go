package main

import (
	"strings"
	"testing"
	"time"
)

// TestTooLong checks that nothing longer than a console takes is ever sent, as it drops the builder for that.
func TestTooLong(t *testing.T) {
	h := startHost(t)
	h.flatten(40)
	h.land, h.asks, h.player = true, "feet", [3]float32{10.5, -60, 10.5}
	s := testStudio(t, h)
	r, err := s.a.bot.Do(t.Context(), "/say "+strings.Repeat("a", 600), 2*time.Second)
	if err != nil || r.ok || judge(r) != vFailed {
		t.Fatal(r, err)
	}
	if _, err := s.command(t.Context(), []string{"say " + strings.Repeat("a", 600)}); err == nil || !strings.Contains(err.Error(), "605 characters") {
		t.Error("typing one that's too long:", err)
	}
	if out, err := s.command(t.Context(), []string{"say " + strings.Repeat("a", 507)}); err != nil || len(out) != 1 {
		t.Error("the longest there can be:", out, err)
	}
	// Whoever it's about, and whatever they might have, every question fits.
	ids := s.a.bot.live.itemIDs()
	for _, name := range []string{"Al", "Player One", "a name as long as they come, or so"} {
		q := &asker{bot: s.a.bot, name: name, hush: func(bool) {}}
		if _, _, err := q.find(t.Context(), ids, true, func(string, int) {}); err != nil && name == "Player One" { // the others aren't in the world
			t.Error(name, err)
		}
		if _, err := q.armour(t.Context(), ids, true, func(string, int) {}); err != nil {
			t.Error(name, err)
		}
		t.Logf("%s: %d things, longest question %d", name, len(ids), q.long.Load())
		if q.long.Load() > lineMost || q.long.Load() < 400 {
			t.Error("the longest question is", q.long.Load())
		}
	}
	if s.a.bot.Err() != nil || h.tooLong.Load() > 0 {
		t.Error("it was dropped:", s.a.bot.Err())
	}
}
