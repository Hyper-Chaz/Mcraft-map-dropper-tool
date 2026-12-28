package main

import (
	"encoding/binary"
	"math"
	"sort"
	"strings"
)

// The 3D view gets a map in square tiles. A tile is a list of flat rectangles and a small box of light.
//
// Rectangles are 20 bytes each: position and size in sixteenths of a block, which way it faces, how speckled it is, its
// colour, whether it's see-through or glowing, how shaded each corner is, which pattern it has, and a second colour for
// that pattern. Neighbouring faces that look the same are joined into one. They're grouped by the way they face, so the
// viewer can leave out the ones that point away, with the see-through ones last.
//
// The box of light says, for every other block, how much sun, open sky and lamplight reaches it.
//
// Tiles far away use a simpler version in which each cube stands for 2, 4 or 8 blocks a side.

const (
	faceSize  = 20
	meshMagic = 0x3256444d // "MDV2"
	meshHead  = 64
	rim       = 16 // blocks of lawn drawn round a build
)

// skin is how a block state is drawn: a colour, pattern and second colour for each way it can face.
type skin struct {
	col, two    [6]uint32
	pat         [6]uint8
	rough, flag uint8
}

const (
	patPlain = iota
	patPlanks
	patBricks
	patBigBricks
	patBark
	patRings
	patLeaves
	patGlass
	patOre
	patTurf
	patCobble
	patWeave
	patPolished
	patTiles
	patBooks
	patHay
	patCut
	patWater
	patGrain
	patSmooth
	patGlazed
	patTrack
	patDoor
)

var woods = []string{"dark_oak", "pale_oak", "oak", "spruce", "birch", "jungle", "acacia", "mangrove", "cherry", "bamboo", "crimson", "warped", "poplar"}

var oreTints = map[string]uint32{"coal": 0x2a2a2c, "iron": 0xd8af93, "gold": 0xf6d84c, "diamond": 0x62e8e0, "emerald": 0x3fd672, "lapis": 0x2b55c8, "redstone": 0xe02a1e, "copper": 0xd0714a, "quartz": 0xeee6da}

// patterns picks what a block's sides and its top look like close up. The patterns are MapDrop's own.
func patterns(n string) (side, top uint8) {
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
	case n == "grass_block", n == "podzol", n == "mycelium", has("nylium"):
		return patTurf, patGrain
	case has("leaves"), has("azalea"), n == "vine", end("_wart_block"):
		return patLeaves, patLeaves
	case has("glass"), end("ice"), n == "slime", n == "honey_block":
		return patGlass, patGlass
	case n == "water", n == "flowing_water", n == "lava", n == "flowing_lava":
		return patWater, patWater
	case end("_ore"), n == "ancient_debris":
		return patOre, patOre
	case end("_log"), end("_stem") && !has("mushroom"), n == "bamboo_block", n == "stripped_bamboo_block":
		return patBark, patRings
	case end("_wood"), end("_hyphae"):
		return patBark, patBark
	case has("bookshelf"):
		return patBooks, patPlanks
	case end("_door") && !has("iron", "copper"):
		return patDoor, patPlanks
	case has("cut_copper"):
		return patCut, patCut
	case has("tile"):
		return patTiles, patTiles
	case n == "bricks", n == "brick_block", strings.HasPrefix(n, "brick_"), has("nether_brick", "resin_brick"):
		return patBricks, patBricks
	case has("brick"):
		return patBigBricks, patBigBricks
	case has("cobble", "mossy", "gravel", "prismarine", "calcite", "tuff") && !has("polished", "chiseled", "dark_prismarine"):
		return patCobble, patCobble
	case end("wool"), end("carpet"), end("_banner"), n == "bed", n == "target":
		return patWeave, patWeave
	case n == "hay_block", n == "dried_kelp_block":
		return patHay, patRings
	case n == "farmland", n == "dirt_path", n == "grass_path":
		return patGrain, patTrack
	case has("glazed"):
		return patGlazed, patGlazed
	case has("concrete") && !end("powder"), has("terracotta", "hardened_clay", "snow", "shulker", "honeycomb", "candle"):
		return patSmooth, patSmooth
	case has("polished", "chiseled", "smooth_", "quartz", "purpur", "copper", "iron_", "gold_", "diamond_", "emerald_", "lapis_", "netherite", "redstone_block", "dark_prismarine", "lodestone", "sea_lantern", "froglight", "amethyst"):
		return patPolished, patPolished
	case has("chest", "barrel", "crafting", "loom", "composter", "lectern", "planks", "mosaic", "fletching", "cartography", "smithing", "beehive", "bee_nest", "jukebox", "noteblock", "note_block", "ladder", "sign", "campfire"):
		return patPlanks, patPlanks
	}
	for _, w := range woods {
		if strings.HasPrefix(n, w+"_") && end("_stairs", "_slab", "_fence", "_fence_gate", "_trapdoor", "_button", "_pressure_plate", "_shelf") {
			return patPlanks, patPlanks
		}
	}
	return patGrain, patGrain
}

func skinOf(l look, plain bool) (k skin) {
	side, top := patterns(l.Name)
	two := l.Side
	switch {
	case side == patTurf:
		two = l.Top
	case side == patOre:
		for w, c := range oreTints {
			if strings.Contains(l.Name, w) {
				two = c
			}
		}
	}
	end := func(d uint8) bool { // the cut ends of a log, or the top and bottom of anything else
		if l.Axis != 'y' && (l.Side != l.Top || top == patRings) {
			return l.Axis == 'x' && d < 2 || l.Axis == 'z' && d > 3
		}
		return d == 2 || d == 3 && side != patTurf
	}
	for d := range uint8(6) {
		k.col[d], k.two[d], k.pat[d] = l.Side, two, side
		if end(d) {
			k.col[d], k.pat[d] = l.Top, top
		}
		if d == 3 && side == patTurf {
			k.pat[d] = patGrain
		}
		if plain && k.pat[d] != patWater {
			k.pat[d] = patPlain
		}
	}
	k.rough = l.Rough
	if l.Glow {
		k.flag |= 2
	}
	return
}

type mesher struct{ out [7][]byte }

// quad adds a rectangle. Everything is in sixteenths of a block, measured from the tile's corner.
func (q *mesher) quad(x, y, z, w, h int32, d uint8, k *skin, ao uint8, clear bool) {
	var b [faceSize]byte
	le := binary.LittleEndian
	le.PutUint16(b[0:], uint16(x))
	le.PutUint16(b[2:], uint16(y))
	le.PutUint16(b[4:], uint16(z))
	le.PutUint16(b[6:], uint16(w))
	le.PutUint16(b[8:], uint16(h))
	c, t := k.col[d], k.two[d]
	b[10], b[11] = d, k.rough
	b[12], b[13], b[14], b[15] = uint8(c>>16), uint8(c>>8), uint8(c), k.flag
	b[16], b[17] = ao, k.pat[d]
	le.PutUint16(b[18:], uint16(t>>19&31<<11|t>>10&63<<5|t>>3&31))
	g := d
	if clear {
		b[15] |= 1
		g = 6
	}
	q.out[g] = append(q.out[g], b[:]...)
}

type box16 [6]int32

// boxes gives the shape of a block that isn't a full cube, in sixteenths.
func boxes(l look, nb func(dx, dy, dz int32) look) []box16 {
	side := func(f int8, a, t int32) box16 { // a slab standing against side f
		switch f {
		case 0:
			return box16{a, 0, 0, 16 - a, 16, t}
		case 1:
			return box16{16 - t, 0, a, 16, 16, 16 - a}
		case 2:
			return box16{a, 0, 16 - t, 16 - a, 16, 16}
		}
		return box16{0, 0, a, t, 16, 16 - a}
	}
	opp := func(f int8) int8 { return (f + 2) % 4 }
	d4 := [4][2]int32{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}
	switch l.Shape {
	case shSlab:
		if l.Upper {
			return []box16{{0, 8, 0, 16, 16, 16}}
		}
		return []box16{{0, 0, 0, 16, 8, 16}}
	case shStairs:
		y0, y1 := int32(0), int32(8)
		if l.Upper {
			y0, y1 = 8, 0
		}
		b := []box16{{0, y0, 0, 16, y0 + 8, 16}}
		s := side(max(0, l.Face), 0, 8)
		s[1], s[4] = y1, y1+8
		return append(b, s)
	case shFence, shPane, shWall:
		a, c, t, h := int32(6), int32(10), int32(7), int32(16)
		if l.Shape == shPane {
			a, c = 7, 9
		} else if l.Shape == shWall {
			a, c, t, h = 4, 12, 5, 14
		}
		b := []box16{{a, 0, a, c, 16, c}}
		for d, q := range d4 {
			o := nb(q[0], 0, q[1])
			if !(o.Shape == l.Shape || o.Shape == shCube && !o.Leaves || o.Shape == shGate && l.Shape != shPane || l.Shape == shPane && o.Shape == shWall) {
				continue
			}
			e := box16{t, 0, 0, 16 - t, h, a}
			switch d {
			case 1:
				e = box16{c, 0, t, 16, h, 16 - t}
			case 2:
				e = box16{t, 0, c, 16 - t, h, 16}
			case 3:
				e = box16{0, 0, t, a, h, 16 - t}
			}
			if l.Shape == shFence {
				e[1], e[4] = 12, 15
				f := e
				f[1], f[4] = 6, 9
				b = append(b, f)
			}
			b = append(b, e)
		}
		return b
	case shGate:
		if l.Face%2 == 0 {
			return []box16{{0, 5, 7, 16, 15, 9}}
		}
		return []box16{{7, 5, 0, 9, 15, 16}}
	case shDoor:
		f := opp(max(0, l.Face))
		if l.Open {
			if l.Hinge {
				f = (max(0, l.Face) + 1) % 4
			} else {
				f = (max(0, l.Face) + 3) % 4
			}
		}
		return []box16{side(f, 0, 3)}
	case shTrapdoor:
		if l.Open {
			return []box16{side(opp(max(0, l.Face)), 0, 3)}
		}
		if l.Upper {
			return []box16{{0, 13, 0, 16, 16, 16}}
		}
		return []box16{{0, 0, 0, 16, 3, 16}}
	case shTorch:
		if l.Face >= 0 {
			q := d4[opp(l.Face)]
			return []box16{{7 + q[0]*5, 3, 7 + q[1]*5, 9 + q[0]*5, 13, 9 + q[1]*5}}
		}
		return []box16{{7, 0, 7, 9, 10, 9}}
	case shLantern:
		if l.Upper {
			return []box16{{5, 1, 5, 11, 9, 11}, {7, 9, 7, 9, 16, 9}}
		}
		return []box16{{5, 0, 5, 11, 9, 11}}
	case shPlant:
		return []box16{{1, 0, 7, 15, 14, 9}, {7, 0, 1, 9, 14, 15}}
	case shCarpet:
		return []box16{{0, 0, 0, 16, 1 + int32(l.Layers)*2, 16}}
	case shLiquid:
		if nb(0, 1, 0).Shape == shLiquid {
			return []box16{{0, 0, 0, 16, 16, 16}}
		}
		return []box16{{0, 0, 0, 16, 14, 16}}
	case shPost:
		switch l.Axis {
		case 'x':
			return []box16{{0, 7, 7, 16, 9, 9}}
		case 'z':
			return []box16{{7, 7, 0, 9, 9, 16}}
		}
		if strings.HasSuffix(l.Name, "chain") {
			return []box16{{7, 0, 7, 9, 16, 9}}
		}
		if l.Name == "flower_pot" || l.Name == "bell" || strings.Contains(l.Name, "head") {
			return []box16{{4, 0, 4, 12, 9, 12}}
		}
		return []box16{{6, 0, 6, 10, 15, 10}}
	case shChest:
		return []box16{{1, 0, 1, 15, 14, 15}}
	case shBed, shLow:
		return []box16{{0, 0, 0, 16, 9, 16}}
	case shSign:
		if l.Face >= 0 {
			return []box16{side(opp(l.Face), 1, 2)}
		}
		return []box16{{7, 0, 7, 9, 8, 9}, {1, 8, 7, 15, 16, 9}}
	case shLadder:
		return []box16{side(opp(max(0, l.Face)), 0, 2)}
	case shButton:
		if l.Face >= 0 {
			b := side(opp(l.Face), 5, 2)
			b[1], b[4] = 6, 10
			return []box16{b}
		}
		return []box16{{5, 0, 6, 11, 2, 10}}
	case shRail:
		return []box16{{0, 0, 0, 16, 1, 16}}
	}
	return nil
}

var dir6 = [6][3]int32{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}}

// cells is a piece of a model as one flat array, with a margin round it, which is far quicker to look things up in.
type cells struct {
	id      []uint16
	w, h, d int32 // with the margin
	pad     int32 // at the sides. Above and below there's one layer
	y0      int32 // the height of the layer above the bottom margin
}

func (c *cells) at(x, y, z int32) int32 {
	return ((y-c.y0+1)*c.d+z+c.pad)*c.w + x + c.pad
}

// lay copies the blocks from x1,z1 on, w by d of them and a margin, up to height top.
func (v Win) lay(x1, z1, w, d, pad, top int32) *cells {
	lo, hi := int32(1<<30), int32(-1)
	for k := range v.V.Sections {
		lo, hi = min(lo, k[1]<<4), max(hi, k[1]<<4+15)
	}
	lo, hi = max(0, min(lo, top)), min(hi, top)
	if hi < lo {
		hi = lo
	}
	c := &cells{w: w + 2*pad, d: d + 2*pad, h: hi - lo + 3, pad: pad, y0: lo}
	c.id = make([]uint16, c.w*c.h*c.d)
	for k, s := range v.V.Sections {
		ox, oy, oz := k[0]<<4+v.X-x1, k[1]<<4, k[2]<<4+v.Z-z1
		a, b := max(0, -pad-ox), min(15, w+pad-1-ox)
		if a > b {
			continue
		}
		for y := max(0, lo-oy); y <= min(15, hi-oy); y++ {
			for z := max(0, -pad-oz); z <= min(15, d+pad-1-oz); z++ {
				copy(c.id[c.at(ox+a, oy+y, oz+z):], s.B[y<<8+z<<4+a:y<<8+z<<4+b+1])
			}
		}
	}
	return c
}

// tile draws the blocks between two corners at a level of detail: 0 is every block, then 1, 2 and 3 are coarser.
// Blocks above height cut are left out.
func (m *Model) tile(x1, z1, x2, z2 int32, lod int, grass bool, cut int32) ([]byte, error) {
	x2, z2 = min(x2, m.W-1), min(z2, m.D-1)
	if grass { // some of the lawn round the edge too, for shadows to fall on
		x1, z1 = x1-b32(x1 <= 0)*rim, z1-b32(z1 <= 0)*rim
		x2, z2 = x2+b32(x2 == m.W-1)*rim, z2+b32(z2 == m.D-1)*rim
	}
	ox, oz := x1, z1
	f := int32(1) << lod
	const reach = 24 // how far shadows are followed, in blocks
	pad := max(2, reach/f)
	w, err := m.win(x1-pad*f, z1-pad*f, x2+pad*f, z2+pad*f)
	if err != nil {
		return nil, err
	}
	lk := make([]look, len(w.V.States), len(w.V.States)+1)
	for i, s := range w.V.States {
		lk[i] = lookOf(s)
	}
	top := m.H - 1
	if cut > 0 {
		top = min(top, cut-1)
	}
	q := &mesher{}
	W, D := x2-x1+1, z2-z1+1
	lawn := grass && m.Ground <= top
	if lod > 0 {
		if lawn {
			m.lawn(q, w, x1, z1, x2, z2)
		}
		if cut > 0 {
			w = w.below(cut)
		}
		c := coarsen(w, lk, x1-pad*f, z1-pad*f, x2+pad*f, z2+pad*f, f)
		for i := range lk {
			lk[i].Shape, lk[i].Clear, lk[i].Axis = shCube, false, 'y'
			lk[i].Rough /= uint8(f)
		}
		w, x1, z1, top = Win{c, x1/f - pad, z1/f - pad}, x1/f, z1/f, top/f
		W, D = (W+f-1)/f, (D+f-1)/f
	}
	lk[0] = look{Shape: shNone, Clear: true, Face: -1}
	g := w.lay(x1, z1, W, D, pad, top)
	if lawn && lod == 0 { // the world's own grass, wherever the model leaves the ground alone
		id := uint16(len(lk))
		lk = append(lk, lookOf(State{Name: "minecraft:grass_block"}))
		if m.Ground >= g.y0 && m.Ground < g.y0+g.h-2 {
			for i, n := g.at(-pad, m.Ground, -pad), int32(0); n < int32(g.w*g.d); i, n = i+1, n+1 {
				if g.id[i] == 0 && !(m.digs && m.overSome(w, x1-pad+n%int32(g.w), z1-pad+n/int32(g.w))) {
					g.id[i] = id
				}
			}
		} else {
			m.lawn(q, w, x1, z1, x1+W-1, z1+D-1)
		}
	}
	g.mesh(q, lk, W, D, f, top > 90)
	lw, ld, lh, light := g.light(lk, W, D)
	size := meshHead + len(light)
	for _, o := range q.out {
		size += len(o)
	}
	out := make([]byte, meshHead, size)
	put := func(i int, v int) { binary.LittleEndian.PutUint32(out[i*4:], uint32(v)) }
	put(0, meshMagic)
	for i, o := range q.out {
		put(1+i, len(o)/faceSize)
		out = append(out, o...)
	}
	put(8, int(lw))
	put(9, int(ld))
	put(10, int(lh))
	put(11, int(g.y0))
	put(12, int(f))
	put(13, int(ox))
	put(14, int(oz))
	return append(out, light...), nil
}

// faces says how many rectangles a drawn tile has.
func faces(b []byte) (n int) {
	for i := 1; i < 8; i++ {
		n += int(binary.LittleEndian.Uint32(b[i*4:]))
	}
	return
}

// below leaves out everything from a height up.
func (w Win) below(cut int32) Win {
	v := newVolume()
	v.States = w.V.States
	for k, s := range w.V.Sections {
		switch y := k[1] << 4; {
		case y+16 <= cut:
			v.Sections[k] = s
		case y < cut:
			c := &Section{}
			copy(c.B[:(cut-y)<<8], s.B[:(cut-y)<<8])
			v.Sections[k] = c
		}
	}
	return Win{v, w.X, w.Z}
}

// mesh draws a whole model at full detail, for pictures.
func (m *Model) mesh(grass bool) []byte {
	b, _ := m.tile(0, 0, m.W-1, m.D-1, 0, grass, 0)
	return b
}

// coarsen makes a model of a model, f blocks to a cube. A cube is there if enough of it is filled, and takes the colour
// of the highest block in it, as that's what's seen from above.
func coarsen(w Win, lk []look, x1, z1, x2, z2, f int32) *Volume {
	c := newVolume()
	type cell struct {
		n, y int32
		id   uint16
	}
	cells := map[[3]int32]*[4096]cell{}
	weight := make([]int32, len(lk))
	for i, l := range lk {
		switch l.Shape {
		case shCube, shLiquid:
			weight[i] = 4
		case shStairs, shSlab, shChest, shLow, shBed:
			weight[i] = 3
		case shWall, shPane, shDoor, shFence, shTrapdoor:
			weight[i] = 2
		}
		if i == 0 {
			weight[i] = 0
		}
	}
	for k, s := range w.V.Sections {
		for i, id := range s.B {
			if weight[id] == 0 {
				continue
			}
			x, y, z := k[0]<<4|int32(i&15), k[1]<<4|int32(i>>8), k[2]<<4|int32(i>>4&15)
			x, z = x+w.X-x1, z+w.Z-z1
			if x < 0 || z < 0 || x > x2-x1 || z > z2-z1 {
				continue
			}
			a, b, d := x/f, y/f, z/f
			sk := [3]int32{a >> 4, b >> 4, d >> 4}
			g := cells[sk]
			if g == nil {
				g = new([4096]cell)
				cells[sk] = g
			}
			q := &g[(b&15)<<8|(d&15)<<4|(a&15)]
			q.n += weight[id]
			leafy := lk[id].Leaves && !lk[q.id].Leaves // a treetop is green, even where the trunk reaches into it
			if q.id == 0 || y > q.y || y == q.y && (leafy || id < q.id && lk[id].Leaves == lk[q.id].Leaves) {
				q.y, q.id = y, id
			}
		}
	}
	need := max(1, f*f*f*4*22/100)
	for k, g := range cells {
		s := &Section{}
		for i := range g {
			if g[i].n >= need {
				s.B[i] = g[i].id
			}
		}
		c.Sections[k] = s
	}
	return c
}

// mesh lists the visible faces. In tall maps, faces far below the surface are left out, so cave systems don't swamp the phone.
func (g *cells) mesh(q *mesher, lk []look, W, D, f int32, tall bool) {
	n := len(lk)
	cube, solid, dark, shaped, glass := make([]bool, n), make([]bool, n), make([]bool, n), make([]bool, n), make([]bool, n)
	kind, same := make([]uint16, n), map[string]uint16{} // blocks that look alike share a kind, and are joined
	names, name := map[string]uint16{}, make([]uint16, n)
	skins := make([]skin, n)
	for i := range lk {
		l := &lk[i]
		cube[i] = i > 0 && l.Shape == shCube
		solid[i] = cube[i] && !l.Clear
		dark[i] = cube[i] && (!l.Clear || l.Leaves) // casts shade into corners
		shaped[i] = i > 0 && l.Shape != shCube && l.Shape != shNone
		glass[i] = l.Clear && !l.Leaves && l.Shape == shCube
		skins[i] = skinOf(*l, f > 1)
		k := string(append(binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, l.Top), l.Side), skins[i].pat[0], skins[i].pat[2], skins[i].flag, l.Rough, l.Axis, uint8(b2i(glass[i]))))
		if _, ok := same[k]; !ok {
			same[k] = uint16(i)
		}
		kind[i] = same[k]
		if _, ok := names[l.Name]; !ok {
			names[l.Name] = uint16(i)
		}
		name[i] = names[l.Name]
	}
	H := g.h - 2
	var floor []int32
	if tall {
		floor = g.floors(lk, W, D)
	}
	id := g.id
	step := [6]int32{1, -1, g.w * g.d, -g.w * g.d, g.w, -g.w}
	// Which faces show? One pass in memory order, noting which slices have any.
	vis := make([]uint8, len(id))
	busy := [3][]uint8{make([]uint8, W), make([]uint8, H), make([]uint8, D)}
	var odd []int32 // blocks that aren't cubes
	for y := range H {
		for z := range D {
			i := g.at(0, y+g.y0, z)
			for x := range W {
				b := id[i+x]
				if b == 0 || floor != nil && y+g.y0 < floor[z*W+x] {
					continue
				}
				if !cube[b] {
					if shaped[b] {
						odd = append(odd, x, y+g.y0, z)
					}
					continue
				}
				v := uint8(0)
				for d := range 6 {
					o := id[i+x+step[d]]
					if solid[o] || cube[o] && name[o] == name[b] || d == 3 && y+g.y0 == 0 {
						continue
					}
					v |= 1 << d
				}
				if v != 0 {
					vis[i+x] = v
					busy[0][x] |= v
					busy[1][y] |= v
					busy[2][z] |= v
				}
			}
		}
	}
	mask := make([]uint32, max(W*D, W*H, D*H))
	for d := range uint8(6) {
		axis := d / 2
		U, V, N := W, H, D // across, up and away, for each way of facing
		su, sv, sn := int32(1), g.w*g.d, g.w
		switch axis {
		case 0:
			U, N, su, sn = D, W, g.w, 1
		case 1:
			V, N, sv, sn = D, H, g.w, g.w*g.d
		}
		bit := uint8(1) << d
		s0 := g.at(0, g.y0, 0)
		for a := range N {
			if busy[axis][a]&bit == 0 {
				continue
			}
			for j := range V {
				i := s0 + a*sn + j*sv
				for u := range U {
					c := i + u*su
					if vis[c]&bit == 0 {
						mask[j*U+u] = 0
						continue
					}
					o := c + step[d]
					l, r, t, b := b2i(dark[id[o-su]]), b2i(dark[id[o+su]]), b2i(dark[id[o+sv]]), b2i(dark[id[o-sv]])
					ao := uint32(0xff)
					if e := [4]int{b2i(dark[id[o-su-sv]]), b2i(dark[id[o+su-sv]]), b2i(dark[id[o+su+sv]]), b2i(dark[id[o-su+sv]])}; l+r+t+b+e[0]+e[1]+e[2]+e[3] > 0 {
						ao = corner(l, b, e[0]) | corner(r, b, e[1])<<2 | corner(r, t, e[2])<<4 | corner(l, t, e[3])<<6
					}
					mask[j*U+u] = uint32(kind[id[c]])<<8 | ao
				}
			}
			up := int32(0)
			if d%2 == 0 {
				up = 1
			}
			for j := range V {
				row := mask[j*U : (j+1)*U]
				for u := int32(0); u < U; u++ {
					k := row[u]
					if k>>8 == 0 {
						continue
					}
					ao := uint8(k)
					w, h := int32(1), int32(1)
					if ao&3 == ao>>2&3 && ao>>6 == ao>>4&3 { // the same at both ends, so it can stretch
						for u+w < U && row[u+w] == k {
							w++
						}
					}
					if ao&3 == ao>>6 && ao>>2&3 == ao>>4&3 {
					grow:
						for j+h < V {
							next := mask[(j+h)*U+u : (j+h)*U+u+w]
							for _, e := range next {
								if e != k {
									break grow
								}
							}
							h++
						}
					}
					for e := range h {
						clear(mask[(j+e)*U+u : (j+e)*U+u+w])
					}
					var x, y, z int32
					switch axis {
					case 0:
						x, y, z = a+up, j, u
					case 1:
						x, y, z = u, a+up, j
					default:
						x, y, z = u, j, a+up
					}
					b := k >> 8
					q.quad(x*16*f, (y+g.y0)*16*f, z*16*f, w*16*f, h*16*f, d, &skins[b], ao, glass[b])
				}
			}
		}
	}
	for i := 0; i < len(odd); i += 3 {
		x, y, z := odd[i], odd[i+1], odd[i+2]
		c := g.at(x, y, z)
		b := id[c]
		l := &lk[b]
		liquid := l.Shape == shLiquid
		clear := liquid && !strings.Contains(l.Name, "lava") || strings.Contains(l.Name, "glass")
		for _, e := range boxes(*l, func(dx, dy, dz int32) look { return lk[id[c+dx+dy*g.w*g.d+dz*g.w]] }) {
			for d := range uint8(6) {
				edge := d == 0 && e[3] == 16 || d == 1 && e[0] == 0 || d == 2 && e[4] == 16 || d == 3 && e[1] == 0 || d == 4 && e[5] == 16 || d == 5 && e[2] == 0
				if edge {
					if o := id[c+step[d]]; solid[o] || liquid && lk[o].Shape == shLiquid || d == 3 && y == 0 {
						continue
					}
				}
				var px, py, pz, w, h int32
				switch d {
				case 0, 1:
					px, py, pz, w, h = e[3], e[1], e[2], e[5]-e[2], e[4]-e[1]
					if d == 1 {
						px = e[0]
					}
				case 2, 3:
					px, py, pz, w, h = e[0], e[4], e[2], e[3]-e[0], e[5]-e[2]
					if d == 3 {
						py = e[1]
					}
				default:
					px, py, pz, w, h = e[0], e[1], e[5], e[3]-e[0], e[4]-e[1]
					if d == 5 {
						pz = e[2]
					}
				}
				q.quad(x*16+px, y*16+py, z*16+pz, w, h, d, &skins[b], 0xff, clear)
			}
		}
	}
}

func b32(b bool) int32 { return int32(b2i(b)) }

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// corner is how open a corner of a face is, from 0 to 3, going by the two blocks beside it and the one across.
func corner(a, b, c int) uint32 {
	if a+b == 2 {
		return 0
	}
	return uint32(3 - a - b - c)
}

// floors gives the depth below which nothing is drawn in each column.
func (g *cells) floors(lk []look, W, D int32) []int32 {
	ground := make([]bool, len(lk))
	for i, l := range lk {
		ground[i] = i > 0 && groundBlock(l)
	}
	tops := make([]int32, (W+4)*(D+4))
	for z := range D + 4 {
		for x := range W + 4 {
			t := int32(-1)
			i := g.at(x-2, g.y0+g.h-3, z-2)
			for y := g.y0 + g.h - 3; y >= g.y0; y, i = y-1, i-g.w*g.d {
				if ground[g.id[i]] {
					t = y
					break
				}
			}
			tops[z*(W+4)+x] = t
		}
	}
	out := make([]int32, W*D)
	for z := range D {
		for x := range W {
			f := int32(1 << 20)
			for a := range int32(5) {
				for c := range int32(5) {
					if t := tops[(z+a)*(W+4)+x+c]; t >= 0 {
						f = min(f, t)
					}
				}
			}
			out[z*W+x] = f - 12
		}
	}
	return out
}

// The sun, as steps across and up for each step along the ground.
const sunX, sunZ, sunY = .70, .71, 1.35

// light works out how much sun, open sky and lamplight reaches each 2-block cube, with one cube of margin all round.
// Three bytes each, X first, then Z, then upwards.
func (g *cells) light(lk []look, W, D int32) (lw, ld, lh int32, out []byte) {
	lw, ld, lh = (W+1)/2+2, (D+1)/2+2, (g.h-1)/2+2
	out = make([]byte, lw*ld*lh*3)
	shade, glow := make([]bool, len(lk)), make([]bool, len(lk))
	for i, l := range lk {
		shade[i] = i > 0 && (l.Shape == shCube && (!l.Clear || l.Leaves) || l.Shape == shSlab || l.Shape == shStairs)
		glow[i] = l.Glow
	}
	// The highest thing in each column that stops light.
	tops := make([]float32, g.w*g.d)
	for i := range tops {
		tops[i] = -1
		for y, c := g.h-2, (g.h-2)*g.w*g.d+int32(i); y > 0; y, c = y-1, c-g.w*g.d {
			if shade[g.id[c]] {
				tops[i] = float32(y) // measured as the top face, from the first layer
				break
			}
		}
	}
	at := func(x, z int32) float32 {
		return tops[max(0, min(g.d-1, z+g.pad))*g.w+max(0, min(g.w-1, x+g.pad))]
	}
	var near [16]float32
	reach := int(g.pad)
	ray := make([]float32, reach)
	for k := range ld {
		for i := range lw {
			x, z := 2*i-2, 2*k-2 // the first of the blocks this cube covers
			for n := range near {
				near[n] = at(x-1+int32(n&3), z-1+int32(n>>2))
			}
			sort.Slice(near[:], func(a, b int) bool { return near[a] < near[b] })
			// How high must something be to be in the sun? Follow the ray along the ground once for the whole column.
			high := float32(-1)
			for n := range ray {
				s := float64(n + 1)
				ray[n] = at(int32(math.Floor(float64(x)+1+sunX*s)), int32(math.Floor(float64(z)+1+sunZ*s))) - float32(s*sunY)
				high = max(high, ray[n]+2+float32(n)*.3)
			}
			open := 0
			for j := range lh {
				y := float32(2*j - 1) // the middle of the cube, from the first layer
				for open < 16 && near[open] <= y+.5 {
					open++
				}
				o := ((j*ld+k)*lw + i) * 3
				sun := float32(1)
				if y < high { // softer the farther away the thing is that throws the shadow, and gone at the edge of what's looked at
					for n, r := range ray {
						s := (y - r + 1) / (2 + float32(n)*.3)
						sun = min(sun, max(s, float32(n)*1.6/float32(reach)-.6))
					}
				}
				out[o] = uint8(255 * max(0, sun))
				out[o+1] = uint8(open * 255 / 16)
			}
		}
	}
	for y := int32(1); y < g.h-1; y++ {
		for z := int32(0); z < g.d; z++ {
			for x := int32(0); x < g.w; x++ {
				c := (y*g.d+z)*g.w + x
				if !glow[g.id[c]] {
					continue
				}
				if glow[g.id[c-g.w*g.d]] && glow[g.id[c+g.w*g.d]] { // inside a lake of lava
					continue
				}
				// this lamp's cube, and those near it
				cx, cy, cz := (float32(x-g.pad)+.5)/2+.5, (float32(y-1)+.5)/2+.5, (float32(z-g.pad)+.5)/2+.5
				for j := max(0, int32(cy)-3); j <= min(lh-1, int32(cy)+3); j++ {
					for k := max(0, int32(cz)-3); k <= min(ld-1, int32(cz)+3); k++ {
						for i := max(0, int32(cx)-3); i <= min(lw-1, int32(cx)+3); i++ {
							a, b, e := float32(i)-cx, float32(j)-cy, float32(k)-cz
							v := 1 - (a*a+b*b+e*e)/12
							if v <= 0 {
								continue
							}
							o := ((j*ld+k)*lw+i)*3 + 2
							out[o] = max(out[o], uint8(255*v*v))
						}
					}
				}
			}
		}
	}
	return
}

// overSome says whether a column has any of the model's blocks below its ground, so what's empty there is dug out.
func (m *Model) overSome(w Win, x, z int32) bool {
	for y := m.Ground - 1; y >= 0; y-- {
		if w.At(x, y, z) != 0 {
			return true
		}
	}
	return false
}

// lawn draws the world's own grass as flat ground, for simplified tiles.
func (m *Model) lawn(q *mesher, w Win, x1, z1, x2, z2 int32) {
	k := skinOf(lookOf(State{Name: "minecraft:grass_block"}), true)
	y := (m.Ground + 1) * 16
	type run struct{ x, n, z, d int32 }
	var open []run
	flush := func(r run) { q.quad(r.x*16, y, r.z*16, r.n*16, r.d*16, 2, &k, 0xff, false) }
	for z := z1; z <= z2; z++ {
		var row []run
		for x := x1; x <= x2; {
			if w.At(x, m.Ground, z) != 0 || m.digs && m.overSome(w, x, z) {
				x++
				continue
			}
			n := int32(1)
			for x+n <= x2 && w.At(x+n, m.Ground, z) == 0 && !(m.digs && m.overSome(w, x+n, z)) {
				n++
			}
			row = append(row, run{x - x1, n, z - z1, 1})
			x += n
		}
		for i := range row {
			for j := range open {
				if open[j].x == row[i].x && open[j].n == row[i].n {
					row[i].z, row[i].d = open[j].z, open[j].d+1
					open[j].n = 0
				}
			}
		}
		for _, r := range open {
			if r.n > 0 {
				flush(r)
			}
		}
		open = row
	}
	for _, r := range open {
		flush(r)
	}
}
