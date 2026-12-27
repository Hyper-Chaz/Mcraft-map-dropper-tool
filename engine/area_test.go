package main

import (
	"fmt"
	"strings"
	"testing"
)

func (s *studio) tool(t *testing.T, q areaAsk) string {
	t.Helper()
	if err := s.area(q); err != nil {
		t.Fatal(q.Do, err)
	}
	if e := s.wait(t); e != "" {
		t.Fatal(q.Do, e)
	}
	if s.did == nil {
		return ""
	}
	t.Log(q.Do+":", s.did.Text)
	return s.did.Undo
}

// hamlet is natural land with a small house, a sign, a pot, a chest and a wall.
func (h *fakeXbox) hamlet(t *testing.T) (floor int32) {
	h.hills(t, 70)
	floor = 130
	for ; !strings.Contains(h.blocks[[3]int32{0, floor, 0}], "grass_block") && !strings.Contains(h.blocks[[3]int32{0, floor, 0}], "podzol") && floor > 50; floor-- {
	}
	put := func(x, y, z int32, b string) { h.blocks[[3]int32{x, y, z}] = plain(t, b) }
	for x := int32(-5); x <= 5; x++ {
		for z := int32(-4); z <= 4; z++ {
			for y := floor + 1; y <= floor+7; y++ {
				delete(h.blocks, [3]int32{x, y, z})
			}
			put(x, floor, z, "minecraft:cobblestone")
			for y := floor + 1; y <= floor+4; y++ {
				if x == -5 || x == 5 || z == -4 || z == 4 {
					put(x, y, z, "minecraft:stone")
				}
			}
			put(x, floor+5, z, "minecraft:spruce_planks")
		}
	}
	for x := int32(-5); x <= 5; x++ {
		put(x, floor+6, 4, `minecraft:spruce_stairs["upside_down_bit"=false,"weirdo_direction"=3]`)
	}
	put(0, floor+1, 0, `minecraft:standing_sign["ground_sign_direction"=4]`)
	put(1, floor+1, 0, "minecraft:flower_pot")
	put(2, floor+1, 0, `minecraft:chest["minecraft:cardinal_direction"="north"]`)
	put(0, floor+4, 1, `minecraft:lantern["hanging"=true]`)
	h.signs[[3]int32{0, floor + 1, 0}], h.pots[[3]int32{1, floor + 1, 0}] = "Home", "poppy"
	return
}

// TestArea uses every tool on natural land with a house on it, and takes each one back.
func TestArea(t *testing.T) {
	h := startHost(t)
	y := h.hamlet(t)
	before := h.copyBlocks()
	s := testStudio(t, h)
	b := areaAsk{X1: -20, Z1: -18, X2: 24, Z2: 21}
	do := func(q areaAsk) areaAsk { q.X1, q.Z1, q.X2, q.Z2 = b.X1, b.Z1, b.X2, b.Z2; return q }
	same := func(what string, was map[[3]int32]string) {
		t.Helper()
		h.matches(t, what, was)
		if h.signs[[3]int32{0, y + 1, 0}] != "Home" || h.pots[[3]int32{1, y + 1, 0}] != "poppy" {
			t.Error(what, "lost the sign or the pot:", h.signs, h.pots)
		}
	}
	s.tool(t, do(areaAsk{Do: "save", Name: "Hamlet"}))
	same("saving changes nothing", before)
	for _, q := range []areaAsk{{Do: "clear", Y: y}, {Do: "flatten", Y: y - 2, Fill: true}, {Do: "flatten", Y: y + 3, Fill: true}, {Do: "trees", Plants: true}, {Do: "fill", Block: "glass", How: "hollow", Y1: y, Y2: y + 9}, {Do: "fill", Block: "water", How: "gaps", Y1: y, Y2: y + 2},
		{Do: "replace", From: "spruce_stairs", Block: "oak_stairs"}, {Do: "replace", From: "stone", Block: "air"}} {
		undo := s.tool(t, do(q))
		if undo == "" {
			t.Fatal("nothing to undo")
		}
		after := h.copyBlocks()
		n, out := 0, 0
		for k, v := range before {
			if after[k] != v {
				if n++; k[0] < b.X1-10 || k[0] > b.X2+10 || k[2] < b.Z1-10 || k[2] > b.Z2+10 || q.Do != "trees" && (k[0] < b.X1 || k[0] > b.X2 || k[2] < b.Z1 || k[2] > b.Z2) {
					out++
				}
			}
		}
		if n == 0 || out > 0 {
			t.Errorf("%s changed %d blocks, %d of them outside the area", q.Do, n, out)
		}
		check(t, h, q, b, y)
		lose := func(now map[[3]int32]string) { // what's written goes with its block
			h.mu.Lock()
			for k := range h.signs {
				if now[k] != before[k] {
					delete(h.signs, k)
				}
			}
			for k := range h.pots {
				if now[k] != before[k] {
					delete(h.pots, k)
				}
			}
			h.mu.Unlock()
		}
		lose(after)
		redo := s.tool(t, areaAsk{Do: "undo", ID: undo})
		same("undoing "+q.Do, before)
		if q.Do == "flatten" && q.Y == y+3 { // undo can be undone
			undo = s.tool(t, areaAsk{Do: "undo", ID: redo})
			h.matches(t, "doing it again", after)
			lose(after)
			s.tool(t, areaAsk{Do: "undo", ID: undo})
			same("undoing it again", before)
		}
	}

	// A creeper calls: wreck the house, and put the saved copy back after reopening the app.
	h.mu.Lock()
	for k := range before {
		if d := k[0]*k[0] + k[2]*k[2] + (k[1]-y)*(k[1]-y); d < 90 {
			delete(h.blocks, k)
		}
	}
	h.blocks[[3]int32{-30, y + 12, 0}] = "minecraft:gold_block" // outside the area
	h.signs, h.pots = map[[3]int32]string{}, map[[3]int32]string{}
	h.mu.Unlock()
	before[[3]int32{-30, y + 12, 0}] = "minecraft:gold_block"
	_, undos := s.shotList()
	t.Log(len(undos), "changes can still be undone")
	a := &app{dir: s.a.dir, account: &Account{}, target: h.addr}
	a.studio = openStudio(a)
	s = a.studio
	joinTest(t, a)
	saves, _ := s.shotList()
	if len(saves) != 1 || saves[0].Name != "Hamlet" {
		t.Fatal("the saved area is gone:", saves)
	}
	s.tool(t, areaAsk{Do: "restore", ID: saves[0].ID})
	same("after the creeper", before)

	// What's in it, for choosing a block to swap.
	v, err := s.lookAtArea(t.Context(), do(areaAsk{}))
	if err != nil || v["chests"] != 1 || v["made"] != true || v["trees"].(int) < 3 {
		t.Error("looking at the area:", err, v["ground"], v["top"], v["chests"], v["trees"], v["made"])
	}
	t.Log("ground", v["ground"], "top", v["top"], v["trees"], "trees", fmt.Sprint(v["blocks"])[:160])
	if err := s.area(areaAsk{Do: "clear", X2: 400}); err == nil {
		t.Error("too big should be refused")
	}
}

func check(t *testing.T, h *fakeXbox, q, b areaAsk, y int32) {
	t.Helper()
	bad := 0
	for x := b.X1; x <= b.X2; x++ {
		for z := b.Z1; z <= b.Z2; z++ {
			at := func(y int32) string { return h.blocks[[3]int32{x, y, z}] }
			switch q.Do {
			case "clear", "flatten":
				for h := q.Y + 1; h < q.Y+60; h++ {
					if at(h) != "" {
						bad++
					}
				}
				if q.Fill && at(q.Y) == "" {
					bad++
				}
			case "trees":
				for h := y - 20; h < y+60; h++ {
					if s := at(h); strings.Contains(s, "_log") || strings.Contains(s, "short_grass") {
						if bad++; bad < 8 {
							t.Log("left", x, h, z, s, "under it", at(h-1), "over it", at(h+1))
						}
					}
				}
			case "replace":
				for h := y - 5; h < y+20; h++ {
					if s, _, _ := strings.Cut(at(h), "["); s == "minecraft:"+q.From {
						bad++
					}
				}
			}
		}
	}
	if q.Do == "trees" && bad < 8 { // branches of trees that stand outside the area, and a stump under the house
		return
	}
	if bad > 0 {
		t.Errorf("%s left %d blocks it shouldn't have", q.Do, bad)
	}
}

// TestCopy copies the house and builds it again somewhere else.
func TestCopy(t *testing.T) {
	h := startHost(t)
	y := h.hamlet(t)
	h.flatten(0)
	s := testStudio(t, h)
	for _, bare := range []bool{true, false} {
		s.tool(t, areaAsk{Do: "copy", X1: -9, Z1: -8, X2: 9, Z2: 8, Name: "House", Bare: bare})
		e := s.lib[0]
		m, err := s.model(Source{Kind: "lib", ID: e.ID}, 0)
		if err != nil {
			t.Fatal(err)
		}
		wrong, n, floor := 0, 0, int32(0)
		var ox, oz int32
		for _, e := range m.Extras {
			if e.Kind == "sign" { // it stands in the middle, one above the floor
				ox, floor, oz = -e.X, e.Y-1, -e.Z
			}
		}
		for x := int32(-5); x <= 5; x++ {
			for z := int32(-4); z <= 4; z++ {
				for up := int32(1); up <= 7; up++ {
					n++
					st := m.V.States[m.V.At(x-ox, floor+up, z-oz)]
					got, want := st.Name+st.Props, h.blocks[[3]int32{x, y + up, z}]
					if got == "minecraft:air" {
						got = ""
					}
					if got != want {
						if wrong++; wrong < 4 {
							t.Logf("%d %d %d is %q, not %q", x, up, z, got, want)
						}
					}
				}
			}
		}
		t.Logf("bare %v: %d by %d, %d high, ground at %d, floor at %d, %d details, %d of %d wrong", bare, e.W, e.D, e.H, e.Ground, floor, len(m.Extras), wrong, n)
		if wrong > 0 || len(m.Extras) != 2 || bare && (e.W > 13 || e.D > 11) { // a boulder may be leaning on it
			t.Error("the copy isn't right")
		}
	}
}
