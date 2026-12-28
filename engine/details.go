package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// The last stage of a build: filling chests with commands, then signs, beds and pots by hand.

var errDropped = errors.New("the console dropped the builder")

// Report is what became of the details, for the player to read.
type Report struct {
	Signs, SignsDone   int
	Chests, ChestsDone int
	Beds, BedsDone     int
	Pots, PotsDone     int
	Other              int      // records nothing can put in a console world, such as mob spawners
	Items              []string // things this console doesn't have
	Why                string   // why some were left, if it's known
}

func (r *Report) empty() bool { return r == nil || r.Signs+r.Chests+r.Beds+r.Pots+r.Other == 0 }

// left says whether anything that could be done wasn't.
func (r *Report) left() bool {
	return r != nil && (r.SignsDone < r.Signs || r.ChestsDone < r.Chests || r.BedsDone < r.Beds || r.PotsDone < r.Pots)
}

// details lists what's written and stored inside a box, in world coordinates, along with the block each belongs to.
func (s *studio) details(w *World, b Box, v *Volume) (out []handJob) {
	at := map[[3]int32]Extra{}
	for _, st := range s.stands(w) {
		if st.l != nil {
			for _, e := range st.l.Extras {
				if b.has(e.X, e.Z) {
					at[[3]int32{e.X, e.Y, e.Z}] = e
				}
			}
		}
		it := st.it
		if it == nil || !it.box().hits(b) {
			continue
		}
		m, err := s.model(it.Src, it.Rot)
		if err != nil {
			continue
		}
		dy := s.level(w, it) - m.Ground
		for _, e := range m.extras(b.X1-it.X, b.Z1-it.Z, b.X2-it.X, b.Z2-it.Z) {
			e.X, e.Y, e.Z = e.X+it.X, e.Y+dy, e.Z+it.Z
			at[[3]int32{e.X, e.Y, e.Z}] = e
		}
	}
	l := make([]Extra, 0, len(at))
	for _, e := range at {
		l = append(l, e)
	}
	l = fits(l, func(x, y, z int32) State { return v.States[v.At(x, y, z)] })
	sort.Slice(l, func(i, j int) bool {
		a, b := l[i], l[j]
		if a.X>>6 != b.X>>6 {
			return a.X>>6 < b.X>>6
		}
		if a.Z>>6 != b.Z>>6 {
			return a.Z>>6 < b.Z>>6
		}
		return a.X < b.X || a.X == b.X && (a.Z < b.Z || a.Z == b.Z && a.Y < b.Y)
	})
	for _, e := range l {
		if e.Kind == "other" {
			e.Raw = nil
		}
		out = append(out, handJob{e, v.States[v.At(e.X, e.Y, e.Z)]})
	}
	return
}

// finishing does every detail it can. Only a lost connection or a pause stops it early; anything else is counted and passed over.
func finishing(ctx context.Context, by commander, names map[string]bool, jobs []handJob, under func(x, y, z int32) State, use func() *hands, say func(string, ...any), unsure ...bool) (*Report, error) {
	r := &Report{}
	var byHand []handJob
	missing := map[string]bool{}
	var region [2]int32
	first := true
	load := func(j handJob) error { // keep the area round the next few details loaded
		k := [2]int32{j.X >> 6, j.Z >> 6}
		if !first && k == region {
			return nil
		}
		first, region = false, k
		for _, c := range []string{"/tickingarea remove mapdrop", fmt.Sprintf("/tickingarea add %d 0 %d %d 0 %d mapdrop true", k[0]<<6, k[1]<<6, k[0]<<6+63, k[1]<<6+63), fmt.Sprintf("/tp @s %d %d %d", k[0]<<6+32, min(j.Y+12, 316), k[1]<<6+32)} {
			if _, err := by.Do(ctx, c, 5*time.Second); err != nil && !errors.Is(err, errNoReply) {
				return err
			}
		}
		return nil
	}
	defer func() {
		c, stop := context.WithTimeout(context.Background(), 3*time.Second)
		defer stop()
		_, _ = by.Do(c, "/tickingarea remove mapdrop", 2*time.Second)
	}()
	for _, j := range jobs {
		switch j.Kind {
		case "items":
			r.Chests++
		case "sign":
			r.Signs++
			byHand = append(byHand, j)
		case "bed":
			r.Beds++
			byHand = append(byHand, j)
		case "pot":
			r.Pots++
			byHand = append(byHand, j)
		default:
			r.Other++
		}
	}
	n := 0
	for _, j := range jobs {
		if j.Kind != "items" {
			continue
		}
		n++
		say("Filling chest %d of %d", n, r.Chests)
		if err := load(j); err != nil {
			return r, err
		}
		var wg sync.WaitGroup
		var mu sync.Mutex
		var lost error
		ok := true
		gate := make(chan struct{}, 8)
		for _, q := range j.Items {
			if len(names) > 0 && !names["minecraft:"+q.Name] {
				missing[q.Name] = true
				continue
			}
			wg.Add(1)
			gate <- struct{}{}
			go func() {
				defer func() { <-gate; wg.Done() }()
				cmd := fmt.Sprintf("/replaceitem block %d %d %d slot.container %d %s %d %d", j.X, j.Y, j.Z, q.Slot, q.Name, max(1, q.Count), q.Data)
				for try := 0; try < 60; try++ {
					a, err := by.Do(ctx, cmd, 10*time.Second)
					if err != nil && !errors.Is(err, errNoReply) {
						mu.Lock()
						lost = err
						mu.Unlock()
						return
					}
					v := judge(a)
					if err == nil && v == vDone {
						return
					}
					if err == nil && v == vFailed {
						mu.Lock()
						ok = false
						mu.Unlock()
						return
					}
					time.Sleep(250 * time.Millisecond) // not loaded yet, or busy
				}
				mu.Lock()
				ok = false
				mu.Unlock()
			}()
		}
		wg.Wait()
		if lost != nil {
			return r, lost
		}
		if ok {
			r.ChestsDone++
		}
	}
	for k := range missing {
		r.Items = append(r.Items, k)
	}
	sort.Strings(r.Items)
	if len(byHand) == 0 {
		return r, nil
	}
	say("Getting ready for signs, beds and plants")
	p := use()
	defer p.Close()
	for _, c := range []string{"/gamemode creative @s", "/clear @s"} { // empty hands, whatever an earlier try left in them
		if _, err := by.Do(ctx, c, 5*time.Second); err != nil && !errors.Is(err, errNoReply) {
			return r, err
		}
	}
	defer func() {
		c, stop := context.WithTimeout(context.Background(), 3*time.Second)
		defer stop()
		_, _ = by.Do(c, "/clear @s", 2*time.Second)
	}()
	// Signs first, as they need empty hands.
	sort.SliceStable(byHand, func(i, j int) bool { return byHand[i].Kind == "sign" && byHand[j].Kind != "sign" })
	first = true
	fails := map[string]int{}
	for i, j := range byHand {
		if fails[j.Kind] >= 4 { // it clearly isn't going to work here
			continue
		}
		say("Adding signs, beds and plants, %d of %d", i+1, len(byHand))
		if err := load(j); err != nil {
			return r, err
		}
		if j.Kind == "pot" && len(names) > 0 && !names["minecraft:"+j.Plant] {
			continue
		}
		if len(unsure) > 0 && unsure[0] { // it may not all be there, if the build was stopped partway
			if a, err := by.Do(ctx, fmt.Sprintf("/testforblock %d %d %d %s", j.X, j.Y, j.Z, bareName(j.Block)), 5*time.Second); err == nil && judge(a) == vFailed {
				switch j.Kind {
				case "sign":
					r.Signs--
				case "bed":
					r.Beds--
				case "pot":
					r.Pots--
				}
				continue
			}
		}
		ok := false
		for try := 0; (try < 1 || try < 2 && fails[j.Kind] <= 0) && !ok && ctx.Err() == nil && p.ctx.Err() == nil; try++ { // the ground round a new spot may still be loading
			switch j.Kind {
			case "sign":
				ok = p.sign(ctx, by, j)
			case "bed":
				ok = p.bed(ctx, by, j, under(j.X, j.Y-1, j.Z))
			case "pot":
				ok = p.pot(ctx, by, j)
			}
		}
		if ok {
			switch j.Kind {
			case "sign":
				r.SignsDone++
			case "bed":
				r.BedsDone++
			case "pot":
				r.PotsDone++
			}
		}
		if ctx.Err() != nil {
			return r, ctx.Err()
		}
		if p.ctx.Err() != nil {
			return r, errDropped
		}
		if !ok && r.Why == "" && r.ChestsDone == r.Chests {
			r.Why = p.why
		}
		if ok {
			fails[j.Kind] = -1 << 20 // it works here, so odd misses don't stop the rest
		} else {
			fails[j.Kind]++
		}
	}
	return r, nil
}

// plus adds up what became of two lots of details.
func (r *Report) plus(o *Report) *Report {
	if r == nil {
		return o
	} else if o == nil {
		return r
	}
	n := *r
	n.Signs, n.SignsDone = n.Signs+o.Signs, n.SignsDone+o.SignsDone
	n.Chests, n.ChestsDone = n.Chests+o.Chests, n.ChestsDone+o.ChestsDone
	n.Beds, n.BedsDone = n.Beds+o.Beds, n.BedsDone+o.BedsDone
	n.Pots, n.PotsDone = n.Pots+o.Pots, n.PotsDone+o.PotsDone
	n.Other += o.Other
	for _, i := range o.Items {
		if !slices.Contains(n.Items, i) {
			n.Items = append(n.Items, i)
		}
	}
	if n.Why == "" {
		n.Why = o.Why
	}
	return &n
}

func (r *Report) words() string {
	if r.empty() {
		return ""
	}
	var good, bad []string
	add := func(done, all int, one, many, did, didnt string) {
		if all == 0 {
			return
		}
		w := func(n int) string {
			if n == 1 {
				return "1 " + one
			}
			return fmt.Sprintf("%d %s", n, many)
		}
		if done > 0 {
			good = append(good, did+" "+w(done))
		}
		if done < all {
			bad = append(bad, w(all-done)+" "+didnt)
		}
	}
	add(r.ChestsDone, r.Chests, "chest", "chests", "filled", "couldn't be filled")
	add(r.SignsDone, r.Signs, "sign", "signs", "wrote", "stayed blank")
	add(r.BedsDone, r.Beds, "bed", "beds", "coloured", "kept the usual colour")
	add(r.PotsDone, r.Pots, "pot", "pots", "planted", "stayed empty")
	out := ""
	if len(good) > 0 {
		out = strings.ToUpper(good[0][:1]) + good[0][1:]
		if len(good) > 1 {
			out += ", " + strings.Join(good[1:], ", ")
		}
		out += ". "
	}
	if len(bad) > 0 {
		b := strings.Join(bad, ", ")
		out += strings.ToUpper(b[:1]) + b[1:]
		if r.Why != "" {
			out += ", because " + r.Why
		}
		out += ". "
	}
	if len(r.Items) > 0 {
		out += fmt.Sprintf("Left out items this console doesn't have: %s. ", strings.Join(r.Items[:min(5, len(r.Items))], ", "))
	}
	if r.Other > 0 {
		out += fmt.Sprintf("%d other things, such as spawners, banners or command blocks, come without what was set inside them.", r.Other)
	}
	return strings.TrimSpace(out)
}
