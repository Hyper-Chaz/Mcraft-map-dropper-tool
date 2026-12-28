package main

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/df-mc/dragonfly/server/world"
)

// The designer's toolkit. Presets, terrain and AI designs all build through it, in plain coordinates:
// X runs east, Z runs south, and Y 0 is the ground block itself, so floors sit at 0 and walls start at 1.
// Blocks are written the Java way, as in oak_stairs[facing=east,half=top], and go through the same tested conversion as Java maps.

const digName = "mapdrop:air" // space that must be emptied, as opposed to space the design has no opinion on

const maxDesign = 12_000_000 // blocks one design may set, so a bad AI answer can't fill the phone's memory

type bld struct {
	v       *Volume
	ids     map[string]uint16
	ox      int32
	oy      int32
	oz      int32
	rot     int
	n       int
	steps   int // parts read, repeats included
	seed    int64
	depth   int
	Notes   []string // problems worth fixing, for the AI to read
	Swaps   map[string]string
	dig     uint16
	reserve map[[2]int32]bool // columns scatter must leave alone
	pads    [][4]int32        // patches terrain must leave level
	extras  map[[3]int32]Extra
	wide    bool       // land may run past 1,024 blocks
	steps3  [][3]int32 // the treads of the last spiral stair
	vines   [][5]int32 // each hanging vine and the block it holds on to
	calm    bool       // blends keep like with like, instead of speckling
}

func newBld(name string, seed int64) *bld {
	world.DefaultBlockRegistry.Finalize()
	v := newVolume()
	v.Name, v.Format = name, "Design"
	b := &bld{v: v, ids: map[string]uint16{}, seed: seed, Swaps: map[string]string{}, reserve: map[[2]int32]bool{}}
	b.dig = v.intern(State{Name: digName, Pass: passSkip})
	return b
}

func (b *bld) note(f string, a ...any) {
	if s := fmt.Sprintf(f, a...); len(b.Notes) < 40 {
		for _, n := range b.Notes {
			if n == s {
				return
			}
		}
		b.Notes = append(b.Notes, s)
	}
}

// at runs f with its origin moved to x,y,z and turned r quarter turns clockwise.
func (b *bld) at(x, y, z, r int32, f func()) {
	ox, oy, oz, rot := b.ox, b.oy, b.oz, b.rot
	dx, dz := turnXZ(x, z, b.rot)
	b.ox, b.oy, b.oz, b.rot = ox+dx, oy+y, oz+dz, (rot+int(r%4)+4)%4
	f()
	b.ox, b.oy, b.oz, b.rot = ox, oy, oz, rot
}

func turnXZ(x, z int32, r int) (int32, int32) {
	for ; r > 0; r-- {
		x, z = -z, x
	}
	return x, z
}

var blockAlias = map[string]string{"grass": "grass_block", "wood": "oak_planks", "planks": "oak_planks", "log": "oak_log", "leaves": "oak_leaves", "stone_brick": "stone_bricks", "brick": "bricks",
	"glass_panes": "glass_pane", "fence": "oak_fence", "door": "oak_door", "trapdoor": "oak_trapdoor", "stairs": "oak_stairs", "slab": "oak_slab", "path": "dirt_path", "grass_path": "dirt_path", "wool": "white_wool",
	"concrete": "white_concrete", "bed": "red_bed", "chain": "iron_chain", "quartz": "quartz_block", "snow_layer": "snow", "hay": "hay_block", "hay_bale": "hay_block", "slate": "deepslate", "sea_lanterns": "sea_lantern",
	"glow_stone": "glowstone", "deepslate_brick": "deepslate_bricks", "deepslate_tile": "deepslate_tiles", "mud_brick": "mud_bricks", "terracota": "terracotta", "wall_lantern": "lantern", "moss": "moss_block", "podzol_block": "podzol",
	"lapis": "lapis_block", "gold": "gold_block", "iron": "iron_block", "diamond": "diamond_block", "emerald": "emerald_block", "waterlily": "lily_pad", "copper": "copper_block", "water_source": "water", "none": "air", "empty": "air", "end_brick": "end_stone_bricks", "end_bricks": "end_stone_bricks", "bookshelves": "bookshelf", "sugarcane": "sugar_cane", "crafting_bench": "crafting_table", "workbench": "crafting_table", "leaf": "oak_leaves", "crop": "wheat", "crops": "wheat"}

// blockName finds the block a name means, forgiving small slips.
func blockName(n string) (string, bool) {
	t := javaTables().byName
	n = strings.TrimPrefix(strings.ReplaceAll(strings.ToLower(strings.TrimSpace(n)), " ", "_"), "minecraft:")
	if n == "air" || n == "cave_air" {
		return "air", true
	}
	if t["minecraft:"+n] != nil {
		return n, true
	}
	if a, ok := blockAlias[n]; ok {
		return a, true
	}
	for _, x := range []string{strings.TrimSuffix(n, "s"), n + "s", n + "_block", n + "_planks", strings.TrimSuffix(n, "_block"), strings.Replace(n, "bricks_", "brick_", 1), strings.Replace(n, "tiles_", "tile_", 1), strings.Replace(n, "_planks_", "_", 1), strings.Replace(n, "gray", "grey", 1), strings.Replace(n, "grey", "gray", 1)} {
		if t["minecraft:"+x] != nil {
			return x, true
		}
	}
	return "", false
}

var nearCache sync.Map

func nearestBlock(n string) string {
	if x, ok := nearCache.Load(n); ok {
		return x.(string)
	}
	n = strings.TrimPrefix(strings.ToLower(n), "minecraft:")
	best, score := "stone", 1<<30
	kind := n[strings.LastIndex(n, "_")+1:]
	names := make([]string, 0, 1300)
	for k := range javaTables().byName {
		names = append(names, k[10:])
	}
	sort.Strings(names)
	for _, k := range names {
		d := editDistance(n, k) * 4
		if !strings.HasSuffix(k, kind) {
			d += 9
		}
		if d < score {
			best, score = k, d
		}
	}
	nearCache.Store(n, best)
	return best
}

func editDistance(a, b string) int {
	p := make([]int, len(b)+1)
	for j := range p {
		p[j] = j
	}
	for i := 1; i <= len(a); i++ {
		d := p[0]
		p[0] = i
		for j := 1; j <= len(b); j++ {
			c := d
			if a[i-1] != b[j-1] {
				c++
			}
			d = p[j]
			p[j] = min(c, p[j]+1, p[j-1]+1)
		}
	}
	return p[len(b)]
}

// id turns a block name into a palette entry, turned to suit the current rotation.
func (b *bld) id(s string) uint16 {
	k := s + "#" + strconv.Itoa(b.rot)
	if id, ok := b.ids[k]; ok {
		return id
	}
	raw, p := splitState(strings.ReplaceAll(s, " ", ""))
	n, ok := blockName(raw)
	if !ok {
		n = nearestBlock(raw)
		b.Swaps[raw] = n
	}
	var id uint16
	if n == "air" {
		id = b.dig
	} else {
		if strings.HasSuffix(n, "leaves") {
			p["persistent"] = "true"
		}
		full := "minecraft:" + n
		for i := 0; i < b.rot; i++ {
			p = rotProps(full, p)
		}
		// The converter guesses missing properties by picking the closest, so fill in the ones that matter.
		if vs := javaTables().byName[full]; len(vs) > 0 {
			for q := range vs[0].props {
				if _, set := p[q]; !set {
					if d := defaultProp(q, vs); d != "" {
						p[q] = d
					}
				}
			}
		}
		id = b.v.javaToBedrock(n, p)
	}
	b.ids[k] = id
	return id
}

func defaultProp(q string, vs []variant) string {
	want := map[string]string{"facing": "north", "half": "bottom", "axis": "y", "waterlogged": "false", "lit": "true", "powered": "false", "open": "false", "type": "bottom", "shape": "straight", "level": "0", "layers": "1", "hinge": "left", "part": "foot", "face": "wall", "up": "true", "persistent": "true", "hanging": "false", "candles": "1", "rotation": "0", "age": "0", "extended": "false", "attached": "false", "in_wall": "false", "eye": "false", "flower_amount": "4", "segment_amount": "4", "tilt": "none", "leaves": "none", "pickles": "1", "honey_level": "0", "bites": "0", "charges": "0", "moisture": "7", "snowy": "false", "signal_fire": "false", "occupied": "false", "attachment": "floor", "delay": "1", "mode": "compare", "thickness": "tip", "vertical_direction": "up", "stage": "0", "orientation": "north_up"}[q]
	first := ""
	for _, v := range vs {
		x := v.props[q]
		if x == want {
			return want
		}
		if first == "" || x < first {
			first = x
		}
	}
	for _, alt := range []string{"lower", "single", "north_south", "north", "y", "false", "none", "0", "1"} {
		for _, v := range vs {
			if v.props[q] == alt {
				return alt
			}
		}
	}
	return first
}

func (b *bld) hash(x, y, z int32) uint32 {
	h := uint32(b.seed)*0x9E3779B1 ^ uint32(x)*0x85EBCA77 ^ uint32(y)*0xC2B2AE3D ^ uint32(z)*0x27D4EB2F
	h ^= h >> 15
	h *= 0x2C1B3C6D
	h ^= h >> 12
	h *= 0x297A2D39
	return h ^ h>>15
}

func (b *bld) rnd(x, y, z int32) float64 { return float64(b.hash(x, y, z)) / (1 << 32) }

// mix is one block or a weighted blend of several, written "stone_bricks*6|mossy_stone_bricks*2".
type mix struct {
	names []string
	upTo  []float64
}

var mixes sync.Map

func parseMix(s string) mix {
	if m, ok := mixes.Load(s); ok {
		return m.(mix)
	}
	var m mix
	t := 0.0
	for _, p := range strings.Split(s, "|") {
		n, w, ok := strings.Cut(p, "*")
		f := 1.0
		if ok {
			if x, err := strconv.ParseFloat(strings.TrimSpace(w), 64); err == nil && x > 0 {
				f = x
			}
		}
		if n = strings.TrimSpace(n); n != "" {
			t += f
			m.names, m.upTo = append(m.names, n), append(m.upTo, t)
		}
	}
	for i := range m.upTo {
		m.upTo[i] /= t
	}
	mixes.Store(s, m)
	return m
}

func (b *bld) set(x, y, z int32, s string) {
	if s == "" {
		return
	}
	dx, dz := turnXZ(x, z, b.rot)
	wx, wy, wz := b.ox+dx, b.oy+y, b.oz+dz
	if b.n++; b.n > maxDesign {
		if b.n == maxDesign+1 {
			b.note("the design is too big: it sets more than %d blocks", maxDesign)
		}
		return
	}
	if wx < -512 || wz < -512 || (wx > 1023 || wz > 1023) && !b.wide || wy < -60 || wy > 370 {
		b.note("some blocks are out of range, near %d,%d,%d", wx, wy, wz)
		return
	}
	if strings.IndexByte(s, '|') >= 0 {
		m := parseMix(s)
		if len(m.names) == 0 {
			return
		}
		r := b.rnd(wx, wy, wz)
		if b.calm {
			r = b.clump(wx, wy, wz)*.68 + r*.32
		}
		s = m.names[len(m.names)-1]
		for i, u := range m.upTo {
			if r < u {
				s = m.names[i]
				break
			}
		}
	} else if i := strings.IndexByte(s, '*'); i > 0 {
		s = s[:i]
	}
	b.v.Set(wx, wy, wz, b.id(s))
	// A bed's colour and a pot's plant aren't part of the block, so they're noted down beside it.
	if i := strings.Index(s, "_bed["); i > 0 && strings.Contains(s, "part=foot") {
		b.jot(wx, wy, wz, Extra{Kind: "bed", Color: dyeOf(strings.TrimPrefix(s[:i], "minecraft:"))})
	} else if strings.HasPrefix(s, "potted_") {
		n, _ := splitState(s)
		b.jot(wx, wy, wz, Extra{Kind: "pot", Plant: potItem(n[7:])})
	}
}

func (b *bld) jot(x, y, z int32, e Extra) {
	if b.extras == nil {
		b.extras = map[[3]int32]Extra{}
	}
	e.X, e.Y, e.Z = x, y, z
	b.extras[[3]int32{x, y, z}] = e
}

// sign puts up a sign facing a way, with words on it. On a wall it hangs on the block behind it.
func (b *bld) sign(x, y, z int32, facing, wood, text string, wall bool) {
	if _, ok := dirXZ[facing]; !ok {
		facing = "south"
	}
	n := strings.TrimSuffix(strings.TrimSuffix(wood, "_planks"), "_sign")
	if _, ok := blockName(n + "_sign"); !ok || n == "" {
		n = "oak"
	}
	if wall {
		b.set(x, y, z, n+"_wall_sign[facing="+facing+"]")
	} else {
		b.set(x, y, z, n+"_sign[rotation="+map[string]string{"south": "0", "west": "4", "north": "8", "east": "12"}[facing]+"]")
	}
	dx, dz := turnXZ(x, z, b.rot)
	b.jot(b.ox+dx, b.oy+y, b.oz+dz, Extra{Kind: "sign", Text: text})
}

// get reports what the design has at a spot, as a palette entry. 0 means untouched.
func (b *bld) get(x, y, z int32) uint16 {
	dx, dz := turnXZ(x, z, b.rot)
	return b.v.At(b.ox+dx, b.oy+y, b.oz+dz)
}

func (b *bld) empty(x, y, z int32) bool { g := b.get(x, y, z); return g == 0 || g == b.dig }

func order(a, c int32) (int32, int32) {
	if a > c {
		return c, a
	}
	return a, c
}

// box styles: solid, hollow (a shell), walls (no top or bottom), frame (edges only), corners (upright edges).
func (b *bld) box(x1, y1, z1, x2, y2, z2 int32, s, style string) {
	x1, x2 = order(x1, x2)
	y1, y2 = order(y1, y2)
	z1, z2 = order(z1, z2)
	if b.n > maxDesign {
		return
	}
	if (int64(x2)-int64(x1)+1)*(int64(y2)-int64(y1)+1)*(int64(z2)-int64(z1)+1) > maxDesign {
		b.note("a box is too big, from %d,%d,%d to %d,%d,%d", x1, y1, z1, x2, y2, z2)
		return
	}
	for y := y1; y <= y2; y++ {
		for z := z1; z <= z2; z++ {
			for x := x1; x <= x2; x++ {
				ex, ey, ez := x == x1 || x == x2, y == y1 || y == y2, z == z1 || z == z2
				ok := true
				switch style {
				case "hollow":
					ok = ex || ey || ez
				case "walls":
					ok = ex || ez
				case "frame":
					ok = ex && ey || ey && ez || ex && ez
				case "corners":
					ok = ex && ez
				}
				if ok {
					b.set(x, y, z, s)
				}
			}
		}
	}
}

func (b *bld) fill(x1, y1, z1, x2, y2, z2 int32, s string) { b.box(x1, y1, z1, x2, y2, z2, s, "solid") }
func (b *bld) walls(x1, y1, z1, x2, y2, z2 int32, s string) {
	b.box(x1, y1, z1, x2, y2, z2, s, "walls")
}

// disc covers a circle or ellipse. wall > 0 leaves the middle out.
func (b *bld) disc(cx, cy, cz, rx, rz, wall float64, s string) {
	y := int32(math.Round(cy))
	for z := int32(math.Floor(cz - rz)); z <= int32(math.Ceil(cz+rz)); z++ {
		for x := int32(math.Floor(cx - rx)); x <= int32(math.Ceil(cx+rx)); x++ {
			dx, dz := float64(x)-cx, float64(z)-cz
			in := func(rx, rz float64) bool {
				return rx > 0 && rz > 0 && dx*dx/((rx+.35)*(rx+.35))+dz*dz/((rz+.35)*(rz+.35)) <= 1
			}
			if in(rx, rz) && !(wall > 0 && in(rx-wall, rz-wall)) {
				b.set(x, y, z, s)
			}
		}
	}
}

func (b *bld) cylinder(cx, cy, cz, rx, rz, h, wall float64, s string) {
	for y := 0.0; y < h; y++ {
		b.disc(cx, cy+y, cz, rx, rz, wall, s)
	}
}

func (b *bld) cone(cx, cy, cz, r, h, wall float64, s string) {
	for y := 0.0; y < h; y++ {
		q := r * (1 - y/h)
		b.disc(cx, cy+y, cz, q, q, wall, s)
	}
}

// ball covers an ellipsoid. top keeps only the upper half, for domes.
func (b *bld) ball(cx, cy, cz, rx, ry, rz, wall float64, top bool, s string) {
	in := func(dx, dy, dz, k float64) bool {
		a, c, d := rx-k+.35, ry-k+.35, rz-k+.35
		return a > 0 && c > 0 && d > 0 && dx*dx/(a*a)+dy*dy/(c*c)+dz*dz/(d*d) <= 1
	}
	for y := math.Ceil(cy - ry); y <= math.Floor(cy+ry); y++ {
		if top && y < cy {
			continue
		}
		for z := math.Ceil(cz - rz); z <= math.Floor(cz+rz); z++ {
			for x := math.Ceil(cx - rx); x <= math.Floor(cx+rx); x++ {
				if in(x-cx, y-cy, z-cz, 0) && !(wall > 0 && in(x-cx, y-cy, z-cz, wall)) {
					b.set(int32(x), int32(y), int32(z), s)
				}
			}
		}
	}
}

func (b *bld) line(x1, y1, z1, x2, y2, z2 int32, s string, w int32) {
	n := max(abs(x2-x1), abs(y2-y1), abs(z2-z1), 1)
	w = min(w, 64)
	for i := int32(0); i <= n && b.n <= maxDesign; i++ {
		f := float64(i) / float64(n)
		x, y, z := lerp(x1, x2, f), lerp(y1, y2, f), lerp(z1, z2, f)
		if w <= 1 {
			b.set(x, y, z, s)
			continue
		}
		b.fill(x-(w-1)/2, y, z-(w-1)/2, x+w/2, y, z+w/2, s)
	}
}

func lerp(a, c int32, f float64) int32 { return int32(math.Round(float64(a) + float64(c-a)*f)) }
func abs(a int32) int32 {
	if a < 0 {
		return -a
	}
	return a
}

// family finds the stairs, slab and full block that belong with a material such as dark_oak or stone_bricks.
func family(s string) (stairs, slab, full string) {
	n, _ := splitState(s)
	n, _, _ = strings.Cut(n, "*")
	n, _, _ = strings.Cut(n, "|")
	n = strings.TrimPrefix(n, "minecraft:")
	t := javaTables().byName
	for _, suf := range []string{"_stairs", "_slab", "_planks", "_block"} {
		n = strings.TrimSuffix(n, suf)
	}
	stem := ""
	for _, c := range []string{n, strings.TrimSuffix(n, "s"), n + "_brick", "oak"} {
		if t["minecraft:"+c+"_stairs"] != nil {
			stem = c
			break
		}
	}
	stairs, slab, full = stem+"_stairs", stem+"_slab", stem
	for _, c := range []string{stem + "_planks", stem + "s", stem, stem + "_block"} {
		if t["minecraft:"+c] != nil {
			full = c
			break
		}
	}
	return
}

// roof covers a footprint from x1,z1 to x2,z2, with its eaves at y. gable fills the end walls.
func (b *bld) roof(style string, x1, z1, x2, z2, y int32, block, gable, axis string, over int32) int32 {
	x1, x2 = order(x1, x2)
	z1, z2 = order(z1, z2)
	st, sl, full := family(block)
	if axis != "x" && axis != "z" {
		axis = "x"
		if z2-z1 > x2-x1 {
			axis = "z"
		}
	}
	if axis == "z" && style != "flat" && style != "hip" && style != "pyramid" {
		// Build it along X, turned a quarter.
		h := int32(0)
		b.at(x2, 0, z1, 1, func() { h = b.roof(style, 0, 0, z2-z1, x2-x1, y, block, gable, "x", over) })
		return h
	}
	switch style {
	case "flat":
		b.fill(x1, y, z1, x2, y, z2, full)
		b.walls(x1-over, y, z1-over, x2+over, y, z2+over, full)
		b.walls(x1-over, y+1, z1-over, x2+over, y+1, z2+over, sl)
		return y + 1
	case "hip", "pyramid":
		a, c, e, f := x1-over, z1-over, x2+over, z2+over
		for ; ; y++ {
			if e-a <= 1 || f-c <= 1 {
				b.fill(a, y, c, e, y, f, sl)
				return y
			}
			for x := a; x <= e; x++ {
				b.set(x, y, c, st+"[facing=south]")
				b.set(x, y, f, st+"[facing=north]")
			}
			for z := c + 1; z < f; z++ {
				b.set(a, y, z, st+"[facing=east]")
				b.set(e, y, z, st+"[facing=west]")
			}
			b.box(a+1, y, c+1, e-1, y, f-1, "air", "solid")
			a, c, e, f = a+1, c+1, e-1, f-1
		}
	case "shed":
		for z, k := z1-over, int32(0); z <= z2+over; z, k = z+1, k+1 {
			for x := x1 - over; x <= x2+over; x++ {
				b.set(x, y+k, z, st+"[facing=south]")
			}
			if gable != "" && z >= z1 && z <= z2 {
				for h := y; h < y+k; h++ {
					b.set(x1, h, z, gable)
					b.set(x2, h, z, gable)
				}
			}
			if gable != "" && z == z2 {
				b.fill(x1, y, z, x2, y+k-1, z, gable)
			}
		}
		return y + z2 - z1 + 2*over
	}
	// gable, steep and gambrel all climb from both eaves to a ridge along X.
	lo, hi := z1-over, z2+over
	h := y
	for k := int32(0); lo <= hi; k++ {
		rise := int32(1)
		if style == "steep" {
			rise = 2
		}
		if style == "gambrel" {
			rise = 1
			if (z1+z2)/2-lo > (z2-z1+2*over)/4 {
				rise = 2
			}
		}
		for x := x1 - over; x <= x2+over; x++ {
			if lo == hi {
				b.set(x, h, lo, sl)
				continue
			}
			for r := int32(0); r < rise; r++ {
				a, c := full, full
				if r == rise-1 {
					a, c = st+"[facing=south]", st+"[facing=north]"
				}
				b.set(x, h+r, lo, a)
				b.set(x, h+r, hi, c)
			}
		}
		for r := int32(0); r < rise; r++ {
			for z := lo + 1; z < hi; z++ {
				if gable != "" && z >= z1 && z <= z2 {
					b.set(x1, h+r, z, gable)
					b.set(x2, h+r, z, gable)
				}
				if z > z1-1 && z < z2+1 {
					for x := x1 + 1; x < x2; x++ {
						b.set(x, h+r, z, "air")
					}
				}
			}
		}
		lo, hi, h = lo+1, hi-1, h+rise
	}
	return h
}

var dirXZ = map[string][2]int32{"north": {0, -1}, "east": {1, 0}, "south": {0, 1}, "west": {-1, 0}}
var opposite = map[string]string{"north": "south", "south": "north", "east": "west", "west": "east"}
var rightOf = map[string]string{"north": "east", "east": "south", "south": "west", "west": "north"}

// door places a door you walk through from the side it faces. y is its lower half. width 2 makes a pair.
func (b *bld) door(x, y, z int32, out, wood string, width int32) {
	if dirXZ[out] == [2]int32{} {
		out = "south"
	}
	in, d := opposite[out], dirXZ[rightOf[opposite[out]]]
	n, ok := blockName(wood)
	if !ok || !strings.HasSuffix(n, "_door") {
		n = strings.TrimSuffix(strings.TrimSuffix(wood, "_planks"), "_door") + "_door"
	}
	for i := int32(0); i < max(1, min(width, 2)); i++ {
		h := "left"
		if i == 1 {
			h = "right"
		}
		b.set(x+d[0]*i, y, z+d[1]*i, fmt.Sprintf("%s[facing=%s,half=lower,hinge=%s]", n, in, h))
		b.set(x+d[0]*i, y+1, z+d[1]*i, fmt.Sprintf("%s[facing=%s,half=upper,hinge=%s]", n, in, h))
	}
}

// bed lays a bed with its pillow at the far end.
func (b *bld) bed(x, y, z int32, facing, colour string) {
	d := dirXZ[facing]
	b.set(x, y, z, colour+"_bed[facing="+facing+",part=foot]")
	b.set(x+d[0], y, z+d[1], colour+"_bed[facing="+facing+",part=head]")
}

// climb builds a straight staircase that goes up towards facing.
func (b *bld) climb(x, y, z int32, facing, block string, width, steps int32, solid bool) {
	st, _, full := family(block)
	d, r := dirXZ[facing], dirXZ[rightOf[facing]]
	for i := int32(0); i < steps; i++ {
		for w := int32(0); w < max(1, width); w++ {
			px, pz := x+d[0]*i+r[0]*w, z+d[1]*i+r[1]*w
			b.set(px, y+i, pz, st+"[facing="+facing+"]")
			if solid {
				for h := y; h < y+i; h++ {
					b.set(px, h, pz, full)
				}
			} else if i > 0 {
				b.set(px, y+i-1, pz, st+"[facing="+opposite[facing]+",half=top]")
			}
			for h := y + i + 1; h <= y+i+3; h++ {
				b.set(px, h, pz, "air")
			}
		}
	}
}

// surface finds the highest solid block at a column, for planting things on.
func (b *bld) surface(x, z int32) (int32, bool) {
	dx, dz := turnXZ(x, z, b.rot)
	wx, wz := b.ox+dx, b.oz+dz
	for sy := int32(23); sy >= -4; sy-- {
		sec := b.v.Sections[[3]int32{wx >> 4, sy, wz >> 4}]
		if sec == nil {
			continue
		}
		for y := int32(15); y >= 0; y-- {
			if id := sec.B[y<<8|(wz&15)<<4|(wx&15)]; id != 0 && id != b.dig {
				return sy<<4 + y - b.oy, true
			}
		}
	}
	return 0, false
}

func (b *bld) nameAt(x, y, z int32) string {
	return strings.TrimPrefix(b.v.States[b.get(x, y, z)].Name, "minecraft:")
}

func soil(n string) bool {
	switch n {
	case "grass_block", "dirt", "podzol", "mycelium", "coarse_dirt", "moss_block", "farmland", "mud", "dirt_with_roots", "pale_moss_block", "crimson_nylium", "warped_nylium":
		return true
	}
	return false
}

// scatter sprinkles plants or blocks over open ground. bare means the ground hasn't been set, so it's the world's own grass.
func (b *bld) scatter(x1, z1, x2, z2 int32, s string, density float64) {
	x1, x2 = order(x1, x2)
	z1, z2 = order(z1, z2)
	for z := z1; z <= z2; z++ {
		for x := x1; x <= x2; x++ {
			dx, dz := turnXZ(x, z, b.rot)
			wx, wz := b.ox+dx, b.oz+dz
			if b.rnd(wx, 977, wz) >= density || b.reserve[[2]int32{wx, wz}] {
				continue
			}
			y, any := b.surface(x, z)
			if any && !soil(b.nameAt(x, y, z)) && !strings.HasPrefix(s, "snow") && !strings.HasPrefix(s, "dead_bush") {
				continue
			}
			if !any {
				y = 0
			}
			m := parseMix(s)
			r, k := b.rnd(wx, 311, wz), 0
			for k < len(m.upTo)-1 && r >= m.upTo[k] {
				k++
			}
			if n, _ := splitState(m.names[k]); isTall(n) {
				b.set(x, y+1, z, n+"[half=lower]")
				b.set(x, y+2, z, n+"[half=upper]")
			} else {
				b.set(x, y+1, z, m.names[k])
			}
		}
	}
}

func isTall(n string) bool {
	switch strings.TrimPrefix(n, "minecraft:") {
	case "tall_grass", "large_fern", "sunflower", "lilac", "rose_bush", "peony":
		return true
	}
	return false
}

// path lays a walkway between points, with ragged edges when loose.
func (b *bld) path(pts [][3]int32, s string, w int32, loose bool) {
	for i := 0; i+1 < len(pts); i++ {
		p, q := pts[i], pts[i+1]
		n := max(abs(q[0]-p[0]), abs(q[2]-p[2]), 1)
		for k := int32(0); k <= n; k++ {
			f := float64(k) / float64(n)
			x, y, z := lerp(p[0], q[0], f), lerp(p[1], q[1], f), lerp(p[2], q[2], f)
			for a := -(w - 1) / 2; a <= w/2; a++ {
				for c := -(w - 1) / 2; c <= w/2; c++ {
					edge := a == -(w-1)/2 || a == w/2 || c == -(w-1)/2 || c == w/2
					if loose && w > 2 && edge && b.rnd(x+a, 5, z+c) < .4 {
						continue
					}
					b.set(x+a, y, z+c, s)
					dx, dz := turnXZ(x+a, z+c, b.rot)
					b.reserve[[2]int32{b.ox + dx, b.oz + dz}] = true
				}
			}
		}
	}
}

// tree grows a tree from the ground block at x,y,z. size 0 to 2.
func (b *bld) tree(kind string, x, y, z int32, size int32) {
	s := b.hash(x+b.ox, y, z+b.oz)
	r := func(n uint32) int32 { s = s*1664525 + 1013904223; return int32(s >> 16 % n) }
	leaf := func(cx, cy, cz, rx, ry float64, l string) {
		for yy := math.Ceil(cy - ry); yy <= cy+ry; yy++ {
			for zz := math.Ceil(cz - rx); zz <= cz+rx; zz++ {
				for xx := math.Ceil(cx - rx); xx <= cx+rx; xx++ {
					d := (xx-cx)*(xx-cx)/(rx*rx) + (zz-cz)*(zz-cz)/(rx*rx) + (yy-cy)*(yy-cy)/(ry*ry)
					if d <= 1.02 && (d < .72 || b.rnd(int32(xx), int32(yy), int32(zz)) < .72) && b.empty(int32(xx), int32(yy), int32(zz)) {
						b.set(int32(xx), int32(yy), int32(zz), l)
					}
				}
			}
		}
	}
	fx, fz := float64(x), float64(z)
	trunk := func(h int32, l string) {
		for i := int32(1); i <= h; i++ {
			b.set(x, y+i, z, l)
		}
	}
	switch kind {
	case "spruce", "pine", "snowy_spruce":
		h := 7 + size*5 + r(4)
		trunk(h-1, "spruce_log")
		if size == 2 {
			for i := int32(1); i <= h-4; i++ {
				b.set(x+1, y+i, z, "spruce_log")
				b.set(x, y+i, z+1, "spruce_log")
				b.set(x+1, y+i, z+1, "spruce_log")
			}
			fx, fz = fx+.5, fz+.5
		}
		top := float64(y + h + 1)
		w := 2.2 + float64(size)*1.1
		for i, k := top, 0; i > float64(y+2+size); i, k = i-1, k+1 {
			f := (top - i) / (top - float64(y+2+size))
			q := w * (f*.75 + .25*float64(k%3)/2)
			if k < 2 {
				q = float64(k) * .8
			}
			for zz := math.Floor(fz - q); zz <= math.Ceil(fz+q); zz++ {
				for xx := math.Floor(fx - q); xx <= math.Ceil(fx+q); xx++ {
					if (xx-fx)*(xx-fx)+(zz-fz)*(zz-fz) <= q*q+.3 && b.empty(int32(xx), int32(i), int32(zz)) {
						b.set(int32(xx), int32(i), int32(zz), "spruce_leaves")
						if kind == "snowy_spruce" && b.empty(int32(xx), int32(i)+1, int32(zz)) {
							b.set(int32(xx), int32(i)+1, int32(zz), "snow[layers=1]")
						}
					}
				}
			}
		}
	case "birch":
		h := 6 + size*2 + r(3)
		trunk(h, "birch_log")
		leaf(fx, float64(y+h), fz, 2.4+float64(size)*.4, 2.6+float64(size)*.5, "birch_leaves")
	case "cherry":
		h := 4 + size*2 + r(2)
		trunk(h, "cherry_log")
		for i, d := range [][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			if i > int(size)+1 {
				break
			}
			l := 2 + size
			for k := int32(1); k <= l; k++ {
				ax := "x"
				if d[1] != 0 {
					ax = "z"
				}
				b.set(x+d[0]*k, y+h-1+k/2, z+d[1]*k, "cherry_log[axis="+ax+"]")
			}
			leaf(float64(x+d[0]*l), float64(y+h+1+l/2), float64(z+d[1]*l), 2.8+float64(size)*.5, 1.7, "cherry_leaves")
		}
		leaf(fx, float64(y+h+2), fz, 3.2+float64(size)*.6, 2, "cherry_leaves")
	case "acacia":
		h := 4 + size + r(2)
		trunk(h, "acacia_log")
		dx, dz := r(3)-1, r(3)-1
		for k := int32(1); k <= 2; k++ {
			b.set(x+dx*(k-1), y+h+k, z+dz*(k-1), "acacia_log")
			b.set(x+dx*k, y+h+k, z+dz*(k-1), "acacia_log")
			b.set(x+dx*k, y+h+k, z+dz*k, "acacia_log")
		}
		for k := 0.0; k < 2; k++ {
			b.disc(float64(x+dx*2), float64(y+h+3)+k, float64(z+dz*2), 3.4+float64(size)*.6-k*1.5, 3.4+float64(size)*.6-k*1.5, 0, "acacia_leaves")
		}
	case "jungle":
		h := 9 + size*6 + r(4)
		trunk(h, "jungle_log")
		leaf(fx, float64(y+h), fz, 3.6+float64(size), 2.2, "jungle_leaves")
		if size > 0 {
			leaf(fx+2, float64(y+h-5), fz, 2.2, 1.5, "jungle_leaves")
			leaf(fx-2, float64(y+h-7), fz+1, 2.2, 1.5, "jungle_leaves")
			b.set(x+1, y+h-5, z, "jungle_log[axis=x]")
			b.set(x-1, y+h-7, z, "jungle_log[axis=x]")
		}
	case "palm":
		h := 6 + size*2 + r(3)
		lean, dir := r(2)+1, []string{"north", "east", "south", "west"}[r(4)]
		d := dirXZ[dir]
		tx, tz := x, z
		for i := int32(1); i <= h; i++ {
			if i == h/2 || lean == 2 && i == h-1 {
				b.set(tx, y+i, tz, "stripped_jungle_log")
				tx, tz = tx+d[0], tz+d[1]
			}
			b.set(tx, y+i, tz, "stripped_jungle_log")
		}
		for _, q := range [][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {-1, -1}, {1, -1}, {-1, 1}} {
			l := int32(4)
			if q[0] != 0 && q[1] != 0 {
				l = 3
			}
			for k, last := int32(0), y+h+1; k <= l; k++ {
				at := y + h + 1 - max(0, k-1)/2 - k/4
				for ; last >= at; last-- {
					b.set(tx+q[0]*k, last, tz+q[1]*k, "jungle_leaves")
				}
				if q[0] != 0 && q[1] != 0 && k > 0 {
					b.set(tx+q[0]*(k-1), at, tz+q[1]*k, "jungle_leaves")
				}
				last = at
			}
		}
		b.set(tx, y+h+1, tz, "jungle_leaves")
	case "dead":
		h := 4 + size*2 + r(2)
		trunk(h, "stripped_oak_log")
		b.set(x+1, y+h-1, z, "stripped_oak_log[axis=x]")
		b.set(x, y+h-2, z-1, "stripped_oak_log[axis=z]")
	case "mushroom":
		h := 5 + size*2 + r(2)
		trunk(h, "mushroom_stem")
		c := "red_mushroom_block"
		if b.rnd(x+b.ox, 77, z+b.oz) < .5 {
			c = "brown_mushroom_block"
		}
		b.disc(fx, float64(y+h+1), fz, 2.4, 2.4, 0, c)
		b.disc(fx, float64(y+h), fz, 3.2, 3.2, 1, c)
		if c[0] == 'r' {
			b.disc(fx, float64(y+h-1), fz, 3.2, 3.2, 1, c)
		}
	case "bush":
		leaf(fx, float64(y+1), fz, 1.6+float64(size)*.5, 1.2+float64(size)*.3, "oak_leaves|azalea_leaves*.4")
	case "azalea":
		h := 3 + size + r(2)
		trunk(h, "oak_log")
		leaf(fx, float64(y+h+1), fz, 2.6+float64(size)*.5, 1.8, "azalea_leaves*2|flowering_azalea_leaves")
	default:
		l, w := "oak_leaves", "oak_log"
		if kind == "dark_oak" || kind == "pale_oak" || kind == "mangrove" {
			l, w = kind+"_leaves", kind+"_log"
		} else if kind != "oak" && kind != "" {
			b.note("there's no tree called %q; oak was used", kind)
		}
		h := 5 + size*2 + r(2)
		trunk(h, w)
		if size == 0 {
			leaf(fx, float64(y+h), fz, 2.4, 2.2, l)
			break
		}
		leaf(fx, float64(y+h+1), fz, 3+float64(size)*.7, 2.4+float64(size)*.3, l)
		for i, d := range [][2]int32{{1, 1}, {-1, 1}, {1, -1}, {-1, -1}} {
			if i > int(size)+1 {
				break
			}
			k := 2 + size
			b.line(x, y+h-2-int32(i%2), z, x+d[0]*k, y+h-int32(i%2), z+d[1]*k, w, 1)
			leaf(float64(x+d[0]*k), float64(y+h+1-int32(i%2)), float64(z+d[1]*k), 2.3+float64(size)*.4, 1.9, l)
		}
	}
}

// Design is what an AI writes and what's saved for each design.
type Design struct {
	Name  string           `json:"name"`
	About string           `json:"about,omitempty"`
	Parts []map[string]any `json:"parts"`
}

// Build runs a design through the toolkit.
func (d *Design) Build() *bld {
	name := d.Name
	if name == "" {
		name = "My design"
	}
	h := int64(7)
	for _, c := range name {
		h = h*31 + int64(c)
	}
	b := newBld(name, h)
	for i, p := range d.Parts {
		b.part(fmt.Sprintf("part %d", i+1), p)
	}
	b.checkup()
	return b
}

func (b *bld) part(where string, p map[string]any) {
	op := strings.ToLower(str(p, "op", "type", "shape", "kind"))
	where += " (" + op + ")"
	if b.steps++; b.steps > 1_000_000 {
		if b.steps == 1_000_001 {
			b.note("the design repeats itself too many times")
			b.n = max(b.n, maxDesign+1)
		}
		return
	}
	defer func() {
		if r := recover(); r != nil {
			b.note("%s couldn't be built: %v", where, r)
		}
	}()
	block := blockArg(p, "block", "blocks", "material")
	from, okF := vec(p, "from", "start", "min")
	to, okT := vec(p, "to", "end", "max")
	at, okA := vec(p, "at", "pos", "position", "center", "centre")
	if okF && !okT {
		if sz, ok := vec(p, "size"); ok {
			to, okT = [3]float64{from[0] + sz[0] - 1, from[1] + sz[1] - 1, from[2] + sz[2] - 1}, true
		}
	}
	need := func(ok bool, what string) bool {
		if !ok {
			b.note("%s needs %s", where, what)
		}
		return ok
	}
	i := func(f float64) int32 { return int32(math.Round(max(-4000, min(4000, f)))) }
	facing := strings.ToLower(str(p, "facing", "direction", "dir"))
	switch op {
	case "box", "fill", "cuboid", "wall", "walls", "floor", "clear", "air", "room", "hollow", "frame":
		if !need(okF && okT, "from and to") {
			return
		}
		style := strings.ToLower(str(p, "style", "fill", "mode"))
		switch op {
		case "clear", "air":
			block = "air"
		case "walls", "hollow", "frame":
			if style == "" {
				style = op
			}
		case "room":
			style = "hollow"
		}
		if b2, _ := p["hollow"].(bool); b2 {
			style = "hollow"
		}
		if !need(block != "", "a block") {
			return
		}
		b.box(i(from[0]), i(from[1]), i(from[2]), i(to[0]), i(to[1]), i(to[2]), block, style)
	case "set", "block", "blocks", "place", "points":
		if !need(block != "", "a block") {
			return
		}
		if okA {
			b.set(i(at[0]), i(at[1]), i(at[2]), block)
			if n, _ := splitState(block); isTall(n) {
				b.set(i(at[0]), i(at[1]), i(at[2]), n+"[half=lower]")
				b.set(i(at[0]), i(at[1])+1, i(at[2]), n+"[half=upper]")
			}
		}
		for _, q := range vecs(p, "points", "positions", "at", "list") {
			b.set(i(q[0]), i(q[1]), i(q[2]), block)
		}
	case "line", "beam":
		if need(okF && okT && block != "", "from, to and a block") {
			b.line(i(from[0]), i(from[1]), i(from[2]), i(to[0]), i(to[1]), i(to[2]), block, i(num(p, 1, "width", "thickness")))
		}
	case "cylinder", "disc", "circle", "cone", "sphere", "ball", "ellipsoid", "dome", "tower":
		if !need(okA && block != "", "at (its centre) and a block") {
			return
		}
		r := num(p, 4, "radius", "r")
		rx, rz := num(p, r, "radius_x", "rx"), num(p, r, "radius_z", "rz")
		ry := num(p, r, "radius_y", "ry")
		if r > 200 || rx > 200 || rz > 200 || ry > 200 {
			b.note("%s has too large a radius", where)
			return
		}
		h := num(p, 1, "height", "h")
		wall := num(p, 0, "wall", "thickness")
		if hol, _ := p["hollow"].(bool); hol && wall == 0 {
			wall = 1
		}
		switch op {
		case "cone":
			b.cone(at[0], at[1], at[2], r, num(p, r*1.5, "height", "h"), wall, block)
		case "sphere", "ball", "ellipsoid":
			b.ball(at[0], at[1], at[2], rx, ry, rz, wall, false, block)
		case "dome":
			b.ball(at[0], at[1], at[2], rx, num(p, ry, "height", "h"), rz, wall, true, block)
		default:
			b.cylinder(at[0], at[1], at[2], rx, rz, min(380, h), wall, block)
		}
	case "roof":
		if !need(okF && okT, "from and to, the walls it covers") {
			return
		}
		if block == "" {
			block = "dark_oak"
		}
		b.roof(strings.ToLower(str(p, "style", "shape")), i(from[0]), i(from[2]), i(to[0]), i(to[2]), i(max(from[1], to[1])), block, blockArg(p, "gable", "ends", "gable_block"), strings.ToLower(str(p, "ridge", "axis")), i(num(p, 1, "overhang")))
	case "door":
		if need(okA, "at") {
			w := i(num(p, 1, "width"))
			if dbl, _ := p["double"].(bool); dbl {
				w = 2
			}
			if block == "" {
				block = "oak_door"
			}
			b.door(i(at[0]), i(at[1]), i(at[2]), facing, block, w)
		}
	case "bed":
		if need(okA, "at") {
			if dirXZ[facing] == [2]int32{} {
				facing = "north"
			}
			c := str(p, "colour", "color")
			if c == "" {
				c = strings.TrimSuffix(block, "_bed")
			}
			if c == "" {
				c = "red"
			}
			b.bed(i(at[0]), i(at[1]), i(at[2]), facing, c)
		}
	case "stairs", "staircase", "steps":
		if need(okA, "at") {
			if dirXZ[facing] == [2]int32{} {
				facing = "north"
			}
			if block == "" {
				block = "oak"
			}
			sol, _ := p["solid"].(bool)
			b.climb(i(at[0]), i(at[1]), i(at[2]), facing, block, i(num(p, 1, "width")), min(200, i(num(p, 4, "steps", "height", "count"))), sol)
		}
	case "path", "road":
		pts := vecs(p, "points", "path")
		if okF && okT {
			pts = append(pts, from, to)
		}
		if need(len(pts) > 1, "at least two points") {
			if block == "" {
				block = "dirt_path*5|coarse_dirt|gravel"
			}
			var q [][3]int32
			for _, x := range pts {
				q = append(q, [3]int32{i(x[0]), i(x[1]), i(x[2])})
			}
			loose := true
			if l, ok := p["loose"].(bool); ok {
				loose = l
			}
			b.path(q, block, min(32, i(num(p, 3, "width"))), loose)
		}
	case "tree":
		for _, q := range append(vecs(p, "points", "positions"), at) {
			if q == at && !okA {
				continue
			}
			sz := i(num(p, 0, "size"))
			switch strings.ToLower(str(p, "size")) {
			case "medium":
				sz = 1
			case "large", "big":
				sz = 2
			}
			k := strings.ToLower(str(p, "species", "wood", "tree", "kind", "style"))
			b.tree(strings.TrimSuffix(k, "_log"), i(q[0]), i(q[1]), i(q[2]), max(0, min(2, sz)))
		}
	case "sign":
		if need(okA, "at") {
			wall, _ := p["wall"].(bool)
			b.sign(i(at[0]), i(at[1]), i(at[2]), facing, block, str(p, "text", "says"), wall)
		}
	case "scatter":
		if need(okF && okT, "from and to") {
			if block == "" {
				block = "short_grass*6|poppy|dandelion|cornflower"
			}
			b.scatter(i(from[0]), i(from[2]), i(to[0]), i(to[2]), block, num(p, .15, "density", "chance"))
		}
	case "replace":
		if need(okF && okT && block != "", "from, to and a block") {
			find := blockArg(p, "find", "replace", "old")
			n, _ := splitState(find)
			n, _ = blockName(n)
			want := ""
			if n != "" {
				want = b.v.States[b.id(n)].Name
			}
			x1, x2 := order(i(from[0]), i(to[0]))
			y1, y2 := order(i(from[1]), i(to[1]))
			z1, z2 := order(i(from[2]), i(to[2]))
			for y := max(y1, -60); y <= min(y2, 370); y++ {
				for z := z1; z <= z2; z++ {
					for x := x1; x <= x2; x++ {
						if g := b.get(x, y, z); g != 0 && b.v.States[g].Name == want {
							b.set(x, y, z, block)
						}
					}
				}
			}
		}
	case "layers", "pattern", "grid":
		if !need(okA, "at") {
			return
		}
		key, _ := p["key"].(map[string]any)
		lay, _ := p["layers"].([]any)
		if lay == nil {
			if rows, ok := p["rows"].([]any); ok {
				lay = []any{rows}
			}
		}
		for y, l := range lay {
			rows, _ := l.([]any)
			for z, r := range rows {
				s, _ := r.(string)
				for x, c := range []rune(s) {
					if c == ' ' || c == '.' && key["."] == nil {
						continue
					}
					n, ok := key[string(c)]
					if !ok {
						b.note("%s uses %q, which isn't in its key", where, string(c))
						continue
					}
					b.set(i(at[0])+int32(x), i(at[1])+int32(y), i(at[2])+int32(z), blockText(n))
				}
			}
		}
	case "repeat", "array":
		step, _ := vec(p, "step", "offset", "by")
		n := min(256, i(num(p, 2, "count", "times")))
		b.nest(where, func() {
			for k := int32(0); k < n && b.n <= maxDesign; k++ {
				b.at(i(step[0])*k, i(step[1])*k, i(step[2])*k, 0, func() { b.parts(where, p) })
			}
		})
	case "group", "copy":
		b.nest(where, func() {
			q := vecs(p, "points", "positions")
			if okA || len(q) == 0 {
				q = append(q, at)
			}
			for _, x := range q {
				b.at(i(x[0]), i(x[1]), i(x[2]), quarter(p), func() { b.parts(where, p) })
			}
		})
	case "preset":
		pr := findPreset(str(p, "name", "preset", "id"))
		if pr == nil {
			b.note("%s: there's no preset called %q", where, str(p, "name", "preset", "id"))
			return
		}
		b.nest(where, func() {
			b.at(i(at[0]), i(at[1]), i(at[2]), quarter(p), func() {
				o := pr.options(presetSize(p), str(p, "style"), 0)
				o.V = pr.V
				pr.Build(b, o)
			})
		})
	case "terrain", "biome":
		if need(okF && okT, "from and to") {
			x1, x2 := order(i(from[0]), i(to[0]))
			z1, z2 := order(i(from[2]), i(to[2]))
			if x2-x1 >= 512 || z2-z1 >= 512 {
				b.note("%s is bigger than 512 blocks", where)
				return
			}
			b.pads = nil
			pads, _ := p["keep_flat"].([]any)
			for _, x := range pads {
				if l, _ := x.([]any); len(l) == 4 {
					var q [4]int32
					for k := range q {
						f, _ := l[k].(float64)
						q[k] = i(f)
					}
					q[0], q[2] = order(q[0], q[2])
					q[1], q[3] = order(q[1], q[3])
					b.pads = append(b.pads, q)
				}
			}
			b.terrain(str(p, "biome", "name", "style"), x1, z1, x2, z2, num(p, 1, "height", "hills"), true)
		}
	case "":
		b.note("%s has no op", where)
	default:
		b.note("%s: there's no op called %q", where, op)
	}
}

func quarter(p map[string]any) int32 {
	r := num(p, 0, "rotate", "rotation", "turn")
	if r >= 45 || r <= -45 {
		r /= 90
	}
	return int32(math.Round(r))
}

func (b *bld) nest(where string, f func()) {
	if b.depth >= 5 {
		b.note("%s is nested too deeply", where)
		return
	}
	b.depth++
	f()
	b.depth--
}

func (b *bld) parts(where string, p map[string]any) {
	l, _ := p["parts"].([]any)
	if len(l) == 0 {
		b.note("%s has no parts", where)
	}
	for i, x := range l {
		if m, ok := x.(map[string]any); ok && b.n <= maxDesign {
			b.part(fmt.Sprintf("%s, part %d", where, i+1), m)
		}
	}
}

// presetSize takes 0, 1 and 2, or the words an AI is likely to use instead.
func presetSize(p map[string]any) int {
	switch s := strings.ToLower(str(p, "size")); {
	case strings.Contains(s, "small"):
		return 0
	case strings.Contains(s, "large"), strings.Contains(s, "big"), strings.Contains(s, "huge"):
		return 2
	}
	return int(num(p, 1, "size"))
}

func str(p map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := p[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func num(p map[string]any, def float64, keys ...string) float64 {
	for _, k := range keys {
		switch x := p[k].(type) {
		case float64:
			return x
		case string:
			if f, err := strconv.ParseFloat(x, 64); err == nil {
				return f
			}
		}
	}
	return def
}

func blockText(x any) string {
	switch t := x.(type) {
	case string:
		return t
	case []any:
		var s []string
		for _, y := range t {
			if n := blockText(y); n != "" {
				s = append(s, n)
			}
		}
		return strings.Join(s, "|")
	case map[string]any:
		if n := str(t, "block", "name", "id"); n != "" {
			return n + "*" + strconv.FormatFloat(num(t, 1, "weight", "w"), 'f', -1, 64)
		}
		var ks []string
		for k := range t {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		for i, k := range ks {
			ks[i] = k + "*" + strconv.FormatFloat(num(t, 1, k), 'f', -1, 64)
		}
		return strings.Join(ks, "|")
	}
	return ""
}

func blockArg(p map[string]any, keys ...string) string {
	for _, k := range keys {
		if s := blockText(p[k]); s != "" {
			return s
		}
	}
	return ""
}

func toVec(x any) (v [3]float64, ok bool) {
	switch t := x.(type) {
	case []any:
		if len(t) == 2 {
			t = []any{t[0], 0.0, t[1]}
		}
		if len(t) != 3 {
			return v, false
		}
		for i := range v {
			f, is := t[i].(float64)
			if !is {
				return v, false
			}
			v[i] = f
		}
		return v, true
	case map[string]any:
		if _, has := t["x"]; has {
			return [3]float64{num(t, 0, "x"), num(t, 0, "y"), num(t, 0, "z")}, true
		}
	}
	return v, false
}

func vec(p map[string]any, keys ...string) ([3]float64, bool) {
	for _, k := range keys {
		if v, ok := toVec(p[k]); ok {
			return v, true
		}
	}
	return [3]float64{}, false
}

func vecs(p map[string]any, keys ...string) [][3]float64 {
	var out [][3]float64
	for _, k := range keys {
		l, _ := p[k].([]any)
		for _, x := range l {
			if v, ok := toVec(x); ok {
				out = append(out, v)
			}
		}
	}
	return out
}

// checkup looks for the mistakes that spoil a build: doors into walls, torches in mid-air and parts that float.
func (b *bld) checkup() {
	v := b.v
	lk := make([]look, len(v.States))
	for i, s := range v.States {
		lk[i] = lookOf(s)
	}
	at := func(x, y, z int32) look { return lk[v.At(x, y, z)] }
	solid := func(l look) bool {
		return l.Shape != shNone && l.Shape != shTorch && l.Shape != shPlant && l.Shape != shCarpet && l.Shape != shLiquid && l.Shape != shLadder && l.Shape != shButton && l.Shape != shRail && l.Shape != shSign
	}
	d4 := [4][2]int32{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}
	for _, k := range sortedSections(v) {
		for i, id := range v.Sections[k].B {
			if id == 0 {
				continue
			}
			l := lk[id]
			x, y, z := k[0]<<4|int32(i&15), k[1]<<4|int32(i>>8), k[2]<<4|int32(i>>4&15)
			switch l.Shape {
			case shDoor:
				if l.Upper || l.Face < 0 {
					continue
				}
				for _, s := range []int8{l.Face, (l.Face + 2) % 4} {
					d := d4[s]
					if solid(at(x+d[0], y, z+d[1])) && at(x+d[0], y, z+d[1]).Shape == shCube || at(x+d[0], y+1, z+d[1]).Shape == shCube {
						b.note("the door at %d,%d,%d is blocked on its %s side", x, y, z, [4]string{"north", "east", "south", "west"}[s])
					}
				}
			case shTorch:
				if l.Face >= 0 {
					d := d4[(l.Face+2)%4]
					if !solid(at(x+d[0], y, z+d[1])) {
						b.note("the wall torch at %d,%d,%d has no wall behind it", x, y, z)
					}
				} else if y > 1 && !solid(at(x, y-1, z)) {
					b.note("the torch at %d,%d,%d has nothing under it", x, y, z)
				}
			case shLantern:
				if l.Upper && !solid(at(x, y+1, z)) {
					b.note("the hanging lantern at %d,%d,%d has nothing above it", x, y, z)
				} else if !l.Upper && y > 1 && !solid(at(x, y-1, z)) {
					b.note("the lantern at %d,%d,%d has nothing under it", x, y, z)
				}
			}
		}
	}
}

func sortedSections(v *Volume) [][3]int32 {
	ks := make([][3]int32, 0, len(v.Sections))
	for k := range v.Sections {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool {
		a, b := ks[i], ks[j]
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		if a[2] != b[2] {
			return a[2] < b[2]
		}
		return a[1] < b[1]
	})
	return ks
}

// parseDesign reads a design out of whatever text an AI sent back, including one that was cut off partway.
func parseDesign(text string) (*Design, error) {
	i := strings.Index(text, "{")
	if i < 0 {
		return nil, fmt.Errorf("there's no design in that text")
	}
	if j := strings.Index(text, `"parts"`); j > 0 {
		if k := strings.LastIndex(text[:j], "```"); k >= 0 {
			if n := strings.Index(text[k:j], "{"); n >= 0 {
				i = k + n
			}
		}
	}
	text = text[i:]
	var d Design
	dec := json.NewDecoder(strings.NewReader(text))
	if err := dec.Decode(&d); err == nil && len(d.Parts) > 0 {
		return &d, nil
	}
	// Rescue every finished part.
	d = Design{}
	head, rest, ok := strings.Cut(text, `"parts"`)
	if !ok {
		return nil, fmt.Errorf("that text has no parts list, so it isn't a design")
	}
	var h struct{ Name, About string }
	if json.Unmarshal([]byte(strings.TrimRight(strings.TrimSpace(head), ",")+"}"), &h) == nil {
		d.Name, d.About = h.Name, h.About
	}
	for _, p := range splitObjects(rest) {
		var m map[string]any
		if json.Unmarshal([]byte(p), &m) == nil {
			d.Parts = append(d.Parts, m)
		}
	}
	if len(d.Parts) == 0 {
		return nil, fmt.Errorf("the design in that text can't be read")
	}
	return &d, nil
}

// splitObjects returns each complete top-level {...} of a JSON list.
func splitObjects(s string) []string {
	var out []string
	depth, start, inStr, esc := 0, 0, false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case esc:
			esc = false
		case inStr:
			if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
		case c == '"':
			inStr = true
		case c == '{':
			if depth == 0 {
				start = i
			}
			depth++
		case c == '}':
			if depth--; depth == 0 {
				out = append(out, s[start:i+1])
			}
			if depth < 0 {
				return out
			}
		case c == ']' && depth == 0:
			return out
		}
	}
	return out
}
