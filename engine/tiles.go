package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Big maps never sit in memory whole. A big model has no blocks of its own; it fetches the piece it's asked for,
// either by generating that piece of terrain or by reading it from the tiles an imported map was saved in.

const (
	maxBiome   = 1024 // blocks a side
	maxWild    = 2048 // for natural land
	maxImport  = 2048
	tileSize   = 128 // blocks a side of a saved or drawn tile
	buildPiece = 256 // blocks a side planned and built at once
)

// Win is a piece of a model. The block at x,y,z of the model is at x-X, y, z-Z of the volume.
type Win struct {
	V    *Volume
	X, Z int32
}

func (w Win) At(x, y, z int32) uint16 { return w.V.At(x-w.X, y, z-w.Z) }

func (w Win) wet(x, y, z int32) bool {
	x, z = x-w.X, z-w.Z
	s := w.V.Sections[[3]int32{x >> 4, y >> 4, z >> 4}]
	if s == nil || len(s.Water) == 0 {
		return false
	}
	_, ok := s.Water[uint16((y&15)<<8|(z&15)<<4|(x&15))]
	return ok
}

// win gives the blocks between two corners. The result may hold more than was asked for.
func (m *Model) win(x1, z1, x2, z2 int32) (Win, error) {
	if m.V != nil {
		return Win{V: m.V}, nil
	}
	x1, z1, x2, z2 = max(0, x1), max(0, z1), min(m.W-1, x2), min(m.D-1, z2)
	if x1 > x2 || z1 > z2 {
		return Win{V: newVolume()}, nil
	}
	return m.src(x1, z1, x2, z2)
}

// extras gives the signs, chests, beds and pots between two corners.
func (m *Model) extras(x1, z1, x2, z2 int32) (out []Extra) {
	l := m.Extras
	if m.ext != nil {
		l = m.ext(max(0, x1), max(0, z1), min(m.W-1, x2), min(m.D-1, z2))
	}
	for _, e := range l {
		if e.X >= x1 && e.X <= x2 && e.Z >= z1 && e.Z <= z2 {
			out = append(out, e)
		}
	}
	return
}

// turnedBig turns a big model by turning each piece as it's fetched.
func (m *Model) turnedBig(r int) *Model {
	n := *m
	if r%2 == 1 {
		n.W, n.D = m.D, m.W
	}
	// back finds the piece of the original that a piece of the turned model comes from.
	back := func(x1, z1, x2, z2 int32) (a, b, c, d int32) {
		switch r {
		case 1:
			return z1, m.D - 1 - x2, z2, m.D - 1 - x1
		case 2:
			return m.W - 1 - x2, m.D - 1 - z2, m.W - 1 - x1, m.D - 1 - z1
		}
		return m.W - 1 - z2, x1, m.W - 1 - z1, x2
	}
	n.src = func(x1, z1, x2, z2 int32) (Win, error) {
		// A block more on each side, so fences at the edge know what they join.
		x1, z1, x2, z2 = max(0, x1-1), max(0, z1-1), min(n.W-1, x2+1), min(n.D-1, z2+1)
		a, b, c, d := back(x1, z1, x2, z2)
		w, err := m.win(a, b, c, d)
		if err != nil {
			return w, err
		}
		v := w.V.moved([3]int32{a - w.X, 0, b - w.Z}, [3]int32{c - w.X, m.H - 1, d - w.Z}, r)
		if w.V.Format == "Java" {
			v.connect()
		}
		return Win{v, x1, z1}, nil
	}
	n.ext = func(x1, z1, x2, z2 int32) []Extra {
		a, b, c, d := back(x1, z1, x2, z2)
		l := append([]Extra{}, m.extras(a, b, c, d)...)
		for i := range l {
			l[i].X, l[i].Z = turnIn(l[i].X, l[i].Z, m.W, m.D, r)
		}
		return l
	}
	n.Heights = nil
	if m.Heights != nil {
		n.Heights = make([]int32, len(m.Heights))
		for z := int32(0); z < m.D; z++ {
			for x := int32(0); x < m.W; x++ {
				a, b := turnIn(x, z, m.W, m.D, r)
				n.Heights[b*n.W+a] = m.Heights[z*m.W+x]
			}
		}
	}
	return &n
}

// turnIn follows a spot through r quarter turns of the box it's in.
func turnIn(x, z, w, d int32, r int) (int32, int32) {
	switch r {
	case 1:
		return d - 1 - z, x
	case 2:
		return w - 1 - x, d - 1 - z
	case 3:
		return z, w - 1 - x
	}
	return x, z
}

// bigBiome is a biome too large to hold whole. The land is planned once and laid a piece at a time.
func bigBiome(bi *biome, s Source, w, d int32, hills float64) *Model {
	seed := s.Seed*104729 + 77
	plan := newBld(bi.Name, seed)
	l := plan.layout(bi.ID, 0, 0, w-1, d-1, hills, true)
	l.bare = s.Bare
	top := int32(1)
	for _, h := range l.hs {
		top = max(top, h+3)
	}
	for _, t := range l.trees {
		r := map[string]int32{"spruce": 14, "snowy_spruce": 15, "jungle": 18, "pillar": 38, "crimson": 15, "warped": 15, "chorus": 14, "redwood": 46, "emergent": 37, "rainforest": 20, "oldoak": 18, "beech": 20, "fir": 17, "snowfir": 18, "pine": 18, "bamboo": 15}[t.kind]
		if r == 0 {
			r = 12
		}
		top = max(top, t.y+r+t.size*7)
	}
	const down = 2 // ponds and the ground under them
	m := &Model{Name: bi.Name, W: w, D: d, H: min(380, top+down+1), Ground: down, Terrain: true}
	m.src = func(x1, z1, x2, z2 int32) (Win, error) {
		b := newBld(bi.Name, seed)
		b.oy, b.wide = down, true
		b.lay(l, x1, z1, x2, z2)
		return Win{V: b.v}, nil
	}
	m.Heights = make([]int32, len(l.hs))
	for i, h := range l.hs {
		m.Heights[i] = h + down
	}
	return m
}

// tileStore is an imported map saved in square tiles, each in the map's own coordinates.
type tileStore struct {
	dir     string
	X, Y, Z int32 // where the model's 0,0,0 is on the original map
	W, H, D int32
	Ground  int32
	Name    string
	Format  string
	Tiles   map[string]bool // which tiles exist
	Has     map[string]int  // how many signs, chests and so on

	mu   sync.Mutex
	keys []string
	held map[string]*Model
}

func tileKey(x, z int32) string { return fmt.Sprintf("%d_%d", x, z) }

func openTiles(dir string) (*tileStore, error) {
	b, err := os.ReadFile(filepath.Join(dir, "map.json"))
	if err != nil {
		return nil, err
	}
	t := &tileStore{dir: dir}
	return t, json.Unmarshal(b, t)
}

func (t *tileStore) save() error { return writeJSON(filepath.Join(t.dir, "map.json"), t) }

// tile reads one tile, keeping the last few to hand.
func (t *tileStore) tile(x, z int32) (*Model, error) {
	k := tileKey(x, z)
	if !t.Tiles[k] {
		return nil, nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if m := t.held[k]; m != nil {
		return m, nil
	}
	m, err := loadModel(filepath.Join(t.dir, k+".vol"))
	if err != nil {
		return nil, errors.New("part of this map is missing from the library")
	}
	if t.held == nil {
		t.held = map[string]*Model{}
	}
	t.held[k] = m
	if t.keys = append(t.keys, k); len(t.keys) > 6 {
		delete(t.held, t.keys[0])
		t.keys = t.keys[1:]
	}
	return m, nil
}

func (t *tileStore) model() *Model {
	m := &Model{Name: t.Name, W: t.W, H: t.H, D: t.D, Ground: t.Ground}
	m.src = func(x1, z1, x2, z2 int32) (Win, error) {
		if t.Format == "Java" {
			x1, z1, x2, z2 = x1-1, z1-1, x2+1, z2+1
		}
		v := newVolume()
		v.Name, v.Format = t.Name, t.Format
		// The piece keeps its place within 16-block sections sideways, so whole rows copy quickly.
		for tx := (x1 + t.X) >> 7; tx <= (x2+t.X)>>7; tx++ {
			for tz := (z1 + t.Z) >> 7; tz <= (z2+t.Z)>>7; tz++ {
				p, err := t.tile(tx, tz)
				if err != nil {
					return Win{}, err
				}
				if p == nil {
					continue
				}
				ids := make([]uint16, len(p.V.States))
				for i := 1; i < len(ids); i++ {
					ids[i] = v.intern(p.V.States[i])
				}
				for _, k := range sortedSections(p.V) {
					bx, by, bz := k[0]<<4-t.X-x1, k[1]<<4-t.Y, k[2]<<4-t.Z-z1
					if bx > x2-x1 || bz > z2-z1 || bx+15 < 0 || bz+15 < 0 {
						continue
					}
					s := p.V.Sections[k]
					for i, id := range s.B {
						if id == 0 {
							continue
						}
						x, y, z := bx+int32(i&15), by+int32(i>>8), bz+int32(i>>4&15)
						if x < 0 || z < 0 || x > x2-x1 || z > z2-z1 || y < 0 || y >= t.H {
							continue
						}
						v.Set(x, y, z, ids[id])
						if _, wet := s.Water[uint16(i)]; wet {
							v.logWater(x, y, z)
						}
					}
				}
			}
		}
		if t.Format == "Java" {
			v.connect()
		}
		return Win{v, x1, z1}, nil
	}
	m.ext = func(x1, z1, x2, z2 int32) (out []Extra) {
		for tx := (x1 + t.X) >> 7; tx <= (x2+t.X)>>7; tx++ {
			for tz := (z1 + t.Z) >> 7; tz <= (z2+t.Z)>>7; tz++ {
				p, err := t.tile(tx, tz)
				if err != nil || p == nil {
					continue
				}
				for _, e := range p.Extras {
					e.X, e.Y, e.Z = e.X-t.X, e.Y-t.Y, e.Z-t.Z
					out = append(out, e)
				}
			}
		}
		return
	}
	return m
}
