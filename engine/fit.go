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
	fitMax   = 1024         // builds bigger than this keep a straight edge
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
func ripple(x, z int32) float64 { return swell(x, z, 5) }

// swell is the same with a size: p is how many blocks there are from one bump to the next.
func swell(x, z int32, p float64) float64 {
	at := func(a, b int32) float64 {
		h := uint32(a)*0x9E3779B1 ^ uint32(b)*0x85EBCA77
		h ^= h >> 15
		h *= 0x2C1B3C6D
		h ^= h >> 13
		return float64(h&0xffff)/32767.5 - 1
	}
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
	if alone { // and its own land ends at that height
		o, err := s.outline(it)
		if err != nil {
			return nil, err
		}
		alone = o.level(it.Base)
	}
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

// fitIn works a patch out, a piece at a time if the build is big.
func (s *studio) fitIn(w *World, it *Item, room Box, y0 int32) (*patch, error) {
	l, err := s.lieOf(it, room, y0)
	if err != nil {
		return nil, err
	}
	out := &patch{v: newVolume()}
	cores := l.pieces(!it.pieced(), !w.Flat)
	for _, core := range cores {
		v := out.v
		if len(cores) > 1 {
			v = newVolume()
		}
		if err := s.fitPart(w, it, l, core, y0, v); err != nil {
			return nil, err
		}
		if len(cores) > 1 {
			ids := make([]uint16, len(v.States))
			eachBlock(v, func(x, y, z int32, id uint16, _ bool) {
				if ids[id] == 0 {
					ids[id] = out.v.intern(v.States[id])
				}
				out.v.Set(x, y, z, ids[id])
			})
		}
	}
	out.box = Box{1 << 30, 1 << 30, -1 << 30, -1 << 30, -65}
	out.low = 320
	sum := fnv.New64a()
	for _, k := range sortedSections(out.v) {
		for i, id := range out.v.Sections[k].B {
			if id == 0 {
				continue
			}
			x, y, z := k[0]<<4|int32(i&15), k[1]<<4|int32(i>>8), k[2]<<4|int32(i>>4&15)
			st := out.v.States[id]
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

// fitPart works out one piece, and puts only what really changes in into.
func (s *studio) fitPart(w *World, it *Item, l *lie, core Box, y0 int32, into *Volume) error {
	room := Box{max(l.room.X1, core.X1-fitReach), max(l.room.Z1, core.Z1-fitReach), min(l.room.X2, core.X2+fitReach), min(l.room.Z2, core.Z2+fitReach), l.room.Top}
	u, _, err := s.composeTo(w, room, it.ID)
	if err != nil {
		return err
	}
	// Terrain has rocks and the like in blocks that people build with too. They count as land.
	terrain := func() (*Volume, error) {
		t := *w
		t.ID, t.sv, t.Items = "", nil, nil
		for _, o := range w.Items {
			if o.Terrain && o.box().hits(room) {
				t.Items = append(t.Items, o)
			}
		}
		if len(t.Items) == 0 {
			return nil, nil
		}
		v, _, err := s.composeTo(&t, room, 0)
		return v, err
	}
	pl, err := lookOver(u, room, terrain)
	if err != nil {
		return err
	}
	if pl == nil {
		return nil
	}
	low, top, W, D, A := pl.low, pl.top, pl.W, pl.D, pl.A
	cell, kinds, names, kind := pl.cell, pl.kinds, pl.names, pl.kind
	g, wl, made, foot, seeds, owner, tree := pl.g, pl.wl, pl.made, pl.foot, pl.seeds, pl.owner, pl.tree

	at := func(c int32) int32 { return (c/W+room.Z1-l.room.Z1)*l.W + c%W + room.X1 - l.room.X1 } // a cell's place in the whole
	own, solid, dist := l.own, make([]bool, A), make([]float32, A)
	for c := int32(0); c < A; c++ {
		n := at(c)
		solid[c], dist[c] = !l.outside[n], l.dist[n]
	}
	away := func(c int32) float64 { return max(0, float64(dist[c])-fitApron) } // 0 where the ground is kept flat

	// Which columns set an example for the ground, and which one each column follows.
	rock := pl.rocky*100 > 35*(pl.rocky+pl.soily)
	from := make([]int32, A)
	todo := make([]int32, 0, A)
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

	// The gardens and yards of other builds are theirs. A slope stops at their edge, unless this one stands inside them.
	theirs := make([]bool, A)
	for _, o := range w.layered() {
		if o.ID == it.ID {
			break
		}
		b := o.box()
		if o.Terrain || o.Loose || !b.hits(room) || it.box().within(b) {
			continue
		}
		ol, err := s.outline(o)
		if err != nil {
			return err
		}
		for z := max(b.Z1, room.Z1); z <= min(b.Z2, room.Z2); z++ {
			for x := max(b.X1, room.X1); x <= min(b.X2, room.X2); x++ {
				if ol.own[(z-b.Z1)*ol.W+x-b.X1] {
					theirs[(z-room.Z1)*W+x-room.X1] = true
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
	soft := make([]bool, A) // on a slope that runs from the build's own land
	slope := func(c, end int32, d float64) (int32, bool) {
		land := max(g[c], wl[c])
		diff := float64(land - end)
		wide := min(fitReach, math.Abs(diff)*1.7+2)
		if diff == 0 || d >= wide {
			return 0, false
		}
		x, z := room.X1+c%W, room.Z1+c/W
		roll := 0.0
		if l.rim != nil { // a map has long, straight sides, so its slopes run in and out like real ones
			wide = max(min(wide, 3), min(fitReach, max(math.Abs(diff)*1.2, min(26, wide)*(1.02+.42*swell(x, z, 23)))))
			if d >= wide {
				return 0, false
			}
			roll = swell(x+977, z-431, 13) * min(2, math.Abs(diff)*.1)
		}
		t := d / wide
		v := diff*smooth(0, 1, t) + (ripple(x, z)*2*min(1, math.Abs(diff)/3)+roll*4)*t*(1-t)
		y := end + round32(v)
		return max(min(end, land), min(max(end, land), y)), true
	}
	for c := int32(0); c < A; c++ {
		to[c] = g[c]
		if g[c] == noGround || (made[c] || theirs[c]) && !solid[c] {
			left[c] = true
			continue
		}
		wet, d := wl[c] > g[c], away(c)
		if end, yes := l.follow(at(c), level, floor); yes {
			y, near := slope(c, end, max(0, float64(dist[c])-1))
			if !near || wet && y <= wl[c] {
				continue
			}
			to[c], soft[c] = y, true
			continue
		}
		if d == 0 {
			if to[c] = level; !solid[c] && wet && wl[c] >= level {
				to[c], left[c] = g[c], true
			}
			continue
		}
		y, near := slope(c, level, d)
		if !near || wet && y <= wl[c] { // a slope runs down into water, and never drains it
			continue
		}
		to[c] = y
	}
	if slices.Contains(soft, true) {
		soften(to, soft, W, D, func(c int32) (int32, bool) { return l.end(at(c), level, floor), solid[c] }, func(c int32) bool { return left[c] && !solid[c] })
		for c := int32(0); c < A; c++ { // and the build's own water stays in
			if !soft[c] {
				continue
			}
			for dz := int32(-1); dz <= 1; dz++ {
				for dx := int32(-1); dx <= 1; dx++ {
					if x, z := c%W+dx, c/W+dz; x >= 0 && z >= 0 && x < W && z < D && solid[z*W+x] {
						if b := l.brink[at(z*W+x)]; b != noGround && b <= level+rimHigh {
							to[c] = max(to[c], b)
						}
					}
				}
			}
			if wl[c] > g[c] && to[c] <= wl[c] {
				to[c], soft[c] = g[c], false
			}
		}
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
	dig := into.intern(State{Name: digName, Pass: passSkip})
	set := func(c, y int32, id uint16) { // id is one of u's, or 0 for empty
		if y < -64 || y > 319 || !core.has(room.X1+c%W, room.Z1+c/W) {
			return
		}
		n := dig
		if id != 0 {
			if ids[id] == 0 {
				ids[id] = into.intern(u.States[id])
			}
			n = ids[id]
		}
		into.Set(room.X1+c%W, y, room.Z1+c/W, n)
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
		h, was, flat := to[c], g[c], away(c) == 0 && !soft[c]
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
		if flat && !own[at(c)] && from[c] >= 0 { // snow lies on the flat ground too, wherever it's open to the sky
			if id := get(from[c], g[from[c]]+1); names[id] == "snow_layer" {
				set(c, h+1, id)
			}
		}
	}

	// Keep only what really changes.
	for k, sec := range into.Sections {
		for i, id := range sec.B {
			if id == 0 {
				continue
			}
			x, y, z := k[0]<<4|int32(i&15), k[1]<<4|int32(i>>8), k[2]<<4|int32(i>>4&15)
			st := into.States[id]
			if o := u.States[u.At(x, y, z)]; id == dig && o.Name == "minecraft:air" || o.Name == st.Name && o.Props == st.Props {
				sec.B[i] = 0
			}
		}
	}
	return nil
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
