package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-gl/mathgl/mgl32"
)

// The console only tells the builder where players are while they're near enough for him to see. Farther off, it says
// they've gone and nothing more until one of them comes back into range. So the builder asks after anyone he can't see.

const (
	staleAfter = 7 * time.Second // a place heard about longer ago than this is only where they were last seen
	askEvery   = 2 * time.Second
	stillAfter = 6 * time.Second  // someone in sight who hasn't moved for this long is checked on now and then
	calmAsk    = 10 * time.Second // how seldom someone who stays put is asked about
	loudAsk    = time.Minute      // the same, if asking shows up in the players' chat
)

type person struct {
	Name   string
	Pos    mgl32.Vec3
	unique int64
	at     time.Time // when that was last known to be right
}

// met notes a player who has come into sight. l.mu is held, as it is for the rest of these.
func (l *live) met(id uint64, unique int64, name string, pos mgl32.Vec3) {
	for k, p := range l.people {
		if p.Name == name {
			delete(l.people, k)
		}
	}
	delete(l.far, name)
	l.people[id] = &person{name, pos, unique, time.Now()}
}

// lost notes that a player has gone out of sight, keeping the place they were last seen.
func (l *live) lost(unique int64) {
	name := l.names[unique]
	for k, p := range l.people {
		if p.unique == unique || name != "" && p.Name == name {
			l.far[p.Name] = p
			delete(l.people, k)
		}
	}
}

// left notes that a player has left the world.
func (l *live) left(unique int64) {
	l.lost(unique)
	if n, ok := l.names[unique]; ok {
		delete(l.far, n)
		delete(l.names, unique)
		return
	}
	for n, p := range l.far {
		if p.unique == unique {
			delete(l.far, n)
		}
	}
}

// whereabouts lists the other players by name, with the last place each was known to be. A nil place means none is known.
func (l *live) whereabouts() []person {
	own, seen := l.conn.IdentityData().DisplayName, map[string]bool{"": true}
	seen[own] = true
	var out []person
	add := func(p person) {
		if !seen[p.Name] {
			seen[p.Name] = true
			out = append(out, p)
		}
	}
	for _, p := range l.people {
		q := *p
		q.at = time.Now() // in sight, so it's right even if they're standing still
		add(q)
	}
	for _, p := range l.far {
		add(*p)
	}
	for u, n := range l.names {
		add(person{Name: n, unique: u})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// follow asks the game where players out of the builder's sight are, while someone is looking at the app.
func (l *live) follow(ctx context.Context, bot *Bot) {
	wait, told := askEvery, map[string]bool{}
	type turn struct {
		next time.Time
		gap  time.Duration
		pos  mgl32.Vec3
	}
	turns := map[string]*turn{} // someone who stays put is asked about less and less
	// Players who are Operators see the replies to commands that work, and one line every few seconds buries their chat. So
	// ask in a way that comes to nothing: a player can't be standing in a barrier, and the game says no and where.
	quiet, misses := true, 0
	tell := func(k, s string) { // once each, for the report
		if !told[k] {
			told[k] = true
			joinTrace.see(s)
		}
	}
	for n := 0; ; n++ {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = askEvery
		l.mu.Lock()
		var who []string
		if l.held == 0 && !l.off && l.focus == nil && time.Since(l.looked) < 4*time.Second {
			near := map[string]*person{}
			for _, p := range l.people {
				near[p.Name] = p
			}
			for _, p := range l.whereabouts() {
				if t := turns[p.Name]; t != nil && time.Now().Before(t.next) {
					continue
				}
				if q := near[p.Name]; q == nil || n%4 == 0 && time.Since(q.at) > stillAfter {
					who = append(who, p.Name)
				}
			}
		}
		all, dim := l.can("querytarget"), l.dim
		l.mu.Unlock()
		if len(who) == 0 {
			continue
		}
		who = who[:min(len(who), 8)]
		if all {
			r, err := bot.Do(ctx, fmt.Sprintf(`/querytarget @a[name=!"%s"]`, bot.Name()), 5*time.Second)
			got := targets(r)
			tell("all", fmt.Sprintf("asked where players are: %q, %d found, %v", r.message, len(got), err))
			if len(got) > 0 {
				l.mu.Lock()
				for u, t := range got {
					if t.dim == dim {
						l.found(l.names[u], t.pos)
					}
				}
				l.mu.Unlock()
				continue
			}
		}
		for _, name := range who {
			// Checking the block at their feet changes nothing, and its reply says where that is. rm keeps it to this dimension.
			ask := func(what string) (result, error) {
				return bot.Do(ctx, fmt.Sprintf(`/execute at @a[name="%s",rm=0] run testforblock ~ ~ ~ %s`, strings.ReplaceAll(name, `"`, ""), what), 5*time.Second)
			}
			what := map[bool]string{true: "barrier", false: "air"}[quiet]
			r, err := ask(what)
			pos, ok := feet(r)
			if quiet && !ok && err == nil && judge(r) != vStop && !strings.HasSuffix(r.message, "noTargetMatch") {
				if misses++; misses >= 2 { // this console doesn't say where
					quiet = false
					tell("loud", fmt.Sprintf("asking quietly gave %q %q, so asking the other way", r.message, r.params))
				}
			}
			t := turns[name]
			if t == nil {
				t = &turn{gap: askEvery}
				turns[name] = t
			}
			if d := t.pos.Sub(pos); ok && d.Dot(d) < 2 {
				t.gap = min(t.gap*2, map[bool]time.Duration{true: calmAsk, false: loudAsk}[quiet])
			} else {
				t.gap = askEvery
			}
			if ok {
				t.pos = pos
			}
			t.next = time.Now().Add(t.gap - askEvery/2)
			tell("one"+strconv.FormatBool(ok), fmt.Sprintf("asked where a player is: %q, found %v, %v", r.message, ok, err))
			if err != nil || judge(r) == vStop { // not an Operator, or not answering, so leave it a while
				wait = 15 * time.Second
				break
			}
			if ok {
				l.mu.Lock()
				l.found(name, pos)
				l.mu.Unlock()
			}
		}
	}
}

// found is told where the game says a player is.
func (l *live) found(name string, pos mgl32.Vec3) {
	if name == "" {
		return
	}
	for _, p := range l.people {
		if p.Name == name {
			if d := p.Pos.Sub(pos); d[0]*d[0]+d[2]*d[2] > 9 { // it's stopped being told about them
				p.Pos = pos
			}
			p.at = time.Now()
			return
		}
	}
	l.far[name] = &person{Name: name, Pos: pos, at: time.Now()}
}

// can says whether the game has told the builder about a command.
func (l *live) can(name string) bool {
	if l.game.cmds != nil {
		for _, c := range l.game.cmds.Commands {
			if c.Name == name {
				return true
			}
		}
	}
	return false
}

// feet reads the place out of a reply about the block at a player's feet.
func feet(r result) (mgl32.Vec3, bool) {
	for _, m := range append([]result{r}, r.more...) {
		if !strings.Contains(m.message, "testforblock") || len(m.params) < 3 {
			continue
		}
		var p mgl32.Vec3
		ok := true
		for i := range p {
			v, err := strconv.ParseFloat(strings.Trim(m.params[i], " ,"), 32)
			ok = ok && err == nil
			p[i] = float32(v)
		}
		if ok {
			return p.Add(mgl32.Vec3{.5, 0, .5}), true
		}
	}
	return mgl32.Vec3{}, false
}

type target struct {
	pos mgl32.Vec3
	dim int32
}

// targets reads the list that /querytarget gives, by each player's number.
func targets(r result) map[int64]target {
	out := map[int64]target{}
	for _, m := range append([]result{r}, r.more...) {
		for _, s := range append([]string{m.message}, m.params...) {
			a, b := strings.IndexByte(s, '['), strings.LastIndexByte(s, ']')
			if a < 0 || b < a {
				continue
			}
			var l []struct {
				Dimension int32
				Position  *struct{ X, Y, Z float32 }
				UniqueID  json.RawMessage
			}
			if json.Unmarshal([]byte(s[a:b+1]), &l) != nil {
				continue
			}
			for _, t := range l {
				if u, err := strconv.ParseInt(strings.Trim(string(t.UniqueID), `"`), 10, 64); err == nil && t.Position != nil {
					out[u] = target{mgl32.Vec3{t.Position.X, t.Position.Y - 1.62, t.Position.Z}, t.Dimension}
				}
			}
		}
	}
	return out
}
