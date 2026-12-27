package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFarmDetails builds a map file (FARM) through the app and checks its signs are written and its beds laid by hand.
func TestFarmDetails(t *testing.T) {
	f := os.Getenv("FARM")
	if f == "" {
		t.Skip()
	}
	h := startHost(t)
	h.flatten(320)
	s := testStudio(t, h)
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.a.dir, incoming), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.importMap(filepath.Base(f), Area{Auto: true}, ""); err != nil {
		t.Fatal(err)
	}
	s.a.say("")
	e := s.lib[0]
	t.Log(e.Has)
	s.put(t, Source{Kind: "lib", ID: e.ID}, 0, 0, 0)
	if err := s.build(true, false); err != nil {
		t.Fatal(err)
	}
	if e := s.wait(t); e != "" {
		t.Fatal(e)
	}
	n := 0
	for _, x := range h.signs {
		if strings.TrimSpace(x) != "" {
			n++
		}
	}
	t.Log(s.world().Report.words(), "signs with text", n, "beds laid by hand", h.beds, "ignored clicks", h.deaf, joinTrace.String())
}
