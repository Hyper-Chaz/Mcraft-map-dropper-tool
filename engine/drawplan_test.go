package main

import (
	"encoding/json"
	"math"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func (s *studio) drawing(t *testing.T, q any) map[string]any {
	t.Helper()
	b, _ := json.Marshal(q)
	w := httptest.NewRecorder()
	s.drawPost(w, httptest.NewRequest("POST", "/w/draw", strings.NewReader(string(b))))
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestDrawPlan draws on a plan with no console, then joins one and builds what was drawn.
func TestDrawPlan(t *testing.T) {
	h := startHost(t)
	h.flatten(120)
	h.land = true
	before := h.copyBlocks()
	s := testStudio(t, h)
	a, bot := s.a, s.a.bot
	a.mu.Lock()
	a.bot = nil // not joined
	a.mu.Unlock()

	w := s.world()
	plan, _ := json.Marshal(w.Items)
	line := func(x0, z0, x1, z1, bend float64) [][2]float64 {
		return wiggle(40, func(u float64) (float64, float64) { return x0 + (x1-x0)*u, z0 + (z1-z0)*u + bend*math.Sin(u*5) })
	}
	asks := []drawAsk{
		{Kind: "river", Style: "Quiet stream", Wide: 7, Pts: line(-60, -20, 60, -20, 8)},
		{Kind: "road", Style: "Country lane", Wide: 5, Lamps: true, Pts: line(5, -60, 5, 50, 0)},
		{Kind: "wall", Style: "Grey castle", Wide: 1, Gate: true, Lamps: true, Pts: line(-60, 60, -30, 20, 4)},
	}
	for i, q := range asks {
		q.Do, q.Plan = "plan", true
		at := time.Now()
		r := s.drawing(t, q)
		t.Log(q.Kind, time.Since(at), r["say"], r["warn"])
		if r["error"] != nil || r["warn"] != "" {
			t.Fatal(q.Kind, r["error"], r["warn"])
		}
		if i == 1 && !strings.Contains(r["say"].(string), "bridge") {
			t.Error("the road doesn't know about the river:", r["say"])
		}
		for _, bare := range []bool{true, false} {
			if m, _, err := s.sketched(r["id"].(string), bare); err != nil || m.V == nil {
				t.Fatal(err)
			}
		}
		if r := s.drawing(t, map[string]any{"do": "keep", "of": "something else"}); r["error"] == nil {
			t.Fatal("kept a line that wasn't there")
		}
		if r := s.drawing(t, map[string]any{"do": "keep", "of": r["id"]}); r["error"] != nil {
			t.Fatal(r["error"])
		}
		if n := len(w.waiting()); n != i+1 {
			t.Fatal(n, "lines waiting")
		}
	}
	if r := s.drawing(t, drawAsk{Do: "build", Kind: "road", Style: "Country lane", Wide: 5, Pts: asks[1].Pts}); r["error"] == nil {
		t.Fatal("it built with nobody joined")
	}
	if now, _ := json.Marshal(w.Items); string(now) != string(plan) || len(s.pending(w)) != 0 {
		t.Fatal("drawing on the plan changed what's waiting to be built")
	}

	// It's still there after the app is closed, and changing one keeps its place.
	o := openStudio(&app{dir: a.dir})
	if l := o.world().waiting(); len(l) != 3 || l[1].Ask.Kind != "road" || len(l[1].Ask.Pts) != len(asks[1].Pts) {
		t.Fatal("the lines weren't kept", l)
	}
	q := w.waiting()[2]
	c := q.Ask
	c.Style, c.ID, c.Do, c.Plan = "Garden wall", q.ID, "plan", true
	r := s.drawing(t, c)
	s.drawing(t, map[string]any{"do": "keep", "of": r["id"]})
	if l := w.waiting(); len(l) != 3 || l[2].ID != q.ID || l[2].Ask.Style != "Garden wall" {
		t.Fatal("it wasn't changed", l)
	}

	// Joined, each is worked out again on the real land.
	a.mu.Lock()
	a.bot = bot
	a.mu.Unlock()
	for ready := false; !ready; time.Sleep(50 * time.Millisecond) {
		bot.live.mu.Lock()
		ready = len(bot.live.want) > 0
		bot.live.mu.Unlock()
	}
	want := map[[3]int32]string{}
	for p, v := range before {
		want[p] = v
	}
	for i, l := range w.waiting() {
		q := l.Ask
		q.ID = l.ID
		k, err := s.planLine(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		if k.o.say != l.Say {
			t.Errorf("planned as %q, but the real land gives %q", l.Say, k.o.say)
		}
		q.Do = "build"
		if r := s.drawing(t, q); r["error"] != nil {
			t.Fatal(r["error"])
		}
		if e := s.wait(t); e != "" {
			t.Fatal(e)
		}
		was := map[[3]int32]string{}
		for p, v := range want {
			was[p] = v
		}
		eachBlock(k.o.to, func(x, y, z int32, id uint16, _ bool) {
			if st := k.o.to.States[id]; st.Name == digName {
				delete(want, [3]int32{x, y, z})
			} else {
				want[[3]int32{x, y, z}] = st.Name + st.Props
			}
		})
		h.matches(t, "the "+q.Kind+" from the plan", want)
		if n := len(w.waiting()); n != 2-i {
			t.Fatal(n, "lines waiting after building", i+1)
		}
		s.tool(t, areaAsk{Do: "undo", ID: s.did.Undo})
		h.matches(t, "undoing the "+q.Kind, was)
		if n := len(w.waiting()); n != 3-i {
			t.Fatal("undoing it didn't put it back on the plan", n)
		}
		s.tool(t, areaAsk{Do: "undo", ID: s.did.Undo})
		h.matches(t, "the "+q.Kind+" again", want)
		if n := len(w.waiting()); n != 2-i {
			t.Fatal("doing it again left it on the plan", n)
		}
		if t.Failed() {
			t.FailNow()
		}
	}
}

// TestDrawPlanLand draws round builds, on deep worlds, and where nobody has seen the hills.
func TestDrawPlanLand(t *testing.T) {
	for _, kind := range []string{"", "overworld", "hills"} {
		s := openStudio(&app{dir: t.TempDir()})
		w := s.world()
		if kind == "hills" {
			w.Flat = false
		} else if w.Kind = kind; kind != "" {
			w.Ground = 63
		}
		it := &Item{ID: 1, Name: "Castle", Src: Source{Kind: "preset", ID: "castle", Size: 1}, X: -20, Z: -20}
		if err := s.measure(it); err != nil {
			t.Fatal(err)
		}
		w.Items = append(w.Items, it)
		for _, q := range []drawAsk{{Kind: "road", Style: "Country lane", Wide: 5, Pts: [][2]float64{{-90, 0}, {-50, 0}, {0, 0}, {50, 0}, {90, 0}}}, {Kind: "river", Style: "Rocky river", Wide: 15, Pts: wiggle(60, func(u float64) (float64, float64) { return -300 + 600*u, 200 + 90*math.Sin(u*6) })}} {
			q.Do, q.Plan = "plan", true
			at := time.Now()
			r := s.drawing(t, q)
			t.Log(kind, q.Kind, time.Since(at), r["say"], r["warn"], r["error"])
			if r["error"] != nil {
				t.Fatal(r["error"])
			}
			if warned := strings.Contains(r["warn"].(string), "Castle"); warned != (q.Kind == "road") {
				t.Error(kind, q.Kind, "warned:", r["warn"])
			}
		}
	}
}
