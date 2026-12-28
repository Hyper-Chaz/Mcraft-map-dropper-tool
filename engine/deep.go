package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

// Below ground. A map's own tunnels, cuttings and cellars are part of it, so the space inside them has to be dug out of
// the world it goes into, and it has to be known how far down it was built.
//
// Source.Down says how many layers under its ground a library build brings with it. Builds placed before MapDrop dug
// anything out have 0 there, and stay as they were built until they're fixed or placed again.

const deepV = 2 // raise this when what depths holds changes

// depths is what a map has at each height, from its lowest block up.
type depths struct {
	V      int
	H      int32
	World  bool    // part of a world, with land round it, rather than a saved structure
	Round  int32   // how many columns are in the outermost two
	Made   []int32 // blocks somebody placed
	Roofed []int32 // empty blocks with something over and under them in their column
	Bed    []int32 // columns whose highest solid block is here
	Edge   []int32 // the same near the edge, counting water as ground
	Rim    []int32 // the same again for the outermost two
	Lawn   []int32 // and those of them with earth, grass or sand on top
	Top    []int32 // and everywhere
	Turf   []int32 // columns with grass or a path on top here
	Sill   []int32 // doors to the outside that stand on this layer
	Row    []int32 // the slice across the map, from west to east, with the most in it up to this height
	Col    []int32 // and from north to south
}

// openGround is what people walk on out of doors, and hardly ever build a wall of.
var openGround = map[string]bool{"grass_block": true, "grass_path": true, "dirt": true, "coarse_dirt": true, "podzol": true, "mycelium": true, "moss_block": true, "dirt_with_roots": true, "farmland": true, "mud": true,
	"sand": true, "red_sand": true, "gravel": true, "crimson_nylium": true, "warped_nylium": true, "soul_sand": true, "soul_soil": true}

// digs says whether a build has its open spaces below ground dug out.
func (s Source) digs() bool { return s.Kind == "lib" && s.Down > 0 }

func depthsOf(m *Model, world bool) (*depths, error) {
	n := int(m.H)
	d := &depths{V: deepV, H: m.H, World: world, Round: m.W*m.D - max(0, m.W-4)*max(0, m.D-4)}
	for _, l := range []*[]int32{&d.Made, &d.Roofed, &d.Bed, &d.Edge, &d.Rim, &d.Lawn, &d.Top, &d.Turf, &d.Sill, &d.Row, &d.Col} {
		*l = make([]int32, n)
	}
	rows, cols := make([]int32, int(m.D)*n), make([]int32, int(m.W)*n)
	for tz := int32(0); tz < m.D; tz += tileSize {
		for tx := int32(0); tx < m.W; tx += tileSize {
			x2, z2 := min(m.W, tx+tileSize)-1, min(m.D, tz+tileSize)-1
			w, err := m.win(tx, tz, x2, z2)
			if err != nil {
				return nil, err
			}
			const (
				solid = 1 << iota
				made
				ground
				turf
				door
				open
			)
			is := make([]uint8, len(w.V.States))
			for i, st := range w.V.States {
				if i == 0 || st.Pass == passSkip {
					continue
				}
				l, k := lookOf(st), kindOf(st)
				if k == kMade {
					is[i] |= made
				}
				if l.Shape != shPlant && l.Shape != shNone && st.Pass != passLiquid && k != kPlant && k != kLeaf {
					is[i] |= solid
				}
				if groundBlock(l) {
					is[i] |= ground
				}
				switch bare(st) {
				case "grass_block", "grass_path", "dirt_path", "podzol", "mycelium", "farmland":
					is[i] |= turf
				}
				if openGround[bare(st)] || st.Pass == passLiquid {
					is[i] |= open
				}
				if strings.HasSuffix(st.Name, "_door") && strings.Contains(st.Props, `"upper_block_bit"=false`) {
					is[i] |= door
				}
			}
			for z := tz; z <= z2; z++ {
				for x := tx; x <= x2; x++ {
					in := min(x, z, m.W-1-x, m.D-1-z)
					top, bed := false, false
					var gap []int32 // empty blocks since the last one that wasn't
					for y := m.H - 1; y >= 0; y-- {
						id := w.At(x, y, z)
						if id == 0 || w.V.States[id].Pass == passSkip {
							if bed {
								gap = append(gap, y)
							}
							continue
						}
						f := is[id]
						for _, g := range gap {
							d.Roofed[g]++
							rows[int(z)*n+int(g)]++
							cols[int(x)*n+int(g)]++
						}
						gap = gap[:0]
						if f&made != 0 {
							d.Made[y]++
							rows[int(z)*n+int(y)] += 2
							cols[int(x)*n+int(y)] += 2
						}
						if f&solid != 0 && !bed {
							bed = true
							d.Bed[y]++
						}
						if f&ground != 0 && !top {
							top = true
							d.Top[y]++
							if in < 8 {
								d.Edge[y]++
							}
							if in < 2 {
								if d.Rim[y]++; f&open != 0 {
									d.Lawn[y]++
								}
							}
							if f&turf != 0 {
								d.Turf[y]++
							}
						}
						if f&door != 0 && y > 0 {
							for _, q := range [4][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} { // is it open to the sky outside?
								open := x+q[0] >= tx && x+q[0] <= x2 && z+q[1] >= tz && z+q[1] <= z2
								for u := y; open && u < m.H; u++ {
									open = is[w.At(x+q[0], u, z+q[1])]&solid == 0
								}
								if open {
									d.Sill[y-1]++
									break
								}
							}
						}
					}
				}
			}
		}
	}
	best := func(l []int32, many int32, out []int32) {
		sum := make([]int32, many)
		for y := 0; y < n; y++ {
			b := int32(0)
			for i := range sum {
				if sum[i] += l[i*n+y]; sum[i] > sum[b] {
					b = int32(i)
				}
			}
			if out[y] = b; sum[b] == 0 {
				out[y] = many / 2
			}
		}
	}
	best(rows, m.D, d.Row)
	best(cols, m.W, d.Col)
	return d, nil
}

// ground says which layer of the map is its ground, and whether that's clear.
func (d *depths) ground() (int32, bool) {
	most := func(l []int32) (at, n, all int32) {
		for y, c := range l {
			all += c
			if c > n {
				at, n = int32(y), c
			}
		}
		return
	}
	about := func(l []int32, y int32) (n int32) { // how many are within a block of a height
		for q := max(0, y-1); q <= y+1 && int(q) < len(l); q++ {
			n += l[q]
		}
		return
	}
	r, _, ra := most(d.Rim)
	if !d.World { // a slab of land with something on it, saved as a structure
		if y, _, all := most(d.Lawn); y > 0 && all*2 >= d.Round && about(d.Lawn, y)*2 >= all {
			return y, true
		}
	}
	if !d.World { // a structure is usually saved from its floor up, unless it has land or a front door that says otherwise
		_, _, all := most(d.Top)
		if y, n, _ := most(d.Turf); n*4 >= all && n > 0 {
			return y, true
		}
		if y, n, _ := most(d.Sill); n > 0 {
			return y, true
		}
		return 0, true
	}
	e, en, ea := most(d.Edge)
	if en*2 >= ea { // most of the way round is level
		return e, true
	}
	if ra*2 >= d.Round && about(d.Rim, r)*2 >= ra { // it's level right at the edge, even if hills begin soon after
		return r, true
	}
	if y, n, all := most(d.Top); n*3 >= all && n*ea > en*all {
		return y, false
	}
	return e, false
}

// need is how many layers under its ground a map was built. deep takes in lake beds and natural hollows as well.
func (d *depths) need(ground int32) (built, deep int32) {
	low := func(l []int32, few int32) int32 {
		n := int32(0)
		for y := int32(0); y < ground && int(y) < len(l); y++ {
			if n += l[y]; n >= few {
				return ground - y
			}
		}
		return 0
	}
	all, cols := int32(0), int32(0)
	for y := int32(0); y < ground && int(y) < len(d.Made); y++ {
		all += d.Made[y]
	}
	for _, c := range d.Bed {
		cols += c
	}
	built = low(d.Made, max(3, all/200))
	if !d.World && ground > 0 { // everything in a structure was put there
		built = ground
	}
	return built, max(built, low(d.Bed, max(4, cols/200)))
}

// blocked is roughly how many of the map's own open spaces the world's ground would fill, if they weren't dug out.
func (d *depths) blocked(ground, down int32) (n int32) {
	pit := int32(0)
	for y := int32(0); y < ground && int(y) < len(d.Bed); y++ {
		pit += d.Bed[y]
		if y+1 >= ground-down {
			n += pit
		}
	}
	for y := max(0, ground-down); y <= ground && int(y) < len(d.Roofed); y++ {
		n += d.Roofed[y]
	}
	return
}

func (s *studio) deepFile(id string) string { return filepath.Join(s.dir, "lib", id+".deep.json") }

// depthsFor gives what's known about a library map's heights, working it out the first time.
func (s *studio) depthsFor(id string) (*depths, error) {
	s.deepMu.Lock()
	defer s.deepMu.Unlock()
	if d := s.deeps[id]; d != nil {
		return d, nil
	}
	var d *depths
	if b, err := os.ReadFile(s.deepFile(id)); err == nil && json.Unmarshal(b, &d) == nil && d != nil && d.V == deepV {
		s.deeps[id] = d
		return d, nil
	}
	m, err := s.model(Source{Kind: "lib", ID: id}, 0)
	if err != nil {
		return nil, err
	}
	s.mu2.Lock()
	world := s.kinds[id]
	s.mu2.Unlock()
	if d, err = depthsOf(m, world); err != nil {
		return nil, err
	}
	s.deeps[id] = d
	_ = writeJSON(s.deepFile(id), d)
	return d, nil
}

// knownDepths is depthsFor without waiting. If they aren't known yet, they're worked out in the background.
func (s *studio) knownDepths(id string) *depths {
	if !s.deepMu.TryLock() {
		return nil
	}
	d := s.deeps[id]
	busy := s.deepBusy
	if d == nil && !busy {
		s.deepBusy = true
	}
	s.deepMu.Unlock()
	if d == nil && !busy {
		go func() {
			defer func() { recover(); s.deepMu.Lock(); s.deepBusy = false; s.deepMu.Unlock() }()
			if _, err := s.depthsFor(id); err != nil {
				s.deepMu.Lock()
				s.deeps[id] = &depths{V: deepV} // it can't be read, so there's nothing to say
				s.deepMu.Unlock()
			}
		}()
	}
	return d
}

// world says whether an entry was cut from a world, and so came with the land round it.
func (e *Entry) world() bool {
	return e.Kind == "map" && (e.Big || e.Area != nil || e.From == "Bedrock" || e.From == "Java" || e.From == "Copied")
}

// settleSource fills in the depth of a library build that's being placed, if it wasn't chosen.
func (s *studio) settleSource(src *Source) error {
	if src.Kind != "lib" || src.Down > 0 {
		return nil
	}
	m, err := s.model(*src, 0)
	if err != nil {
		return err
	}
	if src.Line == 0 {
		src.Line = m.Ground + 1
	}
	src.Down = 2
	if d, err := s.depthsFor(src.ID); err == nil {
		_, deep := d.need(src.Line - 1)
		src.Down = max(2, deep)
	}
	return nil
}

// floor is the lowest layer a build can use. Under a Classic Flat world there's only bedrock.
func (w *World) floor() int32 {
	if w.Flat && w.Kind == "" {
		return max(-63, w.Ground-2)
	}
	return -63
}

// Short is a map that goes deeper than the world has room for.
type Short struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Down int32  `json:"down"` // layers it was built below ground
	Room int32  `json:"room"` // layers there are
	Lift int32  `json:"lift"` // how much higher it would have to go
	Fits bool   `json:"fits"` // the land could slope up to it
}

// shallow finds the first build that would lose something somebody built, and hasn't been asked about.
func (s *studio) shallow(w *World) *Short {
	for _, it := range w.layered() {
		if !it.Src.digs() || it.Src.Raise || it.Src.Trim || it.Built != nil && it.Built.same(s.snap(w, it)) && !it.Partial {
			continue
		}
		d, err := s.depthsFor(it.Src.ID)
		if err != nil {
			continue
		}
		built, _ := d.need(it.Base)
		built = min(built, it.Src.Down)
		if room := s.level(w, it) - w.floor(); built > room {
			return &Short{it.ID, it.Name, built, room, it.Src.Down - room, it.canFit()}
		}
	}
	return nil
}

// fixUnder has a map that's already built dug out properly. Only what differs changes, and what's been added by hand stays.
func (s *studio) fixUnder(id int) error {
	s.mu.Lock()
	w := s.world()
	it := w.item(id)
	if it == nil || it.Built == nil || it.Src.Kind != "lib" {
		s.mu.Unlock()
		return errors.New("That build isn't in your world any more.")
	}
	if s.on || w.Queue != nil {
		s.mu.Unlock()
		return errors.New("A build is under way. Finish it first.")
	}
	old := it.Src
	src := old
	if src.Line == 0 {
		src.Line = it.Base + 1
	}
	room := s.level(w, it) - w.floor()
	s.mu.Unlock()
	d, err := s.depthsFor(src.ID)
	if err != nil {
		return err
	}
	built, deep := d.need(src.Line - 1)
	src.Down, src.Trim, src.Full = max(2, min(deep, room)), built > room, false
	s.mu.Lock()
	it.Src = src
	if err := s.measure(it); err != nil {
		it.Src = old
		s.mu.Unlock()
		return err
	}
	s.save()
	s.mu.Unlock()
	if err := s.buildAs(answers{Keep: true}); err != nil {
		s.mu.Lock()
		it.Src = old
		_ = s.measure(it)
		s.save()
		s.mu.Unlock()
		return err
	}
	return nil
}

// openCell is the colour that stands for an open space with something under it. The screen shows it as sky above the
// ground and as a hole below it.
var openCell = color.NRGBA{255, 0, 254, 255}

// slice draws a cut through a model from the side, a pixel to a block. along is x for a cut from west to east.
func (m *Model) slice(along string, at int32) ([]byte, error) {
	n := m.W
	if along == "z" {
		n = m.D
		at = max(0, min(m.W-1, at))
	} else {
		at = max(0, min(m.D-1, at))
	}
	img := image.NewNRGBA(image.Rect(0, 0, int(n), int(m.H)))
	for a := int32(0); a < n; a += tileSize {
		b := min(n, a+tileSize) - 1
		x1, z1, x2, z2 := a, at, b, at
		if along == "z" {
			x1, z1, x2, z2 = at, a, at, b
		}
		w, err := m.win(x1, z1, x2, z2)
		if err != nil {
			return nil, err
		}
		cs := make([]color.NRGBA, len(w.V.States))
		for i, st := range w.V.States {
			if i > 0 && st.Pass != passSkip {
				c := lookOf(st).Side
				if n := bare(st); n == "grass_block" || n == "podzol" || n == "mycelium" { // known by its top
					c = lookOf(st).Top
				}
				cs[i] = color.NRGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255}
			}
		}
		for i := a; i <= b; i++ {
			under := false
			for y := int32(0); y < m.H; y++ {
				x, z := i, at
				if along == "z" {
					x, z = at, i
				}
				id := w.At(x, y, z)
				if id != 0 && cs[id].A > 0 {
					under = true
					img.SetNRGBA(int(i), int(m.H-1-y), cs[id])
				} else if under || id != 0 {
					img.SetNRGBA(int(i), int(m.H-1-y), openCell)
				}
			}
		}
	}
	var out bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, img)
	return out.Bytes(), err
}

type blankKey struct {
	v *Volume
	g int32
}

// blankIn finds the empty blocks below a structure's ground that aren't part of it: the blank space beside a cellar wall,
// say, over a footing that sticks out. A tunnel has a roof, so it's never taken for that. Maps cut from a world have land
// all the way round, and give nil.
func (s *studio) blankIn(m *Model, id string) map[[3]int32]bool {
	if m.V == nil || m.Ground < 1 {
		return nil
	}
	s.mu2.Lock()
	defer s.mu2.Unlock()
	if e := s.kinds[id]; e {
		return nil
	}
	k := blankKey{m.V, m.Ground}
	if l, ok := s.blanks[k]; ok {
		return l
	}
	out := map[[3]int32]bool{}
	empty := func(x, y, z int32) bool {
		id := m.V.At(x, y, z)
		return id == 0 || m.V.States[id].Pass == passSkip
	}
	roof := func(x, y, z int32) bool { // anything over it, up to the ground
		for u := y + 1; u <= m.Ground; u++ {
			if !empty(x, u, z) {
				return true
			}
		}
		return false
	}
	var todo [][3]int32
	floor := make([]int32, m.W*m.D) // the lowest block of each column
	for z := int32(0); z < m.D; z++ {
		for x := int32(0); x < m.W; x++ {
			f := m.Ground + 1
			for y := int32(0); y <= m.Ground; y++ {
				if !empty(x, y, z) {
					f = y
					break
				}
			}
			floor[z*m.W+x] = f
			for y := int32(0); y < f; y++ { // nothing under it
				todo = append(todo, [3]int32{x, y, z})
			}
		}
	}
	// Where most of one side is open at some height, that's the blank space outside. A cutting that runs off the edge isn't.
	for y := int32(0); y <= m.Ground; y++ {
		for side := 0; side < 4; side++ {
			long := m.W
			if side > 1 {
				long = m.D
			}
			var l [][3]int32
			for i := int32(0); i < long; i++ {
				c := [4][2]int32{{i, 0}, {i, m.D - 1}, {0, i}, {m.W - 1, i}}[side]
				if empty(c[0], y, c[1]) && !roof(c[0], y, c[1]) {
					l = append(l, [3]int32{c[0], y, c[1]})
				}
			}
			if int32(len(l))*2 > long {
				for _, k := range l {
					if !out[k] {
						out[k] = true
						todo = append(todo, k)
					}
				}
			}
		}
	}
	for len(todo) > 0 {
		p := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for _, q := range [4][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			x, z := p[0]+q[0], p[2]+q[1]
			if x < 0 || z < 0 || x >= m.W || z >= m.D || p[1] < floor[z*m.W+x] {
				continue
			}
			k := [3]int32{x, p[1], z}
			if !out[k] && empty(x, p[1], z) && !roof(x, p[1], z) {
				out[k] = true
				todo = append(todo, k)
			}
		}
	}
	if s.blanks == nil || len(s.blanks) > 8 {
		s.blanks = map[blankKey]map[[3]int32]bool{}
	}
	s.blanks[k] = out
	return out
}

// noteKinds keeps which library maps were cut from a world, for reading without the studio's lock. s.mu is held.
func (s *studio) noteKinds() {
	k, m := map[string]bool{}, map[string]bool{}
	for _, e := range s.lib {
		k[e.ID], m[e.ID] = e.world(), e.Kind == "map"
	}
	s.mu2.Lock()
	s.kinds, s.maps = k, m
	s.mu2.Unlock()
}
