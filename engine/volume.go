package main

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/df-mc/dragonfly/server/world"
)

// Volume is a sparse block store shared by every map format. Palette index 0 is air.
type Volume struct {
	Name     string
	Format   string
	States   []State
	index    map[string]uint16
	Sections map[[3]int32]*Section
	Spawn    [3]int32
	legacy   map[uint16]uint16
	pairs    map[[3]int32]uint16
	Skipped  map[string]int  // things that could not be read, by reason
	Lost     map[string]int  // block entities whose contents are not copied yet
	Unknown  map[string]bool // block names with no vanilla Bedrock equivalent
	Area     Area
	Chunks   [][2]int32 // every chunk of the source, read or not
}

// Section is a 16x16x16 cube, indexed y<<8|z<<4|x.
type Section struct {
	B     [4096]uint16
	Water map[uint16]struct{} // waterlogged positions
}

type State struct {
	Name  string
	Props string // command syntax: ["a"="b","c"=1]
	Pass  uint8
}

const (
	passSolid = iota
	passAttached
	passLiquid
	passSkip
)

func newVolume() *Volume {
	v := &Volume{index: map[string]uint16{}, Sections: map[[3]int32]*Section{}, Skipped: map[string]int{}, Lost: map[string]int{}, Unknown: map[string]bool{}, pairs: map[[3]int32]uint16{}}
	v.States = []State{{Name: "minecraft:air", Pass: passSkip}}
	v.index["minecraft:air"] = 0
	return v
}

func (v *Volume) section(x, y, z int32) *Section {
	k := [3]int32{x, y, z}
	s := v.Sections[k]
	if s == nil {
		s = &Section{}
		v.Sections[k] = s
	}
	return s
}

func (v *Volume) At(x, y, z int32) uint16 {
	s := v.Sections[[3]int32{x >> 4, y >> 4, z >> 4}]
	if s == nil {
		return 0
	}
	return s.B[(y&15)<<8|(z&15)<<4|(x&15)]
}

func (v *Volume) Set(x, y, z int32, id uint16) {
	v.section(x>>4, y>>4, z>>4).B[(y&15)<<8|(z&15)<<4|(x&15)] = id
}

// Intern turns a Bedrock block state into a palette index.
func (v *Volume) Intern(name string, props map[string]any) uint16 {
	if name == "minecraft:air" || name == "minecraft:cave_air" || name == "minecraft:void_air" || name == "" {
		return 0
	}
	if strings.HasSuffix(name, "leaves") {
		// Leaves decay while a tree is half built unless they are persistent.
		p := map[string]any{}
		for k, x := range props {
			p[k] = x
		}
		if _, ok := p["persistent_bit"]; ok {
			p["persistent_bit"] = true
			p["update_bit"] = false
		}
		props = p
	}
	ps := commandProps(props)
	key := name + ps
	if id, ok := v.index[key]; ok {
		return id
	}
	if len(v.States) >= 65535 {
		return 0
	}
	id := uint16(len(v.States))
	v.States = append(v.States, State{Name: name, Props: ps, Pass: classify(name, props)})
	v.index[key] = id
	return id
}

// InternRID turns a runtime ID of the block registry into a palette index.
func (v *Volume) InternRID(rid uint32) uint16 {
	name, props, ok := world.DefaultBlockRegistry.RuntimeIDToState(rid)
	if !ok {
		v.Skipped["unknown block"]++
		return 0
	}
	return v.Intern(name, props)
}

func commandProps(props map[string]any) string {
	if len(props) == 0 {
		return ""
	}
	keys := make([]string, 0, len(props))
	for k := range props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteByte('[')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%q=", k)
		switch x := props[k].(type) {
		case bool:
			fmt.Fprintf(&b, "%t", x)
		case uint8:
			fmt.Fprintf(&b, "%t", x != 0)
		case string:
			fmt.Fprintf(&b, "%q", x)
		default:
			fmt.Fprintf(&b, "%v", x)
		}
	}
	b.WriteByte(']')
	return b.String()
}

var attachedWords = []string{"torch", "button", "lever", "rail", "redstone_wire", "repeater", "comparator", "sign", "door",
	"carpet", "ladder", "vine", "bed", "pressure_plate", "tripwire", "trip_wire", "banner", "lantern", "sapling", "propagule",
	"snow_layer", "flower", "tulip", "orchid", "allium", "bluet", "daisy", "poppy", "dandelion", "cornflower", "lily_of_the_valley",
	"wither_rose", "torchflower", "pitcher", "bush", "short_grass", "tall_grass", "fern", "wheat", "carrots", "potatoes", "beetroot",
	"melon_stem", "pumpkin_stem", "nether_wart", "cocoa", "cactus", "bamboo", "mushroom", "fungus", "roots", "sprouts",
	"chorus", "dripstone", "dripleaf", "amethyst_bud", "amethyst_cluster", "lichen", "sculk_vein", "candle", "bell", "scaffolding",
	"spore_blossom", "azalea", "petals", "wildflowers", "leaf_litter", "eyeblossom", "hanging_moss", "resin_clump", "skull", "head",
	"cake", "turtle_egg", "sniffer_egg", "frog_spawn", "tallgrass", "double_plant", "lilac", "rose_bush", "peony", "sunflower", "weeping", "twisting", "string", "coral_fan"}

var solidWords = []string{"mushroom_block", "mushroom_stem", "snow_block", "bedrock", "redstone_block", "redstone_lamp", "redstone_ore",
	"moss_block", "sea_lantern", "jack_o_lantern", "nether_wart_block", "warped_wart_block", "dripstone_block", "rooted_dirt", "dirt_with_roots", "mangrove_roots", "headstone",
	"budding_amethyst", "amethyst_block", "bamboo_block", "bamboo_planks", "bamboo_mosaic", "bamboo_slab", "bamboo_stairs", "bamboo_fence", "dried_kelp_block", "azalea_leaves", "infested"}

func classify(name string, props map[string]any) uint8 {
	n := strings.TrimPrefix(name, "minecraft:")
	switch n {
	case "structure_void", "moving_block", "piston_arm_collision", "sticky_piston_arm_collision", "unknown", "info_update", "info_update2",
		"reserved6", "client_request_placeholder_block", "light_block", "bubble_column", "portal", "end_portal", "end_gateway", "fire", "soul_fire":
		return passSkip
	case "water", "lava", "flowing_water", "flowing_lava":
		if d, ok := props["liquid_depth"].(int32); ok && d != 0 {
			return passSkip // flowing liquid comes back by itself from its source
		}
		return passLiquid
	case "seagrass", "kelp", "sea_pickle", "waterlily", "frog_spawn", "reeds":
		return passLiquid // needs its water in place first
	}
	if strings.Contains(n, "coral") && !strings.Contains(n, "coral_block") {
		return passLiquid
	}
	for _, w := range solidWords {
		if strings.Contains(n, w) {
			return passSolid
		}
	}
	for _, w := range attachedWords {
		if strings.Contains(n, w) {
			return passAttached
		}
	}
	return passSolid
}

// Bounds returns the inclusive block bounds of everything that would be placed.
func (v *Volume) Bounds() (lo, hi [3]int32, ok bool) {
	lo, hi = [3]int32{1 << 30, 1 << 30, 1 << 30}, [3]int32{-1 << 30, -1 << 30, -1 << 30}
	for k, s := range v.Sections {
		for i, b := range s.B {
			if b == 0 || v.States[b].Pass == passSkip {
				continue
			}
			ok = true
			p := [3]int32{k[0]<<4 | int32(i&15), k[1]<<4 | int32(i>>8), k[2]<<4 | int32(i>>4&15)}
			for a := range p {
				lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
			}
		}
	}
	return
}

// anyArr converts the fixed-size arrays the NBT decoder returns into a slice.
func anyArr[T any](x any) []T {
	r := reflect.ValueOf(x)
	if !r.IsValid() || r.Kind() != reflect.Array {
		return nil
	}
	out := make([]T, r.Len())
	reflect.Copy(reflect.ValueOf(out), r)
	return out
}
