package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// Players: who's in the world, what they look like, what they're wearing and holding, and what they carry.
//
// The console sends every player's skin to everyone who joins, wherever they stand. It sends what they wear and hold,
// with the enchantments, only while they're near enough for the builder to see. It never sends what's in their backpack,
// so that has to be asked for with commands (see pockets.go).

// ench is one enchantment on something.
type ench struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Level int    `json:"lvl"`
}

// gear is one stack of something a player has.
type gear struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	N     int    `json:"n,omitempty"`
	Ench  []ench `json:"ench,omitempty"`
	Label string `json:"label,omitempty"` // a name given to it on an anvil
	Where string `json:"where,omitempty"` // which part of what they carry it's in
	Slot  int    `json:"slot"`
	Far   bool   `json:"far,omitempty"` // it was asked about from a distance, so there's no knowing if it's enchanted
	dye   uint32
}

const (
	wearHead = iota
	wearChest
	wearLegs
	wearFeet
	wearHand
	wearOff
	wearAll
)

// body is what's known about one player, by name. It outlasts them going out of sight.
type body struct {
	name     string
	host     bool
	device   int32
	skin     *protocol.Skin
	skinVer  int
	drawn    *figure // the skin, worked out for drawing
	drawnVer int
	mode     int32 // -1 if not known
	modeAt   time.Time
	level    int // -1 if not known
	wear     [wearAll]*gear
	wearVer  int
	seen     time.Time // when what they wear was last told
	dressed  time.Time // when the console last showed their armour
	slot     int       // which of the nine they're holding, -1 if not known
	health   float32
	hearts   float32 // the most they can have, 0 if health has never been told
	effects  map[int32]effect
	asked    time.Time // when their level was last asked for
	asking   bool
	place    string // which dimension, when they can't be found in the builder's own
	bag      pockets
}

type effect struct {
	level int32
	until time.Time
	ever  bool
}

// bodies is kept apart from the rest of live, as drawing a skin takes a moment and mustn't hold up the game.
type bodies struct {
	mu     sync.Mutex
	by     map[string]*body
	items  map[int32]string // the game's numbers for items
	away   sync.Mutex       // held while the builder is visiting a player
	outfit []string         // everything that can be worn, once that's been worked out
	many   int              // whether the console can be asked about several things at once: 1 yes, 2 no, 0 not known
	look   string           // how the last finished look in a bag went
	lookAt time.Time
	told   map[string]bool // kinds of reply that are in the report already
}

func (b *bodies) get(name string) *body {
	if b.by == nil {
		b.by = map[string]*body{}
	}
	p := b.by[name]
	if p == nil {
		p = &body{name: name, mode: -1, level: -1, slot: -1, effects: map[int32]effect{}}
		b.by[name] = p
	}
	return p
}

var enchantIDs = strings.Fields(`protection fire_protection feather_falling blast_protection projectile_protection thorns respiration depth_strider aqua_affinity sharpness smite bane_of_arthropods knockback
	fire_aspect looting efficiency silk_touch unbreaking fortune power punch flame infinity luck_of_the_sea lure frost_walker mending binding vanishing impaling riptide loyalty channeling multishot piercing
	quick_charge soul_speed swift_sneak wind_burst density breach lunge`)

// gearOf reads a stack the console showed the builder. It gives nil for an empty hand.
func (l *live) gearOf(i protocol.ItemInstance) *gear {
	s := i.Stack
	if s.NetworkID == 0 || s.Count == 0 {
		return nil
	}
	if l.folk.items == nil {
		l.folk.items = map[int32]string{}
		for _, e := range l.conn.GameData().Items {
			l.folk.items[int32(e.RuntimeID)] = strings.TrimPrefix(e.Name, "minecraft:")
		}
	}
	id := l.folk.items[s.NetworkID]
	if id == "" || id == "air" {
		return nil
	}
	id = strings.TrimPrefix(id, "item.")
	g := &gear{ID: id, Name: title(id), N: int(s.Count), Slot: -1}
	list, _ := s.NBTData["ench"].([]any)
	for _, x := range list {
		m, _ := x.(map[string]any)
		n, lv := asInt(m["id"]), asInt(m["lvl"])
		if n >= 0 && int(n) < len(enchantIDs) && lv > 0 {
			e := enchantIDs[n]
			g.Ench = append(g.Ench, ench{e, title(e), int(lv)})
		}
	}
	if d, ok := s.NBTData["display"].(map[string]any); ok {
		if n, ok := d["Name"].(string); ok {
			g.Label = noMarks(n)
		}
	}
	if c, ok := s.NBTData["customColor"]; ok {
		g.dye = uint32(asInt(c)) | 0xff000000
	}
	return g
}

// noMarks takes the colour marks out of a name.
func noMarks(s string) string {
	var b strings.Builder
	skip := false
	for _, r := range s {
		switch {
		case skip:
			skip = false
		case r == '§':
			skip = true
		case r >= ' ':
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// meet is shown the same packets as see, for what they say about players.
func (l *live) meet(pk packet.Packet) {
	defer func() { // as in see, nothing the console sends may cost the connection
		if r := recover(); r != nil {
			joinTrace.see(fmt.Sprintf("couldn't read a %T: %v", pk, r))
		}
	}()
	named := func(rid uint64) string {
		l.mu.Lock()
		defer l.mu.Unlock()
		if p := l.people[rid]; p != nil {
			return p.Name
		}
		return ""
	}
	f := &l.folk
	switch k := pk.(type) {
	case *packet.PlayerList:
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, e := range k.Entries {
			if e.ActionType != protocol.PlayerListActionAdd || e.Username == "" {
				continue
			}
			p := f.get(e.Username)
			p.host, p.device = e.Host, e.BuildPlatform
			if len(e.Skin.SkinData) > 0 {
				sk := e.Skin
				p.skin, p.skinVer = &sk, p.skinVer+1
			}
		}
	case *packet.PlayerSkin:
		l.mu.Lock()
		n := l.names[l.ids[k.UUID]]
		l.mu.Unlock()
		if n == "" || len(k.Skin.SkinData) == 0 {
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		p, sk := f.get(n), k.Skin
		p.skin, p.skinVer = &sk, p.skinVer+1
	case *packet.AddPlayer:
		f.mu.Lock()
		defer f.mu.Unlock()
		p := f.get(k.Username)
		p.mode, p.modeAt, p.seen = k.GameType, time.Now(), time.Now()
		p.wear[wearHand] = l.gearOf(k.HeldItem)
		p.wearVer++
	case *packet.MobArmourEquipment:
		if n := named(k.EntityRuntimeID); n != "" {
			f.mu.Lock()
			defer f.mu.Unlock()
			p := f.get(n)
			p.wear[wearHead], p.wear[wearChest], p.wear[wearLegs], p.wear[wearFeet] = l.gearOf(k.Helmet), l.gearOf(k.Chestplate), l.gearOf(k.Leggings), l.gearOf(k.Boots)
			p.seen, p.dressed = time.Now(), time.Now()
			p.wearVer++
		}
	case *packet.MobEquipment:
		if n := named(k.EntityRuntimeID); n != "" {
			f.mu.Lock()
			defer f.mu.Unlock()
			p := f.get(n)
			if k.WindowID == protocol.WindowIDOffHand {
				p.wear[wearOff] = l.gearOf(k.NewItem)
			} else {
				p.wear[wearHand] = l.gearOf(k.NewItem)
				if k.HotBarSlot < 9 {
					p.slot = int(k.HotBarSlot)
				}
			}
			p.seen = time.Now()
			p.wearVer++
		}
	case *packet.UpdatePlayerGameType:
		l.mu.Lock()
		n := l.names[k.PlayerUniqueID]
		l.mu.Unlock()
		if n != "" {
			f.mu.Lock()
			defer f.mu.Unlock()
			p := f.get(n)
			p.mode, p.modeAt = k.GameType, time.Now()
		}
	case *packet.UpdateAttributes:
		if n := named(k.EntityRuntimeID); n != "" {
			f.mu.Lock()
			defer f.mu.Unlock()
			p := f.get(n)
			for _, a := range k.Attributes {
				switch a.Name {
				case "minecraft:health":
					p.health, p.hearts = a.Value, a.Max
				case "minecraft:player.level":
					p.level = int(a.Value)
				}
			}
		}
	case *packet.MobEffect:
		if n := named(k.EntityRuntimeID); n != "" {
			f.mu.Lock()
			defer f.mu.Unlock()
			p := f.get(n)
			if k.Operation == packet.MobEffectRemove {
				delete(p.effects, k.EffectType)
			} else {
				p.effects[k.EffectType] = effect{k.Amplifier + 1, time.Now().Add(time.Duration(k.Duration) * 50 * time.Millisecond), k.Duration < 0}
			}
		}
	}
}

var modeNames = map[int32]string{0: "Survival", 1: "Creative", 2: "Adventure", 5: "Default", 6: "Spectator"}

var deviceNames = map[int32]string{1: "Android", 2: "iPhone or iPad", 3: "Mac", 4: "Fire tablet", 7: "Windows", 8: "Windows", 11: "PlayStation", 12: "Switch", 13: "Xbox", 15: "Linux"}

var effectNames = map[int32]string{1: "speed", 2: "slowness", 3: "haste", 4: "mining_fatigue", 5: "strength", 8: "jump_boost", 9: "nausea", 10: "regeneration", 11: "resistance", 12: "fire_resistance", 13: "water_breathing", 14: "invisibility",
	15: "blindness", 16: "night_vision", 17: "hunger", 18: "weakness", 19: "poison", 20: "wither", 21: "health_boost", 22: "absorption", 24: "levitation", 25: "fatal_poison", 26: "conduit_power", 27: "slow_falling", 28: "bad_omen", 29: "village_hero", 30: "darkness"}

// roster is what the Players screen lists. name picks out one, with everything known about them.
func (l *live) roster(name string) []map[string]any {
	l.mu.Lock()
	l.looked = time.Now()
	who, near := l.whereabouts(), map[string]bool{}
	for _, p := range l.people {
		near[p.Name] = true
	}
	l.mu.Unlock()
	f := &l.folk
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []map[string]any{}
	for _, w := range who {
		if name != "" && w.Name != name {
			continue
		}
		p := f.get(w.Name)
		m := map[string]any{"name": p.name, "host": p.host, "near": near[p.name], "ver": p.skinVer, "gear": p.wearVer, "on": deviceNames[p.device]}
		if !w.at.IsZero() {
			m["pos"] = floor3(w.Pos)
			if time.Since(w.at) > staleAfter {
				m["old"] = true
			}
		}
		if p.place != "" {
			m["place"] = p.place
		}
		if t := modeNames[p.mode]; t != "" {
			m["mode"] = t
		}
		if p.level >= 0 {
			m["level"] = p.level
		}
		wear := [wearAll]*gear{}
		if !p.seen.IsZero() {
			wear = p.wear
			m["told"] = true
		}
		m["wear"] = wear
		if name != "" {
			if p.hearts > 0 {
				m["health"], m["hearts"] = p.health, p.hearts
			}
			fx := []map[string]any{}
			for id, e := range p.effects {
				if n := effectNames[id]; n != "" && (e.ever || time.Now().Before(e.until)) {
					fx = append(fx, map[string]any{"name": title(n), "level": e.level})
				}
			}
			sort.Slice(fx, func(i, j int) bool { return fx[i]["name"].(string) < fx[j]["name"].(string) })
			m["effects"], m["slot"], m["bag"] = fx, p.slot, p.bag.view()
		}
		out = append(out, m)
	}
	return out
}

// learn asks the game for what it doesn't send: each player's level, their mode if it isn't known, and which dimension
// they're in if they can't be found. It's asked while someone has the Players screen open.
func (s *studio) learn() {
	a := s.a
	a.mu.Lock()
	bot, busy := a.bot, a.running || a.busy != ""
	a.mu.Unlock()
	if bot == nil || bot.Err() != nil || busy {
		return
	}
	l := bot.live
	type want struct {
		name       string
		mode, seek bool
		far        bool
	}
	var l2 []want
	l.mu.Lock()
	who := l.whereabouts()
	near := map[string]bool{}
	for _, p := range l.people {
		near[p.Name] = true
	}
	l.mu.Unlock()
	l.folk.mu.Lock()
	for _, w := range who {
		p := l.folk.get(w.Name)
		if p.asking || time.Since(p.asked) < 12*time.Second {
			continue
		}
		p.asking = true
		l2 = append(l2, want{w.Name, p.mode < 0 || time.Since(p.modeAt) > 30*time.Second, w.at.IsZero() || time.Since(w.at) > staleAfter, !near[w.Name]})
	}
	l.folk.mu.Unlock()
	for _, w := range l2 {
		go func() {
			ctx, stop := context.WithTimeout(bot.ctx, 20*time.Second)
			defer stop()
			q := &asker{bot: bot, name: w.name}
			lv, lok := q.level(ctx)
			mode, place := int32(-1), ""
			if w.mode {
				r, err := q.all(ctx, []string{"m=survival", "m=creative", "m=adventure", "m=spectator"})
				if i := slices.Index(r, 1); err == nil && i >= 0 {
					mode = []int32{0, 1, 2, 6}[i]
				}
			}
			if w.seek {
				place = q.dimension(ctx)
			}
			var on *outfit
			if w.far && lok { // the console doesn't show what they wear, so ask
				on = l.wornBy(ctx, q)
			}
			l.folk.mu.Lock()
			p := l.folk.get(w.name)
			if on != nil {
				p.wearing(on, false)
			}
			p.asking, p.asked = false, time.Now()
			if lok {
				p.level = lv
			}
			if mode >= 0 {
				p.mode, p.modeAt = mode, time.Now()
			}
			p.place = place
			l.folk.mu.Unlock()
		}()
	}
}

// playersGet answers the Players screen: the list, one player, their picture, and pictures of things.
func (s *studio) playersGet(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	l := s.a.land()
	send := func(img image.Image, err error) {
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=86400")
		_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(w, img)
	}
	switch r.URL.Path {
	case "/w/icon.png":
		send(iconOf(q.Get("id")), nil)
	case "/w/players":
		if l == nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"joined": false})
			return
		}
		s.mu.Lock()
		s.lost = false
		s.mu.Unlock()
		go s.learn()
		_ = json.NewEncoder(w).Encode(map[string]any{"joined": true, "players": l.roster(q.Get("name"))})
	case "/w/player/fits":
		_ = json.NewEncoder(w).Encode(fitting(q.Get("id")))
	default:
		if l == nil {
			http.NotFound(w, r)
			return
		}
		f, wear := l.figure(q.Get("name"))
		switch r.URL.Path {
		case "/w/player/face.png":
			send(f.face(), nil)
		case "/w/player/skin.png":
			_, img := f.dressed(wear)
			send(img, nil)
		case "/w/player/shape":
			sh, _ := f.dressed(wear)
			_ = json.NewEncoder(w).Encode(sh)
		default:
			http.NotFound(w, r)
		}
	}
}

// figure gives a player's skin worked out for drawing, and what they have on.
func (l *live) figure(name string) (*figure, [wearAll]*gear) {
	l.folk.mu.Lock()
	p := l.folk.get(name)
	f, sk, ver, wear := p.drawn, p.skin, p.skinVer, p.wear
	if f != nil && p.drawnVer != ver {
		f = nil
	}
	l.folk.mu.Unlock()
	if f == nil {
		f = figureOf(sk, name)
		l.folk.mu.Lock()
		p.drawn, p.drawnVer = f, ver
		l.folk.mu.Unlock()
	}
	return f, wear
}

func (s *studio) playersPost(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Do, Name string
		Ender    bool
		Item     string
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&q)
	if err == nil {
		switch q.Do {
		case "bag":
			err = s.lookIn(q.Name, q.Ender, q.Item)
		default:
			err = errors.New("MapDrop doesn't know how to do that.")
		}
	}
	v := map[string]any{}
	if err != nil {
		v["error"] = friendly(err)
	}
	_ = json.NewEncoder(w).Encode(v)
}

// wornBy asks what a player out of sight has on, apart from what's in their hand. It gives nil if the console won't say.
func (l *live) wornBy(ctx context.Context, q *asker) *outfit {
	l.folk.mu.Lock()
	ids, many := l.folk.outfit, l.folk.many
	l.folk.mu.Unlock()
	if ids == nil {
		all := l.itemIDs()
		for i := range wornAt {
			ids = append(ids, wearable(all, i)...)
		}
	}
	if many == 0 {
		r, err := q.all(ctx, manyTest)
		if err != nil || r[1] < 0 {
			return nil
		}
		if many = 2; canMany(r) {
			many = 1
		}
	}
	l.folk.mu.Lock()
	l.folk.outfit, l.folk.many = ids, many
	l.folk.mu.Unlock()
	o, err := q.armour(ctx, ids, many == 1, func(string, int) {})
	if err != nil {
		return nil
	}
	return &o
}
