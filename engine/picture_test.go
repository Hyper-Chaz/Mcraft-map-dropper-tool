package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
)

// TestPicture writes one model for tools/ray.c to draw: RAY=file WHAT='{"kind":"preset","id":"castle"}'
func TestPicture(t *testing.T) {
	file := os.Getenv("RAY")
	if file == "" {
		t.Skip()
	}
	var l []Source
	if err := json.Unmarshal([]byte("["+os.Getenv("WHAT")+"]"), &l); err != nil {
		t.Fatal(err)
	}
	for i, s := range l {
		m, err := makeSource(s)
		if err != nil {
			t.Fatal(err)
		}
		if m.V == nil {
			w, err := m.src(0, 0, m.W-1, m.D-1)
			if err != nil {
				t.Fatal(err)
			}
			m.V = w.V
			m.V.connect()
		}
		out := file
		if len(l) > 1 {
			out += "." + string(rune('a'+i))
		}
		if err := os.WriteFile(out, m.forRay(10), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Log("SIZE", s.ID, m.W, m.H, m.D, m.Ground, len(m.V.States), "notes:", strings.Join(m.Notes, "; "))
	}
}

type rayLook struct {
	C, C2                     [3]float32
	Pat, Kind, N, Emit, Ax, S int32
	H                         float32
	B                         [12][6]float32
}

var rayPat = map[uint8]int32{patPlanks: 2, patBricks: 1, patBigBricks: 1, patBark: 3, patLeaves: 4, patTurf: 7, patCobble: 6, patPolished: 16, patTiles: 13, patBooks: 2, patHay: 9, patSmooth: 5, patGlass: 5, patWeave: 11, patCut: 16, patGlazed: 8, patOre: 0}
var rayLight = map[string]int32{"lantern": 15, "torch": 14, "wall_torch": 14, "campfire": 15, "glowstone": 15, "shroomlight": 15, "sea_lantern": 15, "ochre_froglight": 15, "pearlescent_froglight": 15, "verdant_froglight": 15, "lit_pumpkin": 15, "soul_lantern": 10, "soul_torch": 10, "soul_campfire": 10, "candle": 6, "amethyst_cluster": 5, "end_rod": 14, "lava": 15, "lit_redstone_lamp": 15, "lit_furnace": 13, "lit_smoker": 13, "lit_blast_furnace": 13, "copper_lantern": 15, "firefly_bush": 2, "copper_torch": 14, "beacon": 15, "waxed_copper_bulb": 15, "copper_bulb": 15, "waxed_exposed_copper_bulb": 12, "glow_lichen": 7, "magma": 3}

func (m *Model) forRay(pad int32) []byte {
	lk := make([]look, len(m.V.States))
	for i, s := range m.V.States {
		lk[i] = lookOf(s)
	}
	at := func(x, y, z int32) look { return lk[m.V.At(x, y, z)] }
	nx, ny, nz := m.W+2*pad, m.H+3, m.D+2*pad
	grid := make([]uint16, nx*ny*nz)
	lin := func(c uint32) (o [3]float32) {
		for i := range o {
			o[i] = float32(math.Pow(float64(c>>(16-8*i)&255)/255, 2.2))
		}
		return
	}
	pal := []rayLook{{}}
	ids := map[string]uint16{}
	flowers := map[string]uint32{"dandelion": 0xf5d033, "poppy": 0xcf2f27, "blue_orchid": 0x2fa8e0, "allium": 0xb57ede, "azure_bluet": 0xeef2ee, "red_tulip": 0xcf3a2c, "orange_tulip": 0xe27f2c, "white_tulip": 0xf2f4ee, "pink_tulip": 0xe6aed8, "oxeye_daisy": 0xf3f2e8, "cornflower": 0x4a6eea, "lily_of_the_valley": 0xf4f6f2, "red_mushroom": 0xcc3129, "brown_mushroom": 0x977152, "sunflower": 0xf2c22c, "lilac": 0xc99bd0, "rose_bush": 0xc4322c, "peony": 0xe3a9d0, "open_eyeblossom": 0xf08a3c, "closed_eyeblossom": 0x8a8a84, "torchflower": 0xf0a02c}
	entry := func(id uint16, x, y, z int32) uint16 {
		l := lk[id]
		st := m.V.States[id]
		if l.Shape == shNone {
			return 0
		}
		r := rayLook{C: lin(l.Side), C2: lin(l.Top), Ax: map[byte]int32{'x': 0, 'y': 1, 'z': 2}[l.Axis], Emit: rayLight[l.Name], H: 1}
		k := skinOf(l, false)
		r.Pat = rayPat[k.pat[0]]
		if r.Pat == 7 { // turf keeps its green on top
			r.C, r.C2 = lin(l.Top), lin(l.Side)
		} else if r.Pat == 1 || r.Pat == 6 {
			for i := range r.C2 {
				r.C2[i] = r.C[i] * .55
			}
		}
		if r.Emit > 0 && l.Shape == shCube {
			r.Pat = 10
		}
		key := st.Name + st.Props
		switch {
		case l.Shape == shLiquid && strings.Contains(l.Name, "water"):
			r.Kind = 4
		case l.Shape == shLiquid:
			r.Kind, r.Pat = 1, 10
		case l.Leaves:
			r.Kind, r.Pat = 6, 4
		case strings.Contains(l.Name, "glass") && l.Shape == shCube:
			r.Kind, r.N = 5, 1
			r.B[0] = [6]float32{0, 0, 0, 1, 1, 1}
		case l.Shape == shPlant:
			r.Kind, r.Pat, r.Ax = 3, 11, 1
			if c, ok := flowers[l.Name]; ok {
				r.C, r.C2, r.S, r.H = lin(0x5d8a35), lin(c), 1, .72
				if l.Upper || l.Name == "sunflower" || l.Name == "lilac" || l.Name == "rose_bush" || l.Name == "peony" {
					r.S = 2
				}
			} else if l.Name == "reeds" || l.Name == "wheat" {
				r.S = 3
			} else if strings.Contains(l.Name, "bush") || strings.Contains(l.Name, "sapling") {
				r.S, r.H = 2, .9
			}
			r.C2 = map[bool][3]float32{true: r.C2, false: r.C}[flowers[l.Name] != 0]
		case l.Shape == shCube:
			r.Kind = 1
		default:
			bs := boxes(l, func(dx, dy, dz int32) look { return at(x+dx, y+dy, z+dz) })
			r.Kind = 2
			if strings.Contains(l.Name, "glass") {
				r.Kind = 7
			}
			var raw bytes.Buffer
			for i, q := range bs {
				if i == 12 {
					break
				}
				for j := range q {
					r.B[i][j] = float32(q[j]) / 16
				}
				r.N++
				_ = binary.Write(&raw, binary.LittleEndian, q)
			}
			key += raw.String()
		}
		if v, ok := ids[key]; ok {
			return v
		}
		pal = append(pal, r)
		ids[key] = uint16(len(pal) - 1)
		return ids[key]
	}
	for x := int32(0); x < nx; x++ {
		for z := int32(0); z < nz; z++ {
			mx, mz := x-pad, z-pad
			for y := int32(0); y < ny; y++ {
				my := y - 1
				id := uint16(0)
				if mx >= 0 && mz >= 0 && mx < m.W && mz < m.D && my >= 0 {
					id = m.V.At(mx, my, mz)
				}
				i := (x*ny+y)*nz + z
				if id != 0 {
					grid[i] = entry(id, mx, my, mz)
				} else if my <= m.Ground {
					n := "minecraft:dirt"
					if my == m.Ground {
						n = "minecraft:grass_block"
					}
					g := m.V.intern(State{Name: n})
					for int(g) >= len(lk) {
						lk = append(lk, lookOf(m.V.States[len(lk)]))
					}
					grid[i] = entry(g, mx, my, mz)
				}
			}
		}
	}
	var o bytes.Buffer
	_ = binary.Write(&o, binary.LittleEndian, [4]int32{nx, ny, nz, int32(len(pal))})
	_ = binary.Write(&o, binary.LittleEndian, pal)
	_ = binary.Write(&o, binary.LittleEndian, grid)
	return o.Bytes()
}
