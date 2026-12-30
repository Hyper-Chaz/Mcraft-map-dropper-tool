package main

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestPictureBlocks turns a picture into blocks, standing and lying down, and checks that its colours and its way up survive.
func TestPictureBlocks(t *testing.T) {
	const w, h = 48, 32
	pix := make([]byte, w*h*4)
	for y := range h {
		for x := range w { // blue sky over green, with a red spot at the top left
			c := [3]byte{80, 150, 220}
			if y > 18 {
				c = [3]byte{70, 140, 50}
			}
			if x < 6 && y < 6 {
				c = [3]byte{200, 30, 30}
			}
			copy(pix[(y*w+x)*4:], []byte{c[0], c[1], c[2], 255})
		}
	}
	a := &app{dir: t.TempDir(), account: &Account{}}
	a.studio = openStudio(a)
	s := a.studio
	send := func(q string, b []byte) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		s.serve(r, httptest.NewRequest(http.MethodPost, "/w/picture?"+q, bytes.NewReader(b)))
		return r
	}
	for _, set := range []string{"all", "wool", "concrete", "survival"} {
		for _, floor := range []bool{false, true} {
			l := chips(set, floor)
			if n := map[string]int{"all": 90, "wool": 16, "concrete": 16, "survival": 50}[set]; len(l) < n {
				t.Errorf("%s has only %d blocks", set, len(l))
			}
			for _, mix := range []bool{false, true} {
				ids := blocksFor(pix, w, h, l, mix)
				var got, want [3]float64
				for i, id := range ids {
					for k := range 3 {
						got[k] += l[id].rgb[k] / w / h
						want[k] += float64(pix[i*4+k]) / w / h
					}
				}
				off := 0.
				for k := range 3 {
					off = max(off, math.Abs(got[k]-want[k]))
				}
				if lim := map[bool]float64{true: 22, false: 45}[mix]; off > lim {
					t.Errorf("%s, mixed %v: the colours are %.0f off, %v for %v", set, mix, off, got, want)
				}
			}
		}
	}
	for _, floor := range []bool{false, true} {
		lay := map[bool]string{true: "floor", false: "wall"}[floor]
		r := send("do=make&w=48&h=32&frame=1&name=Flag&lay="+lay, pix)
		var v struct{ Entry, Error string }
		if json.Unmarshal(r.Body.Bytes(), &v) != nil || v.Entry == "" {
			t.Fatal(r.Body.String())
		}
		m, err := s.model(Source{Kind: "lib", ID: v.Entry}, 0)
		if err != nil || m.Ground != 0 || m.W != 50 || m.Blend == floor {
			t.Fatal(err, m.W, m.H, m.D, m.Ground, m.Blend)
		}
		at := func(x, y int32) string { // y down from the top
			if floor {
				return m.V.States[m.V.At(x, 0, y)].Name
			}
			return m.V.States[m.V.At(x, m.H-1-y, 0)].Name
		}
		if !strings.Contains(at(0, 0), "dark_oak") || !strings.Contains(at(3, 3), "red") && !strings.Contains(at(3, 3), "brick") && !strings.Contains(at(3, 3), "nether") {
			t.Error(lay, "corner is", at(0, 0), "and the red spot is", at(3, 3))
		}
		if floor && (m.H != 1 || m.D != 34) || !floor && (m.D != 1 || m.H != 35) {
			t.Error(lay, "is", m.W, m.H, m.D)
		}
	}
	// Only the visible part of a picture with a see-through background is built.
	hole := bytes.Clone(pix)
	seen := 0
	for y := range h {
		for x := range w {
			if (x-24)*(x-24)+(y-16)*(y-16) > 100 {
				hole[(y*w+x)*4+3] = 40
			} else {
				seen++
			}
		}
	}
	for _, lay := range []string{"wall", "floor"} {
		r := send("do=make&w=48&h=32&mix=1&name=Icon&lay="+lay, hole)
		var v struct{ Entry, Error string }
		if json.Unmarshal(r.Body.Bytes(), &v) != nil || v.Entry == "" {
			t.Fatal(r.Body.String())
		}
		m, err := s.model(Source{Kind: "lib", ID: v.Entry}, 0)
		if err != nil || !m.Blend {
			t.Fatal(err, "the ground round it would be cleared")
		}
		n := 0
		for y := range m.H {
			for z := range m.D {
				for x := range m.W {
					n += b2i(m.V.At(x, y, z) != 0)
				}
			}
		}
		if n != seen {
			t.Error(lay, "has", n, "blocks for", seen, "pixels")
		}
	}
	if r := send("do=make&w=48&h=32", make([]byte, w*h*4)); !strings.Contains(r.Body.String(), "nothing to build") {
		t.Error("an empty picture:", r.Body.String())
	}
	if r := send("do=look&w=48&h=32&lay=wall&mix=1", pix); r.Code != 200 || !strings.HasPrefix(r.Body.String(), "\x89PNG") {
		t.Error("no preview:", r.Code)
	}
	for _, q := range []string{"do=look&w=48&h=33", "do=look&w=0&h=5", "do=look&w=9999&h=1"} {
		if r := send(q, pix); r.Code == 200 {
			t.Error(q, "was taken")
		}
	}
}

// TestPictureCutOut builds a ring lying on the ground and one standing up, and checks that nothing but the ring changes.
func TestPictureCutOut(t *testing.T) {
	h := startHost(t)
	h.flatten(60)
	h.land = true
	s := testStudio(t, h)
	const n = 40
	pix, ring := make([]byte, n*n*4), 0
	for y := range n {
		for x := range n {
			if d := (2*x-n+1)*(2*x-n+1) + (2*y-n+1)*(2*y-n+1); d < n*n && d > n*n/3 {
				copy(pix[(y*n+x)*4:], []byte{200, 60, 40, 255})
				ring++
			}
		}
	}
	before := h.copyBlocks()
	for i, floor := range []bool{true, false} {
		l := chips("all", floor)
		m, err := pictureModel("Ring", blocksFor(pix, n, n, l, true), n, n, l, floor, false)
		if err != nil {
			t.Fatal(err)
		}
		e, err := s.keep(m, "design", "Picture", nil)
		if err != nil {
			t.Fatal(err)
		}
		s.put(t, Source{Kind: "lib", ID: e.ID}, -45+int32(i)*48, -20, 0)
	}
	s.do(t, false)
	after, changed := h.copyBlocks(), 0
	for p, b := range after {
		if before[p] != b {
			changed++
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			changed++
		}
	}
	if changed != 2*ring {
		t.Errorf("%d blocks changed for %d in the two rings", changed, 2*ring)
	}
}
