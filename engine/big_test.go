package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

// sameAs compares two models block by block, by name and state.
func (m *Model) sameAs(t *testing.T, o *Model, what string) {
	t.Helper()
	if m.W != o.W || m.D != o.D {
		t.Fatalf("%s: %dx%d against %dx%d", what, m.W, m.D, o.W, o.D)
	}
	n, wrong := 0, 0
	for tz := int32(0); tz < m.D; tz += 96 {
		for tx := int32(0); tx < m.W; tx += 96 {
			a, err := m.win(tx, tz, tx+95, tz+95)
			if err != nil {
				t.Fatal(err)
			}
			b, err := o.win(tx, tz, tx+95, tz+95)
			if err != nil {
				t.Fatal(err)
			}
			for z := tz; z < min(m.D, tz+96); z++ {
				for x := tx; x < min(m.W, tx+96); x++ {
					for y := int32(0); y < max(m.H, o.H); y++ {
						p, q := a.V.States[a.At(x, y, z)], b.V.States[b.At(x, y+o.Ground-m.Ground, z)]
						if p.Pass == passSkip {
							p = State{}
						}
						if q.Pass == passSkip {
							q = State{}
						}
						if p.Name != "" || q.Name != "" {
							n++
						}
						if p != q || p.Name != "" && a.wet(x, y, z) != b.wet(x, y+o.Ground-m.Ground, z) {
							if wrong++; wrong < 5 {
								t.Errorf("%s at %d,%d,%d: %v against %v", what, x, y, z, p, q)
							}
						}
					}
				}
			}
		}
	}
	t.Logf("%s: %d blocks compared, %d wrong", what, n, wrong)
}

// TestPieces checks that land laid a piece at a time is the same as land laid all at once, turned or not.
func TestPieces(t *testing.T) {
	for _, id := range []string{"jungle", "mountains", "island", "swamp", "snowy_taiga", "end"} {
		src := Source{Kind: "biome", ID: id, W: 416, D: 288, Seed: 3, Hills: 1.2}
		big, err := makeSource(src)
		if err != nil {
			t.Fatal(err)
		}
		if big.V != nil {
			t.Fatal("it should be laid in pieces")
		}
		b := newBld(id, 3*104729+77)
		b.oy = 2
		l := b.layout(id, 0, 0, 415, 287, 1.2, true)
		b.lay(l, 0, 0, 415, 287)
		whole := &Model{V: b.v, W: 416, D: 288, H: big.H, Ground: 2, Terrain: true}
		big.sameAs(t, whole, id)
		top := int32(0)
		for k, s := range b.v.Sections {
			for i, q := range s.B {
				if q != 0 {
					top = max(top, k[1]<<4|int32(i>>8))
				}
			}
		}
		if top >= big.H {
			t.Errorf("%s: a block at height %d, above the %d allowed for", id, top, big.H)
		}
		if id == "jungle" {
			for r := 1; r < 4; r++ {
				a, w := big.turned(r), whole.turned(r)
				a.sameAs(t, w, "jungle turned")
				h, g := a.heights(), w.heights()
				for i := range h {
					if h[i] != big.turned(r).Heights[i] || g == nil {
						t.Fatal("heights turned wrongly")
					}
				}
			}
		}
	}
}

// TestBigBuild builds a biome too big to plan at once, with a castle on it, and checks every block and the order they went in.
func TestBigBuild(t *testing.T) {
	h := startHost(t)
	h.flatten(330)
	before := map[[3]int32]string{}
	for k, v := range h.blocks {
		before[k] = v
	}
	s := testStudio(t, h)
	s.put(t, Source{Kind: "biome", ID: "swamp", W: 512, D: 336}, -260, -170, 0)
	s.put(t, Source{Kind: "preset", ID: "castle"}, -20, -30, 1)
	if err := s.build(false, false); err != nil {
		t.Fatal(err)
	}
	if e := s.wait(t); e != "" || len(s.ask) > 0 {
		t.Fatal(e, s.ask)
	}
	s.compare(t, h, before)
	if _, err := os.Stat(s.planDir(s.world())); err == nil {
		t.Error("the saved plans weren't tidied away")
	}
}

// TestQueue checks that cutting ground into parts covers all of it once.
func TestQueue(t *testing.T) {
	b := Box{-333, 17, 690, 700, 50}
	q := makeQueue([]Box{b, {1000, 1000, 1040, 1100, 9}}, false)
	area := int64(0)
	for i, p := range q.Parts[:len(q.Parts)-1] {
		area += p.area()
		for _, o := range q.Parts[:i] {
			if o.hits(p) {
				t.Errorf("%v and %v overlap", o, p)
			}
		}
	}
	if area != b.area() {
		t.Errorf("covered %d of %d", area, b.area())
	}
	last := -1
	for _, j := range q.Jobs {
		if j.Part < len(q.Parts)-1 && j.Pass < passSkip {
			if int(j.Pass) < last {
				t.Error("water before walls")
			}
			last = int(j.Pass)
		}
	}
	t.Log(len(q.Parts), "parts,", len(q.Jobs), "jobs")
}

// TestBigImport saves a large map as a file, brings it back through the tiled importer, and compares the two.
func TestBigImport(t *testing.T) {
	a := &app{dir: t.TempDir(), account: &Account{}}
	a.studio = openStudio(a)
	s := a.studio
	s.put(t, Source{Kind: "biome", ID: "cherry_grove", W: 640, D: 480, Seed: 2}, 0, 0, 0)
	s.put(t, Source{Kind: "preset", ID: "townhouse", Size: 1, Style: "Dark oak and brick"}, 700, 100, 0)
	s.put(t, Source{Kind: "preset", ID: "cottage", Size: 1, Style: "Birch and sandstone"}, 300, 520, 3)
	f, _, err := s.export("world", Source{})
	if err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(filepath.Join(a.dir, f))
	want, b, err := s.composite(s.world())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(a.dir, f), filepath.Join(a.dir, incoming)); err != nil {
		t.Fatal(err)
	}
	if err := s.importMap("My world.mcworld", Area{}, ""); err != nil {
		t.Fatal(err)
	}
	e := s.lib[0]
	if !e.Big {
		t.Fatalf("it should be in tiles: %+v", e)
	}
	got, err := s.model(Source{Kind: "lib", ID: e.ID}, 0)
	if err != nil {
		t.Fatal(err)
	}
	tl, _ := openTiles(filepath.Join(s.dir, "lib", e.ID))
	t.Logf("%d KB file, %dx%dx%d, ground layer %d, %d tiles, starts at %d,%d,%d", st.Size()/1024, e.W, e.H, e.D, e.Ground, len(tl.Tiles), tl.X, tl.Y, tl.Z)
	if tl.Y != -64 || e.Ground != 3 {
		t.Errorf("the ground should be layer 3 from -64")
	}
	n, wrong := 0, 0
	for tz := int32(0); tz < want.D; tz += 128 {
		for tx := int32(0); tx < want.W; tx += 128 {
			x2, z2 := min(want.W, tx+128)-1, min(want.D, tz+128)-1
			p, _ := want.win(tx, tz, x2, z2)
			dx, dz := b.X1-tl.X, b.Z1-tl.Z
			q, err := got.win(tx+dx, tz+dz, x2+dx, z2+dz)
			if err != nil {
				t.Fatal(err)
			}
			for z := tz; z <= z2; z++ {
				for x := tx; x <= x2; x++ {
					for y := int32(0); y < want.H; y++ {
						i, j := p.V.States[p.At(x, y, z)], q.V.States[q.At(x+dx, y, z+dz)]
						if i.Pass == passSkip {
							i = q.V.States[0]
						}
						if n++; i.Name != j.Name || i.Props != j.Props {
							if wrong++; wrong < 5 {
								t.Errorf("%d,%d,%d saved %v, read back %v", x, y, z, i, j)
							}
						}
					}
				}
			}
		}
	}
	t.Log(n, "places compared,", wrong, "wrong")
	x := got.extras(0, 0, got.W, got.D)
	c := tally(x)
	if c["bed"] != 2 || c["pot"] != 2 {
		t.Errorf("beds and pots were lost: %v", c)
	}
	for _, e := range x {
		if e.Kind == "bed" && e.Color != 14 && e.Color != 1 || e.Kind == "pot" && e.Plant != "poppy" {
			t.Errorf("a detail changed: %+v", e)
		}
	}
	// Deleting it leaves nothing behind.
	s.drop(e.ID)
	if l, _ := filepath.Glob(filepath.Join(s.dir, "lib", e.ID+"*")); len(l) > 0 {
		t.Error("files left behind:", l)
	}
}

// TestDetail checks that each coarser drawing has far fewer faces, and that nothing is ever left out for size.
func TestDetail(t *testing.T) {
	m, err := makeSource(Source{Kind: "biome", ID: "jungle", W: 1024, D: 1024})
	if err != nil {
		t.Fatal(err)
	}
	var n [4]int
	for lod := range n {
		b, err := m.tile(384, 384, 511, 511, lod, true, 0)
		if err != nil {
			t.Fatal(err)
		}
		c := faces(b)
		n[lod] = c
	}
	t.Log("faces in one tile of jungle at each level:", n)
	if n[1]*2 > n[0] || n[2]*2 > n[1] || n[3]*2 > n[2] {
		t.Error("the simpler drawings aren't much simpler")
	}
}

func TestMaterials(t *testing.T) {
	m, _ := makeSource(Source{Kind: "preset", ID: "castle", Size: 1})
	l, err := m.materials()
	if err != nil {
		t.Fatal(err)
	}
	want := 0
	for x := int32(0); x < m.W; x++ {
		for y := int32(0); y < m.H; y++ {
			for z := int32(0); z < m.D; z++ {
				if s := m.V.States[m.V.At(x, y, z)]; s.Pass != passSkip && !strings.Contains(s.Props, `"upper_block_bit"=true`) && !strings.Contains(s.Props, `"head_piece_bit"=true`) {
					if want++; strings.HasSuffix(s.Name, "double_slab") {
						want++
					}
				}
			}
		}
	}
	got := 0
	for _, x := range l {
		got += x.Count
		if x.Count <= 0 || x.Name == "" || x.Group == "" {
			t.Errorf("odd line %+v", x)
		}
	}
	if got != want {
		t.Errorf("listed %d blocks, there are %d", got, want)
	}
	t.Log(len(l), "materials,", got, "blocks, most used:", l[0])
}

// TestPick compares following a line of sight with testing every block on its way.
func TestPick(t *testing.T) {
	m, _ := makeSource(Source{Kind: "preset", ID: "cottage", Size: 1})
	f := m.pick(float64(m.W)/2+.5, 60, float64(m.D)/2+.5, 0, -1, 0, 1e4)
	top := m.H - 1
	for ; top >= 0 && m.V.States[m.V.At(f.X, top, f.Z)].Pass == passSkip; top-- {
	}
	if !f.Hit || f.Y != top {
		t.Errorf("straight down found %+v, the top is %d", f, top)
	}
	if g := m.pick(float64(m.W)/2+.5, 60, float64(m.D)/2+.5, 0, -1, 0, 3); !g.Hit || g.Y >= 3 {
		t.Errorf("with the top cut away it found %+v", g)
	}
	if g := m.pick(-5, 500, -5, -1, 1, 0, 1e4); g.Hit {
		t.Error("it hit something in the sky")
	}
	big, _ := makeSource(Source{Kind: "biome", ID: "mountains", W: 768, D: 512})
	if g := big.pick(-20, 90, -20, 1, -.12, .7, 1e4); !g.Hit {
		t.Error("it missed a mountain")
	} else {
		t.Log("across the big map:", g.Name, g.X, g.Y, g.Z)
	}
	t.Log("down the chimney line:", f.Name, f.Facts)
}

// TestBedColours checks that both halves of every bed in a saved file have the colour the design gave it.
func TestBedColours(t *testing.T) {
	a := &app{dir: t.TempDir(), account: &Account{}}
	a.studio = openStudio(a)
	s := a.studio
	d, _ := parseDesign(`{"name":"Beds","parts":[{"op":"bed","at":[127,1,5],"facing":"east","color":"cyan"},{"op":"bed","at":[9,1,127],"facing":"south","color":"lime"},{"op":"bed","at":[20,1,20],"facing":"west","color":"pink"},{"op":"box","from":[0,1,0],"to":[140,1,0],"block":"stone"},{"op":"box","from":[0,1,0],"to":[0,1,140],"block":"stone"},{"op":"sign","at":[4,1,4],"facing":"east","text":"Hello\nthere","block":"spruce"},{"op":"set","points":[[6,1,6]],"block":"potted_cactus"}]}`)
	m, err := d.Build().finish()
	if err != nil {
		t.Fatal(err)
	}
	s.draft = &draft{D: d, M: m}
	f, _, err := s.export("draft", Source{})
	if err != nil {
		t.Fatal(err)
	}
	root, err := unpack(filepath.Join(a.dir, f), t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	db := openDB(root)
	defer db.Close()
	n := map[uint8]int{}
	for cx := int32(-2); cx < 12; cx++ {
		for cz := int32(-2); cz < 12; cz++ {
			for _, e := range bedrockChunkExtras(db, cx, cz) {
				switch e.Kind {
				case "bed":
					n[e.Color]++
				case "sign":
					if e.Text != "Hello\nthere" {
						t.Errorf("sign says %q", e.Text)
					}
					n[100]++
				case "pot":
					if e.Plant != "cactus" {
						t.Errorf("pot holds %q", e.Plant)
					}
					n[101]++
				}
			}
		}
	}
	if n[9] != 2 || n[5] != 2 || n[6] != 2 || n[100] != 1 || n[101] != 1 || len(n) != 5 {
		t.Errorf("beds by colour, signs, pots: %v", n)
	}
}

// TestDetails builds a design with signs, a bed, potted plants and a filled chest, and checks they were finished after
// the walls, that a helper being turned away spoils nothing, and that the details can be switched off.
func TestDetails(t *testing.T) {
	h := startHost(t)
	h.flatten(120)
	before := map[[3]int32]string{}
	for k, v := range h.blocks {
		before[k] = v
	}
	s := testStudio(t, h)
	d, _ := parseDesign(`{"name":"Shop","parts":[{"op":"box","from":[0,1,0],"to":[12,5,9],"block":"spruce_planks","hollow":true},{"op":"set","points":[[2,1,2]],"block":"chest"},{"op":"sign","at":[4,2,1],"facing":"south","text":"Fresh bread\n2 emeralds"},{"op":"set","points":[[6,1,6],[7,1,6]],"block":"potted_cactus"}]}`)
	m, err := d.Build().finish()
	if err != nil {
		t.Fatal(err)
	}
	for x := int32(0); x < m.W; x++ {
		for y := int32(0); y < m.H; y++ {
			for z := int32(0); z < m.D; z++ {
				if m.V.States[m.V.At(x, y, z)].Name == "minecraft:chest" {
					m.Extras = append(m.Extras, Extra{X: x, Y: y, Z: z, Kind: "items", Items: []Stack{{0, "bread", 12, 0}, {13, "emerald", 3, 0}, {26, "iron_sword", 1, 0}}})
				}
			}
		}
	}
	e, err := s.keep(m, "design", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if e.Has != "1 sign, 1 filled chest, 2 potted plants" {
		t.Error("it says it has", e.Has)
	}
	run := func(x int32, rot int) *Item {
		it := s.put(t, Source{Kind: "lib", ID: e.ID}, x, 10, rot)
		if err := s.build(false, false); err != nil {
			t.Fatal(err)
		}
		if e := s.wait(t); e != "" || len(s.ask) > 0 {
			t.Fatal(e, s.ask)
		}
		return it
	}
	run(10, 1)
	s.compare(t, h, before)
	t.Log(s.world().Report.words())
	if len(h.chests) != 1 || len(h.signs) != 1 || len(h.pots) != 2 {
		t.Fatal("chests, signs, pots:", h.chests, h.signs, h.pots)
	}
	for _, c := range h.chests {
		if c[0] != "bread 12 0" || c[13] != "emerald 3 0" || c[26] != "iron_sword 1 0" || len(c) != 3 {
			t.Error("the chest holds", c)
		}
	}
	for _, x := range h.signs {
		if x != "Fresh bread\n2 emeralds" {
			t.Errorf("the sign says %q", x)
		}
	}
	h.mu.Lock()
	h.shy = true
	h.mu.Unlock()
	run(40, 0)
	if r := s.world().Report; r.SignsDone != 0 || r.ChestsDone != 1 {
		t.Errorf("%+v", r)
	}
	t.Log(s.world().Report.words())
	// Dropped partway through the details: the build still counts as finished, and the details can be added later.
	h.mu.Lock()
	h.shy, h.rude = false, true
	signs := len(h.signs)
	h.mu.Unlock()
	last := run(100, 0)
	if r := s.world().Report; r.SignsDone != 0 || r.Why == "" || s.world().Queue != nil || s.status(s.world(), last) != "built" {
		t.Errorf("after a drop: %+v, %s", r, s.status(s.world(), last))
	}
	t.Log(s.world().Report.words())
	joinTest(t, s.a)
	n := h.count
	if err := s.detailsOnly(last.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.build(true, false); err != nil {
		t.Fatal(err)
	}
	if e := s.wait(t); e != "" || len(h.signs) != signs+1 || h.count-n > 60 {
		t.Fatal("adding the details later:", e, len(h.signs), signs, h.count-n)
	}
	t.Log(s.world().Report.words())
	s.conf.NoDetails = true
	n = len(h.chests)
	run(70, 2)
	if len(h.chests) != n || !s.world().Report.empty() {
		t.Error("details were switched off, but it did them")
	}
	s.compare(t, h, before)
}

// TestBigResume cuts a build that's in several parts off again and again, once with the app updated in between.
func TestBigResume(t *testing.T) {
	h := startHost(t)
	h.flatten(230)
	before := map[[3]int32]string{}
	for k, v := range h.blocks {
		before[k] = v
	}
	s := testStudio(t, h)
	defer func() { version = "test" }()
	s.put(t, Source{Kind: "biome", ID: "desert", W: 336, D: 272, Bare: true}, -160, -130, 0)
	s.put(t, Source{Kind: "preset", ID: "cottage"}, 0, 0, 1)
	cut := func(after int) {
		h.mu.Lock()
		h.dropAt = h.count + after
		h.mu.Unlock()
		_ = s.build(false, false)
		if e := s.wait(t); !strings.Contains(e, "Carry on") {
			t.Fatalf("expected a dropped connection, got %q", e)
		}
		a := &app{dir: s.a.dir, account: &Account{}, target: h.addr}
		a.studio = openStudio(a)
		s = a.studio
		q := s.world().Queue
		if q == nil {
			t.Fatal("its place wasn't saved")
		}
		t.Logf("cut off in job %d of %d at step %d, %.0f%% done", q.At+1, len(q.Jobs), q.Done, q.share()*100)
		joinTest(t, a)
	}
	for _, after := range []int{900, 3000, 2500} {
		cut(after)
	}
	version = "newer"
	cut(4000)
	if q := s.world().Queue; q.V != "newer" {
		t.Error("the old plan was used by a new version")
	}
	cut(3000)
	h.mu.Lock()
	h.dropAt = 0
	h.mu.Unlock()
	_ = s.build(false, false)
	if e := s.wait(t); e != "" {
		t.Fatal(e)
	}
	s.compare(t, h, before)
	if it := s.world().Items[0]; it.Partial || it.Built == nil {
		t.Error("it isn't marked as built")
	}
	t.Log(s.world().Report.words())
}

// TestTiled reads maps the ordinary way and a section at a time, and checks both give the same blocks and details.
func TestTiled(t *testing.T) {
	quiet := func(string) {}
	for _, f := range []string{zipJava(t, "1.8.9"), zipJava(t, "1.12.2"), zipJava(t, "1.16"), zipJava(t, "1.21.1"), "../samples/farm.zip", "../samples/farm.mcworld"} {
		if _, err := os.Stat(f); err != nil {
			continue
		}
		area := Area{Radius: 10}
		m, big, from, _, err := readMap(f, filepath.Base(f), t.TempDir(), t.TempDir(), area, quiet)
		if err != nil {
			t.Fatal(f, err)
		}
		if m == nil {
			t.Fatal(f, "was big already", big.W, big.D)
		}
		root, err := unpack(f, t.TempDir(), 0)
		if err != nil {
			t.Fatal(err)
		}
		load := loadJava
		if from != "Java" {
			load = loadBedrock
		}
		list, err := load(root, nowhere, quiet)
		if err != nil {
			t.Fatal(err)
		}
		st, err := readTiles(root, list, load, rect{-160, -160, 159, 159}, t.TempDir(), quiet)
		if err != nil {
			t.Fatal(err)
		}
		o := st.model()
		if o.H != m.H || o.Ground != m.Ground {
			t.Errorf("%s: height %d and ground %d, against %d and %d", from, o.H, o.Ground, m.H, m.Ground)
		}
		o.Ground = m.Ground
		m.sameAs(t, o, from+" "+filepath.Base(f))
		a, b := m.Extras, o.extras(0, 0, o.W-1, o.D-1)
		x, y := tally(a), tally(b)
		t.Log(len(st.Tiles), "tiles;", hasWords(x), x)
		if len(a) != len(b) || !reflect.DeepEqual(x, y) {
			t.Errorf("details: %v against %v", x, y)
		}
	}
}

// TestJavaDetails reads sign text, chests, beds and pots as each generation of Java wrote them.
func TestJavaDetails(t *testing.T) {
	round := func(m map[string]any) map[string]any { // through real NBT, for the types a file gives
		b, err := nbt.MarshalEncoding(m, nbt.BigEndian)
		if err != nil {
			t.Fatal(err)
		}
		var o map[string]any
		if err := nbt.UnmarshalEncoding(b, &o, nbt.BigEndian); err != nil {
			t.Fatal(err)
		}
		return o
	}
	at := func(m map[string]any) map[string]any {
		m["x"], m["y"], m["z"] = int32(-5), int32(70), int32(33)
		return m
	}
	old := round(map[string]any{"Level": map[string]any{"TileEntities": []any{
		at(map[string]any{"id": "minecraft:sign", "Text1": `{"text":"Welcome"}`, "Text2": `{"extra":[{"text":"to ","bold":true},"town"],"text":""}`, "Text3": `""`, "Text4": "null"}),
		at(map[string]any{"id": "minecraft:chest", "Items": []any{map[string]any{"Slot": uint8(3), "id": "minecraft:melon", "Count": uint8(64)}, map[string]any{"Slot": uint8(26), "id": "minecraft:white_bed", "Count": uint8(1)}}}),
		at(map[string]any{"id": "minecraft:bed", "color": int32(11)}),
	}}})
	l := javaChunkExtras(old, -1, 2)
	if len(l) != 3 || l[0].Text != "Welcome\nto town" || l[0].X != -5 || l[0].Y != 70 || l[1].Items[0] != (Stack{3, "melon_block", 64, 0}) || l[1].Items[1] != (Stack{26, "bed", 1, 0}) || l[2].Color != 11 {
		t.Errorf("old: %+v", l)
	}
	data := make([]int64, 256)
	data[0] = 1<<4 | 2<<8 | 3<<12 // blocks 1, 2 and 3 of the section
	now := round(map[string]any{"DataVersion": int32(4189), "block_entities": []any{
		at(map[string]any{"id": "minecraft:sign", "front_text": map[string]any{"messages": []any{`"Bakery"`, `{"text":"open"}`, `""`, `""`}}, "back_text": map[string]any{"messages": []any{`""`, `"Bye"`, `""`, `""`}}}),
		at(map[string]any{"id": "minecraft:barrel", "Items": []any{map[string]any{"Slot": uint8(0), "id": "minecraft:sign", "count": int32(16)}, map[string]any{"Slot": uint8(1), "id": "minecraft:diamond", "count": int32(5)}}}),
	}, "sections": []any{map[string]any{"Y": uint8(0xfc), "block_states": map[string]any{"palette": []any{map[string]any{"Name": "minecraft:stone"},
		map[string]any{"Name": "minecraft:light_blue_bed", "Properties": map[string]any{"part": "foot", "facing": "north"}}, map[string]any{"Name": "minecraft:light_blue_bed", "Properties": map[string]any{"part": "head", "facing": "north"}}, map[string]any{"Name": "minecraft:potted_dead_bush"}}, "data": [256]int64(data)}}}})
	l = javaChunkExtras(now, 2, -3)
	if len(l) != 4 || l[0].Text != "Bakery\nopen" || l[0].Back != "\nBye" || l[1].Items[1] != (Stack{1, "diamond", 5, 0}) {
		t.Fatalf("new: %+v", l)
	}
	if b := l[2]; b.Kind != "bed" || b.Color != 3 || b.X != 33 || b.Y != -64 || b.Z != -48 {
		t.Errorf("bed: %+v", b)
	}
	if p := l[3]; p.Kind != "pot" || p.Plant != "deadbush" || p.X != 35 {
		t.Errorf("pot: %+v", p)
	}
}

// TestBigDesign builds the largest design an AI may ask for, through the same steps the app takes.
func TestBigDesign(t *testing.T) {
	d, err := parseDesign(`{"name":"Valley","parts":[{"op":"terrain","biome":"mountains","from":[0,0,0],"to":[511,0,511],"hills":1.3,"keep_flat":[[200,200,320,320]]},{"op":"preset","name":"castle","at":[230,0,230],"size":"large"},{"op":"sign","at":[255,1,322],"facing":"south","text":"Keep out","block":"oak"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	m, err := d.Build().finish()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%dx%dx%d in %.1f s, notes %v", m.W, m.H, m.D, time.Since(t0).Seconds(), m.Notes)
	if m.W != 512 || m.D != 512 || len(m.Notes) > 0 || tally(m.Extras)["sign"] != 1 {
		t.Error("something is missing", tally(m.Extras))
	}
	a := &app{dir: t.TempDir(), account: &Account{}}
	a.studio = openStudio(a)
	s := a.studio
	e, err := s.keep(m, "design", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.estimate(Source{Kind: "lib", ID: e.ID})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", *g)
	for _, r := range []int{1, 2, 3} {
		o, err := s.model(Source{Kind: "lib", ID: e.ID}, r)
		if err != nil {
			t.Fatal(err)
		}
		if x := o.extras(0, 0, o.W-1, o.D-1); tally(x)["sign"] != 1 || !strings.Contains(o.at(x[0].X, x[0].Y, x[0].Z).ID, "sign") {
			t.Errorf("turned %d, the sign isn't where its text is: %+v", r, x)
		}
	}
}

// TestPresetsSound runs the design checker over every preset at every size: no blocked doors, nothing hanging from air.
func TestPresetsSound(t *testing.T) {
	n := 0
	for i := range presets {
		p := &presets[i]
		seen := map[string]bool{}
		for z := range max(1, len(p.Sizes)) {
			size := "1"
			if len(p.Sizes) == 3 {
				size = `"` + []string{"small", "medium", "large"}[z] + `"` // words work as well as numbers
			}
			for _, st := range append([]string{""}, p.Styles...) {
				d, err := parseDesign(fmt.Sprintf(`{"name":"x","parts":[{"op":"preset","name":%q,"at":[0,0,0],"size":%s,"style":%q}]}`, p.ID, size, st))
				if err != nil {
					t.Fatal(err)
				}
				m, err := d.Build().finish()
				if err != nil {
					t.Fatal(err)
				}
				if n++; len(m.Notes) > 0 {
					t.Errorf("%s %s %s: %v", p.ID, size, st, m.Notes)
				}
				filled := 0
				for _, q := range m.V.Sections {
					for _, id := range q.B {
						if id != 0 {
							filled++
						}
					}
				}
				seen[fmt.Sprint(m.W, m.H, m.D, filled)] = true
			}
		}
		if len(p.Sizes) == 3 && len(seen) < 3 {
			t.Errorf("%s: its sizes come out the same", p.ID)
		}
	}
	t.Log(n, "checked")
}
