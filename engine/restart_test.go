package main

import (
	"bytes"
	"compress/gzip"
	"github.com/df-mc/dragonfly/server/world"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

// TestStartAgain pauses a build, then opens a new world under the same name. The builder has to notice, place nothing,
// and build the whole thing there once it's told to start again.
func TestStartAgain(t *testing.T) {
	h := startHost(t)
	h.flatten(120)
	before := map[[3]int32]string{}
	for k, v := range h.blocks {
		before[k] = v
	}
	s := testStudio(t, h)
	s.put(t, Source{Kind: "preset", ID: "castle"}, 0, 0, 0)
	pause := func() {
		t.Helper()
		_ = s.build(false, false)
		for i := 0; i < 600; i++ {
			s.mu.Lock()
			q := s.world().Queue
			far := q != nil && q.Done > 400
			s.mu.Unlock()
			if far {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		s.a.mu.Lock()
		s.a.stop()
		s.a.mu.Unlock()
		if e := s.wait(t); e != "" {
			t.Fatal(e)
		}
	}
	pause()
	renew := func() {
		h.mu.Lock()
		h.blocks, h.marks = map[[3]int32]string{}, nil
		for k, v := range before {
			h.blocks[k] = v
		}
		h.count = 0
		h.mu.Unlock()
	}
	renew()
	_ = s.build(false, false)
	if e := s.wait(t); e != "" || !s.fresh || len(h.blocks) != len(before) {
		t.Fatalf("it should have noticed the new world: %q %v, %d blocks changed", e, s.fresh, len(h.blocks)-len(before))
	}
	s.world().restart(true)
	_ = s.build(false, false)
	if e := s.wait(t); e != "" || s.fresh || len(s.ask) > 0 {
		t.Fatal(e, s.fresh, s.ask)
	}
	s.compare(t, h, before)

	// Starting again in the same world puts right whatever was changed there.
	h.mu.Lock()
	for x := int32(2); x < 30; x++ {
		for y := int32(-60); y < -50; y++ {
			h.blocks[[3]int32{x, y, 9}] = "minecraft:gold_block"
		}
	}
	h.mu.Unlock()
	s.world().restart(false)
	_ = s.build(false, false)
	if e := s.wait(t); e != "" || s.fresh || len(s.ask) > 0 {
		t.Fatal(e, s.fresh, s.ask)
	}
	s.compare(t, h, before)
}

// TestSchematics writes the same small build in each kind of schematic and reads it back.
func TestSchematics(t *testing.T) {
	world.DefaultBlockRegistry.Finalize() // as the app does when it starts
	const w, h, d = 21, 9, 18
	names := []string{"minecraft:air", "minecraft:stone_bricks", "minecraft:oak_stairs[facing=east,half=top,shape=straight,waterlogged=false]", "minecraft:oak_log[axis=x]", "minecraft:glass"}
	at := func(x, y, z int) int { return (x*7 + y*3 + z*5 + x*z) % len(names) }
	want := newVolume()
	cache := map[string]uint16{}
	ids := make([]uint16, len(names))
	for i, n := range names {
		b, p := splitState(n)
		q := map[string]any{}
		for k, v := range p {
			q[k] = v
		}
		ids[i] = want.javaState(b, q, cache)
	}
	var data []byte
	idx := []int{}
	for y := 0; y < h; y++ {
		for z := 0; z < d; z++ {
			for x := 0; x < w; x++ {
				idx = append(idx, at(x, y, z))
				data = append(data, byte(at(x, y, z)))
			}
		}
	}
	arr := func(b []byte) any { a := [w * h * d]byte{}; copy(a[:], b); return a }
	pal := map[string]any{}
	for i, n := range names {
		pal[n] = int32(i)
	}
	sign := map[string]any{"Pos": [3]int32{1, 0, 0}, "Id": "minecraft:chest"}
	v2 := map[string]any{"Version": int32(2), "Width": int16(w), "Height": int16(h), "Length": int16(d), "Palette": pal, "BlockData": arr(data), "BlockEntities": []any{sign}}
	v3 := map[string]any{"Schematic": map[string]any{"Version": int32(3), "Width": int16(w), "Height": int16(h), "Length": int16(d), "Blocks": map[string]any{"Palette": pal, "Data": arr(data)}}}
	list := []any{}
	for _, n := range names {
		b, p := splitState(n)
		e := map[string]any{"Name": b}
		if len(p) > 0 {
			q := map[string]any{}
			for k, v := range p {
				q[k] = v
			}
			e["Properties"] = q
		}
		list = append(list, e)
	}
	var ls [(w*h*d*3 + 63) / 64]int64
	for i, n := range idx {
		bit := i * 3
		ls[bit>>6] |= int64(uint64(n) << (uint(bit) & 63))
		if bit&63 > 61 {
			ls[bit>>6+1] |= int64(uint64(n) >> uint(64-bit&63))
		}
	}
	xyz := func(x, y, z int32) map[string]any { return map[string]any{"x": x, "y": y, "z": z} }
	lite := map[string]any{"Version": int32(6), "Regions": map[string]any{"a": map[string]any{"Position": xyz(5, 0, 5), "Size": xyz(-w, h, -d), "BlockStatePalette": list, "BlockStates": ls}}}
	for name, m := range map[string]any{"a.schem": v2, "b.schem": v3, "c.litematic": lite} {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		if err := nbt.NewEncoderWithEncoding(z, nbt.BigEndian).Encode(m); err != nil {
			t.Fatal(err)
		}
		z.Close()
		f := filepath.Join(t.TempDir(), "incoming.bin")
		_ = os.WriteFile(f, b.Bytes(), 0o600)
		v, _, err := readSchematic(f, name)
		if err != nil {
			t.Fatal(name, err)
		}
		wrong := 0
		for y := range h {
			for z := range d {
				for x := range w {
					g, e := v.States[v.At(int32(x), int32(y), int32(z))], want.States[ids[at(x, y, z)]]
					if g.Name != e.Name || g.Props != e.Props {
						wrong++
					}
				}
			}
		}
		if wrong > 0 || len(v.Unknown) > 0 {
			t.Errorf("%s: %d blocks wrong, unknown %v", name, wrong, v.Unknown)
		}
		if _, _, from, _, err := readMap(f, name, t.TempDir(), t.TempDir(), Area{Auto: true}, func(string) {}); err != nil || from != "Schematic" {
			t.Error(name, from, err)
		}
	}
	// The old numeric kind: stone, planks, and a wool colour from the second array.
	var bl, mt [w * h * d]byte
	for i := range bl {
		bl[i] = []byte{1, 5, 35}[i%3]
		if i%3 == 2 {
			mt[i] = 14
		}
	}
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	_ = nbt.NewEncoderWithEncoding(z, nbt.BigEndian).Encode(map[string]any{"Width": int16(w), "Height": int16(h), "Length": int16(d), "Blocks": bl, "Data": mt, "Materials": "Alpha"})
	z.Close()
	f := filepath.Join(t.TempDir(), "old.bin")
	_ = os.WriteFile(f, b.Bytes(), 0o600)
	v, _, err := readSchematic(f, "old.schematic")
	if err != nil {
		t.Fatal(err)
	}
	for i := range bl {
		if got, want := v.States[v.At(int32(i%w), int32(i/w/d), int32(i/w%d))].Name, []string{"minecraft:stone", "minecraft:oak_planks", "minecraft:red_wool"}[i%3]; got != want {
			t.Fatalf("block %d is %s, not %s", i, got, want)
		}
	}
	_ = os.WriteFile(f, b.Bytes()[:b.Len()/2], 0o600) // half a download
	if _, _, err := readSchematic(f, "old.schematic"); err == nil {
		t.Error("a cut-off file should be refused")
	}
}
