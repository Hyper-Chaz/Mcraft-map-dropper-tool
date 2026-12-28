package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/df-mc/dragonfly/server/world"
)

// How a block looks and turns. Shared by the 3D viewer, the designer and the world map.

type shape uint8

const (
	shCube shape = iota
	shSlab
	shStairs
	shFence
	shPane
	shWall
	shGate
	shDoor
	shTrapdoor
	shTorch
	shLantern
	shPlant
	shCarpet
	shLiquid
	shPost
	shChest
	shBed
	shSign
	shLadder
	shButton
	shLow
	shRail
	shNone
)

// look is everything the viewer and the joining-up pass need to know about one state.
type look struct {
	Shape    shape
	Top      uint32
	Side     uint32
	Rough    uint8
	Clear    bool // see-through, so it doesn't hide its neighbours
	Upper    bool // upside down, hanging, or the top half
	Open     bool
	Face     int8 // 0 north, 1 east, 2 south, 3 west, -1 none. The way it faces or, for stairs, climbs.
	Axis     byte
	Name     string
	Leaves   bool
	Glow     bool
	Layers   int
	Hinge    bool
	Vertical int8 // 1 up, -1 down
}

//go:embed assets/look.txt.gz
var lookGz []byte

var lookTable = sync.OnceValue(func() map[string][3]uint32 {
	m := map[string][3]uint32{}
	r, err := gzip.NewReader(bytes.NewReader(lookGz))
	if err != nil {
		return m
	}
	for s := bufio.NewScanner(r); s.Scan(); {
		n, rest, _ := strings.Cut(s.Text(), "\t")
		f := strings.Fields(rest)
		if len(f) == 3 {
			a, _ := strconv.ParseUint(f[0], 16, 32)
			b, _ := strconv.ParseUint(f[1], 16, 32)
			c, _ := strconv.Atoi(f[2])
			m[n] = [3]uint32{uint32(a), uint32(b), uint32(c)}
		}
	}
	for n, c := range map[string]uint32{"pale_oak_leaves": 0x7d8679, "bush": 0x6b9a3e, "firefly_bush": 0x5e7d38} { // their textures are tinted by the game
		m[n] = [3]uint32{c, c, 30}
	}
	return m
})

var statePropRe = regexp.MustCompile(`"([^"]+)"=("[^"]*"|[^,\]]+)`)

func propsOf(s string) map[string]string {
	p := map[string]string{}
	for _, m := range statePropRe.FindAllStringSubmatch(s, -1) {
		p[m[1]] = strings.Trim(m[2], `"`)
	}
	return p
}

var glowing = map[string]uint32{"torch": 0xffd880, "lantern": 0xffc86a, "soul_lantern": 0x7fe8ee, "soul_torch": 0x7fe8ee, "redstone_torch": 0xff5a3c, "campfire": 0xff9a3c, "soul_campfire": 0x7fe8ee, "glowstone": 0xf5cf7a, "sea_lantern": 0xcfe5de, "lit_pumpkin": 0xf0a030, "shroomlight": 0xf59a4c, "lava": 0xe8681c, "end_rod": 0xf4ecdc, "lit_redstone_lamp": 0xf0c078, "ochre_froglight": 0xf7e9b0, "verdant_froglight": 0xe0f4dc, "pearlescent_froglight": 0xf3e6ee, "beacon": 0x9ee6e0, "candle": 0xf0dca0, "magma": 0xb05020}

func lookOf(s State) look {
	n := strings.TrimPrefix(s.Name, "minecraft:")
	p := propsOf(s.Props)
	l := look{Name: n, Face: -1, Axis: 'y'}
	if c, ok := lookTable()[n]; ok {
		l.Top, l.Side, l.Rough = c[0], c[1], uint8(c[2])
	} else {
		t := tint(n)
		l.Top = uint32(t.R)<<16 | uint32(t.G)<<8 | uint32(t.B)
		l.Side, l.Rough = l.Top, 10
	}
	if g, ok := glowing[n]; ok {
		l.Top, l.Side, l.Glow = g, g, true
	}
	has := func(ss ...string) bool {
		for _, x := range ss {
			if strings.Contains(n, x) {
				return true
			}
		}
		return false
	}
	end := func(ss ...string) bool {
		for _, x := range ss {
			if strings.HasSuffix(n, x) {
				return true
			}
		}
		return false
	}
	switch {
	case s.Pass == passSkip:
		l.Shape = shNone
	case end("_stairs"):
		l.Shape = shStairs
	case end("double_slab"):
		l.Shape = shCube
	case end("_slab"):
		l.Shape = shSlab
	case end("fence_gate"):
		l.Shape = shGate
	case end("_fence"):
		l.Shape = shFence
	case end("_wall") && !has("banner", "sign"):
		l.Shape = shWall
	case end("glass_pane", "_bars"):
		l.Shape = shPane
	case end("trapdoor"):
		l.Shape = shTrapdoor
	case end("_door"):
		l.Shape = shDoor
	case end("torch"):
		l.Shape = shTorch
	case end("lantern") && n != "sea_lantern" && n != "lit_pumpkin":
		l.Shape = shLantern
	case end("carpet"), n == "snow_layer", n == "waterlily", n == "pink_petals", n == "wildflowers", n == "leaf_litter", end("pressure_plate"), n == "redstone_wire":
		l.Shape = shCarpet
	case n == "water", n == "lava", n == "flowing_water", n == "flowing_lava":
		l.Shape = shLiquid
	case end("_bed"), n == "bed", n == "campfire", n == "soul_campfire", has("daylight"), n == "stonecutter_block", n == "enchanting_table":
		l.Shape = shLow
	case n == "ladder", n == "vine", has("lichen"), n == "tripwire_hook":
		l.Shape = shLadder
	case end("chest"):
		l.Shape = shChest
	case n == "iron_chain", end("_chain"), n == "end_rod", n == "lightning_rod", n == "bamboo", n == "flower_pot", end("candle"), n == "bell", n == "brewing_stand", has("head"), n == "cactus" && false:
		l.Shape = shPost
	case has("sign", "banner"):
		l.Shape = shSign
	case end("button"), n == "lever":
		l.Shape = shButton
	case end("rail"):
		l.Shape = shRail
	case s.Pass == passAttached && n != "cactus" && n != "cake", n == "seagrass", n == "kelp", n == "reeds", n == "sea_pickle", n == "web":
		l.Shape = shPlant
	case n == "hopper", n == "cauldron", n == "farmland", n == "grass_path", n == "soul_sand":
		l.Shape = shCube
	}
	l.Leaves = end("leaves")
	l.Clear = l.Shape != shCube || has("glass") || l.Leaves || n == "ice" || n == "slime" || n == "honey_block" || n == "mob_spawner"
	for k, v := range p {
		switch k {
		case "upside_down_bit", "hanging", "upper_block_bit":
			l.Upper = v == "true"
		case "minecraft:vertical_half":
			l.Upper = v == "top"
		case "open_bit":
			l.Open = v == "true"
		case "door_hinge_bit":
			l.Hinge = v == "true"
		case "pillar_axis":
			l.Axis = v[0]
		case "height":
			l.Layers, _ = strconv.Atoi(v)
		case "weirdo_direction":
			l.Face = map[string]int8{"0": 1, "1": 3, "2": 2, "3": 0}[v]
		case "minecraft:cardinal_direction":
			l.Face = map[string]int8{"north": 0, "east": 1, "south": 2, "west": 3}[v]
		case "minecraft:block_face", "minecraft:facing_direction":
			l.Face = map[string]int8{"north": 0, "east": 1, "south": 2, "west": 3, "up": -1, "down": -1}[v]
		case "torch_facing_direction": // names the wall it hangs on
			if f, ok := map[string]int8{"north": 2, "east": 3, "south": 0, "west": 1}[v]; ok {
				l.Face = f
			}
		case "facing_direction":
			l.Face = map[string]int8{"0": -1, "1": -1, "2": 0, "3": 2, "4": 3, "5": 1}[v]
		case "direction":
			if l.Shape == shTrapdoor { // the side its hinge is on, as Java's facing reversed
				l.Face = map[string]int8{"0": 1, "1": 3, "2": 2, "3": 0}[v]
			} else {
				l.Face = map[string]int8{"0": 2, "1": 3, "2": 0, "3": 1}[v]
			}
		case "facing_directions":
		}
	}
	if l.Shape == shDoor && l.Face >= 0 { // Bedrock's door direction is a quarter turn on from the way it faces
		l.Face = (l.Face + 3) % 4
	}
	return l
}

// rotProps turns Java block properties a quarter turn clockwise, seen from above.
func rotProps(name string, p map[string]string) map[string]string {
	next := map[string]string{"north": "east", "east": "south", "south": "west", "west": "north"}
	out := map[string]string{}
	for k, v := range p {
		switch k {
		case "north", "east", "south", "west":
			out[next[k]] = v
			continue
		case "facing", "horizontal_facing":
			if n, ok := next[v]; ok {
				v = n
			}
		case "axis":
			v = map[string]string{"x": "z", "z": "x", "y": "y"}[v]
		case "rotation":
			n, _ := strconv.Atoi(v)
			v = strconv.Itoa((n + 4) % 16)
		case "orientation":
			a := strings.Split(v, "_")
			for i := range a {
				if n, ok := next[a[i]]; ok {
					a[i] = n
				}
			}
			v = strings.Join(a, "_")
		case "shape":
			if strings.HasSuffix(name, "rail") {
				v = map[string]string{"north_south": "east_west", "east_west": "north_south", "ascending_north": "ascending_east", "ascending_east": "ascending_south", "ascending_south": "ascending_west", "ascending_west": "ascending_north", "south_east": "south_west", "south_west": "north_west", "north_west": "north_east", "north_east": "south_east"}[v]
			}
		}
		out[k] = v
	}
	return out
}

type turnTable struct {
	exact map[string]string            // whole state to whole state
	rule  map[string]map[string]string // block and property value to property value, for states Java doesn't have
}

// turns holds what every Bedrock state becomes after a quarter turn, worked out through the Java states it comes from.
var turns = sync.OnceValue(func() turnTable {
	world.DefaultBlockRegistry.Finalize()
	t := turnTable{map[string]string{}, map[string]map[string]string{}}
	j := javaTables()
	v := newVolume()
	seen := map[string]string{}
	key := func(out string) string {
		if s, ok := seen[out]; ok {
			return s
		}
		n, bp := splitState(out)
		state := map[string]any{}
		for k, x := range bp {
			if i, err := strconv.Atoi(x); err == nil {
				state[k] = int32(i)
			} else if x == "true" || x == "false" {
				state[k] = map[string]uint8{"true": 1}[x]
			} else {
				state[k] = x
			}
		}
		s := ""
		if rid, err := decodeState(map[string]any{"name": n, "states": state, "version": int32(1<<24 | 26<<16 | 30<<8)}); err == nil {
			if id := v.InternRID(rid); id != 0 {
				s = v.States[id].Name + " " + v.States[id].Props
			}
		}
		seen[out] = s
		return s
	}
	for name, vs := range j.byName {
		if len(vs) < 2 {
			continue
		}
		byKey := map[string]string{}
		id := func(p map[string]string) string { return commandProps(anyMap(p)) }
		for _, x := range vs {
			byKey[id(x.props)] = x.out
		}
		for _, x := range vs {
			to, ok := byKey[id(rotProps(name, x.props))]
			if !ok || to == x.out {
				continue
			}
			a, b := key(x.out), key(to)
			if a == "" || b == "" || a == b {
				continue
			}
			if _, dup := t.exact[a]; !dup {
				t.exact[a] = b
			}
			n, pa, pb := strings.Fields(a)[0], propsOf(a), propsOf(b)
			for k, x := range pa {
				if pb[k] != x {
					if t.rule[n+" "+k] == nil {
						t.rule[n+" "+k] = map[string]string{}
					}
					t.rule[n+" "+k][x] = pb[k]
				}
			}
		}
	}
	return t
})

func anyMap(p map[string]string) map[string]any {
	m := map[string]any{}
	for k, x := range p {
		m[k] = x
	}
	return m
}

// turn gives a state's quarter-turn form.
func (t turnTable) turn(s State) State {
	k := s.Name + " " + s.Props
	if i := strings.Index(s.Props, `"huge_mushroom_bits"=`); i >= 0 { // numbered like a keypad: corner, side, corner
		if to, ok := map[string]string{"1": "3", "2": "6", "3": "9", "4": "2", "6": "8", "7": "1", "8": "4", "9": "7"}[propsOf(s.Props)["huge_mushroom_bits"]]; ok {
			s.Props = setProp(s.Props, "huge_mushroom_bits", to)
		}
		return s
	}
	if to, ok := t.exact[k]; ok {
		_, s.Props, _ = strings.Cut(to, " ")
		return s
	}
	p := s.Props
	for _, m := range statePropRe.FindAllStringSubmatch(s.Props, -1) {
		if to, ok := t.rule[s.Name+" "+m[1]][strings.Trim(m[2], `"`)]; ok {
			if strings.HasPrefix(m[2], `"`) {
				to = `"` + to + `"`
			}
			p = strings.Replace(p, `"`+m[1]+`"=`+m[2], `"`+m[1]+`"=`+to, 1)
		}
	}
	s.Props = p
	return s
}

// intern adds a ready-made state to the palette.
func (v *Volume) intern(s State) uint16 {
	k := s.Name + s.Props
	if id, ok := v.index[k]; ok {
		return id
	}
	if len(v.States) >= 65535 {
		return 0
	}
	id := uint16(len(v.States))
	v.States = append(v.States, s)
	v.index[k] = id
	return id
}

// setProp rewrites one property inside a command-style list.
func setProp(s, k, v string) string {
	i := strings.Index(s, `"`+k+`"=`)
	if i < 0 {
		return s
	}
	i += len(k) + 3
	j := i + strings.IndexAny(s[i:], ",]")
	return s[:i] + v + s[j:]
}

// connect joins up fences, panes and walls, and turns the corners of stairs, the way the game does when a player places them.
func (v *Volume) connect() {
	looks := make([]look, len(v.States))
	for i, s := range v.States {
		looks[i] = lookOf(s)
	}
	at := func(x, y, z int32) look {
		b := v.At(x, y, z)
		if b == 0 {
			return look{Shape: shNone, Face: -1}
		}
		return looks[b]
	}
	dirs := [4][2]int32{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}
	names := [4]string{"north", "east", "south", "west"}
	full := func(l look) bool {
		return l.Shape == shCube && !l.Leaves && l.Name != "lit_pumpkin" && l.Name != "pumpkin" && l.Name != "melon_block"
	}
	type change struct {
		p [3]int32
		s State
	}
	var out []change
	for _, k := range sortedSections(v) {
		sec := v.Sections[k]
		for i, b := range sec.B {
			if b == 0 {
				continue
			}
			l := looks[b]
			if l.Shape != shFence && l.Shape != shPane && l.Shape != shWall && l.Shape != shStairs {
				continue
			}
			x, y, z := k[0]<<4|int32(i&15), k[1]<<4|int32(i>>8), k[2]<<4|int32(i>>4&15)
			s := v.States[b]
			if l.Shape == shStairs {
				if l.Face < 0 {
					continue
				}
				c := "none"
				f := l.Face
				same := func(o look) bool { return o.Shape == shStairs && o.Upper == l.Upper }
				matches := func(o look, face int8) bool { return same(o) && o.Face == face }
				side := func(d int8) look { return at(x+dirs[(d+4)%4][0], y, z+dirs[(d+4)%4][1]) }
				if o := side(f); same(o) && o.Face%2 != f%2 && !matches(side(o.Face+2), f) {
					c = "outer_right"
					if o.Face == (f+3)%4 {
						c = "outer_left"
					}
				} else if o := side(f + 2); same(o) && o.Face%2 != f%2 && !matches(side(o.Face), f) {
					c = "inner_right"
					if o.Face == (f+3)%4 {
						c = "inner_left"
					}
				}
				if p := setProp(s.Props, "minecraft:corner", `"`+c+`"`); p != s.Props {
					s.Props = p
					out = append(out, change{[3]int32{x, y, z}, s})
				}
				continue
			}
			var on [4]bool
			for d := range dirs {
				o := at(x+dirs[d][0], y, z+dirs[d][1])
				switch l.Shape {
				case shFence:
					on[d] = full(o) || o.Shape == shFence && (o.Name == "nether_brick_fence") == (l.Name == "nether_brick_fence") || o.Shape == shGate && int(o.Face)%2 != d%2
				case shPane:
					on[d] = full(o) || o.Shape == shPane || o.Shape == shWall
				case shWall:
					on[d] = full(o) || o.Shape == shWall || o.Shape == shPane || o.Shape == shGate && int(o.Face)%2 != d%2
				}
			}
			p := s.Props
			if l.Shape == shWall {
				up := at(x, y+1, z)
				h := `"short"`
				if full(up) || up.Shape == shSlab && !up.Upper || up.Shape == shStairs {
					h = `"tall"`
				}
				if up.Shape == shWall {
					h = `"tall"`
				}
				for d := range on {
					c := `"none"`
					if on[d] {
						c = h
					}
					p = setProp(p, "wall_connection_type_"+names[d], c)
				}
				straight := on[0] && on[2] && !on[1] && !on[3] || on[1] && on[3] && !on[0] && !on[2]
				p = setProp(p, "wall_post_bit", strconv.FormatBool(!straight || up.Shape != shNone && up.Shape != shWall && up.Shape != shCube))
			} else {
				for d := range on {
					p = setProp(p, "minecraft:connection_"+names[d], strconv.FormatBool(on[d]))
				}
			}
			if p != s.Props {
				s.Props = p
				out = append(out, change{[3]int32{x, y, z}, s})
			}
		}
	}
	for _, c := range out {
		v.Set(c.p[0], c.p[1], c.p[2], v.intern(c.s))
	}
}
