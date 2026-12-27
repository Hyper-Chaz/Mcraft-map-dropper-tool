package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"compress/zlib"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/df-mc/dragonfly/server/world"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

//go:embed assets/j2b.txt.gz
var j2bGz []byte

//go:embed assets/legacy.txt.gz
var legacyGz []byte

type variant struct {
	props map[string]string
	out   string
}

var javaTables = sync.OnceValue(func() (t struct {
	exact  map[string]string
	byName map[string][]variant
	legacy [4096]string
}) {
	t.exact, t.byName = map[string]string{}, map[string][]variant{}
	each(j2bGz, func(k, b string) {
		t.exact[k] = b
		n, p := splitState(k)
		t.byName[n] = append(t.byName[n], variant{p, b})
	})
	each(legacyGz, func(k, b string) {
		id, meta, _ := strings.Cut(k, ":")
		i, _ := strconv.Atoi(id)
		m, _ := strconv.Atoi(meta)
		if i < 256 && m < 16 {
			t.legacy[i<<4|m] = b
		}
	})
	return
})

func each(gz []byte, f func(k, v string)) {
	r, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		panic(err)
	}
	s := bufio.NewScanner(r)
	for s.Scan() {
		if k, v, ok := strings.Cut(s.Text(), "\t"); ok {
			f(k, v)
		}
	}
}

func splitState(s string) (string, map[string]string) {
	n, rest, _ := strings.Cut(s, "[")
	p := map[string]string{}
	for _, kv := range strings.Split(strings.TrimSuffix(rest, "]"), ",") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			p[k] = v
		}
	}
	return n, p
}

// Names that changed between Java versions, old to new.
var javaRenames = map[string]string{
	"grass": "short_grass", "grass_path": "dirt_path", "sign": "oak_sign", "wall_sign": "oak_wall_sign", "chain": "iron_chain",
}

// javaToBedrock maps a Java block to a Bedrock state, tolerating properties that differ between versions.
func (v *Volume) javaToBedrock(name string, props map[string]string) uint16 {
	t := javaTables()
	name = "minecraft:" + strings.TrimPrefix(name, "minecraft:")
	short := name[10:]
	if short == "air" || short == "cave_air" || short == "void_air" {
		return 0
	}
	vs := t.byName[name]
	if vs == nil {
		if r, ok := javaRenames[short]; ok {
			vs = t.byName["minecraft:"+r]
		}
	}
	if vs == nil {
		v.Unknown[name] = true
		return 0
	}
	if strings.HasSuffix(short, "_wall") {
		// Walls were true/false before 1.16.
		p := map[string]string{}
		for k, x := range props {
			if k != "up" && k != "waterlogged" {
				x = map[string]string{"true": "low", "false": "none"}[x] + strings.NewReplacer("true", "", "false", "").Replace(x)
			}
			p[k] = x
		}
		props = p
	}
	best, score := vs[0].out, -1
	for _, c := range vs {
		s := 0
		for k, x := range c.props {
			if props[k] == x {
				s += 4
			} else if _, ok := props[k]; !ok && (x == "false" || x == "none" || x == "0" || x == "bottom" || x == "single") {
				s++
			}
		}
		if s > score {
			best, score = c.out, s
		}
	}
	bn, bp := splitState(best)
	state := map[string]any{}
	for k, x := range bp {
		switch {
		case x == "true":
			state[k] = uint8(1)
		case x == "false":
			state[k] = uint8(0)
		default:
			if n, err := strconv.Atoi(x); err == nil {
				state[k] = int32(n)
			} else {
				state[k] = x
			}
		}
	}
	rid, err := decodeState(map[string]any{"name": bn, "states": state, "version": int32(1<<24 | 26<<16 | 30<<8)})
	if err != nil {
		v.Unknown[name] = true
		return 0
	}
	return v.InternRID(rid)
}

func loadJava(root string, area Area, progress func(string)) (*Volume, error) {
	world.DefaultBlockRegistry.Finalize()
	v := newVolume()
	v.Format = "Java"
	if f, err := os.Open(filepath.Join(root, "level.dat")); err == nil {
		if z, err := gzip.NewReader(f); err == nil {
			b, _ := io.ReadAll(io.LimitReader(z, 64<<20))
			var m map[string]any
			if nbt.UnmarshalEncoding(b, &m, nbt.BigEndian) == nil {
				d, _ := m["Data"].(map[string]any)
				v.Name, _ = d["LevelName"].(string)
				for i, k := range []string{"SpawnX", "SpawnY", "SpawnZ"} {
					if n, ok := d[k].(int32); ok {
						v.Spawn[i] = n
					}
				}
				if s, ok := d["spawn"].(map[string]any); ok {
					if p, ok := s["pos"].([3]int32); ok {
						v.Spawn = p
					} else if p, ok := s["pos"].([]int32); ok && len(p) == 3 {
						v.Spawn = [3]int32(p)
					}
				}
			}
		}
		f.Close()
	}
	files := regionFiles(root)
	if len(files) == 0 {
		return nil, errors.New("this Java world has no region files, so there's nothing to copy")
	}
	progress("Finding chunks")
	type ref struct {
		file string
		off  int64
		size int
	}
	refs := map[[2]int32]ref{}
	var chunks [][2]int32
	for _, fn := range files {
		var rx, rz int32
		if n, _ := fmt.Sscanf(filepath.Base(fn), "r.%d.%d.mca", &rx, &rz); n != 2 {
			continue
		}
		f, err := os.Open(fn)
		if err != nil {
			continue
		}
		var h [4096]byte
		if _, err := io.ReadFull(f, h[:]); err == nil {
			for i := 0; i < 1024; i++ {
				if e := binary.BigEndian.Uint32(h[i*4:]); e != 0 {
					c := [2]int32{rx<<5 + int32(i&31), rz<<5 + int32(i>>5)}
					refs[c] = ref{fn, int64(e>>8) * 4096, int(e&255) * 4096}
					chunks = append(chunks, c)
				}
			}
		}
		f.Close()
	}
	if len(chunks) == 0 {
		return nil, errors.New("this Java world has no chunks that can be read")
	}
	sort.Slice(chunks, func(i, j int) bool {
		a, b := chunks[i], chunks[j]
		return a[0] < b[0] || a[0] == b[0] && a[1] < b[1]
	})
	area = area.resolve(chunks, v.Spawn)
	v.Area, v.Chunks = area, chunks
	open := map[string]*os.File{}
	defer func() {
		for _, f := range open {
			f.Close()
		}
	}()
	cache := map[string]uint16{}
	n := 0
	for _, c := range chunks {
		if !area.has(c[0], c[1]) {
			continue
		}
		if n%64 == 0 {
			progress(fmt.Sprintf("Reading chunk %d", n))
		}
		n++
		r := refs[c]
		f := open[r.file]
		if f == nil {
			var err error
			if f, err = os.Open(r.file); err != nil {
				continue
			}
			open[r.file] = f
		}
		if err := v.javaChunk(f, r.off, r.size, c, cache); err != nil {
			v.Skipped[err.Error()]++
		}
	}
	v.joinPairs()
	return v, nil
}

// joinPairs completes doors and tall plants from numeric-id worlds: the lower half of a door knows its
// direction and whether it's open, the upper half its hinge; the upper half of a plant doesn't know its kind.
func (v *Volume) joinPairs() {
	t := javaTables()
	for p, up := range v.pairs {
		if up&8 == 0 {
			continue
		}
		q := [3]int32{p[0], p[1] - 1, p[2]}
		lo, ok := v.pairs[q]
		if !ok || lo>>4 != up>>4 || lo&8 != 0 {
			continue
		}
		n, st := splitState(t.legacy[lo])
		if up>>4 != 175 {
			st["hinge"] = map[bool]string{false: "left", true: "right"}[up&1 == 1]
			st["half"] = "lower"
			v.Set(q[0], q[1], q[2], v.javaToBedrock(n, st))
		}
		st["half"] = "upper"
		v.Set(p[0], p[1], p[2], v.javaToBedrock(n, st))
	}
}

// regionFiles lists the overworld's region files. Other dimensions live in deeper folders.
func regionFiles(root string) []string {
	for _, d := range []string{"region", "dimensions/minecraft/overworld/region"} {
		if m, _ := filepath.Glob(filepath.Join(root, d, "*.mca")); len(m) > 0 {
			sort.Strings(m)
			return m
		}
	}
	return nil
}

var errChunk = errors.New("damaged chunk")

func (v *Volume) javaChunk(f *os.File, off int64, size int, c [2]int32, cache map[string]uint16) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errChunk
		}
	}()
	raw := make([]byte, size)
	n, _ := f.ReadAt(raw, off)
	raw = raw[:n]
	if n < 5 {
		return errChunk
	}
	l := int(binary.BigEndian.Uint32(raw))
	if l < 1 || 4+l > n {
		return errChunk
	}
	var r io.Reader = bytes.NewReader(raw[5 : 4+l])
	switch raw[4] {
	case 1:
		r, err = gzip.NewReader(r)
	case 2:
		r, err = zlib.NewReader(r)
	case 3:
	default:
		return errors.New("chunk with unsupported compression")
	}
	if err != nil {
		return errChunk
	}
	b, err := io.ReadAll(io.LimitReader(r, 256<<20))
	if err != nil {
		return errChunk
	}
	var m map[string]any
	if err := nbt.UnmarshalEncoding(b, &m, nbt.BigEndian); err != nil {
		return errChunk
	}
	lv := m
	if x, ok := m["Level"].(map[string]any); ok {
		lv = x
	}
	dv, _ := m["DataVersion"].(int32)
	secs, _ := lv["sections"].([]any)
	if secs == nil {
		secs, _ = lv["Sections"].([]any)
	}
	for _, x := range secs {
		s, _ := x.(map[string]any)
		yb, _ := s["Y"].(uint8)
		y := int32(int8(yb))
		var pal []any
		var data []int64
		if bs, ok := s["block_states"].(map[string]any); ok {
			pal, _ = bs["palette"].([]any)
			data = longs(bs["data"])
		} else if p, ok := s["Palette"].([]any); ok {
			pal, data = p, longs(s["BlockStates"])
		} else if blocks := byteArr(s["Blocks"]); len(blocks) == 4096 {
			v.legacySection(c, y, blocks, byteArr(s["Data"]))
			continue
		}
		if len(pal) == 0 {
			continue
		}
		ids, wet := make([]uint16, len(pal)), make([]bool, len(pal))
		used := false
		for i, p := range pal {
			e, _ := p.(map[string]any)
			name, _ := e["Name"].(string)
			pr, _ := e["Properties"].(map[string]any)
			ids[i] = v.javaState(name, pr, cache)
			wet[i] = pr["waterlogged"] == "true"
			used = used || ids[i] != 0
		}
		if !used {
			continue
		}
		bits := 4
		for 1<<bits < len(pal) {
			bits++
		}
		sec := &Section{}
		for i := 0; i < 4096; i++ {
			p := uint64(0)
			if len(data) > 0 {
				if dv != 0 && dv < 2529 { // before 20w17a entries span two longs
					bit := i * bits
					p = uint64(data[bit>>6]) >> (uint(bit) & 63)
					if o := bit&63 + bits; o > 64 {
						p |= uint64(data[bit>>6+1]) << uint(64-bit&63)
					}
				} else {
					per := 64 / bits
					p = uint64(data[i/per]) >> (uint(i%per) * uint(bits))
				}
				p &= 1<<uint(bits) - 1
			}
			sec.B[i] = ids[p]
			if wet[p] && ids[p] != 0 {
				if sec.Water == nil {
					sec.Water = map[uint16]struct{}{}
				}
				sec.Water[uint16(i)] = struct{}{}
			}
		}
		v.Sections[[3]int32{c[0], y, c[1]}] = sec
	}
	bes, _ := lv["block_entities"].([]any)
	if bes == nil {
		bes, _ = lv["TileEntities"].([]any)
	}
	for _, x := range bes {
		if e, ok := x.(map[string]any); ok {
			id, _ := e["id"].(string)
			v.noteLost(id, e["Items"])
		}
	}
	return nil
}

func (v *Volume) javaState(name string, pr map[string]any, cache map[string]uint16) uint16 {
	keys := make([]string, 0, len(pr))
	for k := range pr {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(name)
	p := make(map[string]string, len(pr))
	for _, k := range keys {
		s, _ := pr[k].(string)
		p[k] = s
		b.WriteString("," + k + "=" + s)
	}
	if id, ok := cache[b.String()]; ok {
		return id
	}
	id := v.javaToBedrock(name, p)
	cache[b.String()] = id
	return id
}

// legacySection reads the numeric block ids used up to Java 1.12.
func (v *Volume) legacySection(c [2]int32, y int32, blocks, meta []byte) {
	t := javaTables()
	if v.legacy == nil {
		v.legacy = map[uint16]uint16{}
	}
	sec := &Section{}
	used := false
	for i := 0; i < 4096; i++ {
		k := uint16(blocks[i]) << 4
		if len(meta) == 2048 {
			k |= uint16(meta[i>>1]>>(uint(i&1)*4)) & 15
		}
		if b := blocks[i]; b == 64 || b == 71 || b >= 193 && b <= 197 || b == 175 {
			// Doors and tall plants split their state across two blocks.
			v.pairs[[3]int32{c[0]<<4 | int32(i&15), y<<4 | int32(i>>8), c[1]<<4 | int32(i>>4&15)}] = k
		}
		id, ok := v.legacy[k]
		if !ok {
			name := t.legacy[k]
			if name == "" {
				name = t.legacy[k&^15]
			}
			if name != "" {
				n, p := splitState(name)
				id = v.javaToBedrock(n, p)
			} else {
				v.Unknown[fmt.Sprintf("block id %d", k>>4)] = true
			}
			v.legacy[k] = id
		}
		sec.B[i] = id
		used = used || id != 0
	}
	if used {
		v.Sections[[3]int32{c[0], y, c[1]}] = sec
	}
}

func longs(x any) []int64 {
	switch a := x.(type) {
	case []int64:
		return a
	}
	return anyArr[int64](x)
}

func byteArr(x any) []byte {
	if b, ok := x.([]byte); ok {
		return b
	}
	return anyArr[byte](x)
}
