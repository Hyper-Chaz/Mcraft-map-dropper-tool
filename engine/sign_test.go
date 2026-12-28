package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestSignsByHand writes on standing and wall signs of several woods on consoles that won't open a sign that's already up,
// and that don't tell whoever wrote on it. It also checks that signs are done as each section of a build is finished.
func TestSignsByHand(t *testing.T) {
	for _, c := range []struct {
		name        string
		stuck, hush bool
	}{{"the usual way", false, false}, {"not told", false, true}, {"put up by hand", true, true}} {
		t.Run(c.name, func(t *testing.T) {
			h := startHost(t)
			h.flatten(120)
			h.land, h.stuck, h.hush = true, c.stuck, c.hush
			before := h.copyBlocks()
			s := testStudio(t, h)
			m := &Model{W: 40, H: 6, D: 12, V: newVolume()}
			say := map[[3]int32]string{}
			for x := int32(0); x < m.W; x++ {
				for z := int32(0); z < m.D; z++ {
					m.V.Set(x, 0, z, m.V.Intern("minecraft:grass_block", nil))
				}
			}
			add := func(x, y, z int32, block, prop string, n int32, text string) {
				m.V.Set(x, y, z, m.V.Intern("minecraft:"+block, map[string]any{prop: n}))
				m.Extras = append(m.Extras, Extra{X: x, Y: y, Z: z, Kind: "sign", Text: text})
				say[[3]int32{x, y, z}] = text
			}
			for i := int32(0); i < 8; i++ {
				add(2+i*4, 1, 2, []string{"", "spruce_", "darkoak_", "cherry_"}[i%4]+"standing_sign", "ground_sign_direction", i*2+1, fmt.Sprintf("Post %d", i))
			}
			for i, f := range [][3]int32{{2, 0, -1}, {3, 0, 1}, {4, -1, 0}, {5, 1, 0}} { // one on each side of a pillar
				x, z := int32(20), int32(7)
				m.V.Set(x, 1, z, m.V.Intern("minecraft:stone_bricks", nil))
				add(x+f[1], 1, z+f[2], "wall_sign", "facing_direction", f[0], fmt.Sprintf("Wall %d", i))
			}
			e, err := s.keep(m, "design", "Signs", nil)
			if err != nil {
				t.Fatal(err)
			}
			it := s.put(t, Source{Kind: "lib", ID: e.ID}, -20, -20, 0)
			it.Fit = -1
			s.do(t, false)
			t.Log(s.world().Report.words())
			s.compare(t, h, before)
			good := 0
			for k, want := range say {
				at := [3]int32{k[0] - 20, k[1] - 61, k[2] - 20}
				if got := h.signs[at]; got != want {
					t.Errorf("the sign at %v says %q, not %q", at, got, want)
				} else {
					good++
				}
			}
			t.Log(good, "signs right of", len(say), "with", h.deaf, "taps ignored")
		})
	}
}

// TestSignsStopped stops a long build once its first section is done. Its signs are written by then. The rest can be asked
// for afterwards, and signs that were never put up don't appear from nowhere.
func TestSignsStopped(t *testing.T) {
	h := startHost(t)
	h.flatten(330)
	h.land = true
	s := testStudio(t, h)
	m := &Model{W: 600, H: 6, D: 20, V: newVolume()}
	for x := int32(0); x < m.W; x++ {
		for z := int32(0); z < m.D; z++ {
			m.V.Set(x, 0, z, m.V.Intern("minecraft:grass_block", nil))
			if z == 9 {
				m.V.Set(x, 1, z, m.V.Intern([]string{"minecraft:stone_bricks", "minecraft:oak_planks"}[x&1], nil)) // something to take a while
			}
		}
	}
	for i := int32(0); i < 12; i++ {
		x := 20 + i*50
		m.V.Set(x, 1, 5, m.V.Intern("minecraft:standing_sign", map[string]any{"ground_sign_direction": int32(4)}))
		m.Extras = append(m.Extras, Extra{X: x, Y: 1, Z: 5, Kind: "sign", Text: "Mile"})
	}
	e, err := s.keep(m, "design", "Road", nil)
	if err != nil {
		t.Fatal(err)
	}
	it := s.put(t, Source{Kind: "lib", ID: e.ID}, -300, -10, 0)
	it.Fit = -1
	if err := s.build(false, false); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6000; i++ {
		s.mu.Lock()
		q := s.world().Queue
		far := q != nil && len(q.Tended) > 0 && q.Tended[0]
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
	_ = s.stopHere()
	up := func() (n int) {
		h.mu.Lock()
		defer h.mu.Unlock()
		for _, b := range h.blocks {
			if strings.Contains(b, "_sign") {
				n++
			}
		}
		return
	}
	first, stood := len(h.signs), up()
	if first == 0 || first == 12 || s.status(s.world(), it) != "part" {
		t.Fatal(first, "signs written of", stood, "up;", s.status(s.world(), it))
	}
	t.Log(first, "signs written of", stood, "up")
	s.mu.Lock()
	s.keepIt(s.world(), it.ID, 0)
	s.mu.Unlock()
	if err := s.detailsOnly(it.ID); err != nil {
		t.Fatal(err)
	}
	_ = s.build(true, false)
	if e := s.wait(t); e != "" {
		t.Fatal(e)
	}
	if len(h.signs) != stood || up() != stood {
		t.Error(len(h.signs), "written,", up(), "up, and there should be", stood)
	}
	t.Log(s.world().Report.words(), s.world().Items[0].Tidy)
}
