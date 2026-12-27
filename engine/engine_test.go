package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/df-mc/dragonfly/server/world"
	"github.com/df-mc/dragonfly/server/world/chunk"
	"github.com/df-mc/dragonfly/server/world/mcdb"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

const fixtures = "../samples/package/test/fixtures/"

func zipJava(t testing.TB, ver string) string {
	var b bytes.Buffer
	g := gzip.NewWriter(&b)
	_ = nbt.NewEncoderWithEncoding(g, nbt.BigEndian).Encode(map[string]any{"Data": map[string]any{"LevelName": "Fixture " + ver, "SpawnX": int32(0), "SpawnY": int32(64), "SpawnZ": int32(0)}})
	g.Close()
	out := filepath.Join(t.TempDir(), "map.zip")
	f, _ := os.Create(out)
	z := zip.NewWriter(f)
	w, _ := z.Create("My Map/level.dat")
	w.Write(b.Bytes())
	m, _ := filepath.Glob(fixtures + ver + "/*.mca")
	for _, x := range m {
		d, _ := os.ReadFile(x)
		w, _ := z.Create("My Map/region/" + filepath.Base(x))
		w.Write(d)
	}
	z.Close()
	f.Close()
	return out
}

func load(t testing.TB, file, name string) *Volume {
	v, err := LoadMap(file, name, t.TempDir(), Area{Auto: true}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// compare checks every block of the source against the built world, leaving out what is skipped on purpose.
func compare(t testing.TB, v *Volume, h *fakeXbox, off [3]int32) {
	want, wrong, extra := 0, 0, len(h.blocks)
	for k, s := range v.Sections {
		for i, b := range s.B {
			st := v.States[b]
			if b == 0 || st.Pass == passSkip {
				continue
			}
			want++
			p := [3]int32{k[0]<<4 + int32(i&15) + off[0], k[1]<<4 + int32(i>>8) + off[1], k[2]<<4 + int32(i>>4&15) + off[2]}
			if got := h.blocks[p]; got != st.Name+st.Props {
				if wrong++; wrong < 4 {
					t.Logf("at %v want %s%s got %s", p, st.Name, st.Props, got)
				}
			}
		}
	}
	extra -= want
	t.Logf("%d blocks compared, %d wrong, %d extra", want, wrong, extra)
	if wrong > 0 || extra != 0 || want == 0 {
		t.Errorf("the built world differs from the map")
	}
	for k, n := range h.bad {
		t.Errorf("refused by the game's rules: %s x%d", k, n)
	}
}

func keys(m map[string]bool) string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return strings.Join(k, " ")
}

func TestJavaVersions(t *testing.T) {
	for _, ver := range []string{"1.8.9", "1.9", "1.11.2", "1.12.2", "1.13.2", "1.14.4", "1.16", "1.17.1", "1.18.2", "1.19.4", "1.20.6", "1.21.1"} {
		t.Run(ver, func(t *testing.T) {
			v := load(t, zipJava(t, ver), "map.zip")
			p, err := makePlan(v, Options{Clear: true}, func(string) {})
			if err != nil {
				t.Fatal(err)
			}
			h := &fakeXbox{t: t, blocks: map[[3]int32]string{}, op: true, cheats: true, names: vanilla(t), bad: map[string]int{}}
			h.area = [4]int32{-1 << 30, -1 << 30, 1 << 30, 1 << 30}
			for _, s := range p.Steps {
				for _, o := range s.Ops {
					h.command(o.Command(p.States, [3]int32{}))
				}
			}
			t.Logf("%q %d chunks, %d states, %d blocks, %d commands, unknown=[%s] skipped=%v lost=%v", v.Name, len(v.Chunks), len(v.States), p.Blocks, p.Total, keys(v.Unknown), v.Skipped, v.Lost)
			compare(t, v, h, [3]int32{})
		})
	}
}

// TestMapping checks that every Java block has a Bedrock form the current game accepts.
func TestMapping(t *testing.T) {
	names := vanilla(t)
	world.DefaultBlockRegistry.Finalize()
	v := newVolume()
	for n, vs := range javaTables().byName {
		for _, x := range vs {
			v.javaToBedrock(n, x.props)
		}
	}
	bad := map[string]bool{}
	for _, s := range v.States[1:] {
		if s.Pass == passSkip {
			continue
		}
		want, ok := names[s.Name]
		if !ok {
			bad[s.Name] = true
			continue
		}
		for _, kv := range propRe.FindAllStringSubmatch(s.Props, -1) {
			if vals, ok := want[kv[1]]; !ok || !vals[kv[2]] {
				bad[s.Name+" "+kv[0]] = true
			}
		}
	}
	t.Logf("%d Bedrock states, %d Java blocks with no Bedrock form: %s", len(v.States), len(v.Unknown), keys(v.Unknown))
	if len(bad) > 0 {
		t.Errorf("not accepted by the game: %s", keys(bad))
	}
}

// bedrockWorld writes a volume as a Bedrock world with a separate library, for reading back.
func bedrockWorld(t testing.TB, v *Volume) string {
	dir := t.TempDir()
	db, err := mcdb.Config{Log: quietLog}.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	reg := world.DefaultBlockRegistry
	rids := make([]uint32, len(v.States))
	for i, s := range v.States {
		props := map[string]any{}
		def, _ := reg.DefaultProperties(s.Name)
		for _, kv := range propRe.FindAllStringSubmatch(s.Props, -1) {
			switch def[kv[1]].(type) {
			case uint8:
				props[kv[1]] = map[string]uint8{"true": 1, "false": 0}[kv[2]]
			case bool:
				props[kv[1]] = kv[2] == "true"
			case int32:
				n := int32(0)
				for _, c := range strings.TrimPrefix(kv[2], "-") {
					n = n*10 + int32(c-'0')
				}
				props[kv[1]] = n
			default:
				props[kv[1]] = strings.Trim(kv[2], `"`)
			}
		}
		rid, ok := reg.StateToRuntimeID(s.Name, props)
		if !ok {
			t.Fatalf("no runtime id for %s %s", s.Name, s.Props)
		}
		rids[i] = rid
	}
	water, _ := reg.StateToRuntimeID("minecraft:water", map[string]any{"liquid_depth": int32(0)})
	cols := map[[2]int32]*chunk.Chunk{}
	for k, s := range v.Sections {
		c := cols[[2]int32{k[0], k[2]}]
		if c == nil {
			c = chunk.New(reg, world.Overworld.Range())
			cols[[2]int32{k[0], k[2]}] = c
		}
		for i, b := range s.B {
			if b != 0 {
				x, y, z := uint8(i&15), int16(k[1]<<4)+int16(i>>8), uint8(i>>4&15)
				c.SetBlock(x, y, z, 0, rids[b])
				if _, ok := s.Water[uint16(i)]; ok {
					c.SetBlock(x, y, z, 1, water)
				}
			}
		}
	}
	for p, c := range cols {
		if err := db.StoreColumn(world.ChunkPos{p[0], p[1]}, world.Overworld, &chunk.Column{Chunk: c}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "map.mcworld")
	f, _ := os.Create(out)
	z := zip.NewWriter(f)
	_ = z.AddFS(os.DirFS(dir))
	z.Close()
	f.Close()
	return out
}

func TestBedrockRoundTrip(t *testing.T) {
	a := load(t, zipJava(t, "1.20.6"), "map.zip")
	b := load(t, bedrockWorld(t, a), "map.mcworld")
	n, water := 0, 0
	for k, s := range a.Sections {
		for i, x := range s.B {
			y := b.Sections[k]
			if x == 0 {
				continue
			}
			n++
			if y == nil || a.States[x].Name+a.States[x].Props != b.States[y.B[i]].Name+b.States[y.B[i]].Props {
				t.Fatalf("section %v index %d differs", k, i)
			}
			_, w1 := s.Water[uint16(i)]
			_, w2 := y.Water[uint16(i)]
			if w1 != w2 {
				t.Fatalf("waterlogging differs at %v %d", k, i)
			}
			if w1 {
				water++
			}
		}
	}
	t.Logf("%d blocks and %d waterlogged blocks identical, format %s", n, water, b.Format)
}

// TestBuildOverNetwork finds, joins and builds in a hosted world, through refusals and a dropped connection.
func TestBuildOverNetwork(t *testing.T) {
	v := load(t, zipJava(t, "1.12.2"), "map.zip")
	// A corner of the map is enough here; whole maps are covered above.
	x0, z0 := v.Chunks[0][0], v.Chunks[0][1]
	for k := range v.Sections {
		if k[0] < x0 || k[0] > x0+5 || k[2] < z0 || k[2] > z0+5 || k[1] > 7 {
			delete(v.Sections, k)
		}
	}
	p, err := makePlan(v, Options{Clear: true}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	h := startHost(t)
	h.perTick, h.dropAt = 14, p.Total/3
	f, err := newFinder(h.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer f.l.Close()
	var found []Host
	for i := 0; i < 50 && len(found) == 0; i++ {
		time.Sleep(200 * time.Millisecond)
		found = f.Hosts()
	}
	if len(found) != 1 || found[0].World != "My Flat World" || found[0].Problem != "" {
		t.Fatalf("hosts: %+v", found)
	}
	off := [3]int32{100, -60 - p.Lo[1], -37}
	var last Progress
	run := func() error {
		b, err := join(context.Background(), f, found[0], nil)
		if err != nil {
			t.Fatal("join: ", err)
		}
		defer b.Close()
		return (&runner{bot: b, plan: p, off: off, from: last.Done, note: func(x Progress) {
			if x.Done%2000 == 0 {
				t.Logf("%d/%d %.0f/s %s", x.Done, x.Total, x.Rate, x.Phase)
			}
			last = x
		}}).run(context.Background())
	}
	h.mu.Lock()
	h.op = false
	h.mu.Unlock()
	if err := run(); err == nil || !strings.Contains(err.Error(), "Operator") {
		t.Fatalf("not an operator: %v", err)
	}
	h.mu.Lock()
	h.op, h.cheats = true, false
	h.mu.Unlock()
	if err := run(); err == nil || !strings.Contains(err.Error(), "Cheats are off") {
		t.Fatalf("cheats off: %v", err)
	}
	h.mu.Lock()
	h.cheats = true
	h.mu.Unlock()
	began := time.Now()
	if err := run(); err == nil {
		t.Fatal("the connection should have dropped")
	} else {
		t.Logf("dropped at %d of %d: %v", last.Done, last.Total, err)
	}
	time.Sleep(time.Second)
	if err := run(); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d commands in %s, failed %d", last.Total, time.Since(began).Round(time.Second), last.Failed)
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.drops {
		t.Error("the dotiledrops rule wasn't put back")
	}
	t.Logf("%d commands were refused as too many", h.refused)
	if h.refused < 50 {
		t.Error("the test didn't press the host hard enough to prove retries")
	}
	compare(t, v, h, off)
}

// TestDeepRock checks that leaving out deep rock never leaves sand, gravel or water hanging over a gap it made.
func TestDeepRock(t *testing.T) {
	for _, ver := range []string{"1.12.2", "1.18.2"} {
		v := load(t, zipJava(t, ver), "map.zip")
		full, err := makePlan(v, Options{Clear: true}, func(string) {})
		if err != nil {
			t.Fatal(err)
		}
		p, err := makePlan(v, Options{Clear: true, Depth: 10}, func(string) {})
		if err != nil {
			t.Fatal(err)
		}
		h := &fakeXbox{t: t, blocks: map[[3]int32]string{}, op: true, cheats: true, names: vanilla(t), bad: map[string]int{}}
		h.area = [4]int32{-1 << 30, -1 << 30, 1 << 30, 1 << 30}
		for _, s := range p.Steps {
			for _, o := range s.Ops {
				h.command(o.Command(p.States, [3]int32{}))
			}
		}
		hanging := 0
		for k, b := range h.blocks {
			n, _, _ := strings.Cut(b, "[")
			under := [3]int32{k[0], k[1] - 1, k[2]}
			if (falls(n) || strings.HasSuffix(n, "water") || strings.HasSuffix(n, "lava")) && h.blocks[under] == "" {
				if b := v.At(under[0], under[1], under[2]); b != 0 && v.States[b].Pass != passSkip {
					hanging++
				}
			}
		}
		t.Logf("%s: %d steps down to %d, %d hanging", ver, full.Total, p.Total, hanging)
		if hanging > 0 {
			t.Error("something would fall through")
		}
	}
}
