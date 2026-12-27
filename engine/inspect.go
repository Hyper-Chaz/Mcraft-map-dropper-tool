package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sort"
	"strings"
)

// Looking closely at a model: which block is under a finger, what one layer looks like, and what it's all made of.

// composite shows everything on a map as one big model, put together a piece at a time.
func (s *studio) composite(w *World) (*Model, Box, error) {
	if len(w.Items) == 0 {
		return nil, Box{}, errors.New("The map is empty.")
	}
	b := w.Items[0].box()
	top := w.Ground
	for _, it := range w.Items {
		b = b.join(it.box())
		if it.fits() {
			if p, err := s.patch(w, it); err == nil && p.n > 0 {
				b, top = b.join(p.box), max(top, p.box.Top)
			}
		}
		top = max(top, min(319, s.level(w, it)-it.Base+it.H-1))
	}
	b.X1, b.Z1, b.X2, b.Z2, b.Top = b.X1-6, b.Z1-6, b.X2+6, b.Z2+6, top
	if b.X2-b.X1 > 4096 || b.Z2-b.Z1 > 4096 {
		return nil, b, errors.New("The builds are too spread out to show together. Look at them one at a time instead.")
	}
	m := &Model{Name: w.Name, W: b.X2 - b.X1 + 1, D: b.Z2 - b.Z1 + 1, H: top + 65, Ground: w.Ground + 64}
	m.src = func(x1, z1, x2, z2 int32) (Win, error) {
		v, _, err := s.compose(w, Box{b.X1 + x1, b.Z1 + z1, b.X1 + x2, b.Z1 + z2, top})
		if err != nil {
			return Win{}, err
		}
		return Win{v.moved([3]int32{b.X1 + x1, -64, b.Z1 + z1}, [3]int32{b.X1 + x2, top, b.Z1 + z2}, 0), x1, z1}, nil
	}
	m.ext = func(x1, z1, x2, z2 int32) (out []Extra) {
		c := Box{b.X1 + x1, b.Z1 + z1, b.X1 + x2, b.Z1 + z2, top}
		v, _, err := s.compose(w, c)
		if err != nil {
			return nil
		}
		for _, j := range s.details(w, c, v) {
			e := j.Extra
			e.X, e.Y, e.Z = e.X-b.X1, e.Y+64, e.Z-b.Z1
			out = append(out, e)
		}
		return
	}
	return m, b, nil
}

// copyWorld takes a copy that later edits can't disturb.
func (w *World) copyWorld() *World {
	c := *w
	c.Items = make([]*Item, len(w.Items))
	for i, it := range w.Items {
		x := *it
		c.Items[i] = &x
	}
	c.Queue = nil
	return &c
}

// friendlyName turns a block's id into words.
func friendlyName(id string) string {
	n := strings.TrimPrefix(id, "minecraft:")
	if a, ok := map[string]string{"wooden_door": "Oak door", "trapdoor": "Oak trapdoor", "fence_gate": "Oak fence gate", "wooden_button": "Oak button", "wooden_pressure_plate": "Oak pressure plate", "reeds": "Sugar cane", "waterlily": "Lily pad",
		"grass_path": "Dirt path", "brick_block": "Bricks", "nether_brick": "Nether bricks", "red_nether_brick": "Red nether bricks", "end_bricks": "End stone bricks", "hardened_clay": "Terracotta", "snow_layer": "Snow", "snow": "Snow block",
		"web": "Cobweb", "deadbush": "Dead bush", "lit_pumpkin": "Jack o'lantern", "mob_spawner": "Monster spawner", "golden_rail": "Powered rail", "noteblock": "Note block", "normal_stone_stairs": "Stone stairs", "stone_stairs": "Cobblestone stairs",
		"silver_glazed_terracotta": "Light gray glazed terracotta", "slime": "Slime block", "magma": "Magma block", "dirt_with_roots": "Rooted dirt", "standing_sign": "Oak sign", "wall_sign": "Oak wall sign", "standing_banner": "Banner", "wall_banner": "Wall banner",
		"flowing_water": "Flowing water", "stonecutter_block": "Stonecutter", "melon_block": "Melon", "quartz_ore": "Nether quartz ore", "beetroot": "Beetroots", "tnt": "TNT", "darkoak_standing_sign": "Dark oak sign", "darkoak_wall_sign": "Dark oak wall sign", "unpowered_repeater": "Repeater", "unpowered_comparator": "Comparator", "daylight_detector": "Daylight sensor", "lit_redstone_lamp": "Redstone lamp (lit)"}[n]; ok {
		return a
	}
	n = strings.ReplaceAll(n, "_", " ")
	if n == "" {
		return "Air"
	}
	return strings.ToUpper(n[:1]) + n[1:]
}

// Found is one block, described.
type Found struct {
	Name  string   `json:"name"`
	ID    string   `json:"id"`
	X     int32    `json:"x"`
	Y     int32    `json:"y"`
	Z     int32    `json:"z"`
	Facts []string `json:"facts"`
	Hit   bool     `json:"hit"`
}

func describe(s State, e *Extra) []string {
	p := propsOf(s.Props)
	l := lookOf(s)
	var f []string
	if l.Face >= 0 && l.Shape != shCube || p["minecraft:cardinal_direction"] != "" {
		d := [4]string{"north", "east", "south", "west"}
		if l.Face >= 0 {
			if l.Shape == shStairs {
				f = append(f, "climbs "+d[l.Face])
			} else {
				f = append(f, "faces "+d[l.Face])
			}
		}
	}
	if a := p["pillar_axis"]; a == "x" {
		f = append(f, "lies east to west")
	} else if a == "z" {
		f = append(f, "lies north to south")
	}
	switch {
	case l.Shape == shStairs && l.Upper:
		f = append(f, "upside down")
	case (l.Shape == shSlab || l.Shape == shTrapdoor || l.Shape == shDoor) && l.Upper:
		f = append(f, "top half")
	case l.Shape == shSlab || l.Shape == shDoor:
		f = append(f, "bottom half")
	case l.Shape == shLantern && l.Upper:
		f = append(f, "hanging")
	}
	if l.Open {
		f = append(f, "open")
	}
	if c := p["minecraft:corner"]; c != "" && c != "none" {
		f = append(f, strings.ReplaceAll(c, "_", " ")+" corner")
	}
	if e != nil {
		switch e.Kind {
		case "sign":
			f = append(f, "says \""+strings.Join(strings.Fields(e.Text+" "+e.Back), " ")+"\"")
		case "items":
			f = append(f, fmt.Sprintf("holds %d kinds of item", len(e.Items)))
		case "bed":
			f = append(f, strings.ReplaceAll(dyes[e.Color&15], "_", " "))
		case "pot":
			f = append(f, "holds "+strings.ToLower(friendlyName(e.Plant)))
		}
	}
	return f
}

// at describes the block at a spot.
func (m *Model) at(x, y, z int32) Found {
	r := Found{X: x, Y: y, Z: z}
	w, err := m.win(x, z, x, z)
	if err != nil || y < 0 || y >= m.H {
		return r
	}
	s := w.V.States[w.At(x, y, z)]
	if s.Name == digName || s.Pass == passSkip {
		s = State{Name: "minecraft:air"}
	}
	var e *Extra
	for _, q := range m.extras(x, z, x, z) {
		if q.Y == y {
			e = &q
		}
	}
	r.Name, r.ID, r.Hit, r.Facts = friendlyName(s.Name), strings.TrimPrefix(s.Name, "minecraft:"), s.Name != "minecraft:air", describe(s, e)
	return r
}

// pick follows a line of sight and returns the first block it meets, using each block's real shape.
func (m *Model) pick(ox, oy, oz, dx, dy, dz, cut float64) Found {
	n := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if n == 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return Found{}
	}
	dx, dy, dz = dx/n, dy/n, dz/n
	// Start where the line enters the model.
	t0, t1 := 0.0, 1e5
	clipTo := func(o, d, hi float64) {
		if math.Abs(d) < 1e-9 {
			if o < 0 || o > hi {
				t1 = -1
			}
			return
		}
		a, b := -o/d, (hi-o)/d
		t0, t1 = max(t0, min(a, b)), min(t1, max(a, b))
	}
	clipTo(ox, dx, float64(m.W))
	clipTo(oy, dy, min(float64(m.H), cut))
	clipTo(oz, dz, float64(m.D))
	if t0 >= t1 {
		return Found{}
	}
	t0 += 1e-6
	x, y, z := int32(math.Floor(ox+dx*t0)), int32(math.Floor(oy+dy*t0)), int32(math.Floor(oz+dz*t0))
	step := func(d float64) int32 {
		if d < 0 {
			return -1
		}
		return 1
	}
	sx, sy, sz := step(dx), step(dy), step(dz)
	next := func(o, d float64, c, s int32) float64 {
		if math.Abs(d) < 1e-9 {
			return 1e18
		}
		return (float64(c+max(0, s)) - o) / d
	}
	tx, ty, tz := next(ox, dx, x, sx), next(oy, dy, y, sy), next(oz, dz, z, sz)
	var w Win
	var wr rect
	var lk []look
	have := false
	for i := 0; i < 12000; i++ {
		if x < 0 || y < 0 || z < 0 || x >= m.W || y >= m.H || z >= m.D || float64(y) >= cut {
			return Found{}
		}
		if !have || !wr.hits(x, z, x, z) {
			wr = rect{x&^63 - 1, z&^63 - 1, x&^63 + 64, z&^63 + 64}
			var err error
			if w, err = m.win(wr.X1, wr.Z1, wr.X2, wr.Z2); err != nil {
				return Found{}
			}
			lk = make([]look, len(w.V.States))
			for j, s := range w.V.States {
				lk[j] = lookOf(s)
			}
			have = true
		}
		if id := w.At(x, y, z); id != 0 && lk[id].Shape != shNone {
			hit := lk[id].Shape == shCube
			if !hit {
				for _, b := range boxes(lk[id], func(a, b, c int32) look { return lk[w.At(x+a, y+b, z+c)] }) {
					lo, hi := 0.0, 1e9
					for a, q := range [3][4]float64{{ox, dx, float64(x)*16 + float64(b[0]), float64(x)*16 + float64(b[3])}, {oy, dy, float64(y)*16 + float64(b[1]), float64(y)*16 + float64(b[4])}, {oz, dz, float64(z)*16 + float64(b[2]), float64(z)*16 + float64(b[5])}} {
						_ = a
						o, d, l, h := q[0], q[1], q[2]/16-.03, q[3]/16+.03
						if math.Abs(d) < 1e-9 {
							if o < l || o > h {
								hi = -1
							}
							continue
						}
						p, r := (l-o)/d, (h-o)/d
						lo, hi = max(lo, min(p, r)), min(hi, max(p, r))
					}
					if lo <= hi {
						hit = true
						break
					}
				}
			}
			if hit {
				return m.at(x, y, z)
			}
		}
		switch {
		case tx <= ty && tx <= tz:
			x += sx
			tx = next(ox, dx, x, sx)
		case ty <= tz:
			y += sy
			ty = next(oy, dy, y, sy)
		default:
			z += sz
			tz = next(oz, dz, z, sz)
		}
	}
	return Found{}
}

// layer draws one layer from above as a building plan, showing the real outline of stairs, fences and so on. The layer
// below is shown faintly. px is how many pixels a block gets.
func (m *Model) layer(y int32) ([]byte, int32, error) {
	px := max(1, min(12, 1440/max(m.W, m.D)))
	img := image.NewNRGBA(image.Rect(0, 0, int(m.W*px), int(m.D*px)))
	put := func(x, z int32, c uint32, k float64, a uint8) {
		q := func(s uint) uint8 { return uint8(min(255, float64(c>>s&255)*k)) }
		img.SetNRGBA(int(x), int(z), color.NRGBA{q(16), q(8), q(0), a})
	}
	for tz := int32(0); tz < m.D; tz += tileSize {
		for tx := int32(0); tx < m.W; tx += tileSize {
			x2, z2 := min(m.W, tx+tileSize)-1, min(m.D, tz+tileSize)-1
			w, err := m.win(tx-1, tz-1, x2+1, z2+1)
			if err != nil {
				return nil, 0, err
			}
			lk := make([]look, len(w.V.States))
			for i, s := range w.V.States {
				lk[i] = lookOf(s)
			}
			for z := tz; z <= z2; z++ {
				for x := tx; x <= x2; x++ {
					if y > 0 {
						if l := lk[w.At(x, y-1, z)]; l.Shape == shCube || l.Shape == shLiquid {
							for a := int32(0); a < px; a++ {
								for b := int32(0); b < px; b++ {
									put(x*px+a, z*px+b, l.Top, .8, 70)
								}
							}
						}
					}
					l := lk[w.At(x, y, z)]
					if l.Shape == shNone {
						continue
					}
					bs := []box16{{0, 0, 0, 16, 16, 16}}
					if l.Shape != shCube && px > 2 {
						bs = boxes(l, func(a, b, c int32) look { return lk[w.At(x+a, y+b, z+c)] })
					}
					for _, b := range bs {
						k := .72 + .3*float64(b[4])/16
						for c := b[2] * px / 16; c < max(b[5]*px/16, b[2]*px/16+1); c++ {
							for a := b[0] * px / 16; a < max(b[3]*px/16, b[0]*px/16+1); a++ {
								put(x*px+min(a, px-1), z*px+min(c, px-1), l.Top, k, 255)
							}
						}
					}
				}
			}
		}
	}
	var out bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, img)
	return out.Bytes(), px, err
}

// Material is one line of the shopping list.
type Material struct {
	Name  string `json:"name"`
	ID    string `json:"id"`
	Group string `json:"group"`
	Count int    `json:"count"`
	Color string `json:"color"`
}

var groupOrder = []string{"Walls and structure", "Stairs and slabs", "Doors, fences and trim", "Glass", "Lighting", "Furniture and storage", "Ground and rock", "Plants", "Water and lava"}

func groupOf(l look) string {
	n := l.Name
	switch {
	case l.Shape == shLiquid:
		return "Water and lava"
	case strings.Contains(n, "glass") || l.Shape == shPane && !strings.HasSuffix(n, "bars"):
		return "Glass"
	case l.Glow || l.Shape == shTorch || l.Shape == shLantern || hasAny(n, "lamp", "candle", "froglight"):
		return "Lighting"
	case l.Shape == shStairs || l.Shape == shSlab || strings.HasSuffix(n, "double_slab"):
		return "Stairs and slabs"
	case l.Shape == shPlant && n != "web" || l.Leaves || hasAny(n, "petals", "waterlily", "vine", "cactus", "leaf_litter", "wildflowers", "sapling", "mushroom_block", "wart_block", "melon_block", "chorus") || n == "pumpkin":
		return "Plants"
	case l.Shape == shFence || l.Shape == shGate || l.Shape == shDoor || l.Shape == shTrapdoor || l.Shape == shWall || l.Shape == shPane || l.Shape == shLadder || l.Shape == shButton || l.Shape == shRail || strings.HasSuffix(n, "chain"):
		return "Doors, fences and trim"
	case l.Shape == shChest || l.Shape == shBed || l.Shape == shSign || l.Shape == shLow || strings.HasSuffix(n, "carpet") || hasAny(n, "bookshelf", "barrel", "furnace", "smoker", "crafting", "anvil", "grindstone", "smithing", "loom", "lectern", "cauldron", "composter", "hopper", "flower_pot", "bell", "brewing", "beacon", "jukebox", "noteblock", "cartography", "fletching", "beehive", "bee_nest", "decorated_pot", "banner", "shulker"):
		return "Furniture and storage"
	case soil(n) || hasAny(n, "sand", "gravel", "snow", "clay", "ice", "netherrack", "nylium", "path", "farmland", "_ore", "soul_s") && !hasAny(n, "sandstone", "hardened", "terracotta") || n == "stone" || n == "deepslate" || n == "bedrock" || n == "andesite" || n == "granite" || n == "diorite" || n == "tuff" || n == "end_stone":
		return "Ground and rock"
	}
	return "Walls and structure"
}

// materials counts what a model is made of. Two halves of a door, bed or tall plant count once.
func (m *Model) materials() ([]Material, error) {
	n := map[string]*Material{}
	for tz := int32(0); tz < m.D; tz += tileSize {
		for tx := int32(0); tx < m.W; tx += tileSize {
			x2, z2 := min(m.W, tx+tileSize)-1, min(m.D, tz+tileSize)-1
			w, err := m.win(tx, tz, x2, z2)
			if err != nil {
				return nil, err
			}
			count := make([]int, len(w.V.States))
			for k, s := range w.V.Sections {
				ox, oz := k[0]<<4+w.X, k[2]<<4+w.Z
				if ox >= tx && oz >= tz && ox+15 <= x2 && oz+15 <= z2 {
					for _, id := range s.B {
						count[id]++
					}
					continue
				}
				for i, id := range s.B {
					if x, z := ox+int32(i&15), oz+int32(i>>4&15); id != 0 && x >= tx && z >= tz && x <= x2 && z <= z2 {
						count[id]++
					}
				}
			}
			for i, c := range count {
				st := w.V.States[i]
				if i == 0 || c == 0 || st.Pass == passSkip {
					continue
				}
				if strings.Contains(st.Props, `"upper_block_bit"=true`) || strings.Contains(st.Props, `"head_piece_bit"=true`) {
					continue
				}
				l := lookOf(st)
				id := l.Name
				if s, ok := strings.CutSuffix(id, "_double_slab"); ok {
					id, c = s+"_slab", c*2
				}
				e := n[id]
				if e == nil {
					e = &Material{Name: friendlyName(id), ID: id, Group: groupOf(l), Color: fmt.Sprintf("#%06x", l.Top)}
					n[id] = e
				}
				e.Count += c
			}
		}
	}
	out := make([]Material, 0, len(n))
	for _, e := range n {
		out = append(out, *e)
	}
	rank := map[string]int{}
	for i, g := range groupOrder {
		rank[g] = i
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Group != b.Group {
			return rank[a.Group] < rank[b.Group]
		}
		return a.Count > b.Count || a.Count == b.Count && a.Name < b.Name
	})
	return out, nil
}

// Estimate is how long something would take to build.
type Estimate struct {
	Steps int     `json:"steps"`
	Secs  float64 `json:"secs"`
	Rough bool    `json:"rough"` // worked out from samples
	Seen  bool    `json:"seen"`  // at a speed measured on this console
}

const usualRate = 200 // steps a second, from the first real build on an Xbox

func (s *studio) rate() (float64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, seen := s.conf.Rate[s.conf.Console]
	if !seen || r <= 0 {
		r = usualRate
	}
	if s.gentle() {
		r = min(r, 80)
	}
	return r, seen
}

func (s *studio) estimate(src Source) (*Estimate, error) {
	k, _ := json.Marshal(src)
	s.guess.Lock()
	n, ok := s.guesses[string(k)]
	s.guess.Unlock()
	e := &Estimate{Steps: n}
	m, err := s.model(src, 0)
	if err != nil {
		return nil, err
	}
	e.Rough = int64(m.W)*int64(m.D) > 320*320
	if !ok {
		w := &World{Name: "x", Flat: true, Ground: flatGround}
		w.Items = []*Item{{ID: 1, Src: src, W: m.W, H: m.H, D: m.D, Base: m.Ground, Terrain: m.Terrain}}
		b := w.Items[0].box()
		b.Top = min(319, flatGround-m.Ground+m.H-1)
		if !e.Rough {
			p, err := s.planBox(w, b, func(string) {})
			if err != nil {
				return nil, err
			}
			n = p.Total
		} else { // plan a few pieces from different places and scale up
			steps, area := 0, int64(0)
			for _, q := range [][2]float64{{.12, .15}, {.5, .5}, {.8, .25}, {.3, .8}, {.85, .85}} {
				x, z := int32(float64(m.W)*q[0])&^63, int32(float64(m.D)*q[1])&^63
				c := Box{x, z, min(m.W-1, x+127), min(m.D-1, z+127), b.Top}
				if c.X1 > c.X2 || c.Z1 > c.Z2 {
					continue
				}
				p, err := s.planBox(w, c, func(string) {})
				if err != nil {
					return nil, err
				}
				steps, area = steps+p.Total, area+c.area()
			}
			n = int(float64(steps) * float64(b.area()) / float64(max(1, area)))
		}
		s.guess.Lock()
		if s.guesses == nil || len(s.guesses) > 400 {
			s.guesses = map[string]int{}
		}
		s.guesses[string(k)] = n
		s.guess.Unlock()
		e.Steps = n
	}
	r, seen := s.rate()
	e.Secs, e.Seen = float64(e.Steps)/r, seen
	return e, nil
}
