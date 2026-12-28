package main

import (
	"slices"
	"strings"
	"testing"
)

// TestWild checks natural land: water stays in its banks, nothing floats or falls, plants stand on soil they can grow
// on, it comes out the same in pieces as whole, and its heights are right for buildings to stand on.
func TestWild(t *testing.T) {
	for _, bi := range biomes {
		if bi.wild == nil {
			continue
		}
		for _, s := range []Source{{W: 150, D: 130, Seed: 2}, {W: 288, D: 208, Seed: 5, Hills: 1.8}} {
			s.Kind, s.ID = "biome", bi.ID
			m, err := makeSource(s)
			if err != nil {
				t.Fatal(err)
			}
			if m.V == nil {
				w, err := m.src(0, 0, m.W-1, m.D-1)
				if err != nil {
					t.Fatal(err)
				}
				wrong, n := 0, 0
				for x := int32(0); x < m.W; x += 72 {
					for z := int32(0); z < m.D; z += 104 {
						p, _ := m.src(x, z, x+71, z+103)
						for X := x; X < x+72; X++ {
							for Z := z; Z < z+104; Z++ {
								for y := int32(0); y < m.H; y++ {
									a, b := w.V.States[w.V.At(X, y, Z)], p.V.States[p.V.At(X, y, Z)]
									if n++; a.Name != b.Name || a.Props != b.Props {
										wrong++
									}
								}
							}
						}
					}
				}
				if wrong > n/20000 {
					t.Errorf("%s: %d of %d blocks differ when it's laid in pieces", bi.ID, wrong, n)
				}
				off := 0
				for i, h := range m.Heights { // the ground is where the heights say, though roots and trunks may cover it
					x, z := int32(i)%m.W, int32(i)/m.W
					if l := lookOf(w.V.States[w.V.At(x, h, z)]); !groundBlock(l) && !strings.HasSuffix(l.Name, "_log") && !strings.HasSuffix(l.Name, "_wood") {
						if off++; off == 1 {
							t.Logf("%s: %s at %d,%d,%d", bi.ID, l.Name, x, h, z)
						}
					}
				}
				if off > 0 {
					t.Errorf("%s: %d of %d heights are off", bi.ID, off, len(m.Heights))
				}
				m.V = w.V
			}
			for n := range m.V.Unknown {
				t.Errorf("%s uses %s", bi.ID, n)
			}
			bad := slices.DeleteFunc(inspect(m), func(f string) bool {
				return strings.Contains(f, "of floor")
			})
			kinds := map[string]int{}
			for _, f := range bad {
				kinds[strings.Fields(f)[0]]++
			}
			t.Logf("%s %dx%d, %d high: %v", bi.ID, m.W, m.D, m.H, kinds)
			if len(bad) > 0 {
				t.Errorf("%s: %d faults\n   %s", bi.ID, len(bad), strings.Join(bad[:min(8, len(bad))], "\n   "))
			}
		}
	}
}

// TestGallery builds some of the newer pieces on the pretend console and compares every block.
func TestGallery(t *testing.T) {
	h := startHost(t)
	h.flatten(240)
	h.perTick = 60
	before := map[[3]int32]string{}
	for k, v := range h.blocks {
		before[k] = v
	}
	s := testStudio(t, h)
	s.put(t, Source{Kind: "biome", ID: "river_valley", W: 176, D: 144}, -200, -200, 0)
	s.put(t, Source{Kind: "preset", ID: "tavern"}, -120, -150, 1)
	s.put(t, Source{Kind: "preset", ID: "station"}, 20, -120, 2)
	s.put(t, Source{Kind: "preset", ID: "burrow"}, -60, 20, 3)
	s.put(t, Source{Kind: "preset", ID: "jetty"}, 20, 40, 0)
	s.put(t, Source{Kind: "preset", ID: "statue"}, 60, 40, 1)
	s.put(t, Source{Kind: "preset", ID: "wizard_tower"}, 100, 40, 0)
	s.put(t, Source{Kind: "preset", ID: "glasshouse"}, 150, 40, 1)
	house := s.put(t, Source{Kind: "preset", ID: "treehouse", Size: 2}, 40, 120, 0)
	if err := s.build(false, false); err != nil {
		t.Fatal(err)
	}
	if e := s.wait(t); e != "" {
		t.Fatal(e)
	}
	s.compare(t, h, before)
	// swap a tree house of the old design for the new one, as the app's button does
	house.Src.V = 1
	if err := s.measure(house); err != nil {
		t.Fatal(err)
	}
	if err := s.build(true, false); err != nil { // the land can't be read here, so it would ask first
		t.Fatal(err)
	}
	if e := s.wait(t); e != "" {
		t.Fatal(e)
	}
	s.compare(t, h, before)
}
