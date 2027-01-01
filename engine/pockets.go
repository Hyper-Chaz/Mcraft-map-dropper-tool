package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// What a player carries. The game won't hand over the list, but it will say yes or no to "does this player have one of
// these, here?". So the builder asks, many things to a question, and narrows it down: which things, which places they're
// in, and how many. Every question is put so that the answer is always a command that came to nothing, because the game
// shows Operators the commands that work, and hundreds of lines would bury their chat.

// pockets is what was found, and how far a look has got.
type pockets struct {
	at    time.Time
	ender bool // the ender chest was looked in too
	items []gear
	busy  bool
	done  int
	of    int
	err   string
	stage string
}

func (p *pockets) view() map[string]any {
	m := map[string]any{"busy": p.busy, "done": p.done, "of": p.of, "error": p.err, "ender": p.ender, "stage": p.stage}
	if !p.at.IsZero() {
		m["secs"], m["items"] = int(time.Since(p.at).Seconds()), append([]gear{}, p.items...)
	}
	return m
}

// asker puts yes or no questions about one player.
type asker struct {
	bot  *Bot
	name string
	note func()
	hush func(bool)   // remembers that the chat has to be put back
	lv   int          // the player's level, where that came with the rest
	long atomic.Int64 // the longest question, for the report
	loud bool         // this console doesn't say why a command came to nothing, so ask in a way that works out when the answer's yes
}

// all asks several things at once. Each answer is 1 for yes, 0 for no, or -1 if the game didn't understand or answer.
func (q *asker) all(ctx context.Context, what []string) ([]int8, error) {
	out := make([]int8, len(what))
	var wg sync.WaitGroup
	var mu sync.Mutex
	var bad error
	gate := make(chan struct{}, 96)
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	for i, w := range what {
		select {
		case gate <- struct{}{}:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func() {
			defer func() { <-gate; wg.Done() }()
			v, err := q.one(ctx, w)
			mu.Lock()
			defer mu.Unlock()
			if err != nil && bad == nil {
				bad = err
				stop()
			}
			out[i] = v
			if q.note != nil {
				q.note()
			}
		}()
	}
	wg.Wait()
	if bad == nil {
		bad = ctx.Err()
	}
	return out, bad
}

// one asks whether the player matches. The block test after it can't come true, so the command never succeeds: if the
// player matches, the reply is about the block, and if not, it's about the player.
func (q *asker) one(ctx context.Context, what string) (int8, error) {
	return q.put(ctx, q.line(what))
}

func (q *asker) line(what string) string {
	if q.loud {
		return fmt.Sprintf(`/testfor @a[name="%s",%s]`, strings.ReplaceAll(q.name, `"`, ""), what)
	}
	return fmt.Sprintf(`/execute if entity @a[name="%s",%s] run testforblock ~ ~ ~ barrier`, strings.ReplaceAll(q.name, `"`, ""), what)
}

func (q *asker) put(ctx context.Context, cmd string) (int8, error) {
	q.long.Store(max(q.long.Load(), int64(len(cmd))))
	for try := 0; ; try++ {
		r, err := q.bot.Do(ctx, cmd, 8*time.Second)
		if errors.Is(err, errNoReply) {
			return -1, nil
		}
		if err != nil {
			return -1, err
		}
		q.bot.live.heard(cmd, r)
		if strings.Contains(r.message, "testforblock") || q.loud && !strings.Contains(r.message, "noTarget") && (r.ok || strings.Contains(r.message, "testfor.success")) {
			return 1, nil
		}
		switch v := judge(r); {
		case v == vStop:
			return -1, stopReason(r, q.bot.Name())
		case v == vSlow && try < 30:
			time.Sleep(60 * time.Millisecond)
			continue
		case strings.Contains(r.message, "syntax"), strings.Contains(r.message, "invalid"), strings.Contains(r.message, "notFound"), strings.Contains(r.message, "tooBig"):
			return -1, nil
		}
		return 0, nil
	}
}

// heard notes the first few kinds of reply to these questions, for the report.
func (l *live) heard(cmd string, r result) {
	l.folk.mu.Lock()
	defer l.folk.mu.Unlock()
	if l.folk.told == nil {
		l.folk.told = map[string]bool{}
	}
	if k := r.message + fmt.Sprint(len(r.params)); !l.folk.told[k] && len(l.folk.told) < 8 {
		l.folk.told[k] = true
		if len(cmd) > 160 {
			cmd = cmd[:160] + "..."
		}
		joinTrace.see(fmt.Sprintf("asked about a player: %s, and the game said %q %v", strings.ReplaceAll(cmd, "@a[name=", "@a[..."), r.message, r.ok))
	}
}

// aloud switches to asking in the other way, which shows in Operators' chat, so it has the game keep replies to itself
// until the asking is done. It gives what puts that back.
func (q *asker) aloud(ctx context.Context) func() {
	q.loud = true
	if v, ok := q.bot.live.rule("sendcommandfeedback"); ok && v == false {
		return func() {}
	}
	q.hush(true)
	_, _ = q.bot.Do(ctx, "/gamerule sendcommandfeedback false", 5*time.Second)
	return func() {
		if q.bot.chatty(q.bot.ctx) {
			q.hush(false)
		}
	}
}

// chatty has the game show replies to commands again, and reports whether it took that.
func (b *Bot) chatty(ctx context.Context) bool {
	r, err := b.Do(ctx, "/gamerule sendcommandfeedback true", 5*time.Second)
	if err != nil {
		return errors.Is(err, errNoReply)
	}
	v := judge(r)
	return v != vStop && v != vSlow
}

// hush saves whether replies to commands are being kept out of the chat, so that a lost connection can't leave them out.
func (s *studio) hush(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conf.Hushed = on
	s.saveConf()
}

// unhush puts replies to commands back in the chat if a look was cut short. s.mu is held.
func (s *studio) unhush() {
	if !s.conf.Hushed {
		return
	}
	a := s.a
	a.mu.Lock()
	bot := a.bot
	a.mu.Unlock()
	if bot == nil || bot.Err() != nil || time.Since(s.unhushed) < 15*time.Second || bot.live.looking() {
		return
	}
	s.unhushed = time.Now()
	go func() {
		if bot.chatty(bot.ctx) {
			s.hush(false)
		}
	}()
}

// looking reports whether someone's things are being looked through now.
func (l *live) looking() bool {
	l.folk.mu.Lock()
	defer l.folk.mu.Unlock()
	for _, p := range l.folk.by {
		if p.bag.busy {
			return true
		}
	}
	return false
}

// level finds a player's experience level by halving.
func (q *asker) level(ctx context.Context) (int, bool) {
	marks := []int{0, 1, 5, 10, 20, 30, 50, 100, 1000, 24792}
	var what []string
	for _, m := range marks[:len(marks)-1] {
		what = append(what, fmt.Sprintf("lm=%d", m))
	}
	r, err := q.all(ctx, what)
	if err != nil || r[0] != 1 {
		return 0, false
	}
	lo, hi := 0, 1
	for i, v := range r {
		if v == 1 {
			lo, hi = marks[i], marks[i+1]
		}
	}
	for hi-lo > 1 {
		m := (lo + hi) / 2
		v, err := q.one(ctx, fmt.Sprintf("lm=%d", m))
		if err != nil || v < 0 {
			return 0, false
		}
		if v == 1 {
			lo = m
		} else {
			hi = m
		}
	}
	return lo, true
}

// dimension names where a player is when they aren't in the builder's own dimension.
func (q *asker) dimension(ctx context.Context) string {
	for _, d := range [][2]string{{"nether", "The Nether"}, {"the_end", "The End"}, {"overworld", "The Overworld"}} {
		// rm keeps the search to the dimension it's asked from.
		v, err := q.put(ctx, fmt.Sprintf(`/execute in %s positioned 0 80 0 if entity @a[name="%s",rm=0] run testforblock 0 80 0 barrier`, d[0], strings.ReplaceAll(q.name, `"`, "")))
		if err != nil {
			return ""
		}
		if v == 1 {
			return d[1]
		}
	}
	return ""
}

// pocket is one place a player keeps things.
type pocket struct {
	id, loc string
	n       int
}

var pocketsAll = []pocket{{"hotbar", "slot.hotbar", 9}, {"bag", "slot.inventory", 27}, {"ender", "slot.enderchest", 27}}

// single says that only one of these fits in a place, so there's no need to ask how many.
func single(id string) bool {
	for _, s := range []string{"_sword", "_pickaxe", "_axe", "_shovel", "_hoe", "_helmet", "_chestplate", "_leggings", "_boots", "_bucket", "_boat", "_raft", "minecart", "shulker_box", "_horse_armor", "potion", "_bed", "_spear", "music_disc", "record_", "_bundle"} {
		if strings.HasSuffix(id, s) || strings.HasPrefix(id, s) {
			return true
		}
	}
	return slices.Contains([]string{"bow", "crossbow", "trident", "mace", "shield", "elytra", "shears", "fishing_rod", "flint_and_steel", "saddle", "enchanted_book", "totem_of_undying", "spyglass", "brush", "bed", "cake", "carrot_on_a_stick", "warped_fungus_on_a_stick", "bundle", "goat_horn", "turtle_helmet"}, id)
}

// itemIDs is everything a player could be carrying, in the game's own words.
func (l *live) itemIDs() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	reg := map[string]bool{}
	for _, e := range l.conn.GameData().Items {
		if n := strings.TrimPrefix(e.Name, "minecraft:"); n != "air" && !strings.HasPrefix(n, "item.") {
			reg[n] = true
		}
	}
	var out []string
	seen := map[string]bool{}
	words := l.game.words("Item")
	for _, n := range words { // the list also has old names for things, which would find the same stack twice
		if (len(reg) == 0 || reg[n]) && !seen[n] && n != "air" {
			seen[n] = true
			out = append(out, n)
		}
	}
	if len(out) < 300 {
		out = out[:0]
		for n := range reg {
			out = append(out, n)
		}
		if len(out) == 0 {
			out = append(out, usualItems...)
		}
	}
	// Common things first, so a look can show something early on.
	rank := map[string]int{}
	for i, n := range usualItems {
		rank[n] = i - len(usualItems)
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := rank[out[i]], rank[out[j]]; a != b {
			return a < b
		}
		return out[i] < out[j]
	})
	return out
}

// lookIn starts finding out what a player carries. With item set, only that is looked for, which takes a moment.
func (s *studio) lookIn(name string, ender bool, item string) error {
	a := s.a
	a.mu.Lock()
	bot, busy := a.bot, a.running || a.busy != ""
	a.mu.Unlock()
	switch {
	case bot == nil || bot.Err() != nil:
		return errors.New("Join your world first.")
	case busy:
		return errors.New("Brickie is busy building. Pause him first.")
	case name == "":
		return errors.New("Pick a player first.")
	}
	l := bot.live
	l.folk.mu.Lock()
	defer l.folk.mu.Unlock()
	p := l.folk.get(name)
	if p.bag.busy {
		return nil
	}
	p.bag.busy, p.bag.err, p.bag.done, p.bag.of, p.bag.stage = true, "", 0, 0, "Asking the game"
	go func() {
		ctx, stop := context.WithTimeout(bot.ctx, 4*time.Minute)
		defer stop()
		began := time.Now()
		ids := []string{item}
		if item == "" {
			ids = l.itemIDs()
		}
		q := &asker{bot: bot, name: name, hush: s.hush, lv: -1}
		step := func(stage string, of int) {
			l.folk.mu.Lock()
			p.bag.stage, p.bag.done, p.bag.of = stage, 0, of
			l.folk.mu.Unlock()
		}
		asked := 0
		q.note = func() {
			asked++ // the caller's lock covers this
			l.folk.mu.Lock()
			p.bag.done++
			l.folk.mu.Unlock()
		}
		seen := make(chan bool, 1)
		if item == "" { // someone far off is visited while the questions are asked, for what can't be asked about
			go func() { seen <- a.peek(ctx, bot, name) }()
		} else {
			seen <- false
		}
		items, on, err := q.find(ctx, ids, ender, step)
		if err == nil && len(seen) == 0 {
			step("Seeing what's enchanted", 0)
		}
		visited := <-seen // he's back where he was
		joinTrace.see(fmt.Sprintf("looked at what a player carries: %d stacks from %d questions about %d things in %.1f s, %v", len(items), asked, len(ids), time.Since(began).Seconds(), err))
		l.folk.mu.Lock()
		defer l.folk.mu.Unlock()
		p.bag.busy = false
		how := "finished"
		if err != nil {
			how = "stopped: " + err.Error()
		}
		l.folk.look, l.folk.lookAt = fmt.Sprintf("%d stacks from %d questions, longest %d characters, in %.1f s, loud %v, visited %v, %s", len(items), asked, q.long.Load(), time.Since(began).Seconds(), q.loud, visited, how), time.Now()
		if on != nil && !visited {
			p.wearing(on, true)
		}
		if q.lv >= 0 {
			p.level = q.lv
		}
		if err != nil {
			p.bag.err = friendly(err)
			return
		}
		if item != "" { // only what was looked for has changed
			keep := slices.DeleteFunc(slices.Clone(p.bag.items), func(g gear) bool { return g.ID == item && (ender || g.Where != "ender") })
			for _, g := range items {
				keep = slices.DeleteFunc(keep, func(o gear) bool { return o.Where == g.Where && o.Slot == g.Slot })
				keep = append(keep, g)
			}
			items = keep
			if p.bag.at.IsZero() {
				return // there's been no full look yet, so this isn't all they have
			}
		} else {
			p.bag.ender = ender
			p.bag.at = time.Now()
		}
		sort.Slice(items, func(i, j int) bool {
			if a, b := pocketOrder(items[i].Where), pocketOrder(items[j].Where); a != b {
				return a < b
			}
			return items[i].Slot < items[j].Slot
		})
		p.bag.items = items
	}()
	return nil
}

func pocketOrder(id string) int {
	return slices.IndexFunc(pocketsAll, func(p pocket) bool { return p.id == id })
}

var errMum = errors.New("This console won't say what players are carrying.\nTap Copy report in More and paste it into the chat.")

// wornAt is where a player wears and holds things, in the order they're kept in.
var wornAt = [wearAll]string{"slot.armor.head", "slot.armor.chest", "slot.armor.legs", "slot.armor.feet", "slot.weapon.mainhand", "slot.weapon.offhand"}

// wearable picks out what can go in one of those places. What's in the main hand is one of the things in the hotbar, so
// that's left until those are known.
func wearable(ids []string, place int) (out []string) {
	for _, id := range ids {
		ok := false
		switch place {
		case wearHead:
			ok = strings.HasSuffix(id, "_helmet") || strings.HasSuffix(id, "_head") || strings.HasSuffix(id, "_skull") || id == "skull" || id == "carved_pumpkin"
		case wearChest:
			ok = strings.HasSuffix(id, "_chestplate") || id == "elytra"
		case wearLegs:
			ok = strings.HasSuffix(id, "_leggings")
		case wearFeet:
			ok = strings.HasSuffix(id, "_boots")
		case wearOff:
			ok = slices.Contains([]string{"shield", "totem_of_undying", "filled_map", "arrow", "firework_rocket", "nautilus_shell"}, id)
		}
		if ok {
			out = append(out, id)
		}
	}
	return
}

// have is a thing a player has some of in one place.
type have struct {
	p  pocket
	id string
}

// batch asks which of many things are in which places: many to a question where the console allows that, narrowing down
// from there.
func (q *asker) batch(ctx context.Context, want []group, many bool, stage string, step func(string, int)) (got []have, err error) {
	if !many {
		var all []have
		var what []string
		for _, g := range want {
			for _, id := range g.ids {
				all = append(all, have{g.p, id})
				what = append(what, fmt.Sprintf("hasitem={item=%s,location=%s}", id, g.p.loc))
			}
		}
		step(stage, len(what))
		r, err := q.all(ctx, what)
		if err != nil {
			return nil, err
		}
		for i, v := range r {
			if v == 1 {
				got = append(got, all[i])
			}
		}
		return got, nil
	}
	var gs []group
	for _, g := range want {
		for i := 0; i < len(g.ids); {
			j, n := i, len(q.line("hasitem=[]"))
			for j < len(g.ids) {
				if n += len(noneOf(g.ids[j], g.p.loc)) + 1; n > askMost && j > i {
					break
				}
				j++
			}
			gs = append(gs, group{g.p, g.ids[i:j]})
			i = j
		}
	}
	for len(gs) > 0 {
		step(stage, len(gs))
		what := make([]string, len(gs))
		for i, g := range gs {
			var l []string
			for _, id := range g.ids {
				l = append(l, noneOf(id, g.p.loc))
			}
			what[i] = "hasitem=[" + strings.Join(l, ",") + "]"
		}
		r, err := q.all(ctx, what)
		if err != nil {
			return nil, err
		}
		var next []group
		for i, g := range gs {
			switch {
			case r[i] == 1: // none of these
			case len(g.ids) == 1:
				if r[i] == 0 {
					got = append(got, have{g.p, g.ids[0]})
				}
			default: // some of them, or one has a name this console doesn't take
				m := max(1, len(g.ids)/4)
				for k := 0; k < len(g.ids); k += m {
					next = append(next, group{g.p, g.ids[k:min(len(g.ids), k+m)]})
				}
			}
		}
		gs = next
	}
	return got, nil
}

// askMost is how long a question may be. It's a little under what a console takes.
const askMost = lineMost - 22

func noneOf(id, loc string) string { return "{item=" + id + ",location=" + loc + ",quantity=0}" }

// group is some things to ask about in one place.
type group struct {
	p   pocket
	ids []string
}

// canMany finds out whether this console can be asked about several things at once. r is its answers to manyTest. Having
// none of something and having some can't both be so.
func canMany(r []int8) bool {
	return r[0] >= 0 && r[1] >= 0 && r[0] != r[1] && r[2] >= 0 && (r[2] == 1) == (r[1] == 0 && r[3] == 0)
}

var manyTest = []string{"hasitem={item=dirt,location=slot.hotbar,quantity=0}", "hasitem={item=dirt,location=slot.hotbar,quantity=1..}",
	"hasitem=[{item=dirt,location=slot.hotbar,quantity=0},{item=stone,location=slot.hotbar,quantity=0}]", "hasitem={item=stone,location=slot.hotbar,quantity=1..}"}

// outfit is what a player wears and holds, as far as asking can tell, which doesn't include enchantments.
type outfit struct {
	id   [wearAll]string
	slot int // which of the nine is held, or -1
}

// armour asks what a player has on and in their other hand. It takes a few questions, wherever they are.
func (q *asker) armour(ctx context.Context, ids []string, many bool, step func(string, int)) (o outfit, err error) {
	o.slot = -1
	var want []group
	for i, loc := range wornAt {
		if l := wearable(ids, i); len(l) > 0 {
			want = append(want, group{pocket{fmt.Sprint(i), loc, 1}, l})
		}
	}
	got, err := q.batch(ctx, want, many, "Seeing what they wear", step)
	for _, h := range got {
		o.id[h.p.id[0]-'0'] = h.id
	}
	return o, err
}

// find does the looking. With only one thing to look for, what they wear is left out.
func (q *asker) find(ctx context.Context, ids []string, ender bool, step func(string, int)) ([]gear, *outfit, error) {
	places := pocketsAll[:2]
	if ender {
		places = pocketsAll
	}
	r, err := q.all(ctx, append([]string{"lm=0"}, manyTest...))
	if err != nil {
		return nil, nil, err
	}
	if r[0] != 1 {
		done := q.aloud(ctx)
		defer done()
		v, err := q.one(ctx, "lm=0")
		switch {
		case err != nil:
			return nil, nil, err
		case v < 0:
			return nil, nil, errMum
		case v != 1:
			return nil, nil, errors.New("The game can't find that player just now. If they've died or are still loading in, try again in a moment.")
		}
		joinTrace.see("asking quietly about what a player carries doesn't work here, so asking the other way")
		if n, ok := q.level(ctx); ok {
			q.lv = n
		}
		if r, err = q.all(ctx, append([]string{"lm=0"}, manyTest...)); err != nil {
			return nil, nil, err
		}
	}
	if r = r[1:]; r[1] < 0 {
		return nil, nil, errMum
	}
	many := canMany(r)
	// What do they have, and what do they wear? The two are asked together, as neither needs the other.
	var want []group
	for _, p := range places {
		want = append(want, group{p, ids})
	}
	var on *outfit
	if len(ids) > 1 {
		on = &outfit{slot: -1}
		for i, loc := range wornAt {
			if l := wearable(ids, i); len(l) > 0 {
				want = append(want, group{pocket{fmt.Sprint(i), loc, 1}, l})
			}
		}
	}
	all, err := q.batch(ctx, want, many && len(ids) > 1, "Looking for what they have", step)
	if err != nil {
		return nil, nil, err
	}
	var got []have
	for _, h := range all {
		if h.p.id[0] <= '9' {
			on.id[h.p.id[0]-'0'] = h.id
		} else {
			got = append(got, h)
		}
	}
	// Which places? And which of what's in the hotbar is in their hand?
	type cell struct {
		have
		slot, lo, hi int
	}
	var cells []cell
	var what []string
	for _, h := range got {
		for n := range h.p.n {
			cells = append(cells, cell{have: h, slot: n})
			what = append(what, fmt.Sprintf("hasitem={item=%s,location=%s,slot=%d}", h.id, h.p.loc, n))
		}
	}
	n := len(what)
	if on != nil {
		for _, h := range got {
			if h.p.id == "hotbar" {
				cells = append(cells, cell{have: h, slot: -1})
				what = append(what, fmt.Sprintf("hasitem={item=%s,location=%s}", h.id, wornAt[wearHand]))
			}
		}
	}
	step("Seeing which slots", len(what))
	if r, err = q.all(ctx, what); err != nil {
		return nil, nil, err
	}
	for i := n; i < len(r); i++ {
		if r[i] == 1 {
			on.id[wearHand] = cells[i].id
		}
	}
	keep := cells[:0]
	taken := map[string]bool{}
	for i, v := range r[:n] {
		c := cells[i]
		if k := fmt.Sprint(c.p.id, c.slot); v == 1 && !taken[k] {
			taken[k] = true
			c.lo, c.hi = 1, 65
			if single(c.id) {
				c.hi = 2
			}
			keep = append(keep, c)
		}
	}
	cells = keep
	// And how many? Asking for several amounts at once takes two goes, where halving would take seven.
	for round := range 2 {
		var at, mark []int
		what = nil
		for i, c := range cells {
			var l []int
			if round == 0 && c.hi == 65 {
				l = []int{2, 9, 17, 25, 33, 41, 49, 57, 64}
			} else if round == 1 {
				for m := c.lo + 1; m < c.hi; m++ {
					l = append(l, m)
				}
			}
			for _, m := range l {
				at, mark = append(at, i), append(mark, m)
				what = append(what, fmt.Sprintf("hasitem={item=%s,location=%s,slot=%d,quantity=%d..}", c.id, c.p.loc, c.slot, m))
			}
		}
		if len(what) == 0 {
			continue
		}
		step("Counting", len(what))
		if r, err = q.all(ctx, what); err != nil {
			return nil, nil, err
		}
		for j, i := range at {
			if r[j] == 1 {
				cells[i].lo = max(cells[i].lo, mark[j])
			} else {
				cells[i].hi = min(cells[i].hi, mark[j])
			}
		}
	}
	out := []gear{}
	held := 0
	for _, c := range cells {
		out = append(out, gear{ID: c.id, Name: title(c.id), N: c.lo, Where: c.p.id, Slot: c.slot})
		if on != nil && c.p.id == "hotbar" && c.id == on.id[wearHand] {
			on.slot = c.slot
			held++
		}
	}
	if held > 1 { // several stacks of it, so there's no telling which
		on.slot = -1
	}
	return out, on, nil
}
