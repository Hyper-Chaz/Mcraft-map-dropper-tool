// MapDrop rebuilds downloaded maps inside a Minecraft world that is open on the home network.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/df-mc/dragonfly/server/world"
)

//go:embed ui
var ui embed.FS

// version is set when the app is built.
var version = "test"

type app struct {
	dir     string
	token   string
	account *Account

	mu      sync.Mutex
	busy    string
	err     string
	file    string
	name    string
	vol     *Volume
	plan    *Plan
	opt     Options
	off     [3]int32
	preview []byte
	finder  *Finder
	target  *net.UDPAddr
	host    *Host
	bot     *Bot
	prog    Progress
	running bool
	done    bool
	stop    context.CancelFunc
	halfway bool    // the app was closed partway through a build
	studio  *studio // the World, Library and Design screens
}

func main() {
	dir := flag.String("dir", ".", "data folder")
	addr := flag.String("addr", "127.0.0.1:0", "listen address")
	dns := flag.String("dns", "", "DNS server")
	api := flag.Int("api", 0, "Android API level")
	target := flag.String("target", "", "send discovery here only (testing)")
	flag.Parse()
	debug.SetGCPercent(40)
	setAndroidLevel(*api)
	if *dns != "" {
		// Android has no resolv.conf for Go to read.
		net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, net.JoinHostPort(*dns, "53"))
		}}
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	a := &app{dir: *dir, token: hex.EncodeToString(b), account: openAccount(*dir)}
	if *target != "" {
		a.target, _ = net.ResolveUDPAddr("udp4", *target)
	}
	world.DefaultBlockRegistry.Finalize() // a saved build can need the list of blocks before any map has been opened
	a.studio = openStudio(a)
	a.openBox()
	for _, n := range []string{"job.json", "map.bin"} { // the One map screen, which is gone, kept its map here
		_ = os.Remove(filepath.Join(*dir, n))
	}
	l, err := net.Listen("tcp", *addr)
	if err != nil {
		fmt.Println("ERROR", err)
		os.Exit(1)
	}
	fmt.Printf("READY http://%s/?t=%s\n", l.Addr(), a.token)
	go func() { // the app closes our input when it goes away
		_, _ = io.Copy(io.Discard, os.Stdin)
		a.pause()
		time.Sleep(3 * time.Second)
		os.Exit(0)
	}()
	fmt.Println("ERROR", (&http.Server{Handler: a, ReadHeaderTimeout: 10 * time.Second}).Serve(l))
}

func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Other apps on the phone can reach this port, so every request needs the token.
	tok := r.URL.Query().Get("t")
	if tok == "" {
		tok = r.Header.Get("X-Token")
	}
	if subtle.ConstantTimeCompare([]byte(tok), []byte(a.token)) != 1 {
		http.Error(w, "no", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if strings.HasPrefix(r.URL.Path, "/w/") && a.studio != nil {
		a.studio.serve(w, r)
		return
	}
	if n, ok := strings.CutPrefix(r.URL.Path, "/thumb/"); ok && !strings.Contains(strings.TrimPrefix(n, "intro/"), "/") {
		dir := "ui/thumbs/"
		if strings.HasPrefix(n, "intro/") {
			dir = "ui/"
		}
		b, err := ui.ReadFile(dir + n)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/webp")
		w.Header().Set("Cache-Control", "private, max-age=86400")
		_, _ = w.Write(b)
		return
	}
	switch r.URL.Path {
	case "/":
		b := page()
		if a.wantsIntro() {
			b = bytes.Replace(b, []byte(`<body class="w">`), []byte(`<body class="w intro">`), 1)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(b)
		return
	case "/report":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		a.studio.planReport(w)
		a.mu.Lock()
		b := a.bot
		a.mu.Unlock()
		if b != nil {
			_, _ = io.WriteString(w, b.live.report()+"\n\n")
		}
		a.studio.mu.Lock()
		why := a.studio.conf.ShyWhy
		a.studio.mu.Unlock()
		if why != "" {
			_, _ = io.WriteString(w, why+"\n\n")
		}
		_, _ = io.WriteString(w, a.boxReport())
		_, _ = io.WriteString(w, joinTrace.String())
		return
	case "/preview.png":
		a.mu.Lock()
		p := a.preview
		a.mu.Unlock()
		if p == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(p)
		return
	case "/regions": // how many commands each 64x64 area takes, in build order
		a.mu.Lock()
		out := [][4]int{}
		if a.plan != nil {
			for _, s := range a.plan.Steps {
				out = append(out, [4]int{int(s.RX), int(s.RZ), len(s.Ops), int(s.Pass)})
			}
		}
		a.mu.Unlock()
		_ = json.NewEncoder(w).Encode(out)
		return
	case "/state":
		_ = json.NewEncoder(w).Encode(a.state())
		return
	}
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	var err error
	switch r.URL.Path {
	case "/load":
		err = a.load(r)
	case "/area":
		var q struct {
			X, Z, Size int32
			Clear      bool
			Depth      int32
		}
		if err = json.NewDecoder(r.Body).Decode(&q); err == nil {
			a.mu.Lock()
			huge := a.vol != nil && q.Size == 0 && len(a.vol.Chunks) > 4500
			a.mu.Unlock()
			if huge {
				err = errors.New("The whole of this map is too much to read in one go here. Open it in the Library instead, which reads big maps a section at a time.")
				break
			}
			err = a.start("Reading the map", func() error {
				return a.read(Area{CX: q.X, CZ: q.Z, Radius: q.Size / 32}, Options{Clear: q.Clear, Depth: q.Depth})
			})
		}
	case "/find":
		err = a.find()
	case "/join":
		var q struct{ ID string }
		if err = json.NewDecoder(r.Body).Decode(&q); err == nil {
			err = a.join(q.ID)
		}
	case "/leave":
		a.pause()
		a.leave()
	case "/build":
		var q struct {
			X, Y, Z int32
			Resume  bool
		}
		if err = json.NewDecoder(r.Body).Decode(&q); err == nil {
			err = a.build([3]int32{q.X, q.Y, q.Z}, q.Resume)
		}
	case "/pause":
		a.pause()
	case "/signin":
		a.account.SignIn()
	case "/signout":
		a.account.SignOut()
	case "/dismiss":
		a.mu.Lock()
		a.err = ""
		a.mu.Unlock()
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		a.fail(err)
	}
	_ = json.NewEncoder(w).Encode(a.state())
}

// page is the app's one page, with its scripts and styles put in line.
func page() []byte {
	b, _ := ui.ReadFile("ui/index.html")
	for _, f := range []string{"view3d.js", "inspect.js", "person.js", "commands.js", "area.js", "ground.js", "intro.js", "extra.js", "studio.js"} {
		x, _ := ui.ReadFile("ui/" + f)
		b = bytes.Replace(b, []byte(`<script src="`+f+`"></script>`), append(append([]byte("<script>"), x...), "</script>"...), 1)
	}
	x, _ := ui.ReadFile("ui/studio.css")
	return bytes.Replace(b, []byte(`<link rel="stylesheet" href="studio.css">`), append(append([]byte("<style>"), x...), "</style>"...), 1)
}

func (a *app) fail(err error) {
	a.mu.Lock()
	a.err = friendly(err)
	a.mu.Unlock()
}

func friendly(err error) string {
	s := err.Error()
	switch {
	case strings.Contains(s, "\n"): // already explained
		return s
	case strings.Contains(s, "minecraft") && (strings.Contains(s, "closed") || strings.Contains(s, "EOF")):
		return "The connection to the Xbox dropped. Your progress is saved, so join again and press Carry on.\nIf it keeps stopping at the same point, press Copy report and paste that into the chat. The reason given was: " + s
	}
	return s
}

func (a *app) state() map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	world := a.studio != nil && a.studio.building()
	s := map[string]any{"worldBuild": world, "halfway": a.halfway, "busy": a.busy, "error": a.voice(a.err), "running": a.running && !world, "done": a.done, "progress": a.prog, "joined": a.bot != nil && a.bot.Err() == nil, "version": version, "plays": protocol.CurrentVersion}
	if a.finder != nil {
		h := a.finder.Hosts()
		sort.Slice(h, func(i, j int) bool { return h[i].World < h[j].World })
		s["hosts"], s["finding"] = h, true
	}
	if a.host != nil && a.bot != nil {
		s["host"], s["builder"] = a.host, a.bot.Name()
	}
	if a.vol != nil && a.plan != nil {
		v, p := a.vol, a.plan
		unknown := []string{}
		for n := range v.Unknown {
			unknown = append(unknown, n)
		}
		sort.Strings(unknown)
		s["map"] = map[string]any{"name": v.Name, "format": v.Format, "blocks": p.Blocks, "commands": p.Total, "lo": p.Lo, "hi": p.Hi,
			"lost": v.Lost, "unknown": unknown, "skipped": v.Skipped, "chunks": len(v.Chunks), "area": v.Area, "options": a.opt, "place": a.off, "structure": len(v.Chunks) == 0, "spawn": v.Spawn, "id": fmt.Sprint(len(a.preview), p.Total)}
	}
	ac := a.account
	ac.mu.Lock()
	s["account"] = map[string]any{"signedIn": ac.src != nil, "code": ac.Code, "url": ac.URL, "error": ac.Err}
	ac.mu.Unlock()
	return s
}

// start runs slow work in the background, one job at a time.
func (a *app) start(what string, f func() error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.busy != "" || a.running {
		return errors.New("Wait for the current job to finish first.")
	}
	a.busy, a.err = what, ""
	go func() {
		var err error
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("something went wrong reading this map (%v)", r)
			}
			a.mu.Lock()
			a.busy = ""
			if err != nil {
				a.err = friendly(err)
			}
			a.mu.Unlock()
			debug.FreeOSMemory()
		}()
		err = f()
	}()
	return nil
}

func (a *app) say(s string) {
	a.mu.Lock()
	a.busy = s
	a.mu.Unlock()
}

// load takes a map either as an upload or as a file the Android side has already saved in our folder.
func (a *app) load(r *http.Request) error {
	name := filepath.Base(r.URL.Query().Get("name"))
	file := filepath.Join(a.dir, "map.bin")
	if p := r.URL.Query().Get("saved"); p != "" {
		file = filepath.Join(a.dir, filepath.Base(p))
	} else {
		w, err := os.Create(file)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, r.Body)
		if e := w.Close(); err == nil {
			err = e
		}
		if err != nil {
			return err
		}
	}
	return a.start("Opening the map", func() error {
		a.mu.Lock()
		a.file, a.name, a.vol, a.plan, a.preview, a.prog, a.done = file, name, nil, nil, nil, Progress{}, false
		a.mu.Unlock()
		_ = os.Remove(filepath.Join(a.dir, "job.json"))
		return a.read(Area{Auto: true}, Options{Clear: true})
	})
}

func (a *app) read(area Area, o Options) error {
	a.mu.Lock()
	file, name := a.file, a.name
	a.vol, a.plan = nil, nil
	a.mu.Unlock()
	if file == "" {
		return errors.New("Pick a map first.")
	}
	work := filepath.Join(a.dir, "work")
	_ = os.RemoveAll(work)
	if err := os.MkdirAll(work, 0o755); err != nil {
		return err
	}
	defer os.RemoveAll(work)
	v, err := LoadMap(file, structureName(file, name), work, area, a.say)
	if err != nil {
		return err
	}
	p, err := makePlan(v, o, a.say)
	if err != nil {
		return err
	}
	a.say("Drawing the preview")
	img := drawPreview(v, p)
	// Sit the lowest block on the bottom of the world, so an old 0-255 map fits a flat world.
	off := [3]int32{0, 0, 0}
	if len(v.Chunks) == 0 {
		off = [3]int32{8, -60, 8}
	} else if p.Lo[1] > -60 {
		off[1] = -60 - p.Lo[1]
	}
	if d := p.Hi[1] + off[1] - 319; d > 0 {
		off[1] -= d
	}
	v.Sections = nil // the plan has everything the build needs
	a.mu.Lock()
	a.vol, a.plan, a.opt, a.off, a.preview, a.prog, a.done = v, p, o, off, img, Progress{Total: p.Total}, false
	a.mu.Unlock()
	return nil
}

func (a *app) find() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.err = ""
	if a.finder != nil {
		return nil
	}
	f, err := newFinder(a.target)
	if err != nil {
		return fmt.Errorf("Couldn't search the Wi-Fi network: %w", err)
	}
	a.finder = f
	return nil
}

func (a *app) join(id string) error {
	a.leave()
	a.mu.Lock()
	f := a.finder
	a.mu.Unlock()
	if f == nil {
		return errors.New("Search for the Xbox first.")
	}
	for _, h := range f.Hosts() {
		if h.ID != id {
			continue
		}
		if h.Problem != "" {
			return errors.New(h.Problem)
		}
		src := a.account.Source()
		if src == nil && !h.Guest {
			return errors.New("This world only lets signed-in players join. Sign Brickie in with a second Microsoft account (under More), then try again.")
		}
		return a.start("Joining "+h.World, func() error {
			// A world that takes guests doesn't need an account, so try that first.
			joinTrace.reset("report for MapDrop " + version)
			var b *Bot
			var err error
			if h.Guest {
				b, err = join(context.Background(), f, h, nil)
			}
			if b == nil && src != nil && !localFault(err) {
				b, err = join(context.Background(), f, h, src)
			}
			if err != nil {
				return joinError(err, src != nil)
			}
			a.mu.Lock()
			a.bot, a.host = b, &h
			go a.watchOver(b)
			a.mu.Unlock()
			if a.studio != nil {
				b.live.enable(a.studio.liveOn())
			}
			return nil
		})
	}
	return errors.New("That world isn't open any more.")
}

// localFault reports errors that happened on the phone, before the Xbox had any say.
func localFault(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "create conn") || strings.Contains(s, "local ICE") || strings.Contains(s, "netlink") || strings.Contains(s, "gather")
}

// joinError explains a failed join. Anything after a line break is shown small, as detail.
func joinError(err error, signedIn bool) error {
	m := err.Error()
	if i := strings.LastIndex(m, "): "); i > 0 {
		m = m[i+3:]
	}
	switch {
	case localFault(err):
		return fmt.Errorf("MapDrop couldn't open a connection on this phone. It's a fault in the app, not your account or your Xbox.\n%s", m)
	case strings.Contains(m, "request authorization environment") || strings.Contains(m, "login to") || strings.Contains(m, "auth chain") || strings.Contains(m, "oauth"):
		return fmt.Errorf("Signing in Brickie's account failed. Sign it out under More, then sign in again.\n%s", m)
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled):
		return errors.New("Joining stopped partway. " + joinTrace.stage() + "\nTap Copy report and paste it into the chat.")
	case signedIn:
		return fmt.Errorf("The Xbox didn't let Brickie in. Check Brickie isn't signed in with the account you're playing on.\n%s", m)
	}
	return fmt.Errorf("The Xbox didn't let MapDrop in as a guest. Sign Brickie in with a second Microsoft account (under More), then try again.\n%s", m)
}

// land is the live world, while the builder is in it.
func (a *app) land() *live {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.bot == nil || a.bot.Err() != nil {
		return nil
	}
	return a.bot.live
}

func (a *app) leave() {
	a.mu.Lock()
	b := a.bot
	a.bot, a.host = nil, nil
	a.mu.Unlock()
	if b != nil {
		b.Close()
	}
}

type savedJob struct {
	File, Name string
	Area       Area
	Opt        Options
	Off        [3]int32
	Done       int
	Total      int
}

func (a *app) save() {
	a.mu.Lock()
	var j savedJob
	if a.plan != nil {
		j = savedJob{File: filepath.Base(a.file), Name: a.name, Area: a.vol.Area, Opt: a.opt, Off: a.off, Done: a.prog.Done, Total: a.plan.Total}
	}
	a.mu.Unlock()
	if b, err := json.Marshal(j); err == nil && j.Total > 0 {
		tmp := filepath.Join(a.dir, "job.tmp")
		if os.WriteFile(tmp, b, 0o600) == nil {
			_ = os.Rename(tmp, filepath.Join(a.dir, "job.json"))
		}
	}
}

// restore reopens an unfinished build after the app was closed.
func (a *app) restore() {
	b, err := os.ReadFile(filepath.Join(a.dir, "job.json"))
	var j savedJob
	if err != nil || json.Unmarshal(b, &j) != nil || j.Total == 0 {
		return
	}
	a.file, a.name, a.halfway = filepath.Join(a.dir, filepath.Base(j.File)), j.Name, j.Done > 0 && j.Done < j.Total
	_ = a.start("Reopening your last build", func() error {
		if err := a.read(j.Area, j.Opt); err != nil {
			return err
		}
		a.mu.Lock()
		if a.plan.Total == j.Total {
			a.off, a.prog.Done, a.done = j.Off, j.Done, j.Done >= j.Total
		}
		a.mu.Unlock()
		return nil
	})
}

func (a *app) build(off [3]int32, resume bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case a.running || a.busy != "":
		return errors.New("Wait for the current job to finish first.")
	case a.plan == nil:
		return errors.New("Pick a map first.")
	case a.bot == nil || a.bot.Err() != nil:
		return errors.New("Join your Xbox world first.")
	}
	if !resume {
		a.off, a.prog = off, Progress{Total: a.plan.Total}
	}
	if lo, hi := a.plan.Lo[1]+a.off[1], a.plan.Hi[1]+a.off[1]; lo < -64 || hi > 319 {
		return fmt.Errorf("At that height the build would run from Y %d to Y %d. Minecraft only allows -64 to 319.", lo, hi)
	}
	ctx, stop := context.WithCancel(context.Background())
	a.running, a.done, a.err, a.stop = true, false, "", stop
	r := &runner{bot: a.bot, plan: a.plan, off: a.off, from: a.prog.Done}
	saved := time.Now()
	r.note = func(p Progress) {
		a.mu.Lock()
		a.prog = p
		a.mu.Unlock()
		if time.Since(saved) > 2*time.Second {
			saved = time.Now()
			a.save()
		}
	}
	go func() {
		r.bot.live.hold(true)
		defer r.bot.live.hold(false)
		err := r.run(ctx)
		a.mu.Lock()
		if p := a.prog; err == nil && p.Failed > 0 {
			a.prog.Phase = "Going back to the steps the game refused"
			a.mu.Unlock()
			n, list, e := secondLook(ctx, r.bot, p.Failed, p.Samples, r.plan, r.off)
			a.mu.Lock()
			if err = e; e == nil {
				a.prog.Failed, a.prog.Samples = n, list
			}
			a.prog.Phase = p.Phase
		}
		a.mu.Unlock()
		stop()
		a.mu.Lock()
		a.running, a.done = false, err == nil
		if err != nil && !errors.Is(err, context.Canceled) {
			a.err = friendly(err)
		}
		a.mu.Unlock()
		a.save()
	}()
	return nil
}

func (a *app) pause() {
	a.mu.Lock()
	stop := a.stop
	a.mu.Unlock()
	if stop != nil {
		stop()
	}
	for i := 0; i < 60; i++ { // let it tidy up in the world
		a.mu.Lock()
		r := a.running
		a.mu.Unlock()
		if !r {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

var tints = []struct {
	word string
	c    color.RGBA
}{
	{"water", rgb(0x3f6fd8)}, {"seagrass", rgb(0x3f6fd8)}, {"kelp", rgb(0x3b67b8)}, {"lava", rgb(0xe8681c)}, {"dead_bush", rgb(0x8a6a3a)},
	{"podzol", rgb(0x6d4a22)}, {"mycelium", rgb(0x776a75)}, {"grass_block", rgb(0x6fa345)}, {"grass_path", rgb(0xa08a4c)}, {"leaves", rgb(0x4a7a2e)},
	{"grass", rgb(0x77ac4c)}, {"fern", rgb(0x5f9040)}, {"snow", rgb(0xf2f6f8)}, {"packed_ice", rgb(0x9dbdf0)}, {"ice", rgb(0xa9c6f5)}, {"sandstone", rgb(0xd9ce9c)}, {"red_sand", rgb(0xb9652a)}, {"sand", rgb(0xdfd4a4)},
	{"gravel", rgb(0x8a8583)}, {"dirt", rgb(0x8a6243)}, {"farmland", rgb(0x7a4f30)}, {"clay", rgb(0xa0a6b3)}, {"moss", rgb(0x5d7430)},
	{"deepslate", rgb(0x4c4c50)}, {"blackstone", rgb(0x2c272f)}, {"obsidian", rgb(0x17111f)}, {"basalt", rgb(0x4b4b4f)}, {"netherrack", rgb(0x6f3231)}, {"nether", rgb(0x4a2126)},
	{"quartz", rgb(0xece6de)}, {"calcite", rgb(0xe0e1dc)}, {"diorite", rgb(0xbcbcbd)}, {"granite", rgb(0x996a57)}, {"andesite", rgb(0x868887)}, {"prismarine", rgb(0x63a29a)}, {"purpur", rgb(0xaa7daa)}, {"end_", rgb(0xdcdfa0)},
	{"red_wool", rgb(0xa02722)}, {"white", rgb(0xe4e8ea)}, {"light_gray", rgb(0x9a9a92)}, {"gray", rgb(0x474f53)}, {"black", rgb(0x1c1c22)}, {"brown", rgb(0x724728)}, {"red_", rgb(0x9c2b26)}, {"orange", rgb(0xe8761a)}, {"yellow", rgb(0xf2c02a)}, {"lime", rgb(0x74b81c)}, {"green", rgb(0x586f1c)}, {"cyan", rgb(0x178a90)}, {"light_blue", rgb(0x43acd8)}, {"blue", rgb(0x363d9c)}, {"purple", rgb(0x7a2cab)}, {"magenta", rgb(0xb947b1)}, {"pink", rgb(0xe98aa9)},
	{"glass", rgb(0xbcd6dc)}, {"iron", rgb(0xd8d8d8)}, {"gold", rgb(0xf4d23f)}, {"diamond", rgb(0x63e0da)}, {"emerald", rgb(0x2bc658)}, {"copper", rgb(0xb8674c)},
	{"dark_oak", rgb(0x43301c)}, {"spruce", rgb(0x6d5130)}, {"birch", rgb(0xc4b47c)}, {"jungle", rgb(0xa37551)}, {"acacia", rgb(0xaa5b33)}, {"mangrove", rgb(0x77332f)}, {"cherry", rgb(0xe2b3ad)}, {"bamboo", rgb(0xc3af55)}, {"crimson", rgb(0x673148)}, {"warped", rgb(0x2c6b66)}, {"pale_oak", rgb(0xe2d8d5)},
	{"brick", rgb(0x96604f)}, {"stone", rgb(0x7f7f7f)}, {"cobble", rgb(0x7c7c7c)}, {"tuff", rgb(0x6d6e67)}, {"mud", rgb(0x3e3a3d)}, {"hay", rgb(0xb0901b)}, {"wheat", rgb(0xb8a042)}, {"torch", rgb(0xffd66b)}, {"lantern", rgb(0xffd66b)}, {"glow", rgb(0xffd66b)},
	{"log", rgb(0x6c5433)}, {"wood", rgb(0x9f8250)}, {"oak", rgb(0xa2834f)}, {"planks", rgb(0xa2834f)}, {"terracotta", rgb(0x985e44)}, {"ore", rgb(0x86827c)},
}

func rgb(x uint32) color.RGBA { return color.RGBA{uint8(x >> 16), uint8(x >> 8), uint8(x), 255} }

func tint(name string) color.RGBA {
	for _, t := range tints {
		if strings.Contains(name, t.word) {
			return t.c
		}
	}
	return rgb(0x9a8f86)
}

// drawPreview draws the area from above, shaded by height the way in-game maps are.
func drawPreview(v *Volume, p *Plan) []byte {
	w, d := p.Hi[0]-p.Lo[0]+1, p.Hi[2]-p.Lo[2]+1
	s := max(1, (max(w, d)+767)/768)
	iw, id := (w+s-1)/s, (d+s-1)/s
	cols := make([]color.RGBA, len(v.States))
	for i, st := range v.States {
		cols[i] = tint(st.Name)
	}
	top := func(x, z int32) (uint16, int32) {
		for sy := p.Hi[1] >> 4; sy >= p.Lo[1]>>4; sy-- {
			sec := v.Sections[[3]int32{x >> 4, sy, z >> 4}]
			if sec == nil {
				continue
			}
			for y := int32(15); y >= 0; y-- {
				if b := sec.B[y<<8|(z&15)<<4|(x&15)]; b != 0 && v.States[b].Pass != passSkip {
					return b, sy<<4 | y
				}
			}
		}
		return 0, p.Lo[1]
	}
	img := image.NewNRGBA(image.Rect(0, 0, int(iw), int(id)))
	for i := int32(0); i < iw; i++ {
		prev := int32(-1 << 20)
		for j := int32(0); j < id; j++ {
			b, y := top(p.Lo[0]+i*s, p.Lo[2]+j*s)
			if b == 0 {
				prev = -1 << 20
				continue
			}
			c, f := cols[b], int32(220)
			if prev > -1<<20 {
				f = min(262, max(165, 220+(y-prev)*18))
			}
			prev = y
			m := func(x uint8) uint8 { return uint8(min(255, int32(x)*f/235)) }
			img.SetNRGBA(int(i), int(j), color.NRGBA{m(c.R), m(c.G), m(c.B), 255})
		}
	}
	var out bytes.Buffer
	_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, img)
	return out.Bytes()
}
