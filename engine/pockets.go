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
	hush func(bool)  // remembers that the chat has to be put back
	lv   int         // the player's level, where that came with the rest
	shy  bool        // the console dropped the builder during a look, so go slowly and ask one thing at a time
	pace float64     // how many questions to have waiting for an answer
	held atomic.Bool // the game said it had too much to do
	long atomic.Int64
	loud bool // this console doesn't say why a command came to nothing, so ask in a way that works out when the answer's yes
}

// longest is the longest command a player can type. Anything longer isn't something the game sends, and the first version of
// this, with questions twice that length, had the Xbox drop the builder.
const (
	longest = 512
	usual   = 240 // what questions are kept to
)

// all asks several things, a few at a time to begin with and more as the answers keep up, just as building does. Each
// answer is 1 for yes, 0 for no, or -1 if the game didn't understand or answer.
func (q *asker) all(ctx context.Context, what []string) ([]int8, error) {
	out := make([]int8, len(what))
	var mu sync.Mutex
	var bad error
	free := sync.NewCond(&mu)
	flying := 0
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	defer context.AfterFunc(ctx, func() { mu.Lock(); free.Broadcast(); mu.Unlock() })()
	top := 48.
	if q.shy {
		top = 6
	}
	if q.pace == 0 {
		q.pace = min(8, top)
	}
	mu.Lock()
	for i, w := range what {
		for flying >= int(q.pace) && ctx.Err() == nil {
			free.Wait()
		}
		if ctx.Err() != nil {
			break
		}
		flying++
		go func() {
			v, err := q.one(ctx, w)
			mu.Lock()
			defer mu.Unlock()
			flying--
			if err != nil && bad == nil {
				bad = err
				stop()
			}
			if out[i] = v; q.held.Swap(false) {
				q.pace = max(2, q.pace*.7)
			} else {
				q.pace = min(top, q.pace+.5)
			}
			if q.note != nil {
				q.note()
			}
			free.Broadcast()
		}()
	}
	for flying > 0 {
		free.Wait()
	}
	mu.Unlock()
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
	if len(cmd) > longest {
		return -1, nil
	}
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
			q.held.Store(true)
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
	s.mu.Lock()
	if s.conf.ShyIn != version { // a newer MapDrop may have put it right
		s.conf.Shy, s.conf.ShyIn = 0, version
	}
	shy := s.conf.Shy
	s.mu.Unlock()
	if shy > 1 {
		return errors.New("Brickie was dropped twice while looking, so MapDrop has stopped trying in this version.\nTap Copy report in More and paste it into the chat.")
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
		q := &asker{bot: bot, name: name, hush: s.hush, lv: -1, shy: shy > 0}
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
		items, err := q.find(ctx, ids, ender, step)
		joinTrace.see(fmt.Sprintf("looked at what a player carries: %d stacks from %d questions about %d things in %.1f s, %v", len(items), asked, len(ids), time.Since(began).Seconds(), err))
		if err != nil && bot.Err() != nil && !bot.bye.Load() { // dropped part way
			l.folk.mu.Lock()
			why := fmt.Sprintf("Dropped while looking in a bag, MapDrop %s, %s: %q %d of %d, %d questions asked, longest %d characters, %.0f at a time, careful %v, after %.1f s. The reason given was: %v", version, time.Now().Format("2 Jan 15:04"),
				p.bag.stage, p.bag.done, p.bag.of, asked, q.long.Load(), q.pace, q.shy, time.Since(began).Seconds(), bot.Err())
			l.folk.mu.Unlock()
			joinTrace.see(why)
			s.mu.Lock()
			s.conf.Shy, s.conf.ShyWhy, s.shyNew = s.conf.Shy+1, why, true
			s.saveConf()
			s.mu.Unlock()
			err = errors.New("The console dropped Brickie while he was looking. Join again and try once more: he'll go more slowly.")
		}
		l.folk.mu.Lock()
		defer l.folk.mu.Unlock()
		p.bag.busy = false
		if err == nil {
			l.folk.look, l.folk.lookAt = fmt.Sprintf("%d stacks from %d questions, longest %d characters, in %.1f s, loud %v", len(items), asked, q.long.Load(), time.Since(began).Seconds(), q.loud), time.Now()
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

// noneOf asks for having none of a thing in a place.
func noneOf(id string, p pocket) string {
	return fmt.Sprintf("{item=%s,location=%s,quantity=0}", id, p.loc)
}

var errMum = errors.New("This console won't say what players are carrying.\nTap Copy report in More and paste it into the chat.")

// find does the looking.
func (q *asker) find(ctx context.Context, ids []string, ender bool, step func(string, int)) ([]gear, error) {
	places := pocketsAll[:2]
	if ender {
		places = pocketsAll
	}
	if v, err := q.one(ctx, "lm=0"); err != nil {
		return nil, err
	} else if v != 1 {
		done := q.aloud(ctx)
		defer done()
		if v, err = q.one(ctx, "lm=0"); err != nil {
			return nil, err
		}
		if v == 1 {
			joinTrace.see("asking quietly about what a player carries doesn't work here, so asking the other way")
			if n, ok := q.level(ctx); ok {
				q.lv = n
			}
		} else if v < 0 {
			return nil, errMum
		}
	}
	if v, err := q.one(ctx, "lm=0"); err != nil {
		return nil, err
	} else if v != 1 {
		return nil, errors.New("The game can't find that player just now. If they've died or are still loading in, try again in a moment.")
	}
	// Can this console be asked about several things at once? Having none of something and having some can't both be so.
	try := []string{"hasitem={item=dirt,location=slot.hotbar,quantity=0}", "hasitem={item=dirt,location=slot.hotbar,quantity=1..}", "hasitem={item=stone,location=slot.hotbar,quantity=1..}"}
	if !q.shy {
		try = append(try, "hasitem=[{item=dirt,location=slot.hotbar,quantity=0},{item=stone,location=slot.hotbar,quantity=0}]")
	}
	r, err := q.all(ctx, try)
	if err != nil {
		return nil, err
	}
	if r[1] < 0 {
		return nil, errMum
	}
	none := !q.shy && r[0] >= 0 && r[1] >= 0 && r[0] != r[1] && r[3] >= 0 && (r[3] == 1) == (r[1] == 0 && r[2] == 0)
	type have struct {
		p  pocket
		id string
	}
	var got []have
	if none && len(ids) > 1 {
		type group struct {
			p   pocket
			ids []string
		}
		var gs []group
		for _, p := range places {
			for i := 0; i < len(ids); {
				j, n := i, len(q.line("hasitem=[]"))
				for j < len(ids) && (j == i || n+len(noneOf(ids[j], p))+1 <= usual) {
					n += len(noneOf(ids[j], p)) + 1
					j++
				}
				gs = append(gs, group{p, ids[i:j]})
				i = j
			}
		}
		for len(gs) > 0 {
			step("Looking for what they have", len(gs))
			what := make([]string, len(gs))
			for i, g := range gs {
				var l []string
				for _, id := range g.ids {
					l = append(l, noneOf(id, g.p))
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
	} else {
		var all []have
		var what []string
		for _, p := range places {
			for _, id := range ids {
				all = append(all, have{p, id})
				what = append(what, fmt.Sprintf("hasitem={item=%s,location=%s}", id, p.loc))
			}
		}
		step("Looking for what they have", len(what))
		r, err := q.all(ctx, what)
		if err != nil {
			return nil, err
		}
		for i, v := range r {
			if v == 1 {
				got = append(got, all[i])
			}
		}
	}
	// Which places?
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
	step("Seeing which slots", len(what))
	if r, err = q.all(ctx, what); err != nil {
		return nil, err
	}
	n := 0
	taken := map[string]bool{}
	for i, v := range r {
		c := cells[i]
		if k := fmt.Sprint(c.p.id, c.slot); v == 1 && !taken[k] {
			taken[k] = true
			c.lo, c.hi = 1, 65
			if single(c.id) {
				c.hi = 2
			}
			cells[n] = c
			n++
		}
	}
	cells = cells[:n]
	// And how many? A full stack is the likeliest, and then one, so those are tried first.
	for round := 0; ; round++ {
		var at []int
		var mid []int
		what = what[:0]
		for i, c := range cells {
			if c.hi-c.lo < 2 {
				continue
			}
			m := (c.lo + c.hi) / 2
			switch {
			case round == 0:
				m = 64
			case round == 1 && c.lo == 1:
				m = 2
			case round == 2 && c.lo == 2 && c.hi == 64:
				m = 17
			}
			at, mid = append(at, i), append(mid, m)
			what = append(what, fmt.Sprintf("hasitem={item=%s,location=%s,slot=%d,quantity=%d..}", c.id, c.p.loc, c.slot, m))
		}
		if len(what) == 0 {
			break
		}
		step("Counting", len(what))
		if r, err = q.all(ctx, what); err != nil {
			return nil, err
		}
		for j, i := range at {
			if r[j] == 1 {
				cells[i].lo = mid[j]
			} else {
				cells[i].hi = mid[j]
			}
		}
	}
	out := []gear{}
	for _, c := range cells {
		out = append(out, gear{ID: c.id, Name: title(c.id), N: c.lo, Where: c.p.id, Slot: c.slot})
	}
	return out, nil
}
