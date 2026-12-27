package main

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

// castleFile writes a structure the size of a real one that wouldn't open, with the labels the game writes and some it might add.
func castleFile(t *testing.T, w, h, d int32) []byte {
	t.Helper()
	st := func(n string, s map[string]any) map[string]any {
		return map[string]any{"name": "minecraft:" + n, "states": s, "version": int32(18168865)}
	}
	pal := []any{st("air", map[string]any{}), st("stone_bricks", map[string]any{}), st("dark_oak_door", map[string]any{"door_hinge_bit": uint8(0), "minecraft:cardinal_direction": "east", "open_bit": uint8(0), "upper_block_bit": uint8(0)}),
		st("dark_oak_door", map[string]any{"door_hinge_bit": uint8(0), "minecraft:cardinal_direction": "east", "open_bit": uint8(0), "upper_block_bit": uint8(1)}), st("standing_sign", map[string]any{"ground_sign_direction": int32(8)}), st("water", map[string]any{"liquid_depth": int32(0)}), st("oak_fence", map[string]any{})}
	a, b := make([]int32, 0, w*h*d), make([]int32, 0, w*h*d)
	data := map[string]any{}
	for x := int32(0); x < w; x++ {
		for y := int32(0); y < h; y++ {
			for z := int32(0); z < d; z++ {
				v, q := int32(0), int32(-1)
				switch {
				case x == 0 && z == 0:
					v = -1 // nothing here, not even air
				case y == 0:
					v = 1
				case x == 3 && z == 3 && y < 3:
					v = 1 + y
				case x == 5 && z == 5 && y == 1:
					v = 4
					data[itoa(len(a))] = map[string]any{"block_entity_data": map[string]any{"id": "Sign", "x": int32(105), "y": int32(1), "z": int32(5), "FrontText": map[string]any{"Text": "Larkspire"}}, "tick_queue_data": []any{map[string]any{"tick_delay": int32(3)}}}
				case x == 7 && z == 7 && y == 1:
					v, q = 6, 5
				}
				a, b = append(a, v), append(b, q)
			}
		}
	}
	out, err := nbt.MarshalEncoding(map[string]any{"format_version": int32(1), "size": []int32{w, h, d}, "structure_world_origin": []int32{82, -61, 64}, "something_new": map[string]any{"list": []any{int64(4), int64(5)}, "bytes": [3]byte{1, 2, 3}, "f": float32(2), "e": []any{}},
		"structure": map[string]any{"block_indices": []any{a, b}, "entities": []any{map[string]any{"identifier": "minecraft:armor_stand", "Pos": []float32{1, 2, 3}}}, "palette": map[string]any{"default": map[string]any{"block_palette": pal, "block_position_data": data}}}}, nbt.LittleEndian)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func whole(t *testing.T, m *Model) Win {
	w, err := m.win(0, 0, m.W-1, m.D-1)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// TestStructure opens a structure on both screens, whatever its file has come to be called.
func TestStructure(t *testing.T) {
	b := castleFile(t, 93, 91, 97)
	dir := t.TempDir()
	file := filepath.Join(dir, "incoming.bin")
	if err := os.WriteFile(file, b, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Larkspire Castle.mcstructure", "Larkspire Castle.mcstructure.bin", "Larkspire Castle.MCSTRUCTURE", "Larkspire Castle.mcstructure (1)", "Larkspire Castle.txt", "Larkspire Castle"} {
		m, _, from, _, err := readMap(file, name, t.TempDir(), t.TempDir(), Area{Auto: true}, func(string) {})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if m.W != 93 || m.D != 97 || m.H != 3 || m.Ground != 0 || from != "Bedrock structure" || m.V.Name != "Larkspire Castle" {
			t.Errorf("%s: %dx%dx%d ground %d, %s, %q", name, m.W, m.H, m.D, m.Ground, from, m.V.Name)
		}
		if len(m.Extras) != 1 || m.Extras[0].Text != "Larkspire" || m.Extras[0].X != 5 || m.Extras[0].Y != 1 || m.Extras[0].Z != 5 {
			t.Errorf("the sign was lost: %+v", m.Extras)
		}
		if !whole(t, m).wet(7, 1, 7) || !strings.Contains(m.V.States[m.V.At(3, 2, 3)].Props, `"upper_block_bit"=true`) {
			t.Error("water or door is wrong")
		}
	}
	a := &app{dir: dir, account: &Account{}} // the one-map screen
	a.studio = openStudio(a)
	a.file, a.name = file, "larkspirecastle.mcstructure"
	if err := a.read(Area{Auto: true}, Options{Clear: true}); err != nil {
		t.Fatal(err)
	}
	if a.plan == nil || a.plan.Total == 0 || a.preview == nil {
		t.Error("the one-map screen has nothing to build")
	}
	t.Logf("%d KB, %d steps", len(b)/1024, a.plan.Total)
}

// TestStructureDamaged feeds in cut-off and scrambled files. Each must give a plain message, quickly, and never crash.
func TestStructureDamaged(t *testing.T) {
	b := castleFile(t, 12, 5, 12)
	n := 0
	for i := 0; i < len(b); i += 1 + len(b)/900 {
		if _, err := loadStructure(b[:i]); err == nil {
			t.Errorf("a file cut off at %d of %d was accepted", i, len(b))
		} else if strings.Contains(err.Error(), "nbt") {
			t.Error("not a plain message:", err)
		}
		c := append([]byte{}, b...)
		c[i] ^= 0x5a
		_, _ = loadStructure(c)
		if i+4 < len(c) {
			binary.LittleEndian.PutUint32(c[i:], 0x7fffffff)
			_, _ = loadStructure(c)
			_ = structureExtras(c)
		}
		n++
	}
	t.Log(n, "places damaged")
}

// TestStructuresFromGame reads files that Minecraft itself exported, and compares them with what a separate reader found.
// STRUCTURES is that reader's report. The files are Microsoft's published samples and aren't kept here.
func TestStructuresFromGame(t *testing.T) {
	r, err := os.ReadFile(os.Getenv("STRUCTURES"))
	if err != nil {
		t.Skip("set STRUCTURES")
	}
	var ref map[string]struct {
		Size   []int32
		Blocks int
		Hash   uint64
		Names  map[string]int
		Data   int
	}
	if err := json.Unmarshal(r, &ref); err != nil {
		t.Fatal(err)
	}
	files, blocks, empty, addons, extras := 0, 0, 0, 0, map[string]int{}
	for f, want := range ref {
		b, _ := os.ReadFile(f)
		s, err := parseStructure(b)
		if err != nil {
			if want.Blocks == 0 {
				empty++
				continue
			}
			t.Errorf("%s: %v", filepath.Base(f), err)
			continue
		}
		got, hash := 0, uint64(0)
		for i, p := range s.Layers[0] {
			if p < 0 || s.Palette[p]["name"] == "minecraft:air" {
				continue
			}
			name := s.Palette[p]["name"].(string)
			sum := uint64(1)
			for _, c := range []byte(name) {
				sum += uint64(c)
			}
			n := int32(i)
			x, y, z := n/(s.Size[1]*s.Size[2]), n/s.Size[2]%s.Size[1], n%s.Size[2]
			hash = (hash + (uint64(x)*7919+uint64(y)*104729+uint64(z)*1299709+1)*sum) % (1 << 61)
			got++
		}
		if got != want.Blocks || hash != want.Hash || s.Size != [3]int32(want.Size) || len(s.Data) != want.Data {
			t.Errorf("%s: %d blocks and %d records, against %d and %d", filepath.Base(f), got, len(s.Data), want.Blocks, want.Data)
		}
		if want.Blocks == 0 {
			empty++
			continue
		}
		m, _, _, _, err := readMap(f, filepath.Base(f), t.TempDir(), t.TempDir(), Area{Auto: true}, func(string) {})
		if err != nil {
			custom := true
			for n := range want.Names {
				custom = custom && !strings.HasPrefix(n, "minecraft:")
			}
			if !custom || !strings.Contains(err.Error(), "add-on") {
				t.Errorf("%s: %v", filepath.Base(f), err)
			}
			addons++
			continue
		}
		have := 0
		for x := int32(0); x < m.W; x++ {
			for y := int32(0); y < m.H; y++ {
				for z := int32(0); z < m.D; z++ {
					if m.V.At(x, y, z) != 0 {
						have++
					}
				}
			}
		}
		if have != want.Blocks {
			t.Logf("%s: %d of %d blocks kept, unknown %v", strings.SplitN(filepath.Base(f), "-", 2)[1], have, want.Blocks, m.V.Unknown)
		}
		for k, n := range tally(m.Extras) {
			extras[k] += n
		}
		files, blocks = files+1, blocks+got
	}
	t.Logf("%d files, %d blocks, %d empty files, %d with only add-on blocks, details %v", files, blocks, empty, addons, extras)
}
