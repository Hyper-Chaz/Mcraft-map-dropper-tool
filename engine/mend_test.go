package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// manyDoors is a street of double and single doors, with a tall plant beside each, on a stone floor.
func manyDoors(t *testing.T) *Model {
	t.Helper()
	parts := `{"op":"box","from":[0,0,0],"to":[79,0,40],"block":"stone_bricks"}`
	for x := 1; x < 78; x += 5 {
		for z := 2; z < 40; z += 6 {
			parts += fmt.Sprintf(`,{"op":"door","at":[%d,1,%d],"facing":"south","block":"dark_oak","width":2},{"op":"door","at":[%d,1,%d],"facing":"east","block":"spruce"}`, x, z, x+3, z+2)
		}
	}
	d, err := parseDesign(`{"name":"Doors","parts":[` + parts + `]}`)
	if err != nil {
		t.Fatal(err)
	}
	m, err := d.Build().finish()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestRefusedDoors builds many doors on a console where the bottom half of a door doesn't last a tick without its top.
func TestRefusedDoors(t *testing.T) {
	h := startHost(t)
	h.flatten(100)
	h.strict = true
	before := map[[3]int32]string{}
	for k, v := range h.blocks {
		before[k] = v
	}
	s := testStudio(t, h)
	s.conf.Console = "xbox"
	e, err := s.keep(manyDoors(t), "design", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	s.put(t, Source{Kind: "lib", ID: e.ID}, 0, 0, 0)
	if err := s.build(false, false); err != nil {
		t.Fatal(err)
	}
	if e := s.wait(t); e != "" || len(s.ask) > 0 {
		t.Fatal(e, s.ask)
	}
	t.Logf("%d halves fell, %d steps reported as refused: %.2v", h.popped, s.prog.Failed, s.prog.Samples)
	s.compare(t, h, before)
	if s.prog.Failed > 0 {
		t.Error("steps were left refused")
	}
}

// TestRefusedMany is the same with a console so slow that dozens of doors fall, more than the list of refused steps holds.
func TestRefusedMany(t *testing.T) {
	h := startHost(t)
	h.flatten(100)
	h.strict, h.perTick = true, 5
	before := map[[3]int32]string{}
	for k, v := range h.blocks {
		before[k] = v
	}
	s := testStudio(t, h)
	s.conf.Console = "xbox"
	e, err := s.keep(manyDoors(t), "design", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	s.put(t, Source{Kind: "lib", ID: e.ID}, 0, 0, 0)
	_ = s.build(false, false)
	if e := s.wait(t); e != "" || len(s.ask) > 0 {
		t.Fatal(e, s.ask)
	}
	t.Logf("%d halves fell, %d steps left refused: %v", h.popped, s.prog.Failed, s.prog.Samples)
	if h.popped < 13 {
		t.Error("too few fell for this to test anything")
	}
	s.compare(t, h, before)
	if s.prog.Failed > 0 {
		t.Error("steps were left refused")
	}
}

// TestRefusedOneMap checks the original one-map screen, and that something the game really won't place stays on the list.
func TestRefusedOneMap(t *testing.T) {
	h := startHost(t)
	h.strict = true
	h.never = [3]int32{1, -59, 2}
	a := &app{dir: t.TempDir(), account: &Account{}, target: h.addr}
	m := manyDoors(t)
	p, err := makePlan(m.V, Options{Clear: true}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	joinTest(t, a)
	a.plan, a.vol = p, m.V
	if err := a.build([3]int32{0, -61, 0}, false); err != nil {
		t.Fatal(err)
	}
	for on := true; on; time.Sleep(50 * time.Millisecond) {
		a.mu.Lock()
		on = a.running
		a.mu.Unlock()
	}
	t.Logf("%d halves fell, left: %d %q, done %v %q, phase %q", h.popped, a.prog.Failed, a.prog.Samples, a.done, a.err, a.prog.Phase)
	if !a.done || a.err != "" || a.prog.Failed != 1 || len(a.prog.Samples) != 1 || !strings.Contains(a.prog.Samples[0], "/setblock 1 -59 2 ") {
		t.Error("only the one door that can't be placed should be left")
	}
	missing := 0
	for x := int32(0); x < m.W; x++ {
		for z := int32(0); z < m.D; z++ {
			for y := int32(0); y < m.H; y++ {
				if st := m.V.States[m.V.At(x, y, z)]; strings.HasSuffix(st.Name, "_door") && !strings.HasPrefix(h.blocks[[3]int32{x, y - 61, z}], st.Name) {
					missing++
				}
			}
		}
	}
	if missing != 2 {
		t.Errorf("%d door halves are missing, expected the 2 of that one door", missing)
	}
}

// TestRefusedLines reads refused steps as the app lists them.
func TestRefusedLines(t *testing.T) {
	r, ok := again(`/setblock -101 -59 -49 dark_oak_door ["door_hinge_bit"=false,"minecraft:cardinal_direction"="east","open_bit"=false,"upper_block_bit"=true]`)
	if !ok || len(r.cmds) != 2 || r.cmds[0] != `/setblock -101 -60 -49 dark_oak_door ["door_hinge_bit"=false,"minecraft:cardinal_direction"="east","open_bit"=false,"upper_block_bit"=false]` || r.x != -101 || r.z != -49 {
		t.Errorf("%+v", r)
	}
	if r, ok := again("/setblock 4 5 6 torch"); !ok || len(r.cmds) != 1 {
		t.Errorf("%+v", r)
	}
	if _, ok := again("/fill 1 2 3 4 5 6 stone"); ok {
		t.Error("a fill can't be done over: it would paint over what came after it")
	}
}
