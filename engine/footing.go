package main

import "strings"

// What a walker in the 3D view bumps into and stands on. Heights are in half blocks from the bottom of the model.

// footing gives a square of columns, row by row going south. Each is a list of pairs: where something solid starts, and
// where it stops. Doors and gates count as open, plants aren't there at all, and water is walked on, so nobody sinks.
// tops is the highest place in each column that isn't part of a tree, or 0.
func (m *Model) footing(x1, z1, n int32) (out [][]int32, tops []int32, err error) {
	w, err := m.win(x1, z1, x1+n-1, z1+n-1)
	if err != nil {
		return nil, nil, err
	}
	type solid struct { // in half blocks of the block's own space. A fence reaches past the top
		lo, hi int32
		tree   bool
	}
	kinds := make([]solid, len(w.V.States))
	for i, s := range w.V.States {
		if i == 0 {
			continue
		}
		l := lookOf(s)
		switch l.Shape {
		case shCube, shStairs, shChest, shLiquid:
			kinds[i] = solid{0, 2, l.Leaves || strings.HasSuffix(l.Name, "_log") || strings.HasSuffix(l.Name, "_wood")}
			if l.Name == "web" {
				kinds[i] = solid{}
			}
		case shFence, shWall, shPane:
			kinds[i] = solid{0, 3, false}
		case shSlab:
			kinds[i] = solid{0, 1, false}
			if l.Upper {
				kinds[i] = solid{1, 2, false}
			}
		case shLow:
			kinds[i] = solid{0, 1, false}
		case shTrapdoor:
			if !l.Open && l.Upper {
				kinds[i] = solid{1, 2, false}
			}
		}
	}
	for z := z1; z < z1+n; z++ {
		for x := x1; x < x1+n; x++ {
			c, top := []int32{}, int32(0)
			if x >= 0 && z >= 0 && x < m.W && z < m.D {
				for y := int32(0); y < m.H; y++ {
					k := kinds[w.At(x, y, z)]
					if k.hi == 0 {
						continue
					}
					if !k.tree {
						top = 2*y + k.hi
					}
					if l := len(c); l > 0 && c[l-1] >= 2*y+k.lo {
						c[l-1] = max(c[l-1], 2*y+k.hi)
					} else {
						c = append(c, 2*y+k.lo, 2*y+k.hi)
					}
				}
			}
			out, tops = append(out, c), append(tops, top)
		}
	}
	return out, tops, nil
}
