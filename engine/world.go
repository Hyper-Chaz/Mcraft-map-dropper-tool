package main

import (
	"compress/gzip"
	"context"
	"encoding/gob"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The world map: many builds side by side in one world. It remembers what's already been built and only ever sends the
// blocks for places that changed.

// Item is one build on the map. X and Z are its north-west corner. Lift raises it above the ground.
type Item struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Src     Source `json:"src"`
	X       int32  `json:"x"`
	Z       int32  `json:"z"`
	Lift    int32  `json:"lift"`
	Rot     int    `json:"rot"`
	W       int32  `json:"w"`
	H       int32  `json:"h"`
	D       int32  `json:"d"`
	Base    int32  `json:"base"` // the model's own ground layer
	Terrain bool   `json:"terrain"`
	Built   *Snap  `json:"built,omitempty"`
	Partial bool   `json:"partial,omitempty"` // building it was started but not finished
	Stale   []Box  `json:"stale,omitempty"`   // places it used to be that still need tidying
	Tidy    bool   `json:"tidy,omitempty"`    // its signs, chests, beds and pots are done too
	Fit     int    `json:"fit,omitempty"`     // 1 to blend it into the land, -1 not to. 0 is from before MapDrop could
	Read    bool   `json:"read,omitempty"`    // what was there before it has been saved
	Loose   bool   `json:"loose,omitempty"`   // sits among what's there already, like a tree
	Meet    []int  `json:"meet,omitempty"`    // other builds the player means it to run into
	At      *int32 `json:"at,omitempty"`      // on natural land, the height of the ground here
	Site    *Site  `json:"site,omitempty"`    // and what that ground is like
}

// Snap is how an item stood when it was built.
type Snap struct {
	Src     Source `json:"src"`
	X, Y, Z int32
	Rot     int
	Box     Box
	Fit     bool   `json:",omitempty"`
	At      *int32 `json:",omitempty"`
}

// Box is a rectangle of ground and the highest block used above it.
type Box struct{ X1, Z1, X2, Z2, Top int32 }

func (b Box) hits(c Box) bool   { return b.X1 <= c.X2 && c.X1 <= b.X2 && b.Z1 <= c.Z2 && c.Z1 <= b.Z2 }
func (b Box) within(c Box) bool { return b.X1 >= c.X1 && b.X2 <= c.X2 && b.Z1 >= c.Z1 && b.Z2 <= c.Z2 }
func (b Box) area() int64       { return int64(b.X2-b.X1+1) * int64(b.Z2-b.Z1+1) }
func (b Box) join(c Box) Box {
	return Box{min(b.X1, c.X1), min(b.Z1, c.Z1), max(b.X2, c.X2), max(b.Z2, c.Z2), max(b.Top, c.Top)}
}

// World is one Minecraft world on the console.
type World struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Host   string  `json:"host"` // the world name seen when it was last built, to catch joining the wrong one
	Flat   bool    `json:"flat"`
	Ground int32   `json:"ground"` // Y of the grass
	Items  []*Item `json:"items"`
	Gone   []Box   `json:"gone"`
	Left   []*Item `json:"left,omitempty"` // taken off the map, but still in the world until the next build
	Next   int     `json:"next"`
	Queue  *Queue  `json:"queue,omitempty"`
	Report *Report `json:"report,omitempty"` // what became of signs, chests and beds
	Kind   string  `json:"kind,omitempty"`   // which kind of flat world, for what is under the grass. Empty is Classic Flat
	Fixed  bool    `json:"fixed,omitempty"`  // the player chose the ground height, so it isn't measured
	Dug    *int32  `json:"dug,omitempty"`    // how far down a hole goes that the next build has to fill
	Marked bool    `json:"marked,omitempty"` // a hidden mark was left in the Minecraft world, to know it by
	Places []Place `json:"places,omitempty"`

	sv *saved // stands in for what's kept of the player's world, while a build is being worked out
}

// restart forgets the build in progress, so the next one begins at the first step. In a fresh world nothing has been
// built yet. Otherwise everything that was built, or half built, is gone over again.
func (w *World) restart(fresh bool) {
	w.Queue, w.Report = nil, nil
	if fresh {
		w.Gone, w.Left, w.Host, w.Marked, w.Fixed, w.Dug = nil, nil, "", false, false, nil
	}
	for _, it := range w.Items {
		it.Tidy = false
		if fresh {
			it.Built, it.Partial, it.Stale = nil, false, nil
		} else if it.Built != nil {
			it.Partial = true
		}
	}
}

func (w *World) begun() bool {
	for _, it := range w.Items {
		if it.Built != nil {
			return true
		}
	}
	return len(w.Gone) > 0
}

// known says whether the world the builder is in is the one this map was built in. The first time, it leaves a hidden
// mark there: a scoreboard entry, which the game saves with the world and never shows. A new world doesn't have it, even
// if it has the same name. Any answer that isn't clear counts as yes, so this never blocks a build.
func (s *studio) known(ctx context.Context, bot *Bot, w *World, trust bool) (bool, error) {
	name := "md" + w.ID[max(0, len(w.ID)-12):]
	r, err := bot.Do(ctx, "/scoreboard objectives add "+name+" dummy", 8*time.Second)
	if err != nil {
		if errors.Is(err, errNoReply) {
			return true, nil
		}
		return true, err
	}
	s.mu.Lock()
	marked, begun := w.Marked, w.begun()
	s.mu.Unlock()
	switch {
	case strings.HasSuffix(r.message, "objectives.add.alreadyExists"):
	case !strings.HasSuffix(r.message, "objectives.add.success"):
		return true, nil
	case marked && begun && !trust:
		_, _ = bot.Do(ctx, "/scoreboard objectives remove "+name, 5*time.Second) // not agreed yet, so leave no trace
		return false, nil
	}
	s.mu.Lock()
	w.Marked = true
	s.save()
	s.mu.Unlock()
	return true, nil
}

// Queue is a build in progress. It's saved, so it can carry on after the app closes.
type Queue struct {
	V      string   `json:"v"`     // the app version that planned it
	Parts  []Box    `json:"parts"` // pieces of ground, small enough to plan one at a time
	Jobs   []Job    `json:"jobs"`
	At     int      `json:"at"`              // which job is being done
	Done   int      `json:"done"`            // steps done in that job
	Sizes  [][3]int `json:"sizes"`           // steps of each kind in each part, once it's been planned
	Over   bool     `json:"over"`            // building over whatever is there was agreed
	Hands  bool     `json:"hands,omitempty"` // only details, for something already built
	Ring   []bool   `json:"ring,omitempty"`  // which parts are the land round a build, where only some blocks change
	Set    string   `json:"set,omitempty"`   // the copies that undo it
	Why    string   `json:"why,omitempty"`
	Kept   []bool   `json:"kept,omitempty"`   // which parts have had a copy taken
	Care   bool     `json:"care,omitempty"`   // leave alone whatever saved.Keep marks
	Tended []bool   `json:"tended,omitempty"` // which parts have had their signs, chests, beds and pots done
	Late   bool     `json:"late,omitempty"`   // leave those until every block is in
	Renew  bool     `json:"renew,omitempty"`  // another version of what's there, so only what differs is touched
}

// Job is one kind of step in one part, or everything in it.
type Job struct {
	Part int   `json:"part"`
	Pass uint8 `json:"pass"`
}

const (
	passAll     = 9
	passDetails = 10
)

// makeQueue cuts ground that's too big to plan at once into pieces. All the solid blocks of a big build go in before
// any torches, and those before any water, so nothing pops off or floods where two pieces meet.
func makeQueue(boxes []Box, over bool, rings ...Box) *Queue {
	q := &Queue{V: version, Over: over}
	down := func(a int32) int32 { return int32(math.Floor(float64(a)/regionSize)) * regionSize }
	for i, b := range slices.Concat(boxes, rings) {
		for len(rings) > 0 && len(q.Ring) < len(q.Parts) {
			q.Ring = append(q.Ring, i > len(boxes))
		}
		first := len(q.Parts)
		if b.X2-b.X1 < buildPiece*5/4 && b.Z2-b.Z1 < buildPiece*5/4 {
			q.Parts = append(q.Parts, b)
			q.Jobs = append(q.Jobs, Job{first, passAll})
			continue
		}
		row := 0
		for x := down(b.X1); x <= b.X2; x += buildPiece {
			var line []Box
			for z := down(b.Z1); z <= b.Z2; z += buildPiece {
				line = append(line, Box{max(b.X1, x), max(b.Z1, z), min(b.X2, x+buildPiece-1), min(b.Z2, z+buildPiece-1), b.Top})
			}
			if row++; row%2 == 0 { // back and forth, to keep the walk short
				slices.Reverse(line)
			}
			q.Parts = append(q.Parts, line...)
		}
		for pass := uint8(0); pass < passSkip; pass++ {
			for i := first; i < len(q.Parts); i++ {
				q.Jobs = append(q.Jobs, Job{i, pass})
			}
		}
	}
	for len(rings) > 0 && len(q.Ring) < len(q.Parts) {
		q.Ring = append(q.Ring, true)
	}
	q.Jobs = append(q.Jobs, Job{0, passDetails})
	q.Sizes = make([][3]int, len(q.Parts))
	return q
}

// share is how much of a build is done, from 0 to 1. Parts that haven't been planned yet are guessed from those that have.
func (q *Queue) share() float64 {
	known, n := 0, 0
	for _, z := range q.Sizes {
		if t := z[0] + z[1] + z[2]; t > 0 {
			known, n = known+t, n+1
		}
	}
	if n == 0 {
		return 0
	}
	size := func(j Job) float64 {
		if j.Pass == passDetails {
			return 0
		}
		z := q.Sizes[j.Part]
		if z[0]+z[1]+z[2] == 0 {
			t := float64(known) / float64(n)
			switch j.Pass {
			case passSolid:
				return t * .7
			case passAttached:
				return t * .28
			case passLiquid:
				return t * .02
			}
			return t
		}
		if j.Pass == passAll {
			return float64(z[0] + z[1] + z[2])
		}
		return float64(z[j.Pass])
	}
	all, done := 0.0, 0.0
	for i, j := range q.Jobs {
		t := size(j)
		all += t
		if i < q.At {
			done += t
		} else if i == q.At {
			done += min(t, float64(q.Done))
		}
	}
	return min(1, done/max(1, all))
}

// stepsLeft is for telling the player how long is left.
func (q *Queue) stepsAll() float64 {
	known, n := 0, 0
	for _, z := range q.Sizes {
		if t := z[0] + z[1] + z[2]; t > 0 {
			known, n = known+t, n+1
		}
	}
	return float64(known) / float64(max(1, n)) * float64(len(q.Parts))
}

const flatGround = -61

type studio struct {
	a         *app
	mu        sync.Mutex
	dir       string
	W         []*World
	Cur       string
	cache     modelCache
	lib       []*Entry
	prog      Progress
	on        bool // a world build is running
	busy      atomic.Bool
	shyNew    bool      // the builder has just been dropped for looking in a bag, and the player hasn't joined again since
	unhushed  time.Time // when the chat was last put back after a look was cut short
	done      string
	ask       []string // names of builds that would land on something
	short     *Short   // a map goes deeper than this world has room for
	clashed   *Clash   // two builds would run into each other
	slope     *Steep   // a build is going on steep or wet ground
	deepMu    sync.Mutex
	deeps     map[string]*depths // what library maps have at each height
	deepBusy  bool
	mu2       sync.Mutex // for the next two, which are read while a build is laid out
	kinds     map[string]bool
	maps      map[string]bool // which library entries are maps, and not designs
	blanks    map[blankKey]map[[3]int32]bool
	sunk      *Sunk // the map was built at the wrong height for this world
	fresh     bool  // the world that was joined isn't the one this map was built in
	drawn     drawn
	conf      config
	ai        aiJob
	guess     sync.Mutex
	guesses   map[string]int // build steps already worked out
	draft     *draft
	last      string // the library entry made from the file that's still here
	lastName  string
	added     int  // the build most recently put on the map
	chests    int  // containers standing where something would go, whose contents can't be saved
	kept      bool // what stands there has been read, and would be put back
	fitMu     sync.Mutex
	fitted    map[string]*patch
	edges     map[outlineKey]*outline
	savedMu   sync.Mutex
	savedAll  map[string]*saved
	shots     []*Shot
	fetch     fetching
	triedNews time.Time // when a newer version was last looked for
	jobName   string    // the work being done on an area, if that's what is running
	did       *did
	steps     bool  // undoing something, or doing it again
	wary      *wary // what isn't MapDrop's, where the next build would clear
	twin      *twin // most of what's to be built is standing there already
}

type config struct {
	Console   string             `json:"console"`
	Gentle    *bool              `json:"gentle,omitempty"`
	AI        aiConf             `json:"ai"`
	Picked    bool               `json:"picked"` // the player has said which console
	Intro     int                `json:"intro"`  // which first-launch screens have been seen
	NoDetails bool               `json:"noDetails,omitempty"`
	NoLive    bool               `json:"noLive,omitempty"` // the map shows only the plan, and the world isn't read
	Rate      map[string]float64 `json:"rate,omitempty"`   // steps a second seen on each console
	Recent    []string           `json:"recent,omitempty"` // commands typed lately, and the ones worth keeping
	Fav       []string           `json:"fav,omitempty"`
	Who       string             `json:"who,omitempty"` // the player commands were last for
	Buttons   []Button           `json:"buttons,omitempty"`
	Me        string             `json:"me,omitempty"`     // the player who's holding the phone
	Newest    *Newest            `json:"newest,omitempty"` // the latest MapDrop there is
	Later     string             `json:"later,omitempty"`  // a version the player has said not now to
	NoNews    bool               `json:"noNews,omitempty"` // don't look for new versions
	Backed    int64              `json:"backed,omitempty"` // when the last backup was made
	Shy       int                `json:"shy,omitempty"`    // how many times the console dropped the builder while he looked in a bag
	ShyIn     string             `json:"shyIn,omitempty"`  // the version of MapDrop that was
	ShyWhy    string             `json:"shyWhy,omitempty"` // what was going on, for the report
	Hushed    bool               `json:"hushed,omitempty"` // the game was told to keep command replies out of the chat, and that has to be put back
}

func (s *studio) world() *World {
	for _, w := range s.W {
		if w.ID == s.Cur {
			return w
		}
	}
	if len(s.W) == 0 {
		w := &World{ID: newID(), Name: "My world", Flat: true, Ground: flatGround, Next: 1}
		s.W = append(s.W, w)
	}
	s.Cur = s.W[0].ID
	return s.W[0]
}

func (w *World) item(id int) *Item {
	for _, it := range w.Items {
		if it.ID == id {
			return it
		}
	}
	return nil
}

func newID() string { return fmt.Sprintf("%x", time.Now().UnixNano()) }

func writeJSON(file string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.WriteFile(file+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(file+".tmp", file)
}

func (s *studio) save() {
	_ = writeJSON(filepath.Join(s.dir, "worlds.json"), map[string]any{"cur": s.Cur, "worlds": s.W})
}

func (s *studio) model(src Source, rot int) (*Model, error) {
	rot = (rot%4 + 4) % 4
	if plain := (Source{Kind: src.Kind, ID: src.ID}); src.Kind == "lib" && src != plain { // the same blocks, set differently in the ground
		m, err := s.model(plain, rot)
		if err != nil {
			return m, err
		}
		n := *m
		n.digs = src.digs()
		if src.Line > 0 {
			n.Ground = max(0, min(m.H-1, src.Line-1))
		}
		return &n, nil
	}
	k, _ := json.Marshal(src)
	m, err := s.cache.get(string(k)+"#0", func() (*Model, error) {
		if src.Kind == "lib" {
			return s.loadEntry(src)
		}
		return makeSource(src)
	})
	if err != nil || rot == 0 {
		return m, err
	}
	return s.cache.get(string(k)+"#"+fmt.Sprint(rot), func() (*Model, error) { return m.turned(rot), nil })
}

// measure updates an item's size after it was changed or turned.
func (s *studio) measure(it *Item) error {
	m, err := s.model(it.Src, it.Rot)
	if err != nil {
		return err
	}
	it.W, it.H, it.D, it.Base, it.Terrain, it.Loose = m.W, m.H, m.D, m.Ground, m.Terrain, m.Blend
	return nil
}

func (it *Item) box() Box { return Box{it.X, it.Z, it.X + it.W - 1, it.Z + it.D - 1, 0} }

// layered lists items in the order they go down: terrain first, then everything else as it was added.
func (w *World) layered() []*Item {
	l := append([]*Item{}, w.Items...)
	sort.SliceStable(l, func(i, j int) bool { return l[i].Terrain && !l[j].Terrain })
	return l
}

// level works out the Y an item's ground layer sits at, from the terrain under it.
func (s *studio) level(w *World, it *Item) int32 {
	y := w.Ground
	if !w.Flat && it.At != nil {
		y = *it.At
	}
	if !it.Terrain {
		var hs []int32
		b := it.box()
		for _, t := range w.Items {
			if !t.Terrain || !t.box().hits(b) {
				continue
			}
			m, err := s.model(t.Src, t.Rot)
			if err != nil {
				continue
			}
			h, ty := m.heights(), s.level(w, t)
			if h == nil {
				continue
			}
			step := max(1, max(it.W, it.D)/24)
			for z := max(b.Z1, t.Z); z <= min(b.Z2, t.Z+t.D-1); z += step {
				for x := max(b.X1, t.X); x <= min(b.X2, t.X+t.W-1); x += step {
					if v := h[(z-t.Z)*t.W+x-t.X]; v >= 0 {
						hs = append(hs, ty+v-m.Ground)
					}
				}
			}
		}
		if n := int((int64(it.W) * int64(it.D)) / int64(sq(max(1, max(it.W, it.D)/24)))); len(hs)*2 > n && len(hs) > 0 {
			sort.Slice(hs, func(i, j int) bool { return hs[i] < hs[j] })
			y = hs[len(hs)/2]
		}
	}
	y += it.Lift
	if it.Src.Full && y-it.Base < -63 {
		y = -63 + it.Base
	}
	if it.Src.digs() && it.Src.Raise {
		y = max(y, w.floor()+it.Src.Down)
	}
	return y
}

func sq(a int32) int32 { return a * a }

func (s *studio) snap(w *World, it *Item) *Snap {
	y := s.level(w, it)
	b := it.box()
	b.Top = min(319, y-it.Base+it.H-1)
	return &Snap{Src: it.Src, X: it.X, Y: y, Z: it.Z, Rot: it.Rot, Box: b, Fit: it.fits(), At: it.At}
}

func (a *Snap) same(b *Snap) bool {
	return a != nil && b != nil && a.Src == b.Src && a.X == b.X && a.Y == b.Y && a.Z == b.Z && a.Rot == b.Rot && a.Fit == b.Fit
}

// status is what the map shows for an item.
func (s *studio) status(w *World, it *Item) string {
	switch {
	case it.Built == nil:
		return "new"
	case it.Partial:
		return "part"
	case !it.Built.same(s.snap(w, it)):
		return "moved"
	case len(it.Stale) > 0:
		return "moved"
	}
	return "built"
}

// changes lists the ground that needs building, and which items stand on it for the first time.
func (s *studio) changes(w *World) (boxes []Box, fresh []*Item) {
	add := func(b Box) {
		b.Top = max(b.Top, w.Ground)
		for i := 0; i < len(boxes); i++ {
			c := boxes[i]
			if !b.hits(c) {
				continue
			}
			if j := b.join(c); b.within(c) || c.within(b) || float64(j.area()) <= 1.15*float64(b.area()+c.area()) {
				b = j
				boxes = append(boxes[:i], boxes[i+1:]...)
				i = -1
			}
		}
		boxes = append(boxes, b)
	}
	for _, b := range w.Gone {
		add(b)
	}
	for _, it := range w.layered() {
		n := s.snap(w, it)
		if it.Built != nil && !it.Partial && it.Built.same(n) && len(it.Stale) == 0 {
			continue
		}
		for _, b := range it.Stale {
			add(b)
		}
		if it.Built == nil {
			fresh = append(fresh, it)
		} else if !it.Built.same(n) {
			add(it.Built.Box)
		}
		add(n.Box)
	}
	return
}

// compose works out every block inside a box as it should end up.
func (s *studio) compose(w *World, b Box) (*Volume, int32, error) { return s.composeTo(w, b, 0) }

// composeTo stops just before one item, to show what's under it. 0 puts everything in.
func (s *studio) composeTo(w *World, b Box, until int) (*Volume, int32, error) {
	v := newVolume()
	v.Name, v.Format = w.Name, "World"
	bed := v.Intern("minecraft:bedrock", map[string]any{"infiniburn_bit": uint8(0)})
	dirt := v.Intern("minecraft:dirt", nil)
	grass := v.Intern("minecraft:grass_block", nil)
	dig := v.intern(State{Name: digName, Pass: passSkip})
	if w.Flat {
		ids := map[string]uint16{"bedrock": bed, "dirt": dirt, "grass_block": grass}
		for y := w.base(b); y <= w.Ground; y++ {
			n := w.under(y)
			id, ok := ids[n]
			if !ok {
				id = v.Intern("minecraft:"+n, nil)
				ids[n] = id
			}
			for z := b.Z1; z <= b.Z2; z++ {
				for x := b.X1; x <= b.X2; x++ {
					v.Set(x, y, z, id)
				}
			}
		}
	}
	top := max(b.Top, w.Ground)
	gone := w.shifted(s)
	for _, st := range s.stands(w) {
		if st.l != nil && st.l.Box.hits(b) {
			skip := gone
			if st.terrain {
				skip = nil
			}
			top = max(top, overlay(st.l.V, v, b, skip))
		}
		it := st.it
		if it == nil {
			continue
		}
		if until > 0 && it.ID == until {
			break
		}
		fits := it.fits() && it.room().hits(b)
		if fits {
			p, err := s.patch(w, it)
			if err != nil {
				return nil, 0, err
			}
			if p.n > 0 && p.box.hits(b) {
				p.apply(v, b)
				top = max(top, p.box.Top)
			}
		}
		ib := it.box()
		if !ib.hits(b) {
			continue
		}
		lowest := int32(-64)
		if w.Flat {
			lowest = w.deepest(it) // never through the bedrock
		}
		m, err := s.model(it.Src, it.Rot)
		if err != nil {
			return nil, 0, fmt.Errorf("%s couldn't be made: %w", it.Name, err)
		}
		y0 := s.level(w, it)
		digs := it.Src.digs()
		var still map[[3]int32]bool
		if digs { // only as deep as it was built
			lowest = max(lowest, y0-it.Src.Down)
			still = s.blankIn(m, it.Src.ID)
		}
		pc, err := m.win(b.X1-it.X, b.Z1-it.Z, b.X2-it.X, b.Z2-it.Z)
		if err != nil {
			return nil, 0, err
		}
		ids := make([]uint16, len(pc.V.States))
		for i, st := range pc.V.States {
			if i > 0 && st.Name == digName {
				ids[i] = dig
			} else if i > 0 {
				ids[i] = v.intern(st)
			}
		}
		var open []bool // round a big build, only what's under it is levelled here. The rest has been sloped to meet it
		if fits && it.pieced() && w.Flat {
			o, err := s.outline(it)
			if err != nil {
				return nil, 0, err
			}
			open = o.open
		}
		anyWet := false
		for _, sec := range pc.V.Sections {
			anyWet = anyWet || len(sec.Water) > 0
		}
		top = max(top, min(319, y0-m.Ground+m.H-1))
		for z := max(b.Z1, ib.Z1); z <= min(b.Z2, ib.Z2); z++ {
			for x := max(b.X1, ib.X1); x <= min(b.X2, ib.X2); x++ {
				mx, mz := x-it.X, z-it.Z
				if !m.Blend && !m.Terrain && (!fits || open != nil && !open[mz*m.W+mx]) {
					// Level the ground under a building: cut away what's above, fill what's missing below.
					for y := y0 + 1; y <= top; y++ {
						if v.At(x, y, z) != 0 {
							v.Set(x, y, z, 0)
						}
					}
					if w.Flat {
						for y := y0 - 1; y > w.Ground && v.At(x, y, z) == 0; y-- {
							v.Set(x, y, z, dirt)
						}
						if g := pc.At(mx, m.Ground, mz); g == 0 && y0 > w.Ground {
							v.Set(x, y0, z, grass)
							for y := y0 - 1; y > w.Ground && v.At(x, y, z) == grass; y-- {
								v.Set(x, y, z, dirt)
							}
						}
					}
				}
				floored := false // whether the map has anything lower down in this column
				for my := int32(0); my < m.H; my++ {
					y := y0 + my - m.Ground
					if y < lowest || y > 319 {
						floored = floored || digs && y < lowest && pc.At(mx, my, mz) != 0
						continue
					}
					id := pc.At(mx, my, mz)
					if id == 0 {
						if digs && floored && my <= m.Ground && (still == nil || !still[[3]int32{mx, my, mz}]) { // a tunnel, a cutting or a cellar
							v.Set(x, y, z, dig)
						}
						continue
					}
					floored = true
					v.Set(x, y, z, ids[id])
					if anyWet {
						if pc.wet(mx, my, mz) {
							v.logWater(x, y, z)
						} else if t := v.Sections[[3]int32{x >> 4, y >> 4, z >> 4}]; len(t.Water) > 0 {
							delete(t.Water, uint16((y&15)<<8|(z&15)<<4|(x&15)))
						}
					}
				}
			}
		}
	}
	// Whatever was marked as dug out is now simply empty.
	for _, sec := range v.Sections {
		for i, id := range sec.B {
			if id == dig {
				sec.B[i] = 0
			}
		}
	}
	return v, top, nil
}

// lowest is how far down a build in a box empties the ground.
func (w *World) lowest(s *studio, b Box) int32 {
	if w.Flat {
		return w.base(b) + 1
	}
	low := int32(320)
	for _, it := range w.Items {
		if it.box().hits(b) { // in a natural world, nothing below a build's own ground is dug out
			low = min(low, max(-64, s.level(w, it)+1))
		}
		if o := it.Built; o != nil && o.Box.hits(b) {
			low = min(low, max(-64, o.Y+1))
		}
	}
	for _, it := range w.Left {
		if o := it.Built; o != nil && o.Box.hits(b) {
			low = min(low, max(-64, o.Y+1))
		}
	}
	if low == 320 {
		low = w.Ground + 1
	}
	if y, ok := s.digLow(w, b); ok { // unless the land there was saved
		low = y
	}
	return low
}

// planBox turns a box into steps. The proven planner does the blocks; this adds emptying exactly the box and no more.
func (s *studio) planBox(w *World, b Box, say func(string)) (*Plan, error) {
	v, top, err := s.compose(w, b)
	if err != nil {
		return nil, err
	}
	return s.planVolume(w, b, v, top, say)
}

func (s *studio) planVolume(w *World, b Box, v *Volume, top int32, say func(string)) (*Plan, error) {
	var err error
	low := w.lowest(s, b)
	solid := make([]bool, len(v.States))
	for i, st := range v.States {
		solid[i] = i > 0 && st.Pass != passSkip
	}
	type reg = [2]int32
	fd := func(a int32) int32 { return int32(math.Floor(float64(a) / regionSize)) }
	clears := map[reg][]Op{}
	var order []reg
	for rx := fd(b.X1); rx <= fd(b.X2); rx++ {
		for i := fd(b.Z1); i <= fd(b.Z2); i++ {
			rz := i
			if rx&1 != 0 {
				rz = fd(b.Z2) + fd(b.Z1) - i
			}
			x1, x2 := max(b.X1, rx*regionSize), min(b.X2, rx*regionSize+regionSize-1)
			z1, z2 := max(b.Z1, rz*regionSize), min(b.Z2, rz*regionSize+regionSize-1)
			covered := func(y int32) bool {
				for z := z1; z <= z2; z++ {
					for x := x1; x <= x2; x++ {
						if !solid[v.At(x, y, z)] {
							return false
						}
					}
				}
				return true
			}
			t := maxFill / ((x2 - x1 + 1) * (z2 - z1 + 1))
			var ops []Op
			for y := top; y >= low; {
				if covered(y) {
					y--
					continue
				}
				c := y
				for c-1 >= low && y-c+1 < t && !covered(c-1) {
					c--
				}
				ops = append(ops, Op{X1: x1, Z1: z1, X2: x2, Z2: z2, Y1: int16(c), Y2: int16(y)})
				y = c - 1
			}
			if len(ops) > 0 {
				clears[reg{rx, rz}] = ops
				order = append(order, reg{rx, rz})
			}
		}
	}
	p := &Plan{Lo: [3]int32{b.X1, low, b.Z1}, Hi: [3]int32{b.X2, top, b.Z2}, States: v.States}
	if _, _, any := v.Bounds(); any {
		if p, err = makePlan(v, Options{}, say); err != nil {
			return nil, err
		}
	}
	p.addClears(clears, order)
	p.Hi[1] = max(p.Hi[1], top)
	return p, nil
}

// spot finds free ground for something new, close to a point.
func (w *World) spot(wd, d, cx, cz, gap int32, terrain bool) (int32, int32) {
	free := func(x, z int32) bool {
		b := Box{x - gap, z - gap, x + wd - 1 + gap, z + d - 1 + gap, 0}
		for _, it := range w.Items {
			if it.Terrain && !terrain && (Box{x, z, x + wd - 1, z + d - 1, 0}).within(it.box()) {
				continue // buildings may stand on terrain, but not half on it
			}
			if it.box().hits(b) {
				return false
			}
		}
		return true
	}
	x0, z0 := cx-wd/2, cz-d/2
	for r := int32(0); r < 400; r++ {
		for i := -r; i <= r; i++ {
			for _, q := range [][2]int32{{i, -r}, {i, r}, {-r, i}, {r, i}} {
				if x, z := x0+q[0]*4, z0+q[1]*4; free(x, z) {
					return x, z
				}
			}
		}
	}
	return x0, z0
}

var errAsk = errors.New("something is already there")

// build works through everything that changed. over means the player agreed to build over what's already there.
func (s *studio) build(over, trust bool) error {
	return s.buildAs(answers{Over: over, Trust: trust, Clear: over})
}

// answers is what the player has said to the questions a build can ask.
type answers struct {
	Over  bool // build over what's already there
	Trust bool // it's the same world as before
	Level bool // move the map to the world's real ground
	Clear bool // clear a place where something that isn't MapDrop's stands
	Keep  bool // take out only MapDrop's own blocks there
	Mend  bool // fill in only what's missing of something that's there already
}

// buildAs is build with every answer given so far.
func (s *studio) buildAs(ans answers) error {
	a := s.a
	a.mu.Lock()
	switch {
	case a.running || a.busy != "":
		a.mu.Unlock()
		return errors.New("Wait for the current job to finish first.")
	case a.bot == nil || a.bot.Err() != nil:
		a.mu.Unlock()
		return errors.New("Join your Xbox world first.")
	}
	bot, host := a.bot, ""
	if a.host != nil {
		host = a.host.World
	}
	ctx, stop := context.WithCancel(context.Background())
	a.running, a.err, a.stop = true, "", stop
	a.mu.Unlock()

	s.mu.Lock()
	w := s.world()
	s.busy.Store(true)
	s.on, s.done, s.ask, s.fresh, s.sunk, s.prog = true, "", nil, false, nil, Progress{Phase: "Getting ready"}
	if s.wary, s.did, s.short, s.clashed, s.slope = nil, nil, nil, nil, nil; !ans.Mend {
		s.twin = nil
	}
	s.mu.Unlock()
	go func() {
		bot.live.hold(true)
		err := func() (err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("Something went wrong in MapDrop. Your progress is saved.\nPress Copy report and paste it into the chat. The fault was: %v.", r)
				}
			}()
			return s.run(ctx, w, bot, host, ans)
		}()
		if errors.Is(err, errAsk) { // it has only looked so far
			bot.live.pause()
		} else {
			bot.live.hold(false)
		}
		stop()
		s.mu.Lock()
		s.on = false
		s.busy.Store(false)
		s.save()
		s.mu.Unlock()
		a.mu.Lock()
		a.running = false
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, errAsk) {
			a.err = friendly(err)
		}
		a.mu.Unlock()
	}()
	return nil
}

// building is read by the one-map screen while it holds its own lock, so it takes no lock here.
func (s *studio) building() bool { return s.busy.Load() }

func (s *studio) phase(f string, a ...any) {
	s.mu.Lock()
	s.prog.Phase = fmt.Sprintf(f, a...)
	s.mu.Unlock()
}

func (s *studio) run(ctx context.Context, w *World, bot *Bot, host string, ans answers) error {
	over := ans.Over || ans.Mend
	if r, err := bot.Do(ctx, "/tp @s ~ ~ ~", 10*time.Second); err != nil {
		if errors.Is(err, errNoReply) {
			return errors.New("The world isn't answering commands. Check that cheats are on, then try again.")
		}
		return err
	} else if judge(r) == vStop {
		return stopReason(r, bot.Name())
	}
	if ok, err := s.known(ctx, bot, w, ans.Trust); err != nil {
		return err
	} else if !ok {
		s.mu.Lock()
		s.fresh = true
		s.mu.Unlock()
		return errAsk
	}
	s.mu.Lock()
	q := w.Queue
	if q != nil && q.V != version && !q.details() { // planned by another version, whose steps may differ
		s.letGo(w)
		q = nil
	}
	if q == nil {
		s.mu.Unlock()
		if ok, err := s.settle(ctx, bot, w, ans.Level); err != nil {
			return err
		} else if !ok {
			return errAsk
		}
		if err := s.sites(ctx, bot, w); err != nil {
			return err
		}
		s.mu.Lock()
		if s.slope = s.steep(w); s.slope != nil {
			s.mu.Unlock()
			return errAsk
		}
		if s.short = s.shallow(w); s.short != nil { // it goes deeper than there's room for
			s.mu.Unlock()
			return errAsk
		}
		if !over && !ans.Keep { // two builds in one place would ruin each other
			look := w.copyWorld()
			s.mu.Unlock()
			c, err := s.clash(look)
			s.mu.Lock()
			if s.clashed = c; err != nil || c != nil {
				s.mu.Unlock()
				if err != nil {
					return err
				}
				return errAsk
			}
		}
		boxes, fresh := s.changes(w)
		if len(boxes) == 0 {
			s.mu.Unlock()
			return errors.New("Everything on the map is already built.")
		}
		var known []Box // ground we've built on before, which needs no asking
		for _, it := range w.Items {
			if it.Built != nil {
				known = append(known, it.Built.Box)
			}
			known = append(known, it.Stale...)
		}
		known = append(known, w.Gone...)
		for _, it := range w.Items { // a hole that something sat in gets filled
			if b := it.Built; b != nil && !b.same(s.snap(w, it)) {
				w.dug(it)
			}
		}
		s.mu.Unlock()
		s.phase("Reading the ground, so it can be put back")
		rd, err := s.ready(ctx, bot, w, boxes)
		if err != nil {
			return err
		}
		if !ans.Clear && !ans.Keep { // is anything there that isn't MapDrop's?
			q, err := s.check(ctx, bot, w, rd)
			if err != nil {
				return err
			}
			if q != nil && !(ans.Level && q.N == 0) { // putting the whole map at another height was agreed
				s.mu.Lock()
				s.wary = q
				s.mu.Unlock()
				return errAsk
			}
		} else if ans.Keep {
			if _, err := s.check(ctx, bot, w, rd); err != nil {
				return err
			}
			rd.sv.Keep = rd.keep
		}
		if ans.Mend {
			if err := s.mend(ctx, bot, w, rd); err != nil {
				return err
			}
			boxes, _ = s.changes(w)
		}
		if !over {
			// Something that's been put on a spot is meant to go there, whatever stands there now. That's kept, and undo
			// brings it back. The player is only asked where undo couldn't: what's in chests, and ground that can't be read.
			hit := rd.full
			if len(rd.blind) > 0 && w.Flat {
				s.phase("Checking the ground is clear")
			}
			for _, it := range fresh {
				if !w.Flat || !slices.Contains(rd.blind, it) {
					continue
				}
				used, err := s.occupied(ctx, bot, s.snap(w, it), known, w.Ground)
				if err != nil {
					return err
				}
				if used {
					hit = append(hit, it.Name)
				}
			}
			t := s.seek(bot, w, rd.hit)
			if t != nil {
				hit = rd.hit
			}
			if len(hit) > 0 {
				bot.live.again(rd.boxed)
				s.mu.Lock()
				s.ask, s.chests, s.kept, s.twin = hit, rd.chests, len(rd.blind) == 0, t
				s.mu.Unlock()
				return errAsk
			}
		}
		_ = os.RemoveAll(s.planDir(w))
		s.mu.Lock()
		set, why := s.newSet(w, s.stood(w), s.saved(w)), saying(s.pending(w))
		s.mu.Unlock()
		if err := s.store(w.ID, rd.sv); err != nil {
			return errors.New("Your phone couldn't store a copy of what's there now, so nothing has been built.\nFree up some space on it, then try again.")
		}
		s.mu.Lock()
		q = makeQueue(boxes, over, rd.rings...)
		q.Set, q.Why, q.Care = set, why, rd.sv.Keep != nil
		if len(rd.blind) == 0 && s.swapped(w) {
			q.Care, q.Renew = true, true
		}
		q.Kept = make([]bool, len(q.Parts))
		w.Queue, w.Host, w.Report = q, host, nil
		for _, it := range w.Items { // from here on, assume every changed item may be half there
			n := s.snap(w, it)
			if ok, new := rd.read[it.ID]; new {
				it.Read = ok
			}
			if it.Built == nil {
				it.Built, it.Partial = n, true
			} else if !it.Built.same(n) {
				it.Stale = append(it.Stale, it.Built.Box)
				it.Built, it.Partial = n, true
			}
		}
		s.save()
	}
	s.mu.Unlock()
	saved := time.Now()
	failed, samples := 0, []string{}
	var p *savedPlan
	part := -1
	for q.At < len(q.Jobs) {
		j := q.Jobs[q.At]
		next := func() {
			s.mu.Lock()
			q.At, q.Done = q.At+1, 0
			s.save()
			s.mu.Unlock()
		}
		if j.Pass == passDetails {
			if err := s.runDetails(ctx, bot, w, q); err != nil {
				return err
			}
			next()
			continue
		}
		if z := q.Sizes[j.Part]; j.Pass < passSkip && z[0]+z[1]+z[2] > 0 && z[j.Pass] == 0 {
			next()
			continue
		}
		if part != j.Part {
			if len(q.Parts) > 1 {
				s.phase("Working out section %d of %d", j.Part+1, len(q.Parts))
			} else {
				s.phase("Working out the steps")
			}
			p = nil
			var err error
			if p, err = s.partOf(ctx, bot, w, q, j.Part); err != nil {
				return err
			}
			part = j.Part
		}
		plan := *p.Plan
		if j.Pass < passSkip {
			plan.Steps, plan.Total = nil, 0
			for _, st := range p.Plan.Steps {
				if st.Pass == j.Pass {
					plan.Steps = append(plan.Steps, st)
					plan.Total += len(st.Ops)
				}
			}
			if plan.Total == 0 {
				next()
				continue
			}
		}
		pause := s.pace()
		r := &runner{bot: bot, plan: &plan, from: min(q.Done, plan.Total)}
		r.note = func(pr Progress) {
			s.mu.Lock()
			q.Done = pr.Done
			pr.Failed += failed
			pr.Samples = append(samples, pr.Samples...)
			s.prog = pr
			if time.Since(saved) > 2*time.Second {
				saved = time.Now()
				s.save()
			}
			s.mu.Unlock()
			if pause > 0 {
				time.Sleep(pause) // replies are handled one at a time, so this holds the whole build to a gentler speed
			}
		}
		began, from := time.Now(), q.Done
		err := r.run(ctx)
		s.mu.Lock()
		if n, t := s.prog.Done-from, time.Since(began).Seconds(); n > 1500 && t > 8 && pause == 0 { // remember how fast this console really is
			if s.conf.Rate == nil {
				s.conf.Rate = map[string]float64{}
			}
			s.conf.Rate[s.conf.Console] = math.Round(float64(n) / t)
			s.saveConf()
		}
		if n := s.prog.Failed - failed; err == nil && n > 0 { // go back to what was refused, while this section is at hand
			list := append([]string{}, s.prog.Samples[min(len(samples), len(s.prog.Samples)):]...)
			s.mu.Unlock()
			s.phase("Going back to %d steps the game refused", n)
			var left int
			left, list, err = secondLook(ctx, bot, n, list, &plan, [3]int32{})
			s.mu.Lock()
			if err == nil {
				s.prog.Failed, s.prog.Samples = failed+left, append(samples[:len(samples):len(samples)], list...)
			}
		}
		failed, samples = s.prog.Failed, s.prog.Samples
		if err != nil {
			s.save()
			s.mu.Unlock()
			return err
		}
		s.mu.Unlock()
		next()
		if q.last(j.Part) < q.At {
			if err := s.tend(ctx, bot, w, q, j.Part); err != nil {
				return err
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finish(w)
	return nil
}

// finish closes a build whose blocks are all in.
func (s *studio) finish(w *World) {
	if w.Queue == nil || !w.Queue.Hands { // a round of details only changes nothing else
		for _, it := range w.Items {
			it.Partial, it.Stale = false, nil
		}
		w.Gone, w.Left, w.Dug = nil, nil, nil
		s.tidySaved(w)
	}
	w.Queue, s.done = nil, w.ID
	s.save()
	_ = os.RemoveAll(s.planDir(w))
}

// last is the final job that changes blocks in a part.
func (q *Queue) last(part int) int {
	for i := len(q.Jobs) - 1; i >= 0; i-- {
		if j := q.Jobs[i]; j.Part == part && j.Pass != passDetails && !(part < len(q.Sizes) && j.Pass < passSkip && q.Sizes[part] != [3]int{} && q.Sizes[part][j.Pass] == 0) {
			return i
		}
	}
	return len(q.Jobs)
}

// details says whether only signs, chests and the like are left to do.
func (q *Queue) details() bool {
	return q != nil && q.At == len(q.Jobs)-1 && q.Jobs[q.At].Pass == passDetails
}

// detailsOnly lines up signs, chests, beds and pots for builds that are already in the world. id 0 means all of them.
func (s *studio) detailsOnly(id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.world()
	if s.on || w.Queue != nil {
		return errors.New("Finish the build that's under way first.")
	}
	var boxes []Box
	for _, it := range w.Items {
		if (id == 0 || it.ID == id) && s.status(w, it) == "built" {
			boxes = append(boxes, it.Built.Box)
		}
	}
	if len(boxes) == 0 {
		return errors.New("Build it first. Its signs, chests and beds are done after that.")
	}
	_ = os.RemoveAll(s.planDir(w))
	w.Queue = makeQueue(boxes, true)
	w.Queue.At, w.Queue.Hands, w.Report = len(w.Queue.Jobs)-1, true, nil
	s.save()
	return nil
}

func (s *studio) planDir(w *World) string { return filepath.Join(s.dir, "plan-"+w.ID) }

// savedPlan is a planned part, kept on disk until the build is finished so that each part is only worked out once.
type savedPlan struct {
	Plan    *Plan
	Details []handJob
	Under   map[[3]int32]State // what each bed stands on

	v, only  *Volume // how the part is to be, and which blocks of it change if not all. Not stored
	low, top int32
}

// partOf is part with the world at hand: before anything in a part changes, what's there is kept so it can be undone.
func (s *studio) partOf(ctx context.Context, bot *Bot, w *World, q *Queue, i int) (*savedPlan, error) {
	kept := i >= len(q.Kept) || q.Kept[i]
	if !kept { // work it out afresh, to know what it changes
		_ = os.Remove(filepath.Join(s.planDir(w), fmt.Sprintf("%d.plan", i)))
	}
	p, err := s.partIn(w, q, i, func(b Box, v *Volume, low, high int32) (*Plan, *Volume, error) {
		return s.careful(ctx, bot, w, b, v, low, high, s.saved(w).Keep)
	})
	if err != nil {
		return nil, err
	}
	if !kept {
		if q.Set != "" {
			if err := s.keepPiece(ctx, bot, w, q, i, p); err != nil {
				return nil, err
			}
		}
		s.mu.Lock()
		q.Kept[i] = true
		s.save()
		s.mu.Unlock()
		if len(q.Parts) > 1 {
			s.phase("Working out section %d of %d", i+1, len(q.Parts))
		}
	}
	p.v, p.only = nil, nil
	return p, nil
}

func (s *studio) part(w *World, q *Queue, i int) (*savedPlan, error) { return s.partIn(w, q, i, nil) }

func (s *studio) partIn(w *World, q *Queue, i int, care func(b Box, v *Volume, low, high int32) (*Plan, *Volume, error)) (*savedPlan, error) {
	dir := s.planDir(w)
	file := filepath.Join(dir, fmt.Sprintf("%d.plan", i))
	if f, err := os.Open(file); err == nil {
		defer f.Close()
		var p savedPlan
		if z, err := gzip.NewReader(f); err == nil && gob.NewDecoder(z).Decode(&p) == nil && p.Plan != nil {
			return &p, nil
		}
	}
	ring := i < len(q.Ring) && q.Ring[i]
	var v *Volume
	var around *Plan
	var top int32
	var err error
	if ring {
		around, v, err = s.planRing(w, q.Parts[i])
	} else {
		v, top, err = s.compose(w, q.Parts[i])
	}
	if err != nil {
		return nil, err
	}
	p := &savedPlan{Under: map[[3]int32]State{}}
	if !s.conf.NoDetails || q.Hands {
		p.Details = s.details(w, q.Parts[i], v)
		if ring {
			todo := s.saved(w).Todo
			p.Details = slices.DeleteFunc(p.Details, func(d handJob) bool { return todo.At(d.X, d.Y, d.Z) == 0 })
		}
		for _, d := range p.Details {
			if d.Kind == "bed" {
				p.Under[[3]int32{d.X, d.Y - 1, d.Z}] = v.States[v.At(d.X, d.Y-1, d.Z)]
			}
		}
	}
	if p.v, p.low, p.top = v, w.lowest(s, q.Parts[i]), top; q.Hands { // no blocks to put in
		p.Plan = &Plan{}
	} else if ring {
		p.Plan, p.only = around, s.saved(w).Todo
	} else if q.Care && care != nil {
		if p.Plan, p.only, err = care(q.Parts[i], v, p.low, top); err != nil {
			return nil, err
		}
		p.Details = slices.DeleteFunc(p.Details, func(d handJob) bool {
			return p.only.At(d.X, d.Y, d.Z) == 0 && !(q.Renew && d.Kind == "sign") // the words may be new, or missing
		})
	} else if p.Plan, err = s.planVolume(w, q.Parts[i], v, top, func(string) {}); err != nil { // the map can't be edited during a build, so this needs no lock
		return nil, err
	}
	var z [3]int
	for _, st := range p.Plan.Steps {
		z[st.Pass] += len(st.Ops)
	}
	s.mu.Lock()
	q.Sizes[i] = z
	s.mu.Unlock()
	_ = os.MkdirAll(dir, 0o755)
	if f, err := os.Create(file + ".tmp"); err == nil {
		g, _ := gzip.NewWriterLevel(f, gzip.BestSpeed)
		err = gob.NewEncoder(g).Encode(p)
		if e := g.Close(); err == nil {
			err = e
		}
		if e := f.Close(); err == nil && e == nil {
			_ = os.Rename(file+".tmp", file)
		}
	}
	if len(q.Parts) > 1 {
		debug.FreeOSMemory()
	}
	return p, nil
}

// runDetails finishes signs, chests, beds and pots in everything that was just built, apart from what tend has done.
func (s *studio) runDetails(ctx context.Context, bot *Bot, w *World, q *Queue) error {
	if s.conf.NoDetails && !q.Hands { // switched off since the build was planned
		return nil
	}
	var parts []int
	for i := range q.Parts {
		if i >= len(q.Tended) || !q.Tended[i] {
			parts = append(parts, i)
		}
	}
	var err error
	for n, i := range parts {
		if len(parts) > 3 {
			s.phase("Looking for signs, chests, beds and plants, section %d of %d", n+1, len(parts))
		}
		var r *Report
		r, err = s.doDetails(ctx, bot, w, q, i)
		s.mu.Lock()
		if ctx.Err() == nil && r != nil {
			w.Report = w.Report.plus(r)
		}
		if err == nil {
			q.tended(i)
			s.save()
		}
		s.mu.Unlock()
		if err != nil {
			break
		}
	}
	if err != nil && ctx.Err() == nil && bot.Err() != nil {
		// Every block is in, so a dropped connection here only costs the details. The build still counts as finished.
		s.mu.Lock()
		if w.Report == nil {
			w.Report = &Report{}
		}
		w.Report.Why = "the console dropped Brickie partway through"
		s.mu.Unlock()
		err = nil
	} else if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	done := bot.Err() == nil && !w.Report.left()
	for _, it := range w.Items {
		for _, b := range q.Parts {
			if it.box().hits(b) {
				it.Tidy = done
			}
		}
	}
	return err
}

// tend does the signs, chests, beds and pots of one part as soon as its last block is in, so that they don't wait for the
// end of a long build.
func (s *studio) tend(ctx context.Context, bot *Bot, w *World, q *Queue, i int) error {
	if s.conf.NoDetails || q.Late || i < len(q.Tended) && q.Tended[i] || len(q.Parts) == 1 {
		return nil
	}
	done, err := s.doDetails(ctx, bot, w, q, i)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		if ctx.Err() == nil && bot.Err() != nil { // whatever it was, it mustn't stop the blocks going in next time
			q.Late = true
		}
		s.save()
		return err
	}
	if done != nil {
		w.Report = w.Report.plus(done)
	}
	q.tended(i)
	s.save()
	return nil
}

func (q *Queue) tended(i int) {
	for len(q.Tended) < len(q.Parts) {
		q.Tended = append(q.Tended, false)
	}
	q.Tended[i] = true
}

func (s *studio) doDetails(ctx context.Context, bot *Bot, w *World, q *Queue, i int) (*Report, error) {
	p, err := s.part(w, q, i)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	sofar := Report{}
	if w.Report != nil {
		sofar = *w.Report
	}
	s.mu.Unlock()
	jobs, under, passed := []handJob{}, p.Under, &Report{}
	for _, j := range p.Details { // what clearly doesn't work on this console isn't tried over and over
		switch {
		case j.Kind == "sign" && sofar.Signs >= 4 && sofar.SignsDone == 0:
			passed.Signs++
		case j.Kind == "bed" && sofar.Beds >= 4 && sofar.BedsDone == 0:
			passed.Beds++
		case j.Kind == "pot" && sofar.Pots >= 4 && sofar.PotsDone == 0:
			passed.Pots++
		default:
			jobs = append(jobs, j)
		}
	}
	if len(p.Details) == 0 {
		return nil, nil
	}
	if len(jobs) == 0 {
		return passed, nil
	}
	names := map[string]bool{}
	for _, i := range bot.conn.GameData().Items {
		names[i.Name] = true
	}
	r, err := finishing(ctx, bot, names, jobs, func(x, y, z int32) State { return under[[3]int32{x, y, z}] }, func() *hands { return useHands(bot) }, s.phase, q.Hands)
	return passed.plus(r), err
}

// pace is the wait between steps for consoles that need it. Xbox runs exactly as before.
func (s *studio) pace() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gentle() {
		return 12 * time.Millisecond
	}
	return 0
}

func (s *studio) gentle() bool {
	if s.conf.Gentle != nil {
		return *s.conf.Gentle
	}
	return s.conf.Console == "switch"
}

// occupied compares the space just above the ground with empty sky. If they differ, something is standing there.
// Any answer other than a plain yes or no counts as clear, so an odd reply never blocks a build.
func (s *studio) occupied(ctx context.Context, bot *Bot, n *Snap, known []Box, ground int32) (bool, error) {
	b := n.Box
	h, first := max(3, min(24, b.Top-ground)), int32(1)
	s.mu.Lock()
	snowy := s.world().Kind == "grass"
	s.mu.Unlock()
	if snowy { // a Snowy Kingdom has patches of snow lying on its grass
		first = 2
	}
	defer func() { _, _ = bot.Do(ctx, "/tickingarea remove mapdrop", 3*time.Second) }()
	// Big ground is asked about in bigger squares, as each one takes a moment to load. The game compares up to 524,288 blocks at once.
	step := int32(regionSize)
	if b.X2-b.X1 >= 2*regionSize || b.Z2-b.Z1 >= 2*regionSize {
		step = 2 * regionSize
	}
	cut := func(b Box, step int32) (out []Box) {
		for x := b.X1; x <= b.X2; x += step {
			for z := b.Z1; z <= b.Z2; z += step {
				out = append(out, Box{x, z, min(b.X2, x+step-1), min(b.Z2, z+step-1), 0})
			}
		}
		return
	}
	met := func(p Box) bool {
		for _, k := range known {
			if k.hits(p) {
				return true
			}
		}
		return false
	}
	var parts []Box
	for _, p := range cut(b, step) {
		if !met(p) {
			parts = append(parts, p)
			continue
		}
		if step > regionSize {
			for _, q := range cut(p, regionSize) {
				if !met(q) {
					parts = append(parts, q)
				}
			}
		}
	}
	for i, p := range parts {
		x, z, x2, z2 := p.X1, p.Z1, p.X2, p.Z2
		if len(parts) > 6 {
			s.phase("Checking the ground is clear, %d of %d", i+1, len(parts))
		}
		_, _ = bot.Do(ctx, "/tickingarea remove mapdrop", 5*time.Second)
		_, _ = bot.Do(ctx, fmt.Sprintf("/tickingarea add %d 0 %d %d 0 %d mapdrop true", x, z, x2, z2), 5*time.Second)
		_, _ = bot.Do(ctx, fmt.Sprintf("/tp @s %d %d %d", (x+x2)/2, ground+40, (z+z2)/2), 5*time.Second)
		cmd := fmt.Sprintf("/testforblocks %d %d %d %d %d %d %d %d %d", x, ground+first, z, x2, ground+h, z2, x, 319-h, z)
		for try := time.Now(); time.Since(try) < 20*time.Second; {
			r, err := bot.Do(ctx, cmd, 10*time.Second)
			if errors.Is(err, errNoReply) {
				break
			}
			if err != nil {
				return false, err
			}
			if strings.HasSuffix(r.message, "compare.failed") {
				return true, nil
			}
			if judge(r) != vRetry {
				break
			}
			time.Sleep(400 * time.Millisecond)
		}
	}
	return false, nil
}
