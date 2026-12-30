package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestBlackBox drops the builder just after a look in a bag, and checks that what's written down would show why.
func TestBlackBox(t *testing.T) {
	h := startHost(t)
	h.flatten(40)
	h.land, h.asks = true, "feet"
	h.player = [3]float32{10.5, -60, 10.5}
	s := testStudio(t, h)
	go s.a.watchOver(s.a.bot)
	time.Sleep(500 * time.Millisecond)
	if err := s.lookIn("Player One", false, "diamond"); err != nil {
		t.Fatal(err)
	}
	for s.a.bot.live.looking() {
		time.Sleep(20 * time.Millisecond)
	}
	h.mu.Lock()
	h.touchy = func(c string, _ int) bool { return strings.HasPrefix(c, "/tell") }
	h.mu.Unlock()
	_, _, _ = s.a.bot.send(`/tell "Player One" a secret`)
	for i := 0; s.a.bot.Err() == nil || s.a.boxReport() == ""; i++ {
		if i > 200 {
			t.Fatal("nothing was written down")
		}
		time.Sleep(20 * time.Millisecond)
	}
	r := s.a.boxReport()
	t.Log("\n" + r)
	for _, w := range []string{"The console dropped Brickie", "finished looking in a bag", "hasitem", "/tell ..."} {
		if !strings.Contains(r, w) {
			t.Error("doesn't say:", w)
		}
	}
	if strings.Contains(r, "secret") || strings.Contains(r, "Player One") {
		t.Error("gives away names or messages")
	}
	time.Sleep(100 * time.Millisecond)
	if s.conf.Shy != 1 {
		t.Error("won't be careful next time")
	}
	if _, err := os.Stat(s.a.boxFile("inside.json")); err == nil {
		t.Error("still thinks he's in the world")
	}
	// MapDrop stopping by itself, and crashing.
	_ = os.WriteFile(s.a.boxFile("inside.json"), []byte(`{"Since":100,"Seen":160,"Doing":"looking in a bag"}`), 0o600)
	_ = os.WriteFile(s.a.boxFile("crash.txt"), []byte("fatal error: something\n\ngoroutine 1"), 0o600)
	s.a.openBox()
	if r := s.a.boxReport(); !strings.Contains(r, "MapDrop itself stopped") || !strings.Contains(r, "fatal error: something") {
		t.Error(r)
	}
}
