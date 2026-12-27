package main

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strings"
)

// Fitting a build into the land. The ground slopes to meet it, up or down, in whatever the land around is made of. Trees
// and plants are kept off its walls, and any tree in the way comes out whole. The result depends only on the plan and on
// what was saved of the player's world, so it can always be worked out again, and undone.

const (
	fitReach = 32           // the widest a slope gets
	fitRoom  = fitReach + 8 // and how far round a build the land matters, as a tree on the slope may lean out past it
	fitMax   = 320          // builds bigger than this keep a straight edge
	fitApron = 2.9          // flat ground kept round the walls
	noGround = int32(-1 << 20)
)

// fits says whether an item is blended into the land.
func (it *Item) fits() bool { return it.Fit > 0 && it.canFit() }

func (it *Item) canFit() bool { return !it.Terrain && !it.Loose && it.W <= fitMax && it.D <= fitMax }

// room is all the ground an item can change, or has to know about.
func (it *Item) room() Box {
	b := it.box()
	if it.fits() {
		b.X1, b.Z1, b.X2, b.Z2 = b.X1-fitRoom, b.Z1-fitRoom, b.X2+fitRoom, b.Z2+fitRoom
	}
	return b
}

// patch is what fitting one item changes, in world coordinates. digName marks what becomes empty.
type patch struct {
	v    *Volume
	box  Box
	low  int32
	n    int
	hash uint64
}

// Kinds of block, as the land sees them.
const (
	kAir = uint8(iota)
	kLand
	kLog
	kLeaf
	kPlant
	kWater
	kMade // everything somebody built
)

var landNames = map[string]bool{}

func init() {
	for _, n := range strings.Fields(`grass_block dirt coarse_dirt podzol mycelium dirt_with_roots mud muddy_mangrove_roots packed_mud moss_block pale_moss_block grass farmland
		stone granite diorite andesite deepslate tuff calcite gravel sand red_sand sandstone red_sandstone clay snow powder_snow ice packed_ice blue_ice frosted_ice
		hardened_clay netherrack soul_sand soul_soil basalt blackstone magma crimson_nylium warped_nylium end_stone bedrock dripstone_block smooth_basalt obsidian
		infested_stone infested_deepslate suspicious_sand suspicious_gravel amethyst_block budding_amethyst sculk raw_iron_block raw_copper_block`) {
		landNames[n] = true
	}
	for _, c := range strings.Fields("white orange magenta light_blue yellow lime pink gray light_gray cyan purple blue brown green red black") {
		landNames[c+"_terracotta"] = true
	}
}

func kindOf(s State) uint8 {
	n := strings.TrimPrefix(s.Name, "minecraft:")
	end := func(l ...string) bool {
		for _, x := range l {
			if strings.HasSuffix(n, x) {
				return true
			}
		}
		return false
	}
	switch {
	case n == "air" || s.Name == digName || n == "light_block":
		return kAir
	case landNames[n] || end("_ore"):
		return kLand
	case n == "water" || n == "lava" || n == "flowing_water" || n == "flowing_lava" || n == "bubble_column":
		return kWater
	case strings.HasPrefix(n, "stripped_"):
		return kMade
	case end("_log", "_wood", "_stem", "_hyphae") && !strings.HasPrefix(n, "melon") && !strings.HasPrefix(n, "pumpkin"), n == "mushroom_stem", n == "mangrove_roots":
		return kLog
	case end("leaves", "_leaves_flowered", "mushroom_block", "wart_block"), n == "shroomlight", n == "vine", n == "cocoa", n == "bee_nest", n == "hanging_roots", strings.Contains(n, "hanging_moss"),
		strings.Contains(n, "weeping_vines"), strings.Contains(n, "twisting_vines"), n == "mangrove_propagule", strings.Contains(n, "cave_vines"):
		return kLeaf
	case n == "cactus", n == "bamboo", n == "melon_block", n == "pumpkin", n == "snow_layer", n == "waterlily", n == "leaf_litter", n == "pink_petals", n == "wildflowers", n == "moss_carpet", n == "pale_moss_carpet",
		n == "seagrass", n == "kelp", n == "reeds", n == "sea_pickle", n == "web", strings.HasPrefix(n, "chorus_"), strings.Contains(n, "coral"), n == "glow_lichen":
		return kPlant
	case hasAnyOf(n, "torch", "button", "lever", "rail", "redstone", "repeater", "comparator", "sign", "door", "carpet", "ladder", "bed", "plate", "trip", "banner", "lantern", "candle", "bell", "scaffolding", "skull", "head", "cake", "string", "egg", "pot"):
		return kMade
	}
	if s.Pass == passAttached {
		return kPlant
	}
	return kMade
}

// Ground that looks right on top. Bare rock only counts where the land is mostly rock.
var topSoil = map[string]string{ // and what goes under it
	"grass_block": "dirt", "podzol": "dirt", "mycelium": "dirt", "moss_block": "dirt", "pale_moss_block": "dirt", "coarse_dirt": "dirt", "dirt": "dirt", "dirt_with_roots": "dirt", "mud": "mud",
	"snow": "dirt", "sand": "sandstone", "red_sand": "hardened_clay", "sandstone": "sandstone", "red_sandstone": "red_sandstone", "hardened_clay": "hardened_clay",
	"netherrack": "netherrack", "crimson_nylium": "netherrack", "warped_nylium": "netherrack", "soul_sand": "soul_soil", "soul_soil": "soul_soil", "end_stone": "end_stone", "clay": "clay",
}

var bareRock = map[string]bool{"stone": true, "granite": true, "diorite": true, "andesite": true, "deepslate": true, "tuff": true, "calcite": true, "gravel": true, "blackstone": true, "basalt": true}

// Ground that turns to dirt, or its like, once it's buried.
var livingTop = map[string]bool{"grass_block": true, "podzol": true, "mycelium": true, "crimson_nylium": true, "warped_nylium": true, "snow": true, "sand": true, "red_sand": true, "gravel": true}

func bare(s State) string { return strings.TrimPrefix(s.Name, "minecraft:") }

// ripple is gentle, repeatable unevenness from -1 to 1, so a slope doesn't look like a staircase.
func ripple(x, z int32) float64 {
	at := func(a, b int32) float64 {
		h := uint32(a)*0x9E3779B1 ^ uint32(b)*0x85EBCA77
		h ^= h >> 15
		h *= 0x2C1B3C6D
		h ^= h >> 13
		return float64(h&0xffff)/32767.5 - 1
	}
	const p = 5
	fx, fz := float64(x)/p, float64(z)/p
	ix, iz := math.Floor(fx), math.Floor(fz)
	u, w := smooth(0, 1, fx-ix), smooth(0, 1, fz-iz)
	a, b := int32(ix), int32(iz)
	return (at(a, b)*(1-u)+at(a+1, b)*u)*(1-w) + (at(a, b+1)*(1-u)+at(a+1, b+1)*u)*w
}

// patch works out how an item is fitted in. Results are kept, as the map and the 3D view ask for them a piece at a time.
func (s *studio) patch(w *World, it *Item) (*patch, error) {
	room, y0 := it.room(), s.level(w, it)
	h := fnv.New128a()
	alone := w.Flat && y0 == w.Ground
	fmt.Fprint(h, w.ID, w.Flat, w.Ground, w.Kind, "|")
	for _, st := range s.stands(w) {
		if st.l != nil && st.l.Box.hits(room) {
			alone = false
			fmt.Fprint(h, "saved ", st.l.serial, "|")
		}
		if st.it == nil {
			continue
		}
		if st.it.ID != it.ID && !st.it.room().hits(room) {
			continue
		}
		o := st.it
		b, _ := json.Marshal(o.Src)
		fmt.Fprint(h, string(b), o.X, " ", o.Z, " ", o.Rot, " ", s.level(w, o), " ", o.fits(), " ", o.W, " ", o.D, "|")
		if o.ID == it.ID {
			break
		}
		alone = false
	}
	if alone { // a build on bare flat ground at its own height needs nothing
		return &patch{v: newVolume()}, nil
	}
	k := string(h.Sum(nil))
	s.fitMu.Lock()
	p := s.fitted[k]
	s.fitMu.Unlock()
	if p != nil {
		return p, nil
	}
	p, err := s.fitIn(w, it, room, y0)
	if err != nil {
		return nil, err
	}
	s.fitMu.Lock()
	if s.fitted == nil || len(s.fitted) > 30 {
		s.fitted = map[string]*patch{}
	}
	s.fitted[k] = p
	s.fitMu.Unlock()
	return p, nil
}

func (s *studio) fitIn(w *World, it *Item, room Box, y0 int32) (*patch, error) {
	out := &patch{v: newVolume()}
	m, err := s.model(it.Src, it.Rot)
	if err != nil {
		return nil, err
	}
	u, _, err := s.composeTo(w, room, it.ID)
	if err != nil {
		return nil, err
	}
	low, top := int32(320), int32(-65)
	for k, sec := range u.Sections {
		for i, id := range sec.B {
			if id != 0 {
				y := k[1]<<4 | int32(i>>8)
				low, top = min(low, y), max(top, y)
			}
		}
	}
	if top < low {
		return out, nil
	}
	W, D, H := room.X2-room.X1+1, room.Z2-room.Z1+1, top-low+1
	A := W * D
	// Everything in the room, in one block of memory.
	cell := make([]uint16, A*H)
	for k, sec := range u.Sections {
		for i, id := range sec.B {
			if id == 0 {
				continue
			}
			x, y, z := k[0]<<4|int32(i&15), k[1]<<4|int32(i>>8), k[2]<<4|int32(i>>4&15)
			if x >= room.X1 && x <= room.X2 && z >= room.Z1 && z <= room.Z2 {
				cell[(y-low)*A+(z-room.Z1)*W+x-room.X1] = id
			}
		}
	}
	kinds, names := make([]uint8, len(u.States)), make([]string, len(u.States))
	odd := false
	for i, st := range u.States {
		kinds[i], names[i] = kindOf(st), bare(st)
		odd = odd || i > 0 && kinds[i] == kMade
	}
	kinds[0] = kAir
	// Terrain has rocks and the like in blocks that people build with too. They count as land.
	var wild *Volume
	if odd {
		t := *w
		t.ID, t.sv, t.Items = "", nil, nil
		for _, o := range w.Items {
			if o.Terrain && o.box().hits(room) {
				t.Items = append(t.Items, o)
			}
		}
		if len(t.Items) > 0 {
			if wild, _, err = s.composeTo(&t, room, 0); err != nil {
				return nil, err
			}
		}
	}
	isWild := func(c, y int32) bool {
		if a := (y-low)*A + c; names[cell[a]] == "mossy_cobblestone" { // a mossy boulder, unless it's part of something else
			alone := true
			for _, d := range [][3]int32{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
				x, z, v := c%W+d[0], c/W+d[2], y-low+d[1]
				if x < 0 || z < 0 || v < 0 || x >= W || z >= D || v >= H {
					continue
				}
				if o := cell[v*A+z*W+x]; kinds[o] == kMade && names[o] != "mossy_cobblestone" {
					alone = false
				}
			}
			if alone {
				return true
			}
		}
		if wild == nil {
			return false
		}
		id := wild.At(room.X1+c%W, y, room.Z1+c/W)
		return id != 0 && wild.States[id].Name == u.States[cell[(y-low)*A+c]].Name
	}
	kind := func(c, y int32) uint8 {
		if y < low || y > top {
			return kAir
		}
		k := kinds[cell[(y-low)*A+c]]
		if k == kMade && isWild(c, y) {
			return kLand
		}
		return k
	}

	// The build's own footprint, with any courtyards, and how far everything else is from it.
	own, solid := make([]bool, A), make([]bool, A)
	pc, err := m.win(0, 0, m.W-1, m.D-1)
	if err != nil {
		return nil, err
	}
	for z := int32(0); z < m.D; z++ {
		for x := int32(0); x < m.W; x++ {
			for y := int32(0); y < m.H; y++ {
				if pc.At(x, y, z) != 0 {
					own[(it.Z+z-room.Z1)*W+it.X+x-room.X1] = true
					break
				}
			}
		}
	}
	outside := make([]bool, A)
	todo := make([]int32, 0, A)
	for c := int32(0); c < A; c++ {
		if x, z := c%W, c/W; x == 0 || z == 0 || x == W-1 || z == D-1 {
			outside[c] = true
			todo = append(todo, c)
		}
	}
	for len(todo) > 0 {
		c := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		x, z := c%W, c/W
		for _, q := range [][2]int32{{x - 1, z}, {x + 1, z}, {x, z - 1}, {x, z + 1}} {
			if n := q[1]*W + q[0]; q[0] >= 0 && q[1] >= 0 && q[0] < W && q[1] < D && !outside[n] && !own[n] {
				outside[n] = true
				todo = append(todo, n)
			}
		}
	}
	dist := make([]float32, A)
	for c := range dist {
		if solid[c] = !outside[c]; !solid[c] {
			dist[c] = 1e6
		}
	}
	near := func(c, x, z int32, by float32) {
		if x >= 0 && z >= 0 && x < W && z < D {
			dist[c] = min(dist[c], dist[z*W+x]+by)
		}
	}
	for c := int32(0); c < A; c++ {
		x, z := c%W, c/W
		near(c, x-1, z, 1)
		near(c, x, z-1, 1)
		near(c, x-1, z-1, 1.414)
		near(c, x+1, z-1, 1.414)
	}
	for c := A - 1; c >= 0; c-- {
		x, z := c%W, c/W
		near(c, x+1, z, 1)
		near(c, x, z+1, 1)
		near(c, x+1, z+1, 1.414)
		near(c, x-1, z+1, 1.414)
	}
	away := func(c int32) float64 { return max(0, float64(dist[c])-fitApron) } // 0 where the ground is kept flat

	// The land: how high each column stands, and what's on top.
	g, wl, made := make([]int32, A), make([]int32, A), make([]bool, A)
	rocky, soily := 0, 0
	for c := int32(0); c < A; c++ {
		g[c], wl[c] = noGround, noGround
	down:
		for y := top; y >= low; y-- {
			switch kind(c, y) {
			case kLand:
				g[c] = y
				break down
			case kWater:
				if wl[c] == noGround {
					wl[c] = y
				}
			case kMade:
				made[c] = true
			}
		}
		if g[c] != noGround {
			if n := names[cell[(g[c]-low)*A+c]]; bareRock[n] {
				rocky++
			} else if topSoil[n] != "" {
				soily++
			}
		}
	}

	// Trees: each log and leaf belongs to the nearest trunk that stands on the ground.
	owner := make([]int16, len(cell)) // 0 for nobody
	type seed struct {
		cols        []int32
		leaves      int
		logs, walls int // logs, and how many of them have something built against them
		wild        bool
	}
	seeds := []seed{{}}
	foot := make([]int16, A)
	for c := int32(0); c < A; c++ {
		if g[c] == noGround || foot[c] != 0 || kind(c, g[c]+1) != kLog || len(seeds) >= 32000 {
			continue
		}
		n := int16(len(seeds))
		sd := seed{wild: wild != nil && isWild(c, g[c]+1)}
		foot[c] = n
		todo = append(todo[:0], c)
		for len(todo) > 0 {
			c := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			sd.cols = append(sd.cols, c)
			for dz := int32(-1); dz <= 1; dz++ {
				for dx := int32(-1); dx <= 1; dx++ {
					x, z := c%W+dx, c/W+dz
					if x < 0 || z < 0 || x >= W || z >= D {
						continue
					}
					if q := z*W + x; foot[q] == 0 && g[q] != noGround && kind(q, g[q]+1) == kLog {
						foot[q] = n
						todo = append(todo, q)
					}
				}
			}
		}
		seeds = append(seeds, sd)
	}
	spread := func(q []int32, ok func(k uint8) bool) {
		for i := 0; i < len(q); i++ {
			a := q[i]
			c, y := a%A, a/A
			x, z := c%W, c/W
			o, joined := owner[a], false
			if kinds[cell[a]] == kLog {
				seeds[o].logs++
			}
			for dy := int32(-1); dy <= 1; dy++ {
				for dz := int32(-1); dz <= 1; dz++ {
					for dx := int32(-1); dx <= 1; dx++ {
						nx, ny, nz := x+dx, y+dy, z+dz
						if nx < 0 || ny < 0 || nz < 0 || nx >= W || nz >= D || ny >= H {
							continue
						}
						b := ny*A + nz*W + nx
						if owner[b] != 0 || b == a || cell[b] == 0 {
							continue
						}
						k := kinds[cell[b]]
						if k == kMade && !joined && kinds[cell[a]] == kLog && dx*dx+dy*dy+dz*dz == 1 && !isWild(nz*W+nx, ny+low) {
							joined = true
							seeds[o].walls++
						}
						if !ok(k) {
							continue
						}
						if owner[b] = o; k == kLeaf {
							seeds[o].leaves++
						}
						q = append(q, b)
					}
				}
			}
		}
	}
	var q []int32
	for n := 1; n < len(seeds); n++ {
		for _, c := range seeds[n].cols {
			a := (g[c]+1-low)*A + c
			owner[a] = int16(n)
			q = append(q, a)
		}
	}
	spread(q, func(k uint8) bool { return k == kLog || k == kLeaf })
	// Bushes are leaves that stand on the ground by themselves.
	for c := int32(0); c < A && len(seeds) < 32000; c++ {
		if g[c] == noGround || kind(c, g[c]+1) != kLeaf {
			continue
		}
		if a := (g[c]+1-low)*A + c; owner[a] == 0 {
			owner[a] = int16(len(seeds))
			seeds = append(seeds, seed{cols: []int32{c}, leaves: 1, wild: true})
			spread([]int32{a}, func(k uint8) bool { return k == kLeaf })
		}
	}
	tree := func(n int16) bool { // logs with something built on to them are a house, unless there's a whole crown of leaves
		sd := seeds[n]
		return sd.leaves > 0 && sd.leaves >= 2*sd.logs || sd.walls == 0 && (sd.leaves > 0 || sd.wild)
	}
	for a, o := range owner {
		if o != 0 && !tree(o) && kinds[cell[a]] == kLog {
			made[int32(a)%A] = true
		}
	}

	// Which columns set an example for the ground, and which one each column follows.
	rock := rocky*100 > 35*(rocky+soily)
	from := make([]int32, A)
	todo = todo[:0]
	for c := int32(0); c < A; c++ {
		from[c] = -1
		if g[c] == noGround || made[c] || wl[c] > g[c] || foot[c] != 0 {
			continue
		}
		if n := names[cell[(g[c]-low)*A+c]]; topSoil[n] != "" || rock && bareRock[n] {
			from[c] = c
			todo = append(todo, c)
		}
	}
	for i := 0; i < len(todo); i++ {
		c := todo[i]
		for dz := int32(-1); dz <= 1; dz++ {
			for dx := int32(-1); dx <= 1; dx++ {
				if x, z := c%W+dx, c/W+dz; x >= 0 && z >= 0 && x < W && z < D && from[z*W+x] < 0 {
					from[z*W+x] = from[c]
					todo = append(todo, z*W+x)
				}
			}
		}
	}

	// How high the ground will be.
	floor := int32(-63)
	if w.Flat {
		floor = w.deepest(it)
	}
	level := max(y0, floor)
	to := make([]int32, A)
	left := make([]bool, A) // left just as it is
	for c := int32(0); c < A; c++ {
		to[c] = g[c]
		if g[c] == noGround || made[c] && !solid[c] {
			left[c] = true
			continue
		}
		wet, d := wl[c] > g[c], away(c)
		if d == 0 {
			if to[c] = level; !solid[c] && wet && wl[c] >= level {
				to[c], left[c] = g[c], true
			}
			continue
		}
		land := max(g[c], wl[c])
		diff := float64(land - level)
		wide := min(fitReach, math.Abs(diff)*1.7+2)
		if diff == 0 || d >= wide {
			continue
		}
		t := d / wide
		x, z := room.X1+c%W, room.Z1+c/W
		v := diff*smooth(0, 1, t) + ripple(x, z)*2*t*(1-t)*min(1, math.Abs(diff)/3)
		y := level + round32(v)
		y = max(min(level, land), min(max(level, land), y))
		if wet && y <= wl[c] { // a slope runs down into water, and never drains it
			continue
		}
		to[c] = y
	}
	for c := int32(0); c < A; c++ { // nor does it let water out at the side
		if to[c] >= g[c] || solid[c] || left[c] {
			continue
		}
		for dz := int32(-1); dz <= 1; dz++ {
			for dx := int32(-1); dx <= 1; dx++ {
				if x, z := c%W+dx, c/W+dz; x >= 0 && z >= 0 && x < W && z < D {
					if n := z*W + x; wl[n] > g[n] && to[n] == g[n] && wl[n] > to[c] {
						to[c] = min(g[c], wl[n])
					}
				}
			}
		}
	}

	ids := map[uint16]uint16{}
	dig := out.v.intern(State{Name: digName, Pass: passSkip})
	set := func(c, y int32, id uint16) { // id is one of u's, or 0 for empty
		if y < -64 || y > 319 {
			return
		}
		n := dig
		if id != 0 {
			if ids[id] == 0 {
				ids[id] = out.v.intern(u.States[id])
			}
			n = ids[id]
		}
		out.v.Set(room.X1+c%W, y, room.Z1+c/W, n)
	}
	get := func(c, y int32) uint16 {
		if y < low || y > top {
			return 0
		}
		return cell[(y-low)*A+c]
	}
	block := map[string]uint16{}
	under := func(top uint16) uint16 { // what goes below a kind of ground
		n := topSoil[names[top]]
		if n == "" {
			return top
		}
		if n == names[top] {
			return top
		}
		if _, ok := block[n]; !ok {
			block[n] = u.Intern("minecraft:"+n, map[string]any{})
			for len(names) < len(u.States) {
				names = append(names, bare(u.States[len(names)]))
				kinds = append(kinds, kindOf(u.States[len(kinds)]))
			}
		}
		return block[n]
	}

	// Trees that are in the way, whole.
	fell := make([]bool, len(seeds))
	for n := 1; n < len(seeds); n++ {
		if !tree(int16(n)) {
			continue
		}
		for _, c := range seeds[n].cols {
			if solid[c] || away(c) <= 3 && (seeds[n].leaves > 0 || away(c) == 0) || to[c] != g[c] {
				fell[n] = true
			}
		}
	}
	clear := func(a int32) {
		c, y := a%A, a/A+low
		set(c, y, 0)
		for up := y + 1; kind(c, up) == kPlant; up++ { // snow or a plant on top of it
			set(c, up, 0)
		}
	}
	for a, o := range owner {
		c := int32(a) % A
		if o != 0 && fell[o] || away(c) <= 1 && !left[c] && (kinds[cell[a]] == kLeaf || o != 0 && tree(o)) {
			clear(int32(a))
		}
	}

	for c := int32(0); c < A; c++ {
		if left[c] || g[c] == noGround {
			continue
		}
		h, was, flat := to[c], g[c], away(c) == 0
		skin := get(c, was)
		trunk := foot[c] != 0 && fell[foot[c]]
		if from[c] >= 0 && (from[c] != c || trunk) {
			skin = get(from[c], g[from[c]])
		}
		if from[c] < 0 && topSoil[names[skin]] == "" { // nothing to go by
			skin = u.Intern("minecraft:grass_block", nil)
			for len(names) < len(u.States) {
				names = append(names, bare(u.States[len(names)]))
				kinds = append(kinds, kindOf(u.States[len(kinds)]))
			}
		}
		if h == was {
			if flat {
				for y := h + 1; y <= top; y++ {
					if get(c, y) != 0 {
						set(c, y, 0)
					}
				}
			}
			if trunk || flat && kind(c, was) == kLand && topSoil[names[get(c, was)]] == "" && !rock {
				set(c, was, skin) // the ground where a trunk or a rock stood
			}
		} else {
			// Plants ride on the ground, except by the walls.
			var ride []uint16
			if !flat && away(c) > 1 && foot[c] == 0 {
				for y := was + 1; kind(c, y) == kPlant; y++ {
					ride = append(ride, get(c, y))
				}
				if len(ride) > 2 || wl[c] > was {
					ride = nil
				}
			}
			for y := was + 1; kind(c, y) == kPlant; y++ {
				set(c, y, 0)
			}
			if flat {
				for y := h + 1; y <= top; y++ {
					if get(c, y) != 0 {
						set(c, y, 0)
					}
				}
			} else {
				for y := h + 1; y <= was; y++ {
					set(c, y, 0)
				}
			}
			below := under(skin)
			if h > was {
				if livingTop[names[get(c, was)]] {
					set(c, was, below)
				}
				for y := was + 1; y < h; y++ {
					set(c, y, below)
				}
			} else if below != skin {
				for y := h - 1; y >= max(low, h-2); y-- {
					if n := names[get(c, y)]; kind(c, y) == kLand && n != "bedrock" && y > floor {
						set(c, y, below)
					}
				}
			}
			set(c, h, skin)
			for i, id := range ride {
				if y := h + 1 + int32(i); y > was+int32(len(ride)) && kind(c, y) != kAir {
					break
				} else {
					set(c, y, id)
				}
			}
		}
		if flat && !own[c] && from[c] >= 0 { // snow lies on the flat ground too, wherever it's open to the sky
			if id := get(from[c], g[from[c]]+1); names[id] == "snow_layer" {
				set(c, h+1, id)
			}
		}
	}

	// Keep only what really changes.
	out.box = Box{1 << 30, 1 << 30, -1 << 30, -1 << 30, -65}
	out.low = 320
	sum := fnv.New64a()
	for _, k := range sortedSections(out.v) {
		sec := out.v.Sections[k]
		for i, id := range sec.B {
			if id == 0 {
				continue
			}
			x, y, z := k[0]<<4|int32(i&15), k[1]<<4|int32(i>>8), k[2]<<4|int32(i>>4&15)
			st := out.v.States[id]
			if o := u.States[u.At(x, y, z)]; id == dig && o.Name == "minecraft:air" || o.Name == st.Name && o.Props == st.Props {
				sec.B[i] = 0
				continue
			}
			out.n++
			out.low = min(out.low, y)
			out.box = out.box.join(Box{x, z, x, z, y})
			fmt.Fprint(sum, x, y, z, st.Name, st.Props)
		}
	}
	if out.n == 0 {
		out.v, out.box = newVolume(), Box{}
	}
	out.hash = sum.Sum64()
	return out, nil
}

// apply lays a patch over a volume, inside a box.
func (p *patch) apply(v *Volume, b Box) {
	overlay(p.v, v, b, nil)
}

// overlay copies every block of one volume over another, inside a box. digName empties the place.
func overlay(from, v *Volume, b Box, skip []Box) (top int32) {
	top = -65
	ids := make([]uint16, len(from.States))
	for k, sec := range from.Sections {
		if (k[0]<<4 > b.X2) || (k[0]<<4|15 < b.X1) || (k[2]<<4 > b.Z2) || (k[2]<<4|15 < b.Z1) {
			continue
		}
		for i, id := range sec.B {
			if id == 0 {
				continue
			}
			x, y, z := k[0]<<4|int32(i&15), k[1]<<4|int32(i>>8), k[2]<<4|int32(i>>4&15)
			if x < b.X1 || x > b.X2 || z < b.Z1 || z > b.Z2 || slices.ContainsFunc(skip, func(q Box) bool { return q.has(x, z) }) {
				continue
			}
			if from.States[id].Name == digName {
				if v.At(x, y, z) != 0 {
					v.Set(x, y, z, 0)
				}
			} else {
				if ids[id] == 0 {
					ids[id] = v.intern(from.States[id])
				}
				v.Set(x, y, z, ids[id])
				top = max(top, y)
			}
			if _, wet := sec.Water[uint16(i)]; wet {
				v.logWater(x, y, z)
			} else if t := v.Sections[[3]int32{x >> 4, y >> 4, z >> 4}]; t != nil && len(t.Water) > 0 {
				delete(t.Water, uint16(i))
			}
		}
	}
	return
}

func (b Box) has(x, z int32) bool { return x >= b.X1 && x <= b.X2 && z >= b.Z1 && z <= b.Z2 }
