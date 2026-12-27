package main

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/df-mc/dragonfly/server/world"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

// Many download sites offer schematics as well as worlds. These are the three kinds: .schem (WorldEdit), .litematic
// (Litematica) and the older .schematic. All hold Java blocks, so they go through the same translation as a Java world.

var errSchematic = errors.New("this schematic couldn't be read. It may be damaged, or not finished downloading")

const maxSchematic = 120 << 20 // blocks

func isSchematic(file string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	h := make([]byte, 2)
	_, _ = io.ReadFull(f, h)
	return h[0] == 0x1f && h[1] == 0x8b
}

func readSchematic(file, name string) (v *Volume, l []Extra, err error) {
	defer func() {
		if e := recover(); e != nil {
			v, l, err = nil, nil, errSchematic
		}
	}()
	f, err := os.Open(file)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, nil, errSchematic
	}
	b, err := io.ReadAll(io.LimitReader(z, 384<<20))
	if err != nil {
		return nil, nil, errSchematic
	}
	var m map[string]any
	if err := nbt.NewDecoderWithEncoding(bytes.NewReader(b), nbt.BigEndian).Decode(&m); err != nil {
		return nil, nil, errSchematic
	}
	world.DefaultBlockRegistry.Finalize()
	v = newVolume()
	v.Format, v.Name = "Java", strings.TrimSuffix(name, filepath.Ext(name))
	if s, ok := m["Schematic"].(map[string]any); ok { // newer .schem files wrap everything once more
		m = s
	}
	cache := map[string]uint16{}
	note := func(x any, ox, oy, oz int32) { // signs, chests and so on
		e, _ := x.(map[string]any)
		if e == nil {
			return
		}
		t := map[string]any{}
		for k, q := range e {
			t[k] = q
		}
		if d, ok := e["Data"].(map[string]any); ok {
			for k, q := range d {
				t[k] = q
			}
		}
		if id, ok := e["Id"].(string); ok {
			t["id"] = id
		}
		if p := anyArr[int32](e["Pos"]); len(p) == 3 {
			t["x"], t["y"], t["z"] = p[0], p[1], p[2]
		}
		if q, ok := javaExtra(t); ok {
			q.X, q.Y, q.Z = q.X+ox, q.Y+oy, q.Z+oz
			l = append(l, q)
		}
	}
	list := func(x any) []any { a, _ := x.([]any); return a }
	fits := func(w, h, d int32) bool {
		return w > 0 && h > 0 && d > 0 && w <= maxImport && d <= maxImport && h <= 512 && int64(w)*int64(h)*int64(d) <= maxSchematic
	}
	tooBig := errors.New("this schematic is too big. MapDrop can take up to 2,048 by 2,048 blocks, 512 high, and 120 million blocks in all")
	put := func(x, y, z int32, id uint16, wet bool) {
		if id == 0 {
			return
		}
		v.Set(x, y, z, id)
		if wet {
			v.logWater(x, y, z)
		}
	}
	w, h, d := int32(asInt(m["Width"])&0xffff), int32(asInt(m["Height"])&0xffff), int32(asInt(m["Length"])&0xffff)
	switch {
	case m["Regions"] != nil:
		all, _ := m["Regions"].(map[string]any)
		type region struct {
			at, size [3]int32
			r        map[string]any
		}
		var rs []region
		lo := [3]int32{1 << 30, 1 << 30, 1 << 30}
		hi := [3]int32{-1 << 30, -1 << 30, -1 << 30}
		for _, x := range all {
			r, _ := x.(map[string]any)
			p, _ := r["Position"].(map[string]any)
			s, _ := r["Size"].(map[string]any)
			var q region
			q.r = r
			for i, k := range []string{"x", "y", "z"} {
				q.at[i], q.size[i] = int32(asInt(p[k])), int32(asInt(s[k]))
				if q.size[i] < 0 { // measured backwards from its corner
					q.at[i] += q.size[i] + 1
					q.size[i] = -q.size[i]
				}
				lo[i], hi[i] = min(lo[i], q.at[i]), max(hi[i], q.at[i]+q.size[i])
			}
			rs = append(rs, q)
		}
		if len(rs) == 0 {
			return nil, nil, errSchematic
		}
		if !fits(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2]) {
			return nil, nil, tooBig
		}
		for _, q := range rs {
			pal := list(q.r["BlockStatePalette"])
			data := longs(q.r["BlockStates"])
			ids, wet := make([]uint16, len(pal)), make([]bool, len(pal))
			for i, p := range pal {
				e, _ := p.(map[string]any)
				n, _ := e["Name"].(string)
				pr, _ := e["Properties"].(map[string]any)
				ids[i], wet[i] = v.javaState(n, pr, cache), pr["waterlogged"] == "true"
			}
			bits := 2
			for 1<<bits < len(pal) {
				bits++
			}
			o := [3]int32{q.at[0] - lo[0], q.at[1] - lo[1], q.at[2] - lo[2]}
			i := 0
			for y := range q.size[1] {
				for z := range q.size[2] {
					for x := range q.size[0] {
						bit := i * bits
						i++
						if bit>>6 >= len(data) {
							continue
						}
						p := uint64(data[bit>>6]) >> (uint(bit) & 63)
						if n := bit&63 + bits; n > 64 && bit>>6+1 < len(data) {
							p |= uint64(data[bit>>6+1]) << uint(64-bit&63)
						}
						if p &= 1<<uint(bits) - 1; int(p) < len(ids) {
							put(o[0]+x, o[1]+y, o[2]+z, ids[p], wet[p])
						}
					}
				}
			}
			for _, x := range list(q.r["TileEntities"]) {
				note(x, o[0], o[1], o[2])
			}
		}
	case m["Palette"] != nil || m["Blocks"] != nil && len(byteArr(m["Blocks"])) == 0:
		pal, data, bes := m["Palette"], byteArr(m["BlockData"]), list(m["BlockEntities"])
		if b, ok := m["Blocks"].(map[string]any); ok {
			pal, data, bes = b["Palette"], byteArr(b["Data"]), list(b["BlockEntities"])
		}
		if bes == nil {
			bes = list(m["TileEntities"])
		}
		p, _ := pal.(map[string]any)
		if len(p) == 0 || len(data) == 0 {
			return nil, nil, errSchematic
		}
		if !fits(w, h, d) {
			return nil, nil, tooBig
		}
		ids, wet := make([]uint16, 1<<16), make([]bool, 1<<16)
		for k, n := range p {
			i := int(asInt(n))
			if i < 0 || i >= len(ids) {
				continue
			}
			name, pr := splitState(k)
			q := map[string]any{}
			for a, b := range pr {
				q[a] = b
			}
			ids[i], wet[i] = v.javaState(name, q, cache), pr["waterlogged"] == "true"
		}
		at := 0
		for y := range h {
			for z := range d {
				for x := range w {
					n, s := 0, 0
					for at < len(data) {
						c := data[at]
						at++
						n |= int(c&127) << s
						if s += 7; c < 128 || s > 21 {
							break
						}
					}
					if n < len(ids) {
						put(x, y, z, ids[n], wet[n])
					}
				}
			}
		}
		for _, x := range bes {
			note(x, 0, 0, 0)
		}
	case m["Blocks"] != nil:
		blocks, meta := byteArr(m["Blocks"]), byteArr(m["Data"])
		if !fits(w, h, d) {
			return nil, nil, tooBig
		}
		if len(blocks) != int(w)*int(h)*int(d) {
			return nil, nil, errSchematic
		}
		for sy := int32(0); sy < h; sy += 16 {
			for sz := int32(0); sz < d; sz += 16 {
				for sx := int32(0); sx < w; sx += 16 {
					b, q := make([]byte, 4096), make([]byte, 2048)
					for y := sy; y < min(h, sy+16); y++ {
						for z := sz; z < min(d, sz+16); z++ {
							for x := sx; x < min(w, sx+16); x++ {
								i := (int(y)*int(d)+int(z))*int(w) + int(x)
								o := (y&15)<<8 | (z&15)<<4 | x&15
								b[o] = blocks[i]
								if i < len(meta) {
									q[o>>1] |= meta[i] & 15 << (uint(o&1) * 4)
								}
							}
						}
					}
					v.legacySection([2]int32{sx >> 4, sz >> 4}, sy>>4, b, q)
				}
			}
		}
		v.joinPairs()
		for _, x := range list(m["TileEntities"]) {
			note(x, 0, 0, 0)
		}
	default:
		return nil, nil, errSchematic
	}
	return v, l, nil
}
