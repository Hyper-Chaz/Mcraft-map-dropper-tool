package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
)

// The map from above, close up. From afar one pixel a block is plenty. Close up, each block is drawn 16 pixels a side with
// its pattern and its real outline, in pieces, so you can zoom in until single blocks fill the screen.

const (
	closePiece = 48 // blocks a side
	closePx    = 16 // pixels a block
)

var errNoPiece = errors.New("That's past the edge of the map.")

func speck(a, b, c int32) float64 {
	n := (uint32(a)*1597334673 ^ uint32(b)*3812015801 ^ uint32(c)*2798796415) * 1597334673
	n ^= n >> 15
	n *= 2246822519
	n ^= n >> 13
	return float64(n&0xffff) / 65535
}

// texel is how light one pixel of a block's top is, and whether it takes the pattern's second colour. x and z count
// pixels across the whole map, so patterns carry on from block to block.
func texel(pat uint8, x, z int32) (k float64, second bool) {
	a, b := x&15, z&15
	r := speck(x, z, 5) - .5
	switch pat {
	case patPlanks, patDoor:
		j := speck(z>>2, x>>4, 3)
		if z&3 == 3 {
			return .78, false
		}
		if a == int32(j*16) {
			return .86, false
		}
		return 1 + (j-.5)*.1 + (speck(x>>2, z, 1)-.5)*.1, false
	case patBricks:
		if z&3 == 3 || (x+z>>2&1*4)&7 == 0 {
			return 1.16, false
		}
	case patBigBricks:
		if u := (x + z>>3&1*8) & 15; z&7 == 7 || u == 0 {
			return .74, false
		}
	case patRings:
		d := max(abs32(2*a-15), abs32(2*b-15))
		if d >= 15 {
			return 1, true
		}
		return 1 - .16*float64(d>>2&1), false
	case patLeaves:
		if v := speck(x>>1, z>>1, 17)*.5 + speck(x, z, 18)*.5; v < .33 {
			return .66, false
		} else if v > .7 {
			return 1.16, false
		}
		return 1, false
	case patGlass:
		if a == 0 || b == 0 || a == 15 || b == 15 {
			return 1.25, false
		}
		return 1, false
	case patOre:
		return 1 + r*.2, speck(x>>1, z>>1, 23) < .24 && a > 1 && b > 1 && a < 14 && b < 14
	case patCobble:
		// The nearest of a few jittered points decides which stone this is, and the gap between the first two is a joint.
		d1, d2, v := 9., 9., 0.
		fx, fz := float64(x)/5.33, float64(z)/5.33
		for i := int32(fx) - 1; i <= int32(fx)+1; i++ {
			for j := int32(fz) - 1; j <= int32(fz)+1; j++ {
				px, pz := float64(i)+.18+.64*speck(i, j, 7)-fx, float64(j)+.18+.64*speck(i, j, 8)-fz
				if d := px*px + pz*pz; d < d1 {
					d1, d2, v = d, d1, speck(i, j, 9)
				} else if d < d2 {
					d2 = d
				}
			}
		}
		if d2-d1 < .16 {
			return .72, false
		}
		return .9 + v*.24, false
	case patWeave:
		return 1 + .05*float64(1-2*((x+z)&1)), false
	case patPolished:
		if a == 0 || b == 0 {
			return 1.1, false
		} else if a == 15 || b == 15 {
			return .84, false
		}
		return 1 + r*.05, false
	case patTiles, patCut:
		if x&7 == 0 || z&7 == 0 {
			return .78, false
		}
		return 1 + (speck(x>>3, z>>3, 2)-.5)*.12, false
	case patWater:
		return 1 + (speck(x>>2, z>>1, 6)-.5)*.12, false
	case patTrack:
		if z&3 == 3 {
			return .8, false
		}
	case patSmooth:
		return 1 + r*.03, false
	case patGlazed:
		if d := (min(a, 15-a) + min(b, 15-b)) & 7; d < 2 {
			return .66, false
		} else if d == 4 {
			return 1.25, false
		}
	}
	return 1 + r*.16, false
}

func abs32(a int32) int32 { return max(a, -a) }

// closeup draws one piece of the map from above.
func (m *Model) closeup(px, pz int32) ([]byte, error) {
	x1, z1 := px*closePiece, pz*closePiece
	x2, z2 := min(m.W, x1+closePiece)-1, min(m.D, z1+closePiece)-1
	if x2 < x1 || z2 < z1 {
		return nil, errNoPiece
	}
	w, err := m.win(x1-1, z1-1, x2+1, z2+1)
	if err != nil {
		return nil, err
	}
	lk := make([]look, len(w.V.States))
	sk := make([]skin, len(lk))
	for i, s := range w.V.States {
		lk[i] = lookOf(s)
		sk[i] = skinOf(lk[i], false)
	}
	// The highest full block in each column, and everything smaller that stands above it.
	const none = -1 << 20
	n := int32(closePiece + 2)
	tops := make([]int32, n*n)
	full := func(l look) bool { return l.Shape == shCube && (!l.Clear || l.Leaves) }
	for z := z1 - 1; z <= z2+1; z++ {
		for x := x1 - 1; x <= x2+1; x++ {
			t := int32(none)
			if x >= 0 && z >= 0 && x < m.W && z < m.D {
				for y := m.H - 1; y >= 0; y-- {
					if full(lk[w.At(x, y, z)]) {
						t = y
						break
					}
				}
			}
			tops[(z-z1+1)*n+x-x1+1] = t
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, int(x2-x1+1)*closePx, int(z2-z1+1)*closePx))
	for z := z1; z <= z2; z++ {
		for x := x1; x <= x2; x++ {
			top := func(dx, dz int32) int32 { return tops[(z-z1+1+dz)*n+x-x1+1+dx] }
			base := top(0, 0)
			var col [256][3]float64
			var lit [256]bool
			if base > none {
				id := w.At(x, base, z)
				k, c, t := &sk[id], sk[id].col[2], sk[id].two[2]
				north, west := top(0, -1), top(-1, 0)
				tilt := 1.0
				if north > none {
					tilt = max(.86, min(1.1, 1+float64(base-north)*.035))
				}
				for i := range col {
					a, b := int32(i&15), int32(i>>4)
					q, second := texel(k.pat[2], x*16+a, z*16+b)
					q *= tilt
					// Higher ground to the north or west throws a little shade.
					if north > base && b < 5 {
						q *= .66 + .068*float64(b)
					}
					if west > base && a < 4 {
						q *= .74 + .065*float64(a)
					}
					if (top(0, 1) < base || top(1, 0) < base) && (b == 15 && top(0, 1) < base || a == 15 && top(1, 0) < base) {
						q *= .86
					}
					e := c
					if second {
						e = t
					}
					col[i], lit[i] = [3]float64{float64(e>>16&255) * q, float64(e>>8&255) * q, float64(e&255) * q}, true
				}
			}
			for y := max(0, base+1); y < m.H; y++ {
				id := w.At(x, y, z)
				l := lk[id]
				if id == 0 || l.Shape == shNone {
					continue
				}
				see := 1.0
				switch {
				case l.Shape == shLiquid && !strings.Contains(l.Name, "lava"):
					see = .5
				case strings.Contains(l.Name, "glass"):
					see = .55
				}
				bs := []box16{{0, 0, 0, 16, 16, 16}}
				if l.Shape != shCube && l.Shape != shLiquid {
					bs = boxes(l, func(a, b, c int32) look { return lk[w.At(x+a, y+b, z+c)] })
				}
				c := sk[id].col[2]
				for _, e := range bs {
					if see == 1 && y-base < 4 { // a thin shadow beside anything that stands up
						for b := max(0, e[2]+2); b < min(16, e[5]+2); b++ {
							for a := max(0, e[0]+2); a < min(16, e[3]+2); a++ {
								if a >= e[3] || b >= e[5] {
									for i := range 3 {
										col[b*16+a][i] *= .8
									}
								}
							}
						}
					}
					for b := max(0, e[2]); b < min(16, max(e[5], e[2]+1)); b++ {
						for a := max(0, e[0]); a < min(16, max(e[3], e[0]+1)); a++ {
							q, _ := texel(sk[id].pat[2], x*16+a, z*16+b)
							q *= .84 + .18*float64(e[4])/16
							if l.Shape != shLiquid && (a == e[3]-1 || b == e[5]-1) {
								q *= .84
							}
							i := b*16 + a
							v := see
							if !lit[i] {
								v = 1
							}
							for j, s := range [3]uint{16, 8, 0} {
								col[i][j] = col[i][j]*(1-v) + float64(c>>s&255)*q*v
							}
							lit[i] = true
						}
					}
				}
			}
			for i, c := range col {
				if lit[i] {
					q := func(v float64) uint8 { return uint8(max(0, min(255, v))) }
					img.SetNRGBA(int(x-x1)*closePx+i&15, int(z-z1)*closePx+i>>4, color.NRGBA{q(c[0]), q(c[1]), q(c[2]), 255})
				}
			}
		}
	}
	var out bytes.Buffer
	err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, img)
	return out.Bytes(), err
}

// topmost finds the block you'd see from above.
func (m *Model) topmost(x, z int32) int32 {
	w, err := m.win(x, z, x, z)
	if err != nil {
		return 0
	}
	for y := m.H - 1; y > 0; y-- {
		if l := lookOf(w.V.States[w.At(x, y, z)]); w.At(x, y, z) != 0 && l.Shape != shNone {
			return y
		}
	}
	return 0
}

// drawn keeps the last pictures that were made, so opening the same thing again is instant.
type drawn struct {
	mu   sync.Mutex
	keys []string
	m    map[string][]byte
	size int
}

const drawnMax = 48 << 20

func (c *drawn) get(k string, f func() ([]byte, error)) ([]byte, error) {
	c.mu.Lock()
	b, ok := c.m[k]
	c.mu.Unlock()
	if ok {
		return b, nil
	}
	b, err := f()
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string][]byte{}
	}
	if _, ok := c.m[k]; ok || len(b) > drawnMax/4 {
		return b, nil
	}
	c.m[k], c.keys, c.size = b, append(c.keys, k), c.size+len(b)
	for c.size > drawnMax {
		c.size -= len(c.m[c.keys[0]])
		delete(c.m, c.keys[0])
		c.keys = c.keys[1:]
	}
	return b, nil
}

func (c *drawn) forget(part string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	keep := []string{}
	for _, k := range c.keys {
		if strings.Contains(k, part) {
			c.size -= len(c.m[k])
			delete(c.m, k)
		} else {
			keep = append(keep, k)
		}
	}
	c.keys = keep
}
