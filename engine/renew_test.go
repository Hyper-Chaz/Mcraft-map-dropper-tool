package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRenew puts a corrected version of a map where the first one stands. Only what differs may be touched, redstone that's
// at work isn't somebody's change, signs that stayed blank get their words, and all of it can be undone.
func TestRenew(t *testing.T) {
	draw := func(second bool) *Model {
		m := &Model{Name: "Mill", W: 40, H: 8, D: 40, V: newVolume()}
		set := func(x, y, z int32, n string, p map[string]any) { m.V.Set(x, y, z, m.V.Intern("minecraft:"+n, p)) }
		say := func(x, y, z int32, text string) {
			set(x, y, z, "standing_sign", map[string]any{"ground_sign_direction": int32(0)})
			m.Extras = append(m.Extras, Extra{X: x, Y: y, Z: z, Kind: "sign", Text: text})
		}
		for x := int32(0); x < 40; x++ {
			for z := int32(0); z < 40; z++ {
				set(x, 0, z, "grass_block", nil)
				if x > 9 && x < 30 && z > 9 && z < 30 {
					set(x, 1, z, "stone_bricks", nil)
					if x == 10 || x == 29 || z == 10 || z == 29 {
						for y := int32(2); y < 6; y++ {
							set(x, y, z, "spruce_planks", nil)
						}
					}
				}
			}
		}
		for x := int32(12); x < 28; x += 3 {
			set(x, 1, 20, "redstone_lamp", nil)
		}
		say(4, 1, 4, "Mill")
		say(20, 2, 15, "Mind the step")
		if second { // the fault put right, a word changed, and one more sign
			for z := int32(18); z < 22; z++ {
				set(10, 2, z, "air", nil)
				m.V.Set(10, 3, z, 0)
				m.V.Set(10, 2, z, 0)
			}
			set(9, 1, 20, "stone_bricks", nil)
			m.Extras[0].Text = "The old mill"
			say(32, 1, 20, "Way in")
		}
		return m
	}
	h := startHost(t)
	h.flatten(90)
	h.land = true
	before := h.copyBlocks()
	s := testStudio(t, h)
	one, two := s.shelve(t, draw(false), "Bedrock"), s.shelve(t, draw(true), "Bedrock")
	it := s.placed(t, one, -20, -20)
	if q := s.answer(t, answers{}); q != "" {
		t.Fatal(q)
	}
	first := h.count
	h.mu.Lock()
	h.signs = map[[3]int32]string{} // as before 0.15.1
	lit := 0
	for k, v := range h.blocks {
		if v == "minecraft:redstone_lamp" {
			h.blocks[k] = "minecraft:lit_redstone_lamp"
			lit++
		}
	}
	h.mu.Unlock()
	stood := h.copyBlocks()
	it.Src.ID = two.ID
	if err := s.measure(it); err != nil {
		t.Fatal(err)
	}
	if got := s.status(s.world(), it); got != "moved" {
		t.Fatal(got)
	}
	if q := s.answer(t, answers{}); q != "" {
		t.Fatal("nothing here needs asking about, but it asked: ", q)
	}
	t.Logf("%d commands at first, %d to update it, with %d lamps lit. %s", first, h.count-first, lit, s.world().Report.words())
	if h.count-first > 160 {
		t.Error("it built more than what differs")
	}
	if got := s.status(s.world(), it); got != "built" {
		t.Error("it's", got)
	}
	y := it.Built.Y - it.Base
	for _, e := range draw(true).Extras {
		if at := [3]int32{e.X - 20, e.Y + y, e.Z - 20}; h.signs[at] != e.Text {
			t.Errorf("the sign at %v says %q, not %q", at, h.signs[at], e.Text)
		}
	}
	v, _, err := s.compose(s.world(), it.box())
	if err != nil {
		t.Fatal(err)
	}
	wrong := 0
	for x := it.X; x < it.X+it.W; x++ {
		for z := it.Z; z < it.Z+it.D; z++ {
			for y := int32(-60); y < -45; y++ {
				want, got := v.States[v.At(x, y, z)].Name, plain(t, h.blocks[[3]int32{x, y, z}])
				if want == "minecraft:air" {
					want = ""
				}
				got, _, _ = strings.Cut(got, "[")
				if n := calm(State{Name: got}).Name; n != want && !(want == "" && n == "minecraft:") {
					if wrong++; wrong < 5 {
						t.Errorf("at %d %d %d there's %q, not %q", x, y, z, got, want)
					}
				}
			}
		}
	}
	s.undo(t)
	h.matches(t, "undone", stood)
	s.redo(t)
	s.away(it.ID)
	if q := s.answer(t, answers{}); q != "" {
		t.Log(q)
		s.answer(t, answers{Clear: true})
	}
	h.matches(t, "taken out", before)
}

// TestRenewFile does the same with two files.
func TestRenewFile(t *testing.T) {
	if os.Getenv("OLD") == "" {
		t.Skip("set OLD and NEW")
	}
	load := func(s *studio, f string) *Entry {
		b, err := os.ReadFile(f)
		if err == nil {
			err = os.WriteFile(filepath.Join(s.a.dir, incoming), b, 0o644)
		}
		if err == nil {
			err = s.importMap(filepath.Base(f), Area{Auto: true}, "")
		}
		if err != nil {
			t.Fatal(err)
		}
		s.a.say("")
		return s.lib[0]
	}
	up := func() (*fakeXbox, *studio) {
		h := startHost(t)
		h.flatten(230)
		h.land = true
		return h, testStudio(t, h)
	}
	h, s := up()
	a, b := load(s, os.Getenv("OLD")), load(s, os.Getenv("NEW"))
	it := s.placed(t, a, -160, -160)
	build := func(s *studio, h *fakeXbox, what string) {
		t0, c0 := time.Now(), h.count
		if q := s.answer(t, answers{}); q != "" {
			t.Fatal(q)
		}
		t.Logf("%s: %d commands, %.0f s. %s", what, h.count-c0, time.Since(t0).Seconds(), s.world().Report.words())
	}
	build(s, h, "the first")
	h.mu.Lock()
	h.signs = map[[3]int32]string{} // blank, as before 0.15.1
	for k, v := range h.blocks {    // and it's been ridden
		if v == "minecraft:redstone_lamp" {
			h.blocks[k] = "minecraft:lit_redstone_lamp"
		} else if strings.HasPrefix(v, "minecraft:unpowered_repeater") { // and these went in wrong
			h.blocks[k] = `minecraft:unpowered_repeater["locked"=false,"minecraft:cardinal_direction"="south","repeater_delay"=0]`
		}
	}
	h.mu.Unlock()
	it.Src.ID = b.ID
	if err := s.measure(it); err != nil {
		t.Fatal(err)
	}
	build(s, h, "the update")
	h2, s2 := up()
	s2.placed(t, load(s2, os.Getenv("NEW")), -160, -160)
	build(s2, h2, "built afresh")
	fresh := h2.copyBlocks()
	for _, m := range []map[[3]int32]string{fresh, h.blocks} { // lamps may be on or off
		for k, v := range m {
			if v == "minecraft:lit_redstone_lamp" {
				m[k] = "minecraft:redstone_lamp"
			}
		}
	}
	h.matches(t, "updated, against built afresh", fresh)
	for k, v := range h2.signs {
		if h.signs[k] != v {
			t.Errorf("the sign at %v says %q, not %q", k, h.signs[k], v)
		}
	}
	t.Log(len(h2.signs), "signs")
}
