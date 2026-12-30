package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/go-gl/mathgl/mgl32"
)

// The console only sends enchantments, health and effects for players the builder can see. So for someone far off, he pops
// over, stays above them for a moment while that arrives, and goes back to where he was.

const peekUp = 12 // how far above them he stays, out of their way

// near says whether the console is showing the builder this player now.
func (l *live) near(name string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, p := range l.people {
		if p.Name == name {
			return true
		}
	}
	return false
}

// peek visits a player who's out of sight. It gives false if he couldn't, or they didn't come into view.
func (a *app) peek(ctx context.Context, bot *Bot, name string) bool {
	l := bot.live
	if l.near(name) || !l.folk.away.TryLock() { // one visit at a time
		return l.near(name)
	}
	defer l.folk.away.Unlock()
	free := func() bool {
		l.mu.Lock()
		reading := l.held > 0 || l.focus != nil
		l.mu.Unlock()
		a.mu.Lock()
		defer a.mu.Unlock()
		return !reading && a.bot == bot && !a.running && a.busy == ""
	}
	// rm keeps this to his own dimension, so he never leaves it.
	r, err := bot.Do(ctx, fmt.Sprintf(`/execute at @a[name="%s",rm=0] run testforblock ~ ~ ~ barrier`, strings.ReplaceAll(name, `"`, "")), 5*time.Second)
	to, ok := feet(r)
	if err != nil || !ok || !free() {
		return false
	}
	from := l.where().Sub(mgl32.Vec3{0, 1.62, 0})
	if from[1] > 320 { // he hasn't been told where he came in
		r, _ := bot.Do(ctx, "/execute at @s run testforblock ~ ~ ~ barrier", 3*time.Second)
		if p, ok := feet(r); ok {
			from = p
		} else {
			from[1] = 100
		}
	}
	began := time.Now()
	at := func(p mgl32.Vec3) string { return fmt.Sprintf("/tp @s %.1f %.1f %.1f", p[0], min(p[1], 316), p[2]) }
	if _, err := bot.Do(ctx, at(to.Add(mgl32.Vec3{0, peekUp, 0})), 5*time.Second); err != nil {
		return false
	}
	defer func() {
		if free() { // a build that's just begun decides where he goes
			_, _ = bot.Do(bot.ctx, at(from), 5*time.Second)
		}
	}()
	told := func() bool { // what they wear comes just after they do
		l.folk.mu.Lock()
		defer l.folk.mu.Unlock()
		return l.folk.get(name).dressed.After(began)
	}
	for time.Since(began) < 3*time.Second && ctx.Err() == nil && !(l.near(name) && told()) {
		time.Sleep(25 * time.Millisecond)
	}
	if l.near(name) {
		time.Sleep(250 * time.Millisecond) // health and effects follow
	}
	joinTrace.see(fmt.Sprintf("popped over to see a player: in view %v, what they wear %v, after %.1f s", l.near(name), told(), time.Since(began).Seconds()))
	return l.near(name)
}

// wearing puts down what asking found a player to have on. What's already known about the same thing, such as its
// enchantments, is kept. hand is false if what they hold wasn't asked about.
func (p *body) wearing(o *outfit, hand bool) {
	for i, id := range o.id {
		switch g := p.wear[i]; {
		case i == wearHand && !hand:
		case id == "" && g != nil:
			p.wear[i] = nil
			p.wearVer++
		case id != "" && (g == nil || g.ID != id):
			p.wear[i] = &gear{ID: id, Name: title(id), N: 1, Slot: -1, Far: true}
			p.wearVer++
		}
	}
	if hand && o.slot >= 0 {
		p.slot = o.slot
	}
	p.seen = time.Now()
}
