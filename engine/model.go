package main

import (
	"bytes"
	"compress/gzip"
	"encoding/gob"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strings"
	"sync"
)

// Model is something that can be put in a world: a preset, a patch of biome, an imported map or an AI design.
// Its blocks start at 0,0,0. Ground is the layer that lines up with the ground.
type Model struct {
	Name    string
	V       *Volume
	W, H, D int32
	Ground  int32
	Blend   bool // placed among what's there, without clearing the box around it
	Terrain bool // lies under everything else
	Heights []int32
	Notes   []string
	Swaps   map[string]string
	Extras  []Extra // signs, chests, beds and pots

	digs bool     // the empty space in it below ground is dug out of the world
	from [3]int32 // where its corner was while it was being designed

	// for models too big to hold whole, where V is nil
	src func(x1, z1, x2, z2 int32) (Win, error)
	ext func(x1, z1, x2, z2 int32) []Extra
}

// Source says how to make a Model again, so a world plan stays small.
type Source struct {
	Kind  string  `json:"kind"` // preset, biome or lib
	ID    string  `json:"id"`
	Size  int     `json:"size,omitempty"`
	Style string  `json:"style,omitempty"`
	V     int     `json:"v,omitempty"` // which version of a preset's design
	W     int32   `json:"w,omitempty"`
	D     int32   `json:"d,omitempty"`
	Hills float64 `json:"hills,omitempty"`
	Seed  int64   `json:"seed,omitempty"`
	Bare  bool    `json:"bare,omitempty"` // a biome without grass and flowers, which builds quicker
	Full  bool    `json:"full,omitempty"` // keep blocks below the bottom of the world by raising the whole thing

	// For library maps, since 0.14. See deep.go.
	Line  int32 `json:"line,omitempty"`  // its ground layer and one more, or 0 for the library's
	Down  int32 `json:"down,omitempty"`  // how many layers below its ground to build, with its open spaces dug out
	Raise bool  `json:"raise,omitempty"` // go up as far as it takes for those to fit
	Trim  bool  `json:"trim,omitempty"`  // it's fine to leave out what doesn't
}

// finish normalises a toolkit build into a Model.
func (b *bld) finish() (*Model, error) {
	lo, hi := [3]int32{1 << 30, 1 << 30, 1 << 30}, [3]int32{-1 << 30, -1 << 30, -1 << 30}
	any := false
	for k, s := range b.v.Sections {
		for i, id := range s.B {
			if id == 0 {
				continue
			}
			p := [3]int32{k[0]<<4 | int32(i&15), k[1]<<4 | int32(i>>8), k[2]<<4 | int32(i>>4&15)}
			if id == b.dig && p[1] > 0 {
				continue // emptied air above ground doesn't make a build bigger
			}
			any = true
			for a := range p {
				lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
			}
		}
	}
	if !any {
		return nil, fmt.Errorf("the design has no blocks in it")
	}
	lo[1] = min(lo[1], 0)
	b.v.connect()
	v := b.v.moved(lo, hi, 0)
	for n := range v.Unknown {
		b.note("%s isn't in Bedrock", strings.TrimPrefix(n, "minecraft:"))
	}
	var ex []Extra
	for _, e := range b.extras {
		if e.Kind != "sign" || strings.TrimSpace(e.Text) != "" {
			ex = append(ex, e)
		}
	}
	m := &Model{V: v, W: hi[0] - lo[0] + 1, H: hi[1] - lo[1] + 1, D: hi[2] - lo[2] + 1}
	ex = m.place(ex, lo)
	return &Model{from: lo, Extras: ex, Name: v.Name, V: v, W: hi[0] - lo[0] + 1, H: hi[1] - lo[1] + 1, D: hi[2] - lo[2] + 1, Ground: -lo[1], Notes: b.Notes, Swaps: b.Swaps}, nil
}

// moved copies the blocks between lo and hi into a new volume that starts at 0,0,0, after r quarter turns clockwise.
func (v *Volume) moved(lo, hi [3]int32, r int) *Volume {
	o := newVolume()
	o.Name, o.Format, o.Unknown, o.Skipped, o.Lost = v.Name, v.Format, v.Unknown, v.Skipped, v.Lost
	ids := make([]uint16, len(v.States))
	w, d := hi[0]-lo[0]+1, hi[2]-lo[2]+1
	for _, k := range sortedSections(v) {
		s := v.Sections[k]
		for i, b := range s.B {
			if b == 0 {
				continue
			}
			x, y, z := (k[0]<<4|int32(i&15))-lo[0], (k[1]<<4|int32(i>>8))-lo[1], (k[2]<<4|int32(i>>4&15))-lo[2]
			if x < 0 || y < 0 || z < 0 || x >= w || z >= d || y > hi[1]-lo[1] {
				continue
			}
			if ids[b] == 0 {
				st := v.States[b]
				for q := 0; q < r; q++ {
					st = turns().turn(st)
				}
				ids[b] = o.intern(st)
			}
			switch r {
			case 1:
				x, z = d-1-z, x
			case 2:
				x, z = w-1-x, d-1-z
			case 3:
				x, z = z, w-1-x
			}
			o.Set(x, y, z, ids[b])
			if _, wet := s.Water[uint16(i)]; wet {
				t := o.section(x>>4, y>>4, z>>4)
				if t.Water == nil {
					t.Water = map[uint16]struct{}{}
				}
				t.Water[uint16((y&15)<<8|(z&15)<<4|(x&15))] = struct{}{}
			}
		}
	}
	return o
}

// turned gives the model after r quarter turns clockwise.
func (m *Model) turned(r int) *Model {
	if r = (r%4 + 4) % 4; r == 0 {
		return m
	}
	if m.V == nil {
		return m.turnedBig(r)
	}
	n := *m
	n.Extras = append([]Extra{}, m.Extras...)
	for i := range n.Extras {
		n.Extras[i].X, n.Extras[i].Z = turnIn(n.Extras[i].X, n.Extras[i].Z, m.W, m.D, r)
	}
	n.V = m.V.moved([3]int32{}, [3]int32{m.W - 1, m.H - 1, m.D - 1}, r)
	if m.V.Format != "Bedrock" {
		n.V.connect()
	}
	if r%2 == 1 {
		n.W, n.D = m.D, m.W
	}
	n.Heights = nil
	return &n
}

// ground blocks are what a building can stand on. Trees and plants aren't.
func groundBlock(l look) bool {
	return l.Shape == shCube && !l.Leaves && !strings.HasSuffix(l.Name, "_log") && !strings.HasSuffix(l.Name, "_wood") && !strings.HasSuffix(l.Name, "_stem") && !strings.HasSuffix(l.Name, "mushroom_block") && !strings.HasSuffix(l.Name, "_wart_block") || l.Shape == shLiquid || l.Name == "ice"
}

// heights finds the top of the ground in each column, or -1 where there's none.
func (m *Model) heights() []int32 {
	if m.Heights != nil || m.V == nil {
		return m.Heights
	}
	ok := make([]bool, len(m.V.States))
	for i, s := range m.V.States {
		ok[i] = i > 0 && groundBlock(lookOf(s))
	}
	h := make([]int32, m.W*m.D)
	for z := int32(0); z < m.D; z++ {
		for x := int32(0); x < m.W; x++ {
			h[z*m.W+x] = -1
			for y := m.H - 1; y >= 0; y-- {
				if ok[m.V.At(x, y, z)] {
					h[z*m.W+x] = y
					break
				}
			}
		}
	}
	m.Heights = h
	return h
}

// makeSource builds presets and biomes. Library entries are loaded elsewhere.
func makeSource(s Source) (*Model, error) {
	switch s.Kind {
	case "preset":
		p := findPreset(s.ID)
		if p == nil {
			return nil, fmt.Errorf("there's no preset called %q", s.ID)
		}
		b := newBld(p.Name, s.Seed*7919+int64(s.Size)+11)
		o := p.options(s.Size, s.Style, s.Seed)
		o.V = s.V
		p.Build(b, o)
		m, err := b.finish()
		if err == nil {
			m.Blend, m.Terrain = p.Blend, p.ID == "flat"
		}
		return m, err
	case "biome":
		bi := findBiome(s.ID)
		if bi == nil {
			return nil, fmt.Errorf("there's no biome called %q", s.ID)
		}
		most := int32(maxBiome)
		if bi.wild != nil {
			most = maxWild
		}
		w, d := max(16, min(most, s.W)), max(16, min(most, s.D))
		h := s.Hills
		if h == 0 {
			h = 1
		}
		if w > 256 || d > 256 || bi.wild != nil && max(w, d) > 160 {
			return bigBiome(bi, s, w, d, h), nil
		}
		b := newBld(bi.Name, s.Seed*104729+77)
		l := b.layout(bi.ID, 0, 0, w-1, d-1, h, true)
		l.bare = s.Bare
		b.lay(l, 0, 0, w-1, d-1)
		m, err := b.finish()
		if err == nil {
			m.Terrain = true
		}
		return m, err
	}
	return nil, fmt.Errorf("unknown kind of build %q", s.Kind)
}

type packedVolume struct {
	Name, Format    string
	States          []State
	Keys            [][3]int32
	Blocks          [][4096]uint16
	Water           []map[uint16]bool
	W, H, D, Ground int32
	Extras          []Extra
	Blend           bool
}

func (m *Model) save(file string) error {
	p := packedVolume{Name: m.Name, Format: m.V.Format, States: m.V.States, W: m.W, H: m.H, D: m.D, Ground: m.Ground, Blend: m.Blend, Extras: m.Extras}
	for _, k := range sortedSections(m.V) {
		s := m.V.Sections[k]
		p.Keys, p.Blocks = append(p.Keys, k), append(p.Blocks, s.B)
		var w map[uint16]bool
		if len(s.Water) > 0 {
			w = map[uint16]bool{}
			for i := range s.Water {
				w[i] = true
			}
		}
		p.Water = append(p.Water, w)
	}
	f, err := os.Create(file + ".tmp")
	if err != nil {
		return err
	}
	z, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
	err = gob.NewEncoder(z).Encode(&p)
	if e := z.Close(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}

func loadModel(file string) (*Model, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readModel(f)
}

func readModel(f interface{ Read([]byte) (int, error) }) (*Model, error) {
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	var p packedVolume
	if err := gob.NewDecoder(z).Decode(&p); err != nil {
		return nil, err
	}
	v := newVolume()
	v.Name, v.Format, v.States = p.Name, p.Format, p.States
	for i, s := range p.States {
		v.index[s.Name+s.Props] = uint16(i)
	}
	for i, k := range p.Keys {
		s := &Section{B: p.Blocks[i]}
		if len(p.Water[i]) > 0 {
			s.Water = map[uint16]struct{}{}
			for j := range p.Water[i] {
				s.Water[j] = struct{}{}
			}
		}
		v.Sections[k] = s
	}
	return &Model{Name: p.Name, V: v, W: p.W, H: p.H, D: p.D, Ground: p.Ground, Blend: p.Blend, Extras: p.Extras}, nil
}

// importModel turns a loaded map into a Model, guessing which layer is its ground.
func importModel(v *Volume) (*Model, error) {
	lo, hi, ok := v.Bounds()
	if !ok {
		return nil, fmt.Errorf("there are no blocks in this part of the map")
	}
	m := &Model{Name: v.Name, V: v.moved(lo, hi, 0), W: hi[0] - lo[0] + 1, H: hi[1] - lo[1] + 1, D: hi[2] - lo[2] + 1}
	if v.Format == "Java" { // Java maps don't say how Bedrock's fences and walls join
		m.V.connect()
	}
	if len(v.Chunks) == 0 { // a structure file is usually saved from its floor up
		return m, nil
	}
	// The ground is the commonest height round the edge.
	h, n := m.heights(), map[int32]int{}
	for z := int32(0); z < m.D; z++ {
		for x := int32(0); x < m.W; x++ {
			if q := min(x, z, m.W-1-x, m.D-1-z); q < 8 && h[z*m.W+x] >= 0 {
				n[h[z*m.W+x]]++
			}
		}
	}
	best := -1
	for y, c := range n {
		if c > best || c == best && y < m.Ground {
			best, m.Ground = c, y
		}
	}
	return m, nil
}

// guessGround finds the commonest height round the edge of a model of any size, as importing it does.
func (m *Model) guessGround() (int32, error) {
	n := map[int32]int{}
	for tz := int32(0); tz < m.D; tz += tileSize {
		for tx := int32(0); tx < m.W; tx += tileSize {
			x2, z2 := min(m.W, tx+tileSize)-1, min(m.D, tz+tileSize)-1
			if tx >= 8 && tz >= 8 && x2 < m.W-8 && z2 < m.D-8 {
				continue
			}
			w, err := m.win(tx, tz, x2, z2)
			if err != nil {
				return 0, err
			}
			ok := make([]bool, len(w.V.States))
			for i, s := range w.V.States {
				ok[i] = i > 0 && groundBlock(lookOf(s))
			}
			for z := tz; z <= z2; z++ {
				for x := tx; x <= x2; x++ {
					if min(x, z, m.W-1-x, m.D-1-z) >= 8 {
						continue
					}
					for y := m.H - 1; y >= 0; y-- {
						if ok[w.At(x, y, z)] {
							n[y]++
							break
						}
					}
				}
			}
		}
	}
	best, g := 0, int32(0)
	for y, c := range n {
		if c > best || c == best && y < g {
			best, g = c, y
		}
	}
	return g, nil
}

// topImage draws a model from above, a pixel to a block, shaded by height. Big models are drawn at half or quarter size.
func (m *Model) topImage() ([]byte, error) {
	f := int32(1)
	for max(m.W, m.D)/f > 1100 {
		f *= 2
	}
	img := image.NewNRGBA(image.Rect(0, 0, int((m.W+f-1)/f), int((m.D+f-1)/f)))
	step := int32(256)
	if m.V != nil {
		step = max(m.W, m.D)
	}
	prevs := make([]int32, m.W)
	for x := range prevs {
		prevs[x] = -1 << 20
	}
	for tz := int32(0); tz < m.D; tz += step {
		for tx := int32(0); tx < m.W; tx += step {
			w, err := m.win(tx, tz, tx+step-1, tz+step-1)
			if err != nil {
				return nil, err
			}
			lk := make([]look, len(w.V.States))
			for i, s := range w.V.States {
				lk[i] = lookOf(s)
			}
			for x := tx; x < min(m.W, tx+step); x += f {
				prev := prevs[x]
				for z := tz; z < min(m.D, tz+step); z += f {
					y := m.H - 1
					var l look
					for ; y >= 0; y-- {
						if l = lk[w.At(x, y, z)]; l.Shape != shNone && l.Shape != shButton {
							break
						}
					}
					if y < 0 {
						prev = -1 << 20
						continue
					}
					k := 1.0
					if prev > -1<<20 {
						k = max(.74, min(1.2, 1+float64(y-prev)*.07/float64(f)))
					}
					prev = y
					k *= .93 + .07*float64((x*7+z*13)%5)/4
					c := func(s uint) uint8 { return uint8(min(255, float64(l.Top>>s&255)*k)) }
					img.SetNRGBA(int(x/f), int(z/f), color.NRGBA{c(16), c(8), c(0), 255})
				}
				prevs[x] = prev
			}
		}
	}
	var out bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, img)
	return out.Bytes(), err
}

// small cache of made models, as turning and rebuilding big ones takes a moment on a phone
type modelCache struct {
	mu   sync.Mutex
	keys []string
	m    map[string]*Model
	cost map[string]int
}

func (c *modelCache) get(k string, f func() (*Model, error)) (*Model, error) {
	c.mu.Lock()
	if m, ok := c.m[k]; ok {
		c.mu.Unlock()
		return m, nil
	}
	c.mu.Unlock()
	m, err := f()
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m, c.cost = map[string]*Model{}, map[string]int{}
	}
	if _, ok := c.m[k]; !ok {
		c.m[k], c.cost[k] = m, 50
		if m.V != nil {
			c.cost[k] = len(m.V.Sections)
		}
		c.keys = append(c.keys, k)
	}
	total := 0
	for _, x := range c.cost {
		total += x
	}
	for len(c.keys) > 1 && (total > 6000 || len(c.keys) > 60) {
		total -= c.cost[c.keys[0]]
		delete(c.m, c.keys[0])
		delete(c.cost, c.keys[0])
		c.keys = c.keys[1:]
	}
	return m, nil
}

func (c *modelCache) forget(part string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	keep := c.keys[:0]
	for _, k := range c.keys {
		if strings.Contains(k, part) {
			delete(c.m, k)
			delete(c.cost, k)
		} else {
			keep = append(keep, k)
		}
	}
	c.keys = keep
}

func round32(f float64) int32 { return int32(math.Round(f)) }
