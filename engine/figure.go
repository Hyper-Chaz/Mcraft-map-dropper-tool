package main

import (
	"encoding/json"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

// A player's character, worked out from the skin the console sends: which boxes it's made of, and which part of the skin
// goes on each side of each box. Simple skins use the game's standard body. Ones made in the character creator bring a
// shape of their own. Armour and whatever they're holding are drawn on top, with pictures of MapDrop's own.

// limbs are the parts that move by themselves.
var limbs = []string{"body", "head", "rightarm", "leftarm", "rightleg", "leftleg"}

// vert is a corner of a triangle: where it is, which way it faces, where on the picture it is, and which limb it's on.
// The character faces +Z, and a block is 16 units.
type vert struct {
	p, n [3]float64
	u, v float64
	limb int
	glow bool // it's enchanted
}

type figure struct {
	img   *image.NRGBA
	verts []vert // three to a triangle, with u and v in pixels of img
	pivot [6][3]float64
}

var standPivot = [6][3]float64{{0, 24, 0}, {0, 24, 0}, {-5, 22, 0}, {5, 22, 0}, {-1.9, 12, 0}, {1.9, 12, 0}}

type geoCube struct {
	Origin   [3]float64
	Size     [3]float64
	UV       json.RawMessage
	Inflate  *float64
	Mirror   *bool
	Pivot    *[3]float64
	Rotation *[3]float64
}

type geoMesh struct {
	Normalized bool `json:"normalized_uvs"`
	Positions  [][3]float64
	Normals    [][3]float64
	UVs        [][2]float64 `json:"uvs"`
	Polys      json.RawMessage
}

type geoBone struct {
	Name     string
	Parent   string
	Pivot    [3]float64
	Rotation [3]float64
	Bind     [3]float64 `json:"bind_pose_rotation"`
	Mirror   bool
	Inflate  float64
	Never    bool `json:"neverRender"`
	Cubes    []geoCube
	Mesh     *geoMesh `json:"poly_mesh"`
}

// standard is the game's own body, for skins that don't bring a shape.
func standard(slim, old bool) []geoBone {
	f := func(v float64) *float64 { return &v }
	uv := func(u, v int) json.RawMessage { b, _ := json.Marshal([2]int{u, v}); return b }
	arm, at := 4.0, -8.0
	if slim {
		arm, at = 3, -7
	}
	l := []geoBone{
		{Name: "body", Pivot: standPivot[0], Cubes: []geoCube{{Origin: [3]float64{-4, 12, -2}, Size: [3]float64{8, 12, 4}, UV: uv(16, 16)}}},
		{Name: "head", Pivot: standPivot[1], Cubes: []geoCube{{Origin: [3]float64{-4, 24, -4}, Size: [3]float64{8, 8, 8}, UV: uv(0, 0)}, {Origin: [3]float64{-4, 24, -4}, Size: [3]float64{8, 8, 8}, UV: uv(32, 0), Inflate: f(.5)}}},
		{Name: "rightArm", Pivot: standPivot[2], Cubes: []geoCube{{Origin: [3]float64{at, 12, -2}, Size: [3]float64{arm, 12, 4}, UV: uv(40, 16)}}},
		{Name: "leftArm", Pivot: standPivot[3], Cubes: []geoCube{{Origin: [3]float64{4, 12, -2}, Size: [3]float64{arm, 12, 4}, UV: uv(32, 48)}}},
		{Name: "rightLeg", Pivot: standPivot[4], Cubes: []geoCube{{Origin: [3]float64{-4, 0, -2}, Size: [3]float64{4, 12, 4}, UV: uv(0, 16)}}},
		{Name: "leftLeg", Pivot: standPivot[5], Cubes: []geoCube{{Origin: [3]float64{0, 0, -2}, Size: [3]float64{4, 12, 4}, UV: uv(16, 48)}}},
	}
	if old { // half-height skins share one side for both
		l[3].Cubes[0].UV, l[3].Mirror = uv(40, 16), true
		l[5].Cubes[0].UV, l[5].Mirror = uv(0, 16), true
		return l
	}
	for i, at := range [][2]int{{16, 32}, {}, {40, 32}, {48, 48}, {0, 32}, {0, 48}} { // the second layer
		if i != 1 {
			c := l[i].Cubes[0]
			c.UV, c.Inflate = uv(at[0], at[1]), f(.25)
			l[i].Cubes = append(l[i].Cubes, c)
		}
	}
	return l
}

// shapeOf finds the skin's own bones and the size of picture they were made for.
func shapeOf(sk *protocol.Skin) (bones []geoBone, w, h float64) {
	var patch struct {
		Geometry struct{ Default string }
	}
	_ = json.Unmarshal(sk.SkinResourcePatch, &patch)
	want := patch.Geometry.Default
	var top map[string]json.RawMessage
	if json.Unmarshal(sk.SkinGeometry, &top) != nil || want == "" {
		return nil, 0, 0
	}
	if raw := top["minecraft:geometry"]; raw != nil {
		var l []struct {
			Description struct {
				Identifier string
				W          float64 `json:"texture_width"`
				H          float64 `json:"texture_height"`
			}
			Bones []geoBone
		}
		if json.Unmarshal(raw, &l) != nil {
			return nil, 0, 0
		}
		for _, g := range l {
			if g.Description.Identifier == want {
				return g.Bones, g.Description.W, g.Description.H
			}
		}
		return nil, 0, 0
	}
	for k, raw := range top { // the older way, where one shape can build on another
		if n, _, _ := strings.Cut(k, ":"); n == want {
			var g struct {
				Bones []geoBone
				W     float64 `json:"texturewidth"`
				H     float64 `json:"textureheight"`
			}
			if json.Unmarshal(raw, &g) == nil {
				return g.Bones, g.W, g.H
			}
		}
	}
	return nil, 0, 0
}

// figureOf works a skin out for drawing. Anything that can't be read falls back to the standard body.
func figureOf(sk *protocol.Skin, name string) *figure {
	f := &figure{pivot: standPivot}
	if sk != nil && sk.SkinImageWidth > 0 && uint64(sk.SkinImageWidth)*uint64(sk.SkinImageHeight)*4 == uint64(len(sk.SkinData)) && sk.SkinImageWidth <= 2048 && sk.SkinImageHeight <= 2048 {
		f.img = &image.NRGBA{Pix: sk.SkinData, Stride: int(sk.SkinImageWidth) * 4, Rect: image.Rect(0, 0, int(sk.SkinImageWidth), int(sk.SkinImageHeight))}
	}
	if f.img == nil {
		f.img = plainSkin(name)
		f.build(standard(false, false), 64, 64)
		return f
	}
	iw, ih := float64(sk.SkinImageWidth), float64(sk.SkinImageHeight)
	bones, w, h := shapeOf(sk)
	if len(bones) > 0 {
		if w == 0 {
			w = 64
		}
		if h == 0 {
			h = 64
		}
		f.build(bones, w, h)
	}
	n := 0
	for i := 0; i < len(f.verts); i += 3 { // a shape that shows almost nothing isn't one that could be read
		if f.seen(i) {
			n++
		}
	}
	if n < 24 {
		slim := strings.Contains(strings.ToLower(string(sk.SkinResourcePatch)), "slim") || sk.ArmSize == protocol.ArmSizeSlim && !strings.Contains(string(sk.SkinResourcePatch), "geometry.humanoid.custom\"")
		f.verts = nil
		f.pivot = standPivot
		if old := iw == 2*ih; old {
			f.build(standard(slim, true), 64, 32)
		} else {
			f.build(standard(slim, false), 64, 64)
		}
	}
	return f
}

// seen says whether a triangle has anything drawn on it.
func (f *figure) seen(i int) bool {
	a, b, c := f.verts[i], f.verts[i+1], f.verts[i+2]
	x, y := int((a.u+b.u+c.u)/3), int((a.v+b.v+c.v)/3)
	return image.Pt(x, y).In(f.img.Rect) && f.img.NRGBAAt(x, y).A > 0
}

type mat [4][3]float64 // three columns, then the move

func (m mat) at(p [3]float64) (o [3]float64) {
	for i := range o {
		o[i] = m[0][i]*p[0] + m[1][i]*p[1] + m[2][i]*p[2] + m[3][i]
	}
	return
}

func (m mat) turn(p [3]float64) (o [3]float64) {
	for i := range o {
		o[i] = m[0][i]*p[0] + m[1][i]*p[1] + m[2][i]*p[2]
	}
	return
}

func (m mat) then(k mat) (o mat) { // k first, then m
	for i := range 3 {
		o[i] = m.turn(k[i])
	}
	o[3] = m.at(k[3])
	return
}

var still = mat{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {}}

// turnAbout turns round a point. Angles are in the shape file's own terms, where X runs the other way.
func turnAbout(p, deg [3]float64) mat {
	if deg == [3]float64{} {
		return still
	}
	x, y, z := -deg[0]*math.Pi/180, -deg[1]*math.Pi/180, deg[2]*math.Pi/180
	sx, cx, sy, cy, sz, cz := math.Sin(x), math.Cos(x), math.Sin(y), math.Cos(y), math.Sin(z), math.Cos(z)
	rx := mat{{1, 0, 0}, {0, cx, sx}, {0, -sx, cx}, {}}
	ry := mat{{cy, 0, -sy}, {0, 1, 0}, {sy, 0, cy}, {}}
	rz := mat{{cz, sz, 0}, {-sz, cz, 0}, {0, 0, 1}, {}}
	r := rz.then(ry).then(rx)
	q := r.turn(p)
	r[3] = [3]float64{p[0] - q[0], p[1] - q[1], p[2] - q[2]}
	return r
}

// flip goes between the shape file, whose X runs the other way, and the space it's turned in.
func flip(p [3]float64) [3]float64 { return [3]float64{-p[0], p[1], p[2]} }

func (f *figure) build(bones []geoBone, w, h float64) {
	by := map[string]int{}
	for i, b := range bones {
		by[strings.ToLower(b.Name)] = i
	}
	sx, sy := float64(f.img.Rect.Dx())/w, float64(f.img.Rect.Dy())/h
	limbOf := func(i int) int {
		for n := 0; n < 32; n++ {
			if k := slices.Index(limbs, strings.ToLower(bones[i].Name)); k > 0 {
				return k
			}
			j, ok := by[strings.ToLower(bones[i].Parent)]
			if !ok || j == i {
				break
			}
			i = j
		}
		return 0
	}
	var turned func(i, n int) mat
	turned = func(i, n int) mat {
		b := bones[i]
		m := turnAbout(flip(b.Pivot), [3]float64{b.Rotation[0] + b.Bind[0], b.Rotation[1] + b.Bind[1], b.Rotation[2] + b.Bind[2]})
		if j, ok := by[strings.ToLower(b.Parent)]; ok && j != i && n < 32 {
			m = turned(j, n+1).then(m)
		}
		return m
	}
	for i, b := range bones {
		n := strings.ToLower(b.Name)
		if k := slices.Index(limbs, n); k > 0 {
			f.pivot[k] = [3]float64{b.Pivot[0], b.Pivot[1], -b.Pivot[2]}
		}
		if b.Never || n == "cape" || len(b.Cubes) == 0 && b.Mesh == nil {
			continue
		}
		m, limb := turned(i, 0), limbOf(i)
		for _, c := range b.Cubes {
			inf, mir, k := b.Inflate, b.Mirror, m
			if c.Inflate != nil {
				inf = *c.Inflate
			}
			if c.Mirror != nil {
				mir = *c.Mirror
			}
			if c.Rotation != nil {
				p := [3]float64{}
				if c.Pivot != nil {
					p = *c.Pivot
				}
				k = m.then(turnAbout(flip(p), *c.Rotation))
			}
			f.cube(c, inf, mir, k, limb, sx, sy)
		}
		if b.Mesh != nil {
			f.mesh(b.Mesh, m, limb, sx, sy, w, h)
		}
	}
}

// put adds a flat four-sided face, given round its edge, with the picture's corners in the same order.
func (f *figure) put(q [4][3]float64, n [3]float64, uv [4][2]float64, limb int, glow bool) {
	for _, i := range []int{0, 1, 2, 0, 2, 3} {
		f.verts = append(f.verts, vert{q[i], n, uv[i][0], uv[i][1], limb, glow})
	}
}

// side is where on the picture one face of a box comes from: its corner and size, which may run backwards.
type side struct{ u, v, w, h float64 }

// faces lists a box's six faces round its edge from the picture's top left, in the shape file's own terms: front, back,
// the player's right, their left, top and bottom.
func boxFaces(a, b [3]float64) [6][4][3]float64 {
	x1, y1, z1, x2, y2, z2 := a[0], a[1], a[2], b[0], b[1], b[2]
	return [6][4][3]float64{
		{{x1, y2, z1}, {x2, y2, z1}, {x2, y1, z1}, {x1, y1, z1}},
		{{x2, y2, z2}, {x1, y2, z2}, {x1, y1, z2}, {x2, y1, z2}},
		{{x1, y2, z2}, {x1, y2, z1}, {x1, y1, z1}, {x1, y1, z2}},
		{{x2, y2, z1}, {x2, y2, z2}, {x2, y1, z2}, {x2, y1, z1}},
		{{x1, y2, z2}, {x2, y2, z2}, {x2, y2, z1}, {x1, y2, z1}},
		{{x1, y1, z2}, {x2, y1, z2}, {x2, y1, z1}, {x1, y1, z1}},
	}
}

var boxNormals = [6][3]float64{{0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}, {0, 1, 0}, {0, -1, 0}}

func (f *figure) cube(c geoCube, inf float64, mirror bool, m mat, limb int, sx, sy float64) {
	w, h, d := c.Size[0], c.Size[1], c.Size[2]
	var s [6]side
	var on [6]bool
	var at [2]float64
	if json.Unmarshal(c.UV, &at) == nil {
		u, v, W, H, D := at[0], at[1], math.Floor(w), math.Floor(h), math.Floor(d)
		s = [6]side{{u + D, v + D, W, H}, {u + 2*D + W, v + D, W, H}, {u, v + D, D, H}, {u + D + W, v + D, D, H}, {u + D, v, W, D}, {u + D + W, v, W, D}}
		on = [6]bool{true, true, true, true, true, true}
		if mirror {
			s[2], s[3] = s[3], s[2]
			for i := range s {
				s[i].u, s[i].w = s[i].u+s[i].w, -s[i].w
			}
		}
	} else {
		var faces map[string]struct {
			UV   [2]float64
			Size *[2]float64 `json:"uv_size"`
		}
		if json.Unmarshal(c.UV, &faces) != nil {
			return
		}
		for i, n := range []string{"north", "south", "east", "west", "up", "down"} {
			if e, ok := faces[n]; ok {
				z := [2]float64{[]float64{w, w, d, d, w, w}[i], []float64{h, h, h, h, d, d}[i]}
				if e.Size != nil {
					z = *e.Size
				}
				s[i], on[i] = side{e.UV[0], e.UV[1], z[0], z[1]}, true
			}
		}
	}
	a := [3]float64{c.Origin[0] - inf, c.Origin[1] - inf, c.Origin[2] - inf}
	b := [3]float64{c.Origin[0] + w + inf, c.Origin[1] + h + inf, c.Origin[2] + d + inf}
	for i, q := range boxFaces(a, b) {
		if !on[i] {
			continue
		}
		f.put(place4(m, q), out(m, boxNormals[i]), corners(s[i], sx, sy), limb, false)
	}
}

func corners(s side, sx, sy float64) [4][2]float64 {
	return [4][2]float64{{s.u * sx, s.v * sy}, {(s.u + s.w) * sx, s.v * sy}, {(s.u + s.w) * sx, (s.v + s.h) * sy}, {s.u * sx, (s.v + s.h) * sy}}
}

// place4 and out turn points and directions from the shape file into the space they're drawn in.
func place4(m mat, q [4][3]float64) (o [4][3]float64) {
	for i, p := range q {
		p = m.at(flip(p))
		o[i] = [3]float64{-p[0], p[1], -p[2]}
	}
	return
}

func out(m mat, n [3]float64) [3]float64 {
	n = m.turn(flip(n))
	return [3]float64{-n[0], n[1], -n[2]}
}

func (f *figure) mesh(g *geoMesh, m mat, limb int, sx, sy, w, h float64) {
	var polys [][][3]int
	var word string
	if json.Unmarshal(g.Polys, &word) == nil {
		n := 3
		if strings.HasPrefix(word, "quad") {
			n = 4
		}
		for i := 0; i+n <= len(g.Positions); i += n {
			var p [][3]int
			for k := range n {
				p = append(p, [3]int{i + k, i + k, i + k})
			}
			polys = append(polys, p)
		}
	} else if json.Unmarshal(g.Polys, &polys) != nil {
		return
	}
	for _, p := range polys {
		if len(p) < 3 || len(p) > 4 {
			continue
		}
		var q [4][3]float64
		var uv [4][2]float64
		n, ok := [3]float64{0, 1, 0}, true
		for i := range 4 {
			c := p[min(i, len(p)-1)]
			if c[0] < 0 || c[0] >= len(g.Positions) || c[2] < 0 || c[2] >= len(g.UVs) {
				ok = false
				break
			}
			q[i] = g.Positions[c[0]]
			t := g.UVs[c[2]]
			if g.Normalized {
				uv[i] = [2]float64{t[0] * w * sx, (1 - t[1]) * h * sy}
			} else {
				uv[i] = [2]float64{t[0] * sx, (h - t[1]) * sy}
			}
			if c[1] >= 0 && c[1] < len(g.Normals) {
				n = g.Normals[c[1]]
			}
		}
		if ok {
			f.put(place4(m, q), out(m, n), uv, limb, false)
		}
	}
}

// face draws the front of the head, for lists and the map.
func (f *figure) face() *image.NRGBA {
	const px = 64
	img := image.NewNRGBA(image.Rect(0, 0, px, px))
	depth := make([]float64, px*px)
	for i := range depth {
		depth[i] = -1e9
	}
	for i := 0; i+2 < len(f.verts); i += 3 {
		a, b, c := f.verts[i], f.verts[i+1], f.verts[i+2]
		if a.limb != 1 || a.n[2] < .3 {
			continue
		}
		X := func(v vert) float64 { return (v.p[0] + 4.25) / 8.5 * px }
		Y := func(v vert) float64 { return (32.25 - v.p[1]) / 8.5 * px }
		ax, ay, bx, by, cx, cy := X(a), Y(a), X(b), Y(b), X(c), Y(c)
		area := (bx-ax)*(cy-ay) - (cx-ax)*(by-ay)
		if math.Abs(area) < 1e-6 {
			continue
		}
		for y := max(0, int(min(ay, by, cy))); y <= min(px-1, int(max(ay, by, cy))); y++ {
			for x := max(0, int(min(ax, bx, cx))); x <= min(px-1, int(max(ax, bx, cx))); x++ {
				fx, fy := float64(x)+.5, float64(y)+.5
				u := ((bx-fx)*(cy-fy) - (cx-fx)*(by-fy)) / area
				v := ((cx-fx)*(ay-fy) - (ax-fx)*(cy-fy)) / area
				w := 1 - u - v
				if u < -1e-9 || v < -1e-9 || w < -1e-9 {
					continue
				}
				z := a.p[2]*u + b.p[2]*v + c.p[2]*w
				if z <= depth[y*px+x] {
					continue
				}
				tx, ty := int(a.u*u+b.u*v+c.u*w), int(a.v*u+b.v*v+c.v*w)
				if !image.Pt(tx, ty).In(f.img.Rect) {
					continue
				}
				if q := f.img.NRGBAAt(tx, ty); q.A > 127 {
					depth[y*px+x] = z
					q.A = 255
					img.SetNRGBA(x, y, q)
				}
			}
		}
	}
	return img
}

// shapeOut is a character ready for the phone to draw.
type shapeOut struct {
	V     []float32     `json:"v"` // eight numbers to a corner: place, way it faces, then the picture's u and v from 0 to 1
	L     []int         `json:"l"` // which limb each corner is on, with 8 added if it's enchanted
	Pivot [6][3]float64 `json:"pivot"`
	Held  bool          `json:"held"`
}

// dressed puts armour and whatever's held on the character. The picture has the skin on its left and everything else in
// a strip on its right.
func (f *figure) dressed(wear [wearAll]*gear) (*shapeOut, *image.NRGBA) {
	sw, sh := f.img.Rect.Dx(), f.img.Rect.Dy()
	img := image.NewNRGBA(image.Rect(0, 0, sw+64, max(sh, 192)))
	for y := range sh {
		for x := range sw {
			q := f.img.NRGBAAt(x, y)
			if q.A > 0 && q.A < 128 {
				q.A = 128
			}
			img.SetNRGBA(x, y, q)
		}
	}
	d := &figure{img: img, pivot: f.pivot, verts: slices.Clone(f.verts)}
	base := len(d.verts)
	box := func(o, s [3]float64, inf float64, u, v float64, limb int, glow bool, paint func(face, x, y int) color.NRGBA) {
		W, H, D := s[0], s[1], s[2]
		at := [6]side{{u + D, v + D, W, H}, {u + 2*D + W, v + D, W, H}, {u, v + D, D, H}, {u + D + W, v + D, D, H}, {u + D, v, W, D}, {u + D + W, v, W, D}}
		a := [3]float64{o[0] - inf, o[1] - inf, o[2] - inf}
		b := [3]float64{o[0] + W + inf, o[1] + H + inf, o[2] + D + inf}
		for i, q := range boxFaces(a, b) {
			any := false
			for y := range int(at[i].h) {
				for x := range int(at[i].w) {
					c := paint(i, x, y)
					any = any || c.A > 0
					img.SetNRGBA(sw+int(at[i].u)+x, int(at[i].v)+y, c)
				}
			}
			if any {
				e := at[i]
				e.u += float64(sw)
				d.put(place4(still, q), out(still, boxNormals[i]), corners(e, 1, 1), limb, glow)
			}
		}
	}
	none := color.NRGBA{}
	if g := wear[wearHead]; g != nil {
		if m, ok := metal(g); ok {
			box([3]float64{-4, 24, -4}, [3]float64{8, 8, 8}, 1, 0, 0, 1, len(g.Ench) > 0, func(i, x, y int) color.NRGBA {
				switch {
				case i == 5, i == 0 && y > 2 && x > 0 && x < 7, i == 0 && y > 5, i != 4 && y > 5:
					return none
				case y == 2 && i == 0, i != 4 && y == 5:
					return m.at(i, x, y, .72)
				}
				return m.at(i, x, y, 1)
			})
		} else if blockItem(g.ID) || strings.Contains(g.ID, "head") || strings.Contains(g.ID, "skull") { // a carved pumpkin or a head
			t := blockSkin(g.ID)
			box([3]float64{-4, 24, -4}, [3]float64{8, 8, 8}, .9, 0, 0, 1, false, func(i, x, y int) color.NRGBA { return t(i, x*2, y*2) })
		}
	}
	if g := wear[wearChest]; g != nil && g.ID != "elytra" {
		if m, ok := metal(g); ok {
			glow := len(g.Ench) > 0
			box([3]float64{-4, 12, -2}, [3]float64{8, 12, 4}, 1.01, 0, 16, 0, glow, func(i, x, y int) color.NRGBA {
				switch {
				case i == 5, i == 4 && x > 1 && x < 6, i == 0 && y < 2 && x > 1 && x < 6, i < 4 && y > 10:
					return none
				case i < 4 && y == 10, i == 0 && (x == 0 || x == 7) && y > 2, i == 0 && y == 2 && x > 1 && x < 6:
					return m.at(i, x, y, .72)
				case i == 0 && (y == 4 || y == 5) && (x == 3 || x == 4):
					return m.at(i, x, y, 1.2)
				}
				return m.at(i, x, y, 1)
			})
			for k, o := range []float64{-8, 4} {
				box([3]float64{o, 12, -2}, [3]float64{4, 12, 4}, 1, 24+float64(k)*16, 16, 2+k, glow, func(i, x, y int) color.NRGBA {
					switch {
					case i == 5, i < 4 && y > 5:
						return none
					case i < 4 && y == 5:
						return m.at(i+7*k, x, y, .72)
					}
					return m.at(i+7*k, x, y, 1)
				})
			}
		}
	}
	if g := wear[wearChest]; g != nil && g.ID == "elytra" {
		m := material{c: [3]float64{140, 138, 164}, rough: .06}
		for _, s := range []float64{-1, 1} { // folded behind, like a beetle's
			c := geoCube{Origin: [3]float64{min(0, s*9.5), 6, 2.6}, Size: [3]float64{9.5, 18, 1}}
			r := turnAbout([3]float64{}, [3]float64{})
			for i, q := range boxFaces(c.Origin, [3]float64{c.Origin[0] + 9.5, 24, 3.6}) {
				for y := range 18 {
					for x := range 10 {
						u := x
						if s < 0 {
							u = 9 - x
						}
						k := m.at(i, x, y, 1-float64(y%4)/14)
						if y > 11+u/2 || y < u-7 {
							k = none
						}
						img.SetNRGBA(sw+x, 64+y, k)
					}
				}
				if i < 2 {
					e := side{float64(sw), 64, 9.5, 18}
					if (i == 0) == (s > 0) {
						e.u, e.w = e.u+9.5, -9.5
					}
					d.put(place4(r, q), out(r, boxNormals[i]), corners(e, 1, 1), 0, len(g.Ench) > 0)
				}
			}
		}
	}
	if g := wear[wearLegs]; g != nil {
		if m, ok := metal(g); ok {
			glow := len(g.Ench) > 0
			box([3]float64{-4, 12, -2}, [3]float64{8, 12, 4}, .5, 0, 96, 0, glow, func(i, x, y int) color.NRGBA {
				if i > 3 || y < 8 {
					return none
				}
				return m.at(i, x, y, map[bool]float64{true: .72, false: .95}[y == 8])
			})
			for k, o := range []float64{-4, 0} {
				box([3]float64{o, 0, -2}, [3]float64{4, 12, 4}, .5, 24+float64(k)*16, 96, 4+k, glow, func(i, x, y int) color.NRGBA {
					if i > 3 || y > 8 {
						return none
					}
					return m.at(i+9*k, x, y, map[bool]float64{true: .72, false: .95}[y == 8 || y == 4 && i == 0])
				})
			}
		}
	}
	if g := wear[wearFeet]; g != nil {
		if m, ok := metal(g); ok {
			for k, o := range []float64{-4, 0} {
				box([3]float64{o, 0, -2}, [3]float64{4, 12, 4}, 1, 24+float64(k)*16, 32, 4+k, len(g.Ench) > 0, func(i, x, y int) color.NRGBA {
					switch {
					case i == 4, i < 4 && y < 7:
						return none
					case i < 4 && y == 7:
						return m.at(i+5*k, x, y, .72)
					}
					return m.at(i+5*k, x, y, 1)
				})
			}
		}
	}
	held := false
	for k, g := range []*gear{wear[wearHand], wear[wearOff]} {
		if g == nil {
			continue
		}
		held = held || k == 0
		sgn := []float64{1, -1}[k]
		limb, glow := 2+k, len(g.Ench) > 0
		ox := float64(sw + k*32)
		if blockItem(g.ID) { // a small block in the hand
			t := blockSkin(g.ID)
			for i, q := range boxFaces([3]float64{-6 - 2.5, 9.5, -7}, [3]float64{-6 + 2.5, 14.5, -2}) {
				for y := range 16 {
					for x := range 16 {
						img.SetNRGBA(int(ox)+x+(i&1)*16, 128+y+(i>>1)*16, t(i, x, y))
					}
				}
				e := side{ox + float64(i&1)*16, 128 + float64(i>>1)*16, 16, 16}
				for j := range q {
					q[j][0] *= sgn
				}
				if sgn < 0 {
					q = [4][3]float64{q[1], q[0], q[3], q[2]}
				}
				n := boxNormals[i]
				n[0] *= sgn
				d.put(place4(still, q), out(still, n), corners(e, 1, 1), limb, glow)
			}
			continue
		}
		ic := iconOf(g.ID)
		for y := range 16 {
			for x := range 16 {
				img.SetNRGBA(int(ox)+x, 176+y, ic.NRGBAAt(x*2+1, y*2+1))
			}
		}
		// The picture, a sixteenth of a block thick, held out in front. Tools lean forward, and other things stand up.
		tool := heldByEnd(g.ID)
		size := map[bool]float64{true: 15, false: 8}[tool]
		px := size / 16
		put := func(x, y, z float64) [3]float64 { // from the picture's own plane to the hand
			gx, gy := 2.6*px, 13.2*px // where on it the hand is
			if !tool {
				gx, gy = 8*px, 13*px
			}
			a, b := x*px-gx, gy-y*px
			if tool {
				c, s := math.Cos(.35), math.Sin(.35)
				a, b = a*c+b*s, -a*s+b*c
			}
			return [3]float64{(-6 + z*px) * sgn, 12.8 + b, -1.2 - a}
		}
		solid := func(x, y int) bool {
			return x >= 0 && y >= 0 && x < 16 && y < 16 && ic.NRGBAAt(x*2+1, y*2+1).A > 0
		}
		e := side{ox, 176, 16, 16}
		for z, n := range map[float64][3]float64{-.5: {-1, 0, 0}, .5: {1, 0, 0}} {
			q := [4][3]float64{put(0, 0, z), put(16, 0, z), put(16, 16, z), put(0, 16, z)}
			n[0] *= sgn
			d.put(place4(still, q), out(still, n), corners(e, 1, 1), limb, glow)
		}
		for y := range 16 {
			for x := range 16 {
				if !solid(x, y) {
					continue
				}
				X, Y := float64(x), float64(y)
				dot := [4][2]float64{}
				for i := range dot {
					dot[i] = [2]float64{ox + X + .5, 176 + Y + .5}
				}
				edge := func(on bool, x1, y1, x2, y2 float64, n [3]float64) {
					if on {
						d.put(place4(still, [4][3]float64{put(x1, y1, -.5), put(x2, y2, -.5), put(x2, y2, .5), put(x1, y1, .5)}), out(still, n), dot, limb, glow)
					}
				}
				edge(!solid(x, y-1), X, Y, X+1, Y, [3]float64{0, 1, 0})
				edge(!solid(x, y+1), X, Y+1, X+1, Y+1, [3]float64{0, -1, 0})
				edge(!solid(x-1, y), X, Y, X, Y+1, [3]float64{0, 0, 1})
				edge(!solid(x+1, y), X+1, Y, X+1, Y+1, [3]float64{0, 0, -1})
			}
		}
	}
	o := &shapeOut{Pivot: d.pivot, Held: held}
	W, H := float64(img.Rect.Dx()), float64(img.Rect.Dy())
	r := func(v float64) float32 { return float32(math.Round(v*1e4) / 1e4) }
	for i := 0; i+2 < len(d.verts); i += 3 {
		if i < base && !d.seen(i) && !d.partly(i) { // blank parts of the skin
			continue
		}
		for _, v := range d.verts[i : i+3] {
			o.V = append(o.V, r(v.p[0]), r(v.p[1]), r(v.p[2]), r(v.n[0]), r(v.n[1]), r(v.n[2]), r(v.u/W), r(v.v/H))
			o.L = append(o.L, v.limb+8*b2i(v.glow))
		}
	}
	return o, img
}

// partly looks over a triangle's whole patch of the picture for anything drawn there.
func (f *figure) partly(i int) bool {
	a, b, c := f.verts[i], f.verts[i+1], f.verts[i+2]
	for y := int(min(a.v, b.v, c.v)); y <= int(max(a.v, b.v, c.v)); y++ {
		for x := int(min(a.u, b.u, c.u)); x <= int(max(a.u, b.u, c.u)); x++ {
			if image.Pt(x, y).In(f.img.Rect) && f.img.NRGBAAt(x, y).A > 0 {
				return true
			}
		}
	}
	return false
}

// material is what a piece of armour is made of.
type material struct {
	c     [3]float64
	rough float64
}

func (m material) at(face, x, y int, k float64) color.NRGBA {
	k *= 1 + (speck(int32(x+face*17), int32(y), 77)-.5)*2*m.rough
	q := func(v float64) uint8 { return uint8(max(0, min(255, v*k))) }
	return color.NRGBA{q(m.c[0]), q(m.c[1]), q(m.c[2]), 255}
}

var metals = map[string][3]float64{"leather": {160, 101, 64}, "chainmail": {150, 156, 162}, "iron": {216, 222, 226}, "golden": {246, 206, 84}, "diamond": {92, 226, 214}, "netherite": {84, 76, 84}, "turtle": {92, 168, 84}, "copper": {214, 124, 88}}

// metal says what a piece of armour is made of. ok is false for anything else that's worn.
func metal(g *gear) (material, bool) {
	k, _, _ := strings.Cut(g.ID, "_")
	c, ok := metals[k]
	if !ok || !slices.ContainsFunc([]string{"_helmet", "_chestplate", "_leggings", "_boots"}, func(s string) bool { return strings.HasSuffix(g.ID, s) }) {
		return material{}, false
	}
	if k == "leather" && g.dye != 0 {
		c = [3]float64{float64(g.dye >> 16 & 255), float64(g.dye >> 8 & 255), float64(g.dye & 255)}
	}
	return material{c, map[bool]float64{true: .16, false: .06}[k == "chainmail"]}, true
}

// plainSkin is for a player whose skin hasn't arrived. The colours follow from their name, so two of them look different.
func plainSkin(name string) *image.NRGBA {
	var h uint32 = 2166136261
	for _, c := range []byte(name) {
		h = (h ^ uint32(c)) * 16777619
	}
	pick := func(n uint32, l ...[3]float64) material { return material{l[(h>>n)%uint32(len(l))], .06} }
	skin := pick(0, [3]float64{138, 90, 60}, [3]float64{224, 172, 132}, [3]float64{178, 124, 86}, [3]float64{98, 64, 44})
	hair := pick(4, [3]float64{216, 134, 46}, [3]float64{70, 46, 30}, [3]float64{36, 32, 34}, [3]float64{176, 130, 70})
	tunic := pick(8, [3]float64{74, 120, 78}, [3]float64{70, 106, 150}, [3]float64{160, 74, 60}, [3]float64{126, 88, 148}, [3]float64{200, 156, 70})
	legs, boots := material{[3]float64{70, 62, 88}, .06}, material{[3]float64{54, 44, 40}, .06}
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	box := func(u, v, w, h, d int, paint func(i, x, y int) color.NRGBA) {
		for i, s := range [6][4]int{{u + d, v + d, w, h}, {u + 2*d + w, v + d, w, h}, {u, v + d, d, h}, {u + d + w, v + d, d, h}, {u + d, v, w, d}, {u + d + w, v, w, d}} {
			for y := range s[3] {
				for x := range s[2] {
					img.SetNRGBA(s[0]+x, s[1]+y, paint(i, x, y))
				}
			}
		}
	}
	box(0, 0, 8, 8, 8, func(i, x, y int) color.NRGBA {
		switch {
		case i == 4, i < 4 && (y < 2 || y == 2 && i != 0 || i == 0 && y < 5 && (x == 0 || x == 7) || i == 1 && y < 6 || (i == 2 || i == 3) && y < 5):
			return hair.at(i, x, y, 1)
		case i == 0 && y == 4 && (x == 1 || x == 6):
			return color.NRGBA{250, 250, 246, 255}
		case i == 0 && y == 4 && (x == 2 || x == 5):
			return color.NRGBA{52, 40, 30, 255}
		case i == 0 && y == 6 && (x == 3 || x == 4):
			return skin.at(i, x, y, .72)
		}
		return skin.at(i, x, y, 1)
	})
	box(16, 16, 8, 12, 4, func(i, x, y int) color.NRGBA {
		if i < 4 && y == 9 {
			return boots.at(i, x, y, 1.5)
		}
		return tunic.at(i, x, y, 1)
	})
	for k, at := range [][2]int{{40, 16}, {32, 48}} {
		box(at[0], at[1], 4, 12, 4, func(i, x, y int) color.NRGBA {
			if i == 4 || i < 4 && y < 5 {
				return tunic.at(i+k*7, x, y, map[bool]float64{true: .78, false: 1}[i < 4 && y == 4])
			}
			return skin.at(i+k*7, x, y, 1)
		})
	}
	for k, at := range [][2]int{{0, 16}, {16, 48}} {
		box(at[0], at[1], 4, 12, 4, func(i, x, y int) color.NRGBA {
			if i == 5 || i < 4 && y > 8 {
				return boots.at(i+k*7, x, y, 1)
			}
			return legs.at(i+k*7, x, y, 1)
		})
	}
	return img
}
