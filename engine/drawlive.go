package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Drawing on the player's own world: reading the land along a line, showing what it would become, and building it.

// sketch is a drawn line that's been worked out but not built.
type sketch struct {
	id   string
	ask  drawAsk
	have *Volume
	o    *laid
	once [2]sync.Once
	m    [2]*Model
	off  [2]*[3]int32
}

// tilesOf gathers chunks into boxes small enough to read in one go, in an order that doesn't dart about.
func tilesOf(near map[[2]int32]bool) []Box {
	tiles := map[[2]int32]Box{}
	for c := range near {
		k, b := [2]int32{c[0] >> 3, c[1] >> 3}, Box{c[0] << 4, c[1] << 4, c[0]<<4 + 15, c[1]<<4 + 15, 0}
		if o, ok := tiles[k]; ok {
			b = b.join(o)
		}
		tiles[k] = b
	}
	var out []Box
	for _, b := range tiles {
		out = append(out, b)
	}
	slices.SortFunc(out, func(a, b Box) int {
		if d := a.X1>>7 - b.X1>>7; d != 0 {
			return int(d)
		}
		if a.X1>>7&1 == 1 {
			a, b = b, a
		}
		return int(a.Z1 - b.Z1)
	})
	return out
}

// readSome reads only some chunks of the world. afresh reads them even if they're known already.
func (s *studio) readSome(ctx context.Context, bot *Bot, near map[[2]int32]bool, afresh bool) (*Volume, []Extra, error) {
	b := Box{1 << 30, 1 << 30, -1 << 30, -1 << 30, 0}
	l := tilesOf(near)
	for i, t := range l {
		b = b.join(t)
		if s.phase("Reading what's there"); len(l) > 2 {
			s.phase("Reading what's there, %d%%", 100*i/len(l))
		}
		err := error(nil)
		if afresh {
			err = bot.live.gather(ctx, bot, t, func(int, int) {})
		} else if !bot.live.knows(t) {
			err = bot.live.glance(ctx, bot, t, func(int, int) {})
		}
		if errors.Is(err, errNoLand) {
			return nil, nil, errors.New("MapDrop couldn't read that part of your world, so nothing has been changed.\nBring Brickie there, wait a few seconds, then try again.")
		}
		if err != nil {
			return nil, nil, err
		}
	}
	v, ex := bot.live.volumeOf(b, near)
	return v, slices.DeleteFunc(ex, func(e Extra) bool { return e.Kind != "sign" && e.Kind != "bed" && e.Kind != "pot" }), nil
}

func (s *studio) drawFloor() int32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return max(-63, s.world().floor())
}

// planLine works out a drawn line on the land as it is now.
func (s *studio) planLine(ctx context.Context, q drawAsk) (*sketch, error) {
	l, err := trace(q, q.softness()) // so a line that's no good is turned down before anything is read
	if err != nil {
		return nil, err
	}
	a := s.a
	a.mu.Lock()
	bot := a.bot
	if bot == nil || bot.Err() != nil {
		a.mu.Unlock()
		return nil, errors.New("Join your world first.")
	}
	if a.running || a.busy != "" {
		a.mu.Unlock()
		return nil, errors.New("Brickie is busy. Wait for him to finish first.")
	}
	a.busy = "Reading the land"
	a.mu.Unlock()
	defer a.say("")
	have, _, err := s.readSome(ctx, bot, l.chunks(drawNear+16), false)
	if err != nil {
		return nil, errors.New(strings.Replace(err.Error(), ", so nothing has been changed", "", 1))
	}
	o, err := planDraw(q, have, s.drawFloor())
	if err != nil {
		return nil, err
	}
	k := &sketch{id: newID(), ask: q, have: have, o: o}
	if o.hit >= 12 || o.chest > 0 {
		s.mu.Lock()
		var names []string
		for _, it := range s.world().Items {
			if it.Built != nil && !it.Terrain && slices.ContainsFunc(o.hits, func(c [2]int32) bool { return it.Built.Box.has(c[0], c[1]) }) {
				names = append(names, it.Name)
			}
		}
		s.mu.Unlock()
		o.warn = o.runsInto(names, "something that's been built there")
		if o.chest > 0 {
			o.warn += " There's a chest or other container in the way. Undo can't bring back what's inside."
		}
		o.warn = strings.TrimSpace(o.warn)
	}
	s.mu.Lock()
	s.sketch = k
	s.mu.Unlock()
	return k, nil
}

// sketched is a line that's been worked out, as a model: with the land round it, or by itself for the map.
func (s *studio) sketched(id string, bareOne bool) (*Model, *[3]int32, error) {
	s.mu.Lock()
	k := s.sketch
	s.mu.Unlock()
	if k == nil || k.id != id {
		return nil, nil, errors.New("That line has changed since.")
	}
	i := b2i(bareOne)
	k.once[i].Do(func() { k.m[i], k.off[i] = k.o.show(k.have, !bareOne) })
	return k.m[i], k.off[i], nil
}

// show puts what's to be built together with the land round it.
func (o *laid) show(have *Volume, land bool) (*Model, *[3]int32) {
	v := newVolume()
	v.Name, v.Format = "Drawn", "World"
	b := bounds(o.to)
	low, high := int32(320), int32(-65)
	eachBlock(o.to, func(_, y, _ int32, _ uint16, _ bool) { low, high = min(low, y), max(high, y) })
	if land {
		b = b.grow(8)
		if low -= 10; low < -64 {
			low = -64
		}
	}
	set := func(x, y, z int32, st State, wet bool) {
		if b.has(x, z) && y >= low {
			high = max(high, y)
			v.put(x-b.X1, y-low, z-b.Z1, v.intern(st), wet)
		}
	}
	if land {
		eachBlock(have, func(x, y, z int32, id uint16, wet bool) {
			if o.to.At(x, y, z) == 0 {
				set(x, y, z, have.States[id], wet)
			}
		})
	}
	eachBlock(o.to, func(x, y, z int32, id uint16, wet bool) {
		if st := o.to.States[id]; st.Name != digName {
			set(x, y, z, st, wet)
		}
	})
	return &Model{Name: "Drawn", V: v, W: b.X2 - b.X1 + 1, H: high - low + 1, D: b.Z2 - b.Z1 + 1, Ground: 10}, &[3]int32{b.X1, low, b.Z1}
}

var drawNames = map[string]string{"road": "road", "river": "river", "wall": "wall", "rail": "railway", "coaster": "roller coaster"}

func (s *studio) buildLine(q drawAsk) error {
	name := drawNames[q.Kind]
	if name == "" {
		return errors.New("MapDrop doesn't know how to draw that.")
	}
	l, err := trace(q, q.softness())
	if err != nil {
		return err
	}
	return s.job("Building your "+name, func(ctx context.Context, bot *Bot, w *World) (did, error) {
		have, ex, err := s.readSome(ctx, bot, l.chunks(drawNear+16), true)
		if err != nil {
			return did{}, err
		}
		s.phase("Working it out")
		o, err := planDraw(q, have, s.drawFloor())
		if err != nil {
			return did{}, err
		}
		d, n, err := s.apply(ctx, bot, w, "drawing a "+name, "", bounds(o.to).grow(2), false, have, ex, func(*Volume, []Extra) (*Volume, []Extra, error) { return o.to, o.ex, nil })
		if err == nil {
			s.lineUp(w, q, o, d.Undo)
		}
		if err != nil || n == 0 {
			return d, err
		}
		for _, c := range o.carts {
			if _, err := bot.Do(ctx, fmt.Sprintf("/summon minecart %d %d %d", c[0], c[1], c[2]), 5*time.Second); err != nil && !errors.Is(err, errNoReply) {
				return d, err
			}
		}
		s.mu.Lock()
		if x := s.shot(d.Undo); x != nil && len(o.carts) > 0 {
			x.Carts = o.carts
			s.saveShots()
		}
		s.sketch = nil
		s.mu.Unlock()
		d.Text += "Your " + name + " is built. "
		if len(o.carts) > 0 {
			d.Text += "At the station, get in the cart and press the button. "
		}
		d.Text += "Not right? Tap Undo."
		return d, nil
	})
}

func (s *studio) drawPost(w http.ResponseWriter, r *http.Request) {
	reply := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	bad := func(err error) { reply(map[string]any{"error": friendly(err)}) }
	var q struct {
		drawAsk
		Of string // the line that was worked out
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&q); err != nil {
		bad(err)
		return
	}
	switch q.Do {
	case "plan":
		ctx, stop := context.WithTimeout(r.Context(), 90*time.Second)
		defer stop()
		var k *sketch
		var err error
		if q.Plan {
			k, err = s.planOnPlan(q.drawAsk)
		} else {
			k, err = s.planLine(ctx, q.drawAsk)
		}
		if err != nil {
			bad(err)
			return
		}
		b := bounds(k.o.to)
		reply(map[string]any{"id": k.id, "say": k.o.say, "warn": k.o.warn, "x": b.X1, "z": b.Z1, "w": b.X2 - b.X1 + 1, "d": b.Z2 - b.Z1 + 1, "line": k.o.line})
	case "build":
		if err := s.buildLine(q.drawAsk); err != nil {
			bad(err)
			return
		}
		reply(map[string]any{})
	case "tidy": // where the line will go, for showing as soon as it's drawn
		l, err := trace(q.drawAsk, q.softness())
		if err != nil {
			bad(err)
			return
		}
		p := [][2]float64{}
		for i := range l.x {
			if i%2 == 0 || i == l.n()-1 {
				p = append(p, [2]float64{math.Round(l.x[i]*100) / 100, math.Round(l.z[i]*100) / 100})
			}
		}
		reply(map[string]any{"pts": p})
	case "keep": // the line that was just worked out goes on the plan
		if err := s.keepLine(q.Of); err != nil {
			bad(err)
			return
		}
		reply(map[string]any{})
	case "remove":
		if err := s.dropLine(q.ID); err != nil {
			bad(err)
			return
		}
		reply(map[string]any{})
	case "drop":
		s.mu.Lock()
		s.sketch = nil
		s.mu.Unlock()
		reply(map[string]any{})
	default:
		bad(errors.New("MapDrop doesn't know that tool."))
	}
}
