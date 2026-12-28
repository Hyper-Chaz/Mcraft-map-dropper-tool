package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/df-mc/goleveldb/leveldb"
	"github.com/df-mc/goleveldb/leveldb/opt"
)

// Reading downloaded maps into the library. Ordinary ones are read exactly as before. Bigger areas are read, saved and
// forgotten a tile at a time, so a map's size is limited by the phone's storage rather than its memory.

type rect struct{ X1, Z1, X2, Z2 int32 }

func (r rect) hits(x1, z1, x2, z2 int32) bool {
	return r.X1 <= x2 && x1 <= r.X2 && r.Z1 <= z2 && z1 <= r.Z2
}

// nowhere is an area no map reaches, for asking a loader only for its list of chunks.
var nowhere = Area{CX: 1 << 29, CZ: 1 << 29, Radius: 1}

// readMap opens a map file. It returns a model held in memory, or for big areas a tile store under dir.
func readMap(file, name, work, dir string, area Area, say func(string)) (m *Model, big *tileStore, from string, used *Area, err error) {
	head := make([]byte, 2)
	if f, e := os.Open(file); e == nil {
		_, _ = f.Read(head)
		f.Close()
	}
	if isSchematic(file) {
		say("Reading the schematic")
		v, l, err := readSchematic(file, name)
		if err != nil {
			return nil, nil, "", nil, err
		}
		lo, _, _ := v.Bounds()
		if m, err = importModel(v); err == nil {
			m.Extras = m.place(l, lo)
		}
		return m, nil, "Schematic", nil, err
	}
	if string(head) != "PK" { // a .mcstructure, or something that needs explaining
		v, err := LoadMap(file, structureName(file, name), work, area, say)
		if err != nil {
			return nil, nil, "", nil, err
		}
		lo, _, _ := v.Bounds()
		if m, err = importModel(v); err == nil {
			b, _ := os.ReadFile(file)
			m.Extras = m.place(structureExtras(b), lo)
		}
		return m, nil, v.Format, nil, err
	}
	say("Unpacking")
	root, err := unpack(file, work, 0)
	if err != nil {
		return nil, nil, "", nil, err
	}
	load := loadJava
	if st, e := os.Stat(filepath.Join(root, "db")); e == nil && st.IsDir() {
		load = loadBedrock
	}
	list, err := load(root, nowhere, say)
	if err != nil {
		return nil, nil, "", nil, err
	}
	if list.Name == "" {
		list.Name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	area = area.resolve(list.Chunks, list.Spawn)
	r := rect{1 << 30, 1 << 30, -1 << 30, -1 << 30}
	n := 0
	for _, c := range list.Chunks {
		if area.has(c[0], c[1]) {
			n++
			r = rect{min(r.X1, c[0]<<4), min(r.Z1, c[1]<<4), max(r.X2, c[0]<<4+15), max(r.Z2, c[1]<<4+15)}
		}
	}
	if n == 0 {
		return nil, nil, "", nil, errors.New("there are no blocks in this part of the map")
	}
	if area.Radius > 0 {
		used = &area
	}
	if n <= 400 && int64(r.X2-r.X1)*int64(r.Z2-r.Z1) < 1<<20 {
		v, err := load(root, area, say)
		if err != nil {
			return nil, nil, "", nil, err
		}
		v.Name = list.Name
		lo, _, _ := v.Bounds()
		if m, err = importModel(v); err != nil {
			return nil, nil, "", nil, err
		}
		say("Reading signs and chests")
		var l []Extra
		if v.Format == "Java" {
			l = javaExtras(root, area.has)
		} else if db := openDB(root); db != nil {
			for _, c := range v.Chunks {
				if area.has(c[0], c[1]) {
					l = append(l, bedrockChunkExtras(db, c[0], c[1])...)
				}
			}
			db.Close()
		}
		m.Extras = m.place(l, lo)
		return m, nil, v.Format, used, nil
	}
	// Too big for one go: at most maxImport a side, round the middle of what was asked for.
	if r.X2-r.X1 >= maxImport || r.Z2-r.Z1 >= maxImport {
		cx, cz := (r.X1+r.X2)/2, (r.Z1+r.Z2)/2
		if area.Radius == 0 && list.Spawn[0] >= r.X1 && list.Spawn[0] <= r.X2 && list.Spawn[2] >= r.Z1 && list.Spawn[2] <= r.Z2 {
			cx, cz = list.Spawn[0], list.Spawn[2]
		}
		const h = maxImport / 2
		fit := func(c, lo, hi int32) int32 { // no point reaching past the edge of the map
			if hi-lo < maxImport {
				return (lo + hi + 1) / 2 &^ 15
			}
			return max(lo+h, min(hi+1-h, c)) &^ 15
		}
		cx, cz = fit(cx, r.X1, r.X2), fit(cz, r.Z1, r.Z2)
		r = rect{max(r.X1, cx-h), max(r.Z1, cz-h), min(r.X2, cx+h-1), min(r.Z2, cz+h-1)}
		used = &Area{CX: cx, CZ: cz, Radius: maxImport / 32}
	}
	big, err = readTiles(root, list, load, r, dir, say)
	return nil, big, list.Format, used, err
}

func openDB(root string) *leveldb.DB {
	db, err := leveldb.OpenFile(filepath.Join(root, "db"), &opt.Options{BlockSize: 16 * opt.KiB, ReadOnly: true})
	if err != nil {
		return nil
	}
	return db
}

// place moves details from map positions to model positions, dropping any whose block wasn't read.
func (m *Model) place(l []Extra, lo [3]int32) []Extra {
	for i := range l {
		l[i].X, l[i].Y, l[i].Z = l[i].X-lo[0], l[i].Y-lo[1], l[i].Z-lo[2]
	}
	l = fits(l, func(x, y, z int32) State {
		if x < 0 || y < 0 || z < 0 || x >= m.W || y >= m.H || z >= m.D {
			return State{}
		}
		return m.V.States[m.V.At(x, y, z)]
	})
	sort.Slice(l, func(i, j int) bool {
		a, b := l[i], l[j]
		return a.X < b.X || a.X == b.X && (a.Z < b.Z || a.Z == b.Z && a.Y < b.Y)
	})
	return l
}

func readTiles(root string, list *Volume, load func(string, Area, func(string)) (*Volume, error), r rect, dir string, say func(string)) (*tileStore, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	t := &tileStore{dir: dir, Name: list.Name, Format: list.Format, Tiles: map[string]bool{}, Has: map[string]int{}}
	var db *leveldb.DB
	if list.Format != "Java" {
		if db = openDB(root); db == nil {
			return nil, errors.New("could not open this Bedrock world")
		}
		defer db.Close()
	}
	have := map[[2]int32][][2]int32{} // chunks by 256-block square
	for _, c := range list.Chunks {
		if r.hits(c[0]<<4, c[1]<<4, c[0]<<4+15, c[1]<<4+15) {
			k := [2]int32{c[0] >> 4, c[1] >> 4}
			have[k] = append(have[k], c)
		}
	}
	keys := make([][2]int32, 0, len(have))
	for k := range have {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i][0] < keys[j][0] || keys[i][0] == keys[j][0] && keys[i][1] < keys[j][1]
	})
	lo, hi := [3]int32{1 << 30, 1 << 30, 1 << 30}, [3]int32{-1 << 30, -1 << 30, -1 << 30}
	land := map[[2]int32]*[256]int16{}
	for i, k := range keys {
		what := fmt.Sprintf("Reading section %d of %d", i+1, len(keys))
		say(what)
		in := map[[2]int32]bool{}
		for _, c := range have[k] {
			in[c] = true
		}
		var v *Volume
		var ex []Extra
		var err error
		if db == nil {
			if v, err = load(root, Area{CX: k[0]<<8 + 128, CZ: k[1]<<8 + 128, Radius: 8}, func(string) {}); err != nil {
				return nil, err
			}
			ex = javaExtras(root, func(cx, cz int32) bool { return in[[2]int32{cx, cz}] })
		} else {
			v = newVolume()
			v.Format = list.Format
			cache := map[string]uint16{}
			for _, c := range have[k] {
				key := binary.LittleEndian.AppendUint32(nil, uint32(c[0]))
				key = binary.LittleEndian.AppendUint32(key, uint32(c[1]))
				for y := int8(-4); y < 20; y++ {
					b, err := db.Get(append(key[:8:8], tagSubChunk, byte(y)), nil)
					if err != nil {
						continue
					}
					if sec, err := v.decodeSub(b, cache); err == nil && sec != nil {
						v.Sections[[3]int32{c[0], int32(y), c[1]}] = sec
					}
				}
				ex = append(ex, bedrockChunkExtras(db, c[0], c[1])...)
			}
		}
		ex = fits(ex, func(x, y, z int32) State { return v.States[v.At(x, y, z)] })
		ground := make([]bool, len(v.States))
		for j, s := range v.States {
			ground[j] = j > 0 && groundBlock(lookOf(s))
		}
		parts := map[[2]int32]*Volume{}
		for _, sk := range sortedSections(v) {
			if !in[[2]int32{sk[0], sk[2]}] {
				continue
			}
			s := v.Sections[sk]
			any := false
			for j, b := range s.B {
				if b == 0 || v.States[b].Pass == passSkip {
					continue
				}
				any = true
				p := [3]int32{sk[0]<<4 | int32(j&15), sk[1]<<4 | int32(j>>8), sk[2]<<4 | int32(j>>4&15)}
				for a := range p {
					lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
				}
			}
			if !any {
				continue
			}
			tk := [2]int32{sk[0] >> 3, sk[2] >> 3}
			p := parts[tk]
			if p == nil {
				p = newVolume()
				p.Name, p.Format, p.States, p.index = v.Name, v.Format, v.States, v.index
				parts[tk] = p
			}
			p.Sections[sk] = s
		}
		for _, c := range have[k] { // how high the ground is in each column, to find where it should meet a flat world
			h := new([256]int16)
			for q := range h {
				x, z := c[0]<<4+int32(q&15), c[1]<<4+int32(q>>4)
				h[q] = -999
				for y := int32(319); y >= -64; y-- {
					if y&15 == 15 && v.Sections[[3]int32{c[0], y >> 4, c[1]}] == nil {
						y -= 15
						continue
					}
					if ground[v.At(x, y, z)] {
						h[q] = int16(y)
						break
					}
				}
			}
			land[c] = h
		}
		for tk, p := range parts {
			m := &Model{V: p}
			for _, e := range ex {
				if e.X>>7 == tk[0] && e.Z>>7 == tk[1] {
					m.Extras = append(m.Extras, e)
					t.Has[e.Kind]++
				}
			}
			key := tileKey(tk[0], tk[1])
			if err := m.save(filepath.Join(dir, key+".vol")); err != nil {
				return nil, fmt.Errorf("the phone couldn't save this map. It may be out of storage: %w", err)
			}
			t.Tiles[key] = true
		}
	}
	if lo[0] > hi[0] {
		return nil, errors.New("there are no blocks in this part of the map")
	}
	t.X, t.Y, t.Z = lo[0], lo[1], lo[2]
	t.W, t.H, t.D = hi[0]-lo[0]+1, hi[1]-lo[1]+1, hi[2]-lo[2]+1
	edge := map[int32]int{} // as for smaller maps, the ground is the commonest height round the edge
	for c, h := range land {
		for q, y := range h {
			x, z := c[0]<<4+int32(q&15), c[1]<<4+int32(q>>4)
			if d := min(x-lo[0], z-lo[2], hi[0]-x, hi[2]-z); d >= 0 && d < 8 && y > -999 {
				edge[int32(y)-lo[1]]++
			}
		}
	}
	best := -1
	for y, c := range edge {
		if c > best || c == best && y < t.Ground {
			best, t.Ground = c, y
		}
	}
	return t, t.save()
}
