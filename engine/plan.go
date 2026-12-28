package main

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
)

// Region size in blocks. 4x4 chunks fits the game's loaded area around a player.
const (
	regionSize = 64
	maxFill    = 32768 // the game's limit per /fill
)

// Op is one box of a single block, in map coordinates.
type Op struct {
	X1, Z1, X2, Z2 int32
	Y1, Y2         int16
	State          uint16 // 0 clears
}

type Step struct {
	RX, RZ int32 // region index
	Pass   uint8
	Ops    []Op
}

type Options struct {
	Clear bool  `json:"clear"` // empty the space first
	Depth int32 `json:"depth"` // blocks kept below the surface, 0 keeps everything
}

type Plan struct {
	Steps  []Step
	Total  int // commands
	Blocks int
	Lo, Hi [3]int32
	States []State
}

// waterState is the pseudo state used to flood waterlogged positions before their block goes in.
const waterName = "minecraft:water"

func makePlan(v *Volume, o Options, progress func(string)) (*Plan, error) {
	lo, hi, ok := v.Bounds()
	if !ok {
		return nil, fmt.Errorf("there are no blocks in this part of the map")
	}
	water := v.Intern(waterName, map[string]any{"liquid_depth": int32(0)})
	p := &Plan{Lo: lo, Hi: hi}
	fd := func(a int32) int32 { return int32(math.Floor(float64(a) / regionSize)) }
	var regs [][2]int32
	have := map[[2]int32]bool{}
	for k := range v.Sections {
		have[[2]int32{fd(k[0] << 4), fd(k[2] << 4)}] = true
	}
	for r := range have {
		regs = append(regs, r)
	}
	// Snake order keeps teleports short.
	sort.Slice(regs, func(i, j int) bool {
		a, b := regs[i], regs[j]
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		if a[0]&1 == 0 {
			return a[1] < b[1]
		}
		return a[1] > b[1]
	})
	steps := [passSkip][]Step{}
	h := hi[1] - lo[1] + 1
	grid := make([]uint16, regionSize*regionSize*h)
	work := make([]uint16, len(grid))
	wet := make([]bool, len(grid))
	at := func(x, y, z int32) int { return int(y*regionSize*regionSize + z*regionSize + x) }
	newLo := [3]int32{1 << 30, 1 << 30, 1 << 30}
	newHi := [3]int32{-1 << 30, -1 << 30, -1 << 30}
	for ri, r := range regs {
		if ri%8 == 0 {
			progress(fmt.Sprintf("Planning area %d of %d", ri+1, len(regs)))
		}
		clear(grid)
		clear(wet)
		for cx := int32(0); cx < 4; cx++ {
			for cz := int32(0); cz < 4; cz++ {
				for sy := lo[1] >> 4; sy <= hi[1]>>4; sy++ {
					s := v.Sections[[3]int32{r[0]*4 + cx, sy, r[1]*4 + cz}]
					if s == nil {
						continue
					}
					for i, b := range s.B {
						y := sy<<4 | int32(i>>8)
						if b != 0 && y >= lo[1] && y <= hi[1] {
							j := at(cx<<4|int32(i&15), y-lo[1], cz<<4|int32(i>>4&15))
							grid[j] = b
							if _, w := s.Water[uint16(i)]; w {
								wet[j] = true
							}
						}
					}
				}
			}
		}
		if o.Depth > 0 {
			trimDeep(v, grid, h, o.Depth)
			for j := range wet {
				wet[j] = wet[j] && grid[j] != 0
			}
		}
		for j, b := range grid {
			if b == 0 || v.States[b].Pass == passSkip {
				continue
			}
			p.Blocks++
			q := [3]int32{r[0]*regionSize + int32(j%regionSize), lo[1] + int32(j/(regionSize*regionSize)), r[1]*regionSize + int32(j/regionSize%regionSize)}
			for a := range q {
				newLo[a], newHi[a] = min(newLo[a], q[a]), max(newHi[a], q[a])
			}
		}
		for pass := uint8(0); pass < passSkip; pass++ {
			var ops []Op
			if pass == passLiquid {
				// Water that sits inside a block goes in first, then the block again on top of it.
				n := 0
				for j := range work {
					work[j] = 0
					if wet[j] {
						work[j] = water
						n++
					}
				}
				if n > 0 {
					ops = mesh(work, h, r, lo[1], ops)
				}
			}
			if pass == passSolid {
				ops = paint(v, grid, h, r, lo[1])
				if o.Clear {
					ops = append(clearOps(v, grid, r, lo, hi), ops...)
				}
			}
			n := 0
			for j, b := range grid {
				work[j] = 0
				if b != 0 && (v.States[b].Pass == pass && (pass != passSolid || falls(v.States[b].Name)) || pass == passLiquid && wet[j] && v.States[b].Pass != passSkip) {
					work[j] = b
					n++
				}
			}
			if n > 0 {
				ops = mesh(work, h, r, lo[1], ops)
			}
			if pass == passAttached {
				ops = pairUp(v, oneBed(v, ops))
			}
			if len(ops) > 0 {
				steps[pass] = append(steps[pass], Step{RX: r[0], RZ: r[1], Pass: pass, Ops: ops})
				p.Total += len(ops)
			}
		}
	}
	for _, s := range steps {
		p.Steps = append(p.Steps, s...)
	}
	if p.Blocks == 0 {
		return nil, fmt.Errorf("there are no blocks in this part of the map")
	}
	p.Lo, p.Hi = newLo, newHi
	p.States = v.States
	return p, nil
}

// clearOps empties the space a region will fill. Layers the map covers completely are left alone, since every block
// in them is about to be replaced anyway. That keeps the ground under people's feet.
func clearOps(v *Volume, g []uint16, r [2]int32, lo, hi [3]int32) []Op {
	x1, z1 := max(r[0]*regionSize, lo[0]), max(r[1]*regionSize, lo[2])
	x2, z2 := min(r[0]*regionSize+regionSize-1, hi[0]), min(r[1]*regionSize+regionSize-1, hi[2])
	if x1 > x2 || z1 > z2 {
		return nil
	}
	covered := func(y int32) bool {
		for z := z1; z <= z2; z++ {
			for x := x1; x <= x2; x++ {
				b := g[(y-lo[1])*regionSize*regionSize+(z-r[1]*regionSize)*regionSize+x-r[0]*regionSize]
				if b == 0 || v.States[b].Pass == passSkip {
					return false
				}
			}
		}
		return true
	}
	t := maxFill / ((x2 - x1 + 1) * (z2 - z1 + 1))
	var ops []Op
	// Top down, so nothing falls into the space that was just emptied.
	for y := hi[1]; y >= lo[1]; {
		if covered(y) {
			y--
			continue
		}
		b := y
		for b-1 >= lo[1] && y-b+1 < t && !covered(b-1) {
			b--
		}
		ops = append(ops, Op{X1: x1, Z1: z1, X2: x2, Z2: z2, Y1: int16(b), Y2: int16(y)})
		y = b - 1
	}
	return ops
}

// trimDeep drops natural blocks far below the surface. A block is kept if it's within depth of the highest
// ground in its column, or if it isn't a natural underground block, so basements and tunnels survive.
func trimDeep(v *Volume, g []uint16, h, depth int32) {
	natural := make([]bool, len(v.States))
	for i, s := range v.States {
		switch strings.TrimPrefix(s.Name, "minecraft:") {
		case "stone", "deepslate", "granite", "diorite", "andesite", "tuff", "calcite", "dirt", "gravel", "bedrock", "water", "lava", "clay", "smooth_basalt", "dripstone_block", "pointed_dripstone", "glow_lichen", "magma", "infested_stone", "infested_deepslate", "netherrack":
			natural[i] = true
		}
		if strings.HasSuffix(s.Name, "_ore") || strings.HasPrefix(s.Name, "minecraft:raw_") {
			natural[i] = true
		}
	}
	const a = regionSize * regionSize
	orig := slices.Clone(g)
	for c := 0; c < a; c++ {
		top := int32(-1)
		for y := h - 1; y >= 0; y-- {
			if b := g[int(y)*a+c]; b != 0 && v.States[b].Pass == passSolid && !strings.HasSuffix(v.States[b].Name, "leaves") && !strings.HasSuffix(v.States[b].Name, "_log") {
				top = y
				break
			}
		}
		for y := top - depth; y >= 0; y-- {
			i := int(y)*a + c
			if !natural[orig[i]] {
				continue
			}
			// Keep what holds up sand, gravel and water, or it would all drop through.
			if above := g[i+a]; above != 0 && (falls(v.States[above].Name) || v.States[above].Pass == passLiquid) {
				continue
			}
			g[i] = 0
		}
	}
}

// falls reports blocks that drop when nothing is under them.
func falls(name string) bool {
	n := strings.TrimPrefix(name, "minecraft:")
	return n == "sand" || n == "red_sand" || n == "gravel" || strings.HasPrefix(n, "suspicious_") || strings.HasSuffix(n, "concrete_powder") || strings.HasSuffix(n, "anvil") || n == "dragon_egg"
}

// paint covers the solid blocks the way a painter would: the commonest block first in big boxes that may run over
// anything placed later, then the rest on top. Ores in stone then cost one box each instead of cutting the stone up.
func paint(v *Volume, g []uint16, h int32, r [2]int32, y0 int32) []Op {
	const n = regionSize
	cells := map[uint16][]int32{}
	for i, b := range g {
		if b != 0 && v.States[b].Pass == passSolid && !falls(v.States[b].Name) {
			cells[b] = append(cells[b], int32(i))
		}
	}
	order := make([]uint16, 0, len(cells))
	for b := range cells {
		order = append(order, b)
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := len(cells[order[i]]), len(cells[order[j]])
		return a > b || a == b && order[i] < order[j]
	})
	// open[b] is true while a box may still run over b.
	open := make([]bool, len(v.States))
	for b := range open {
		// A door goes in as two halves, and seems not to take where something solid still fills the doorway.
		open[b] = b != 0 && v.States[b].Pass != passSkip && !strings.Contains(v.States[b].Props, "upper_block_bit")
	}
	done := make([]bool, len(g))
	var ops []Op
	for _, s := range order {
		for _, i := range cells[s] {
			if done[i] {
				continue
			}
			x, z, y := i%n, i/n%n, i/(n*n)
			w, d, t := int32(1), int32(1), int32(1)
			for x+w < n && open[g[i+w]] {
				w++
			}
		grow:
			for z+d < n {
				for k := int32(0); k < w; k++ {
					if !open[g[i+d*n+k]] {
						break grow
					}
				}
				d++
			}
		rise:
			for y+t < h && w*d*(t+1) <= maxFill {
				for b := int32(0); b < d; b++ {
					for k := int32(0); k < w; k++ {
						if !open[g[i+t*n*n+b*n+k]] {
							break rise
						}
					}
				}
				t++
			}
			// Shrink to the cells that needed this block.
			x2, z2, y2 := int32(0), int32(0), int32(0)
			for c := int32(0); c < t; c++ {
				for b := int32(0); b < d; b++ {
					for k := int32(0); k < w; k++ {
						if j := i + c*n*n + b*n + k; g[j] == s && !done[j] {
							done[j] = true
							x2, z2, y2 = max(x2, k), max(z2, b), max(y2, c)
						}
					}
				}
			}
			ops = append(ops, Op{X1: r[0]*n + x, Z1: r[1]*n + z, X2: r[0]*n + x + x2, Z2: r[1]*n + z + z2, Y1: int16(y0 + y), Y2: int16(y0 + y + y2), State: s})
		}
		open[s] = false
	}
	return ops
}

// pairUp moves the top half of each door and tall plant to right after its bottom half, as neither stands alone for long.
func pairUp(v *Volume, ops []Op) []Op {
	top := map[[5]int32]int{}
	for i, o := range ops {
		if strings.Contains(v.States[o.State].Props, `"upper_block_bit"=true`) {
			top[[5]int32{o.X1, o.Z1, o.X2, o.Z2, int32(o.Y1)}] = i
		}
	}
	if len(top) == 0 {
		return ops
	}
	out, used := make([]Op, 0, len(ops)), make([]bool, len(ops))
	for i, o := range ops {
		if used[i] {
			continue
		}
		out = append(out, o)
		if strings.Contains(v.States[o.State].Props, `"upper_block_bit"=false`) {
			if j, ok := top[[5]int32{o.X1, o.Z1, o.X2, o.Z2, int32(o.Y2) + 1}]; ok && j > i && !used[j] {
				used[j] = true
				out = append(out, ops[j])
			}
		}
	}
	return out
}

// oneBed puts beds in one half at a time, the foot and then its pillow. The game won't fill an area with beds.
func oneBed(v *Volume, ops []Op) []Op {
	bed := func(o Op) bool { return v.States[o.State].Name == "minecraft:bed" }
	if !slices.ContainsFunc(ops, bed) {
		return ops
	}
	var out, heads []Op
	at := map[[3]int32]int{}
	for _, o := range ops {
		if !bed(o) {
			out = append(out, o)
			continue
		}
		head := strings.Contains(v.States[o.State].Props, `"head_piece_bit"=true`)
		for y := o.Y1; y <= o.Y2; y++ {
			for z := o.Z1; z <= o.Z2; z++ {
				for x := o.X1; x <= o.X2; x++ {
					q := Op{X1: x, Z1: z, X2: x, Z2: z, Y1: y, Y2: y, State: o.State}
					if head {
						at[[3]int32{x, int32(y), z}] = len(heads)
						heads = append(heads, q)
					} else {
						out = append(out, q)
					}
				}
			}
		}
	}
	used := make([]bool, len(heads))
	ops, out = out, nil
	for _, o := range ops {
		out = append(out, o)
		if bed(o) {
			d := [4][2]int32{{0, 1}, {-1, 0}, {0, -1}, {1, 0}}[atoi(propsOf(v.States[o.State].Props)["direction"])&3]
			if i, ok := at[[3]int32{o.X1 + d[0], int32(o.Y1), o.Z1 + d[1]}]; ok && !used[i] {
				used[i] = true
				out = append(out, heads[i])
			}
		}
	}
	for i, o := range heads {
		if !used[i] {
			out = append(out, o)
		}
	}
	return out
}

// mesh merges equal neighbours into boxes, bottom to top, so sand and gravel always land on something.
func mesh(g []uint16, h int32, r [2]int32, y0 int32, ops []Op) []Op {
	const n = regionSize
	for y := int32(0); y < h; y++ {
		for z := int32(0); z < n; z++ {
			for x := int32(0); x < n; x++ {
				i := y*n*n + z*n + x
				s := g[i]
				if s == 0 {
					continue
				}
				w := int32(1)
				for x+w < n && g[i+w] == s {
					w++
				}
				d := int32(1)
			grow:
				for z+d < n {
					for k := int32(0); k < w; k++ {
						if g[i+d*n+k] != s {
							break grow
						}
					}
					d++
				}
				t := int32(1)
			rise:
				for y+t < h && w*d*(t+1) <= maxFill {
					for b := int32(0); b < d; b++ {
						for k := int32(0); k < w; k++ {
							if g[i+t*n*n+b*n+k] != s {
								break rise
							}
						}
					}
					t++
				}
				for c := int32(0); c < t; c++ {
					for b := int32(0); b < d; b++ {
						for k := int32(0); k < w; k++ {
							g[i+c*n*n+b*n+k] = 0
						}
					}
				}
				ops = append(ops, Op{X1: r[0]*n + x, Z1: r[1]*n + z, X2: r[0]*n + x + w - 1, Z2: r[1]*n + z + d - 1, Y1: int16(y0 + y), Y2: int16(y0 + y + t - 1), State: s})
			}
		}
	}
	return ops
}

// Command writes an Op as a game command, moved by off.
func (o Op) Command(st []State, off [3]int32) string {
	s := st[o.State]
	x1, y1, z1 := o.X1+off[0], int32(o.Y1)+off[1], o.Z1+off[2]
	x2, y2, z2 := o.X2+off[0], int32(o.Y2)+off[1], o.Z2+off[2]
	tail := strings.TrimPrefix(s.Name, "minecraft:")
	if s.Name != "minecraft:"+tail {
		tail = s.Name
	}
	if s.Props != "" {
		tail += " " + s.Props
	}
	if x1 == x2 && y1 == y2 && z1 == z2 {
		return fmt.Sprintf("/setblock %d %d %d %s", x1, y1, z1, tail)
	}
	return fmt.Sprintf("/fill %d %d %d %d %d %d %s", x1, y1, z1, x2, y2, z2, tail)
}
