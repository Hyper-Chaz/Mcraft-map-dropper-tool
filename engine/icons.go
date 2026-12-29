package main

import (
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"sync"
)

// Little pictures of the things players carry. They're all MapDrop's own: blocks are drawn from the same colours and
// patterns as the 3D view, and everything else is built from a few dozen simple shapes and a colour.

const iconPx = 32

var icons sync.Map

// iconOf draws one thing, 32 pixels a side.
func iconOf(id string) *image.NRGBA {
	id = strings.TrimPrefix(id, "minecraft:")
	if i, ok := icons.Load(id); ok {
		return i.(*image.NRGBA)
	}
	i := drawIcon(id)
	icons.Store(id, i)
	return i
}

type rgb3 = [3]float64

func hexOf(c uint32) rgb3 {
	return rgb3{float64(c >> 16 & 255), float64(c >> 8 & 255), float64(c & 255)}
}

func shade3(c rgb3, k float64) color.NRGBA {
	q := func(v float64) uint8 { return uint8(max(0, min(255, v*k))) }
	return color.NRGBA{q(c[0]), q(c[1]), q(c[2]), 255}
}

func suffixed(id string, l ...string) bool {
	return slices.ContainsFunc(l, func(s string) bool { return strings.HasSuffix(id, s) })
}

func holding(id string, l ...string) bool {
	return slices.ContainsFunc(l, func(s string) bool { return strings.Contains(id, s) })
}

// blockLook gives how a block looks, if the item is one.
func blockLook(id string) (look, bool) {
	switch id { // these have the name of a block but a picture of their own
	case "wheat", "carrots", "potatoes", "beetroot", "reeds", "sugar_cane", "kelp", "bamboo", "melon_seeds", "pumpkin_seeds", "nether_wart", "cake", "string", "redstone", "flower_pot", "brewing_stand", "cauldron", "hopper", "bell", "skull", "sweet_berry_bush", "cocoa", "barrier", "light_block", "structure_void":
		return look{}, false
	}
	c, ok := lookTable()[id]
	if part := suffixed(id, "_slab", "_stairs", "_wall", "_fence", "_fence_gate", "_trapdoor", "_button", "_pressure_plate", "_carpet"); part {
		return lookOf(State{Name: "minecraft:" + id}), true
	}
	if !ok || c == [3]uint32{} || suffixed(id, "_door", "_sign", "_helmet", "_boat", "_raft", "_head", "_skull", "banner") {
		return look{}, false
	}
	l := lookOf(State{Name: "minecraft:" + id})
	return l, l.Shape != shNone && l.Shape != shLiquid && l.Shape != shPlant && l.Shape != shDoor && l.Shape != shSign
}

// blockItem says whether something is held as a small block.
func blockItem(id string) bool {
	l, ok := blockLook(id)
	return ok && (l.Shape == shCube || l.Shape == shSlab || l.Shape == shStairs || l.Shape == shChest || l.Shape == shWall || l.Shape == shLow)
}

// blockSkin draws the sides of a block: 16 pixels a side, faces in the order boxFaces gives them.
func blockSkin(id string) func(i, x, y int) color.NRGBA {
	l, ok := blockLook(id)
	if !ok {
		l = lookOf(State{Name: "minecraft:carved_pumpkin"})
	}
	k := skinOf(l, false)
	return func(i, x, y int) color.NRGBA {
		d := []int{4, 5, 0, 1, 2, 3}[i]
		return dot(&k, d, int32(x&15), int32(y&15), 1)
	}
}

// dot is one pixel of a block's face. y counts down from the top.
func dot(k *skin, d int, x, y int32, light float64) color.NRGBA {
	pat, c, two := k.pat[d], k.col[d], k.two[d]
	switch pat {
	case patTurf:
		if y < 3+int32(speck(x, 1, 4)*2.4) {
			c = two
		}
		return shade3(hexOf(c), light*(1+(speck(x, y, 5)-.5)*.18))
	case patBark:
		return shade3(hexOf(c), light*(1+(speck(x, y>>3, 5)-.5)*.34))
	case patBooks:
		r := y & 7
		if r == 0 || r == 7 || x == 0 || x == 15 {
			return shade3(hexOf(c), light*.9)
		}
		return shade3([]rgb3{{140, 46, 38}, {52, 84, 116}, {72, 108, 56}, {158, 128, 72}}[int(speck(x>>1, y>>3, 6)*3.99)], light*(1.05-.2*float64(x&1)))
	case patHay:
		if y == 4 || y == 11 {
			return shade3(rgb3{140, 52, 32}, light)
		}
		return shade3(hexOf(c), light*(1+(speck(x>>3, y, 5)-.5)*.4))
	}
	v, second := texel(pat, x, y)
	if second {
		c = two
	}
	return shade3(hexOf(c), light*v)
}

// drawBlock draws a block from one corner, looking down at it.
func drawBlock(l look) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, iconPx, iconPx))
	bs := []box16{{0, 0, 0, 16, 16, 16}}
	if l.Shape != shCube {
		bs = boxes(l, func(_, _, _ int32) look { return look{Shape: shNone, Name: "air", Face: -1} })
	}
	if len(bs) == 0 {
		return img
	}
	k := skinOf(l, false)
	const kx, cy = .9375, 1.
	x1, x2, y1, y2 := 1e9, -1e9, 1e9, -1e9
	for _, b := range bs {
		for _, p := range [][3]float64{{float64(b[0]), float64(b[1]), float64(b[5])}, {float64(b[3]), float64(b[1]), float64(b[2])}, {float64(b[0]), float64(b[4]), float64(b[2])}, {float64(b[3]), float64(b[1]), float64(b[5])}} {
			sx, sy := (p[0]-p[2])*kx, (p[0]+p[2])*kx/2-p[1]*cy
			x1, x2, y1, y2 = min(x1, sx), max(x2, sx), min(y1, sy), max(y2, sy)
		}
	}
	zoom := min(2, 30/max(1, x2-x1, y2-y1))
	mx, my := (x1+x2)/2, (y1+y2)/2
	at := func(px, py float64) (color.NRGBA, bool) {
		sx, sy := (px-iconPx/2)/zoom+mx, (py-iconPx/2)/zoom+my
		best, c, any := -1e9, color.NRGBA{}, false
		for _, b := range bs {
			X1, Y1, Z1, X2, Y2, Z2 := float64(b[0]), float64(b[1]), float64(b[2]), float64(b[3]), float64(b[4]), float64(b[5])
			a := sx / kx
			try := func(x, y, z float64, d int, u, v, light float64) {
				if x < X1-1e-6 || x > X2+1e-6 || y < Y1-1e-6 || y > Y2+1e-6 || z < Z1-1e-6 || z > Z2+1e-6 {
					return
				}
				if e := cy*(x+z) + kx*y; e > best {
					best, any = e, true
					q := func(v float64) int32 { return int32(max(0, min(15, v))) }
					c = dot(&k, d, q(u), q(v), light)
				}
			}
			s := (sy + Y2*cy) * 2 / kx
			try((a+s)/2, Y2, (s-a)/2, 2, (a+s)/2, (s-a)/2, 1.1)
			z := X2 - a
			y := (kx/2*(X2+z) - sy) / cy
			try(X2, y, z, 0, 16-z, 16-y, .66)
			x := Z2 + a
			y = (kx/2*(Z2+x) - sy) / cy
			try(x, y, Z2, 4, x, 16-y, .88)
		}
		return c, any
	}
	for y := range iconPx {
		for x := range iconPx {
			var r, g, b, n int
			for _, o := range [][2]float64{{.25, .25}, {.75, .25}, {.25, .75}, {.75, .75}} {
				if c, ok := at(float64(x)+o[0], float64(y)+o[1]); ok {
					r, g, b, n = r+int(c.R), g+int(c.G), b+int(c.B), n+1
				}
			}
			if n > 0 {
				a := 255 * n / 4
				if l.Clear && !l.Leaves {
					a = a * 3 / 4
				}
				img.SetNRGBA(x, y, color.NRGBA{uint8(r / n), uint8(g / n), uint8(b / n), uint8(a)})
			}
		}
	}
	return img
}

var stick, stickDark = rgb3{132, 92, 54}, rgb3{98, 66, 38}

// paletteFor turns the letters of a shape into colours: a is the main colour, b darker, c lighter, x and z a second one.
func paletteFor(ch byte, a, x rgb3) (rgb3, float64, bool) {
	switch ch {
	case 'a':
		return a, 1, true
	case 'b':
		return a, .7, true
	case 'c':
		return a, 1.28, true
	case 'x':
		return x, 1, true
	case 'z':
		return x, .7, true
	case 's':
		return stick, 1, true
	case 'd':
		return stickDark, 1, true
	case 'w':
		return rgb3{240, 240, 236}, 1, true
	case 'k':
		return rgb3{62, 68, 78}, 1, true
	case 'i':
		return rgb3{198, 206, 212}, 1, true
	case 'j':
		return rgb3{140, 150, 160}, 1, true
	case 'g':
		return rgb3{98, 158, 66}, 1, true
	case 'h':
		return rgb3{66, 116, 48}, 1, true
	case 'p':
		return rgb3{232, 214, 170}, 1, true
	case 'q':
		return rgb3{196, 172, 122}, 1, true
	case 'y':
		return rgb3{250, 210, 90}, 1, true
	case 'r':
		return rgb3{206, 58, 48}, 1, true
	case 'n':
		return rgb3{206, 226, 232}, 1, true
	}
	return a, 0, false
}

// The shapes, each at most 16 a side.
var shapes = map[string]string{
	"helmet":     ".aaaaaaaa.|acaaaaaaaa|aaaaaaaaaa|aabbbbbbaa|aab....baa|aab....baa|bb......bb",
	"chestplate": "aa......aa|aaa....aaa|aaaaaaaaaa|aacaaaaaaa|.baacaaab.|..aaaaaa..|..abaaba..|..aaaaaa..|..aabbaa..|..bbbbbb..",
	"leggings":   "aaaaaaaa|aacaaaaa|abbbbbba|aaa..aaa|aaa..aaa|aca..aca|aaa..aaa|aaa..aaa|bbb..bbb",
	"boots":      ".aa....aa.|.ca....ca.|.aa....aa.|.aa....aa.|aaa....aaa|aaaa..aaaa|bbbb..bbbb",
	"ingot":      "...aaaaaaa.|..acccccca|.accccccab|aaaaaaaaabb|abbbbbbabb.|bbbbbbbbb..",
	"nugget":     "..aaa..|.accaa.|aacaaab|.aaabb.|..bbb..",
	"gem":        "...aaaa...|..accaaa..|.accaaaab.|acaaaaaaab|abaaaaaabb|.abaaaabb.|..abaabb..|...abbb...|....bb....",
	"shard":      "......aa|.....aca|....acab|...acab.|.aacab..|acaab...|aaabb...|.bbb....",
	"lump":       "..aaaa...|.accaaaa.|acaaabaaa|aaabaaaab|aabaaacab|.aaaabab.|..bbbbb..",
	"dust":       "....c....|..a.aa...|.aaaca.a.|aacaaaaa.|abaaabaaa|.babbaab.",
	"ball":       "..aaaa..|.accaaa.|accaaaab|acaaaaab|aaaaaabb|aaaaabbb|.abbbbb.|..bbbb..",
	"eye":        "..aaaa..|.accaaa.|acaaaaab|aaxxxxab|aaxzzxbb|aaaxxbbb|.abbbbb.|..bbbb..",
	"egg":        "...aa...|..acaa..|.acaaaa.|.aaaaxa.|axaaaaab|aaaxaaab|aaaaaxbb|.axaabb.|..bbbb..",
	"apple":      "....gg...|...sg....|.aaasaaa.|accaaaaaa|acaaaaaab|aaaaaaaab|aaaaaaabb|.aaaaabb.|..bb.bb..",
	"bread":      ".....aaaa.|...aaccaab|..acaaaaab|.acaaabaab|acaabaaab.|aaaaaabb..|bbbbbbb...",
	"meat":       "...aaaa...|..acaaaaa.|.acaaaaaab|aaaaaaaaab|aaaaaaaabb|.aaaaaabb.|..bbbbwb..|........ww|........w.",
	"steak":      "..aaaaaa..|.accaaaaa.|acaaxaaaab|aaaaaaaxab|aaxaaaaabb|.baaaabbb.|..bbbbb...",
	"fish":       "......aaa.|....aaaaka|...aacaaaa|a.acaaaab.|aaaaaaab..|.aaaabb...|aab.bb....|ab........",
	"carrot":     "......g.g|.......gg|.....aagg|...aaca..|..acab...|.acab....|aabb.....|bb.......",
	"potato":     "..aaaa..|.acaaaa.|acaaabaa|aaabaaab|aaaaaaab|.abaaab.|..bbbb..",
	"cookie":     "..aaaa..|.aaxaaa.|aaaaaaxa|axaaaaab|aaaaxaab|aaxaaaab|.aaaaxb.|..bbbb..",
	"slice":      "a.......g|aa.....gh|araa..gph|aaaragph.|.arapph..|..gphh...|..hh.....",
	"cake":       "...wwwwww..|.wwrwwwwww.|wwwwwwrwwww|wrwwwwwwwwq|wwwwrwwwwqq|aaaaaaaaaab|arraarraaab|aaaaaaaaab.",
	"pie":        "..aaaaaa..|.aaccccaa.|aacccccaab|acccccccab|aabaabaabb|.bbbbbbbb.",
	"berry":      "...g.g...|..ggg.g..|.aag.aag.|acaaacaab|aaabaaaab|.bb.bbb..",
	"bowl":       "..aaaaaa..|.aacaaxaa.|ssaaxaaass|ssssssssss|dsssssssd.|.dssssdd..|...dddd...",
	"bottle":     "...nn...|...ss...|...nn...|..naan..|.naacan.|naacaaan|naaaaaan|naaaaaan|.nbaabn.|..nnnn..",
	"bucket":     "i........i|ixxaaaaxxi|iiaaaaaaii|jiiiiiiiij|.iiiiiiii.|.jiiiiiij.|..iiiiii..|..jjjjjj..",
	"book":       "..aaaaaaa.|.acaaaaaab|.aaaaaaaab|.acxxxaaab|.aaaaaaaab|.acaaaaaab|.aaaaaaaab|.awwwwwwwb|.aaaaaaab.|..bbbbbb..",
	"paper":      ".pppppppp|.ppppppqp|.pqqqqqpp|.pppppppp|.pqqqqppp|.pppppppp|.pqqqqqpp|.ppppppqp|.qqqqqqqq",
	"map":        "pppppppppp|pgggppaapp|pggggpaaap|ppgghpaaap|pppggppppp|pphggggrpp|ppgghgggpp|pppppppppp|qqqqqqqqqq",
	"dial":       "..aaaaaa..|.awwwwwwa.|awwwwxwwwa|awwwxxwwwb|awwwxwwwwb|awwzwwwwwb|awwzwwwwwb|.awwwwwwb.|..abbbbb..",
	"stringy":    ".......w.|.....ww..|.w..w....|.wwww..w.|..w.wwww.|...w...w.|.ww......|w........",
	"hide":       "aa..aaa.aa|aaaacaaaaa|.aaaaaaaa.|.acaaaaab.|.aaaaaaab.|aaaaacaaab|aaabaaabbb|bb..bb..bb",
	"totem":      "..yyyyyy..|.ycyyyycy.|.yygyygyy.|.yyyyyyyy.|yyyyrryyyy|.yyyyyyyy.|..yccccy..|..yyyyyy..|..yy..yy..|..qq..qq..",
	"disc":       "..kkkkkk..|.kkkkkkkk.|kkkaaaakkk|kkaaccaakk|kkaciicakk|kkaciicakk|kkaaccaakk|kkkaaaakkk|.kkkkkkkk.|..kkkkkk..",
	"horn":       ".......aa.|......acab|.....acaab|...aacaab.|aaacaaab..|kaaaabb...|kabbb.....|kk........",
	"bag":        "..s....s..|...ssss...|..aassaa..|.acaaaaaa.|acaaaaaaab|aaaabbaaab|aaaaaaaaab|.aaaaaabb.|..bbbbbb..",
	"boat":       "a..........a|aa..s..s..aa|aaaaasaasaaa|acaaaasaasab|.aaaaaaaaab.|..bbbbbbbb..",
	"cart":       "j..........j|jj........jj|jijjjjjjjjij|jiiiiiiiiiij|.jiiiiiiiij.|..jjjjjjjj..|..kk....kk..",
	"saddle":     "...aaaaaa...|..acaaaaaab.|.aaaaaaaaaab|aabbbbbbbbaa|aa.s....s.ab|.b.s....s.b.|...j....j...",
	"horsewear":  "..........aa|.........aaa|a..aaaaaacaa|aaaacaaaaa.a|.aaaaaaaab..|.aabbbbaab..|.ab....ab...",
	"seeds":      "...a.....|.a.ab..a.|.ab...a.b|...a.a...|.a..ab.a.|.ab...ab.|...a.....",
	"wheat":      ".......y.y|.....y.yy.|...y.yyqy.|....yyqy..|...yyqy...|..gyqy....|..ghg.....|.gg.......|h.........",
	"flower":     "...aa.aa..|..acaacaa.|..aaxxaab.|...axxab..|..aabbaa..|...bg.b...|....g.gg..|.gg.ggg...|..ghg.....|....h.....",
	"leafy":      ".a..a...a.|.ca.ab.ca.|..aacbaa..|a..acaa..a|.aaacbaab.|..abaaab..|...aab....|....b.....",
	"sapling":    "...aaaa...|..acaaaa..|.aaaabaab.|.acaaaaab.|..abaaab..|....s.....|...ds.....|....s.....|....d.....",
	"cane":       "..a..a..a.|..ca.a.ca.|..aa.aaab.|..a..a..a.|..a.cab.a.|..ab.a.ab.|..a..a..a.|..b..b..b.",
	"skull":      ".aaaaaaaa.|acaaaaaaab|aaaaaaaaab|akkaaaakkb|akkaaaakkb|aaaakkaaab|.akakkakb.|.aaaaaaab.",
	"door":       ".aaaaaaa.|.acccccb.|.acnnncb.|.acnnncb.|.accccca.|.aaaaaab.|.accccaa.|.acaackb.|.acaaaab.|.accccab.|.aaaaaab.|.bbbbbbb.",
	"sign":       "aaaaaaaaaa|accccccccb|abkkkkkkab|accccccccb|abkkkkakab|accccccccb|bbbbbbbbbb|....ss....|....ss....|....dd....",
	"flag":       ".ssssssss.|.aaaaaaab.|.acaaaaab.|.aaaxaaab.|.aaxxxaab.|.aaaxaaab.|.aaaaaaab.|.aaaaaaab.|.ab.ab.ab.",
	"frame":      "aaaaaaaaaa|abbbbbbbba|abqqqqqqba|abqqqqqqba|abqqqqqqba|abqqqqqqba|abqqqqqqba|abbbbbbbba|aaaaaaaaaa",
	"scene":      "aaaaaaaaaa|annnnnnnna|annwnnnnna|annnnnggna|annggggggg|agggghgggg|agghgggghg|aaaaaaaaaa",
	"stand":      "....ss....|..ssssss..|....ss....|..ssssss..|..s.ss.s..|....ss....|..ssssss..|...s..s...|..jjjjjj..|.jjjjjjjj.",
	"tag":        "......pp..|.....pssp.|....ppppp.|...pppppq.|..pkppppq.|.pppkppq..|pppppkq...|.ppppq....|..ppq.....",
	"rope":       "...sssss..|..s.....s.|..s.....s.|...s...ss.|....sss.s.|...s..s.s.|..s..s..s.|..s.s..s..|...s..ss..",
	"key":        ".aaaa.....|ab..ab....|a....a....|ab..aaaaaa|.aaab.b.ab|.......b.b",
	"shears":     ".i....i.|.ii..ii.|..iiii..|...ii...|..jiij..|.rr..rr.|r..rr..r|.rr..rr.",
	"flint":      "..iii.....|.i...i....|.i.....kk.|.i....kkkk|.i...ikkjk|..iii.kkk.|.......k..",
	"spyglass":   "........aa|......aaca|.....xacab|...aacab..|..acaab...|.xaab.....|naab......|nnb.......",
	"brush":      "........ss|.......ssd|......ssd.|.....aad..|....aaa...|..yqqa....|.yyqq.....|yyqq......|qqq.......",
	"shield":     "aaaaaaaaaa|aiccccccia|aciccccica|accciiccca|accciiccca|acciiiicca|acicccciba|.acccccca.|..aacbaa..|....bb....",
	"wing":       "..aaa.aaa..|.acaa.aaca.|acaab.baaca|aaaab.baaaa|aabab.babaa|ababa.ababa|abab...baba|aab.....baa|ab.......ba",
	"sherd":      "..aaaaa...|.acaaaaab.|aaaxxaaab.|aaxaaxaaab|aaaxxaaabb|.aaaaabb..|..aabb....|...b......",
	"slab16":     "aaaaaaaaaa|acaxxxxaab|aaxaaaaxab|aaxaxxaxab|aaxaxxaxab|aaxaaaaxab|aaaxxxxaab|bbbbbbbbbb",
	"rocket":     "....a....|...aaa...|..aacab..|..xxxxx..|..wwwwb..|..xxxxx..|..wwwwb..|..xxxxx..|....s....|...s.....",
	"candle":     "....y...|...yy...|....k...|..aaaa..|..acab..|..acab..|..acab..|..aaab..|..aaab..|..bbbb..",
	"crystal":    "....nn....|...nccn...|..ncxxcn..|.ncxaaxcn.|.ncxaaxcn.|..ncxxcn..|...nccn...|..kkkkkk..|.kkrkkrkk.|kkkkkkkkkk",
	"bed":        "..........|sww.......|swwaaaaaaa|swwacaaaab|saaaaaaaab|sbbbbbbbbb|ssssssssss|s........s",
	"hopper":     "kkkkkkkkkk|kjjjjjjjjk|kkkkkkkkkk|.kkkkkkkk.|..kkkkkk..|...kkkk...|....kk....|....kk....",
	"pot":        "....gg....|..gg.gg...|...ggg....|....g.....|.aaaaaaa..|.acaaaab..|..aaaab...|..aaaab...|..bbbbb...",
	"bell":       "ssssssssss|s...kk...s|s..yyyy..s|s.ycyyyy.s|s.yyyyyy.s|s.yyyyyy.s|s.qqqqqq.s|s...kk...s",
	"cauldron":   "kk......kk|kaaaaaaaak|kkaaaaaakk|kjkkkkkkkk|kkkkkkkkkk|kjkkkkkkkk|kkkkkkkkkk|kk.kkkk.kk|kk......kk",
	"mix":        "....c.....|..aaaaaa..|.accaaxaa.|aacaaaaxab|aaaxaaaaab|aaaaaacaab|.axaaaabb.|..bbbbbb..",
}

var dyeTones = map[string]rgb3{"white": {236, 240, 242}, "light_gray": {160, 160, 152}, "gray": {84, 92, 98}, "black": {36, 36, 42}, "brown": {134, 86, 50}, "red": {182, 50, 42}, "orange": {244, 130, 34}, "yellow": {250, 212, 66}, "lime": {130, 202, 40}, "green": {96, 126, 28},
	"cyan": {28, 158, 160}, "light_blue": {76, 184, 220}, "blue": {64, 74, 172}, "purple": {140, 56, 186}, "magenta": {200, 82, 190}, "pink": {244, 146, 176}}

var woodTones = map[string]rgb3{"oak": {178, 144, 88}, "spruce": {122, 90, 54}, "birch": {206, 190, 134}, "jungle": {172, 124, 88}, "acacia": {180, 96, 56}, "dark_oak": {78, 54, 32}, "mangrove": {126, 56, 50}, "cherry": {232, 186, 180}, "bamboo": {206, 184, 92}, "crimson": {126, 58, 84}, "warped": {52, 120, 114}, "pale_oak": {232, 222, 218}, "wooden": {150, 112, 66}}

var matter = map[string]rgb3{"wooden": {158, 118, 70}, "stone": {150, 150, 150}, "iron": {216, 222, 226}, "golden": {250, 212, 84}, "gold": {250, 212, 84}, "diamond": {92, 226, 214}, "netherite": {88, 80, 88}, "copper": {214, 124, 88}, "leather": {160, 101, 64}, "chainmail": {150, 156, 162}, "turtle": {92, 168, 84},
	"emerald": {54, 206, 110}, "lapis": {52, 88, 196}, "amethyst": {166, 122, 216}, "prismarine": {110, 178, 164}, "quartz": {236, 230, 222}, "echo": {28, 74, 92}, "resin": {240, 120, 34}, "nether": {70, 34, 42}, "coal": {48, 48, 52}, "charcoal": {62, 54, 46}, "redstone": {200, 34, 30}, "glowstone": {246, 206, 104}, "gunpowder": {112, 112, 112},
	"sugar": {240, 242, 246}, "blaze": {252, 168, 40}, "bone": {232, 228, 210}, "slime": {128, 200, 110}, "magma": {210, 110, 40}, "ender": {30, 116, 104}, "clay": {162, 168, 182}, "snowball": {240, 248, 250}, "flint": {66, 66, 70}, "phantom": {200, 196, 226}, "nautilus": {220, 180, 160}, "heart": {40, 130, 200}, "disc": {120, 200, 120}, "breeze": {150, 170, 220}, "wind": {180, 200, 232}}

// toneOf picks a colour for something from the words in its name.
func toneOf(id string) rgb3 {
	for _, n := range []string{"light_blue", "light_gray", "white", "gray", "black", "brown", "red", "orange", "yellow", "lime", "green", "cyan", "blue", "purple", "magenta", "pink"} {
		if strings.HasPrefix(id, n+"_") || strings.HasSuffix(id, "_"+n) {
			return dyeTones[n]
		}
	}
	for _, n := range woods {
		if strings.HasPrefix(id, n+"_") {
			return woodTones[n]
		}
	}
	for _, f := range strings.Split(id, "_") {
		if c, ok := matter[f]; ok {
			return c
		}
	}
	if c, ok := lookTable()[id]; ok {
		return hexOf(c[1])
	}
	return hashTone(id)
}

func hashTone(id string) rgb3 {
	var h uint32 = 2166136261
	for _, c := range []byte(id) {
		h = (h ^ uint32(c)) * 16777619
	}
	a := float64(h%360) * math.Pi / 180
	return rgb3{158 + 62*math.Cos(a), 158 + 62*math.Cos(a-2.1), 158 + 62*math.Cos(a+2.1)}
}

// heldByEnd says that something is held by one end, like a tool, rather than in the middle.
func heldByEnd(id string) bool {
	return suffixed(id, "_sword", "_pickaxe", "_axe", "_shovel", "_hoe", "_spear", "_rod", "on_a_stick") || slices.Contains([]string{"stick", "bone", "mace", "trident", "brush", "bamboo"}, id)
}

// drawIcon chooses a shape and its colours.
func drawIcon(id string) *image.NRGBA {
	a, x := toneOf(id), rgb3{250, 210, 90}
	sh := ""
	switch {
	case heldByEnd(id):
		return outlined(toolIcon(id, a))
	case id == "bow", id == "crossbow", id == "arrow", id == "tipped_arrow", id == "spectral_arrow", id == "feather":
		return outlined(toolIcon(id, a))
	case suffixed(id, "_helmet"):
		sh = "helmet"
	case suffixed(id, "_chestplate"):
		sh = "chestplate"
	case suffixed(id, "_leggings"):
		sh = "leggings"
	case suffixed(id, "_boots"):
		sh = "boots"
	case id == "elytra":
		sh, a = "wing", rgb3{150, 146, 176}
	case suffixed(id, "horse_armor", "wolf_armor", "nautilus_armor"):
		sh = "horsewear"
		for _, p := range [][2]string{{"iron", "iron"}, {"gold", "gold"}, {"diamond", "diamond"}, {"leather", "leather"}, {"copper", "copper"}, {"netherite", "netherite"}} {
			if holding(id, p[0]) {
				a = matter[p[1]]
			}
		}
	case suffixed(id, "_spawn_egg"):
		sh, a, x = "egg", hashTone(id), hashTone(id+"2")
	case id == "egg", id == "blue_egg", id == "brown_egg", id == "turtle_egg", id == "dragon_egg":
		sh, a = "egg", map[string]rgb3{"egg": {232, 214, 170}, "blue_egg": {150, 196, 190}, "brown_egg": {190, 130, 92}, "turtle_egg": {226, 226, 200}, "dragon_egg": {34, 20, 44}}[id]
		x = rgb3{a[0] * .86, a[1] * .86, a[2] * .86}
	case suffixed(id, "_ingot"), id == "brick", id == "netherbrick", id == "nether_brick", id == "resin_brick":
		if sh = "ingot"; id == "brick" {
			a = rgb3{176, 92, 72}
		}
	case suffixed(id, "_nugget"):
		sh = "nugget"
	case strings.HasPrefix(id, "raw_") && !holding(id, "block"), id == "netherite_scrap", id == "coal", id == "charcoal", id == "flint", id == "resin_clump", id == "ancient_debris":
		if sh = "lump"; id == "raw_iron" {
			a = rgb3{216, 174, 146}
		}
	case id == "diamond", id == "emerald", id == "lapis_lazuli", id == "quartz", id == "prismarine_crystals", id == "nether_star":
		if sh = "gem"; id == "nether_star" {
			a = rgb3{226, 240, 240}
		}
	case suffixed(id, "_shard"), id == "disc_fragment_5", id == "armadillo_scute", id == "turtle_scute", id == "phantom_membrane", id == "nautilus_shell", id == "shulker_shell":
		sh = "shard"
	case suffixed(id, "_dye"), suffixed(id, "_dust"), id == "redstone", id == "sugar", id == "gunpowder", id == "bone_meal", suffixed(id, "_powder"), id == "ink_sac", id == "glow_ink_sac":
		if sh = "dust"; id == "bone_meal" {
			a = rgb3{232, 232, 220}
		} else if id == "ink_sac" {
			a = rgb3{44, 48, 60}
		} else if id == "glow_ink_sac" {
			a = rgb3{70, 200, 190}
		}
	case id == "ender_eye":
		sh, a, x = "eye", rgb3{70, 160, 120}, rgb3{240, 230, 130}
	case id == "ender_pearl", id == "snowball", id == "slime_ball", id == "magma_cream", id == "clay_ball", id == "fire_charge", id == "wind_charge", id == "heart_of_the_sea", id == "firework_star", id == "firefly_bush", id == "honeycomb":
		if sh = "ball"; id == "fire_charge" {
			a = rgb3{230, 110, 40}
		} else if id == "honeycomb" {
			a = rgb3{240, 166, 50}
		} else if id == "firework_star" {
			a = rgb3{120, 124, 134}
		}
	case holding(id, "apple"):
		if sh, a = "apple", (rgb3{206, 52, 46}); id != "apple" {
			a = matter["gold"]
		}
	case id == "bread":
		sh, a = "bread", rgb3{196, 142, 66}
	case holding(id, "beef", "mutton", "porkchop", "rotten_flesh", "rabbit_foot") && !holding(id, "bucket"):
		sh, a, x = "steak", rgb3{196, 66, 60}, rgb3{236, 190, 170}
		if strings.HasPrefix(id, "cooked") {
			a, x = rgb3{140, 84, 50}, rgb3{100, 58, 36}
		} else if id == "rotten_flesh" {
			a, x = rgb3{150, 96, 56}, rgb3{110, 130, 60}
		}
	case suffixed(id, "chicken", "rabbit"):
		if sh, a = "meat", (rgb3{236, 176, 160}); strings.HasPrefix(id, "cooked") {
			a = rgb3{190, 122, 60}
		}
	case suffixed(id, "cod", "salmon", "fish", "tropical_fish"):
		sh, a = "fish", map[bool]rgb3{true: {196, 88, 70}, false: {184, 160, 130}}[holding(id, "salmon")]
		if holding(id, "tropical") {
			a = rgb3{240, 130, 50}
		} else if holding(id, "puffer") {
			a = rgb3{240, 200, 70}
		}
	case suffixed(id, "carrot"):
		if sh, a = "carrot", (rgb3{246, 140, 36}); id == "golden_carrot" {
			a = matter["gold"]
		}
	case holding(id, "potato"), id == "beetroot", id == "chorus_fruit", id == "popped_chorus_fruit", id == "cocoa_beans", id == "glistering_melon_slice" && false:
		sh, a = "potato", map[string]rgb3{"potato": {214, 170, 90}, "baked_potato": {220, 150, 60}, "poisonous_potato": {180, 180, 80}, "beetroot": {170, 44, 56}, "chorus_fruit": {150, 104, 156}, "popped_chorus_fruit": {180, 140, 184}, "cocoa_beans": {136, 80, 44}}[id]
	case id == "cookie":
		sh, a, x = "cookie", rgb3{206, 140, 74}, rgb3{92, 54, 34}
	case suffixed(id, "melon_slice"):
		if sh, a = "slice", (rgb3{216, 66, 56}); id != "melon_slice" {
			a = matter["gold"]
		}
	case id == "cake":
		sh, a = "cake", rgb3{196, 132, 74}
	case id == "pumpkin_pie":
		sh, a = "pie", rgb3{222, 140, 60}
	case suffixed(id, "berries"):
		if sh, a = "berry", (rgb3{200, 40, 40}); id == "glow_berries" {
			a = rgb3{250, 170, 60}
		}
	case suffixed(id, "stew", "soup"), id == "bowl":
		sh, a, x = "bowl", rgb3{170, 104, 72}, rgb3{214, 160, 100}
		if id == "beetroot_soup" {
			a = rgb3{160, 40, 50}
		} else if id == "bowl" {
			a, x = stickDark, stickDark
		}
	case suffixed(id, "bottle"), holding(id, "potion"), id == "dragon_breath":
		sh = "bottle"
		switch id {
		case "glass_bottle":
			a = rgb3{186, 214, 222}
		case "honey_bottle":
			a = rgb3{246, 160, 40}
		case "experience_bottle":
			a = rgb3{186, 226, 70}
		case "dragon_breath":
			a = rgb3{214, 110, 196}
		case "ominous_bottle":
			a = rgb3{56, 100, 110}
		default:
			a = rgb3{74, 122, 226}
		}
	case suffixed(id, "bucket"):
		sh, x = "bucket", rgb3{198, 206, 212}
		switch id {
		case "bucket":
			a = rgb3{120, 130, 140}
		case "lava_bucket":
			a = rgb3{240, 120, 30}
		case "milk_bucket", "powder_snow_bucket":
			a = rgb3{244, 246, 248}
		default:
			a = rgb3{70, 126, 220}
		}
	case holding(id, "book") && !holding(id, "shelf"):
		sh, a, x = "book", rgb3{140, 86, 50}, rgb3{250, 210, 90}
		if id == "enchanted_book" {
			a = rgb3{130, 70, 160}
		}
	case id == "paper", suffixed(id, "banner_pattern"):
		sh = "paper"
	case suffixed(id, "map"):
		sh, a = "map", rgb3{90, 140, 210}
	case suffixed(id, "compass"), id == "clock":
		sh, a, x = "dial", rgb3{150, 156, 164}, rgb3{206, 50, 44}
		if id == "clock" {
			a, x = matter["gold"], rgb3{70, 90, 160}
		} else if id == "recovery_compass" {
			a = matter["echo"]
		}
	case id == "string", id == "web":
		sh = "stringy"
	case id == "leather", suffixed(id, "_hide"):
		sh = "hide"
	case id == "totem_of_undying":
		sh, a = "totem", matter["gold"]
	case strings.HasPrefix(id, "music_disc"), strings.HasPrefix(id, "record_"):
		sh, a = "disc", hashTone(id)
	case id == "goat_horn":
		sh, a = "horn", rgb3{170, 150, 124}
	case suffixed(id, "bundle"):
		if sh = "bag"; id == "bundle" {
			a = rgb3{180, 116, 68}
		}
	case suffixed(id, "_boat", "_raft"), id == "boat":
		if sh = "boat"; id == "boat" {
			a = woodTones["oak"]
		}
	case suffixed(id, "minecart"):
		sh = "cart"
	case id == "saddle", suffixed(id, "_harness"):
		if sh = "saddle"; id == "saddle" {
			a = rgb3{170, 92, 48}
		}
	case suffixed(id, "_seeds"), id == "nether_wart", id == "pitcher_pod":
		sh, a = "seeds", map[string]rgb3{"wheat_seeds": {110, 170, 60}, "pumpkin_seeds": {232, 222, 176}, "melon_seeds": {70, 58, 44}, "beetroot_seeds": {196, 160, 110}, "torchflower_seeds": {90, 180, 170}, "nether_wart": {166, 40, 44}, "pitcher_pod": {180, 120, 90}}[id]
	case id == "wheat":
		sh = "wheat"
	case id == "reeds", id == "sugar_cane", id == "kelp", id == "dried_kelp":
		if sh, a = "cane", (rgb3{150, 196, 110}); holding(id, "kelp") {
			a = rgb3{86, 128, 56}
		}
	case suffixed(id, "_head", "skull"):
		sh, a = "skull", map[string]rgb3{"creeper_head": {96, 176, 84}, "zombie_head": {90, 140, 80}, "player_head": {196, 146, 110}, "dragon_head": {44, 40, 50}, "piglin_head": {230, 156, 130}, "wither_skeleton_skull": {56, 58, 60}}[id]
		if a == (rgb3{}) {
			a = rgb3{206, 208, 204}
		}
	case suffixed(id, "_door"):
		sh = "door"
	case suffixed(id, "_sign"):
		sh = "sign"
	case suffixed(id, "banner"):
		sh, x = "flag", rgb3{240, 240, 236}
	case suffixed(id, "item_frame", "frame"):
		sh, a = "frame", rgb3{170, 124, 72}
	case id == "painting":
		sh, a = "scene", rgb3{150, 108, 60}
	case id == "armor_stand":
		sh = "stand"
	case id == "name_tag":
		sh = "tag"
	case id == "lead":
		sh = "rope"
	case suffixed(id, "_key"):
		if sh, a = "key", (rgb3{214, 140, 90}); holding(id, "ominous") {
			a = rgb3{60, 120, 130}
		}
	case id == "shears":
		sh = "shears"
	case id == "flint_and_steel":
		sh = "flint"
	case id == "spyglass":
		sh, a, x = "spyglass", rgb3{214, 134, 90}, rgb3{250, 210, 90}
	case id == "shield":
		sh, a = "shield", rgb3{130, 98, 62}
	case suffixed(id, "_sherd"):
		sh, a, x = "sherd", rgb3{178, 104, 78}, rgb3{120, 64, 50}
	case suffixed(id, "_smithing_template"):
		sh, a, x = "slab16", rgb3{96, 100, 110}, hashTone(id)
	case suffixed(id, "firework_rocket"):
		sh, a, x = "rocket", rgb3{206, 60, 50}, rgb3{70, 120, 200}
	case suffixed(id, "candle"):
		if sh = "candle"; id == "candle" {
			a = rgb3{236, 214, 164}
		}
	case id == "end_crystal":
		sh, a, x = "crystal", rgb3{200, 90, 200}, rgb3{230, 200, 240}
	case suffixed(id, "bed"):
		sh = "bed"
	case id == "hopper", id == "brewing_stand":
		sh = "hopper"
	case id == "flower_pot":
		sh, a = "pot", rgb3{176, 96, 70}
	case id == "bell":
		sh = "bell"
	case id == "cauldron":
		sh, a = "cauldron", rgb3{70, 126, 220}
	case suffixed(id, "_sapling", "propagule"):
		if sh, a = "sapling", (rgb3{96, 150, 60}); holding(id, "cherry") {
			a = rgb3{240, 176, 206}
		} else if holding(id, "pale") {
			a = rgb3{170, 174, 164}
		}
	}
	if sh != "" {
		if a == (rgb3{}) {
			a = hashTone(id)
		}
		return outlined(fromRows(shapes[sh], a, x))
	}
	if l, ok := blockLook(id); ok {
		return drawBlock(l)
	}
	if c, ok := blooms[id]; ok || holding(id, "tulip", "orchid", "flower", "blossom", "_coral") && !holding(id, "pot") {
		if !ok {
			c = toneOf(id)
		}
		return outlined(fromRows(shapes["flower"], c, rgb3{250, 220, 110}))
	}
	if l := lookOf(State{Name: "minecraft:" + id}); l.Shape == shPlant {
		return outlined(fromRows(shapes["leafy"], hexOf(l.Side), x))
	}
	return outlined(fromRows(shapes["mix"], a, rgb3{min(255, a[0]*1.3), min(255, a[1]*1.3), min(255, a[2]*1.3)}))
}

var blooms = map[string]rgb3{"poppy": {214, 48, 42}, "dandelion": {250, 214, 60}, "blue_orchid": {60, 170, 230}, "allium": {190, 130, 226}, "azure_bluet": {240, 244, 246}, "red_tulip": {216, 60, 48}, "orange_tulip": {240, 140, 50}, "white_tulip": {240, 244, 240}, "pink_tulip": {244, 180, 214}, "oxeye_daisy": {244, 246, 244},
	"cornflower": {90, 120, 230}, "lily_of_the_valley": {240, 246, 244}, "wither_rose": {48, 44, 46}, "torchflower": {250, 150, 60}, "sunflower": {250, 206, 50}, "lilac": {216, 160, 210}, "rose_bush": {214, 44, 40}, "peony": {240, 176, 210}, "pitcher_plant": {110, 150, 220}, "open_eyeblossom": {240, 140, 50}, "closed_eyeblossom": {150, 140, 140}, "cactus_flower": {240, 110, 160}, "wildflowers": {250, 220, 100}, "pink_petals": {246, 180, 210}}

// small is a 16-pixel picture being drawn.
type small [16][16]color.NRGBA

func fromRows(s string, a, x rgb3) *small {
	var p small
	rows := strings.Split(s, "|")
	w := 0
	for _, r := range rows {
		w = max(w, len(r))
	}
	ox, oy := (16-w)/2, (16-len(rows))/2
	for y, r := range rows {
		for i := range len(r) {
			if c, k, ok := paletteFor(r[i], a, x); ok && y+oy >= 0 && y+oy < 16 && i+ox < 16 {
				p[y+oy][i+ox] = shade3(c, k*(1+(speck(int32(i), int32(y), 61)-.5)*.1))
			}
		}
	}
	return &p
}

// toolIcon draws things held by one end, from the bottom left to the top right.
func toolIcon(id string, a rgb3) *small {
	var p small
	set := func(c rgb3, k float64, l ...[2]int) {
		for _, q := range l {
			if q[0] >= 0 && q[0] < 16 && q[1] >= 0 && q[1] < 16 {
				p[q[1]][q[0]] = shade3(c, k*(1+(speck(int32(q[0]), int32(q[1]), 62)-.5)*.14))
			}
		}
	}
	shaft := func(from, to int, a, b rgb3) {
		for i := from; i <= to; i++ {
			set(a, 1, [2]int{i - 1, 16 - i})
			set(b, 1, [2]int{i, 16 - i})
		}
	}
	area := func(k float64, x1, y1, x2, y2 int, in func(x, y int) bool) {
		for y := y1; y <= y2; y++ {
			for x := x1; x <= x2; x++ {
				if in(x, y) {
					set(a, k, [2]int{x, y})
				}
			}
		}
	}
	switch {
	case suffixed(id, "_sword"):
		for i := 5; i < 14; i++ {
			set(a, 1.08, [2]int{i, 15 - i})
			set(a, .74, [2]int{i + 1, 15 - i})
		}
		set(rgb3{84, 98, 108}, 1, [2]int{3, 9}, [2]int{4, 10}, [2]int{5, 11}, [2]int{6, 12}, [2]int{4, 9}, [2]int{5, 12})
		set(stick, 1, [2]int{3, 12}, [2]int{2, 13})
	case suffixed(id, "_pickaxe"):
		shaft(3, 12, stick, stickDark)
		area(1, 4, 2, 13, 11, func(x, y int) bool {
			return y == 2 && x > 4 && x < 12 || y == 3 && x > 3 && x < 13 || x == 12 && y > 2 && y < 11 || x == 13 && y > 3 && y < 11
		})
		set(a, .7, [2]int{13, 9}, [2]int{13, 10}, [2]int{4, 3}, [2]int{5, 3})
	case suffixed(id, "_axe"):
		shaft(3, 12, stick, stickDark)
		area(1, 7, 2, 12, 7, func(x, y int) bool { return x+y < 17 && x-y < 9 && !(x < 9 && y > 5) })
		set(a, .7, [2]int{7, 3}, [2]int{7, 4}, [2]int{7, 5})
	case suffixed(id, "_shovel"):
		shaft(3, 11, stick, stickDark)
		area(1, 9, 1, 15, 6, func(x, y int) bool { return abs(int32(x-12))+abs(int32(y-3)) < 4 && x < 15 && y > 0 })
		set(a, .72, [2]int{12, 6}, [2]int{13, 5}, [2]int{14, 4})
	case suffixed(id, "_hoe"):
		shaft(3, 12, stick, stickDark)
		area(1, 6, 2, 13, 4, func(x, y int) bool { return y == 2 && x < 13 || y == 3 && x > 6 || y == 4 && x > 11 })
		set(a, .72, [2]int{6, 3}, [2]int{7, 3}, [2]int{8, 3})
	case suffixed(id, "_spear"):
		shaft(2, 12, stick, stickDark)
		set(a, 1.1, [2]int{12, 2}, [2]int{13, 1}, [2]int{14, 1}, [2]int{13, 2}, [2]int{12, 3}, [2]int{11, 3})
		set(a, .72, [2]int{14, 2}, [2]int{13, 3}, [2]int{12, 4})
	case id == "trident":
		c := rgb3{90, 164, 152}
		shaft(2, 11, c, rgb3{58, 116, 110})
		set(c, 1.15, [2]int{12, 3}, [2]int{13, 2}, [2]int{14, 1}, [2]int{8, 3}, [2]int{9, 2}, [2]int{10, 1}, [2]int{9, 4}, [2]int{12, 6}, [2]int{13, 5}, [2]int{14, 4}, [2]int{11, 6}, [2]int{11, 7}, [2]int{8, 4})
	case id == "mace":
		shaft(3, 9, rgb3{150, 170, 210}, rgb3{100, 118, 160})
		a = rgb3{82, 86, 98}
		area(1, 8, 1, 14, 7, func(x, y int) bool { return !((x == 8 || x == 14) && (y == 1 || y == 7)) })
		set(a, 1.5, [2]int{9, 2}, [2]int{10, 2}, [2]int{9, 3})
		set(rgb3{170, 180, 200}, 1, [2]int{11, 4}, [2]int{12, 4}, [2]int{11, 5})
	case id == "brush":
		return fromRows(shapes["brush"], rgb3{214, 134, 90}, a)
	case suffixed(id, "fishing_rod", "on_a_stick"):
		shaft(3, 13, stick, stickDark)
		for y := 3; y < 12; y++ {
			set(rgb3{220, 224, 226}, 1, [2]int{14, y})
		}
		if id == "carrot_on_a_stick" {
			set(rgb3{246, 140, 36}, 1, [2]int{14, 12}, [2]int{13, 11}, [2]int{13, 12}, [2]int{13, 13}, [2]int{12, 13})
		} else {
			set(rgb3{206, 58, 48}, 1, [2]int{14, 12}, [2]int{14, 13}, [2]int{13, 12})
		}
	case id == "bow", id == "crossbow":
		for i := range 12 {
			t := float64(i) / 11 * math.Pi / 2
			x, y := 2.5+10.5*math.Sin(t), 13.5-10.5*math.Sin(math.Pi/2-t)
			_ = y
			set(stick, 1, [2]int{int(x), int(13.5 - 10.5*math.Cos(t))}, [2]int{int(x), int(13.5-10.5*math.Cos(t)) + 1})
		}
		for i := range 10 {
			set(rgb3{232, 234, 232}, 1, [2]int{3 + i, 4 + i})
		}
		if id == "crossbow" {
			for i := 3; i < 13; i++ {
				set(rgb3{110, 80, 50}, 1, [2]int{i, 15 - i}, [2]int{i, 16 - i})
			}
			set(matter["iron"], 1, [2]int{12, 2}, [2]int{13, 2}, [2]int{13, 3}, [2]int{12, 3})
		}
	case suffixed(id, "arrow"):
		for i := 4; i < 13; i++ {
			set(stick, 1, [2]int{i, 15 - i})
		}
		tip := rgb3{190, 196, 200}
		if id == "spectral_arrow" {
			tip = rgb3{250, 210, 90}
		} else if id == "tipped_arrow" {
			tip = rgb3{74, 122, 226}
		}
		set(tip, 1, [2]int{13, 2}, [2]int{12, 2}, [2]int{13, 3}, [2]int{11, 2}, [2]int{13, 4}, [2]int{12, 3})
		set(rgb3{238, 240, 238}, 1, [2]int{2, 12}, [2]int{3, 11}, [2]int{3, 12}, [2]int{4, 12}, [2]int{3, 13}, [2]int{2, 13}, [2]int{4, 13})
	case id == "feather":
		for i := 3; i < 14; i++ {
			set(rgb3{240, 242, 244}, 1, [2]int{i, 15 - i})
			if i > 5 {
				set(rgb3{216, 222, 228}, 1, [2]int{i - 1, 15 - i}, [2]int{i, 16 - i}, [2]int{i, 17 - i})
			}
		}
	default: // a stick, a rod or a bone
		c := map[string]rgb3{"stick": stick, "blaze_rod": matter["blaze"], "breeze_rod": matter["breeze"], "bone": matter["bone"], "bamboo": {140, 178, 70}}[id]
		if c == (rgb3{}) {
			c = stick
		}
		shaft(4, 12, c, rgb3{c[0] * .74, c[1] * .74, c[2] * .74})
		if id == "bone" {
			set(c, 1.05, [2]int{2, 11}, [2]int{4, 14}, [2]int{2, 13}, [2]int{3, 14}, [2]int{2, 12}, [2]int{3, 13}, [2]int{11, 2}, [2]int{12, 2}, [2]int{13, 4}, [2]int{13, 3}, [2]int{12, 3}, [2]int{13, 5})
		}
	}
	return &p
}

// outlined puts a dark edge round a small picture and doubles its size.
func outlined(p *small) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, iconPx, iconPx))
	for y := range 16 {
		for x := range 16 {
			c := p[y][x]
			if c.A == 0 {
				for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					if a, b := x+d[0], y+d[1]; a >= 0 && b >= 0 && a < 16 && b < 16 && p[b][a].A > 0 {
						c = color.NRGBA{16, 24, 28, 255}
					}
				}
			}
			if c.A > 0 {
				for i := range 4 {
					img.SetNRGBA(x*2+i&1, y*2+i>>1, c)
				}
			}
		}
	}
	return img
}
