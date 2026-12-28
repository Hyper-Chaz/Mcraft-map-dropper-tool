package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// flatten lays a real flat world under the simulated console, wide enough for the tests.
func (h *fakeXbox) flatten(n int32) {
	for x := -n; x <= n; x++ {
		for z := -n; z <= n; z++ {
			h.blocks[[3]int32{x, -64, z}] = `minecraft:bedrock["infiniburn_bit"=false]`
			h.blocks[[3]int32{x, -63, z}] = "minecraft:dirt"
			h.blocks[[3]int32{x, -62, z}] = "minecraft:dirt"
			h.blocks[[3]int32{x, -61, z}] = "minecraft:grass_block"
		}
	}
}

func testStudio(t *testing.T, h *fakeXbox) *studio {
	a := &app{dir: t.TempDir(), account: &Account{}, target: h.addr}
	a.studio = openStudio(a)
	joinTest(t, a)
	return a.studio
}

func joinTest(t *testing.T, a *app) {
	t.Helper()
	if a.finder == nil {
		f, err := newFinder(a.target)
		if err != nil {
			t.Fatal(err)
		}
		a.finder = f
	}
	for i := 0; i < 100 && len(a.finder.Hosts()) == 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	hs := a.finder.Hosts()
	if len(hs) == 0 {
		t.Fatal("no host")
	}
	b, err := join(context.Background(), a.finder, hs[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.bot, a.host = b, &hs[0]
	a.mu.Unlock()
}

func (s *studio) put(t *testing.T, src Source, x, z int32, rot int) *Item {
	t.Helper()
	w := s.world()
	it := &Item{ID: w.Next, Name: src.ID, Src: src, X: x, Z: z, Rot: rot}
	if err := s.measure(it); err != nil {
		t.Fatal(err)
	}
	w.Next++
	w.Items = append(w.Items, it)
	return it
}

// finish waits for a world build and returns the app's error, if any.
func (s *studio) wait(t *testing.T) string {
	t.Helper()
	for i := 0; i < 9000; i++ {
		s.mu.Lock()
		on := s.on
		s.mu.Unlock()
		if !on {
			time.Sleep(20 * time.Millisecond)
			s.a.mu.Lock()
			defer s.a.mu.Unlock()
			return s.a.err
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the build never ended")
	return ""
}

// compare checks every block in the world: inside the map's boxes it must match the plan, outside it must be as it was.
func (s *studio) compare(t *testing.T, h *fakeXbox, before map[[3]int32]string) {
	t.Helper()
	w := s.world()
	want := map[[3]int32]string{}
	for k, v := range before {
		want[k] = v
	}
	var boxes []Box
	for _, it := range w.Items {
		boxes = append(boxes, it.box())
	}
	for _, b := range boxes {
		v, _, err := s.compose(w, b)
		if err != nil {
			t.Fatal(err)
		}
		for x := b.X1; x <= b.X2; x++ {
			for z := b.Z1; z <= b.Z2; z++ {
				for y := w.base(b); y < 320; y++ {
					k := [3]int32{x, y, z}
					delete(want, k)
					if id := v.At(x, y, z); id != 0 && v.States[id].Pass != passSkip {
						want[k] = v.States[id].Name + v.States[id].Props
					}
				}
			}
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	wrong := 0
	for k, v := range want {
		if h.blocks[k] != v {
			if wrong++; wrong < 6 {
				t.Errorf("at %v want %q, got %q", k, v, h.blocks[k])
			}
		}
	}
	for k, v := range h.blocks {
		if _, ok := want[k]; !ok {
			if wrong++; wrong < 6 {
				t.Errorf("at %v there's a stray %q", k, v)
			}
		}
	}
	if len(h.bad) > 0 {
		t.Errorf("refused by the game's rules: %v", h.bad)
	}
	t.Logf("%d blocks compared, %d wrong, %d commands", len(want), wrong, h.count)
}

// TestWorld builds several things in one world, then moves, removes and adds, and checks that nothing else changes.
func TestWorld(t *testing.T) {
	h := startHost(t)
	h.flatten(230)
	h.perTick = 60
	for y := int32(-60); y < -50; y++ { // the player's own tower, which must survive everything
		h.blocks[[3]int32{-20, y, -20}] = "minecraft:gold_block"
	}
	before := map[[3]int32]string{}
	for k, v := range h.blocks {
		before[k] = v
	}
	s := testStudio(t, h)
	s.put(t, Source{Kind: "biome", ID: "forest", W: 96, D: 80}, 30, 20, 0)
	hill := s.put(t, Source{Kind: "preset", ID: "cottage", Size: 1}, 60, 45, 1)
	castle := s.put(t, Source{Kind: "preset", ID: "castle"}, -90, 10, 0)
	s.put(t, Source{Kind: "preset", ID: "pond"}, -30, 20, 2)
	if err := s.build(false, false); err != nil {
		t.Fatal(err)
	}
	if e := s.wait(t); e != "" || len(s.ask) > 0 {
		t.Fatal(e, s.ask)
	}
	s.compare(t, h, before)
	st := s.world()
	for _, it := range st.Items {
		if got := s.status(st, it); got != "built" {
			t.Errorf("%s is %s", it.Name, got)
		}
	}
	// Changing one thing only touches that thing.
	h.mu.Lock()
	n := h.count
	h.mu.Unlock()
	castle.X = -160
	hill.Rot = 2
	_ = s.measure(hill)
	st.Items = append(st.Items[:3], st.Items[4:]...) // the pond goes
	st.Gone = append(st.Gone, Box{-30, 20, -30 + 13, 20 + 11, -50})
	s.put(t, Source{Kind: "preset", ID: "lighthouse"}, -40, 90, 0)
	if err := s.buildAs(answers{Clear: true}); err != nil {
		t.Fatal(err)
	}
	if e := s.wait(t); e != "" || len(s.ask) > 0 {
		t.Fatal(e, s.ask)
	}
	s.compare(t, h, before)
	t.Logf("second round took %d commands", h.count-n)
}

// TestWorldAsks checks that the player's own builds are never built over without a yes.
func TestWorldAsks(t *testing.T) {
	h := startHost(t)
	h.flatten(60)
	before := map[[3]int32]string{}
	for k, v := range h.blocks {
		before[k] = v
	}
	h.blocks[[3]int32{6, -59, 6}] = "minecraft:diamond_block"
	s := testStudio(t, h)
	s.put(t, Source{Kind: "preset", ID: "cottage"}, 0, 0, 0)
	s.put(t, Source{Kind: "preset", ID: "well"}, 30, 30, 0)
	_ = s.build(false, false)
	if e := s.wait(t); e != "" || len(s.ask) != 1 || s.ask[0] != "cottage" {
		t.Fatalf("it should have asked about the cottage: %q %v", e, s.ask)
	}
	if h.blocks[[3]int32{6, -59, 6}] != "minecraft:diamond_block" || h.blocks[[3]int32{33, -60, 31}] != "" {
		t.Fatal("something was built before the player answered")
	}
	_ = s.build(true, false)
	if e := s.wait(t); e != "" {
		t.Fatal(e)
	}
	s.compare(t, h, before)
}

// TestWorldResume drops the connection partway, reopens the app from its files, and carries on.
func TestWorldResume(t *testing.T) {
	h := startHost(t)
	h.flatten(90)
	h.perTick = 40
	before := map[[3]int32]string{}
	for k, v := range h.blocks {
		before[k] = v
	}
	s := testStudio(t, h)
	version = "test"
	s.conf.Console = "switch" // the gentler pace
	if s.pace() == 0 {
		t.Fatal("Switch should build more gently")
	}
	s.saveConf()
	s.put(t, Source{Kind: "preset", ID: "pagoda"}, -50, -50, 3)
	s.put(t, Source{Kind: "preset", ID: "ship"}, 10, 10, 1)
	for _, after := range []int{120, 90, 200} {
		h.mu.Lock()
		h.dropAt = h.count + after
		h.mu.Unlock()
		_ = s.build(false, false)
		if e := s.wait(t); !strings.Contains(e, "Carry on") || !strings.Contains(e, "Switch") && !strings.Contains(s.a.voice(e), "Switch") {
			t.Fatalf("expected a dropped connection, got %q", e)
		}
		a := &app{dir: s.a.dir, account: &Account{}, target: h.addr}
		a.studio = openStudio(a)
		s = a.studio
		q := s.world().Queue
		if q == nil || q.At == 0 && q.Done == 0 {
			t.Fatalf("its place wasn't saved: %+v", q)
		}
		t.Logf("cut off and reopened in job %d at step %d, %.0f%% done", q.At+1, q.Done, q.share()*100)
		joinTest(t, a)
	}
	h.mu.Lock()
	h.dropAt = 0
	h.mu.Unlock()
	_ = s.build(false, false)
	if e := s.wait(t); e != "" {
		t.Fatal(e)
	}
	s.compare(t, h, before)
}

// TestEveryState sends each preset and biome's blocks past the game's own list of valid states.
func TestEveryState(t *testing.T) {
	names := vanilla(t)
	seen := 0
	check := func(m *Model, what string) {
		for _, st := range m.V.States[1:] {
			if st.Name == digName || st.Pass == passSkip {
				continue
			}
			want, ok := names[st.Name]
			if !ok {
				t.Errorf("%s uses %s, which isn't a block", what, st.Name)
			}
			for _, kv := range propRe.FindAllStringSubmatch(st.Props, -1) {
				if vals, ok := want[kv[1]]; !ok || !vals[kv[2]] {
					t.Errorf("%s: %s can't have %s", what, st.Name, kv[0])
				}
			}
			seen++
		}
	}
	for _, p := range presets {
		for size := range p.Sizes {
			for i, style := range p.Styles {
				for v := range p.V + 1 { // the first design of each, and its later ones
					m, err := makeSource(Source{Kind: "preset", ID: p.ID, Size: size, Style: style, V: v})
					if err != nil {
						t.Fatal(p.ID, err)
					}
					check(m.turned(i%4), p.ID)
				}
			}
		}
	}
	for _, b := range biomes {
		m, err := makeSource(Source{Kind: "biome", ID: b.ID, W: 80, D: 80})
		if err != nil {
			t.Fatal(b.ID, err)
		}
		check(m, b.ID)
	}
	t.Log(seen, "states checked")
}

// TestTurns checks that four quarter turns bring every state of every block back to where it started.
func TestTurns(t *testing.T) {
	names := vanilla(t)
	tt := turns()
	bad, all := 0, 0
	for from := range tt.exact {
		n, p, _ := strings.Cut(from, " ")
		s := State{Name: n, Props: p}
		all++
		for i := 0; i < 4; i++ {
			s = tt.turn(s)
			for _, kv := range propRe.FindAllStringSubmatch(s.Props, -1) {
				if !names[s.Name][kv[1]][kv[2]] {
					t.Fatalf("%s turned into something invalid: %s", from, s.Props)
				}
			}
		}
		if s.Props != p {
			if bad++; bad < 8 {
				t.Errorf("%s came back as %s", from, s.Props)
			}
		}
	}
	t.Log(all, "states turned,", bad, "wrong")
}

func TestExport(t *testing.T) {
	a := &app{dir: t.TempDir(), account: &Account{}}
	a.studio = openStudio(a)
	src := Source{Kind: "preset", ID: "castle"}
	f, _, err := a.studio.export("item", src)
	if err != nil {
		t.Fatal(err)
	}
	v, err := LoadMap(filepath.Join(a.dir, f), f, t.TempDir(), Area{}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	m, _ := makeSource(src)
	wrong, n := 0, 0
	for z := int32(0); z < m.D; z++ {
		for x := int32(0); x < m.W; x++ {
			for y := m.Ground + 1; y < m.H; y++ {
				w, g := m.V.States[m.V.At(x, y, z)], v.States[v.At(x, y-m.Ground-61, z)]
				if w.Name == digName {
					w = State{Name: "minecraft:air"}
				}
				if n++; w.Name != g.Name || w.Props != g.Props {
					if wrong++; wrong < 5 {
						t.Errorf("%d,%d,%d saved %v, read back %v", x, y, z, w, g)
					}
				}
			}
		}
	}
	st, _ := os.Stat(filepath.Join(a.dir, f))
	t.Log(n, "blocks read back,", wrong, "wrong,", st.Size()/1024, "KB")
}

// TestImports puts a real Java map and the farm in the library, side by side in one world, and builds both.
func TestImports(t *testing.T) {
	h := startHost(t)
	h.flatten(300)
	before := map[[3]int32]string{}
	for k, v := range h.blocks {
		before[k] = v
	}
	s := testStudio(t, h)
	x := int32(-280)
	for _, f := range []string{zipJava(t, "1.20.6"), "../samples/farm.zip"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Skip(err)
		}
		_ = os.WriteFile(filepath.Join(s.a.dir, incoming), b, 0o644)
		a := Area{CX: 0, CZ: 0, Radius: 4}
		if strings.Contains(f, "Farm") {
			a = Area{Auto: true}
		}
		if err := s.importMap(filepath.Base(f), a, ""); err != nil {
			t.Fatal(err)
		}
		s.a.say("") // the app clears this itself when an import ends
		e := s.lib[0]
		it := s.put(t, Source{Kind: "lib", ID: e.ID}, x, -60, 0)
		t.Logf("%s: %d by %d by %d, ground layer %d, sits at Y %d", e.Name, e.W, e.H, e.D, e.Ground, s.level(s.world(), it))
		x += it.W + 6
	}
	if err := s.build(false, false); err != nil {
		t.Fatal(err)
	}
	if e := s.wait(t); e != "" || len(s.ask) > 0 {
		t.Fatal(e, s.ask)
	}
	s.compare(t, h, before)
}
