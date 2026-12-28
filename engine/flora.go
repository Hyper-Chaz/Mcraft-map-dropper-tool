package main

import (
	"math"
	"strings"
)

// Trees, fallen wood and rocks for natural land. They're bigger and less regular than the ones in design.go.

// puff is a loose clump of leaves. It never replaces anything.
func (b *bld) puff(cx, cy, cz, rx, ry float64, l string) {
	for y := math.Ceil(cy - ry); y <= cy+ry; y++ {
		for z := math.Ceil(cz - rx); z <= cz+rx; z++ {
			for x := math.Ceil(cx - rx); x <= cx+rx; x++ {
				d := (x-cx)*(x-cx)/(rx*rx) + (z-cz)*(z-cz)/(rx*rx) + (y-cy)*(y-cy)/(ry*ry)
				X, Y, Z := int32(x), int32(y), int32(z)
				if d <= 1.05 && (d < .62 || b.rnd(X, Y, Z) < .74) && b.empty(X, Y, Z) {
					b.set(X, Y, Z, l)
				}
			}
		}
	}
}

// limb is a branch, with its bark running along it.
func (b *bld) limb(x1, y1, z1, x2, y2, z2 float64, wood string) {
	n := max(1, math.Ceil(max(math.Abs(x2-x1), math.Abs(y2-y1), math.Abs(z2-z1))))
	ax := "y"
	if h := max(math.Abs(x2-x1), math.Abs(z2-z1)); h > math.Abs(y2-y1) {
		ax = "x"
		if math.Abs(z2-z1) > math.Abs(x2-x1) {
			ax = "z"
		}
	}
	for i := 0.0; i <= n; i++ {
		f := i / n
		b.set(int32(math.Round(x1+(x2-x1)*f)), int32(math.Round(y1+(y2-y1)*f)), int32(math.Round(z1+(z2-z1)*f)), wood+"[axis="+ax+"]")
	}
}

// drape hangs vines from the outside of a crown.
func (b *bld) drape(cx, cy, cz, r float64, chance float64, long int32) {
	sides := [4]string{"west", "north", "east", "south"} // the block each vine holds on to
	for i, q := range [4][2]int32{{1, 0}, {0, 1}, {-1, 0}, {0, -1}} {
		for k := -r; k <= r; k++ {
			x, z := int32(math.Round(cx+float64(q[0])*r+float64(q[1])*k)), int32(math.Round(cz+float64(q[1])*r+float64(q[0])*k))
			if b.rnd(x, 15, z) > chance {
				continue
			}
			for in := int32(0); in < 4; in++ { // find the leaf to hang from
				X, Z, Y := x-q[0]*in, z-q[1]*in, int32(math.Round(cy))
				if g := b.nameAt(X, Y, Z); !strings.HasSuffix(g, "leaves") && !strings.HasSuffix(g, "log") && !strings.HasSuffix(g, "wood") || !b.empty(X+q[0], Y, Z+q[1]) {
					continue
				}
				for d := int32(0); d < 1+int32(b.rnd(X, 16, Z)*float64(long)); d++ {
					if !b.empty(X+q[0], Y-d, Z+q[1]) {
						break
					}
					b.set(X+q[0], Y-d, Z+q[1], "vine["+sides[i]+"=true]")
					b.vines = append(b.vines, [5]int32{X + q[0], Y - d, Z + q[1], X, Z})
				}
				break
			}
		}
	}
}

// trim takes off vines that other branches have since cut loose.
func (b *bld) trim() {
	for _, v := range b.vines {
		if b.nameAt(v[0], v[1], v[2]) != "vine" || b.nameAt(v[0], v[1]+1, v[2]) == "vine" {
			continue
		}
		if g := b.nameAt(v[3], v[1], v[4]); !strings.HasSuffix(g, "leaves") && !strings.HasSuffix(g, "log") && !strings.HasSuffix(g, "wood") {
			b.set(v[0], v[1], v[2], "air")
		}
	}
	b.vines = nil
}

func (b *bld) flora(t *terra, kind string, x, y, z, size int32) {
	h := b.hash(x+b.ox, 4177, z+b.oz)
	r := func() float64 { h = h*1664525 + 1013904223; return float64(h>>8&0xffff) / 65536 }
	n := func(k int32) int32 { return int32(r() * float64(k)) }
	fx, fy, fz := float64(x), float64(y), float64(z)
	column := func(from, to int32, w string) {
		for i := from; i <= to; i++ {
			b.set(x, y+i, z, w)
		}
	}
	switch kind {
	case "oldoak": // a veteran: thick trunk, spreading limbs, broad crown
		leaf, wood := "oak_leaves", "oak_log"
		if size == 3 {
			leaf, wood = "dark_oak_leaves*3|oak_leaves", "dark_oak_log"
		}
		tall := 6 + n(3)
		for i := int32(-1); i <= tall; i++ {
			for _, q := range [][2]int32{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				b.set(x+q[0], y+i, z+q[1], wood)
			}
		}
		for _, q := range [][2]int32{{-1, 0}, {2, 1}, {0, 2}, {1, -1}, {-1, 1}, {2, 0}} { // roots
			for i := int32(1); i <= n(4); i++ {
				b.set(x+q[0], y+i, z+q[1], wood)
			}
		}
		limbs := 6 + n(3)
		turn := r() * 6.28
		cx, cz := fx+.5, fz+.5
		for i := int32(0); i < limbs; i++ {
			a := turn + float64(i)*6.283/float64(limbs) + (r()-.5)*.5
			l := 4.6 + r()*3.4 + float64(size)
			from := float64(y+tall) - r()*2.4
			up := 1.5 + r()*3.5
			ex, ey, ez := cx+math.Cos(a)*l, from+up, cz+math.Sin(a)*l
			b.limb(cx, from, cz, ex, ey, ez, wood)
			b.puff(ex, ey+.8, ez, 2.9+r(), 1.9+r()*.6, leaf)
			b.puff(cx+math.Cos(a)*l*.55, from+up*.6+2, cz+math.Sin(a)*l*.55, 2.8, 1.9, leaf)
		}
		b.limb(cx, float64(y+tall), cz, cx, float64(y+tall+4), cz, wood)
		b.puff(cx, float64(y+tall)+5.4, cz, 4.2, 2.3, leaf)
	case "beech": // tall and clean, crowded into a wood
		tall := 9 + n(5) + size*2
		wood, leaf := "oak_log", "oak_leaves"
		if r() < .3 {
			wood, leaf = "birch_log", "birch_leaves"
		}
		column(0, tall, wood)
		for i := int32(0); i < 3+size; i++ {
			a, l := r()*6.28, 1.8+r()*1.6
			at := float64(y+tall) - 1 - float64(i)*1.6
			ex, ez := fx+math.Cos(a)*l, fz+math.Sin(a)*l
			b.limb(fx, at-1, fz, ex, at, ez, wood)
			b.puff(ex, at+.6, ez, 2.2+r()*.7, 1.6, leaf)
		}
		b.puff(fx, float64(y+tall)+.5, fz, 2.5+float64(size)*.4, 2.4, leaf)
	case "fir", "snowfir":
		tall := 9 + n(6) + size*5
		column(0, tall-1, "spruce_log")
		w := 2.1 + float64(size)*.75 + r()*.5
		start := 2 + n(2) + size
		for i := start; i <= tall+1; i++ {
			f := float64(tall+1-i) / float64(tall+1-start)
			q := w * (.22 + .78*f)
			if (tall-i)%2 == 0 { // boughs in tiers
				q *= .62
			}
			if i >= tall {
				q = float64(tall+1-i) * .9
			}
			for c := -math.Ceil(q); c <= math.Ceil(q); c++ {
				for a := -math.Ceil(q); a <= math.Ceil(q); a++ {
					if a*a+c*c <= q*q+.35 && (a*a+c*c < q*q-.6 || b.rnd(x+int32(a), i, z+int32(c)) < .86) && b.empty(x+int32(a), y+i, z+int32(c)) {
						b.set(x+int32(a), y+i, z+int32(c), "spruce_leaves")
					}
				}
			}
		}
		if kind == "snowfir" {
			for a := int32(-4); a <= 4; a++ {
				for c := int32(-4); c <= 4; c++ {
					for i := tall + 2; i > 1; i-- {
						if g := b.nameAt(x+a, y+i, z+c); g == "spruce_leaves" {
							if b.empty(x+a, y+i+1, z+c) && b.rnd(x+a, 5, z+c) < .85 {
								b.set(x+a, y+i+1, z+c, "snow[layers=1]")
							}
							break
						}
					}
				}
			}
		}
	case "pine": // a Scots pine: bare below, flat clouds of needles on top
		tall := 9 + n(6)
		lx, lz := (r()-.5)*3, (r()-.5)*3
		b.limb(fx, fy, fz, fx+lx*.4, fy+float64(tall)*.6, fz+lz*.4, "spruce_log")
		b.limb(fx+lx*.4, fy+float64(tall)*.6, fz+lz*.4, fx+lx, fy+float64(tall), fz+lz, "spruce_log")
		tx, tz := fx+lx, fz+lz
		for i := int32(0); i < 4+n(2); i++ {
			a, l := r()*6.28, 1.8+r()*2.4
			at := fy + float64(tall) - float64(i)*1.3
			b.limb(tx, at-1, tz, tx+math.Cos(a)*l, at, tz+math.Sin(a)*l, "spruce_log")
			b.puff(tx+math.Cos(a)*l, at+.6, tz+math.Sin(a)*l, 2.1+r()*.6, 1.05, "spruce_leaves")
		}
		b.puff(tx, fy+float64(tall)+1, tz, 2.5, 1.3, "spruce_leaves")
	case "redwood":
		tall := 26 + size*8 + n(9)
		big := size > 0
		bark := func(X, Z int32) string { // streaks that run up the trunk
			if b.rnd(X, 12, Z) < .3 {
				return "spruce_log"
			}
			return "mangrove_log"
		}
		for i := int32(-1); i <= tall; i++ {
			b.set(x, y+i, z, bark(x, z))
			if i < tall-7 {
				b.set(x+1, y+i, z, bark(x+1, z))
				b.set(x, y+i, z+1, bark(x, z+1))
				b.set(x+1, y+i, z+1, bark(x+1, z+1))
			}
			if big && i < tall/2 {
				for _, q := range [][2]int32{{-1, 0}, {-1, 1}, {2, 0}, {2, 1}, {0, -1}, {1, -1}, {0, 2}, {1, 2}} {
					b.set(x+q[0], y+i, z+q[1], bark(x+q[0], z+q[1]))
				}
			}
		}
		for i := 0; i < 14; i++ { // flared foot
			a, l := r()*6.28, 1.9+r()*1.5
			if big {
				l += .9
			}
			for k := int32(-1); k <= n(4); k++ {
				X, Z := int32(math.Round(fx+.5+math.Cos(a)*l)), int32(math.Round(fz+.5+math.Sin(a)*l))
				b.set(X, y+k, Z, bark(X, Z))
			}
		}
		from := tall*2/5 + n(4)
		w := 4.4 + float64(size)*.5
		for i := from; i <= tall+1; i += 2 {
			f := float64(tall+1-i) / float64(tall+1-from)
			q := w * math.Pow(f, .75) * (.7 + r()*.45)
			for k := 0; k < 3; k++ {
				a := r() * 6.28
				ex, ez := fx+.5+math.Cos(a)*q, fz+.5+math.Sin(a)*q
				if q > 2 {
					b.limb(fx+.5, fy+float64(i)-1, fz+.5, ex, fy+float64(i), ez, "spruce_log")
				}
				b.puff(fx+.5+math.Cos(a)*q*.8, fy+float64(i)+.4, fz+.5+math.Sin(a)*q*.8, 1.5+q*.24, 1.2, "spruce_leaves")
			}
		}
		b.puff(fx, fy+float64(tall)+1, fz, 1.4, 2.2, "spruce_leaves")
	case "willow":
		tall := 4 + n(2) + size
		column(0, tall, "oak_log")
		b.set(x+1, y+1, z, "oak_log")
		if r() < .6 {
			b.set(x, y+1, z-1, "oak_log")
		}
		w := 3.4 + float64(size)*.7
		b.puff(fx, fy+float64(tall)+1.6, fz, w, 2.3, "mangrove_leaves*3|oak_leaves")
		for i := 0; i < 26+int(size)*8; i++ {
			a := r() * 6.283
			q := w * (.75 + r()*.45)
			X, Z := int32(math.Round(fx+math.Cos(a)*q)), int32(math.Round(fz+math.Sin(a)*q))
			long := 2 + n(tall)
			for k := int32(0); k < long; k++ {
				if Y := y + tall + 1 - k; Y > y+1 && b.empty(X, Y, Z) {
					b.set(X, Y, Z, "mangrove_leaves*3|oak_leaves")
				}
			}
		}
	case "emergent": // stands clear of the rest of the rainforest
		tall := 23 + n(8) + size*3
		for i := int32(-1); i <= tall; i++ {
			for _, q := range [][2]int32{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				b.set(x+q[0], y+i, z+q[1], "jungle_log")
			}
		}
		for _, q := range [][2]int32{{-1, 0}, {0, -1}, {2, 1}, {1, 2}} { // buttresses
			k := 4 + n(4)
			for i := int32(-1); i <= k; i++ {
				b.set(x+q[0], y+i, z+q[1], "jungle_wood")
				if i <= k/2-1 {
					b.set(x+q[0]*2-b2(q[0] == 2)*2, y+i, z+q[1]*2-b2(q[1] == 2)*2, "jungle_wood")
				}
			}
		}
		turn := r() * 6.28
		for i := 0; i < 6; i++ {
			a, l := turn+float64(i)*1.047+(r()-.5)*.4, 4.4+r()*2.4
			at := fy + float64(tall) - r()*3.5
			ex, ez := fx+.5+math.Cos(a)*l, fz+.5+math.Sin(a)*l
			b.limb(fx+.5, at-2.5, fz+.5, ex, at, ez, "jungle_log")
			b.puff(ex, at+.8, ez, 2.9+r()*.8, 1.5, "jungle_leaves")
			b.drape(ex, at+.4, ez, 3, .32, 7)
		}
		b.puff(fx+.5, fy+float64(tall)+2, fz+.5, 4.3, 1.9, "jungle_leaves")
	case "rainforest":
		tall := 9 + n(7) + size*3
		column(0, tall, "jungle_log")
		b.puff(fx, fy+float64(tall)+.4, fz, 3+r()*.9, 1.7, "jungle_leaves")
		if r() < .7 {
			a := r() * 6.28
			b.limb(fx, fy+float64(tall)-4, fz, fx+math.Cos(a)*2.4, fy+float64(tall)-2.5, fz+math.Sin(a)*2.4, "jungle_log")
			b.puff(fx+math.Cos(a)*2.4, fy+float64(tall)-2, fz+math.Sin(a)*2.4, 2.1, 1.2, "jungle_leaves")
		}
		b.drape(fx, fy+float64(tall), fz, 3, .3, 6)
	case "treefern":
		tall := 3 + n(3)
		column(0, tall, "jungle_wood")
		for i := 0; i < 8; i++ {
			a := float64(i) * .785
			for k := 0.0; k <= 3; k++ {
				X, Y, Z := int32(math.Round(fx+math.Cos(a)*k)), y+tall+1-int32(k*k/7), int32(math.Round(fz+math.Sin(a)*k))
				if b.empty(X, Y, Z) {
					b.set(X, Y, Z, "jungle_leaves")
				}
			}
		}
	case "bamboo":
		for i := 0; i < 7+int(n(6)); i++ {
			a, l := r()*6.28, math.Sqrt(r())*3.2
			X, Z := int32(math.Round(fx+math.Cos(a)*l)), int32(math.Round(fz+math.Sin(a)*l))
			tall := 7 + n(7)
			s, ok := b.surface(X, Z)
			if !ok || abs(s-y) > 2 || !soil(b.nameAt(X, s, Z)) {
				continue
			}
			for k := int32(1); k <= tall; k++ {
				leaves := "none"
				if k > tall-2 {
					leaves = "large"
				} else if k > tall-5 {
					leaves = "small"
				}
				b.set(X, s+k, Z, "bamboo[age=1,leaves="+leaves+"]")
			}
		}
	case "paleoak":
		tall := 7 + n(4)
		for i := int32(-1); i <= tall; i++ {
			for _, q := range [][2]int32{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
				b.set(x+q[0], y+i, z+q[1], "pale_oak_log")
			}
		}
		for i := 0; i < 5; i++ {
			a, l := float64(i)*1.257+r()*.6, 2.6+r()*1.8
			at := fy + float64(tall) - r()*2
			ex, ez := fx+.5+math.Cos(a)*l, fz+.5+math.Sin(a)*l
			b.limb(fx+.5, at-1, fz+.5, ex, at+1, ez, "pale_oak_log")
			b.puff(ex, at+1.4, ez, 2.5+r()*.5, 1.5, "pale_oak_leaves")
		}
		b.puff(fx+.5, fy+float64(tall)+2, fz+.5, 3.4, 1.7, "pale_oak_leaves")
		for i := 0; i < 22; i++ { // moss hanging from the boughs
			a, l := r()*6.28, r()*5
			X, Z := int32(math.Round(fx+.5+math.Cos(a)*l)), int32(math.Round(fz+.5+math.Sin(a)*l))
			for Y := y + tall - 2; Y < y+tall+3; Y++ {
				if b.empty(X, Y, Z) && b.nameAt(X, Y+1, Z) == "pale_oak_leaves" {
					long := 1 + n(3)
					for k := int32(0); k < long && b.empty(X, Y-k, Z); k++ {
						tip := "false"
						if k == long-1 || !b.empty(X, Y-k-1, Z) {
							tip = "true"
						}
						b.set(X, Y-k, Z, "pale_hanging_moss[tip="+tip+"]")
					}
					break
				}
			}
		}
	case "log": // a fallen trunk
		wood := []string{"oak_log", "spruce_log", "birch_log", "mangrove_log*2|spruce_log"}[max(0, min(3, size))]
		long, ax, dx, dz := 4+n(5), "x", int32(1), int32(0)
		if size == 3 {
			long += 8
		}
		if r() < .5 {
			ax, dx, dz = "z", 0, 1
		}
		for k := int32(0); k < long; k++ {
			if q := t.l.height(x+dx*k-t.l.x1, z+dz*k-t.l.z1); abs(q-y) > 1 || t.l.isWet(x+dx*k-t.l.x1, z+dz*k-t.l.z1) {
				long = k
				break
			}
		}
		if long < 3 {
			return
		}
		thick := int32(1)
		if size == 3 {
			thick = 2
		}
		for k := int32(0); k < long; k++ {
			for a := int32(0); a < thick; a++ {
				for c := int32(1); c <= thick; c++ {
					b.set(x+dx*k+dz*a, y+c, z+dz*k+dx*a, wood+"[axis="+ax+"]")
				}
				if b.empty(x+dx*k+dz*a, y, z+dz*k+dx*a) {
					b.set(x+dx*k+dz*a, y, z+dz*k+dx*a, "dirt")
				}
				if q := r(); q < .34 {
					b.set(x+dx*k+dz*a, y+thick+1, z+dz*k+dx*a, "moss_carpet")
				}
			}
		}
	case "stump":
		wood := []string{"oak_log", "spruce_log", "mangrove_log"}[max(0, min(2, size))]
		b.set(x, y+1, z, wood)
		if r() < .5 {
			b.set(x, y+2, z, wood)
		} else {
			b.set(x, y+2, z, "moss_carpet")
		}
	case "snag": // a dead tree, still standing
		tall := 5 + n(5)
		column(0, tall, "stripped_spruce_log*3|spruce_log")
		for i := 0; i < 3; i++ {
			a, l := r()*6.28, 1.3+r()*1.6
			at := fy + float64(tall)*(.5+r()*.4)
			b.limb(fx, at, fz, fx+math.Cos(a)*l, at+r()*1.4, fz+math.Sin(a)*l, "stripped_spruce_log")
		}
	case "shrub", "azaleashrub", "sprucelet", "junglelet", "palelet":
		l := map[string]string{"shrub": "oak_leaves*3|birch_leaves", "azaleashrub": "azalea_leaves*2|flowering_azalea_leaves", "sprucelet": "spruce_leaves", "junglelet": "jungle_leaves", "palelet": "pale_oak_leaves"}[kind]
		b.set(x, y+1, z, l)
		for i := int32(0); i < 2+size*4+n(4); i++ {
			a, q := r()*6.28, .8+r()*(.6+float64(size)*.8)
			X, Z := int32(math.Round(fx+math.Cos(a)*q)), int32(math.Round(fz+math.Sin(a)*q))
			if g := t.l.height(X-t.l.x1, Z-t.l.z1); abs(g-y) <= 1 && !t.l.isWet(X-t.l.x1, Z-t.l.z1) {
				for Y := g + 1; Y <= y+1; Y++ {
					if b.empty(X, Y, Z) {
						b.set(X, Y, Z, l)
					}
				}
			}
		}
		if size > 0 {
			b.set(x, y+2, z, l)
		}
	case "rock", "mossrock", "chalkrock", "redrock", "blackrock", "snowrock":
		m := map[string]string{"rock": "stone*4|andesite*3|cobblestone", "mossrock": "stone*3|mossy_cobblestone*3|andesite|moss_block", "chalkrock": "calcite*3|diorite", "redrock": "red_sandstone*3|granite|smooth_red_sandstone", "blackrock": "basalt*3|blackstone*2|tuff", "snowrock": "stone*3|andesite|snow_block"}[kind]
		q := .9 + r()*.9 + float64(size)*1.1
		b.boulder(fx, fy+.2, fz, q, q*(.6+r()*.5), q*(.8+r()*.4), m)
		for i := int32(0); i < size+n(2); i++ {
			a := r() * 6.28
			p := q * (.35 + r()*.3)
			b.boulder(fx+math.Cos(a)*q*1.3, fy, fz+math.Sin(a)*q*1.3, p, p, p, m)
		}
	case "tuft": // a ring of mushrooms
		for i := 0; i < 7; i++ {
			a := float64(i) * .9
			X, Z := int32(math.Round(fx+math.Cos(a)*2.4)), int32(math.Round(fz+math.Sin(a)*2.4))
			if t.l.height(X-t.l.x1, Z-t.l.z1) == y && soil(b.nameAt(X, y, Z)) && b.empty(X, y+1, Z) {
				b.set(X, y, Z, "podzol")
				b.set(X, y+1, Z, "red_mushroom*2|brown_mushroom")
			}
		}
	default:
		b.sprout(kind, x, y, z, size)
	}
}

func b2(v bool) int32 {
	if v {
		return 1
	}
	return 0
}

// boulder is a lump of rock let into the ground, in patches of one stone rather than speckles.
func (b *bld) boulder(cx, cy, cz, rx, ry, rz float64, s string) {
	m := parseMix(s)
	for y := math.Floor(cy - ry); y <= math.Ceil(cy+ry); y++ {
		for z := math.Floor(cz - rz); z <= math.Ceil(cz+rz); z++ {
			for x := math.Floor(cx - rx); x <= math.Ceil(cx+rx); x++ {
				d := (x-cx)*(x-cx)/(rx*rx) + (y-cy)*(y-cy)/(ry*ry) + (z-cz)*(z-cz)/(rz*rz)
				if d > .8+.45*b.noise(x+y*3, z-y*2, 2.6, 91) {
					continue
				}
				r, k := b.noise(x+y, z+y*2, 3.1, 92)*1.3-.15, 0
				for k < len(m.upTo)-1 && r >= m.upTo[k] {
					k++
				}
				b.set(int32(x), int32(y), int32(z), m.names[k])
			}
		}
	}
}
