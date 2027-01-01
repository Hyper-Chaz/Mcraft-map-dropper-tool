package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Everything the World, Library and Design screens ask for. The original one-map screen has its own code in main.go.

// Entry is a map or design kept in the library.
type Entry struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"` // map or design
	W      int32  `json:"w"`
	H      int32  `json:"h"`
	D      int32  `json:"d"`
	Ground int32  `json:"ground"`
	From   string `json:"from,omitempty"` // Bedrock or Java
	Area   *Area  `json:"area,omitempty"` // which part of a bigger map this is
	Added  int64  `json:"added"`
	Big    bool   `json:"big,omitempty"`   // kept in tiles
	Has    string `json:"has,omitempty"`   // signs, chests and so on, in words
	Merge  bool   `json:"merge,omitempty"` // put together from two others, which can be changed or undone
}

func openStudio(a *app) *studio {
	s := &studio{a: a, dir: filepath.Join(a.dir, "studio"), deeps: map[string]*depths{}}
	_ = os.MkdirAll(filepath.Join(s.dir, "lib"), 0o755)
	s.readFiles()
	s.tidyUpdates()
	go s.loadDraft()
	return s
}

// readFiles opens everything that's kept on the phone.
func (s *studio) readFiles() {
	read := func(n string, v any) {
		if b, err := os.ReadFile(filepath.Join(s.dir, n)); err == nil {
			_ = json.Unmarshal(b, v)
		}
	}
	var w struct {
		Cur    string
		Worlds []*World
	}
	read("worlds.json", &w)
	s.W, s.Cur = w.Worlds, w.Cur
	for _, w := range s.W { // big builds had straight edges before 0.15, and one that's already up stays as it is
		for _, it := range w.Items {
			if it.Fit > 0 && it.Built != nil && !it.Built.Fit && it.pieced() {
				it.Fit = -1
			}
		}
	}
	read("library.json", &s.lib)
	for _, e := range s.lib { // an older version that saved the library won't have kept this
		_, err := os.Stat(s.recipeFile(e.ID))
		e.Merge = err == nil
	}
	read("config.json", &s.conf)
	if s.conf.Console == "" {
		s.conf.Console = "xbox"
	}
	s.noteKinds()
	s.loadShots()
}

func (s *studio) saveConf() { _ = writeJSON(filepath.Join(s.dir, "config.json"), s.conf) }
func (s *studio) saveLib() {
	_ = writeJSON(filepath.Join(s.dir, "library.json"), s.lib)
	s.noteKinds()
}

func (s *studio) loadEntry(src Source) (*Model, error) {
	if strings.ContainsAny(src.ID, `/\.`) {
		return nil, errors.New("that isn't in the library")
	}
	if t, err := openTiles(filepath.Join(s.dir, "lib", src.ID)); err == nil { // a big map, kept in tiles
		return t.model(), nil
	}
	m, err := loadModel(filepath.Join(s.dir, "lib", src.ID+".vol"))
	if err != nil {
		return nil, errors.New("its file is missing from the library")
	}
	return m, nil
}

func (s *studio) entry(id string) *Entry {
	for _, e := range s.lib {
		if e.ID == id {
			return e
		}
	}
	return nil
}

// keep adds a model to the library.
func (s *studio) keep(m *Model, kind, from string, area *Area) (*Entry, error) {
	e := &Entry{ID: newID(), Name: m.Name, Kind: kind, W: m.W, H: m.H, D: m.D, Ground: m.Ground, From: from, Area: area, Added: time.Now().Unix(), Has: hasWords(tally(m.Extras))}
	if err := m.save(filepath.Join(s.dir, "lib", e.ID+".vol")); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.lib = append([]*Entry{e}, s.lib...)
	s.saveLib()
	s.mu.Unlock()
	return e, nil
}

const incoming = "incoming.bin"

// importMap reads a downloaded map into the library.
func (s *studio) importMap(name string, area Area, replace string) error {
	file := filepath.Join(s.a.dir, incoming)
	work := filepath.Join(s.a.dir, "work")
	_ = os.RemoveAll(work)
	if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(work)
	id := newID()
	dir := filepath.Join(s.dir, "lib", id)
	m, big, from, ar, err := readMap(file, name, work, dir, area, s.a.say)
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	s.a.say("Saving it to your library")
	var e *Entry
	if big != nil {
		e = &Entry{ID: id, Name: big.Name, Kind: "map", W: big.W, H: big.H, D: big.D, Ground: big.Ground, From: from, Area: ar, Added: time.Now().Unix(), Big: true, Has: hasWords(big.Has)}
		s.mu.Lock()
		s.lib = append([]*Entry{e}, s.lib...)
		s.saveLib()
		s.mu.Unlock()
	} else {
		if m.Name == "" {
			m.Name = strings.TrimSuffix(name, filepath.Ext(name))
		}
		if e, err = s.keep(m, "map", from, ar); err != nil {
			return err
		}
	}
	s.a.say("Working out where its ground is")
	if d, err := s.depthsFor(e.ID); err == nil {
		if g, _ := d.ground(); g != e.Ground {
			if err := s.setGround(e.ID, g); err != nil {
				return err
			}
		}
	}
	s.mu.Lock()
	s.last, s.lastName = e.ID, name
	s.mu.Unlock()
	if replace != "" {
		s.mu.Lock()
		used := false // if the first version is on a map, it stays in the library too
		for _, m := range s.W {
			for _, it := range m.Items {
				used = used || it.Src.Kind == "lib" && it.Src.ID == replace
			}
		}
		if !used {
			s.drop(replace)
		}
		s.mu.Unlock()
	}
	return nil
}

func (s *studio) drop(id string) {
	for i, e := range s.lib {
		if e.ID == id {
			s.lib = append(s.lib[:i], s.lib[i+1:]...)
			_ = os.Remove(filepath.Join(s.dir, "lib", id+".vol"))
			_ = os.RemoveAll(filepath.Join(s.dir, "lib", id))
			_ = os.Remove(filepath.Join(s.dir, "lib", id+".json"))
			_ = os.Remove(s.deepFile(id))
			_ = os.Remove(s.recipeFile(id))
			s.cache.forget(id)
			s.drawn.forget(id)
			break
		}
	}
	s.saveLib()
}

func (s *studio) state() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.world()
	s.unhush()
	type item struct {
		*Item
		Status string `json:"status"`
		Y      int32  `json:"y"`
		Cut    int32  `json:"cut"` // layers that fall below the bottom of the world
		Can    bool   `json:"can"` // it could be blended into the land
		Fix    bool   `json:"fix"` // its open spaces below ground were filled in, or left out
	}
	items := []item{}
	for _, it := range w.layered() {
		i := item{Item: it, Status: s.status(w, it), Y: s.level(w, it), Can: it.canFit()}
		if it.Src.digs() {
			i.Cut = max(0, it.Src.Down-(i.Y-w.floor()))
		} else if w.Flat && !it.Terrain {
			i.Cut = max(0, w.deepest(it)-1-(i.Y-it.Base)) // in a Classic Flat world the bottom layer is bedrock either way
		}
		if it.Src.Kind == "lib" && it.Src.Down == 0 && it.Built != nil { // from before MapDrop dug anything out
			if d := s.knownDepths(it.Src.ID); d != nil {
				_, deep := d.need(it.Base)
				i.Fix = d.blocked(it.Base, max(2, min(deep, i.Y-w.floor()))) > 0
			}
		}
		items = append(items, i)
	}
	worlds := []map[string]any{}
	for _, x := range s.W {
		worlds = append(worlds, map[string]any{"id": x.ID, "name": x.Name, "items": len(x.Items)})
	}
	todo := s.pending(w)
	dirty := len(todo)
	out := map[string]any{
		"world":  map[string]any{"id": w.ID, "name": w.Name, "host": w.Host, "flat": w.Flat, "ground": w.Ground, "deep": w.Kind != "" || !w.Flat, "room": w.room(), "items": items, "gone": len(w.Gone), "dirty": dirty, "todo": todo, "lines": w.waiting(), "paused": w.Queue != nil && !s.on},
		"worlds": worlds, "library": append([]*Entry{}, s.lib...), "on": s.on, "progress": s.prog, "finished": s.done == w.ID, "ask": s.ask, "chests": s.chests, "kept": s.kept, "fresh": s.fresh, "sunk": s.sunk, "wary": s.wary, "twin": s.twin, "short": s.short, "clash": s.clashed, "steep": s.slope, "last": s.last,
		"details": !s.conf.NoDetails, "report": w.Report.words(), "owed": w.Report.left(), "console": s.conf.console(), "gentle": s.gentle(),
	}
	if q := w.Queue; q != nil {
		out["part"] = map[string]any{"of": len(q.Parts), "share": q.share(), "steps": q.stepsAll(), "details": q.details()}
	}
	ai := map[string]any{"on": s.ai.On, "chars": s.ai.Chars, "parts": s.ai.Parts, "think": s.ai.Think, "error": s.ai.Err, "ver": s.ai.Ver, "prompt": s.ai.Prompt, "provider": s.conf.AI.Provider, "model": s.conf.AI.Models[s.conf.AI.Provider], "url": s.conf.AI.URL}
	if s.ai.On {
		ai["secs"] = int(time.Since(s.ai.Start).Seconds())
	}
	keys := map[string]string{}
	for p, k := range s.conf.AI.Keys { // never hand the key itself back
		if k != "" {
			keys[p] = "ends in " + k[max(0, len(k)-4):]
		}
	}
	ai["keys"] = keys
	sv := []map[string]string{}
	for _, x := range aiServices {
		sv = append(sv, map[string]string{"id": x.ID, "name": x.Name, "keys": x.Keys})
	}
	ai["services"] = sv
	if d := s.draft; d != nil {
		sw := []string{}
		for a, b := range d.M.Swaps {
			sw = append(sw, a+" became "+b)
		}
		sort.Strings(sw)
		ai["draft"] = map[string]any{"name": d.D.Name, "about": d.D.About, "parts": len(d.D.Parts), "w": d.M.W, "h": d.M.H, "d": d.M.D, "notes": d.M.Notes, "swaps": sw, "asks": d.Asks, "entry": d.Entry, "partial": d.Partial}
	}
	out["ai"] = ai
	out["liveOn"] = !s.conf.NoLive
	out["me"] = s.conf.Me
	out["news"], out["noNews"], out["backed"] = s.news(), s.conf.NoNews, s.conf.Backed
	_, err := os.Stat(filepath.Join(s.beforeDir(), "worlds.json"))
	out["dropped"] = s.lost
	out["swap"] = err == nil // what was here before a backup was put back is still kept
	saves, both := s.shotList()
	undos, redos := []*Shot{}, []*Shot{}
	for _, x := range both {
		if x.redo() {
			redos = append(redos, x)
		} else {
			undos = append(undos, x)
		}
	}
	out["job"], out["did"], out["saves"], out["undos"], out["redos"], out["places"] = s.jobName, s.did, saves, undos, redos, append([]Place{}, w.Places...)
	if l := s.a.land(); l != nil && !s.conf.NoLive {
		out["live"] = l.state()
	}
	return out
}

// liveOn says whether the map shows the player's own world.
func (s *studio) liveOn() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.conf.NoLive
}

func readSource(r *http.Request) (Source, error) {
	var src Source
	err := json.Unmarshal([]byte(r.URL.Query().Get("src")), &src)
	return src, err
}

// get answers the pictures and lists. It reports false for paths it doesn't know.
func (s *studio) get(w http.ResponseWriter, r *http.Request) bool {
	q := r.URL.Query()
	switch r.URL.Path {
	case "/w/state":
		_ = json.NewEncoder(w).Encode(s.state())
	case "/w/where": // where everyone is, and nothing else
		v := map[string]any{}
		if l := s.a.land(); l != nil && s.liveOn() {
			v = l.pins()
		}
		_ = json.NewEncoder(w).Encode(v)
	case "/w/catalog":
		_ = json.NewEncoder(w).Encode(map[string]any{"presets": presets, "biomes": biomeList(), "version": version})
	case "/w/scene", "/w/tile", "/w/footing", "/w/top.png", "/w/close.png", "/w/pick", "/w/at", "/w/layer.png", "/w/materials", "/w/estimate", "/w/deep", "/w/slice.png":
		s.look(w, r)
	case "/w/ai/prompt":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		s.mu.Lock()
		talk, _ := s.talk(q.Get("ask"), q.Get("refine") != "")
		s.mu.Unlock()
		_, _ = io.WriteString(w, aiGuide())
		for _, t := range talk {
			if t.Role == "ai" {
				_, _ = io.WriteString(w, "\n\n# The design so far\n"+t.Text)
			} else {
				_, _ = io.WriteString(w, "\n\n# Request\n"+t.Text)
			}
		}
	case "/w/cmd/lists", "/w/cmd/live", "/w/cmd/hint":
		s.commandsGet(w, r)
	case "/w/players", "/w/icon.png", "/w/player/fits", "/w/player/face.png", "/w/player/skin.png", "/w/player/shape":
		s.playersGet(w, r)
	case "/w/incoming": // the file that was picked, for the page to open itself
		http.ServeFile(w, r, filepath.Join(s.a.dir, incoming))
	case "/w/blocks":
		_ = json.NewEncoder(w).Encode(blockList())
	case "/w/file":
		name := filepath.Base(q.Get("name"))
		if !strings.HasPrefix(name, "export-") {
			http.NotFound(w, r)
			return true
		}
		w.Header().Set("Content-Disposition", "attachment")
		http.ServeFile(w, r, filepath.Join(s.a.dir, name))
	default:
		return false
	}
	return true
}

func biomeList() (l []map[string]any) {
	for _, b := range biomes {
		m := map[string]any{"id": b.ID, "name": b.Name, "max": maxBiome}
		if b.wild != nil {
			m["about"], m["max"] = b.wild.about, maxWild
		}
		l = append(l, m)
	}
	return
}

// subject finds what a picture is of: the current design, the whole map, one build on it, or something in the library.
// off is where its corner is in the Minecraft world, when it has a place there.
func (s *studio) subject(r *http.Request) (m *Model, grass bool, off *[3]int32, err error) {
	q := r.URL.Query()
	switch {
	case q.Get("draft") != "":
		s.mu.Lock()
		if s.draft != nil {
			m = s.draft.M
		}
		s.mu.Unlock()
		if m == nil {
			err = errors.New("There's no design to show.")
		}
		return m, true, nil, err
	case q.Get("draw") != "":
		m, off, err = s.sketched(q.Get("draw"), q.Get("bare") != "")
		return m, false, off, err
	case q.Get("merge") != "":
		m, off, err = s.joined(q.Get("merge"), q.Get("bare") != "")
		return m, false, off, err
	case q.Get("live") != "":
		l := s.a.land()
		if l == nil {
			return nil, false, nil, errors.New("Join your world to see it here.")
		}
		num := func(k string) int32 { n, _ := strconv.Atoi(q.Get(k)); return int32(n) }
		ox, oz := num("ox")&^15, num("oz")&^15
		return l.model(ox, oz, num("w"), num("d")), false, &[3]int32{ox, -64, oz}, nil
	case q.Get("world") != "":
		s.mu.Lock()
		c := s.world().copyWorld()
		s.mu.Unlock()
		m, b, err := s.composite(c)
		return m, false, &[3]int32{b.X1, -64, b.Z1}, err
	case q.Get("item") != "":
		id, _ := strconv.Atoi(q.Get("item"))
		s.mu.Lock()
		w := s.world()
		it := w.item(id)
		if it == nil {
			s.mu.Unlock()
			return nil, false, nil, errors.New("That build isn't on the map any more.")
		}
		src, rot := it.Src, it.Rot
		off = &[3]int32{it.X, s.level(w, it) - it.Base, it.Z}
		s.mu.Unlock()
		m, err = s.model(src, rot)
		return m, true, off, err
	}
	src, err := readSource(r)
	if err != nil {
		return nil, false, nil, err
	}
	rot, _ := strconv.Atoi(q.Get("rot"))
	m, err = s.model(src, rot)
	return m, true, nil, err
}

// look answers everything the 3D view, the layer plans and the materials list ask.
func (s *studio) look(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	bad := func(err error) { http.Error(w, err.Error(), http.StatusUnprocessableEntity) }
	num := func(k string) int32 { n, _ := strconv.Atoi(q.Get(k)); return int32(n) }
	reply := func(v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	if r.URL.Path == "/w/deep" { // what a library map has below ground
		src, err := readSource(r)
		if err != nil || src.Kind != "lib" {
			bad(errors.New("That isn't in the library."))
			return
		}
		d, err := s.depthsFor(src.ID)
		if err != nil {
			bad(err)
			return
		}
		g, sure := d.ground()
		line := src.Line - 1
		if line < 0 {
			s.mu.Lock()
			if e := s.entry(src.ID); e != nil {
				line = e.Ground
			}
			s.mu.Unlock()
		}
		line = max(0, min(d.H-1, line))
		needs := make([]int32, d.H) // how deep it was built, for each layer that could be the ground
		for y := range needs {
			_, needs[y] = d.need(int32(y))
		}
		built, _ := d.need(line)
		low := max(0, line-max(1, needs[line]))
		reply(map[string]any{"h": d.H, "line": line, "best": g, "sure": sure, "needs": needs, "built": built, "row": d.Row[low], "col": d.Col[low]})
		return
	}
	if r.URL.Path == "/w/slice.png" {
		src, err := readSource(r)
		if err != nil {
			bad(err)
			return
		}
		rot, _ := strconv.Atoi(q.Get("rot"))
		m, err := s.model(Source{Kind: src.Kind, ID: src.ID, Size: src.Size, Style: src.Style, V: src.V, W: src.W, D: src.D, Hills: src.Hills, Seed: src.Seed, Bare: src.Bare}, rot)
		if err != nil {
			bad(err)
			return
		}
		b, err := m.slice(q.Get("along"), num("at"))
		if err != nil {
			bad(err)
			return
		}
		if o, err := s.outline(&Item{Src: Source{Kind: src.Kind, ID: src.ID}, Rot: rot}); err == nil { // how high its land ends at each side
			w.Header().Set("X-Ends", o.ends(q.Get("along"), num("at")))
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(b)
		return
	}
	if r.URL.Path == "/w/estimate" {
		src, err := readSource(r)
		if err != nil {
			bad(err)
			return
		}
		e, err := s.estimate(src)
		if err != nil {
			bad(err)
			return
		}
		reply(e)
		return
	}
	m, grass, off, err := s.subject(r)
	if err != nil {
		bad(err)
		return
	}
	found := func(f Found) {
		o := map[string]any{"name": f.Name, "id": f.ID, "x": f.X, "y": f.Y, "z": f.Z, "facts": f.Facts, "hit": f.Hit, "height": f.Y - m.Ground}
		if off != nil {
			o["world"] = [3]int32{f.X + off[0], f.Y + off[1], f.Z + off[2]}
		}
		reply(o)
	}
	// keep remembers a picture of something that never changes, such as a library map.
	keep := func(k string, f func() ([]byte, error)) ([]byte, error) {
		if q.Get("src") == "" || q.Get("draft") != "" || q.Get("world") != "" || q.Get("item") != "" || q.Get("live") != "" {
			return f()
		}
		return s.drawn.get(k+q.Get("rot")+" "+q.Get("src"), f)
	}
	switch r.URL.Path {
	case "/w/close.png":
		x, z := num("x"), num("z")
		b, err := keep(fmt.Sprint("close ", x, z, " "), func() ([]byte, error) { return m.closeup(x, z) })
		if err != nil {
			bad(err)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, max-age=86400")
		_, _ = w.Write(b)
	case "/w/scene":
		o := map[string]any{"w": m.W, "h": m.H, "d": m.D, "ground": m.Ground, "tile": tileSize, "world": off, "grass": grass}
		if q.Get("sx") != "" { // where to look first: the ground at a spot, whatever height anyone is at
			x, z := max(0, min(m.W-1, num("sx"))), max(0, min(m.D-1, num("sz")))
			y := m.topmost(x, z)
			if y == 0 {
				y = m.Ground
			}
			o["start"] = [3]int32{x, y + 1, z}
		}
		reply(o)
	case "/w/tile":
		x, z, lod := num("x"), num("z"), max(0, min(3, num("lod")))
		if x < 0 || z < 0 || x > 64 || z > 64 {
			http.NotFound(w, r)
			return
		}
		cut := num("cut")
		b, err := keep(fmt.Sprint("tile ", x, z, lod, cut, " "), func() ([]byte, error) {
			return m.tile(x*tileSize, z*tileSize, (x+1)*tileSize-1, (z+1)*tileSize-1, int(lod), grass, cut)
		})
		if err != nil {
			bad(err)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(b)
	case "/w/footing": // what somebody walking about in the picture stands on
		x, z := num("x"), num("z")
		if x < -4096 || z < -4096 || x > 8192 || z > 8192 {
			http.NotFound(w, r)
			return
		}
		l, top, err := m.footing(x, z, 32)
		if err != nil {
			bad(err)
			return
		}
		reply(map[string]any{"solid": l, "top": top})
	case "/w/top.png":
		draw := m.topImage
		if q.Get("pic") != "" && m.D <= 2 && m.V != nil { // something as thin as a picture shows nothing from above
			draw = m.frontImage
		}
		b, err := draw()
		if err != nil {
			bad(err)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, max-age=86400")
		_, _ = w.Write(b)
	case "/w/pick":
		var v [7]float64
		for i, k := range []string{"ox", "oy", "oz", "dx", "dy", "dz", "cut"} {
			if r := strings.Replace(k, "o", "r", 1); q.Get(r) != "" { // ox and oz also say where a piece of the player's world is
				k = r
			}
			v[i], _ = strconv.ParseFloat(q.Get(k), 64)
		}
		if v[6] <= 0 {
			v[6] = 1e4
		}
		found(m.pick(v[0], v[1], v[2], v[3], v[4], v[5], v[6]))
	case "/w/at":
		y := num("y")
		if q.Get("y") == "top" {
			y = m.topmost(num("x"), num("z"))
		}
		found(m.at(num("x"), y, num("z")))
	case "/w/layer.png":
		b, px, err := m.layer(max(0, min(m.H-1, num("y"))))
		if err != nil {
			bad(err)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("X-Px", strconv.Itoa(int(px)))
		_, _ = w.Write(b)
	case "/w/materials":
		l, err := m.materials()
		if err != nil {
			bad(err)
			return
		}
		all := 0
		for _, x := range l {
			all += x.Count
		}
		reply(map[string]any{"list": l, "total": all, "details": tally(m.extras(0, 0, m.W-1, m.D-1))})
	}
}

// post handles anything that changes something.
func (s *studio) post(w http.ResponseWriter, r *http.Request) error {
	decode := func(v any) error { return json.NewDecoder(io.LimitReader(r.Body, 32<<20)).Decode(v) }
	// edit makes a change to the current map, unless it's being built.
	edit := func(f func(w *World) error) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.on {
			return errors.New("Brickie is busy. Pause it before you change the map.")
		}
		m := s.world()
		s.letGo(m) // a build that's paused was planned from the map as it is now
		err := f(m)
		if err == nil {
			s.done, s.ask, s.fresh, s.sunk = "", nil, false, nil
			s.wary, s.twin, s.short, s.clashed, s.slope = nil, nil, nil, nil, nil
			s.save()
		}
		return err
	}
	switch r.URL.Path {
	case "/w/go": // move the builder, or bring a player somewhere
		var q struct {
			How, Name string
			X, Y, Z   int32
		}
		if err := decode(&q); err != nil {
			return err
		}
		return s.a.move(q.How, q.Name, q.X, q.Y, q.Z)
	case "/w/add":
		var q struct {
			Src    Source
			Name   string
			CX, CZ int32
			Rot    int
		}
		if err := decode(&q); err != nil {
			return err
		}
		if err := s.settleSource(&q.Src); err != nil {
			return err
		}
		return edit(func(m *World) error {
			it := &Item{ID: m.Next, Name: q.Name, Src: q.Src, Rot: q.Rot, Fit: 1}
			if it.Name == "" {
				it.Name = "Build"
			}
			if err := s.measure(it); err != nil {
				return err
			}
			gap := int32(4)
			if it.Terrain {
				gap = 0
			}
			it.X, it.Z = m.spot(it.W, it.D, q.CX, q.CZ, gap, it.Terrain)
			m.Next++
			m.Items = append(m.Items, it)
			s.added = it.ID
			s.sense(m, it.X+it.W/2, it.Z+it.D/2)
			s.seat(m, it, false)
			return nil
		})
	case "/w/set": // move, turn, raise, rename or swap one build
		var q struct {
			ID   int
			X, Z *int32
			Lift *int32
			Rot  *int
			Name *string
			Src  *Source
			Fit  *bool
		}
		if err := decode(&q); err != nil {
			return err
		}
		if q.X == nil && q.Z == nil && q.Lift == nil && q.Rot == nil && q.Src == nil && q.Fit == nil && q.Name != nil { // only its name
			s.mu.Lock()
			defer s.mu.Unlock()
			if it, n := s.world().item(q.ID), strings.TrimSpace(*q.Name); it != nil && n != "" {
				it.Name = n
				s.save()
			}
			return nil
		}
		return edit(func(m *World) error {
			it := m.item(q.ID)
			if it == nil {
				return errors.New("That build isn't on the map any more.")
			}
			old := *it
			if q.X != nil && q.Z != nil {
				lim := int32(30000)
				it.X, it.Z = max(-lim, min(lim, *q.X)), max(-lim, min(lim, *q.Z))
			}
			if q.Lift != nil {
				it.Lift = max(-20, min(300, *q.Lift))
			}
			if q.Name != nil && strings.TrimSpace(*q.Name) != "" {
				it.Name = strings.TrimSpace(*q.Name)
			}
			if q.Src != nil {
				it.Src = *q.Src
			}
			if q.Rot != nil {
				it.Rot = (*q.Rot%4 + 4) % 4
			}
			if q.Fit != nil {
				it.Fit = map[bool]int{true: 1, false: -1}[*q.Fit]
			} else if it.Fit == 0 && (it.X != old.X || it.Z != old.Z || it.Lift != old.Lift || it.Rot != old.Rot || it.Src != old.Src) {
				it.Fit = 1 // placed before MapDrop could blend, and now being placed again
			}
			if err := s.measure(it); err != nil {
				*it = old
				return err
			}
			if it.X != old.X || it.Z != old.Z || it.Rot != old.Rot || it.W != old.W || it.D != old.D {
				it.Meet = nil // whatever it was agreed to run into, it's somewhere else now
			}
			if q.Rot != nil && q.X == nil { // turn on the spot
				it.X += (old.W - it.W) / 2
				it.Z += (old.D - it.D) / 2
			}
			if it.X != old.X || it.Z != old.Z || it.Rot != old.Rot || it.W != old.W || it.D != old.D {
				it.unseat()
			}
			if it.At == nil {
				s.seat(m, it, false)
			}
			return nil
		})
	case "/w/steep": // build on rough ground anyway, or on the flatter spot
		var q struct {
			ID   int
			Move bool
			X, Z int32
		}
		if err := decode(&q); err != nil {
			return err
		}
		return edit(func(m *World) error { return s.settleSteep(m, q.ID, q.Move, q.X, q.Z) })
	case "/w/apart": // move a build clear of the others, or say that two are meant to meet
		var q struct {
			ID, With int
			Move     bool
		}
		if err := decode(&q); err != nil {
			return err
		}
		return edit(func(m *World) error {
			return s.settleClash(m, q.ID, q.With, q.Move)
		})
	case "/w/remove":
		var q struct{ ID int }
		if err := decode(&q); err != nil {
			return err
		}
		return edit(func(m *World) error {
			s.takeOff(m, q.ID)
			return nil
		})
	case "/w/keep": // leave something as it stands in the world, instead of the change that's waiting
		var q struct {
			ID, N  int
			Forget bool // take it off the map as well
		}
		if err := decode(&q); err != nil {
			return err
		}
		return edit(func(m *World) error {
			if q.Forget {
				s.forgetIt(m, q.ID)
				return nil
			}
			s.keepIt(m, q.ID, q.N)
			return nil
		})
	case "/w/built": // the player says it's already in the world, or wants it built again
		var q struct {
			ID    int
			Built bool
		}
		if err := decode(&q); err != nil {
			return err
		}
		return edit(func(m *World) error {
			for _, it := range m.Items {
				if it.ID == q.ID || q.ID == 0 {
					it.Partial, it.Stale = false, nil
					if it.Fit == 0 && !q.Built {
						it.Fit = 1
					}
					it.Built = s.snap(m, it)
					it.Partial = !q.Built
					it.Tidy = it.Tidy && q.Built
				}
			}
			if q.ID == 0 && !q.Built {
				m.Gone, m.Left = nil, nil
			}
			return nil
		})
	case "/w/details": // signs, chests, beds and pots for something that's already built
		var q struct{ ID int }
		if err := decode(&q); err != nil {
			return err
		}
		if err := s.detailsOnly(q.ID); err != nil {
			return err
		}
		return s.build(true, false)
	case "/w/skip": // leave the details
		s.mu.Lock()
		defer s.mu.Unlock()
		if w := s.world(); !s.on && w.Queue.details() {
			s.finish(w)
			s.prog = Progress{}
		}
		return nil
	case "/w/stop": // end a paused build where it is
		return s.stopHere()
	case "/w/restart": // build everything again from the first step
		var q struct{ Fresh bool } // in a new, empty world, rather than over what's there
		if err := decode(&q); err != nil {
			return err
		}
		return edit(func(m *World) error {
			if m.restart(q.Fresh); q.Fresh {
				_ = s.store(m.ID, nil)
			}
			s.prog = Progress{}
			_ = os.RemoveAll(s.planDir(m))
			return nil
		})
	case "/w/world":
		var q struct {
			Do, ID, Name string
			Flat         *bool
			Ground       *int32
		}
		if err := decode(&q); err != nil {
			return err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.on {
			return errors.New("Brickie is busy. Pause it first.")
		}
		s.done, s.ask, s.fresh, s.sunk = "", nil, false, nil
		s.wary, s.twin = nil, nil
		switch q.Do {
		case "new":
			n := &World{ID: newID(), Name: strings.TrimSpace(q.Name), Flat: true, Ground: flatGround, Next: 1}
			if n.Name == "" {
				n.Name = "New world"
			}
			s.W = append(s.W, n)
			s.Cur = n.ID
		case "open":
			s.Cur = q.ID
		case "set":
			m := s.world()
			if n := strings.TrimSpace(q.Name); n != "" {
				m.Name = n
			}
			if q.Flat != nil && *q.Flat != m.Flat || q.Ground != nil && *q.Ground != m.Ground {
				for _, it := range m.Items {
					if it.Built != nil {
						return errors.New("This map already has builds in it, so its ground can't change. Start a new map instead.")
					}
				}
				turned := q.Flat != nil && *q.Flat != m.Flat
				if q.Flat != nil {
					m.Flat = *q.Flat
				}
				if q.Ground != nil && m.Flat {
					m.Ground, m.Kind = max(-61, min(250, *q.Ground)), ""
				}
				m.Fixed = true
				for _, it := range m.Items {
					if turned {
						it.At, it.Site = nil, nil
						s.seat(m, it, false)
					}
				}
				if m.Flat {
					m.Ground = max(-61, m.Ground)
				}
				m.Queue = nil
			}
		case "delete":
			for i, x := range s.W {
				if x.ID == q.ID {
					s.W = append(s.W[:i], s.W[i+1:]...)
					_ = s.store(x.ID, nil)
					for _, o := range slices.Clone(s.shots) {
						if o.World == x.ID {
							s.dropShot(o.ID)
						}
					}
					break
				}
			}
		}
		s.world()
		s.save()
		return nil
	case "/w/build":
		var q struct {
			answers
			Leave bool
		}
		_ = decode(&q)
		if q.Leave { // keep building at the height it has now
			s.mu.Lock()
			s.world().Fixed = true
			s.save()
			s.mu.Unlock()
		}
		return s.buildAs(q.answers)
	case "/w/calm": // put away the finished message or the question
		s.mu.Lock()
		s.done, s.ask, s.fresh, s.sunk, s.ai.Err = "", nil, false, nil, ""
		s.wary, s.twin, s.short, s.clashed, s.slope = nil, nil, nil, nil, nil
		s.mu.Unlock()
		return nil
	case "/w/incoming": // a file chosen in a browser, for testing off the phone
		b, err := io.ReadAll(io.LimitReader(r.Body, 1<<30))
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(s.a.dir, incoming), b, 0o600)
	case "/w/import":
		name := filepath.Base(r.URL.Query().Get("name"))
		if r.URL.Query().Get("saved") == "" {
			f, err := os.Create(filepath.Join(s.a.dir, incoming))
			if err != nil {
				return err
			}
			_, err = io.Copy(f, r.Body)
			if e := f.Close(); err == nil {
				err = e
			}
			if err != nil {
				return err
			}
		}
		return s.a.start("Opening the map", func() error { return s.importMap(name, Area{Auto: true}, "") })
	case "/w/reimport": // the same file again, with a different area
		var q struct{ X, Z, Size int32 }
		if err := decode(&q); err != nil {
			return err
		}
		s.mu.Lock()
		id, name := s.last, s.lastName
		s.mu.Unlock()
		if id == "" {
			return errors.New("Open the map file again to choose a different part of it.")
		}
		return s.a.start("Opening the map", func() error {
			return s.importMap(name, Area{CX: q.X, CZ: q.Z, Radius: q.Size / 32}, id)
		})
	case "/w/hand": // give a file that Android saved to the one-map screen
		s.mu.Lock()
		s.last = ""
		s.mu.Unlock()
		return os.Rename(filepath.Join(s.a.dir, incoming), filepath.Join(s.a.dir, "map.bin"))
	case "/w/lib":
		var q struct {
			Do, ID, Name string
			Ground       *int32
		}
		if err := decode(&q); err != nil {
			return err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		e := s.entry(q.ID)
		if e == nil {
			return errors.New("That isn't in the library any more.")
		}
		switch q.Do {
		case "delete":
			for _, m := range s.W {
				for _, it := range m.Items {
					if it.Src.Kind == "lib" && it.Src.ID == q.ID {
						return fmt.Errorf("%s is on your map called %s. Remove it from there first.", e.Name, m.Name)
					}
				}
			}
			s.drop(q.ID)
		case "rename":
			if n := strings.TrimSpace(q.Name); n != "" {
				e.Name = n
				s.saveLib()
			}
		case "ground":
			m, err := s.loadEntry(Source{ID: q.ID})
			if err != nil {
				return err
			}
			if q.Ground == nil { // work it out again
				g, err := m.guessGround()
				if err != nil {
					return err
				}
				q.Ground = &g
			}
			if s.on {
				return errors.New("Brickie is busy. Pause it first.")
			}
			if err := s.regroundLocked(e, m, *q.Ground); err != nil {
				return err
			}
			s.saveLib()
			s.save()
		}
		return nil
	case "/w/dig": // clear the tunnels and cellars of a map that was built before MapDrop dug them out
		var q struct{ ID int }
		if err := decode(&q); err != nil {
			return err
		}
		return s.fixUnder(q.ID)
	case "/w/adopt":
		return s.adopt()
	case "/w/conf":
		var q struct {
			Console                   *string
			Gentle, Details, Live     *bool
			Provider, Key, Model, URL *string
			Intro                     *int
			Me                        *string // which player is holding the phone
			News                      *bool   // look for new versions
			Later                     *string // the version to say no more about
		}
		if err := decode(&q); err != nil {
			return err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		c := &s.conf
		if q.Console != nil && consoleNames[*q.Console] != "" {
			if c.Console != *q.Console {
				c.Console, c.Gentle = *q.Console, nil
			}
			c.Picked = true
		}
		if q.Gentle != nil {
			c.Gentle = q.Gentle
		}
		if q.Details != nil {
			c.NoDetails = !*q.Details
		}
		if q.Live != nil {
			c.NoLive = !*q.Live
			if l := s.a.land(); l != nil {
				l.enable(*q.Live)
			}
		}
		if q.Intro != nil {
			c.Intro = *q.Intro
		}
		if q.Me != nil {
			c.Me = *q.Me
		}
		if q.News != nil {
			c.NoNews = !*q.News
		}
		if q.Later != nil {
			c.Later = *q.Later
		}
		if c.AI.Keys == nil {
			c.AI.Keys, c.AI.Models = map[string]string{}, map[string]string{}
		}
		if q.Provider != nil {
			c.AI.Provider = *q.Provider
		}
		if q.URL != nil {
			if n := strings.TrimSpace(*q.URL); n != c.AI.URL { // a key belongs to one address only
				c.AI.URL = n
				if q.Key == nil {
					delete(c.AI.Keys, "other")
				}
			}
		}
		if q.Key != nil {
			c.AI.Keys[c.AI.Provider] = strings.TrimSpace(*q.Key)
		}
		if q.Model != nil {
			c.AI.Models[c.AI.Provider] = *q.Model
		}
		s.saveConf()
		return nil
	case "/w/ai/start":
		var q struct {
			Ask    string
			Refine bool
		}
		if err := decode(&q); err != nil {
			return err
		}
		return s.design(q.Ask, q.Refine)
	case "/w/ai/stop":
		s.mu.Lock()
		if s.ai.On && s.ai.Stop != nil {
			s.ai.Stop()
		}
		s.mu.Unlock()
		return nil
	case "/w/ai/paste":
		var q struct{ Text, Ask string }
		if err := decode(&q); err != nil {
			return err
		}
		d, err := parseDesign(q.Text)
		if err != nil {
			return errors.New("That doesn't look like a design. Copy the AI's whole reply, then paste it here.\n" + err.Error())
		}
		m, err := d.Build().finish()
		if err != nil {
			return err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.ai.On {
			return errors.New("It's still working on the last design.")
		}
		asks := []string{q.Ask}
		if strings.TrimSpace(q.Ask) == "" {
			asks = []string{d.Name}
		}
		s.draft = &draft{D: d, M: m, Asks: asks}
		s.ai.Ver++
		s.ai.Err = ""
		s.keepDraft()
		return nil
	case "/w/ai/keep":
		_, err := s.keepDesign()
		return err
	case "/w/ai/clear":
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.ai.On {
			s.draft = nil
			s.ai.Ver++
			_ = os.Remove(filepath.Join(s.dir, "draft.json"))
		}
		return nil
	case "/w/ai/open": // bring a saved design back to change it
		var q struct{ ID string }
		if err := decode(&q); err != nil {
			return err
		}
		if strings.ContainsAny(q.ID, `/\.`) {
			return errors.New("That isn't in the library any more.")
		}
		b, err := os.ReadFile(filepath.Join(s.dir, "lib", q.ID+".json"))
		var d savedDraft
		if err != nil || json.Unmarshal(b, &d) != nil || d.D == nil {
			return errors.New("That design can't be changed any more.")
		}
		m, err := d.D.Build().finish()
		if err != nil {
			return err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.ai.On {
			return errors.New("It's still working on the last design.")
		}
		s.draft = &draft{D: d.D, M: m, Asks: d.Asks, Entry: q.ID}
		s.ai.Ver++
		s.keepDraft()
		return nil
	}
	http.NotFound(w, r)
	return errHandled
}

var errHandled = errors.New("handled")

// introNow is the newest set of first-launch screens. Raising it shows them to everyone once more.
const introNow = 1

// wantsIntro says whether to open on the first-launch screens. They never get in the way of a build.
func (a *app) wantsIntro() bool {
	a.mu.Lock()
	busy := a.running || a.halfway || a.bot != nil
	a.mu.Unlock()
	if a.studio == nil || busy || a.studio.building() {
		return false
	}
	a.studio.mu.Lock()
	defer a.studio.mu.Unlock()
	return a.studio.conf.Intro < introNow
}

// console is the console in use, or nothing until the player picks one.
func (c *config) console() string {
	if c.Picked || c.Console != "xbox" || len(c.Rate) > 0 {
		return c.Console
	}
	return ""
}

var consoleNames = map[string]string{"xbox": "Xbox", "ps5": "PS5", "switch": "Switch"}

// keepDesign saves the current design to the library. Changing a saved design makes a new copy when the old one is on a map.
func (s *studio) keepDesign() (*Entry, error) {
	s.mu.Lock()
	d := s.draft
	if d == nil || d.D == nil || s.ai.On {
		s.mu.Unlock()
		return nil, errors.New("There's no finished design to save yet.")
	}
	if e := s.entry(d.Entry); e != nil {
		b, _ := os.ReadFile(filepath.Join(s.dir, "lib", e.ID+".json"))
		var old savedDraft
		if json.Unmarshal(b, &old) == nil {
			x, _ := json.Marshal(old.D)
			y, _ := json.Marshal(d.D)
			if bytes.Equal(x, y) {
				s.mu.Unlock()
				return e, nil // saved already
			}
		}
	}
	s.mu.Unlock()
	e, err := s.keep(d.M, "design", "", nil)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d.Entry = e.ID
	s.keepDraft()
	return e, writeJSON(filepath.Join(s.dir, "lib", e.ID+".json"), savedDraft{d.D, d.Asks, e.ID})
}

// adopt puts the build made on the one-map screen on the current map, marked as already built.
func (s *studio) adopt() error {
	a := s.a
	a.mu.Lock()
	file, name, off, done := a.file, a.name, a.off, a.done
	if a.vol == nil || !done {
		a.mu.Unlock()
		return errors.New("There's no finished build to add.")
	}
	area := a.vol.Area
	a.mu.Unlock()
	return a.start("Adding it to your map", func() error {
		work := filepath.Join(a.dir, "work")
		_ = os.RemoveAll(work)
		if err := os.MkdirAll(work, 0o755); err != nil {
			return err
		}
		defer os.RemoveAll(work)
		v, err := LoadMap(file, name, work, area, a.say)
		if err != nil {
			return err
		}
		lo, _, ok := v.Bounds()
		if !ok {
			return errors.New("That map has no blocks in it.")
		}
		m, err := importModel(v)
		if err != nil {
			return err
		}
		e, err := s.keep(m, "map", v.Format, nil)
		if err != nil {
			return err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.on {
			return errors.New("Brickie is busy. Try again when it's finished.")
		}
		w := s.world()
		it := &Item{ID: w.Next, Name: e.Name, Src: Source{Kind: "lib", ID: e.ID}, X: lo[0] + off[0], Z: lo[2] + off[2]}
		if err := s.measure(it); err != nil {
			return err
		}
		w.Next++
		it.Lift = lo[1] + off[1] + m.Ground - w.Ground
		w.Items = append(w.Items, it)
		it.Built = s.snap(w, it)
		s.letGo(w)
		s.added = it.ID
		s.save()
		return nil
	})
}

// export writes a .mcworld of a design, a library entry or the whole map, and returns the file's name in our folder.
func (s *studio) export(what string, src Source) (string, string, error) {
	var m *Model
	deep := int32(0) // how far down a library map was built
	var err error
	switch what {
	case "draft":
		s.mu.Lock()
		if s.draft != nil {
			m = s.draft.M
		}
		s.mu.Unlock()
		if m == nil {
			err = errors.New("There's no design to save yet.")
		}
	case "world":
		s.mu.Lock()
		c := s.world().copyWorld()
		s.mu.Unlock()
		c.ID = ""   // only the plan, without what was saved of the player's world
		if c.Flat { // the file is a Classic Flat world, whatever the console's is
			c.Ground, c.Kind, c.Dug = flatGround, "", nil
			for _, it := range c.Items { // there's hardly anything under it, so what goes deep is raised to fit
				if it.Src.digs() && !it.Src.Trim {
					it.Src.Raise = true
				}
			}
		}
		_, b, err := s.composite(c)
		if err != nil {
			return "", "", err
		}
		b.X1, b.Z1, b.X2, b.Z2 = b.X1+6, b.Z1+6, b.X2-6, b.Z2-6
		return s.writeWorld(s, c, b, [3]int32{(b.X1 + b.X2) / 2, c.Ground + 1, b.Z2 + 4})
	default:
		if m, err = s.model(src, 0); err == nil {
			if src.Kind == "lib" {
				deep = 2
				if d, err := s.depthsFor(src.ID); err == nil {
					built, _ := d.need(m.Ground)
					deep = max(2, built)
				}
			}
			s.mu.Lock()
			if e := s.entry(src.ID); e != nil {
				c := *m
				c.Name = e.Name
				m = &c
			}
			s.mu.Unlock()
		}
	}
	if err != nil {
		return "", "", err
	}
	w := &World{Name: m.Name, Flat: true, Ground: flatGround}
	one := &studio{a: s.a}
	k := Source{Kind: "one"}
	if src.Kind == "lib" {
		k = Source{Kind: "lib", ID: "one"}
		s.mu2.Lock()
		one.kinds, one.maps = map[string]bool{"one": s.kinds[src.ID]}, map[string]bool{"one": s.maps[src.ID]}
		s.mu2.Unlock()
	}
	b, _ := json.Marshal(k)
	_, _ = one.cache.get(string(b)+"#0", func() (*Model, error) { return m, nil })
	if deep > 0 {
		k.Line, k.Down, k.Raise = m.Ground+1, deep, true
	}
	w.Items = []*Item{{ID: 1, Name: m.Name, Src: k, W: m.W, H: m.H, D: m.D, Base: m.Ground, Terrain: m.Terrain, Loose: m.Blend, Fit: 1}}
	bx := w.Items[0].room() // with the ground that slopes to meet it
	bx.Top = min(319, one.level(w, w.Items[0])-m.Ground+m.H-1)
	return s.writeWorld(one, w, bx, [3]int32{m.W / 2, flatGround + 1, m.D + 4})
}

func (s *studio) writeWorld(from *studio, w *World, b Box, spawn [3]int32) (string, string, error) {
	name := cleanName(w.Name)
	file := "export-" + name + ".mcworld"
	old, _ := filepath.Glob(filepath.Join(s.a.dir, "export-*"))
	for _, f := range old {
		_ = os.Remove(f)
	}
	piece := func(b Box) (*Volume, []handJob, error) {
		v, _, err := from.compose(w, b)
		if err != nil {
			return nil, nil, err
		}
		return v, from.details(w, b, v), nil
	}
	return file, name + ".mcworld", exportWorld(piece, b, w.Name, w.Ground, spawn, filepath.Join(s.a.dir, "exporting"), filepath.Join(s.a.dir, file))
}

// hasWords says what a map holds beyond its blocks.
func hasWords(n map[string]int) string {
	var w []string
	for _, k := range [][3]string{{"sign", "sign", "signs"}, {"items", "filled chest", "filled chests"}, {"bed", "bed", "beds"}, {"pot", "potted plant", "potted plants"}} {
		if c := n[k[0]]; c == 1 {
			w = append(w, "1 "+k[1])
		} else if c > 1 {
			w = append(w, fmt.Sprintf("%d %s", c, k[2]))
		}
	}
	return strings.Join(w, ", ")
}

func cleanName(n string) string {
	var b strings.Builder
	for _, c := range n {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == ' ' || c == '-' || c == '_' || c > 127 {
			b.WriteRune(c)
		}
	}
	if s := strings.TrimSpace(b.String()); s != "" {
		return s[:min(len(s), 60)]
	}
	return "MapDrop map"
}

// serve routes everything under /w/.
func (s *studio) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if !s.get(w, r) {
			http.NotFound(w, r)
		}
		return
	}
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	reply := func(v map[string]any) { _ = json.NewEncoder(w).Encode(v) }
	switch r.URL.Path {
	case "/w/export":
		var q struct {
			What string
			Src  Source
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			reply(map[string]any{"error": err.Error()})
			return
		}
		f, n, err := s.export(q.What, q.Src)
		if err != nil {
			reply(map[string]any{"error": err.Error()})
			return
		}
		reply(map[string]any{"file": f, "name": n})
		return
	case "/w/cmd":
		s.commandsPost(w, r)
		return
	case "/w/area":
		s.areaPost(w, r)
		return
	case "/w/merge":
		s.mergePost(w, r)
		return
	case "/w/draw":
		s.drawPost(w, r)
		return
	case "/w/place", "/w/button":
		s.placesPost(w, r)
		return
	case "/w/player":
		s.playersPost(w, r)
		return
	case "/w/backup":
		s.backupPost(w, r)
		return
	case "/w/picture":
		s.picturePost(w, r)
		return
	case "/w/update":
		s.updatePost(w, r)
		return
	case "/w/news": // look for a newer version, now if asked to
		v := map[string]any{}
		if err := s.checkNewest(r.URL.Query().Get("now") != ""); err != nil {
			v["error"] = err.Error()
		}
		s.mu.Lock()
		v["news"], v["known"] = s.news(), s.conf.Newest
		s.mu.Unlock()
		reply(v)
		return
	case "/w/ai/models":
		s.mu.Lock()
		c := s.conf.AI
		s.mu.Unlock()
		ctx, stop := context.WithTimeout(r.Context(), 30*time.Second)
		defer stop()
		l, err := c.listModels(ctx, c.Provider)
		if err != nil {
			reply(map[string]any{"error": err.Error()})
			return
		}
		reply(map[string]any{"models": l, "suggest": suggest(c.Provider, l)})
		return
	}
	err := s.post(w, r)
	if err == errHandled {
		return
	}
	out := map[string]any{}
	if err != nil {
		out["error"] = s.a.voice(friendly(err))
	}
	s.mu.Lock()
	out["added"] = s.added
	s.added = 0
	if r.URL.Path == "/w/ai/keep" && s.draft != nil {
		out["entry"] = s.draft.Entry
	}
	s.mu.Unlock()
	reply(out)
}

// voice names the console being used in messages written for the Xbox.
func (a *app) voice(t string) string {
	if a.studio == nil {
		return t
	}
	n := consoleNames[a.studio.conf.console()]
	if n == "Xbox" {
		return t
	}
	if n == "" {
		n = "console"
	}
	return strings.ReplaceAll(t, "Xbox", n)
}

// setGround changes which layer of a library map is its ground.
func (s *studio) setGround(id string, g int32) error {
	m, err := s.loadEntry(Source{ID: id})
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.entry(id)
	if e == nil {
		return errors.New("That isn't in the library any more.")
	}
	if err := s.regroundLocked(e, m, g); err != nil {
		return err
	}
	s.saveLib()
	return nil
}

// regroundLocked is setGround with everything to hand. s.mu is held.
func (s *studio) regroundLocked(e *Entry, m *Model, g int32) error {
	m.Ground = max(0, min(m.H-1, g))
	if t, err := openTiles(filepath.Join(s.dir, "lib", e.ID)); err == nil {
		t.Ground = m.Ground
		if err := t.save(); err != nil {
			return err
		}
	} else if err := m.save(filepath.Join(s.dir, "lib", e.ID+".vol")); err != nil {
		return err
	}
	for _, w := range s.W { // builds that went by the old ground keep it
		for _, it := range w.Items {
			if it.Src.Kind == "lib" && it.Src.ID == e.ID && it.Src.Line == 0 {
				it.Src.Line = e.Ground + 1
				if it.Built != nil && it.Built.Src.ID == e.ID {
					it.Built.Src.Line = e.Ground + 1
				}
			}
		}
	}
	e.Ground = m.Ground
	s.cache.forget(e.ID)
	s.drawn.forget(e.ID)
	return nil
}
