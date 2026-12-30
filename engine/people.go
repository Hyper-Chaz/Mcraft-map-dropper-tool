package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
)

// The console only tells the builder where players are while they're near enough for him to see. Farther off, it says
// they've gone and nothing more until one of them comes back into range. So the builder asks after anyone he can't see.

const (
	staleAfter = 7 * time.Second         // a place heard about longer ago than this is only where they were last seen
	askEvery   = 400 * time.Millisecond  // how often someone on the move is asked about
	stillAfter = 1500 * time.Millisecond // someone in sight who hasn't moved for this long is checked on
	calmAsk    = 2 * time.Second         // how seldom someone who stays put is asked about
	loudAsk    = time.Minute             // the same, if asking shows up in the players' chat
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

// follow asks the game where players are, while someone is looking at the app: anyone out of the builder's sight, and now
// and then those in sight who don't seem to have moved, as the console can stop telling him about them. Everyone is asked
// about at the same time, so one slow answer doesn't hold up the rest.
func (l *live) follow(ctx context.Context, bot *Bot) {
	type turn struct {
		next   time.Time
		gap    time.Duration
		pos    mgl32.Vec3
		asking bool
	}
	var mu sync.Mutex // for everything below, which the answers change
	turns := map[string]*turn{}
	told := map[string]bool{}
	// Players who are Operators see the replies to commands that work, and one line after another buries their chat. So ask
	// in a way that comes to nothing: a player can't be standing in a barrier, and the game says no and where.
	quiet, misses, rest := true, 0, time.Time{}
	tell := func(k, s string) { // once each, for the report
		if !told[k] {
			told[k] = true
			joinTrace.see(s)
		}
	}
	ask := func(name string, t *turn, slow bool) {
		mu.Lock()
		what := map[bool]string{true: "barrier", false: "air"}[quiet]
		was, asked := quiet, time.Now()
		mu.Unlock()
		// Checking the block at their feet changes nothing, and its reply says where that is. rm keeps it to this dimension.
		r, err := bot.Do(ctx, fmt.Sprintf(`/execute at @a[name="%s",rm=0] run testforblock ~ ~ ~ %s`, strings.ReplaceAll(name, `"`, ""), what), 2*time.Second)
		pos, ok := feet(r)
		mu.Lock()
		defer mu.Unlock()
		t.asking = false
		tell("one"+strconv.FormatBool(ok), fmt.Sprintf("asked where a player is: %q, found %v, %v", r.message, ok, err))
		if err != nil && !errors.Is(err, errNoReply) || err == nil && judge(r) == vStop { // not an Operator, so leave it a while
			rest = time.Now().Add(15 * time.Second)
			return
		}
		if was && quiet && !ok && err == nil && judge(r) != vSlow && !strings.HasSuffix(r.message, "noTargetMatch") {
			if misses++; misses >= 2 { // this console doesn't say where
				quiet = false
				tell("loud", fmt.Sprintf("asking quietly gave %q %q, so asking the other way", r.message, r.params))
			}
		}
		most, least := calmAsk, askEvery
		if !quiet {
			most, least = loudAsk, 2*time.Second
		}
		if slow { // a build is going on, and it comes first
			least = time.Second
		}
		if d := t.pos.Sub(pos); !ok || d.Dot(d) < .3 {
			t.gap = min(max(t.gap, least)*3/2, most)
		} else {
			t.gap = least
		}
		t.next = time.Now().Add(t.gap)
		if ok {
			t.pos = pos
			l.mu.Lock()
			l.found(name, pos, asked)
			l.mu.Unlock()
		}
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
		l.mu.Lock()
		var who []string
		slow := l.held > 0 || l.focus != nil
		if !l.off && time.Since(l.looked) < 4*time.Second {
			near := map[string]*person{}
			for _, p := range l.people {
				near[p.Name] = p
			}
			for _, p := range l.whereabouts() {
				if q := near[p.Name]; q == nil || time.Since(q.at) > stillAfter {
					who = append(who, p.Name)
				}
			}
		}
		all, dim := l.can("querytarget"), l.dim
		l.mu.Unlock()
		mu.Lock()
		now := time.Now()
		if now.Before(rest) || len(who) == 0 {
			mu.Unlock()
			continue
		}
		var due []string
		for _, n := range who[:min(len(who), 16)] {
			t := turns[n]
			if t == nil {
				t = &turn{}
				turns[n] = t
			}
			if !t.asking && !now.Before(t.next) {
				due = append(due, n)
			}
		}
		if !all {
			for _, n := range due {
				t := turns[n]
				t.asking = true
				go ask(n, t, slow)
			}
		}
		mu.Unlock()
		if all && len(due) > 0 {
			asked := time.Now()
			r, err := bot.Do(ctx, fmt.Sprintf(`/querytarget @a[name=!"%s"]`, bot.Name()), 2*time.Second)
			got := targets(r)
			mu.Lock()
			tell("all", fmt.Sprintf("asked where players are: %q, %d found, %v", r.message, len(got), err))
			for _, n := range due {
				if t := turns[n]; len(got) > 0 {
					t.next = time.Now().Add(map[bool]time.Duration{true: time.Second, false: askEvery}[slow])
				} else {
					t.asking = true
					go ask(n, t, slow)
				}
			}
			mu.Unlock()
			l.mu.Lock()
			for u, t := range got {
				if t.dim == dim {
					l.found(l.names[u], t.pos, asked)
				}
			}
			l.mu.Unlock()
		}
	}
}

// rode notes a player getting on or off something. A console says where a horse, a boat or a minecart goes, but not where
// its rider does.
func (l *live) rode(k protocol.EntityLink) {
	if l.rides == nil {
		l.rides = map[int64]int64{}
	}
	if k.Type == protocol.EntityLinkRemove {
		delete(l.rides, k.RiderEntityUniqueID)
	} else {
		l.rides[k.RiderEntityUniqueID] = k.RiddenEntityUniqueID
	}
}

// carried moves whoever is riding something to where it is now.
func (l *live) carried(unique int64, pos mgl32.Vec3) {
	for rider, r := range l.rides {
		if r != unique {
			continue
		}
		for _, p := range l.people {
			if p.unique == rider {
				p.Pos, p.at = pos, time.Now()
			}
		}
	}
}

// pins lists the players and the builder, for moving their pins on the map. It's asked for several times a second.
func (l *live) pins() map[string]any {
	me := l.where()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.looked = time.Now()
	out := []map[string]any{}
	for _, p := range l.whereabouts() {
		if !p.at.IsZero() {
			out = append(out, map[string]any{"name": p.Name, "x": p.Pos[0], "y": p.Pos[1], "z": p.Pos[2], "old": time.Since(p.at) > staleAfter})
		}
	}
	return map[string]any{"id": l.id, "me": [3]float32{me[0], me[1] - 1.62, me[2]}, "players": out}
}

// found is told where the game says a player is.
func (l *live) found(name string, pos mgl32.Vec3, asked time.Time) {
	if !slices.ContainsFunc(l.whereabouts(), func(p person) bool { return p.Name == name }) {
		return // they've left since
	}
	for _, p := range l.people {
		if p.Name == name {
			if p.at.After(asked) { // the console has said since
				return
			}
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
