package main

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/df-mc/goleveldb/leveldb"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
)

// Details that aren't part of a block's state: what signs say, what chests hold, the colour of beds and what's in pots.

type Extra struct {
	X, Y, Z    int32
	Kind       string // sign, items, bed, pot, or other for records only a saved file can carry
	Text, Back string
	Color      uint8  // of a bed
	Plant      string // the item that goes in a pot
	Items      []Stack
	Raw        []byte // the whole original record, for saved files
}

type Stack struct {
	Slot  uint8
	Name  string
	Count uint8
	Data  int16
}

var dyes = []string{"white", "orange", "magenta", "light_blue", "yellow", "lime", "pink", "gray", "light_gray", "cyan", "purple", "blue", "brown", "green", "red", "black"}

func dyeOf(s string) uint8 {
	for i, d := range dyes {
		if d == s {
			return uint8(i)
		}
	}
	return 14
}

func asInt(x any) (n int64) {
	switch t := x.(type) {
	case uint8:
		return int64(t)
	case int16:
		return int64(t)
	case int32:
		return int64(t)
	case int64:
		return t
	case float64:
		return int64(t)
	}
	return 0
}

// bedrockExtra reads a Bedrock block record.
func bedrockExtra(m map[string]any) (e Extra, ok bool) {
	e.X, e.Y, e.Z = int32(asInt(m["x"])), int32(asInt(m["y"])), int32(asInt(m["z"]))
	id, _ := m["id"].(string)
	e.Raw, _ = nbt.MarshalEncoding(m, nbt.LittleEndian)
	switch id {
	case "Sign", "HangingSign":
		side := func(k string) string {
			s, _ := m[k].(map[string]any)
			t, _ := s["Text"].(string)
			return strings.TrimRight(t, "\n")
		}
		if e.Text, e.Back = side("FrontText"), side("BackText"); e.Text == "" {
			t, _ := m["Text"].(string)
			e.Text = strings.TrimRight(t, "\n")
		}
		e.Kind = "sign"
		return e, e.Text != "" || e.Back != ""
	case "Bed":
		e.Kind, e.Color = "bed", uint8(asInt(m["color"])&15)
		return e, true
	case "FlowerPot":
		p, _ := m["PlantBlock"].(map[string]any)
		n, _ := p["name"].(string)
		e.Kind, e.Plant = "pot", strings.TrimPrefix(n, "minecraft:")
		return e, e.Plant != "" && e.Plant != "air"
	}
	if l, _ := m["Items"].([]any); len(l) > 0 {
		for _, x := range l {
			i, _ := x.(map[string]any)
			n, _ := i["Name"].(string)
			if n != "" && n != "minecraft:air" {
				e.Items = append(e.Items, Stack{uint8(asInt(i["Slot"])), strings.TrimPrefix(n, "minecraft:"), uint8(asInt(i["Count"])), int16(asInt(i["Damage"]))})
			}
		}
		if e.Kind = "items"; len(e.Items) > 0 {
			return e, true
		}
	}
	e.Kind = "other"
	switch id {
	case "CommandBlock", "MobSpawner", "Banner", "Skull", "ItemFrame", "GlowItemFrame", "Lectern", "Jukebox", "DecoratedPot", "ChiseledBookshelf", "Music":
		return e, true
	}
	return e, false
}

func bedrockChunkExtras(db *leveldb.DB, cx, cz int32) (out []Extra) {
	k := binary.LittleEndian.AppendUint32(nil, uint32(cx))
	k = append(binary.LittleEndian.AppendUint32(k, uint32(cz)), tagBlockEntity)
	b, err := db.Get(k, nil)
	if err != nil {
		return nil
	}
	buf := bytes.NewBuffer(b)
	dec := nbt.NewDecoderWithEncoding(buf, nbt.LittleEndian)
	for buf.Len() > 0 {
		var m map[string]any
		if dec.Decode(&m) != nil {
			break
		}
		if e, ok := bedrockExtra(m); ok {
			out = append(out, e)
		}
	}
	return
}

// structureExtras reads the records in a .mcstructure file.
func structureExtras(b []byte) (out []Extra) {
	s, err := parseStructure(b)
	if err != nil {
		return nil
	}
	for i, d := range s.Data {
		m, _ := d["block_entity_data"].(map[string]any)
		if m == nil {
			continue
		}
		if e, ok := bedrockExtra(m); ok { // blocks run Z first, then Y, then X
			n := int32(i)
			e.X, e.Y, e.Z = n/(s.Size[1]*s.Size[2]), n/s.Size[2]%s.Size[1], n%s.Size[2]
			out = append(out, e)
		}
	}
	return
}

// Java item names that Bedrock spells differently. Anything else is tried as it is, and checked against the console's own list.
var javaItems = map[string]string{"melon": "melon_block", "dead_bush": "deadbush", "lily_pad": "waterlily", "cobweb": "web", "powered_rail": "golden_rail", "note_block": "noteblock", "bricks": "brick_block",
	"nether_bricks": "nether_brick", "nether_brick": "netherbrick", "snow": "snow_layer", "snow_block": "snow", "spawner": "mob_spawner", "jack_o_lantern": "lit_pumpkin", "oak_door": "wooden_door", "oak_trapdoor": "trapdoor",
	"oak_fence_gate": "fence_gate", "oak_button": "wooden_button", "oak_pressure_plate": "wooden_pressure_plate", "stone_stairs": "normal_stone_stairs", "cobblestone_stairs": "stone_stairs", "map": "empty_map",
	"scute": "turtle_scute", "slime_block": "slime", "magma_block": "magma", "terracotta": "hardened_clay", "light_gray_glazed_terracotta": "silver_glazed_terracotta", "end_stone_bricks": "end_bricks",
	"red_nether_bricks": "red_nether_brick", "dirt_path": "grass_path", "rooted_dirt": "dirt_with_roots", "small_dripleaf": "small_dripleaf_block", "sign": "oak_sign", "boat": "oak_boat", "grass": "short_grass",
	"fish": "cod", "cooked_fish": "cooked_cod", "reeds": "sugar_cane", "speckled_melon": "glistering_melon_slice", "chain": "iron_chain", "zombified_piglin_spawn_egg": "zombie_pigman_spawn_egg", "item_frame": "frame", "glow_item_frame": "glow_frame", "nether_quartz_ore": "quartz_ore", "lead": "lead", "firework_star": "firework_star"}

func javaItem(id string) (string, int16) {
	n := strings.TrimPrefix(id, "minecraft:")
	if c, ok := strings.CutSuffix(n, "_bed"); ok {
		return "bed", int16(dyeOf(c))
	}
	if c, ok := strings.CutSuffix(n, "_banner"); ok {
		return "banner", 15 - int16(dyeOf(c))
	}
	if b, ok := javaItems[n]; ok {
		return b, 0
	}
	return n, 0
}

// plainText flattens Java's formatted sign text.
func plainText(x any) string {
	switch t := x.(type) {
	case string:
		s := strings.TrimSpace(t)
		if s != "" && (s[0] == '{' || s[0] == '[' || s[0] == '"') {
			var j any
			if json.Unmarshal([]byte(s), &j) == nil {
				if q, ok := j.(string); ok {
					return q
				}
				return plainText(j)
			}
		}
		if s == "null" {
			return ""
		}
		return t
	case []any:
		var b strings.Builder
		for _, y := range t {
			b.WriteString(plainText(y))
		}
		return b.String()
	case map[string]any:
		s, _ := t["text"].(string)
		if s == "" {
			s, _ = t["translate"].(string)
		}
		if s == "" {
			s, _ = t[""].(string)
		}
		return s + plainText(t["extra"])
	}
	return ""
}

func javaExtra(m map[string]any) (e Extra, ok bool) {
	e.X, e.Y, e.Z = int32(asInt(m["x"])), int32(asInt(m["y"])), int32(asInt(m["z"]))
	id, _ := m["id"].(string)
	low := strings.ToLower(id)
	if strings.Contains(low, "sign") {
		side := func(k string) string {
			s, _ := m[k].(map[string]any)
			l, _ := s["messages"].([]any)
			var t []string
			for _, x := range l {
				t = append(t, plainText(x))
			}
			return strings.TrimRight(strings.Join(t, "\n"), "\n ")
		}
		e.Kind, e.Text, e.Back = "sign", side("front_text"), side("back_text")
		if _, new := m["front_text"]; !new {
			var t []string
			for i := 1; i <= 4; i++ {
				t = append(t, plainText(m["Text"+strconv.Itoa(i)]))
			}
			e.Text = strings.TrimRight(strings.Join(t, "\n"), "\n ")
		}
		return e, e.Text != "" || e.Back != ""
	}
	if l, _ := m["Items"].([]any); len(l) > 0 && !strings.Contains(low, "campfire") && !strings.Contains(low, "bookshelf") {
		for _, x := range l {
			i, _ := x.(map[string]any)
			n, _ := i["id"].(string)
			c := asInt(i["Count"])
			if c == 0 {
				if c = asInt(i["count"]); c == 0 {
					c = 1
				}
			}
			if n != "" && n != "minecraft:air" {
				b, d := javaItem(n)
				e.Items = append(e.Items, Stack{uint8(asInt(i["Slot"])), b, uint8(min(64, c)), d})
			}
		}
		e.Kind = "items"
		return e, len(e.Items) > 0
	}
	if _, has := m["color"]; has && strings.HasSuffix(low, "bed") { // 1.12
		e.Kind, e.Color = "bed", uint8(asInt(m["color"])&15)
		return e, true
	}
	e.Kind = "other"
	return e, strings.Contains(low, "command_block") || strings.Contains(low, "spawner") || strings.HasSuffix(low, "banner") || strings.HasSuffix(low, "skull") || strings.HasSuffix(low, "lectern")
}

// javaExtras reads the records of the given chunks, along with bed colours and potted plants, which Java keeps in block names.
func javaExtras(root string, want func(cx, cz int32) bool) (out []Extra) {
	for _, fn := range regionFiles(root) {
		var rx, rz int32
		if n, _ := fmt.Sscanf(filepath.Base(fn), "r.%d.%d.mca", &rx, &rz); n != 2 {
			continue
		}
		var need []int32
		for i := int32(0); i < 1024; i++ {
			if want(rx<<5+i&31, rz<<5+i>>5) {
				need = append(need, i)
			}
		}
		if len(need) == 0 {
			continue
		}
		f, err := os.Open(fn)
		if err != nil {
			continue
		}
		var h [4096]byte
		if _, err := io.ReadFull(f, h[:]); err == nil {
			for _, i := range need {
				if e := binary.BigEndian.Uint32(h[i*4:]); e != 0 {
					if m := javaNBT(f, int64(e>>8)*4096, int(e&255)*4096); m != nil {
						out = append(out, javaChunkExtras(m, rx<<5+i&31, rz<<5+i>>5)...)
					}
				}
			}
		}
		f.Close()
	}
	return
}

func javaNBT(f *os.File, off int64, size int) (m map[string]any) {
	raw := make([]byte, size)
	n, _ := f.ReadAt(raw, off)
	if raw = raw[:n]; n < 5 {
		return nil
	}
	l := int(binary.BigEndian.Uint32(raw))
	if l < 1 || 4+l > n {
		return nil
	}
	var r io.Reader = bytes.NewReader(raw[5 : 4+l])
	var err error
	switch raw[4] {
	case 1:
		r, err = gzip.NewReader(r)
	case 2:
		r, err = zlib.NewReader(r)
	case 3:
	default:
		return nil
	}
	if err != nil {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(r, 256<<20))
	if err != nil || nbt.UnmarshalEncoding(b, &m, nbt.BigEndian) != nil {
		return nil
	}
	return m
}

func javaChunkExtras(m map[string]any, cx, cz int32) (out []Extra) {
	defer func() { _ = recover() }() // a damaged chunk only costs its own details
	lv := m
	if x, ok := m["Level"].(map[string]any); ok {
		lv = x
	}
	bes, _ := lv["block_entities"].([]any)
	if bes == nil {
		bes, _ = lv["TileEntities"].([]any)
	}
	for _, x := range bes {
		if t, ok := x.(map[string]any); ok {
			if e, ok := javaExtra(t); ok {
				out = append(out, e)
			}
		}
	}
	dv, _ := m["DataVersion"].(int32)
	secs, _ := lv["sections"].([]any)
	if secs == nil {
		secs, _ = lv["Sections"].([]any)
	}
	for _, x := range secs {
		s, _ := x.(map[string]any)
		yb, _ := s["Y"].(uint8)
		var pal []any
		var data []int64
		if bs, ok := s["block_states"].(map[string]any); ok {
			pal, _ = bs["palette"].([]any)
			data = longs(bs["data"])
		} else if p, ok := s["Palette"].([]any); ok {
			pal, data = p, longs(s["BlockStates"])
		}
		found := map[int]Extra{}
		for i, p := range pal {
			e, _ := p.(map[string]any)
			n, _ := e["Name"].(string)
			n = strings.TrimPrefix(n, "minecraft:")
			pr, _ := e["Properties"].(map[string]any)
			if c, ok := strings.CutSuffix(n, "_bed"); ok && pr["part"] != "head" {
				found[i] = Extra{Kind: "bed", Color: dyeOf(c)}
			} else if c, ok := strings.CutPrefix(n, "potted_"); ok {
				found[i] = Extra{Kind: "pot", Plant: potItem(c)}
			}
		}
		if len(found) == 0 {
			continue
		}
		bits := 4
		for 1<<bits < len(pal) {
			bits++
		}
		for i := 0; i < 4096; i++ {
			p := uint64(0)
			if len(data) > 0 {
				if dv != 0 && dv < 2529 {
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
			if e, ok := found[int(p)]; ok {
				e.X, e.Y, e.Z = cx<<4|int32(i&15), int32(int8(yb))<<4|int32(i>>8), cz<<4|int32(i>>4&15)
				out = append(out, e)
			}
		}
	}
	return
}

// potItem is what you'd hold to put a Java plant in a pot on Bedrock.
func potItem(n string) string {
	switch n {
	case "dead_bush":
		return "deadbush"
	case "azalea_bush":
		return "azalea"
	case "flowering_azalea_bush":
		return "flowering_azalea"
	}
	return n
}

// fits drops details whose block isn't there any more, for example because a later part of a design covered it.
func fits(l []Extra, at func(x, y, z int32) State) (out []Extra) {
	for _, e := range l {
		st := at(e.X, e.Y, e.Z)
		n := strings.TrimPrefix(st.Name, "minecraft:")
		ok := n != "" && n != "air"
		switch e.Kind {
		case "sign":
			ok = strings.Contains(n, "sign")
		case "bed":
			ok = n == "bed" && !strings.Contains(st.Props, `"head_piece_bit"=true`) // the foot speaks for both halves
		case "pot":
			ok = n == "flower_pot"
		case "items":
			ok = isContainer(n)
		}
		if ok {
			out = append(out, e)
		}
	}
	return
}

func isContainer(n string) bool {
	return hasAny(n, "chest", "barrel", "shulker_box", "dispenser", "dropper", "hopper", "furnace", "smoker", "brewing_stand", "crafter") && n != "ender_chest"
}

// tally counts details by kind, in words.
func tally(l []Extra) map[string]int {
	n := map[string]int{}
	for _, e := range l {
		n[e.Kind]++
	}
	return n
}
