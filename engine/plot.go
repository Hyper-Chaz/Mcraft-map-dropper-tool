package main

// A close look at a piece of land: how high each column stands, what's been built on it, and which log and leaf belongs to
// which tree. Blending, clearing trees and copying a building all need to know.

type seed struct {
	cols        []int32
	leaves      int
	logs, walls int // logs, and how many of them have something built against them
	wild        bool
}

// plot holds everything in a box in one block of memory. Cells are counted by height, then Z, then X.
type plot struct {
	u            *Volume
	room         Box
	low, top     int32
	W, D, H, A   int32
	cell         []uint16
	kinds        []uint8
	names        []string
	g, wl        []int32 // the top of the ground in each column, and of any water over it
	made         []bool  // something's been built there
	rocky, soily int
	owner        []int16 // which tree a cell belongs to, or 0
	seeds        []seed
	foot         []int16 // which tree has its trunk here
	kind         func(c, y int32) uint8
	tree         func(n int16) bool
}

// lookOver looks a volume over. terrain gives the land as MapDrop made it, if it did, since that has rocks and the like in
// blocks that people build with too. It gives nil if there's nothing there.
func lookOver(u *Volume, room Box, terrain func() (*Volume, error)) (*plot, error) {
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
		return nil, nil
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
	var wild *Volume
	if odd {
		var err error
		if wild, err = terrain(); err != nil {
			return nil, err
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

	todo := make([]int32, 0, A)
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

	return &plot{u: u, room: room, low: low, top: top, W: W, D: D, H: H, A: A, cell: cell, kinds: kinds, names: names, g: g, wl: wl, made: made, rocky: rocky, soily: soily, owner: owner, seeds: seeds, foot: foot, kind: kind, tree: tree}, nil
}
