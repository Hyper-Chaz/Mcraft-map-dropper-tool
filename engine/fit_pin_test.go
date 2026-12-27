package main

import (
	"fmt"
	"os"
	"testing"
)

// TestFitPin prints a fingerprint of how builds are blended in, for a range of land, heights and turns.
func TestFitPin(t *testing.T) {
	out := ""
	for _, land := range []string{"dark_forest", "forest", "jungle", "taiga", "snowy_taiga", "swamp", "desert", "mountains", "mushroom", "crimson", "badlands", "plains"} {
		for i, id := range []string{"castle", "cottage", "lighthouse"} {
			a := &app{dir: t.TempDir(), account: &Account{}}
			a.studio = openStudio(a)
			s := a.studio
			s.put(t, Source{Kind: "biome", ID: land, W: 144, D: 144, Hills: 1.3}, -72, -72, 0)
			it := s.put(t, Source{Kind: "preset", ID: id}, int32(-20+i*7), int32(-18+i*5), i)
			it.Fit, it.Lift = 1, int32(i*4-2)
			p, err := s.patch(s.world(), it)
			if err != nil {
				t.Fatal(err)
			}
			out += fmt.Sprintf("%s %s %d %x\n", land, id, p.n, p.hash)
		}
	}
	if want, err := os.ReadFile("testdata/fits.txt"); err != nil || string(want) != out {
		t.Errorf("blending has changed:\n%s\nwas\n%s", out, want)
		_ = os.WriteFile("/tmp/fits.txt", []byte(out), 0o644)
	}
}
