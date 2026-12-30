package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Turning a picture into blocks. The phone shrinks it to one pixel a block and sends the colours; this finds the nearest
// block for each, spreading what's left over to its neighbours, so a few dozen colours can look like many more.

// paint is a block and the colour it shows, in terms of how different two colours look rather than how they're stored.
type paintChip struct {
	name string
	rgb  [3]float64
	lab  [3]float64
}

// okLab puts a colour where distances match what the eye sees.
func okLab(c [3]float64) [3]float64 {
	lin := func(v float64) float64 {
		if v = max(0, min(255, v)) / 255; v <= .04045 {
			return v / 12.92
		}
		return math.Pow((v+.055)/1.055, 2.4)
	}
	r, g, b := lin(c[0]), lin(c[1]), lin(c[2])
	l := math.Cbrt(.4122214708*r + .5363325363*g + .0514459929*b)
	m := math.Cbrt(.2119034982*r + .6806995451*g + .1073969566*b)
	s := math.Cbrt(.0883024619*r + .2817188376*g + .6299787005*b)
	return [3]float64{.2104542553*l + .7936177850*m - .0040720468*s, 1.9779984951*l - 2.4285922050*m + .4505937099*s, .0259040371*l + .7827717662*m - .8086757660*s}
}

var pictureSets = map[string][]string{}

var pictureOnce sync.Once

func pictureNames(set string) []string {
	pictureOnce.Do(func() {
		colours := strings.Fields("white orange magenta light_blue yellow lime pink gray light_gray cyan purple blue brown green red black")
		add := func(set, end string) {
			for _, c := range colours {
				pictureSets[set] = append(pictureSets[set], c+end)
			}
		}
		add("wool", "_wool")
		add("concrete", "_concrete")
		add("clay", "_terracotta")
		planks := strings.Fields("oak_planks spruce_planks birch_planks jungle_planks acacia_planks dark_oak_planks mangrove_planks cherry_planks bamboo_planks crimson_planks warped_planks pale_oak_planks")
		stone := strings.Fields(`stone smooth_stone andesite polished_andesite diorite polished_diorite granite polished_granite cobblestone deepslate polished_deepslate tuff calcite dripstone_block sandstone smooth_sandstone red_sandstone
			quartz_block smooth_quartz blackstone polished_blackstone basalt smooth_basalt netherrack nether_bricks red_nether_brick end_stone end_bricks purpur_block prismarine dark_prismarine obsidian bone_block packed_mud mud_bricks
			hardened_clay snow packed_ice blue_ice clay moss_block coal_block iron_block gold_block diamond_block emerald_block lapis_block redstone_block netherite_block raw_iron_block raw_copper_block raw_gold_block amethyst_block
			copper_block exposed_copper weathered_copper oxidized_copper brick_block honeycomb_block nether_wart_block warped_wart_block sculk resin_block`)
		pictureSets["survival"] = slices.Concat(pictureSets["wool"], pictureSets["clay"], planks, strings.Fields("stone smooth_stone andesite diorite granite cobblestone deepslate tuff sandstone smooth_sandstone red_sandstone netherrack blackstone basalt hardened_clay snow brick_block moss_block"))
		pictureSets["all"] = slices.Concat(pictureSets["wool"], pictureSets["concrete"], pictureSets["clay"], planks, stone)
	})
	return pictureSets[set]
}

// chips lists a set's blocks that this Minecraft has, with the colour of the side that will show.
func chips(set string, top bool) (l []paintChip) {
	seen := map[string]bool{}
	b := newBld("", 1)
	for _, n := range pictureNames(set) {
		full, ok := blockName(n)
		if !ok || seen[full] {
			continue
		}
		seen[full] = true
		k := lookOf(b.v.States[b.id(full)])
		if k.Shape != shCube || k.Clear || k.Glow {
			continue
		}
		v := k.Side
		if top {
			v = k.Top
		}
		q := hexOf(v)
		l = append(l, paintChip{full, q, okLab(q)})
	}
	return
}

// gap is a see-through pixel, where nothing is built.
const gap = -1

// blocksFor picks a block for every pixel, or a gap where it's see-through. mix spreads what each choice gets wrong over
// the pixels still to come.
func blocksFor(pix []byte, w, h int, l []paintChip, mix bool) []int {
	out := make([]int, w*h)
	left := make([][3]float64, w*h)
	for i := range left {
		for k := range 3 {
			left[i][k] = float64(pix[i*4+k])
		}
	}
	know := map[[3]uint8]int{}
	for y := range h {
		for n := range w {
			x := n
			if y&1 == 1 && mix { // back and forth, so the pattern doesn't lean one way
				x = w - 1 - n
			}
			if pix[(y*w+x)*4+3] < 128 {
				out[y*w+x] = gap
				continue
			}
			c := left[y*w+x]
			for k := range c {
				c[k] = max(0, min(255, c[k]))
			}
			key := [3]uint8{uint8(c[0]) &^ 1, uint8(c[1]) &^ 1, uint8(c[2]) &^ 1}
			best, ok := know[key]
			if !ok {
				q, far := okLab(c), math.Inf(1)
				for i, p := range l {
					dl, da, db := q[0]-p.lab[0], q[1]-p.lab[1], q[2]-p.lab[2]
					if d := dl*dl + 1.6*(da*da+db*db); d < far {
						best, far = i, d
					}
				}
				know[key] = best
			}
			out[y*w+x] = best
			if !mix {
				continue
			}
			dir := 1
			if y&1 == 1 {
				dir = -1
			}
			for k := range 3 {
				e := (c[k] - l[best].rgb[k]) * .72
				put := func(x, y int, f float64) {
					if x >= 0 && x < w && y < h {
						left[y*w+x][k] += e * f
					}
				}
				put(x+dir, y, 7./16)
				put(x-dir, y+1, 3./16)
				put(x, y+1, 5./16)
				put(x+dir, y+1, 1./16)
			}
		}
	}
	return out
}

var errBare = errors.New("There's nothing to build. The whole picture is see-through.")

// pictureModel builds the picture: standing up and facing south, or lying in the ground with north at the top.
func pictureModel(name string, ids []int, w, h int, l []paintChip, floor, frame bool) (*Model, error) {
	b := newBld(name, 1)
	f := int32(0)
	if frame {
		f = 1
	}
	W, H := int32(w), int32(h)
	put := func(x, y int32, s string) { // y counts down from the top of the picture
		if floor {
			b.set(x+f, 0, y+f, s)
		} else {
			b.set(x+f, H+f-y, 0, s)
		}
	}
	bare := 0
	for y := range H {
		for x := range W {
			if id := ids[y*W+x]; id == gap {
				bare++
			} else {
				put(x, y, l[id].name)
			}
		}
	}
	if frame {
		for x := -f; x < W+f; x++ {
			put(x, -1, "dark_oak_planks")
			put(x, H, "dark_oak_planks")
		}
		for y := range H {
			put(-1, y, "dark_oak_planks")
			put(W, y, "dark_oak_planks")
		}
	}
	if bare == len(ids) {
		return nil, errBare
	}
	m, err := b.finish()
	if err != nil {
		return nil, err
	}
	m.Name, m.Blend = name, !floor || bare > 0 // a wall stands on the ground as it is, and so does a shape cut out of a picture
	return m, nil
}

// frontImage draws a thin model from the south, a pixel to a block.
func (m *Model) frontImage() ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, int(m.W), int(m.H)))
	lk := make([]look, len(m.V.States))
	for i, st := range m.V.States {
		lk[i] = lookOf(st)
	}
	for y := range m.H {
		for x := range m.W {
			for z := m.D - 1; z >= 0; z-- {
				if id := m.V.At(x, y, z); id != 0 {
					c := rgb(lk[id].Side)
					img.SetNRGBA(int(x), int(m.H-1-y), color.NRGBA{c.R, c.G, c.B, 255})
					break
				}
			}
		}
	}
	var out bytes.Buffer
	err := png.Encode(&out, img)
	return out.Bytes(), err
}

const pictureMost = 256

func (s *studio) picturePost(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pw, _ := strconv.Atoi(q.Get("w"))
	ph, _ := strconv.Atoi(q.Get("h"))
	fail := func(err error) {
		w.Header().Set("Content-Type", "application/json")
		if q.Get("do") != "make" {
			w.WriteHeader(http.StatusBadRequest)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"error": friendly(err)})
	}
	if pw < 1 || ph < 1 || pw > pictureMost || ph > pictureMost {
		fail(errors.New("That picture is too big."))
		return
	}
	pix, err := io.ReadAll(io.LimitReader(r.Body, pictureMost*pictureMost*4+1))
	if err != nil || len(pix) != pw*ph*4 {
		fail(errors.New("The picture didn't arrive whole. Try again."))
		return
	}
	floor := q.Get("lay") == "floor"
	l := chips(q.Get("pal"), floor)
	if len(l) == 0 {
		l = chips("all", floor)
	}
	ids := blocksFor(pix, pw, ph, l, q.Get("mix") != "")
	if q.Get("do") == "make" {
		name := strings.TrimSpace(q.Get("name"))
		if name == "" {
			name = "My picture"
		}
		if n := []rune(name); len(n) > 40 {
			name = string(n[:40])
		}
		m, err := pictureModel(name, ids, pw, ph, l, floor, q.Get("frame") != "")
		if err != nil {
			fail(err)
			return
		}
		e, err := s.keep(m, "design", "Picture", nil)
		if err != nil {
			fail(errors.New("Your phone couldn't store it. Free up some space, then try again."))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"entry": e.ID})
		return
	}
	// Each block a few pixels across, with a hint of an edge, so it looks like blocks and not a blurry photo.
	f := b2i(q.Get("frame") != "")
	k := max(3, min(12, 720/max(pw, ph)))
	img := image.NewNRGBA(image.Rect(0, 0, (pw+2*f)*k, (ph+2*f)*k))
	wood := rgb(0x43301c)
	for y := range ph + 2*f {
		for x := range pw + 2*f {
			c := [3]float64{float64(wood.R), float64(wood.G), float64(wood.B)}
			if a, b := x-f, y-f; a >= 0 && b >= 0 && a < pw && b < ph {
				if ids[b*pw+a] == gap {
					continue
				}
				c = l[ids[b*pw+a]].rgb
			}
			for j := range k {
				for i := range k {
					g := 1.
					if i == 0 || j == 0 {
						g = 1.05
					} else if i == k-1 || j == k-1 {
						g = .9
					}
					img.SetNRGBA(x*k+i, y*k+j, color.NRGBA{uint8(min(255, c[0]*g)), uint8(min(255, c[1]*g)), uint8(min(255, c[2]*g)), 255})
				}
			}
		}
	}
	var out bytes.Buffer
	_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, img)
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(out.Bytes())
}
