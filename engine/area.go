package main

import (
	"compress/gzip"
	"context"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Working on a piece of the player's own world: keeping a copy of it, putting that back, copying it into the library, and
// clearing, levelling, filling or swapping blocks. Every change reads what's there first, keeps it, and then writes only
// the blocks that differ, so anything done here can be undone.

// Shot is a kept copy of a piece of the world. With Why it was kept by MapDrop, just before it changed something.
type Shot struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	World string `json:"world"` // the plan it belongs to
	Host  string `json:"host"`  // the world on the console
	Box   Box    `json:"box"`
	At    int64  `json:"at"`
	N     int    `json:"n"` // blocks in it
	Why   string `json:"why,omitempty"`
	Set   string `json:"set,omitempty"`  // the change it was kept for, where that took several
	Plan  bool   `json:"plan,omitempty"` // that change was a build, so the plan goes back too

	Carts [][3]int32 `json:"carts,omitempty"` // minecarts it left standing on the rails
}

const (
	areaMax   = 256     // the longest side of an area
	areaCells = 4000000 // the most blocks one change may touch
	undoMax   = 12
)

func (s *studio) shotFile(id string) string { return filepath.Join(s.dir, "shot-"+id+".gz") }

func (s *studio) saveShots() { _ = writeJSON(filepath.Join(s.dir, "shots.json"), s.shots) }

func (s *studio) loadShots() {
	if b, err := os.ReadFile(filepath.Join(s.dir, "shots.json")); err == nil {
		_ = json.Unmarshal(b, &s.shots)
	}
}

func (s *studio) shot(id string) *Shot {
	for _, x := range s.shots {
		if x.ID == id {
			return x
		}
	}
	return nil
}

func (s *studio) dropShot(id string) {
	s.shots = slices.DeleteFunc(s.shots, func(x *Shot) bool {
		if x.ID == id {
			_ = os.Remove(s.shotFile(id))
		}
		return x.ID == id
	})
	s.saveShots()
}

// keepShot stores a copy. Of those MapDrop keeps for itself, only the newest few stay.
func (s *studio) keepShot(x *Shot, v *Volume, ex []Extra) error {
	x.ID, x.At = newID(), time.Now().Unix()
	f, err := os.Create(s.shotFile(x.ID) + ".tmp")
	if err != nil {
		return err
	}
	z, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
	err = gob.NewEncoder(z).Encode(packedLayer{V: pack(v), Extras: ex, Box: x.Box})
	if e := z.Close(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(s.shotFile(x.ID)+".tmp", s.shotFile(x.ID))
	}
	if err != nil {
		_ = os.Remove(s.shotFile(x.ID) + ".tmp")
		return errors.New("Your phone couldn't store a copy of what's there now, so nothing has been changed.\nFree up some space on it, then try again.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.save()                     // a plan that has never been changed isn't stored yet, and the copy belongs to it
	if x.Why != "" && !s.steps { // a new change, so what was undone can't be done again
		for _, o := range slices.Clone(s.shots) {
			if o.World == x.World && o.redo() {
				if o.Set != "" {
					s.dropSet(o.Set)
				} else {
					s.dropShot(o.ID)
				}
			}
		}
	}
	s.shots = append([]*Shot{x}, s.shots...)
	sets := map[string]bool{}
	for _, o := range slices.Clone(s.shots) {
		if o.Why != "" && o.World == x.World {
			if sets[o.key()] = true; len(sets) > undoMax {
				delete(sets, o.key())
				if o.Set != "" {
					s.dropSet(o.Set)
				} else {
					s.dropShot(o.ID)
				}
			}
		}
	}
	s.saveShots()
	return nil
}

func (s *studio) openShot(id string) (*Volume, []Extra, error) {
	f, err := os.Open(s.shotFile(id))
	if err == nil {
		defer f.Close()
		var p packedLayer
		var z *gzip.Reader
		if z, err = gzip.NewReader(f); err == nil {
			if err = gob.NewDecoder(z).Decode(&p); err == nil {
				return p.V.open(), p.Extras, nil
			}
		}
	}
	return nil, nil, errors.New("That copy is missing from your phone.")
}

// did is how the last piece of work on an area went.
type did struct {
	Text  string `json:"text"`
	Undo  string `json:"undo,omitempty"`  // the copy that takes it back
	Entry string `json:"entry,omitempty"` // what it added to the library
}

// job runs one piece of work on an area in the background, in the same way as a build.
func (s *studio) job(name string, f func(ctx context.Context, bot *Bot, w *World) (did, error)) error {
	return s.jobIn(name, false, f)
}

// jobIn is job. paused means it may be done with a build paused partway.
func (s *studio) jobIn(name string, paused bool, f func(ctx context.Context, bot *Bot, w *World) (did, error)) error {
	a := s.a
	s.mu.Lock()
	if s.world().Queue != nil && !paused {
		s.mu.Unlock()
		return errors.New("A build is paused partway. Finish it first, on the Builds tab.")
	}
	s.mu.Unlock()
	a.mu.Lock()
	switch {
	case a.running || a.busy != "":
		a.mu.Unlock()
		return errors.New("Brickie is busy. Wait for him to finish first.")
	case a.bot == nil || a.bot.Err() != nil:
		a.mu.Unlock()
		return errors.New("Join your world first.")
	}
	bot := a.bot
	ctx, stop := context.WithCancel(context.Background())
	a.running, a.err, a.stop = true, "", stop
	a.mu.Unlock()
	s.mu.Lock()
	w := s.world()
	s.busy.Store(true)
	s.on, s.jobName, s.did, s.prog = true, name, nil, Progress{Phase: name}
	s.mu.Unlock()
	go func() {
		bot.live.hold(true)
		defer bot.live.hold(false)
		var d did
		err := func() (err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("Something went wrong in MapDrop.\nPress Copy report and paste it into the chat. The fault was: %v.", r)
				}
			}()
			r, err := bot.Do(ctx, "/tp @s ~ ~ ~", 10*time.Second)
			switch {
			case errors.Is(err, errNoReply):
				return errors.New("The world isn't answering commands. Check that cheats are on, then try again.")
			case err != nil:
				return err
			case judge(r) == vStop:
				return stopReason(r, bot.Name())
			}
			d, err = f(ctx, bot, w)
			return err
		}()
		stop()
		bot.live.forget()
		s.mu.Lock()
		s.on, s.jobName, s.prog = false, "", Progress{}
		if errors.Is(err, context.Canceled) {
			d.Text = "Stopped partway."
			if d.Undo != "" {
				d.Text += " Undo puts back what changed, or do it again to finish."
			}
		}
		if err == nil || d.Undo != "" {
			s.did = &d
		}
		s.busy.Store(false)
		s.mu.Unlock()
		a.mu.Lock()
		a.running = false
		if err != nil && !errors.Is(err, context.Canceled) {
			a.err = strings.ReplaceAll(friendly(err), "then press Build again", "then try again")
		}
		a.mu.Unlock()
	}()
	return nil
}

func (s *studio) readArea(ctx context.Context, bot *Bot, b Box) (*Volume, []Extra, error) {
	err := bot.live.gather(ctx, bot, b, func(done, of int) {
		if s.phase("Reading what's there"); of > 100 {
			s.phase("Reading what's there, %d%%", done*100/of)
		}
	})
	if errors.Is(err, errNoLand) {
		return nil, nil, errors.New("MapDrop couldn't read that part of your world, so nothing has been changed.\nBring Brickie there, wait a few seconds, then try again.")
	}
	if err != nil {
		return nil, nil, err
	}
	v, ex := bot.live.volume(b)
	return v, slices.DeleteFunc(ex, func(e Extra) bool { return e.Kind != "sign" && e.Kind != "bed" && e.Kind != "pot" }), nil
}

func wetAt(v *Volume, x, y, z int32) bool {
	t := v.Sections[[3]int32{x >> 4, y >> 4, z >> 4}]
	if t == nil || len(t.Water) == 0 {
		return false
	}
	_, wet := t.Water[uint16((y&15)<<8|(z&15)<<4|(x&15))]
	return wet
}

// put sets one block, or digName for none, and whether there's water in it.
func (v *Volume) put(x, y, z int32, id uint16, wet bool) {
	v.Set(x, y, z, id)
	if wet {
		v.logWater(x, y, z)
	} else if t := v.Sections[[3]int32{x >> 4, y >> 4, z >> 4}]; len(t.Water) > 0 {
		delete(t.Water, uint16((y&15)<<8|(z&15)<<4|(x&15)))
	}
}

func digIn(v *Volume) uint16 { return v.intern(State{Name: digName, Pass: passSkip}) }

// hangs says whether a block falls off, or falls down, when what it's on changes.
func hangs(st State) bool {
	return st.Pass == passAttached || st.Name == "minecraft:reeds" || falls(st.Name)
}

// change reads a box, asks what should be different, keeps what's there now, and writes the difference. make returns only
// the blocks to set, with digName for those to empty. steady puts back anything hanging on a block that was swapped.
func (s *studio) change(ctx context.Context, bot *Bot, w *World, why string, b Box, steady bool, make func(have *Volume, ex []Extra) (*Volume, []Extra, error)) (d did, n int, err error) {
	return s.changeIn(ctx, bot, w, why, "", b, steady, make)
}

// changeIn is change as one part of a bigger one, if set isn't empty.
func (s *studio) changeIn(ctx context.Context, bot *Bot, w *World, why, set string, b Box, steady bool, make func(have *Volume, ex []Extra) (*Volume, []Extra, error)) (d did, n int, err error) {
	have, ex, err := s.readArea(ctx, bot, b)
	if err != nil {
		return d, 0, err
	}
	return s.apply(ctx, bot, w, why, set, b, steady, have, ex, make)
}

// apply is the rest of a change, once what's there has been read.
func (s *studio) apply(ctx context.Context, bot *Bot, w *World, why, set string, b Box, steady bool, have *Volume, ex []Extra, make func(have *Volume, ex []Extra) (*Volume, []Extra, error)) (d did, n int, err error) {
	s.phase("Working out what to change")
	to, sx, err := make(have, ex)
	if err != nil {
		return d, 0, err
	}
	// Leave out whatever is that way already.
	todo, undo := newVolume(), newVolume()
	digT, digU := digIn(todo), digIn(undo)
	was := func(x, y, z int32) { // remember a block as it is
		if undo.At(x, y, z) != 0 {
			return
		}
		st := have.States[have.At(x, y, z)]
		if st.Name == "minecraft:air" || st.Pass == passSkip {
			undo.put(x, y, z, digU, false)
		} else {
			undo.put(x, y, z, undo.intern(st), wetAt(have, x, y, z))
		}
	}
	var low, high int32 = 320, -65
	eachBlock(to, func(x, y, z int32, id uint16, wet bool) {
		st, old := to.States[id], have.States[have.At(x, y, z)]
		if y < -64 || y > 319 || old.Name == "minecraft:unknown" { // a block newer than this app, which couldn't be put back
			return
		}
		if st.Name == digName || st.Name == "minecraft:air" {
			if old.Name == "minecraft:air" {
				return
			}
			todo.put(x, y, z, digT, false)
		} else {
			if old.Name == st.Name && old.Props == st.Props && wetAt(have, x, y, z) == wet {
				return
			}
			todo.put(x, y, z, todo.intern(st), wet)
		}
		n++
		low, high = min(low, y), max(high, y)
		was(x, y, z)
	})
	if n == 0 {
		d.Text = "Nothing there needed changing."
		return d, 0, nil
	}
	if n > areaCells && set == "" {
		return d, 0, fmt.Errorf("That would change %d million blocks, which is too much for one go. Pick a smaller area, or fewer layers.", n/1000000)
	}
	// What hangs on, or rests on, something that's about to change.
	var touch [][3]int32
	eachBlock(todo, func(x, y, z int32, _ uint16, _ bool) {
		for _, q := range [][3]int32{{x + 1, y, z}, {x - 1, y, z}, {x, y, z + 1}, {x, y, z - 1}, {x, y - 1, z}} {
			if id := have.At(q[0], q[1], q[2]); id != 0 && have.States[id].Pass == passAttached && b.has(q[0], q[2]) {
				touch = append(touch, q)
			}
		}
		for up := y + 1; up < 320 && hangs(have.States[have.At(x, up, z)]); up++ {
			touch = append(touch, [3]int32{x, up, z})
		}
	})
	for _, q := range touch {
		was(q[0], q[1], q[2])
		if steady && todo.At(q[0], q[1], q[2]) == 0 {
			todo.put(q[0], q[1], q[2], todo.intern(have.States[have.At(q[0], q[1], q[2])]), wetAt(have, q[0], q[1], q[2]))
			low, high = min(low, q[1]), max(high, q[1])
		}
	}
	var kept []Extra
	for _, e := range ex {
		if undo.At(e.X, e.Y, e.Z) != 0 {
			kept = append(kept, e)
		}
	}
	host := ""
	s.a.mu.Lock()
	if s.a.host != nil {
		host = s.a.host.World
	}
	s.a.mu.Unlock()
	x := &Shot{Name: why, World: w.ID, Host: host, Box: bounds(undo), N: n, Why: why, Set: set, Plan: set != ""}
	if err := s.keepShot(x, undo, kept); err != nil {
		return d, 0, err
	}
	d.Undo = x.ID
	var jobs []handJob
	if steady {
		sx = append(sx, slices.DeleteFunc(slices.Clone(ex), func(e Extra) bool { return to.At(e.X, e.Y, e.Z) != 0 })...)
	}
	for _, e := range fits(sx, func(x, y, z int32) State { return todo.States[todo.At(x, y, z)] }) {
		jobs = append(jobs, handJob{e, todo.States[todo.At(e.X, e.Y, e.Z)]})
	}
	left, err := s.lay(ctx, bot, todo, low, high, jobs, func(x, y, z int32) State {
		if id := todo.At(x, y, z); id != 0 && id != digT {
			return todo.States[id]
		}
		return have.States[have.At(x, y, z)]
	})
	bot.live.repaint(todo)
	if err == nil && left > 0 {
		d.Text = fmt.Sprintf("The game refused %d of the blocks. ", left)
	}
	return d, n, err
}

// lay writes a set of blocks, then any signs, beds and pots among them.
func (s *studio) lay(ctx context.Context, bot *Bot, v *Volume, low, high int32, jobs []handJob, under func(x, y, z int32) State) (left int, err error) {
	p, err := cellPlan(v, low, high)
	if err != nil {
		return 0, err
	}
	pause := s.pace()
	r := &runner{bot: bot, plan: p}
	r.note = func(pr Progress) {
		s.mu.Lock()
		s.prog = pr
		s.mu.Unlock()
		if pause > 0 {
			time.Sleep(pause)
		}
	}
	if err = r.run(ctx); err != nil {
		return 0, err
	}
	s.mu.Lock()
	n, samples := s.prog.Failed, slices.Clone(s.prog.Samples)
	s.mu.Unlock()
	if n > 0 {
		s.phase("Going back to %d steps the game refused", n)
		if left, _, err = secondLook(ctx, bot, n, samples, p, [3]int32{}); err != nil {
			return left, err
		}
	}
	if len(jobs) == 0 {
		return left, nil
	}
	names := map[string]bool{}
	for _, i := range bot.conn.GameData().Items {
		names[i.Name] = true
	}
	_, err = finishing(ctx, bot, names, jobs, under, func() *hands { return useHands(bot) }, s.phase)
	return left, err
}

// cellPlan turns exactly the blocks in a volume into steps, and no others. digName ones are emptied first, from the top.
func cellPlan(v *Volume, low, high int32) (*Plan, error) {
	only := newVolume()
	only.States, only.index = slices.Clone(v.States), nil
	only.index = map[string]uint16{}
	for i, st := range only.States {
		only.index[st.Name+st.Props] = uint16(i)
	}
	type reg = [2]int32
	fd := func(a int32) int32 { return int32(math.Floor(float64(a) / regionSize)) }
	holes := map[reg][][3]int32{}
	n := 0
	b := bounds(v)
	eachBlock(v, func(x, y, z int32, id uint16, wet bool) {
		if st := v.States[id]; st.Name == digName {
			k := reg{fd(x), fd(z)}
			holes[k] = append(holes[k], [3]int32{x, y, z})
			return
		} else if st.Pass == passSkip {
			return
		}
		n++
		only.put(x, y, z, id, wet)
	})
	p := &Plan{Lo: [3]int32{b.X1, low, b.Z1}, Hi: [3]int32{b.X2, high, b.Z2}, States: only.States}
	if n > 0 {
		var err error
		if p, err = makePlan(only, Options{}, func(string) {}); err != nil {
			return nil, err
		}
		p.Hi[1] = max(p.Hi[1], high)
	}
	clears := map[reg][]Op{}
	var order []reg
	for k := range holes {
		order = append(order, k)
	}
	slices.SortFunc(order, func(a, b reg) int {
		if a[0] != b[0] {
			return int(a[0] - b[0])
		}
		return int(a[1] - b[1])
	})
	h := high - low + 1
	for _, k := range order {
		work := make([]uint16, regionSize*regionSize*h)
		for _, q := range holes[k] {
			work[(q[1]-low)*regionSize*regionSize+(q[2]-k[1]*regionSize)*regionSize+q[0]-k[0]*regionSize] = 1
		}
		ops := mesh(work, h, k, low, nil)
		for i := range ops {
			ops[i].State = 0
		}
		slices.Reverse(ops)
		clears[k] = ops
	}
	p.addClears(clears, order)
	return p, nil
}

// ---- the tools

// areaAsk is what the map screen sends.
type areaAsk struct {
	Do             string
	X1, Z1, X2, Z2 int32
	Y, Y1, Y2      int32
	Block, From    string
	How, Name, ID  string
	Fill, Plants   bool
	Bare           bool // a copy without the land and trees round it
}

func (q areaAsk) box() (Box, error) {
	b := Box{min(q.X1, q.X2), min(q.Z1, q.Z2), max(q.X1, q.X2), max(q.Z1, q.Z2), 0}
	if b.X2-b.X1 >= areaMax || b.Z2-b.Z1 >= areaMax {
		return b, fmt.Errorf("That's too big. An area can be up to %d by %d blocks.", areaMax, areaMax)
	}
	return b, nil
}

func (b Box) size() string { return fmt.Sprintf("%d by %d", b.X2-b.X1+1, b.Z2-b.Z1+1) }

func (b Box) grow(n int32) Box { return Box{b.X1 - n, b.Z1 - n, b.X2 + n, b.Z2 + n, b.Top} }

func ownLand() (*Volume, error) { return nil, nil }

// usual is the height most of the ground is at, and what's mostly on top of it.
func (p *plot) usual(b Box) (y int32, top string) {
	hs, tops := map[int32]int{}, map[string]int{}
	for c := int32(0); c < p.A; c++ {
		if !b.has(p.room.X1+c%p.W, p.room.Z1+c/p.W) || p.g[c] == noGround {
			continue
		}
		hs[max(p.g[c], p.wl[c])]++
		if n := p.names[p.cell[(p.g[c]-p.low)*p.A+c]]; topSoil[n] != "" && n != "dirt" {
			tops[n]++
		}
	}
	n := 0
	for h, k := range hs {
		if k > n || k == n && h < y {
			y, n = h, k
		}
	}
	n, top = 0, "grass_block"
	for t, k := range tops {
		if k > n || k == n && t < top {
			top, n = t, k
		}
	}
	return
}

// chosen is the plainest state of a block: upright, whole and, for leaves, there to stay.
func chosen(name string) (State, bool) {
	name = "minecraft:" + strings.TrimPrefix(name, "minecraft:")
	plainest()
	st, ok := plainStates[name]
	return st, ok
}

var plainStates map[string]State

var plainest = sync.OnceFunc(func() {
	plainStates = map[string]State{}
	best := map[string]int{}
	for i, st := range theBook().list {
		score := -i
		for k, v := range propsOf(st.Props) {
			if k == "persistent_bit" && v == "true" || k == "pillar_axis" && v == "y" {
				score += 1 << 24
			}
			if v == "false" && k != "persistent_bit" || v == "0" {
				score += 1 << 20
			}
		}
		if old, ok := best[st.Name]; !ok || score > old {
			best[st.Name], plainStates[st.Name] = score, st
		}
	}
})

var (
	noFill = regexp.MustCompile(`_door$|^bed$|_bed$|skull|_head$|piston_arm|moving_block|structure_|jigsaw|command_block|^(barrier|allow|deny|border_block|invisible_bedrock|unknown|reserved6|info_update2?|air|light_block.*|portal|end_portal|end_gateway|fire|soul_fire|bubble_column|mob_spawner|trial_spawner|vault|frame|glow_frame|camera|chalkboard|client_request_placeholder_block|chemistry_table|compound_creator|material_reducer|lab_table|element_constructor|hard_.*|underwater_.*|colored_torch.*)$|^element_|flowing_|_sign$|banner|shulker_box|^lit_|unpowered_|^powered_(repeater|comparator)|double_plant|_double_slab$|double_.*slab|candle_cake|_candle_cake|sticky_piston_arm|^chain_|pitcher_crop|_stem$|_crop$|cocoa|sweet_berry_bush|cave_vines|tripwire|redstone_wire|lever|button|torch|rail$|ladder|vine|carpet|_pressure_plate|coral_(fan|wall).*|web$|trapdoor|^end_rod$`)
	isStem = regexp.MustCompile(`^(crimson|warped|stripped_crimson|stripped_warped)_stem$|^mushroom_stem$`)
)

// blockList is what an area can be filled with, each with a colour.
var blockList = sync.OnceValue(func() [][3]string {
	seen := map[string]bool{}
	var out [][3]string
	for _, st := range theBook().list {
		n := bare(st)
		if seen[n] || noFill.MatchString(n) && !isStem.MatchString(n) || st.Pass == passSkip && n != "water" && n != "lava" || st.Pass == passAttached {
			continue
		}
		c, ok := lookTable()[n]
		if !ok {
			continue
		}
		seen[n] = true
		out = append(out, [3]string{n, friendlyName(n), fmt.Sprintf("#%06x", c[0])})
	}
	sort.SliceStable(out, func(i, j int) bool { return natural(out[i][1]) < natural(out[j][1]) })
	return out
})

func (s *studio) clearDown(have *Volume, b Box, y int32) *Volume {
	set := newVolume()
	dig := digIn(set)
	eachBlock(have, func(x, h, z int32, _ uint16, _ bool) {
		if h > y && b.has(x, z) {
			set.Set(x, h, z, dig)
		}
	})
	return set
}

func flatten(have *Volume, b Box, y int32, fill bool) (*Volume, error) {
	set := newVolume()
	dig := digIn(set)
	p, err := lookOver(have, b, ownLand)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, errors.New("There's no ground there to level.")
	}
	_, soil := p.usual(b)
	st, _ := chosen(soil)
	un, _ := chosen(topSoil[soil])
	skin, below := set.intern(st), set.intern(un)
	for c := int32(0); c < p.A; c++ {
		x, z := b.X1+c%p.W, b.Z1+c/p.W
		for h := max(y+1, p.low); h <= p.top; h++ {
			if p.cell[(h-p.low)*p.A+c] != 0 {
				set.Set(x, h, z, dig)
			}
		}
		solid := func(h int32) bool { // a sign or a torch doesn't hold the ground up
			k := p.kind(c, h)
			return k == kLand || k == kMade && have.States[p.cell[(h-p.low)*p.A+c]].Pass == passSolid
		}
		if p.kind(c, y) == kLand {
			if p.g[c] > y && topSoil[p.names[p.cell[(y-p.low)*p.A+c]]] == "" { // bare rock where a hill was
				set.Set(x, y, z, skin)
				for h := y - 1; h >= max(y-2, p.low); h-- {
					if p.kind(c, h) == kLand && p.names[p.cell[(h-p.low)*p.A+c]] != "bedrock" {
						set.Set(x, h, z, below)
					}
				}
			} else if p.g[c] > y && p.names[p.cell[(y-p.low)*p.A+c]] == "dirt" {
				set.Set(x, y, z, skin)
			}
			continue
		} else if !fill || solid(y) {
			continue
		}
		set.Set(x, y, z, skin)
		for h := y - 1; h >= max(-63, y-120); h-- {
			if solid(h) {
				if p.kind(c, h) == kLand && livingTop[p.names[p.cell[(h-p.low)*p.A+c]]] {
					set.Set(x, h, z, below)
				}
				break
			}
			set.Set(x, h, z, below)
		}
	}
	return set, nil
}

func fellAll(have *Volume, b Box, plants bool) (*Volume, int, error) {
	set, l, err := fell(have, b, plants, b.has)
	return set, len(l), err
}

// fell takes out the trees, whole, that stand where hit says, and gives where each of them stood.
func fell(have *Volume, b Box, plants bool, hit func(x, z int32) bool) (*Volume, [][2]int32, error) {
	set := newVolume()
	dig := digIn(set)
	p, err := lookOver(have, b.grow(10), ownLand)
	if err != nil || p == nil {
		return set, nil, err
	}
	in := func(c int32) bool { return hit(p.room.X1+c%p.W, p.room.Z1+c/p.W) }
	gone := make([]bool, len(p.seeds))
	var n [][2]int32
	for i := 1; i < len(p.seeds); i++ {
		if sd := p.seeds[i]; p.tree(int16(i)) && sd.leaves > 0 && slices.ContainsFunc(sd.cols, in) {
			gone[i] = true
			if sd.logs > 0 {
				n = append(n, [2]int32{p.room.X1 + sd.cols[0]%p.W, p.room.Z1 + sd.cols[0]/p.W})
			}
		}
	}
	rid := func(a int32) {
		c, y := a%p.A, a/p.A+p.low
		x, z := p.room.X1+c%p.W, p.room.Z1+c/p.W
		set.Set(x, y, z, dig)
		for up := y + 1; p.kind(c, up) == kPlant; up++ {
			set.Set(x, up, z, dig)
		}
	}
	for a, o := range p.owner {
		c := int32(a) % p.A
		if o != 0 && gone[o] || o == 0 && p.kinds[p.cell[a]] == kLeaf && in(c) {
			rid(int32(a))
		} else if plants && p.kinds[p.cell[a]] == kPlant && in(c) && p.names[p.cell[a]] != "snow_layer" {
			set.Set(p.room.X1+c%p.W, int32(a)/p.A+p.low, p.room.Z1+c/p.W, dig)
		}
	}
	return set, n, nil
}

func fillBox(have *Volume, b Box, y1, y2 int32, block, how string) (*Volume, error) {
	set := newVolume()
	st, ok := chosen(block)
	if !ok && block != "air" {
		return nil, fmt.Errorf("There's no block called %s.", block)
	}
	dig := digIn(set)
	id := dig
	if block != "air" {
		id = set.intern(st)
	}
	if int64(b.X2-b.X1+1)*int64(b.Z2-b.Z1+1)*int64(y2-y1+1) > areaCells {
		return nil, errors.New("That's too many blocks for one go. Pick a smaller area, or fewer layers.")
	}
	for y := max(-64, y1); y <= min(319, y2); y++ {
		for z := b.Z1; z <= b.Z2; z++ {
			for x := b.X1; x <= b.X2; x++ {
				edge := x == b.X1 || x == b.X2 || z == b.Z1 || z == b.Z2
				switch how {
				case "gaps":
					if k := kindOf(have.States[have.At(x, y, z)]); k != kAir && k != kWater && k != kPlant {
						continue
					}
				case "walls":
					if !edge {
						continue
					}
				case "hollow":
					if !edge && y != y1 && y != y2 {
						set.Set(x, y, z, dig)
						continue
					}
				}
				set.Set(x, y, z, id)
			}
		}
	}
	return set, nil
}

func swap(have *Volume, b Box, y1, y2 int32, from, to string) (*Volume, error) {
	set := newVolume()
	from = "minecraft:" + strings.TrimPrefix(from, "minecraft:")
	st, ok := chosen(to)
	if !ok && to != "air" {
		return nil, fmt.Errorf("There's no block called %s.", to)
	}
	ids := make([]uint16, len(have.States))
	for i, h := range have.States {
		if h.Name != from {
			continue
		}
		if to == "air" {
			ids[i] = digIn(set)
			continue
		}
		s := st
		if _, ok := theBook().place[st.Name+h.Props]; ok && h.Props != "" { // stairs stay facing the same way
			s = theBook().list[theBook().place[st.Name+h.Props]]
		}
		ids[i] = set.intern(s)
	}
	eachBlock(have, func(x, y, z int32, id uint16, wet bool) {
		if ids[id] != 0 && y >= y1 && y <= y2 && b.has(x, z) {
			set.put(x, y, z, ids[id], wet && to != "air")
		}
	})
	return set, nil
}

// lift takes a copy of an area as something to build. without leaves out the land and trees round what's been built.
func lift(have *Volume, ex []Extra, b Box, name string, without bool) (*Model, error) {
	p, err := lookOver(have, b, ownLand)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, errors.New("There's nothing there to copy.")
	}
	ground, _ := p.usual(b)
	keep := func(a int32) bool { return true }
	low := ground - 2
	if without {
		low = 319
	}
	made := func(a int32) bool {
		c, y := a%p.A, a/p.A+p.low
		o := p.owner[a]
		k := p.kind(c, y)
		return k == kMade || k == kLog && (o == 0 || !p.tree(o))
	}
	n := 0
	for a := range p.cell {
		if p.cell[a] != 0 && made(int32(a)) {
			n++
			low = min(low, int32(a)/p.A+p.low)
		}
	}
	low = max(low, ground-60, p.low)
	if n > 0 { // the ground right beside what's built says best where it sat
		by := map[int32]int{}
		for c := int32(0); c < p.A; c++ {
			if p.made[c] || p.g[c] == noGround {
				continue
			}
			for dz := int32(-2); dz <= 2; dz++ {
				for dx := int32(-2); dx <= 2; dx++ {
					if x, z := c%p.W+dx, c/p.W+dz; x >= 0 && z >= 0 && x < p.W && z < p.D && p.made[z*p.W+x] {
						by[p.g[c]]++
					}
				}
			}
		}
		k := 0
		for h, m := range by {
			if m > k || m == k && h < ground {
				ground, k = h, m
			}
		}
	}
	if without {
		if n == 0 {
			return nil, errors.New("There's nothing built there. To copy the land itself, turn off Leave out the land and trees.")
		}
		// What's built, and any land-like blocks above the ground that touch it, such as stone walls.
		in := make([]bool, len(p.cell))
		var q []int32
		for a := range p.cell {
			if p.cell[a] != 0 && made(int32(a)) {
				in[a] = true
				q = append(q, int32(a))
			}
		}
		for i := 0; i < len(q); i++ {
			c, y := q[i]%p.A, q[i]/p.A
			x, z := c%p.W, c/p.W
			for _, d := range [][3]int32{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
				nx, ny, nz := x+d[0], y+d[1], z+d[2]
				if nx < 0 || ny < 0 || nz < 0 || nx >= p.W || ny >= p.H || nz >= p.D {
					continue
				}
				o := ny*p.A + nz*p.W + nx
				if in[o] || p.cell[o] == 0 {
					continue
				}
				// A column with grass or the like on top is a hillside, not a wall.
				h, k, t := ny+p.low, p.kinds[p.cell[o]], nz*p.W+nx
				wall := k == kLand && h >= low && (h > p.g[t] || topSoil[p.names[p.cell[(p.g[t]-p.low)*p.A+t]]] == "")
				if wall || k == kWater && h > ground || k == kLog && (p.owner[o] == 0 || !p.tree(p.owner[o])) || h > ground && k == kPlant && ny > 0 && in[(ny-1)*p.A+nz*p.W+nx] {
					in[o] = true
					q = append(q, o)
				}
			}
		}
		keep = func(a int32) bool { return in[a] }
	}
	v := newVolume()
	v.Name, v.Format = name, "World"
	var lo, hi [3]int32
	first := true
	eachBlock(have, func(x, y, z int32, id uint16, wet bool) {
		st := have.States[id]
		if !b.has(x, z) || y < low || st.Pass == passSkip || st.Name == "minecraft:unknown" || st.Name == "minecraft:bedrock" || !keep((y-p.low)*p.A+(z-b.Z1)*p.W+x-b.X1) {
			return
		}
		v.put(x, y, z, v.intern(st), wet)
		if first {
			lo, hi, first = [3]int32{x, y, z}, [3]int32{x, y, z}, false
		}
		for i, q := range [3]int32{x, y, z} {
			lo[i], hi[i] = min(lo[i], q), max(hi[i], q)
		}
	})
	if first {
		return nil, errors.New("There's nothing there to copy.")
	}
	if !without { // the whole rectangle, whatever is at its edges
		lo[0], lo[2], hi[0], hi[2] = b.X1, b.Z1, b.X2, b.Z2
	}
	lo[1] = min(lo[1], ground)
	m := &Model{Name: name, V: v.moved(lo, hi, 0), W: hi[0] - lo[0] + 1, H: hi[1] - lo[1] + 1, D: hi[2] - lo[2] + 1, Ground: ground - lo[1]}
	for _, e := range ex {
		if v.At(e.X, e.Y, e.Z) != 0 {
			e.X, e.Y, e.Z = e.X-lo[0], e.Y-lo[1], e.Z-lo[2]
			m.Extras = append(m.Extras, e)
		}
	}
	return m, nil
}

// restoring works out how to get back to a kept copy.
func restoring(old *Volume, ox []Extra, b Box, sparse bool) func(have *Volume, ex []Extra) (*Volume, []Extra, error) {
	return func(have *Volume, _ []Extra) (*Volume, []Extra, error) {
		if sparse { // it lists every block that matters, empty ones included
			return old, ox, nil
		}
		set := newVolume()
		dig := digIn(set)
		eachBlock(old, func(x, y, z int32, id uint16, wet bool) {
			st := old.States[id]
			if st.Pass == passSkip { // running water, fire and the like come back by themselves, or not at all
				if h := have.States[have.At(x, y, z)]; h.Name != "minecraft:air" && h.Pass != passSkip && h.Pass != passLiquid {
					set.Set(x, y, z, dig)
				}
				return
			}
			set.put(x, y, z, set.intern(st), wet)
		})
		eachBlock(have, func(x, y, z int32, id uint16, _ bool) {
			if b.has(x, z) && old.At(x, y, z) == 0 && have.States[id].Pass != passSkip {
				set.Set(x, y, z, dig)
			}
		})
		return set, ox, nil
	}
}

func blocks(n int) string {
	if n == 1 {
		return "1 block"
	}
	t := fmt.Sprint(n)
	for i := len(t) - 3; i > 0; i -= 3 {
		t = t[:i] + "," + t[i:]
	}
	return t + " blocks"
}

func (s *studio) area(q areaAsk) error {
	b, err := q.box()
	if err != nil {
		return err
	}
	name := strings.TrimSpace(q.Name)
	tool := func(what, why string, read Box, steady bool, done func(n int) string, make func(have *Volume, ex []Extra) (*Volume, []Extra, error)) error {
		return s.job(what, func(ctx context.Context, bot *Bot, w *World) (did, error) {
			d, n, err := s.change(ctx, bot, w, why, read, steady, make)
			if err == nil && n > 0 {
				d.Text += done(n)
			}
			return d, err
		})
	}
	only := func(v *Volume, err error) (*Volume, []Extra, error) { return v, nil, err }
	switch q.Do {
	case "save":
		if name == "" {
			name = "Saved " + b.size()
		}
		return s.job("Saving that area", func(ctx context.Context, bot *Bot, w *World) (did, error) {
			v, ex, err := s.readArea(ctx, bot, b)
			if err != nil {
				return did{}, err
			}
			out, n := newVolume(), 0
			eachBlock(v, func(x, y, z int32, id uint16, wet bool) {
				if b.has(x, z) {
					n++
					out.put(x, y, z, out.intern(v.States[id]), wet)
				}
			})
			host := ""
			s.a.mu.Lock()
			if s.a.host != nil {
				host = s.a.host.World
			}
			s.a.mu.Unlock()
			if err := s.keepShot(&Shot{Name: name, World: w.ID, Host: host, Box: b, N: n}, out, ex); err != nil {
				return did{}, errors.New("Your phone couldn't store that copy.\nFree up some space on it, then try again.")
			}
			return did{Text: "Saved " + name + "."}, nil
		})
	case "copy":
		if name == "" {
			name = "Copy of " + b.size()
		}
		return s.job("Copying that area", func(ctx context.Context, bot *Bot, w *World) (did, error) {
			v, ex, err := s.readArea(ctx, bot, b)
			if err != nil {
				return did{}, err
			}
			m, err := lift(v, ex, b, name, q.Bare)
			if err != nil {
				return did{}, err
			}
			e, err := s.keep(m, "map", "Copied", nil)
			if err != nil {
				return did{}, errors.New("Your phone couldn't store that copy.\nFree up some space on it, then try again.")
			}
			return did{Text: "Copied. " + name + " is in the Library, under My maps.", Entry: e.ID}, nil
		})
	case "restore", "undo":
		s.mu.Lock()
		x := s.shot(q.ID)
		s.mu.Unlock()
		if x == nil {
			return errors.New("That copy isn't there any more.")
		}
		if x.Set != "" {
			return s.undoBuild(x)
		}
		old, ox, err := s.openShot(x.ID)
		if err != nil {
			return err
		}
		why, read := "putting back "+x.Name, x.Box
		if x.Why != "" {
			why = "undoing " + strings.TrimPrefix(x.Why, "undoing ")
			if strings.HasPrefix(x.Why, "undoing ") {
				why = strings.TrimPrefix(x.Why, "undoing ")
			}
		}
		return s.job("Putting it back", func(ctx context.Context, bot *Bot, w *World) (did, error) {
			if x.Why != "" {
				s.stepping(true)
				defer s.stepping(false)
			}
			d, n, err := did{}, 0, error(nil)
			if put := restoring(old, ox, x.Box, x.Why != ""); x.Box.X2-x.Box.X1 >= areaMax || x.Box.Z2-x.Box.Z1 >= areaMax { // something long and thin
				near := map[[2]int32]bool{}
				for k := range old.Sections {
					near[[2]int32{k[0], k[2]}] = true
				}
				var have *Volume
				var ex []Extra
				if have, ex, err = s.readSome(ctx, bot, near, true); err == nil {
					d, n, err = s.apply(ctx, bot, w, why, "", read, false, have, ex, put)
				}
			} else {
				d, n, err = s.change(ctx, bot, w, why, read, false, put)
			}
			for _, c := range x.Carts {
				_, _ = bot.Do(ctx, fmt.Sprintf("/kill @e[type=minecart,x=%d,y=%d,z=%d,r=3]", c[0], c[1], c[2]), 3*time.Second)
			}
			if err != nil {
				return d, err
			}
			if x.Why != "" { // used up. The change it made can itself be undone
				s.mu.Lock()
				s.dropShot(x.ID)
				s.lineTurned(w, x.ID, d.Undo)
				s.mu.Unlock()
			}
			if n > 0 {
				d.Text += "Put back " + blocks(n) + "."
			} else {
				d.Text = "It's already the way it was."
			}
			return d, nil
		})
	case "clear":
		return tool("Clearing", "clearing "+b.size(), b, false, func(n int) string { return "Cleared " + blocks(n) + "." }, func(have *Volume, _ []Extra) (*Volume, []Extra, error) {
			return s.clearDown(have, b, q.Y), nil, nil
		})
	case "flatten":
		return tool("Levelling the ground", "levelling "+b.size(), b, false, func(n int) string { return "Level at Y " + fmt.Sprint(q.Y) + ". " + blocks(n) + " changed." }, func(have *Volume, _ []Extra) (*Volume, []Extra, error) {
			return only(flatten(have, b, q.Y, q.Fill))
		})
	case "trees":
		felled := 0
		return tool("Clearing the trees", "clearing trees", b.grow(10), false, func(n int) string {
			if felled == 1 {
				return "Took out 1 tree."
			} else if felled == 0 {
				return "Cleared " + blocks(n) + "."
			}
			return fmt.Sprintf("Took out %d trees.", felled)
		}, func(have *Volume, _ []Extra) (*Volume, []Extra, error) {
			v, n, err := fellAll(have, b, q.Plants)
			felled = n
			return v, nil, err
		})
	case "fill":
		y1, y2 := min(q.Y1, q.Y2), max(q.Y1, q.Y2)
		return tool("Filling", "filling "+b.size(), b, false, func(n int) string { return "Filled " + blocks(n) + "." }, func(have *Volume, _ []Extra) (*Volume, []Extra, error) {
			return only(fillBox(have, b, y1, y2, q.Block, q.How))
		})
	case "replace":
		return tool("Swapping blocks", "swapping "+strings.ToLower(friendlyName(q.From)), b, true, func(n int) string { return "Swapped " + blocks(n) + "." }, func(have *Volume, _ []Extra) (*Volume, []Extra, error) {
			return only(swap(have, b, -64, 319, q.From, q.Block))
		})
	case "drop":
		s.mu.Lock()
		s.dropShot(q.ID)
		s.mu.Unlock()
		return nil
	case "name":
		s.mu.Lock()
		if x := s.shot(q.ID); x != nil && name != "" {
			x.Name = name
			s.saveShots()
		}
		s.mu.Unlock()
		return nil
	case "calm":
		s.mu.Lock()
		s.did = nil
		s.mu.Unlock()
		return nil
	}
	return errors.New("MapDrop doesn't know that tool.")
}

// survey says what's in an area, for choosing what to do with it. If it hasn't all been read yet, the builder goes and looks.
func (s *studio) lookAtArea(ctx context.Context, q areaAsk) (map[string]any, error) {
	b, err := q.box()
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
	a.busy = "Reading that area"
	a.mu.Unlock()
	defer a.say("")
	if !bot.live.knows(b) {
		if err := bot.live.glance(ctx, bot, b, func(int, int) {}); err != nil {
			if errors.Is(err, errNoLand) {
				err = errors.New("MapDrop couldn't read that part of your world.\nBring Brickie there, wait a few seconds, then try again.")
			}
			return nil, err
		}
	}
	v, _ := bot.live.volume(b)
	p, err := lookOver(v, b, ownLand)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return map[string]any{"ground": s.world().Ground, "top": s.world().Ground, "blocks": [][4]any{}, "chests": 0, "trees": 0, "made": false}, nil
	}
	ground, _ := p.usual(b)
	n, chests, made, top := map[string]int{}, 0, false, p.top
	for a, id := range p.cell {
		if id == 0 {
			continue
		}
		name := p.names[id]
		n[name]++
		if isContainer(name) {
			chests++
		}
		if p.kinds[id] == kMade && int32(a)/p.A+p.low >= ground {
			made = true
		}
	}
	trees := 0
	for i := 1; i < len(p.seeds); i++ {
		if p.tree(int16(i)) && p.seeds[i].leaves > 0 && p.seeds[i].logs > 0 {
			trees++
		}
	}
	list := [][4]any{}
	for name, k := range n {
		if name == "bedrock" || name == "unknown" {
			continue
		}
		c := lookTable()[name]
		list = append(list, [4]any{name, friendlyName(name), fmt.Sprintf("#%06x", c[0]), k})
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i][3].(int) > list[j][3].(int) || list[i][3] == list[j][3] && list[i][0].(string) < list[j][0].(string)
	})
	return map[string]any{"ground": ground, "top": top, "blocks": list, "chests": chests, "trees": trees, "made": made}, nil
}

// knows says whether every column of a box has been read and kept up to date.
func (l *live) knows(b Box) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.off {
		return false
	}
	for cx := b.X1 >> 4; cx <= b.X2>>4; cx++ {
		for cz := b.Z1 >> 4; cz <= b.Z2>>4; cz++ {
			if c := [2]int32{cx, cz}; l.cols[c] == nil || !l.whole(c) || !l.sees(c) {
				return false
			}
		}
	}
	return true
}

func (s *studio) areaPost(w http.ResponseWriter, r *http.Request) {
	reply := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	var q areaAsk
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&q); err != nil {
		reply(map[string]any{"error": err.Error()})
		return
	}
	if q.Do == "look" {
		ctx, stop := context.WithTimeout(r.Context(), 40*time.Second)
		defer stop()
		v, err := s.lookAtArea(ctx, q)
		if err != nil {
			v = map[string]any{"error": friendly(err)}
		}
		reply(v)
		return
	}
	if err := s.area(q); err != nil {
		reply(map[string]any{"error": friendly(err)})
		return
	}
	reply(map[string]any{})
}

// shotList is the copies belonging to the plan that's open, newest first.
func (s *studio) shotList() (saves, undos []*Shot) {
	saves, undos = []*Shot{}, []*Shot{}
	for _, x := range s.shots {
		if x.World != s.world().ID {
			continue
		}
		if x.Why == "" {
			saves = append(saves, x)
		} else if n := len(undos); n > 0 && x.Set != "" && undos[n-1].Set == x.Set { // one change, in several parts
			o := *undos[n-1]
			o.N, o.Box = o.N+x.N, o.Box.join(x.Box)
			undos[n-1] = &o
		} else {
			undos = append(undos, x)
		}
	}
	return
}
