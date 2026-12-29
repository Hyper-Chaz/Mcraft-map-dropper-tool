package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Where the ground is. Flat worlds come in several kinds, and their grass isn't at the same height: a Classic Flat
// world's is at Y -61, a Snowy Kingdom's at Y -1. Before the first build in a flat world, MapDrop measures it.

// strata are the layers of each kind of flat world, from the top down. The last one goes on to the bedrock.
var strata = map[string][]struct {
	n    int32
	name string
}{
	"grass":  {{1, "grass_block"}, {3, "dirt"}, {1 << 20, "stone"}},       // Overworld and Snowy Kingdom
	"deep":   {{1, "grass_block"}, {5, "dirt"}, {1 << 20, "stone"}},       // Tunnelers' Dream
	"desert": {{8, "sand"}, {52, "sandstone"}, {1 << 20, "stone"}},        // Desert
	"stone":  {{116, "sandstone"}, {1 << 20, "stone"}},                    // Redstone Ready
	"pit":    {{1, "grass_block"}, {3, "dirt"}, {1 << 20, "cobblestone"}}, // Bottomless Pit, which has no bedrock
}

// under names what the world itself has at a height, at or below its ground.
func (w *World) under(y int32) string {
	d := w.Ground - y
	l, ok := strata[w.Kind]
	if !ok { // Classic Flat
		switch d {
		case 0:
			return "grass_block"
		case 1, 2:
			return "dirt"
		}
		return "bedrock"
	}
	if y == -64 && w.Kind != "pit" {
		return "bedrock"
	}
	for _, s := range l {
		if d < s.n {
			return s.name
		}
		d -= s.n
	}
	return "stone"
}

// deepest is the lowest layer of an item that's built. The rest of what's under it is left as the world has it.
func (w *World) deepest(it *Item) int32 {
	if it.Src.digs() {
		return min(w.Ground-2, max(w.floor(), w.Ground+it.Lift-it.Src.Down))
	}
	if it.Src.Full && w.Kind != "" {
		return -63
	}
	if it.Lift < 0 && w.Kind != "" && it.fits() { // sunk on purpose, so the land slopes down to it
		return max(-62, w.Ground+it.Lift-2)
	}
	return w.Ground - 2
}

// base is the lowest height a build in this box has a say in.
func (w *World) base(b Box) int32 {
	if !w.Flat {
		return w.baseHere(b)
	}
	y := w.Ground - 3
	if w.Dug != nil {
		y = min(y, *w.Dug-1)
	}
	for _, it := range w.Items {
		if it.room().hits(b) {
			y = min(y, w.deepest(it)-1)
		}
	}
	return max(-64, y)
}

// dug remembers how deep something sat before it was moved or taken away, so the hole is filled.
func (w *World) dug(it *Item) {
	b := it.Built
	if b == nil || b.Src.Down <= 2 && (!b.Fit || w.Flat && b.Y >= w.Ground) {
		return
	}
	d := max(-63, b.Y-max(2, b.Src.Down))
	if !w.Flat {
		d = max(-64, b.Y-max(2, it.Base))
	}
	if w.Dug == nil || d < *w.Dug {
		w.Dug = &d
	}
}

// Sunk is a map that was built at the wrong height for the world it's in.
type Sunk struct {
	From int32 `json:"from"`
	To   int32 `json:"to"`
}

// errHilly means the ground isn't the same height all round, so this isn't a flat world.
var errHilly = errors.New("the ground isn't flat")

// survey measures the ground at three spots outside everything on the map. ok is false if the world gave no clear
// answer, and then nothing changes.
func (s *studio) survey(ctx context.Context, bot *Bot, w *World) (ground int32, kind string, ok bool, err error) {
	s.mu.Lock()
	var b Box
	for i, it := range w.Items {
		l := append([]Box{it.box()}, it.Stale...)
		if it.Built != nil {
			l = append(l, it.Built.Box)
		}
		if i == 0 {
			b = l[0]
		}
		for _, c := range l {
			b = b.join(c)
		}
	}
	for i, c := range w.Gone {
		if i == 0 && len(w.Items) == 0 {
			b = c
		}
		b = b.join(c)
	}
	s.mu.Unlock()
	s.phase("Measuring the ground")
	defer func() { _, _ = bot.Do(ctx, "/tickingarea remove mapdrop", 3*time.Second) }()
	is := func(x, y, z int32, block string) (yes, sure bool, err error) {
		for try := time.Now(); time.Since(try) < 15*time.Second; time.Sleep(300 * time.Millisecond) {
			r, err := bot.Do(ctx, fmt.Sprintf("/testforblock %d %d %d %s", x, y, z, block), 6*time.Second)
			if errors.Is(err, errNoReply) {
				return false, false, nil
			}
			if err != nil {
				return false, false, err
			}
			if strings.Contains(r.message, "testforblock.failed") {
				return false, true, nil
			}
			switch judge(r) {
			case vDone:
				return true, true, nil
			case vRetry, vSlow:
				continue
			}
			return false, false, nil
		}
		return false, false, nil
	}
	type find struct {
		y    int32
		kind string
	}
	var found []find
	for _, p := range [][2]int32{{b.X1 - 24, b.Z1 - 24}, {b.X2 + 24, b.Z1 - 24}, {b.X1 - 24, b.Z2 + 24}} {
		x, z := p[0], p[1]
		for _, c := range []string{"/tickingarea remove mapdrop", fmt.Sprintf("/tickingarea add %d 0 %d %d 0 %d mapdrop true", x-4, z-4, x+4, z+4), fmt.Sprintf("/tp @s %d 300 %d", x, z)} {
			if _, err := bot.Do(ctx, c, 5*time.Second); err != nil && !errors.Is(err, errNoReply) {
				return 0, "", false, err
			}
		}
		lo, hi := int32(-65), int32(319) // below lo there's nothing, and hi is open sky
		if up, sure, err := is(x, hi, z, "air"); err != nil {
			return 0, "", false, err
		} else if !up || !sure {
			continue
		}
		clear := true
		for hi-lo > 1 && clear {
			m := (lo + hi) / 2
			if lo+hi < 0 && (lo+hi)%2 != 0 {
				m--
			}
			open, sure, err := is(x, m, z, "air")
			if err != nil {
				return 0, "", false, err
			}
			if clear = sure; open {
				hi = m
			} else {
				lo = m
			}
		}
		if !clear || lo < -64 {
			continue
		}
		f := find{y: lo}
		if snow, _, err := is(x, lo, z, "snow_layer"); err != nil {
			return 0, "", false, err
		} else if snow {
			f.y--
		}
		if grass, _, err := is(x, f.y, z, "grass_block"); err != nil {
			return 0, "", false, err
		} else if grass {
			f.kind = "grass"
		}
		found = append(found, f)
		if len(found) == 2 && found[0] == found[1] && w.begun() {
			break // two that agree are enough, in a world that's known to be flat
		}
	}
	for i, f := range found {
		for _, g := range found[i+1:] {
			if f != g || len(found) == 3 && !w.begun() && (found[0] != found[1] || found[1] != found[2]) {
				continue
			}
			switch {
			case f.kind == "grass" && f.y == flatGround:
				return f.y, "", true, nil
			case f.kind == "grass" && f.y == -59:
				return f.y, "pit", true, nil
			case f.kind == "grass" && f.y > 100:
				return f.y, "deep", true, nil
			case f.kind == "grass":
				return f.y, "grass", true, nil
			case f.y > 40:
				return f.y, "stone", true, nil
			}
			return f.y, "desert", true, nil
		}
	}
	if len(found) == 3 {
		return 0, "", false, errHilly
	}
	return 0, "", false, nil
}

// settle measures the ground and matches the map to it. It reports false if the player has to be asked first.
func (s *studio) settle(ctx context.Context, bot *Bot, w *World, level bool) (bool, error) {
	if !w.Flat || w.Fixed {
		return true, nil
	}
	s.mu.Lock()
	new, x, z := !w.begun() && len(w.Items) > 0, int32(0), int32(0)
	if new {
		it := w.Items[0]
		x, z = it.X+it.W/2, it.Z+it.D/2
	}
	s.mu.Unlock()
	if new { // the land where it's going says at once whether this is a flat world
		s.phase("Looking at the ground")
		if err := bot.live.glance(ctx, bot, Box{x - senseReach, z - senseReach, x + senseReach, z + senseReach, 0}, func(int, int) {}); err != nil && !errors.Is(err, errNoLand) {
			return false, err
		}
		s.mu.Lock()
		s.sense(w, x, z)
		flat := w.Flat
		s.mu.Unlock()
		if !flat {
			return true, nil
		}
	}
	y, kind, ok, err := s.survey(ctx, bot, w)
	s.mu.Lock()
	defer s.mu.Unlock()
	if errors.Is(err, errHilly) {
		if !w.begun() { // an ordinary world, so each build finds its own height
			w.Flat = false
			for _, it := range w.Items {
				it.At, it.Site = nil, nil
			}
			s.save()
		} // otherwise it was flat when it was first measured, and somebody has made hills since
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if !ok || y == w.Ground && kind == w.Kind {
		return true, nil
	}
	if y != w.Ground && w.begun() {
		if !level {
			s.sunk = &Sunk{w.Ground, y}
			return false, nil
		}
		if y > w.Ground { // the hole it was built in gets filled
			d := w.Ground - 2
			w.Dug = &d
		}
	}
	w.Ground, w.Kind = y, kind
	s.save()
	return true, nil
}
