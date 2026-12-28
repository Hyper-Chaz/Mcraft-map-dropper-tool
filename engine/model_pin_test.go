package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

// fingerprint sums up every block of a model. buried leaves out rock that can't be seen, which 0.5 simplified on purpose.
func (m *Model) fingerprint(buried bool) string {
	h := sha256.New()
	fmt.Fprint(h, m.W, m.H, m.D, m.Ground, m.Blend, m.Terrain)
	solid := make([]bool, len(m.V.States))
	for i, s := range m.V.States {
		l := lookOf(s)
		solid[i] = i > 0 && l.Shape == shCube && !l.Clear
	}
	for y := int32(0); y < m.H; y++ {
		for z := int32(0); z < m.D; z++ {
			for x := int32(0); x < m.W; x++ {
				id := m.V.At(x, y, z)
				if id == 0 {
					continue
				}
				rock := func(x, y, z int32) bool {
					if y < 0 || (x < 0 || z < 0 || x >= m.W || z >= m.D) && y <= m.Ground {
						return true // the flat world itself
					}
					return solid[m.V.At(x, y, z)]
				}
				if !buried && solid[id] && rock(x, y+1, z) && rock(x, y-1, z) && rock(x-1, y, z) && rock(x+1, y, z) && rock(x, y, z-1) && rock(x, y, z+1) {
					fmt.Fprint(h, x, y, z, "buried")
					continue
				}
				fmt.Fprint(h, x, y, z, m.V.States[id].Name, m.V.States[id].Props)
			}
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)[:8])
}

// TestModelPin checks that ready-made builds and biomes come out exactly as they did in 0.4, as worlds already hold them.
// Three were changed on purpose in 0.5: the castle (tower doors), the townhouse and the arena (lanterns).
func TestModelPin(t *testing.T) {
	var out strings.Builder
	add := func(s Source) {
		m, err := makeSource(s)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&out, "%s %d %s %dx%d %g %d: %s\n", s.ID, s.Size, s.Style, s.W, s.D, s.Hills, s.Seed, m.fingerprint(false))
	}
	for _, p := range presets {
		add(Source{Kind: "preset", ID: p.ID, Size: len(p.Sizes) - 1, Style: p.Styles[len(p.Styles)-1]})
	}
	for _, b := range biomes {
		add(Source{Kind: "biome", ID: b.ID, W: 96, D: 96, Hills: 1, Seed: 1})
		add(Source{Kind: "biome", ID: b.ID, W: 160, D: 48, Hills: 2.1, Seed: 5})
	}
	add(Source{Kind: "biome", ID: "mountains", W: 256, D: 256, Hills: 1, Seed: 2})
	want, err := os.ReadFile("testdata/models-0.4.txt")
	if err != nil {
		_ = os.WriteFile("testdata/models-0.4.txt", []byte(out.String()), 0o644)
		t.Skip("fingerprints written")
	}
	got := map[string]string{}
	for _, l := range strings.Split(out.String(), "\n") {
		k, v, _ := strings.Cut(l, ": ")
		got[k] = v
	}
	for _, l := range strings.Split(strings.TrimSpace(string(want)), "\n") {
		if k, v, _ := strings.Cut(l, ": "); got[k] != v {
			t.Errorf("%s was %s, now %s", k, v, got[k])
		}
	}
}
