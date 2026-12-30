package main

import (
	"fmt"
	"math"
	"slices"
)

var riverLooks = []string{"Quiet stream", "Rocky river"}

func planRiver(q drawAsk, have *Volume, floor int32) (*laid, error) {
	l, err := trace(q, q.softness())
	if err != nil {
		return nil, err
	}
	s, err := survey(q, l, have, floor)
	if err != nil {
		return nil, err
	}
	half := float64(max(3, min(17, q.Wide))) / 2
	s.half = half
	n := s.n()
	lowest := func() []float64 { // the lowest ground across it at each point, which the water can't stand above
		out := make([]float64, n)
		for i := range out {
			out[i] = math.Inf(1)
			for o := -half - 3; o <= half+3.01; o++ {
				if c := s.col(s.spot(i, o)); c >= 0 && s.land[c] != noLand {
					out[i] = min(out[i], float64(max(s.land[c], s.pond[c])))
				}
			}
			if math.IsInf(out[i], 1) {
				out[i] = float64(noLand)
			}
		}
		return out
	}
	m := lowest()
	mean := func(v []float64) (t float64) {
		for _, x := range v {
			t += x / float64(len(v))
		}
		return
	}
	if e := max(3, n/8); !s.loop && mean(m[:e]) < mean(m[n-e:]) { // it runs downhill, whichever way it was drawn
		slices.Reverse(l.x)
		slices.Reverse(l.z)
		if s, err = survey(q, l, have, floor); err != nil {
			return nil, err
		}
		s.half = half
		m = lowest()
	}
	for i := range m { // a small dip gets a bank, rather than dragging the whole river down
		if m[i] == noLand {
			m[i] = m[max(0, i-1)]
		}
	}
	wide := make([]float64, n)
	for i := range m {
		best := math.Inf(-1)
		for a := i - 4; a <= i+4; a++ {
			best = max(best, m[s.lane.at(a)])
		}
		wide[i] = best
	}
	for i := range m {
		lo := math.Inf(1)
		for a := i - 4; a <= i+4; a++ {
			lo = min(lo, wide[s.lane.at(a)])
		}
		s.h = append(s.h, lo)
	}
	if s.loop {
		lo := slices.Min(s.h)
		for i := range s.h {
			s.h[i] = lo
		}
	} else {
		for i := 1; i < n; i++ {
			s.h[i] = min(s.h[i], s.h[i-1])
		}
	}
	s.how, s.left, s.run, s.g, s.wet = make([]uint8, n), make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
	deep := 1 + math.Round(math.Sqrt(half)*1.1)
	b := s.b
	rocky := q.Style == riverLooks[1]
	reach := make([]float64, n)
	joins := func(i int) bool { // it runs into water that's there already
		c := s.col(s.spot(i, 0))
		return c >= 0 && s.pond[c] > s.land[c]
	}
	for i := range reach {
		k := 1 + .24*(2*b.noise(float64(i), 3, 17, 5)-1) + .1*(2*b.noise(float64(i), 9, 6, 6)-1)
		if !s.loop {
			if !joins(0) {
				k *= .45 + .55*smooth(0, 14, float64(i))
			}
			if !joins(n - 1) { // it ends in a pool
				k *= 1 + .55*smooth(16, 5, float64(n-1-i))
			}
		}
		reach[i] = max(1.2, half*k)
	}
	inside := make([]bool, len(s.near))
	fall := 0
	for i := 1; i < n; i++ {
		fall += int(math.Round(s.h[i-1])) - int(math.Round(s.h[i]))
	}
	cut := 0.0
	for c := range s.near {
		i := s.near[c]
		if i < 0 || s.land[c] == noLand || s.pond[c] > s.land[c] {
			continue
		}
		x, z := s.xz(int32(c))
		w, d := math.Round(s.h[i]), float64(s.far[c])
		edge := reach[i] + ripple(x, z)*.35
		if d <= edge {
			inside[c] = true
			cut = max(cut, float64(s.land[c])-w)
			continue
		}
		if s.made[c] {
			continue
		}
		out := d - edge
		rise := out * .55
		if out > 3.5 || rocky {
			rise = out*1.05 - map[bool]float64{true: .4, false: 1.75}[rocky]
		}
		top := w + max(0, rise+swell(x, z, 7)*min(1.4, out*.3))
		s.to[c] = int32(math.Round(min(float64(s.land[c]), max(w, top))))
	}
	if err := s.clear(func(c int32) bool {
		return inside[c] || s.to[c] != s.land[c] || float64(s.far[c]) <= reach[s.near[c]]+1.5
	}); err != nil {
		return nil, err
	}
	s.shape()
	wet := func(x, y, z int32) bool {
		id := s.mine(x, y, z)
		return id != 0 && id != b.dig && (bare(b.v.States[id]) == "water" || bare(b.v.States[id]) == "seagrass")
	}
	bedOf := func(x, z int32) string {
		if rocky {
			return b.oneOf("gravel*4|stone*3|andesite*2|cobblestone*2|mossy_cobblestone|tuff", x, 1, z)
		}
		return b.oneOf("sand*3|gravel*3|clay|mud*2|dirt*2", x, 1, z)
	}
	for c := range s.near {
		if !inside[c] {
			continue
		}
		i := s.near[c]
		x, z := s.xz(int32(c))
		w, d := int32(math.Round(s.h[i])), float64(s.far[c])/reach[i]
		dep := int32(1 + math.Round((deep-1)*max(0, 1-d*d)))
		dep = min(dep, w-floor)
		if dep < 1 {
			continue
		}
		for y := w + 1; y <= s.land[c]; y++ {
			s.dig(x, y, z)
		}
		for y := s.land[c] + 1; s.kind(x, y, z) == kPlant || s.kind(x, y, z) == kLeaf; y++ {
			s.dig(x, y, z)
		}
		s.put(x, w-dep, z, bedOf(x, z))
		for y := w - dep + 1; y <= w; y++ {
			s.put(x, y, z, "water")
		}
	}
	// Banks: keep the water in, then dress them.
	type spot struct{ x, y, z int32 }
	var edge []spot
	for c := range s.near {
		if !inside[c] {
			continue
		}
		x, z := s.xz(int32(c))
		w := int32(math.Round(s.h[s.near[c]]))
		for _, d := range [][2]int32{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			o := s.col(x+d[0], z+d[1])
			if o < 0 || inside[o] || s.pond[o] > s.land[o] && s.pond[o] >= w {
				continue
			}
			if s.land[o] == noLand {
				continue
			}
			for y := min(w, s.to[o]+1); y <= w; y++ {
				if !s.solid(x+d[0], y, z+d[1]) {
					if y == w {
						s.soil(x+d[0], y, z+d[1], "grass_block")
					} else {
						s.soil(x+d[0], y, z+d[1], "dirt")
					}
				}
			}
			if s.to[o] = max(s.to[o], w); s.to[o] == w {
				edge = append(edge, spot{x + d[0], w, z + d[1]})
			}
		}
	}
	shore := "grass_block*5|coarse_dirt*2|sand*3|gravel*2|mud*2"
	if rocky {
		shore = "grass_block*3|gravel*4|stone*2|cobblestone*2|mossy_cobblestone*2|andesite*2"
	}
	for c := range s.near {
		i := s.near[c]
		if i < 0 || inside[c] || s.made[c] || s.land[c] == noLand || s.pond[c] > s.land[c] {
			continue
		}
		x, z := s.xz(int32(c))
		w, out := int32(math.Round(s.h[i])), float64(s.far[c])-reach[i]
		if s.to[c] <= w+1 && out < 1.6+1.4*b.clump(x, 70, z) {
			if t := b.oneOf(shore, x, 0, z); t != "grass_block" && s.solid(x, s.to[c]-1, z) {
				s.put(x, s.to[c], z, t)
			}
		}
	}
	for _, e := range edge {
		if !s.solid(e.x, e.y, e.z) || s.kind(e.x, e.y+1, e.z) == kMade {
			continue
		}
		top := bare(s.have.States[s.have.At(e.x, e.y, e.z)])
		if id := s.mine(e.x, e.y, e.z); id != 0 && id != b.dig {
			top = bare(b.v.States[id])
		}
		m := b.clump(e.x, 90, e.z)
		if hasAny(top, "grass_block", "dirt", "sand", "mud", "podzol") && m > .62 && b.rnd(e.x, 4, e.z) < .55 && !rocky {
			for y := int32(0); y < 2+int32(b.rnd(e.x, 5, e.z)*2); y++ {
				s.put(e.x, e.y+1+y, e.z, "sugar_cane")
			}
		} else if top == "grass_block" && b.rnd(e.x, 6, e.z) < .4 {
			s.put(e.x, e.y+1, e.z, b.oneOf("short_grass*6|fern*3|blue_orchid*.400", e.x, 7, e.z))
		}
	}
	for c := range s.near {
		if !inside[c] {
			continue
		}
		i := s.near[c]
		x, z := s.xz(int32(c))
		w, d := int32(math.Round(s.h[i])), float64(s.far[c])/reach[i]
		if !wet(x, w, z) {
			continue
		}
		calm := math.Round(s.h[s.lane.at(int(i)-3)]) == math.Round(s.h[s.lane.at(int(i)+3)])
		r := b.rnd(x, 11, z)
		switch m := b.clump(x, 120, z); {
		case d > .55 && m > .75 && r < .3 && calm && !rocky:
			s.put(x, w+1, z, "lily_pad")
		case rocky && r < .035+.05*d || !calm && d > .6 && r < .3:
			s.put(x, w, z, "mossy_cobblestone*2|cobblestone|andesite")
			if r < .02 {
				s.put(x, w+1, z, "mossy_cobblestone|andesite")
			}
		case r > .72 && wet(x, w-1, z):
			for y := w - 1; ; y-- {
				if !wet(x, y-1, z) {
					s.put(x, y, z, "seagrass")
					break
				}
			}
		}
	}
	if fall > 0 {
		s.Say = append(s.Say, fmt.Sprintf("falls %s on the way", blocks(fall)))
	}
	if cut >= 6 {
		s.Say = append(s.Say, fmt.Sprintf("cuts a valley up to %d deep", int(cut)))
	}
	o := s.finish()
	if cut >= 20 {
		o.warn = fmt.Sprintf("It goes through high ground and cuts a valley %d blocks deep. Drawing it round the hills would touch much less.", int(cut))
	}
	return o, nil
}
