package main

import (
	"fmt"
	"math"
	"strings"
)

// Ready-made builds. Each faces south, with its front at the highest Z, and stands on the ground at Y 0.

type Preset struct {
	ID     string              `json:"id"`
	Name   string              `json:"name"`
	Group  string              `json:"group"`
	About  string              `json:"about"`
	Styles []string            `json:"styles"`
	Sizes  []string            `json:"sizes"`
	V      int                 `json:"v,omitempty"` // goes up when a design is redone. Ones already placed keep the design they had
	Blend  bool                `json:"blend"`       // sits among what's there instead of clearing its whole box
	Build  func(b *bld, o Opt) `json:"-"`
}

type Opt struct {
	Size  int
	Style int
	Seed  int64
	V     int
}

func (p *Preset) options(size int, style string, seed int64) Opt {
	o := Opt{Size: max(0, min(len(p.Sizes)-1, size)), Seed: seed}
	for i, s := range p.Styles {
		if style != "" && (strings.EqualFold(s, style) || strings.Contains(strings.ToLower(s), strings.ToLower(strings.ReplaceAll(style, "_", " ")))) {
			o.Style = i
			break
		}
	}
	return o
}

func findPreset(id string) *Preset {
	id = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(id), " ", "_"))
	for i := range presets {
		if presets[i].ID == id || strings.ToLower(strings.ReplaceAll(presets[i].Name, " ", "_")) == id {
			return &presets[i]
		}
	}
	return nil
}

// look of a building
type pal struct{ frame, wall, base, roof, wood, floor, glass, trim string }

var housePals = []pal{
	{"oak_log", "oak_planks", "cobblestone*4|mossy_cobblestone|stone", "dark_oak", "oak", "spruce_planks", "glass_pane", "stripped_oak_log"},
	{"spruce_log", "white_terracotta*6|calcite", "stone_bricks*5|cracked_stone_bricks", "spruce", "spruce", "oak_planks", "glass_pane", "stripped_spruce_log"},
	{"dark_oak_log", "bricks", "stone_bricks*4|andesite", "deepslate_tile", "dark_oak", "birch_planks", "glass_pane", "stripped_dark_oak_log"},
	{"cherry_log", "white_concrete", "polished_diorite|diorite", "cherry", "cherry", "cherry_planks", "white_stained_glass_pane", "stripped_cherry_log"},
	{"stripped_birch_log", "sandstone*5|smooth_sandstone", "cut_sandstone", "acacia", "birch", "birch_planks", "glass_pane", "stripped_birch_log"},
}
var houseStyles = []string{"Oak and cobble", "Spruce and plaster", "Dark oak and brick", "Cherry and white", "Birch and sandstone"}

type stonePal struct{ wall, trim, stair, slab, accent string }

var stonePals = []stonePal{
	{"stone_bricks*10|cracked_stone_bricks*2|mossy_stone_bricks*2|andesite*2|stone", "polished_andesite", "stone_brick", "stone_brick_slab", "chiseled_stone_bricks"},
	{"deepslate_bricks*8|cracked_deepslate_bricks*2|deepslate_tiles*2|polished_deepslate", "polished_blackstone", "deepslate_brick", "deepslate_brick_slab", "chiseled_deepslate"},
	{"sandstone*8|smooth_sandstone*3|cut_sandstone*2", "chiseled_sandstone", "sandstone", "sandstone_slab", "cut_sandstone"},
	{"polished_blackstone_bricks*8|cracked_polished_blackstone_bricks*2|blackstone*2|gilded_blackstone*.4", "red_nether_bricks", "polished_blackstone_brick", "polished_blackstone_brick_slab", "chiseled_polished_blackstone"},
}
var stoneStyles = []string{"Grey stone", "Deepslate", "Sandstone", "Blackstone"}
var sml = []string{"Small", "Medium", "Large"}
var one = []string{"Standard"}

func f(s string, a ...any) string { return fmt.Sprintf(s, a...) }

func (b *bld) lamp(x, y, z int32, fence string) {
	b.set(x, y, z, "cobblestone_wall")
	b.set(x, y+1, z, fence)
	b.set(x, y+2, z, fence)
	b.set(x, y+3, z, "lantern[hanging=false]")
}

// window sets glass with a sill and shutters on a wall facing out.
func (b *bld) window(x, y, z int32, out string, w, h int32, glass, wood string, shutters bool) {
	d, o := dirXZ[rightOf[opposite[out]]], dirXZ[out]
	for i := int32(0); i < w; i++ {
		for j := int32(0); j < h; j++ {
			b.set(x+d[0]*i, y+j, z+d[1]*i, glass)
		}
		b.set(x+d[0]*i+o[0], y-1, z+d[1]*i+o[1], f("%s_trapdoor[facing=%s,half=top,open=false]", wood, out))
	}
	if shutters {
		for j := int32(0); j < h; j++ {
			b.set(x-d[0]+o[0], y+j, z-d[1]+o[1], f("%s_trapdoor[facing=%s,half=bottom,open=true]", wood, out))
			b.set(x+d[0]*w+o[0], y+j, z+d[1]*w+o[1], f("%s_trapdoor[facing=%s,half=bottom,open=true]", wood, out))
		}
	}
}

func (b *bld) furnish(x1, y, z1, x2, z2 int32, wood, colour string) {
	b.bed(x1, y, z1+1, "north", colour)
	b.set(x1+1, y, z1, "bookshelf")
	b.set(x1+1, y+1, z1, "potted_poppy")
	b.set(x2, y, z1, "crafting_table")
	b.set(x2, y, z1+1, "furnace[facing=west]")
	b.set(x2, y, z1+2, "chest[facing=west]")
	b.set(x1, y, z2, "barrel[facing=up]")
	b.set(x1, y+1, z2, "lantern[hanging=false]")
	if x2-x1 > 5 {
		b.set(x2-1, y, z2, wood+"_fence")
		b.set(x2-1, y+1, z2, wood+"_pressure_plate")
		b.set(x2-2, y, z2, wood+"_stairs[facing=west]")
		b.set(x2, y, z2, wood+"_stairs[facing=east]")
	}
	cx, cz := (x1+x2)/2, (z1+z2)/2
	b.fill(cx-1, y, cz, cx+1, y, cz, colour+"_carpet")
}

func cottage(b *bld, o Opt) {
	p := housePals[o.Style]
	s := int32(o.Size)
	w, d, h := 8+s*2, 6+s*2, int32(4)
	b.fill(0, 0, 0, w, 0, d, p.floor)
	b.walls(0, 0, 0, w, 0, d, p.base)
	b.walls(0, 1, 0, w, 1, d, p.base)
	b.walls(0, 2, 0, w, h, d, p.wall)
	b.fill(1, 1, 1, w-1, h, d-1, "air")
	b.box(0, 1, 0, w, h, d, p.frame, "corners")
	for _, z := range []int32{0, d} {
		b.fill(0, h, z, w, h, z, p.trim+"[axis=x]")
	}
	for _, x := range []int32{0, w} {
		b.fill(x, h, 0, x, h, d, p.trim+"[axis=z]")
	}
	m := w / 2
	b.door(m, 1, d, "south", p.wood, 1)
	b.set(m, 0, d+1, p.base)
	b.window(m+2, 2, d, "south", 1+s/2, 2, p.glass, p.wood, true)
	b.window(m-2-s/2, 2, d, "south", 1+s/2, 2, p.glass, p.wood, true)
	b.window(m+1, 2, 0, "north", 2, 2, p.glass, p.wood, true)
	b.window(0, 2, d/2-1, "west", 2, 2, p.glass, p.wood, false)
	b.window(w, 2, d/2+1, "east", 2, 2, p.glass, p.wood, false)
	b.roof("gable", 0, 0, w, d, h+1, p.roof, p.wall, "x", 1)
	top := h + 1 + (d+2)/2
	b.set(0, h+2, d/2, p.glass)
	b.set(w, h+2, d/2, p.glass)
	b.fill(w-1, 1, -1, w-1, top+1, -1, "bricks*4|cobblestone")
	b.set(w-1, top+2, -1, "campfire[lit=true]")
	b.set(w-1, top+1, -1, "hay_block")
	b.furnish(1, 1, 1, w-1, d-1, p.wood, []string{"red", "blue", "green", "pink", "orange"}[o.Style])
	b.set(m, h, d/2, "lantern[hanging=true]")
	b.set(m, h+1, d/2, p.trim+"[axis=x]")
	b.fill(1, h+1, d/2, w-1, h+1, d/2, p.trim+"[axis=x]")
	// porch and garden
	b.set(m-1, 3, d+1, "wall_torch[facing=south]")
	b.set(m+1, 3, d+1, "wall_torch[facing=south]")
	b.path([][3]int32{{m, 0, d + 1}, {m, 0, d + 5}}, "dirt_path*5|gravel|coarse_dirt", 3, true)
	for _, x := range []int32{0, 1, m + 3, m + 4} {
		b.set(x, 1, d+2, "poppy|cornflower|oxeye_daisy|allium|pink_tulip")
	}
	b.lamp(m+3, 1, d+4, p.wood+"_fence")
}

func townhouse(b *bld, o Opt) {
	p := housePals[(o.Style+1)%len(housePals)]
	w, d := int32(8+o.Size*2), int32(8+o.Size*2)
	b.fill(0, 0, 0, w, 0, d, p.floor)
	b.walls(0, 0, 0, w, 0, d, p.base)
	b.walls(0, 1, 0, w, 4, d, p.base)
	b.fill(1, 1, 1, w-1, 4, d-1, "air")
	b.box(0, 1, 0, w, 4, d, p.frame, "corners")
	m := w / 2
	floors := int32(1)
	if o.Size == 2 {
		floors = 2
	}
	for k := int32(0); k < floors; k++ {
		y := 5 + k*4
		b.fill(-1, y, -1, w+1, y, d+1, p.floor)
		b.walls(-1, y, -1, w+1, y, d+1, p.trim+"[axis=x]")
		for z := int32(-1); z <= d+1; z++ {
			b.set(-1, y, z, p.trim+"[axis=z]")
			b.set(w+1, y, z, p.trim+"[axis=z]")
		}
		b.walls(-1, y+1, -1, w+1, y+3, d+1, p.wall)
		b.fill(0, y+1, 0, w, y+3, d, "air")
		// timber frame
		for x := int32(-1); x <= w+1; x += 2 {
			if x != m || o.Size == 1 {
				b.fill(x, y+1, d+1, x, y+3, d+1, p.frame)
				b.fill(x, y+1, -1, x, y+3, -1, p.frame)
			}
		}
		for z := int32(-1); z <= d+1; z += 2 {
			b.fill(-1, y+1, z, -1, y+3, z, p.frame)
			b.fill(w+1, y+1, z, w+1, y+3, z, p.frame)
		}
		for x := int32(2); x < w; x += 4 {
			b.window(x, y+2, d+1, "south", 1, 1, p.glass, p.wood, false)
			b.window(x, y+2, -1, "north", 1, 1, p.glass, p.wood, false)
		}
		for z := int32(2); z < d; z += 4 {
			b.set(-1, y+2, z, p.glass)
			b.set(w+1, y+2, z, p.glass)
		}
		// brackets under the overhang
		st, _, _ := family(p.wood)
		for x := int32(0); x <= w; x += 2 {
			if k == 0 {
				b.set(x, y-1, d+1, st+"[facing=north,half=top]")
				b.set(x, y-1, -1, st+"[facing=south,half=top]")
			}
		}
		b.set(m, y+3, d/2, "lantern[hanging=true]")
	}
	b.door(m, 1, d, "south", p.wood, 1)
	b.set(m, 0, d+1, p.base)
	b.set(m-1, 3, d+1, "wall_torch[facing=south]")
	b.set(m+1, 3, d+1, "wall_torch[facing=south]")
	b.window(1+int32(o.Size), 2, d, "south", 2, 2, p.glass, p.wood, false)
	b.window(w-2, 2, d, "south", 2, 2, p.glass, p.wood, false)
	b.window(0, 2, m-1, "west", 2, 2, p.glass, p.wood, false)
	b.window(w, 2, m+1, "east", 2, 2, p.glass, p.wood, false)
	// ladder up through each floor
	for k := int32(0); k < floors; k++ {
		for y := 1 + k*4; y <= 5+k*4; y++ {
			b.set(w-1, y, 1, "ladder[facing=south]")
			if y >= 5+k*4-1 {
				b.set(w-1, y, 0, p.base)
			}
		}
	}
	if floors == 2 {
		b.fill(w-1, 6, 0, w-1, 8, 0, p.frame)
	}
	y := 5 + floors*4
	b.fill(-1, y, -1, w+1, y, d+1, p.floor)
	b.roof("gable", -1, -1, w+1, d+1, y, p.roof, p.wall, "z", 1)
	b.fill(0, y, d/2, w, y, d/2, p.trim+"[axis=x]") // a tie beam for the top lantern to hang from
	b.set(m, y+2, d+1, p.glass)
	b.set(m, y+2, -1, p.glass)
	b.furnish(1, 1, 2, w-2, d-1, p.wood, "red")
	b.fill(w, y+1, 2, w, y+(w+4)/2+1, 2, "bricks")
	b.set(w, y+(w+4)/2+2, 2, "flower_pot")
	b.set(m, 4, d/2, "lantern[hanging=true]")
}

func modernHouse(b *bld, o Opt) {
	c := [][3]string{{"white_concrete", "gray_concrete", "dark_oak"}, {"smooth_quartz", "black_concrete", "spruce"}, {"light_gray_concrete", "cyan_terracotta", "birch"}}[o.Style]
	s := int32(o.Size) * 3
	w, d := 16+s, 10+s
	b.fill(-1, 0, -1, w+1, 0, d+7, "smooth_stone")
	b.fill(0, 0, 0, w, 0, d, c[2]+"_planks")
	// ground floor
	b.walls(0, 1, 0, w, 4, d, c[0])
	b.fill(1, 1, 1, w-1, 4, d-1, "air")
	b.fill(2, 1, d, w/2-1, 3, d, "light_gray_stained_glass_pane")
	b.fill(w/2+4, 1, d, w-2, 3, d, "light_gray_stained_glass_pane")
	b.fill(w, 1, 2, w, 3, d-2, "light_gray_stained_glass_pane")
	b.fill(0, 1, 0, 0, 4, d, c[1])
	b.door(w/2+1, 1, d, "south", c[2], 2)
	// first floor, shifted to overhang the front
	b.fill(-1, 5, -1, w+1, 5, d+1, c[1])
	b.fill(w/3, 5, 2, w+3, 5, d+4, c[0])
	b.walls(w/3, 6, 2, w+3, 9, d+4, c[0])
	b.fill(w/3+1, 6, 3, w+2, 9, d+3, "air")
	b.fill(w/3+1, 5, 3, w+2, 5, d+3, c[2]+"_planks")
	b.fill(w/3+2, 6, d+4, w+1, 8, d+4, "light_gray_stained_glass_pane")
	b.fill(w+3, 6, 4, w+3, 8, d+2, "light_gray_stained_glass_pane")
	b.fill(w/3, 6, 5, w/3, 8, d+1, c[2]+"_planks")
	b.fill(w/3-1, 10, 1, w+4, 10, d+5, c[1])
	b.fill(w/3, 10, 2, w+3, 10, d+4, c[0])
	b.walls(w/3-1, 11, 1, w+4, 11, d+5, "smooth_stone_slab")
	for _, x := range []int32{w/3 + 1, w + 3} {
		b.fill(x, 1, d+4, x, 4, d+4, c[1])
	}
	// roof terrace
	b.box(0, 6, 0, w/3-1, 6, d, "glass_pane", "walls")
	b.fill(w/3, 6, 5, w/3, 7, 6, "air")
	b.fill(w/3, 6, 5, w/3, 6, 5, "air")
	b.door(w/3, 6, 4, "west", c[2], 1)
	b.set(2, 6, 2, "potted_flowering_azalea_bush")
	b.fill(1, 6, d-2, 3, 6, d-2, c[2]+"_slab")
	// stairs inside
	b.climb(w-3, 1, 2, "west", c[2], 2, 5, false)
	b.fill(w-9, 5, 3, w-4, 5, 3, "air")
	b.fill(w-9, 5, 2, w-4, 5, 2, "air")
	b.climb(w-3, 1, 2, "west", c[2], 2, 5, false)
	b.fill(w/3, 5, 2, w-9, 5, 3, c[2]+"_planks")
	b.walls(w/3, 6, 2, w+3, 9, 2, c[0])
	// lights, furniture
	for x := int32(3); x < w; x += 5 {
		b.set(x, 5, d/2, "sea_lantern")
		b.set(x+w/3, 10, d/2+3, "sea_lantern")
	}
	b.fill(2, 1, 1, 6, 1, 1, "smooth_quartz")
	b.set(3, 1, 1, "furnace[facing=south]")
	b.set(5, 1, 1, "water_cauldron[level=3]")
	b.fill(2, 4, 1, 6, 4, 1, c[2]+"_planks")
	b.fill(3, 1, d-4, 5, 1, d-4, "gray_wool")
	b.fill(2, 1, d-3, 6, 1, d-2, "white_carpet")
	b.bed(w, 6, 5, "north", "cyan")
	b.bed(w+1, 6, 5, "north", "cyan")
	b.set(w-1, 6, 4, "bookshelf")
	b.set(w+2, 6, 4, "bookshelf")
	// pool
	b.fill(2, 0, d+2, w/3+2, 0, d+6, "smooth_quartz")
	b.fill(3, -1, d+3, w/3+1, -1, d+5, "light_blue_concrete")
	b.fill(3, 0, d+3, w/3+1, 0, d+5, "water")
	b.tree("oak", w+1, 0, d+7, 0)
	if o.V > 0 { // the first design's stairs came up inside a wall
		b.fill(w-9, 1, 1, w-3, 4, 2, "air")
		b.fill(w/3+1, 5, 2, w-3, 5, 2, c[0])
		b.fill(w/3+1, 5, 3, w-3, 5, 3, c[2]+"_planks")
		b.stairwell(w-3, 1, 4, "west", c[2], 2, 5, "")
		b.fill(w-6, 6, 5, w-3, 6, 5, c[2]+"_fence")
		b.fill(w-3, 6, 3, w-3, 6, 4, c[2]+"_fence")
		// and it had nearly nothing in it
		b.table(w-7, 1, d-3, w-5, d-3, c[2], c[2], true)
		b.sofa(3, 1, d-1, "south", 3, "quartz")
		b.set(w-1, 1, d-1, "smooth_quartz")
		b.set(w-1, 2, d-1, "flowering_azalea_leaves")
		b.set(1, 1, d-1, "smooth_quartz")
		b.set(1, 2, d-1, "azalea_leaves")
		b.wardrobe(w+1, 6, d+3, "south", c[2])
		b.desk(w/3+4, 6, d+3, "south", c[2])
		b.rug(w-1, 6, 7, w+1, 9, "light_gray", "white")
		b.hang(w-1, 10, 6, 0)
		b.hang(w/3+3, 10, 4, 0)
		b.hang(w-6, 5, d-3, 0)
		b.hang(w, 10, d+2, 0)
		b.fill(w/3-1, 6, 1, w/3-1, 6, d-1, "air") // the terrace door opened onto its own railing
	}
}

func logCabin(b *bld, o Opt) {
	wd := []string{"spruce", "oak", "dark_oak"}[o.Style]
	s := int32(o.Size) * 2
	w, d := 9+s, 7+s
	b.fill(0, 0, 0, w, 0, d+3, wd+"_planks")
	b.walls(0, 0, 0, w, 0, d+3, "cobblestone*3|mossy_cobblestone")
	for y := int32(1); y <= 4; y++ {
		b.fill(0, y, 0, w, y, 0, wd+"_log[axis=x]")
		b.fill(0, y, d, w, y, d, wd+"_log[axis=x]")
		b.fill(0, y, 1, 0, y, d-1, wd+"_log[axis=z]")
		b.fill(w, y, 1, w, y, d-1, wd+"_log[axis=z]")
	}
	b.fill(1, 1, 1, w-1, 4, d-1, "air")
	for _, x := range []int32{0, w / 2, w} {
		b.fill(x, 1, d+3, x, 4, d+3, wd+"_fence")
	}
	for x := int32(1); x < w; x++ {
		if x < w/2-1 || x > w/2+2 {
			b.set(x, 1, d+3, wd+"_fence")
		}
	}
	b.set(w/2, 1, d+3, wd+"_fence")
	b.fill(w/2+1, 1, d+3, w/2+1, 1, d+3, "air")
	b.door(w/2+1, 1, d, "south", wd, 1)
	b.set(w/2+1, 0, d+4, wd+"_stairs[facing=north]")
	b.window(2, 2, d, "south", 2, 2, "glass_pane", wd, false)
	b.window(w-1, 2, 0, "north", 2, 2, "glass_pane", wd, false)
	b.window(0, 2, 3, "west", 2, 2, "glass_pane", wd, true)
	b.window(w, 2, d-2, "east", 2, 2, "glass_pane", wd, true)
	b.roof("gable", 0, 0, w, d+3, 5, wd, wd+"_planks", "x", 1)
	b.fill(1, 5, d, w-1, 5, d, wd+"_log[axis=x]")
	b.fill(w+1, 0, 2, w+1, 9+s/2+2, 3, "cobblestone*4|andesite|stone")
	b.set(w+1, 10+s/2+2, 2, "campfire")
	b.furnish(1, 1, 1, w-1, d-1, wd, "brown")
	b.set(w/2, 4, d+2, "lantern[hanging=true]")
	b.set(w/2, 5, d+2, wd+"_log[axis=x]")
	b.set(w/2, 4, d/2, "lantern[hanging=true]")
	b.fill(1, 5, d/2, w-1, 5, d/2, wd+"_log[axis=x]")
	b.fill(-2, 1, 1, -2, 2, 4, wd+"_log[axis=x]")
	b.fill(-1, 1, 1, -1, 1, 4, wd+"_log[axis=x]")
}

func treehouse(b *bld, o Opt) {
	if o.V > 0 {
		greatTreehouse(b, o)
		return
	}
	wd := []string{"jungle", "oak", "dark_oak"}[o.Style]
	h := int32(12 + o.Size*4)
	c := int32(8)
	b.cylinder(8, 0, 8, 1.4, 1.4, float64(h+9), 0, wd+"_log")
	for _, q := range [][2]int32{{2, 0}, {-2, 0}, {0, 2}, {0, -2}} {
		b.set(c+q[0], 0, c+q[1], wd+"_wood")
		b.set(c+q[0], 1, c+q[1], wd+"_wood")
		b.set(c+q[0], h-1, c+q[1], wd+"_wood")
		b.line(c+q[0], h-1, c+q[1], c+q[0]*2, h, c+q[1]*2, wd+"_wood", 1)
	}
	b.disc(8, float64(h), 8, 6, 6, 0, wd+"_planks")
	b.disc(8, float64(h+1), 8, 6, 6, 1, wd+"_fence")
	b.walls(c-3, h+1, c-3, c+3, h+4, c+3, wd+"_planks")
	b.box(c-3, h+1, c-3, c+3, h+4, c+3, "stripped_"+wd+"_log", "corners")
	b.door(c+2, h+1, c+3, "south", wd, 1)
	for _, q := range []int32{c - 2, c} {
		b.set(q, h+2, c+3, "glass_pane")
	}
	b.fill(c-3, h+2, c-1, c-3, h+3, c+1, "glass_pane")
	b.fill(c+3, h+2, c-1, c+3, h+3, c+1, "glass_pane")
	b.roof("hip", c-3, c-3, c+3, c+3, h+5, wd, "", "", 1)
	b.cylinder(8, float64(h+5), 8, 1.4, 1.4, 4, 0, wd+"_log")
	for _, q := range [][4]float64{{8, 11, 8, 6.5}, {3, 8, 4, 4}, {13, 8, 12, 4}, {4, 9, 12, 3.8}, {12, 9, 4, 3.8}} {
		for y := -3.0; y <= 3; y++ {
			for z := -q[3]; z <= q[3]; z++ {
				for x := -q[3]; x <= q[3]; x++ {
					X, Y, Z := int32(q[0]+x), h+int32(q[1]+y), int32(q[2]+z)
					if x*x+z*z+y*y*4 <= q[3]*q[3] && b.get(X, Y, Z) == 0 && b.rnd(X, Y, Z) < .85 {
						b.set(X, Y, Z, wd+"_leaves")
					}
				}
			}
		}
	}
	b.bed(c-2, h+1, c-1, "north", "green")
	b.set(c+2, h+1, c-2, "chest[facing=south]")
	b.set(c-2, h+1, c+2, "crafting_table")
	b.set(c+2, h+4, c+2, "lantern[hanging=true]")
	b.set(c+2, h+5, c+2, wd+"_planks")
	for y := int32(1); y <= h; y++ {
		b.set(c, y, c+2, "ladder[facing=south]")
	}
	b.set(c, h+1, c+2, "air")
	b.fill(c, 1, c+1, c, h, c+1, wd+"_log")
	b.set(c, h-1, c+2, "ladder[facing=south]")
}

// roundTower is a battlemented tower with a floor every five blocks and a ladder inside.
func (b *bld) roundTower(cx, cz, r float64, h int32, p stonePal, cone string, door string) {
	b.cylinder(cx, 0, cz, r, r, float64(h+1), 1, p.wall)
	b.cylinder(cx, 0, cz, r, r, 1, 0, p.wall)
	b.cylinder(cx, 1, cz, r-1, r-1, float64(h), 0, "air")
	x, z, ir := int32(cx), int32(cz), int32(r)
	for y := int32(5); y < h; y += 5 {
		b.disc(cx, float64(y), cz, r-1, r-1, 0, "spruce_planks")
		b.set(x, y-1, z, "lantern[hanging=true]")
	}
	b.disc(cx, float64(h), cz, r+1, r+1, 0, p.trim)
	b.disc(cx, float64(h-1), cz, r+1, r+1, 1, p.wall)
	for _, q := range [][3]int32{{1, 0, 1}, {-1, 0, 3}, {0, 1, 2}, {0, -1, 0}} {
		for y := int32(3); y < h-2; y += 5 {
			b.set(x+q[0]*ir, y, z+q[1]*ir, "iron_bars")
			b.set(x+q[0]*ir, y+1, z+q[1]*ir, "iron_bars")
		}
	}
	for y := int32(1); y <= h; y++ {
		b.set(x-ir+1, y, z, "ladder[facing=east]")
		b.set(x-ir, y, z, strings.Split(p.wall, "*")[0])
	}
	if cone != "" {
		b.cylinder(cx, float64(h+1), cz, r+1, r+1, 3, 1, p.wall)
		b.cylinder(cx, float64(h+1), cz, r, r, 3, 0, "air")
		for _, q := range [][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			b.fill(x+q[0]*(ir+1), h+2, z+q[1]*(ir+1), x+q[0]*(ir+1), h+3, z+q[1]*(ir+1), "air")
		}
		b.cone(cx, float64(h+4), cz, r+2, r*2+3, 1.4, cone)
		b.set(x, h+6+int32(r*2), z, "lightning_rod[facing=up]")
	} else {
		b.battlements(cx, cz, r+1, h+1, p)
	}
	if door != "" {
		q := dirXZ[door]
		b.door(x+q[0]*ir, 1, z+q[1]*ir, door, "spruce", 1)
		b.set(x+q[0]*ir, 3, z+q[1]*ir, strings.Split(p.wall, "*")[0])
	}
}

func (b *bld) battlements(cx, cz, r float64, y int32, p stonePal) {
	b.disc(cx, float64(y), cz, r, r, 1, p.wall)
	for z := int32(cz - r - 1); z <= int32(cz+r+1); z++ {
		for x := int32(cx - r - 1); x <= int32(cx+r+1); x++ {
			if g := b.get(x, y, z); g != 0 && g != b.dig && (x+z)%2 == 0 {
				dx, dz := float64(x)-cx, float64(z)-cz
				if dx*dx+dz*dz > (r-1)*(r-1) {
					b.set(x, y+1, z, p.wall)
				}
			}
		}
	}
}

// curtain is a stretch of castle wall with a walkway, along X or Z.
func (b *bld) curtain(x1, z1, x2, z2, h int32, p stonePal) {
	b.fill(x1, 0, z1, x2, h, z2, p.wall)
	alongX := x2-x1 > z2-z1
	for i := int32(0); i <= max(x2-x1, z2-z1); i++ {
		for _, e := range []int32{0, 1} {
			x, z := x1+i, z1+e*(z2-z1)
			if !alongX {
				x, z = x1+e*(x2-x1), z1+i
			}
			b.set(x, h+1, z, p.wall)
			if i%2 == 0 {
				b.set(x, h+2, z, p.wall)
			}
			if i%6 == 3 {
				b.set(x, h-2, z, p.accent)
			}
		}
		if i%8 == 4 {
			if alongX {
				b.set(x1+i, h+1, (z1+z2)/2, "lantern[hanging=false]")
			} else {
				b.set((x1+x2)/2, h+1, z1+i, "lantern[hanging=false]")
			}
		}
	}
}

func castle(b *bld, o Opt) {
	p := stonePals[o.Style]
	roof := []string{"dark_oak_planks*3|spruce_planks", "warped_planks*4|dark_prismarine", "orange_terracotta*3|terracotta", "red_nether_bricks*3|nether_bricks"}[o.Style]
	s := int32(28 + o.Size*12)
	h := int32(8 + o.Size*2)
	b.fill(1, 0, 1, s-1, 0, s-1, "grass_block*4|coarse_dirt|dirt_path")
	b.curtain(0, 0, s, 2, h, p)
	b.curtain(0, s-2, s, s, h, p)
	b.curtain(0, 0, 2, s, h, p)
	b.curtain(s-2, 0, s, s, h, p)
	for _, c := range [][2]int32{{1, 1}, {s - 1, 1}, {1, s - 1}, {s - 1, s - 1}} {
		door := "south"
		if c[1] > 1 {
			door = "north"
		}
		b.roundTower(float64(c[0]), float64(c[1]), 4, h+6, p, roof, "")
		in := int32(2) // clear of the curtain wall, so it opens into the courtyard
		if c[0] > s/2 {
			in = -2
		}
		b.door(c[0]+in, 1, c[1]+dirXZ[door][1]*3, door, "spruce", 1)
	}
	// gatehouse
	m := s / 2
	b.fill(m-5, 0, s-4, m+5, h+4, s+2, p.wall)
	b.fill(m-1, 1, s-4, m+1, 4, s+2, "air")
	b.set(m-1, 5, s+2, "air")
	b.set(m, 5, s+2, "air")
	b.set(m+1, 5, s+2, "air")
	st, _, _ := family(p.stair)
	for z := s - 4; z <= s+2; z++ {
		b.fill(m-1, 1, z, m+1, 5, z, "air")
		b.set(m-1, 5, z, st+"[facing=west,half=top]")
		b.set(m+1, 5, z, st+"[facing=east,half=top]")
	}
	b.fill(m-1, 4, s+1, m+1, 5, s+1, "iron_bars")
	b.fill(m-1, 0, s-4, m+1, 0, s+7, "stone_bricks*2|cobblestone|gravel")
	for x := m - 5; x <= m+5; x++ {
		for _, z := range []int32{s - 4, s + 2} {
			b.set(x, h+5, z, p.wall)
			if (x-m)%2 != 0 {
				b.set(x, h+6, z, p.wall)
			}
		}
	}
	for z := s - 3; z < s+2; z++ {
		for _, x := range []int32{m - 5, m + 5} {
			b.set(x, h+5, z, p.wall)
			if (z-s)%2 == 0 {
				b.set(x, h+6, z, p.wall)
			}
		}
	}
	for _, x := range []int32{m - 3, m + 3} {
		b.set(x, 4, s+3, "wall_torch[facing=south]")
		b.fill(x, 6, s+3, x, 6, s+3, "red_wall_banner[facing=south]")
	}
	// keep
	k := int32(6 + o.Size*2)
	kh := h + 9
	x1, z1, x2, z2 := m-k, 6-int32(0), m+k, 6+k*3/2
	b.walls(x1, 0, z1, x2, kh, z2, p.wall)
	b.fill(x1, 0, z1, x2, 0, z2, p.trim)
	b.fill(x1+1, 1, z1+1, x2-1, kh, z2-1, "air")
	b.box(x1, 0, z1, x2, kh, z2, p.accent, "corners")
	for y := int32(6); y < kh; y += 6 {
		b.fill(x1+1, y, z1+1, x2-1, y, z2-1, "dark_oak_planks")
		for x := x1 + 3; x < x2; x += 5 {
			b.set(x, y-1, (z1+z2)/2, "lantern[hanging=true]")
		}
	}
	b.fill(x1, kh, z1, x2, kh, z2, p.trim)
	for x := x1; x <= x2; x++ {
		for _, z := range []int32{z1, z2} {
			b.set(x, kh+1, z, p.wall)
			if (x-x1)%2 == 0 {
				b.set(x, kh+2, z, p.wall)
			}
		}
	}
	for z := z1; z <= z2; z++ {
		for _, x := range []int32{x1, x2} {
			b.set(x, kh+1, z, p.wall)
			if (z-z1)%2 == 0 {
				b.set(x, kh+2, z, p.wall)
			}
		}
	}
	for y := int32(3); y < kh-2; y += 6 {
		for x := x1 + 3; x < x2-1; x += 4 {
			if y > 3 || abs(x-m) > 2 {
				b.fill(x, y, z2, x, y+1, z2, "glass_pane")
			}
			b.fill(x, y, z1, x, y+1, z1, "glass_pane")
		}
		for z := z1 + 3; z < z2-1; z += 4 {
			b.fill(x1, y, z, x1, y+1, z, "glass_pane")
			b.fill(x2, y, z, x2, y+1, z, "glass_pane")
		}
	}
	b.door(m, 1, z2, "south", "dark_oak", 2)
	b.fill(m, 1, z1+3, m+1, 1, z2-1, "red_carpet")
	b.fill(m-1, 1, z1+1, m+2, 1, z1+2, p.trim)
	b.set(m, 2, z1+1, st+"[facing=north]")
	b.set(m+1, 2, z1+1, st+"[facing=north]")
	for y := int32(1); y < kh; y++ {
		b.set(x2-1, y, z1+1, "ladder[facing=west]")
	}
	b.set(x2-1, kh, z1+1, "spruce_trapdoor[facing=west,half=top]")
	b.path([][3]int32{{m, 0, z2 + 1}, {m, 0, s - 4}}, "stone_bricks*2|cobblestone|gravel", 3, true)
	b.at(m+k+2, 0, s-13, 0, func() { well(b, Opt{Style: o.Style}) })
}

func watchtower(b *bld, o Opt) {
	p := stonePals[o.Style]
	roof := []string{"dark_oak_planks*3|spruce_planks", "warped_planks", "orange_terracotta*3|terracotta", "red_nether_bricks"}[o.Style]
	r := 4 + float64(o.Size)
	b.roundTower(r+2, r+2, r, int32(14+o.Size*6), p, roof, "south")
}

func castleWall(b *bld, o Opt) {
	b.curtain(0, 0, int32(15+o.Size*16), 2, 8, stonePals[o.Style])
}

func barn(b *bld, o Opt) {
	c := [][2]string{{"red_concrete*6|red_terracotta", "white_concrete"}, {"spruce_planks", "stripped_birch_log"}, {"dark_oak_planks", "white_concrete"}}[o.Style]
	w, d := int32(12+o.Size*2), int32(16+o.Size*6)
	b.fill(0, 0, 0, w, 0, d, "coarse_dirt*3|dirt_path*2|dirt")
	b.walls(0, 0, 0, w, 0, d, "stone_bricks*3|cobblestone")
	b.walls(0, 1, 0, w, 6, d, c[0])
	b.fill(1, 1, 1, w-1, 6, d-1, "air")
	b.box(0, 1, 0, w, 6, d, c[1], "corners")
	b.walls(0, 1, 0, w, 1, d, "stone_bricks*3|cobblestone")
	for z := int32(4); z < d-2; z += 4 {
		b.fill(0, 1, z, 0, 6, z, c[1])
		b.fill(w, 1, z, w, 6, z, c[1])
		b.set(0, 3, z-2, "glass_pane")
		b.set(w, 3, z-2, "glass_pane")
	}
	b.roof("gambrel", 0, 0, w, d, 7, "dark_oak", c[0], "z", 1)
	m := w / 2
	for _, z := range []int32{0, d} {
		b.fill(m-2, 1, z, m+2, 5, z, c[1])
		b.fill(m-1, 1, z, m+1, 4, z, "air")
		b.fill(m-1, 8, z, m+1, 10, z, c[1])
		b.fill(m, 8, z, m, 9, z, "dark_oak_trapdoor[facing=south,open=true]")
	}
	// loft and stalls
	b.fill(1, 6, 1, w-1, 6, d/3, "spruce_planks")
	b.fill(m-3, 7, 2, m+3, 8, d/3-2, "hay_block")
	for y := int32(1); y <= 6; y++ {
		b.set(1, y, d/3-1, "ladder[facing=east]")
	}
	for z := d/3 + 1; z < d-2; z += 4 {
		for _, q := range [][2]int32{{1, 3}, {w - 3, w - 1}} {
			b.fill(q[0], 1, z, q[1], 1, z, "dark_oak_fence")
			b.set(q[0]+1, 1, z+2, "hay_block[axis=x]")
		}
		b.set(m, 6, z, "dark_oak_fence")
		b.fill(1, 7, z, w-1, 7, z, "stripped_oak_log[axis=x]")
		b.set(m, 5, z, "lantern[hanging=true]")
	}
	b.path([][3]int32{{m, 0, d + 1}, {m, 0, d + 4}}, "dirt_path*4|gravel|coarse_dirt", 4, true)
}

func windmill(b *bld, o Opt) {
	p := housePals[o.Style]
	h := int32(12 + o.Size*4)
	c, r := 8.0, 5.0+float64(o.Size)
	for y := int32(0); y <= h; y++ {
		q := r - float64(y)/float64(h)*1.8
		s := p.wall
		if y < 4 {
			s = p.base
		}
		b.disc(c, float64(y), c, q, q, 1, s)
		if y > 0 {
			b.disc(c, float64(y), c, q-1, q-1, 0, "air")
		}
	}
	b.disc(c, 0, c, r, r, 0, p.floor)
	b.disc(c, 6, c, r-2, r-2, 0, p.floor)
	b.disc(c, float64(h), c, r-1, r-1, 0, p.floor)
	st, _, full := family(p.roof)
	_ = st
	b.cone(c, float64(h+1), c, r, r*1.5+1, 1.4, full)
	ci, ri := int32(c), int32(r)
	b.door(ci, 1, ci+ri, "south", p.wood, 1)
	b.set(ci, 3, ci+ri, strings.Split(p.base, "*")[0])
	b.set(ci-ri+1, 8, ci, p.glass)
	b.set(ci+ri-1, 8, ci, p.glass)
	b.set(ci, 5, ci, "lantern[hanging=true]")
	// sails, one block clear of the tower
	z, y := ci+ri+1, h-1
	b.fill(ci, y, ci+ri-3, ci, y, z, p.frame+"[axis=z]")
	l := min(h-3, int32(8+o.Size*2))
	for i := int32(1); i <= l; i++ {
		for _, q := range [][2]int32{{1, 0}, {0, -1}, {-1, 0}, {0, 1}} { // each arm, with its cloth on the same side
			b.set(ci+q[0]*i, y+q[1]*i, z, "stripped_dark_oak_log[axis="+map[bool]string{true: "x", false: "y"}[q[0] != 0]+"]")
			if i > 1 {
				b.set(ci+q[0]*i+q[1], y+q[1]*i-q[0], z, "white_wool")
				b.set(ci+q[0]*i+q[1]*2, y+q[1]*i-q[0]*2, z, "white_wool")
			}
		}
	}
	b.set(ci, y, z, "dark_oak_log[axis=z]")
	b.set(ci, y, z+1, "dark_oak_button[face=wall,facing=south]")
	if o.V > 0 { // a way up, and something to grind
		k := ri - 2
		b.disc(c, 6, c, r-1.6, r-1.6, 0, p.floor)
		b.post(ci, ci-k, 1, h+1, p.frame)
		for y := int32(1); y <= h; y++ {
			b.set(ci, y, ci-k+1, "ladder[facing=south]")
		}
		b.fill(ci, h+1, ci-k, ci, h+1, ci-k, "air")
		b.set(ci-1, 7, ci, "smooth_stone")
		b.set(ci-1, 8, ci, "stripped_dark_oak_log")
		b.set(ci+k-1, 7, ci+1, "hay_block")
		b.set(ci+k-1, 7, ci, "barrel[facing=up]")
		b.set(ci-k+1, 1, ci+1, "barrel[facing=up]")
		b.set(ci-k+1, 1, ci, "hay_block")
		b.set(ci+k-1, 1, ci, "crafting_table")
		b.set(ci+2, h+1, ci+1, "lantern[hanging=false]")
		b.set(ci+1, 7, ci+k-1, "lantern[hanging=false]")
	}
}

func blacksmith(b *bld, o Opt) {
	p := housePals[o.Style]
	b.fill(0, 0, 0, 14, 0, 9, "stone_bricks*3|cobblestone|andesite")
	b.walls(0, 1, 0, 7, 4, 9, p.wall)
	b.fill(1, 1, 1, 6, 4, 8, "air")
	b.walls(0, 1, 0, 7, 1, 9, p.base)
	b.box(0, 1, 0, 7, 4, 9, p.frame, "corners")
	for _, q := range [][2]int32{{14, 0}, {14, 9}, {11, 9}} {
		b.fill(q[0], 1, q[1], q[0], 4, q[1], p.frame)
	}
	b.roof("gable", 0, 0, 14, 9, 5, p.roof, p.wall, "x", 1)
	b.door(3, 1, 9, "south", p.wood, 1)
	b.window(1, 2, 9, "south", 1, 2, p.glass, p.wood, false)
	b.window(5, 2, 9, "south", 1, 2, p.glass, p.wood, false)
	b.window(0, 2, 4, "west", 2, 2, p.glass, p.wood, false)
	b.fill(8, 1, 0, 13, 3, 0, "bricks*3|cobblestone")
	b.fill(10, 1, 1, 12, 1, 2, "stone_bricks")
	b.set(11, 1, 1, "lava")
	b.set(10, 2, 1, "iron_bars")
	b.set(12, 2, 1, "iron_bars")
	b.fill(11, 4, 0, 11, 11, 0, "bricks*3|cobblestone")
	b.set(11, 12, 0, "campfire")
	b.set(9, 1, 5, "anvil[facing=east]")
	b.set(9, 1, 7, "grindstone[face=floor,facing=east]")
	b.set(12, 1, 6, "smithing_table")
	b.set(13, 1, 4, "water_cauldron[level=3]")
	b.set(8, 1, 1, "blast_furnace[facing=south]")
	b.set(8, 1, 3, "chest[facing=east]")
	b.set(11, 4, 5, "lantern[hanging=true]")
	b.fill(8, 5, 5, 13, 5, 5, p.trim+"[axis=x]")
	b.furnish(1, 1, 1, 6, 8, p.wood, "gray")
	b.set(3, 4, 4, "lantern[hanging=true]")
	b.fill(1, 5, 4, 6, 5, 4, p.trim+"[axis=x]")
}

func market(b *bld, o Opt) {
	c := [][2]string{{"red", "white"}, {"blue", "white"}, {"green", "yellow"}, {"orange", "white"}}[o.Style]
	goods := []string{"melon", "pumpkin", "hay_block", "barrel[facing=up]", "composter", "cake", "beehive[facing=south]", "decorated_pot"}
	for n := int32(0); n <= int32(o.Size); n++ {
		x := n * 7
		b.fill(x, 0, 0, x+4, 0, 3, "dirt_path*3|gravel|cobblestone")
		for _, q := range [][2]int32{{0, 0}, {4, 0}, {0, 3}, {4, 3}} {
			b.fill(x+q[0], 1, q[1], x+q[0], 3, q[1], "spruce_fence")
		}
		for i := int32(-1); i <= 5; i++ {
			k := c[(i+1)%2]
			b.set(x+i, 4, 4, k+"_wool")
			b.fill(x+i, 4, 0, x+i, 4, 3, k+"_wool")
			b.fill(x+i, 5, 1, x+i, 5, 2, k+"_carpet")
			b.set(x+i, 4, -1, k+"_wool")
		}
		for i := int32(1); i <= 3; i++ {
			b.set(x+i, 1, 3, "spruce_trapdoor[facing=south,half=top]|barrel[facing=south]")
			b.set(x+i, 1, 3, "barrel[facing=south]")
			b.set(x+i, 2, 3, []string{"potted_poppy", "candle[candles=3,lit=false]", "red_carpet", "potted_cactus", "lantern[hanging=false]"}[(i+n*2)%5])
			b.set(x+i, 1, 0, goods[int(i+n*3)%len(goods)])
		}
		b.set(x+2, 3, 2, "lantern[hanging=true]")
	}
}

func well(b *bld, o Opt) {
	p := stonePals[o.Style%len(stonePals)]
	b.fill(0, 0, 0, 6, 0, 6, "cobblestone|gravel|stone_bricks")
	b.fill(1, -2, 1, 5, 0, 5, p.wall)
	b.fill(2, -1, 2, 4, 0, 4, "water")
	b.walls(1, 1, 1, 5, 1, 5, p.wall)
	b.fill(2, 1, 2, 4, 1, 4, "air")
	for _, q := range [][2]int32{{1, 1}, {5, 1}, {1, 5}, {5, 5}} {
		b.fill(q[0], 2, q[1], q[0], 4, q[1], "spruce_fence")
	}
	b.roof("hip", 1, 1, 5, 5, 5, "spruce", "", "", 1)
	b.fill(1, 5, 3, 5, 5, 3, "stripped_spruce_log[axis=x]")
	b.fill(3, 3, 3, 3, 4, 3, "iron_chain[axis=y]")
	b.set(3, 2, 3, "cauldron")
}

func chapel(b *bld, o Opt) {
	p := stonePals[o.Style]
	w, d := int32(10), int32(18+o.Size*6)
	b.fill(0, 0, 0, w, 0, d, p.trim)
	b.walls(0, 1, 0, w, 7, d, p.wall)
	b.fill(1, 1, 1, w-1, 7, d-1, "air")
	b.box(0, 1, 0, w, 7, d, p.accent, "corners")
	glass := []string{"red_stained_glass_pane", "yellow_stained_glass_pane", "blue_stained_glass_pane", "lime_stained_glass_pane", "purple_stained_glass_pane"}
	for i, z := 0, int32(3); z < d-2; i, z = i+1, z+4 {
		for y := int32(2); y <= 5; y++ {
			b.set(0, y, z, glass[(i+int(y))%5])
			b.set(w, y, z, glass[(i+int(y)+2)%5])
			b.set(0, y, z+1, glass[(i+int(y)+1)%5])
			b.set(w, y, z+1, glass[(i+int(y)+3)%5])
		}
		for _, x := range []int32{-1, w + 1} {
			b.fill(x, 0, z+2, x, 4, z+2, p.wall)
			b.set(x, 5, z+2, p.slab)
		}
	}
	b.roof("steep", 0, 0, w, d, 8, "deepslate_tile", p.wall, "z", 1)
	// tower at the front
	tx, tz := w/2-3, d
	b.walls(tx, 0, tz, tx+6, 20, tz+6, p.wall)
	b.fill(tx+1, 1, tz+1, tx+5, 20, tz+5, "air")
	b.fill(tx, 0, tz, tx+6, 0, tz+6, p.trim)
	b.box(tx, 1, tz, tx+6, 20, tz+6, p.accent, "corners")
	b.fill(tx+1, 15, tz+1, tx+5, 15, tz+5, "spruce_planks")
	for _, q := range [][4]int32{{2, 0, 4, 0}, {2, 6, 4, 6}, {0, 2, 0, 4}, {6, 2, 6, 4}} {
		b.fill(tx+q[0], 16, tz+q[1], tx+q[2], 18, tz+q[3], "air")
	}
	b.set(tx+3, 19, tz+3, "bell[attachment=ceiling,facing=south]")
	b.fill(tx, 20, tz, tx+6, 20, tz+6, p.trim)
	b.roof("hip", tx, tz, tx+6, tz+6, 21, "deepslate_tile", "", "", 1)
	b.fill(tx+3, 25, tz+3, tx+3, 30, tz+3, "deepslate_tile_wall")
	b.fill(w/2-1, 1, d, w/2+1, 4, d, "air")
	b.door(w/2, 1, tz+6, "south", "dark_oak", 1)
	b.fill(w/2, 5, tz+6, w/2, 7, tz+6, "light_blue_stained_glass_pane")
	b.set(tx+3, 14, tz+3, "lantern[hanging=true]")
	b.fill(w/2, 1, 4, w/2, 1, d+5, "red_carpet")
	for z := int32(6); z < d-1; z += 2 {
		b.fill(2, 1, z, w/2-1, 1, z, "spruce_stairs[facing=south]")
		b.fill(w/2+1, 1, z, w-2, 1, z, "spruce_stairs[facing=south]")
	}
	b.fill(w/2-2, 1, 1, w/2+2, 1, 2, p.trim)
	b.set(w/2, 2, 1, "enchanting_table")
	b.set(w/2-2, 2, 1, "candle[candles=4,lit=true]")
	b.set(w/2+2, 2, 1, "candle[candles=4,lit=true]")
	b.fill(w/2-1, 3, 0, w/2+1, 6, 0, "light_blue_stained_glass_pane")
	for z := int32(4); z < d; z += 5 {
		b.fill(w/2, 8, z, w/2, 9, z, "iron_chain[axis=y]")
		b.set(w/2, 7, z, "lantern[hanging=true]")
		b.fill(1, 10, z, w-1, 10, z, "stripped_dark_oak_log[axis=x]")
	}
}

func cropField(b *bld, o Opt) {
	w, d := int32(12+o.Size*8), int32(12+o.Size*8)
	crops := []string{"wheat[age=7]", "carrots[age=7]", "potatoes[age=7]", "beetroots[age=3]"}
	b.walls(0, 0, 0, w, 0, d, "coarse_dirt*2|dirt_path")
	b.walls(0, 1, 0, w, 1, d, "oak_fence")
	for x := int32(1); x < w; x++ {
		for z := int32(1); z < d; z++ {
			if (z-1)%8 == 4 && x > 1 && x < w-1 {
				b.set(x, -1, z, "dirt")
				b.set(x, 0, z, "water")
				continue
			}
			b.set(x, 0, z, "farmland[moisture=7]")
			b.set(x, 1, z, crops[(o.Style+int(x-1)/5)%4])
		}
	}
	for x := int32(6); x < w; x += 8 {
		b.set(x, 1, d, "oak_fence")
		b.set(x, 2, d, "lantern[hanging=false]")
	}
	b.set(w/2, 1, d, "oak_fence_gate[facing=south]")
	c := w/2 + 2
	b.set(c, 0, 2, "coarse_dirt")
	b.set(c, 1, 2, "oak_fence")
	b.set(c, 2, 2, "hay_block")
	b.set(c-1, 2, 2, "oak_fence")
	b.set(c+1, 2, 2, "oak_fence")
	b.set(c, 3, 2, "carved_pumpkin[facing=south]")
}

func animalPen(b *bld, o Opt) {
	wd := []string{"oak", "spruce", "dark_oak"}[o.Style]
	w, d := int32(12+o.Size*6), int32(10+o.Size*4)
	b.fill(1, 0, 1, w-1, 0, d-1, "grass_block*5|coarse_dirt|podzol")
	b.walls(0, 1, 0, w, 1, d, wd+"_fence")
	for x := int32(0); x <= w; x += 4 {
		b.fill(x, 1, d, x, 2, d, wd+"_log")
		b.fill(x, 1, 0, x, 2, 0, wd+"_log")
	}
	b.set(w/2+1, 1, d, wd+"_fence_gate[facing=south]")
	b.fill(1, 1, 1, 5, 3, 1, wd+"_planks")
	b.fill(1, 1, 1, 1, 3, 4, wd+"_planks")
	b.fill(5, 1, 4, 5, 3, 4, wd+"_log")
	b.fill(0, 4, 0, 6, 4, 5, wd+"_slab[type=bottom]")
	b.fill(1, 4, 1, 5, 4, 4, wd+"_planks")
	b.fill(1, 5, 1, 5, 5, 3, wd+"_slab[type=bottom]")
	b.fill(2, 1, 2, 3, 1, 2, "hay_block")
	b.set(4, 2, 2, "wall_torch[facing=south]")
	b.fill(w-4, 0, 2, w-2, 0, 3, "water")
	b.fill(w-4, -1, 2, w-2, -1, 3, "clay")
	b.scatter(6, 2, w-1, d-1, "short_grass*6|dandelion", .2)
}

func lighthouse(b *bld, o Opt) {
	c := [][2]string{{"white_concrete", "red_concrete"}, {"white_concrete", "blue_concrete"}, {"smooth_sandstone", "orange_terracotta"}}[o.Style]
	h := int32(24 + o.Size*8)
	r := 5.0 + float64(o.Size)
	m := r + 3
	b.disc(m, 0, m, r+2.6, r+2.6, 0, "stone*2|andesite|cobblestone")
	b.disc(m, 1, m, r+1.4, r+1.4, 0, "stone_bricks*3|andesite")
	b.disc(m, 1, m, r-1, r-1, 0, "spruce_planks")
	for y := int32(2); y <= h; y++ {
		q := r - float64(y)/float64(h)*2
		b.disc(m, float64(y), m, q, q, 1, c[(y-2)/5%2])
		b.disc(m, float64(y), m, q-1, q-1, 0, "air")
	}
	q := r - 2
	mi, qi := int32(m), int32(math.Round(q))
	for y := int32(6); y < h; y += 6 {
		b.disc(m, float64(y), m, q-1, q-1, 0, "spruce_planks")
		b.set(mi+1, y-1, mi, "lantern[hanging=true]")
	}
	b.disc(m, float64(h+1), m, q+2, q+2, 0, "polished_andesite")
	b.disc(m, float64(h+2), m, q+2, q+2, 1, "iron_bars")
	b.cylinder(m, float64(h+2), m, q-.6, q-.6, 4, 1, "glass")
	b.cylinder(m, float64(h+2), m, 1, 1, 3, 0, "sea_lantern")
	b.set(mi, h+5, mi, "shroomlight")
	b.disc(m, float64(h+6), m, q+.4, q+.4, 0, c[1])
	b.cone(m, float64(h+7), m, q, q+1, 0, c[1])
	b.set(mi, h+8+qi, mi, "lightning_rod[facing=up]")
	ri := int32(r)
	b.fill(mi, 2, mi+ri-1, mi, 3, mi+ri+1, "air")
	b.door(mi, 2, mi+ri, "south", "spruce", 1)
	b.set(mi, 1, mi+ri+2, "stone_brick_stairs[facing=north]")
	b.set(mi, 4, mi+ri, c[0])
	for y := int32(2); y <= h+1; y++ {
		b.set(mi, y, mi-1, "ladder[facing=south]")
		b.set(mi, y, mi-2, "spruce_log")
	}
	b.set(mi, h+2, mi-1, "air")
}

func pyramid(b *bld, o Opt) {
	c := [][3]string{{"sandstone*8|smooth_sandstone*2|cut_sandstone", "chiseled_sandstone", "gold_block"}, {"red_sandstone*8|smooth_red_sandstone*2", "chiseled_red_sandstone", "gold_block"}, {"mossy_cobblestone*3|stone_bricks*4|mossy_stone_bricks*3", "chiseled_stone_bricks", "emerald_block"}}[o.Style]
	n := int32(20 + o.Size*12)
	if o.Style == 2 { // stepped, with stairs up the front
		for y, i := int32(0), int32(0); n-2*i > 6; y, i = y+3, i+3 {
			b.fill(i, y, i, n-i, y+2, n-i, c[0])
			b.walls(i, y+2, i, n-i, y+2, n-i, "chiseled_stone_bricks|stone_bricks*3")
		}
		t := (n - 6) / 6 * 3
		m := n / 2
		b.climb(m-2, 1, n+1, "north", "stone_bricks", 5, t+3, true)
		b.walls(m-3, t+3, m-3, m+3, t+7, m+3, c[0])
		b.fill(m-1, t+3, m+3, m+1, t+5, m+3, "air")
		b.fill(m-4, t+8, m-4, m+4, t+8, m+4, "stone_bricks")
		b.fill(m-2, t+9, m-2, m+2, t+9, m+2, "mossy_stone_bricks")
		b.set(m, t+3, m, c[2])
		b.set(m-2, t+4, m, "wall_torch[facing=east]")
		return
	}
	for y := int32(0); y <= n/2; y++ {
		b.walls(y, y, y, n-y, y, n-y, c[0])
		b.walls(y+1, y, y+1, max(y+1, n-y-1), y, max(y+1, n-y-1), c[0])
	}
	b.fill(1, 0, 1, n-1, 0, n-1, c[0])
	m := n / 2
	b.set(m, m, m, c[2])
	b.set(m, m-1, m, c[2])
	b.fill(m-3, 0, n-6, m+3, 6, n, c[0])
	b.fill(m-1, 1, n-7, m+1, 4, n, "air")
	for _, x := range []int32{m - 3, m + 3} {
		b.fill(x, 1, n+1, x, 5, n+1, c[1])
		b.set(x, 6, n+1, "lantern[hanging=false]")
	}
	b.fill(m-4, 1, m-4, m+4, 1, m+4, c[1])
	b.fill(m-3, 1, m-3, m+3, 1, m+3, "smooth_sandstone")
	b.fill(m-1, 2, m-2, m+1, 2, m, "chiseled_sandstone")
	b.set(m, 3, m-1, "gold_block")
	for _, q := range [][2]int32{{-4, -4}, {4, -4}, {-4, 4}, {4, 4}} {
		b.fill(m+q[0], 2, m+q[1], m+q[0], 5, m+q[1], c[1])
		b.set(m+q[0], 6, m+q[1], "lantern[hanging=false]")
		b.set(m+q[0]/2, 2, m+q[1]/2, "chest[facing=south]")
	}
}

func pagodaFloors(b *bld, m, r, tiers int32, c [3]string) {
	for t := int32(0); t < tiers; t++ {
		q, y, d := r-2-t, 2+t*7, 1-2*(t%2) // d is the corner: north-west, then south-east
		if t+1 < tiers {
			k, f := d*(q-2), map[int32]string{1: "east", -1: "west"}[d]
			for h := y; h <= y+7; h++ {
				if h < y+4 {
					b.set(m-k-d, h, m-k, c[2])
				}
				b.set(m-k, h, m-k, "ladder[facing="+f+"]")
			}
		}
		e := q - 1
		if q > 4 {
			for _, p := range [][2]int32{{-1, 1}, {1, -1}, {-1, -1}, {1, 1}} {
				g := e - 1 - b2(p[0] == p[1])
				b.set(m+p[0]*g, y+3, m+p[1]*g, "lantern[hanging=true]")
			}
		}
		switch t % 4 {
		case 0: // a shrine
			b.fill(m-1, y, m-e, m+1, y, m-e, c[0]+"_slab[type=top]")
			b.set(m, y+1, m-e, "gold_block")
			b.set(m-1, y+1, m-e, "candle[candles=3,lit=true]")
			b.set(m+1, y+1, m-e, "candle[candles=3,lit=true]")
			b.rug(m-1, y, m-e+2, m+1, m+e-2, "red", "orange")
			b.set(m-e, y, m+e, "decorated_pot[facing=north]")
			b.set(m+e, y, m-e, "terracotta")
			b.set(m+e, y+1, m-e, "azalea_leaves")
		case 1: // tea
			b.fill(m-1, y, m, m+1, y, m, c[0]+"_slab")
			for x := m - 1; x <= m+1; x++ {
				b.set(x, y, m-1, "red_carpet")
				b.set(x, y, m+1, "red_carpet")
			}
			b.shelves(m-1, y, m-e, "north", 3, 2, c[0])
		case 2: // study
			b.desk(m-1, y, m-e, "north", c[0])
			b.rug(m-1, y, m, m+1, m+1, "blue", "white")
		case 3:
			b.rug(m-1, y, m-1, m+1, m+1, "yellow", "red")
			b.set(m-e, y, m+e, "decorated_pot[facing=east]")
		}
	}
}

func pagoda(b *bld, o Opt) {
	c := [][3]string{{"cherry", "white_concrete", "red_concrete"}, {"crimson", "white_terracotta", "stripped_crimson_stem"}, {"dark_oak", "bamboo_mosaic", "stripped_dark_oak_log"}}[o.Style]
	roof := []string{"dark_prismarine", "deepslate_tile", "warped"}[o.Style]
	tiers := int32(3 + o.Size)
	r := 5 + tiers
	m := r + 2
	b.fill(m-r-1, 0, m-r-1, m+r+1, 0, m+r+1, "stone_bricks*3|andesite")
	b.fill(m-r, 1, m-r, m+r, 1, m+r, "polished_andesite")
	b.climb(m-1, 1, m+r+1, "north", "stone_bricks", 3, 1, true)
	y := int32(1)
	for t := int32(0); t < tiers; t++ {
		q := r - 2 - t
		b.walls(m-q, y+1, m-q, m+q, y+4, m+q, c[1])
		b.fill(m-q+1, y+1, m-q+1, m+q-1, y+4, m+q-1, "air")
		for x := -q; x <= q; x += 2 {
			if q%2 == 0 || x != 0 {
				for _, p := range [][2]int32{{x, q}, {x, -q}, {q, x}, {-q, x}} {
					b.fill(m+p[0], y+1, m+p[1], m+p[0], y+4, m+p[1], c[2])
				}
			}
		}
		for _, p := range [][2]int32{{q, 1}, {-q, 1}, {1, -q}} {
			b.set(m+p[0], y+2, m+p[1], "white_stained_glass_pane")
			b.set(m+p[0], y+3, m+p[1], "white_stained_glass_pane")
		}
		b.set(m, y+4, m, "lantern[hanging=true]")
		b.fill(m-q, y+5, m-q, m+q, y+5, m+q, c[0]+"_planks")
		// flared eaves
		st, sl, full := family(roof)
		e := q + 3
		for k := int32(0); k < 3; k++ {
			a := e - k
			for x := -a; x <= a; x++ {
				b.set(m+x, y+5+k, m-a, st+"[facing=south]")
				b.set(m+x, y+5+k, m+a, st+"[facing=north]")
				b.set(m-a, y+5+k, m+x, st+"[facing=east]")
				b.set(m+a, y+5+k, m+x, st+"[facing=west]")
			}
			if k == 0 {
				for _, p := range [][2]int32{{-a, -a}, {a, -a}, {-a, a}, {a, a}} {
					b.set(m+p[0], y+5, m+p[1], full)
					b.set(m+p[0], y+6, m+p[1], sl)
					b.set(m+p[0], y+4, m+p[1], "lantern[hanging=true]")
				}
			}
		}
		b.fill(m-q+1, y+6, m-q+1, m+q-1, y+7, m+q-1, full)
		y += 7
	}
	b.roof("hip", m-3, m-3, m+3, m+3, y+1, roof, "", "", 0)
	b.fill(m, y+4, m, m, y+8, m, "gold_block")
	if o.V > 0 { // ladders in opposite corners, and a use for every floor
		pagodaFloors(b, m, r, tiers, c)
		b.fill(m-1, y+1, m-1, m+1, y+1, m+1, c[0]+"_planks")
	}
	b.set(m, y+9, m, "lightning_rod[facing=up]")
	b.door(m, 2, m+r-2, "south", c[0], 1)
	b.fill(m-1, 2, m+r-2, m-1, 5, m+r-2, c[2])
	b.fill(m+1, 2, m+r-2, m+1, 5, m+r-2, c[2])
}

func arena(b *bld, o Opt) {
	p := stonePals[o.Style]
	r := float64(16 + o.Size*6)
	c := r + 7
	b.disc(c, 0, c, r+6, r+6, 0, p.wall)
	b.disc(c, 0, c, r, r, 0, "sand*9|sandstone|gravel*.4")
	st, _, _ := family(p.stair)
	_ = st
	for k := 0.0; k < 5; k++ {
		b.cylinder(c, 1, c, r+k+1, r+k+1, 3+k, 1, p.wall)
		b.disc(c, 4+k-1, c, r+k+1, r+k+1, 1, p.slab)
	}
	b.cylinder(c, 1, c, r+6, r+6, 11, 1, p.wall)
	b.disc(c, 12, c, r+6, r+6, 1, p.trim)
	b.disc(c, 4, c, r+1, r+1, 1, "iron_bars")
	n := int(2 * math.Pi * (r + 6) / 5)
	for i := 0; i < n; i++ {
		a := 2 * math.Pi * float64(i) / float64(n)
		x, z := int32(math.Round(c+math.Cos(a)*(r+6))), int32(math.Round(c+math.Sin(a)*(r+6)))
		b.fill(x, 6, z, x, 9, z, "air")
		b.fill(x, 1, z, x, 3, z, "air")
		if i%2 == 0 && b.get(x, 12, z) != 0 {
			b.set(x, 13, z, "lantern[hanging=false]")
		}
	}
	ci, ri := int32(c), int32(r)
	for _, d := range []int32{-1, 1} {
		z := ci + d*(ri+3)
		b.fill(ci-1, 1, z-4, ci+1, 4, z+4, "air")
		b.fill(ci-2, 1, z-3, ci-2, 5, z+3, p.wall)
		b.fill(ci+2, 1, z-3, ci+2, 5, z+3, p.wall)
		b.fill(ci-2, 5, z-3, ci+2, 5, z+3, p.wall)
		b.fill(ci-1, 4, ci+d*(ri+1), ci+1, 4, ci+d*(ri+1), "iron_bars")
	}
	for _, q := range [][2]int32{{-6, -6}, {6, -6}, {-6, 6}, {6, 6}} {
		b.fill(ci+q[0], 1, ci+q[1], ci+q[0]+1, 3, ci+q[1]+1, p.wall)
		b.set(ci+q[0], 4, ci+q[1], "lantern[hanging=false]")
	}
}

func bridge(b *bld, o Opt) {
	p := stonePals[o.Style]
	n := int32(28 + o.Size*16)
	st, _, _ := family(p.stair)
	rise := 5 + float64(o.Size)*2
	deck := func(x int32) int32 {
		t := float64(x)/float64(n)*2 - 1
		return int32(math.Round((1 - t*t) * rise))
	}
	wall := strings.Replace(p.slab, "_slab", "_wall", 1)
	for x := int32(0); x <= n; x++ {
		y := deck(x)
		t := math.Abs(float64(x)/float64(n)*2-1) / .66
		open := int32(0)
		if t < 1 {
			open = min(y-1, 1+int32(math.Round((rise-1.6)*math.Sqrt(1-t*t))))
		}
		b.fill(x, open, 0, x, y, 6, p.wall)
		if open > 0 && deck(x) > 1 {
			b.set(x, open, 0, p.trim)
			b.set(x, open, 6, p.trim)
		}
		b.fill(x, y, 1, x, y, 5, "polished_andesite*2|andesite|stone_bricks")
		top := y
		if x > 0 && deck(x-1) < y {
			b.fill(x, y, 1, x, y, 5, st+"[facing=east]")
		}
		if x < n && deck(x+1) < y {
			b.fill(x, y, 1, x, y, 5, st+"[facing=west]")
		}
		for _, z := range []int32{0, 6} {
			b.set(x, top+1, z, wall)
			if x%8 == 4 || x == 0 || x == n {
				b.set(x, top+1, z, p.accent)
				b.set(x, top+2, z, "lantern[hanging=false]")
			}
		}
	}
}

func ship(b *bld, o Opt) {
	c := [][3]string{{"dark_oak", "spruce", "white_wool"}, {"spruce", "oak", "black_wool"}, {"mangrove", "dark_oak", "red_wool*3|white_wool"}}[o.Style]
	l := int32(30 + o.Size*10)
	half := func(x int32, y int32) float64 { // how wide the hull is at a point
		t := float64(x) / float64(l)
		w := 5.2 * math.Pow(math.Sin(math.Pi*min(1, .12+t*.62)), .8)
		if t > .7 {
			w *= math.Sqrt(max(0, 1-math.Pow((t-.7)/.3, 2)))
		}
		return w * (.45 + .55*min(1, float64(y)/4))
	}
	m := int32(7)
	for x := int32(0); x <= l; x++ {
		up := int32(5)
		if x < l/5 {
			up = 8
		} else if x > l*5/6 {
			up = 7
		}
		for y := int32(0); y <= up; y++ {
			w := int32(math.Round(half(x, min(y, 4))))
			for z := -w; z <= w; z++ {
				edge := abs(z) == w || y == 0 || int32(math.Round(half(x+1, min(y, 4)))) < abs(z) || x == 0 || x == l
				s := c[0] + "_planks"
				if y == 3 {
					s = "stripped_" + c[1] + "_log[axis=x]"
				}
				if edge {
					b.set(x, y, m+z, s)
				} else if y == up-1 || y == 4 {
					b.set(x, y, m+z, c[1]+"_planks")
				} else {
					b.set(x, y, m+z, "air")
				}
			}
			if y == up {
				b.set(x, y+1, m-w, c[0]+"_fence")
				b.set(x, y+1, m+w, c[0]+"_fence")
			}
		}
	}
	for i, x := range []int32{l * 3 / 10, l * 6 / 10} {
		h := int32(25 + o.Size*4 - i*3)
		b.fill(x, 1, m, x, h, m, "stripped_"+c[0]+"_log")
		for k, y := range []int32{h - 7, h - 1} {
			w := int32(7 - k*2 + o.Size)
			b.fill(x, y, m-w, x, y, m+w, "stripped_"+c[1]+"_log[axis=z]")
			dn := int32(8 - k*3)
			for s := int32(1); s <= dn && y-s > 6; s++ {
				bulge := int32(1)
				if s == 1 || s == dn {
					bulge = 0
				}
				b.fill(x+bulge+0, y-s, m-w+1, x+bulge, y-s, m+w-1, c[2])
			}
			b.fill(x, y-dn, m, x, y-1, m, "stripped_"+c[0]+"_log")
		}
		b.disc(float64(x), float64(h-7), float64(m), 1.4, 1.4, 0, c[1]+"_planks")
		b.set(x, h+1, m, c[0]+"_fence")
		b.fill(x+1, h+1, m, x+3, h+1, m, c[2])
	}
	for i := int32(0); i < 7; i++ {
		b.set(l+i, 6+i/2, m, "stripped_"+c[0]+"_log[axis=x]")
	}
	b.walls(1, 5, m-2, l/6, 6, m+2, c[0]+"_planks")
	b.fill(2, 5, m-1, l/6-1, 6, m+1, "air")
	b.door(l/6, 5, m, "east", c[1], 1)
	b.set(0, 6, m-1, "yellow_stained_glass_pane")
	b.set(0, 6, m+1, "yellow_stained_glass_pane")
	b.set(0, 10, m, "lantern[hanging=false]")
	b.set(0, 9, m, c[0]+"_planks")
	b.set(l/5+2, 5, m-2, "chest[facing=south]")
	b.set(l/2, 5, m, "barrel[facing=up]")
	b.set(l/2, 6, m, "lantern[hanging=false]")
	b.set(l/2+1, 5, m, "barrel[facing=up]")
}

func fountain(b *bld, o Opt) {
	p := stonePals[o.Style]
	r := float64(5 + o.Size*2)
	c := r + 1
	b.disc(c, 0, c, r+1, r+1, 0, p.trim)
	b.disc(c, 1, c, r, r, 1, p.wall)
	b.disc(c, 0, c, r-1, r-1, 0, "sea_lantern|"+p.trim+"*5")
	b.disc(c, 1, c, r-1, r-1, 0, "water")
	ci := int32(c)
	b.cylinder(c, 1, c, 1, 1, 3, 0, p.accent)
	b.disc(c, 4, c, 2.4, 2.4, 0, p.wall)
	b.disc(c, 5, c, 2.4, 2.4, 1, p.slab)
	b.disc(c, 5, c, 1.4, 1.4, 0, "water")
	h := int32(6 + o.Size)
	b.fill(ci, 5, ci, ci, h, ci, p.accent)
	b.set(ci, h+1, ci, "water")
	for _, q := range [][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		b.set(ci+q[0]*int32(r), 2, ci+q[1]*int32(r), "lantern[hanging=false]")
	}
}

func balloon(b *bld, o Opt) {
	c := [][2]string{{"red", "yellow"}, {"blue", "white"}, {"orange", "purple"}, {"lime", "cyan"}}[o.Style]
	r := 7.0 + float64(o.Size)*2
	m, y := r+1, 14.0+r
	for dy := -r - 3; dy <= r; dy++ {
		q := math.Sqrt(max(0, r*r-dy*dy))
		if dy < -2 {
			q = (r + 3 + dy) / (r + 1) * math.Sqrt(r*r-4) * .98
			q = max(q, 1.6)
		}
		for z := -r; z <= r; z++ {
			for x := -r; x <= r; x++ {
				k := math.Hypot(x, z)
				if k <= q+.35 && (k > q-.8 || dy > r-1.5) {
					a := int(math.Floor((math.Atan2(z, x)/math.Pi+1)*6)) % 2
					b.set(int32(m+x), int32(y+dy), int32(m+z), c[a]+"_wool")
				}
			}
		}
	}
	mi := int32(m)
	b.fill(mi-2, 4, mi-2, mi+2, 4, mi+2, "spruce_planks")
	b.walls(mi-2, 5, mi-2, mi+2, 5, mi+2, "stripped_spruce_log")
	b.fill(mi-1, 5, mi-1, mi+1, 5, mi+1, "air")
	for _, q := range [][2]int32{{-2, -2}, {2, -2}, {-2, 2}, {2, 2}} {
		b.fill(mi+q[0], 6, mi+q[1], mi+q[0], int32(y-r)+1, mi+q[1], "iron_chain[axis=y]")
		b.fill(mi+q[0], 6, mi+q[1], mi+q[0], 6, mi+q[1], "spruce_fence")
	}
	b.set(mi, int32(y-r)-2, mi, "campfire")
	b.fill(mi, 6, mi, mi, int32(y-r)-3, mi, "iron_chain[axis=y]")
	for h := int32(1); h <= 5; h++ {
		b.set(mi, h, mi+3, "ladder[facing=south]")
		b.set(mi, h, mi+2, "stripped_spruce_log")
	}
}

func skyIsland(b *bld, o Opt) {
	bi := []string{"meadow", "cherry_grove", "jungle", "snowy_taiga"}[o.Style]
	r := 13.0 + float64(o.Size)*5
	c := r + 2
	y0 := 26.0
	top := map[string]string{"snowy_taiga": "snow_block"}[bi]
	if top == "" {
		top = "grass_block"
	}
	for z := -r; z <= r; z++ {
		for x := -r; x <= r; x++ {
			k := math.Hypot(x, z)/r + (b.noise(x, z, 7, 3)-.5)*.35
			if k > 1 {
				continue
			}
			h := math.Round((1 - k) * 3.4 * b.noise(x, z, 9, 5) * 2)
			dn := math.Round(math.Pow(1-k, .75)*r*1.05 + b.noise(x, z, 4, 9)*4*(1-k))
			X, Z := int32(c+x), int32(c+z)
			for y := -dn; y < h; y++ {
				s := "stone*6|andesite|cobblestone|mossy_cobblestone*.5"
				if y > h-4 {
					s = "dirt"
				}
				b.set(X, int32(y0+y), Z, s)
			}
			b.set(X, int32(y0+h), Z, top)
		}
	}
	ci := int32(c)
	put := func(k string, dx, dz, s int32) {
		if y, ok := b.surface(ci+dx, ci+dz); ok {
			b.tree(k, ci+dx, y, ci+dz, s)
		}
	}
	kind := map[string]string{"meadow": "oak", "cherry_grove": "cherry", "jungle": "jungle", "snowy_taiga": "snowy_spruce"}[bi]
	put(kind, 0, 0, 1)
	put(kind, int32(r*.55), int32(r*.2), 0)
	put(kind, -int32(r*.5), int32(r*.4), 0)
	for z := int32(0); z <= int32(2*c); z++ {
		for x := int32(0); x <= int32(2*c); x++ {
			if _, land := b.surface(x, z); !land {
				dx, dz := turnXZ(x, z, b.rot)
				b.reserve[[2]int32{b.ox + dx, b.oz + dz}] = true
			}
		}
	}
	b.scatter(0, 0, int32(2*c), int32(2*c), findBiome(bi).plants, .3)
	// a waterfall off the front edge
	for dz := int32(r); dz > 2; dz-- {
		if y, ok := b.surface(ci-3, ci+dz); ok && y >= int32(y0)-2 {
			b.set(ci-3, y, ci+dz, "water")
			b.set(ci-3, y, ci+dz-1, "water")
			break
		}
	}
	for y := int32(1); y < int32(y0); y++ {
		b.set(ci+2, y, ci+2, "iron_chain[axis=y]")
	}
}

func treePreset(kinds []string) func(*bld, Opt) {
	return func(b *bld, o Opt) { b.tree(kinds[o.Style], 7, 0, 7, int32(o.Size)) }
}

func boulders(b *bld, o Opt) {
	s := []string{"stone*3|andesite*2|cobblestone|mossy_cobblestone", "sandstone*3|smooth_sandstone", "blackstone*3|basalt|magma_block*.4", "packed_ice*3|blue_ice|snow_block"}[o.Style]
	k := 1 + float64(o.Size)*.55
	b.ball(6*k, 0, 6*k, 3.4*k, 3*k, 2.8*k, 0, false, s)
	b.ball(10*k, 0, 8*k, 2*k, 1.6*k, 2.2*k, 0, false, s)
	b.ball(4*k, 0, 9.5*k, 1.5*k, 1.2*k, 1.4*k, 0, false, s)
	for _, k3 := range sortedSections(b.v) { // nothing under the turf
		sec := b.v.Sections[k3]
		for i := range sec.B {
			if k3[1]<<4|int32(i>>8) < 0 {
				sec.B[i] = 0
			}
		}
	}
}

func pond(b *bld, o Opt) {
	r := float64(6 + o.Size*4)
	c := r + 3
	for z := -r - 2; z <= r+2; z++ {
		for x := -r - 2; x <= r+2; x++ {
			k := math.Hypot(x, z*1.25)/r + (b.noise(x, z, 6, 3)-.5)*.5
			X, Z := int32(c+x), int32(c+z)
			switch {
			case k < .72:
				b.set(X, -2, Z, "sand|gravel|clay")
				b.set(X, -1, Z, "water")
				b.set(X, 0, Z, "water")
				if b.rnd(X, 4, Z) < .06 {
					b.set(X, 1, Z, "lily_pad")
				}
			case k < .9:
				b.set(X, -1, Z, "sand|gravel|clay")
				b.set(X, 0, Z, "water")
				if o.Style == 1 {
					b.set(X, 0, Z, "water")
				}
			case k < 1.12:
				b.set(X, 0, Z, []string{"grass_block*2|sand", "sand*4|gravel", "stone|andesite|mossy_cobblestone"}[o.Style])
				if b.rnd(X, 5, Z) < .22 && o.Style < 2 {
					b.set(X, 1, Z, "sugar_cane")
					if b.rnd(X, 6, Z) < .7 {
						b.set(X, 2, Z, "sugar_cane")
					}
				}
			}
		}
	}
	// cane only lives beside water
	for z := int32(0); z <= int32(2*c); z++ {
		for x := int32(0); x <= int32(2*c); x++ {
			if b.nameAt(x, 1, z) == "reeds" && b.nameAt(x-1, 0, z) != "water" && b.nameAt(x+1, 0, z) != "water" && b.nameAt(x, 0, z-1) != "water" && b.nameAt(x, 0, z+1) != "water" {
				b.v.Set(b.ox+x, b.oy+1, b.oz+z, 0)
				b.v.Set(b.ox+x, b.oy+2, b.oz+z, 0)
			}
		}
	}
}

func garden(b *bld, o Opt) {
	n := int32(12 + o.Size*8)
	m := n / 2
	b.fill(0, 0, 0, n, 0, n, "grass_block")
	b.walls(0, 1, 0, n, 1, n, []string{"oak_leaves", "azalea_leaves*3|flowering_azalea_leaves", "cherry_leaves"}[o.Style])
	b.path([][3]int32{{m, 0, 0}, {m, 0, n}}, "stone_bricks*3|cobblestone|gravel", 3, false)
	b.path([][3]int32{{0, 0, m}, {n, 0, m}}, "stone_bricks*3|cobblestone|gravel", 3, false)
	for _, q := range [][2]int32{{m, 0}, {m, n}, {0, m}, {n, m}} {
		for d := int32(-1); d <= 1; d++ {
			if q[0] == m {
				b.set(m+d, 1, q[1], "air")
			} else {
				b.set(q[0], 1, m+d, "air")
			}
		}
	}
	beds := []string{"poppy*3|red_tulip", "cornflower*3|allium", "dandelion*3|orange_tulip", "oxeye_daisy*3|pink_tulip"}
	for i, q := range [][2]int32{{2, 2}, {m + 3, 2}, {2, m + 3}, {m + 3, m + 3}} {
		e := m - 5
		b.fill(q[0], 1, q[1], q[0]+e, 1, q[1]+e, beds[(i+o.Style)%4])
		b.set(q[0]+e/2, 1, q[1]+e/2, "air")
		b.tree([]string{"birch", "azalea", "cherry"}[o.Style], q[0]+e/2, 0, q[1]+e/2, 0)
	}
	b.disc(float64(m), 0, float64(m), 2.4, 2.4, 0, "stone_bricks")
	b.disc(float64(m), 1, float64(m), 2, 2, 1, "stone_brick_wall")
	b.disc(float64(m), 0, float64(m), 1, 1, 0, "water")
	for _, q := range [][2]int32{{m - 2, 3}, {m + 2, 3}, {m - 2, n - 3}, {m + 2, n - 3}} {
		b.lamp(q[0], 1, q[1], "spruce_fence")
	}
}

func maze(b *bld, o Opt) {
	s := []string{"oak_leaves*4|azalea_leaves", "stone_bricks*3|mossy_stone_bricks*2|cracked_stone_bricks", "cherry_leaves"}[o.Style]
	n := int32(9 + o.Size*5) // cells a side
	w := n*3 + 1
	b.fill(0, 0, 0, w-1, 0, w-1, "dirt_path*3|gravel|coarse_dirt")
	b.fill(0, 1, 0, w-1, 3, w-1, s)
	seen := make([]bool, n*n)
	rnd := b.hash(n, 5, int32(o.Style))
	next := func(k uint32) uint32 { rnd = rnd*1664525 + 1013904223; return rnd >> 16 % k }
	st := [][2]int32{{n / 2, n - 1}}
	seen[(n-1)*n+n/2] = true
	carve := func(x, z int32) { b.fill(x*3+1, 1, z*3+1, x*3+2, 3, z*3+2, "air") }
	carve(n/2, n-1)
	for len(st) > 0 {
		c := st[len(st)-1]
		var go4 [][2]int32
		for _, d := range [][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			x, z := c[0]+d[0], c[1]+d[1]
			if x >= 0 && z >= 0 && x < n && z < n && !seen[z*n+x] {
				go4 = append(go4, d)
			}
		}
		if len(go4) == 0 {
			st = st[:len(st)-1]
			continue
		}
		d := go4[next(uint32(len(go4)))]
		x, z := c[0]+d[0], c[1]+d[1]
		seen[z*n+x] = true
		carve(x, z)
		wx, wz := min(c[0], x)*3+1, min(c[1], z)*3+1
		if d[0] != 0 {
			b.fill(wx+2, 1, wz, wx+2, 3, wz+1, "air")
		} else {
			b.fill(wx, 1, wz+2, wx+1, 3, wz+2, "air")
		}
		if next(7) == 0 {
			b.set(x*3+1, 1, z*3+1, "lantern[hanging=false]")
		}
		st = append(st, [2]int32{x, z})
	}
	b.fill(n/2*3+1, 1, w-1, n/2*3+2, 3, w-1, "air")
	b.fill(n/2*3+1, 1, 0, n/2*3+2, 3, 0, "air")
}

func parkour(b *bld, o Opt) {
	set := [][]string{{"white_concrete", "red_concrete", "orange_concrete", "yellow_concrete", "lime_concrete", "light_blue_concrete", "purple_concrete"}, {"stone_bricks", "mossy_stone_bricks", "andesite", "polished_andesite"}, {"snow_block", "packed_ice", "blue_ice"}}[o.Style]
	r, turns := 8.0, float64(3+o.Size*2)
	c := int32(r) + 2
	n := int(turns * 14)
	b.cylinder(float64(c), 0, float64(c), 3, 3, float64(n)*.86+4, 0, set[0]+"*3|"+set[1])
	b.disc(float64(c), 0, float64(c), r+2, r+2, 0, "water")
	b.disc(float64(c), -1, float64(c), r+2, r+2, 0, "smooth_stone")
	y := 1.0
	for i := 0; i < n; i++ {
		a := float64(i) / 14 * 2 * math.Pi
		q := r - 1.5 + math.Sin(float64(i)*1.7)*1.2
		x, z := int32(math.Round(float64(c)+math.Cos(a)*q)), int32(math.Round(float64(c)+math.Sin(a)*q))
		s := set[i%len(set)]
		b.set(x, int32(y), z, s)
		if i%14 == 0 || i == n-1 { // a landing to rest on
			b.fill(x-1, int32(y), z-1, x+1, int32(y), z+1, s)
			b.set(x, int32(y)+1, z, "light_weighted_pressure_plate")
		} else if i%5 == 2 {
			b.set(x, int32(y)-1, z, "sea_lantern")
		}
		y += .86
	}
	b.disc(float64(c), y+2, float64(c), 5, 5, 0, set[0])
	b.disc(float64(c), y+3, float64(c), 5, 5, 1, "glass_pane")
	b.set(c, int32(y)+3, c, "beacon")
}

var flatTops = []string{"Grass", "Stone bricks", "Sand", "Snow", "White concrete", "Oak planks", "Chequered", "Water"}

func flat(b *bld, o Opt) {
	n := []int32{16, 32, 64, 128}[o.Size]
	switch o.Style {
	case 6:
		for x := int32(0); x < n; x++ {
			for z := int32(0); z < n; z++ {
				b.set(x, 0, z, []string{"white_concrete", "black_concrete"}[(x/2+z/2)%2])
			}
		}
	case 7:
		b.fill(0, -2, 0, n-1, -2, n-1, "sand")
		b.fill(0, 0, 0, n-1, 0, n-1, "sand")
		b.fill(0, -1, 0, n-1, -1, n-1, "sand")
		b.fill(1, -1, 1, n-2, 0, n-2, "water")
	default:
		b.fill(0, 0, 0, n-1, 0, n-1, []string{"grass_block", "stone_bricks", "sand", "snow_block", "white_concrete", "oak_planks"}[o.Style])
	}
}

func road(b *bld, o Opt) {
	n := []int32{16, 32, 64}[o.Size]
	switch o.Style {
	case 0:
		b.path([][3]int32{{0, 0, 2}, {n - 1, 0, 2}}, "dirt_path*5|gravel|coarse_dirt", 4, true)
	case 1:
		b.fill(0, 0, 0, n-1, 0, 4, "stone_bricks*4|cobblestone*2|andesite|gravel")
		b.fill(0, 0, 0, n-1, 0, 0, "polished_andesite")
		b.fill(0, 0, 4, n-1, 0, 4, "polished_andesite")
		for x := int32(4); x < n; x += 12 {
			b.lamp(x, 1, 0, "spruce_fence")
			b.lamp(x+6, 1, 4, "spruce_fence")
		}
	default:
		b.fill(0, 0, 0, n-1, 0, 8, "gray_concrete")
		b.fill(0, 0, 0, n-1, 1, 0, "smooth_stone")
		b.fill(0, 0, 8, n-1, 1, 8, "smooth_stone")
		for x := int32(1); x < n; x += 4 {
			b.fill(x, 0, 4, min(n-1, x+1), 0, 4, "white_concrete")
		}
	}
}

var treeKinds = []string{"oak", "spruce", "birch", "cherry", "jungle", "acacia", "dark_oak", "palm", "azalea", "mushroom"}

var presets = []Preset{
	{ID: "cottage", Name: "Cottage", Group: "Homes", About: "A furnished one-room house with a chimney and garden path", Styles: houseStyles, Sizes: sml, Build: cottage},
	{ID: "townhouse", Name: "Medieval townhouse", Group: "Homes", About: "Stone below, timber frame above, with an overhanging upper floor", Styles: []string{"Spruce and plaster", "Dark oak and brick", "Cherry and white", "Birch and sandstone", "Oak and cobble"}, Sizes: sml, Build: townhouse},
	{ID: "modern_house", Name: "Modern house", Group: "Homes", About: "Two floors, big windows, a roof terrace and a pool", Styles: []string{"White and grey", "Quartz and black", "Grey and teal"}, Sizes: sml, Build: modernHouse, V: 1},
	{ID: "log_cabin", Name: "Log cabin", Group: "Homes", About: "Stacked logs, a stone chimney and a covered porch", Styles: []string{"Spruce", "Oak", "Dark oak"}, Sizes: sml, Build: logCabin},
	{ID: "treehouse", Name: "Treehouse", Group: "Homes", About: "A furnished cabin on broad decks in a great tree, with a proper stair. Medium adds a bedroom hut, large a second tree over a rope bridge", Styles: []string{"Jungle", "Oak", "Dark oak"}, Sizes: sml, Build: treehouse, V: 1},
	{ID: "castle", Name: "Castle", Group: "Castles", About: "Curtain walls, four round towers, a gatehouse and a keep", Styles: stoneStyles, Sizes: sml, Build: castle},
	{ID: "watchtower", Name: "Watchtower", Group: "Castles", About: "A round tower with floors, a ladder and a pointed roof", Styles: stoneStyles, Sizes: sml, Build: watchtower},
	{ID: "castle_wall", Name: "Castle wall", Group: "Castles", About: "A stretch of wall you can walk along. Place several end to end", Styles: stoneStyles, Sizes: []string{"16 long", "32 long", "48 long"}, Build: castleWall},
	{ID: "barn", Name: "Barn", Group: "Farm and village", About: "Gambrel roof, hay loft and stalls", Styles: []string{"Red and white", "Spruce", "Dark oak"}, Sizes: sml, Build: barn},
	{ID: "windmill", Name: "Windmill", Group: "Farm and village", About: "A tapered tower with cloth sails", Styles: houseStyles, Sizes: sml, Build: windmill, V: 1},
	{ID: "blacksmith", Name: "Blacksmith", Group: "Farm and village", About: "A forge with a lava pit, anvil and workshop", Styles: houseStyles, Sizes: one, Build: blacksmith},
	{ID: "market", Name: "Market stalls", Group: "Farm and village", About: "Striped awnings over barrels of goods", Styles: []string{"Red", "Blue", "Green", "Orange"}, Sizes: []string{"One stall", "Two stalls", "Three stalls"}, Build: market},
	{ID: "chapel", Name: "Chapel", Group: "Farm and village", About: "Stained glass, pews and a bell tower", Styles: stoneStyles, Sizes: sml, Build: chapel},
	{ID: "well", Name: "Well", Group: "Farm and village", About: "A roofed stone well", Styles: stoneStyles, Sizes: one, Build: well},
	{ID: "crop_field", Name: "Crop field", Group: "Farm and village", About: "Fenced, watered crops with a scarecrow", Styles: []string{"Wheat first", "Carrots first", "Potatoes first", "Beetroot first"}, Sizes: sml, Build: cropField},
	{ID: "animal_pen", Name: "Animal pen", Group: "Farm and village", About: "A fenced yard with a shelter and trough", Styles: []string{"Oak", "Spruce", "Dark oak"}, Sizes: sml, Build: animalPen},
	{ID: "lighthouse", Name: "Lighthouse", Group: "Landmarks", About: "A striped tower with a glowing lamp room", Styles: []string{"Red and white", "Blue and white", "Sandstone"}, Sizes: sml, Build: lighthouse},
	{ID: "pyramid", Name: "Pyramid", Group: "Landmarks", About: "Hollow, with a treasure room, or a stepped jungle temple", Styles: []string{"Sandstone", "Red sandstone", "Jungle temple"}, Sizes: sml, Build: pyramid},
	{ID: "pagoda", Name: "Pagoda", Group: "Landmarks", About: "Stacked tiers with flared roofs and lanterns", Styles: []string{"Red and teal", "Crimson", "Dark oak"}, Sizes: []string{"3 tiers", "4 tiers", "5 tiers"}, Build: pagoda, V: 1},
	{ID: "arena", Name: "Battle arena", Group: "Landmarks", About: "A colosseum with seating and two gates", Styles: stoneStyles, Sizes: sml, Build: arena},
	{ID: "bridge", Name: "Stone bridge", Group: "Landmarks", About: "An arched bridge with lamps", Styles: stoneStyles, Sizes: sml, Build: bridge, Blend: true},
	{ID: "ship", Name: "Sailing ship", Group: "Landmarks", About: "Two masts, a cabin and a hold", Styles: []string{"Dark oak", "Black sails", "Red sails"}, Sizes: sml, Build: ship},
	{ID: "fountain", Name: "Fountain", Group: "Landmarks", About: "A lit round basin with a centrepiece", Styles: stoneStyles, Sizes: sml, Build: fountain},
	{ID: "balloon", Name: "Hot air balloon", Group: "Landmarks", About: "A striped balloon with a basket", Styles: []string{"Red and yellow", "Blue and white", "Orange and purple", "Lime and cyan"}, Sizes: sml, Build: balloon},
	{ID: "sky_island", Name: "Sky island", Group: "Landmarks", About: "Floating rock with trees and a waterfall", Styles: []string{"Meadow", "Cherry", "Jungle", "Snow"}, Sizes: sml, Build: skyIsland, Blend: true},
	{ID: "maze", Name: "Maze", Group: "Games", About: "A different maze for each size, with a way in and out", Styles: []string{"Hedge", "Ruins", "Cherry hedge"}, Sizes: sml, Build: maze},
	{ID: "parkour", Name: "Parkour tower", Group: "Games", About: "A climb round a tower, with water below", Styles: []string{"Rainbow", "Stone", "Ice"}, Sizes: sml, Build: parkour},
	{ID: "tree", Name: "Tree", Group: "Nature", About: "Ten kinds, three sizes", Styles: []string{"Oak", "Spruce", "Birch", "Cherry", "Jungle", "Acacia", "Dark oak", "Palm", "Azalea", "Giant mushroom"}, Sizes: sml, Build: treePreset(treeKinds), Blend: true},
	{ID: "boulders", Name: "Boulders", Group: "Nature", About: "A cluster of rocks", Styles: []string{"Mossy stone", "Sandstone", "Volcanic", "Ice"}, Sizes: sml, Build: boulders, Blend: true},
	{ID: "pond", Name: "Pond", Group: "Nature", About: "Water with lily pads and reeds", Styles: []string{"Grassy", "Sandy", "Rocky"}, Sizes: sml, Build: pond, Blend: true},
	{ID: "garden", Name: "Formal garden", Group: "Nature", About: "Hedges, flower beds and a small pool", Styles: []string{"Birch", "Azalea", "Cherry"}, Sizes: sml, Build: garden},
	{ID: "flat", Name: "Flat ground", Group: "Ground", About: "A level pad to build on", Styles: flatTops, Sizes: []string{"16 by 16", "32 by 32", "64 by 64", "128 by 128"}, Build: flat},
	{ID: "road", Name: "Road", Group: "Ground", About: "A straight stretch. Turn it and place several", Styles: []string{"Dirt track", "Cobbled street", "Modern road"}, Sizes: []string{"16 long", "32 long", "64 long"}, Build: road, Blend: true},
}
