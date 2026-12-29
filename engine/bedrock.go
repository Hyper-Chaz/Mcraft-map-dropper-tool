package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/df-mc/dragonfly/server/world/chunk"
	"github.com/df-mc/goleveldb/leveldb"
	"github.com/df-mc/goleveldb/leveldb/opt"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

func decodeState(m map[string]any) (uint32, error) {
	return chunk.BlockPaletteEncoding{Blocks: world.DefaultBlockRegistry}.DecodeBlockState(m)
}

// saved turns a block as a file has it into one of the volume's own. The game's own list comes first. The library that
// brings old blocks up to date can be a version behind, and it swaps a block with a setting it doesn't know for a plain
// one: until 0.15.1 every repeater from a 1.26.70 map came out facing south, as they'd just been given a "locked" setting.
func (v *Volume) saved(m map[string]any) (uint16, error) {
	name, _ := m["name"].(string)
	st, ok := m["states"].(map[string]any)
	if ver, _ := m["version"].(int32); ok && ver >= 17694723 { // older ones are told apart by number
		if b := theBook(); b.has(name, st) {
			return v.Intern(name, st), nil
		} else if k := b.keys[name]; k != nil { // from a newer game: go by the settings that are known here
			p := map[string]any{}
			for n, x := range st {
				if k[n] {
					p[n] = x
				}
			}
			if len(p) < len(st) && b.has(name, p) {
				return v.Intern(name, p), nil
			}
		}
	}
	rid, err := decodeState(m)
	if err != nil {
		return 0, err
	}
	return v.InternRID(rid), nil
}

const (
	tagSubChunk    = 0x2f
	tagBlockEntity = 0x31
)

// loadBedrock reads the world database directly, so that one custom or damaged block never costs a whole chunk.
func loadBedrock(root string, area Area, progress func(string)) (*Volume, error) {
	world.DefaultBlockRegistry.Finalize()
	v := newVolume()
	v.Format = "Bedrock"
	if b, err := os.ReadFile(filepath.Join(root, "levelname.txt")); err == nil {
		v.Name = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile(filepath.Join(root, "level.dat")); err == nil && len(b) > 8 {
		var m map[string]any
		if nbt.UnmarshalEncoding(b[8:], &m, nbt.LittleEndian) == nil {
			for i, k := range []string{"SpawnX", "SpawnY", "SpawnZ"} {
				if n, ok := m[k].(int32); ok {
					v.Spawn[i] = n
				}
			}
			if n, ok := m["LevelName"].(string); ok && v.Name == "" {
				v.Name = n
			}
		}
	}
	dir := filepath.Join(root, "db")
	db, err := leveldb.OpenFile(dir, &opt.Options{BlockSize: 16 * opt.KiB})
	if err != nil {
		if db, err = leveldb.RecoverFile(dir, nil); err != nil {
			return nil, fmt.Errorf("could not open this Bedrock world: %w", err)
		}
	}
	defer db.Close()

	progress("Finding chunks")
	seen := map[[2]int32]bool{}
	var chunks [][2]int32
	it := db.NewIterator(nil, nil)
	for it.Next() {
		if k := it.Key(); len(k) == 10 && k[8] == tagSubChunk {
			c := [2]int32{int32(binary.LittleEndian.Uint32(k)), int32(binary.LittleEndian.Uint32(k[4:]))}
			if !seen[c] {
				seen[c] = true
				chunks = append(chunks, c)
			}
		}
	}
	it.Release()
	if len(chunks) == 0 {
		return nil, errors.New("this Bedrock world has no blocks that can be read. Very old worlds need opening and saving in Minecraft first")
	}
	area = area.resolve(chunks, v.Spawn)
	v.Area, v.Chunks = area, chunks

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
		key := binary.LittleEndian.AppendUint32(nil, uint32(c[0]))
		key = binary.LittleEndian.AppendUint32(key, uint32(c[1]))
		for y := int8(-4); y < 20; y++ {
			b, err := db.Get(append(key[:8:8], tagSubChunk, byte(y)), nil)
			if err != nil {
				continue
			}
			sec, err := v.decodeSub(b, cache)
			if err != nil {
				v.Skipped[err.Error()]++
				continue
			}
			if sec != nil {
				v.Sections[[3]int32{c[0], int32(y), c[1]}] = sec
			}
		}
		if b, err := db.Get(append(key[:8:8], tagBlockEntity), nil); err == nil {
			buf := bytes.NewBuffer(b)
			dec := nbt.NewDecoderWithEncoding(buf, nbt.LittleEndian)
			for buf.Len() > 0 {
				var m map[string]any
				if dec.Decode(&m) != nil {
					break
				}
				id, _ := m["id"].(string)
				v.noteLost(id, m["Items"])
			}
		}
	}
	return v, nil
}

var errOldSection = errors.New("section in the pre-2018 format")
var errBadSection = errors.New("damaged section")

// decodeSub decodes one 16x16x16 sub chunk. It returns nil if there is nothing in it.
func (v *Volume) decodeSub(b []byte, cache map[string]uint16) (sec *Section, err error) {
	defer func() {
		if r := recover(); r != nil {
			sec, err = nil, errBadSection
		}
	}()
	buf := bytes.NewBuffer(b)
	ver, _ := buf.ReadByte()
	layers := byte(1)
	switch ver {
	case 1:
	case 8, 9:
		layers, _ = buf.ReadByte()
		if ver == 9 {
			_, _ = buf.ReadByte()
		}
	default:
		return nil, errOldSection
	}
	sec = &Section{}
	used := false
	for l := byte(0); l < layers && l < 2; l++ {
		h, e := buf.ReadByte()
		if e != nil {
			return nil, errBadSection
		}
		bits := int(h >> 1)
		if bits == 127 {
			continue
		}
		if bits > 16 {
			return nil, errBadSection
		}
		var words []uint32
		count := int32(1)
		if bits > 0 {
			per := 32 / bits
			words = make([]uint32, (4096+per-1)/per)
			if e := binary.Read(buf, binary.LittleEndian, words); e != nil {
				return nil, errBadSection
			}
			if e := binary.Read(buf, binary.LittleEndian, &count); e != nil || count < 1 || count > 4096 {
				return nil, errBadSection
			}
		}
		pal, water := make([]uint16, count), make([]bool, count)
		for i := range pal {
			before := buf.Bytes()
			var m map[string]any
			if e := nbt.NewDecoderWithEncoding(buf, nbt.LittleEndian).Decode(&m); e != nil {
				return nil, errBadSection
			}
			name, _ := m["name"].(string)
			water[i] = strings.HasSuffix(name, "water")
			raw := string(before[:len(before)-buf.Len()])
			id, ok := cache[raw]
			if !ok {
				if n, e := v.saved(m); e == nil {
					id = n
				} else {
					v.Unknown[name] = true
				}
				cache[raw] = id
			}
			pal[i] = id
		}
		for i := 0; i < 4096; i++ {
			p := uint32(0)
			if bits > 0 {
				per := 32 / bits
				p = words[i/per] >> (uint(i%per) * uint(bits)) & (1<<uint(bits) - 1)
			}
			if int(p) >= len(pal) {
				return nil, errBadSection
			}
			// Bedrock orders blocks x, z, y.
			j := (i&15)<<8 | (i>>4&15)<<4 | i>>8
			if l == 0 {
				sec.B[j] = pal[p]
				used = used || pal[p] != 0
			} else if water[p] && sec.B[j] != 0 {
				if sec.Water == nil {
					sec.Water = map[uint16]struct{}{}
				}
				sec.Water[uint16(j)] = struct{}{}
			}
		}
	}
	if !used {
		return nil, nil
	}
	return sec, nil
}

// noteLost counts block entities whose contents this version does not copy.
func (v *Volume) noteLost(id string, items any) {
	l := strings.ToLower(strings.TrimPrefix(id, "minecraft:"))
	switch {
	case strings.Contains(l, "commandblock") || strings.Contains(l, "command_block"):
		v.Lost["command blocks"]++
	case strings.Contains(l, "sign"):
		v.Lost["signs"]++
	case strings.Contains(l, "spawner"):
		v.Lost["mob spawners"]++
	default:
		if s, ok := items.([]any); ok && len(s) > 0 {
			v.Lost["filled containers"]++
		}
	}
}

func loadStructure(b []byte) (*Volume, error) {
	world.DefaultBlockRegistry.Finalize()
	s, err := parseStructure(b)
	if err != nil {
		return nil, err
	}
	v := newVolume()
	v.Format = "Bedrock structure"
	ids := make([]uint16, len(s.Palette))
	water := make([]bool, len(ids))
	for i, m := range s.Palette {
		id, err := v.saved(m)
		if err != nil {
			n, _ := m["name"].(string)
			v.Unknown[n] = true
			continue
		}
		ids[i] = id
		n, _ := m["name"].(string)
		water[i] = strings.HasSuffix(n, "water")
	}
	i := 0
	for x := int32(0); x < s.Size[0]; x++ {
		for y := int32(0); y < s.Size[1]; y++ {
			for z := int32(0); z < s.Size[2]; z++ {
				if i < len(s.Layers[0]) {
					if p := s.Layers[0][i]; p >= 0 && int(p) < len(ids) && ids[p] != 0 {
						v.Set(x, y, z, ids[p])
						if len(s.Layers) > 1 && i < len(s.Layers[1]) {
							if q := s.Layers[1][i]; q >= 0 && int(q) < len(water) && water[q] {
								v.logWater(x, y, z)
							}
						}
					}
				}
				i++
			}
		}
	}
	if _, _, ok := v.Bounds(); !ok {
		for n := range v.Unknown {
			return nil, fmt.Errorf("The blocks in this file come from an add-on (%s), and MapDrop can only place Minecraft's own blocks.", n)
		}
		return nil, errors.New("There are no blocks in this structure file.")
	}
	return v, nil
}

func (v *Volume) logWater(x, y, z int32) {
	s := v.section(x>>4, y>>4, z>>4)
	if s.Water == nil {
		s.Water = map[uint16]struct{}{}
	}
	s.Water[uint16((y&15)<<8|(z&15)<<4|(x&15))] = struct{}{}
}
