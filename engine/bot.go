package main

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/df-mc/go-nethernet"
	"github.com/df-mc/go-nethernet/discovery"
	"github.com/go-gl/mathgl/mgl32"
	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/auth"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/login"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
	"golang.org/x/oauth2"
)

var quietLog = slog.New(slog.NewTextHandler(io.Discard, nil))

// Host is a world open on the home network.
type Host struct {
	ID      string `json:"id"`
	World   string `json:"world"`
	Owner   string `json:"owner"`
	Version string `json:"version"`
	Players int32  `json:"players"`
	Problem string `json:"problem,omitempty"`
	Newer   bool   `json:"newer,omitempty"` // it's on a later Minecraft than this app plays
	Guest   bool   `json:"guest"`           // accepts players who aren't signed in
	nonce   string
}

// Finder looks for open worlds. It also carries the signalling for joining one.
type Finder struct{ l *discovery.Listener }

func newFinder(target *net.UDPAddr) (*Finder, error) {
	l, err := discovery.ListenConfig{NetworkID: rand.Uint64(), BroadcastAddress: target, Log: quietLog}.Listen("")
	if err != nil {
		return nil, err
	}
	return &Finder{l}, nil
}

func (f *Finder) Hosts() []Host {
	out := []Host{}
	for id, b := range f.l.Responses() {
		var d discovery.ServerData
		if d.UnmarshalBinary(b) != nil {
			continue
		}
		h := Host{ID: strconv.FormatUint(id, 10), World: d.LevelName, Owner: d.ServerName, Version: d.Version, Players: d.PlayerCount, Guest: d.AcceptsSelfSignedAuth, nonce: d.Nonce}
		if d.Protocol > protocol.CurrentProtocol {
			h.Newer, h.Problem = true, fmt.Sprintf("This world is on Minecraft %s, and this MapDrop was made for %s. It needs a newer MapDrop.", d.Version, protocol.CurrentVersion)
		} else if d.Protocol < protocol.CurrentProtocol {
			h.Problem = fmt.Sprintf("This world is on Minecraft %s, and MapDrop needs %s. Update Minecraft on the console, then open the world again.", d.Version, protocol.CurrentVersion)
		}
		out = append(out, h)
	}
	return out
}

// Bot is a player in the world that runs commands.
type Bot struct {
	conn   *minecraft.Conn
	cancel context.CancelFunc
	ctx    context.Context

	mu       sync.Mutex
	pos      mgl32.Vec3
	tele     bool
	waiting  map[uuid.UUID]chan result
	err      error
	blind    atomic.Bool
	drops    atomic.Pointer[string]               // how the player last set the rule about broken blocks from here
	live     *live                                // the land and players the console shows the builder
	hand     atomic.Pointer[hands]                // set only while signs, beds and pots are done by hand, at the end of a build
	able     atomic.Pointer[protocol.AbilityData] // what the console lets the builder do
	last     [8]sentCmd                           // for working out why he left, if he's dropped
	lastN    int
	count    int // commands since countAt, and in the 10 seconds before
	countAt  time.Time
	long     int
	countWas int
	bye      atomic.Bool // he left because he was asked to
	awake    atomic.Bool // the console knows his loading screen has closed
}

type result struct {
	ok      bool
	message string
	params  []string
	more    []result // the rest of the reply, when it has several lines
}

// lan dials a world by its LAN id while giving the login a normal-looking server address, which hosts may check.
//
// The game leaves its identity out of the request when it joins over a home network, and proves who it is at login
// instead. That matters for more than style: with it, the request no longer fits in one network packet, and consoles
// throw away packets that arrive in pieces.
type lan struct {
	minecraft.NetherNet
	id       string
	identity bool
}

func (n lan) DialContext(ctx context.Context, _ string) (net.Conn, error) {
	return n.NetherNet.DialContext(ctx, n.id)
}

func (n lan) DialContextIdentity(ctx context.Context, _ string, token string, key *ecdsa.PrivateKey) (net.Conn, error) {
	if !n.identity {
		return n.NetherNet.DialContext(ctx, n.id)
	}
	return n.NetherNet.DialContextIdentity(ctx, n.id, token, key)
}

func (n lan) PingContext(context.Context, string) ([]byte, error) {
	return nil, errors.New("not used on a LAN")
}

func join(ctx context.Context, f *Finder, h Host, src oauth2.TokenSource) (*Bot, error) {
	who := "guest"
	if src != nil {
		who = "signed in"
	}
	discovery.Trace = joinTrace.add
	var err error
	for i, w := range []way{{}, {bundled: true}, {identity: true}} {
		joinTrace.add("--- joining as %s, %s; %s", who, w, traceHost(h))
		var b *Bot
		if b, err = joinOnce(ctx, f, h, src, w); err == nil {
			return b, nil
		}
		joinTrace.add("failed: %v", err)
		joinTrace.mu.Lock()
		silent := !joinTrace.answered && !joinTrace.linked
		joinTrace.mu.Unlock()
		if !silent || localFault(err) || i == 2 {
			break
		}
	}
	return nil, err
}

// way is one form of the request to join. The first is the game's own; the others are only tried if it's ignored.
type way struct {
	bundled  bool // addresses inside the request instead of after it
	identity bool // identity inside the request, as for joins over the internet
}

func (w way) String() string {
	switch {
	case w.bundled:
		return "short request with addresses in it"
	case w.identity:
		return "long request with identity"
	}
	return "short request"
}

func joinOnce(ctx context.Context, f *Finder, h Host, src oauth2.TokenSource, w way) (*Bot, error) {
	lg := slog.New(traceLog{})
	d := minecraft.Dialer{
		TokenSource:  src,
		ErrorLog:     lg,
		PacketFunc:   tracePacket,
		ClientData:   login.ClientData{Nonce: h.nonce, DeviceModel: "MapDrop"},
		IdentityData: login.IdentityData{DisplayName: "Brickie", Identity: uuid.NewString()},
		DownloadResourcePack: func(uuid.UUID, string, int, int) bool {
			return false
		},
	}
	dctx, stop := context.WithTimeout(ctx, 75*time.Second)
	defer stop()
	// The first reply comes at once or not at all, so don't wait the full time for it.
	quiet := time.AfterFunc(12*time.Second, func() {
		joinTrace.mu.Lock()
		silent := !joinTrace.answered && !joinTrace.linked
		joinTrace.mu.Unlock()
		if silent {
			stop()
		}
	})
	defer quiet.Stop()
	c, err := d.DialContextNetwork(dctx, lan{minecraft.NetherNet{Signaling: tracedSignals{f.l}, Dialer: nethernet.Dialer{API: rtcAPI(), Log: lg, DisableTrickleICE: w.bundled, AllowIdentitylessServer: true}}, h.ID, w.identity}, "0.0.0.0:19132")
	if err != nil {
		return nil, err
	}
	if err := c.DoSpawnContext(dctx); err != nil {
		_ = c.Close()
		return nil, err
	}
	b := &Bot{conn: c, waiting: map[uuid.UUID]chan result{}, pos: c.GameData().PlayerPosition}
	b.ctx, b.cancel = context.WithCancel(context.Background())
	b.live = newLive(c, func() mgl32.Vec3 {
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.pos
	})
	go b.live.ask(b.ctx)
	go b.live.prove(b.ctx, b)
	go b.live.follow(b.ctx, b)
	go b.read()
	go b.tick()
	return b, nil
}

func (b *Bot) Close() {
	b.bye.Store(true)
	b.cancel()
	_ = b.conn.Close()
}

// Name is how the builder shows up in the Xbox's player list.
func (b *Bot) Name() string { return b.conn.IdentityData().DisplayName }

func (b *Bot) fail(err error) {
	b.mu.Lock()
	if b.err == nil {
		b.err = err
	}
	b.mu.Unlock()
	b.cancel()
}

func (b *Bot) Err() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.err
}

func (b *Bot) read() {
	self := b.conn.GameData().EntityRuntimeID
	for {
		pk, err := b.conn.ReadPacket()
		if err != nil {
			b.fail(err)
			return
		}
		if h := b.hand.Load(); h != nil {
			h.see(pk)
		}
		b.live.see(pk)
		b.live.watch(pk)
		b.live.meet(pk)
		switch p := pk.(type) {
		case *packet.CommandOutput:
			r := result{ok: p.SuccessCount > 0}
			if len(p.OutputMessages) > 0 {
				m := p.OutputMessages[0]
				r.message, r.params = strings.TrimPrefix(m.Message, "%"), m.Parameters
				r.ok = r.ok || m.Success
				for _, m := range p.OutputMessages[1:] {
					r.more = append(r.more, result{message: strings.TrimPrefix(m.Message, "%"), params: m.Parameters})
				}
			}
			b.mu.Lock()
			ch := b.waiting[p.CommandOrigin.UUID]
			delete(b.waiting, p.CommandOrigin.UUID)
			b.mu.Unlock()
			if ch != nil {
				ch <- r
			}
		case *packet.MovePlayer:
			if p.EntityRuntimeID == self {
				b.mu.Lock()
				b.pos, b.tele = p.Position, true
				b.mu.Unlock()
			}
		case *packet.UpdateAbilities:
			b.may(p)
		case *packet.CorrectPlayerMovePrediction:
			b.mu.Lock()
			b.pos = p.Position
			b.mu.Unlock()
		case *packet.NetworkStackLatency:
			if p.NeedsResponse {
				_ = b.conn.WritePacket(&packet.NetworkStackLatency{Timestamp: p.Timestamp})
			}
		}
	}
}

// tick reports a player who stands still, which is what the host expects from a connected game.
func (b *Bot) tick() {
	t := time.NewTicker(time.Second / 20)
	defer t.Stop()
	for n := uint64(0); ; n++ {
		select {
		case <-b.ctx.Done():
			return
		case <-t.C:
		}
		in := protocol.NewInputFlags(packet.InputFlagCount)
		in.Set(packet.InputFlagBlockBreakingDelayEnabled)
		b.mu.Lock()
		if b.tele {
			in.Set(packet.InputFlagHandledTeleport)
			b.tele = false
		}
		pos := b.pos
		b.mu.Unlock()
		pk := &packet.PlayerAuthInput{Position: pos, InputData: in, InputMode: packet.InputModeTouch, PlayMode: packet.PlayModeNormal, InteractionModel: packet.InteractionModelTouch, Tick: n}
		if h := b.hand.Load(); h != nil {
			h.pose(pk)
		}
		if b.conn.WritePacket(pk) != nil {
			return
		}
	}
}

var errNoReply = errors.New("no reply")

// lineMost is the longest command a console takes. Send a longer one and it stops answering, then drops the builder about a
// second later without a word. Seen on a real Xbox on 1 January 2027: 503 characters were answered, 575 weren't.
const lineMost = 512

// send writes a command and returns the channel its result arrives on. One that's too long isn't sent: the result says so.
func (b *Bot) send(cmd string) (uuid.UUID, chan result, error) {
	id, ch := uuid.New(), make(chan result, 1)
	if len(cmd) > lineMost {
		ch <- result{message: "mapdrop.tooBig"}
		return id, ch, nil
	}
	b.mu.Lock()
	b.waiting[id] = ch
	b.noted(cmd)
	b.mu.Unlock()
	err := b.conn.WritePacket(&packet.CommandRequest{CommandLine: cmd, CommandOrigin: protocol.CommandOrigin{Origin: protocol.CommandOriginPlayer, UUID: id}, Version: "latest"})
	return id, ch, err
}

func (b *Bot) drop(id uuid.UUID) {
	b.mu.Lock()
	delete(b.waiting, id)
	b.mu.Unlock()
}

// Do runs one command and waits for its result.
func (b *Bot) Do(ctx context.Context, cmd string, wait time.Duration) (result, error) {
	id, ch, err := b.send(cmd)
	if err != nil {
		return result{}, err
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case r := <-ch:
		return r, nil
	case <-t.C:
		b.drop(id)
		return result{}, errNoReply
	case <-ctx.Done():
		return result{}, ctx.Err()
	case <-b.ctx.Done():
		return result{}, b.Err()
	}
}

type verdict int

const (
	vDone verdict = iota
	vRetry
	vSlow
	vStop
	vFailed
)

func judge(r result) verdict {
	m := r.message
	has := func(ss ...string) bool {
		for _, s := range ss {
			if strings.HasSuffix(m, s) {
				return true
			}
		}
		return false
	}
	switch {
	case has("generic.disabled", "generic.unknown", "generic.error.permissions"):
		return vStop
	case has("too.many.requests", "generic.running"):
		return vSlow
	case has("outOfWorld", "NotLoaded", "chunk.notFound"):
		return vRetry
	case r.ok, has("fill.failed", "setblock.noChange", "success"), strings.Contains(m, "tp.success"): // tp.success.coordinates, for one
		return vDone
	}
	return vFailed
}

func stopReason(r result, name string) error {
	if strings.HasSuffix(r.message, "generic.disabled") {
		return errors.New("Cheats are off in this world. Turn them on in the world's settings on the Xbox, then press Build again.")
	}
	return fmt.Errorf("%s isn't allowed to run commands yet. On the Xbox, pause the game, pick %s in the player list, set it to Operator, then press Build again.", name, name)
}

// Progress is shown in the app and saved, so that a build can carry on after a dropped connection.
type Progress struct {
	Done    int      `json:"done"`
	Total   int      `json:"total"`
	Failed  int      `json:"failed"`
	Rate    float64  `json:"rate"` // commands per second
	Phase   string   `json:"phase"`
	Samples []string `json:"samples"`
}

type runner struct {
	bot  *Bot
	plan *Plan
	off  [3]int32
	from int // commands already done
	note func(Progress)
}

var phases = [...]string{"Placing walls, floors and ground", "Adding doors, torches and details", "Filling water and lava"}

// tileDrops is how the player has the rule about broken blocks set, which a build switches off for a while.
func (b *Bot) tileDrops() string {
	if d := b.drops.Load(); d != nil {
		return *d
	}
	for _, g := range b.conn.GameData().GameRules {
		if strings.EqualFold(g.Name, "dotiledrops") && g.Value == false {
			return "false"
		}
	}
	return "true"
}

func (r *runner) run(ctx context.Context) error {
	pr := Progress{Done: r.from, Total: r.plan.Total}
	probe, err := r.bot.Do(ctx, "/tp @s ~ ~ ~", 10*time.Second)
	switch {
	case errors.Is(err, errNoReply):
		return errors.New("The world isn't answering commands. Check that cheats are on, then try again.")
	case err != nil:
		return err
	case judge(probe) == vStop:
		return stopReason(probe, r.bot.Name())
	}
	drops := r.bot.tileDrops()
	do := func(c string) { _, _ = r.bot.Do(ctx, c, 5*time.Second) }
	do("/gamemode creative @s")
	do("/gamerule dotiledrops false")
	defer func() {
		// Leave the world as it was, whatever happened.
		c, stop := context.WithTimeout(context.Background(), 4*time.Second)
		defer stop()
		_, _ = r.bot.Do(c, "/tickingarea remove mapdrop", 2*time.Second)
		_, _ = r.bot.Do(c, "/gamerule dotiledrops "+drops, 2*time.Second)
	}()
	skip, window, ceiling := r.from, 8.0, 128.0
	began, first := time.Now(), r.from
	for _, s := range r.plan.Steps {
		if skip >= len(s.Ops) {
			skip -= len(s.Ops)
			continue
		}
		ops := s.Ops[skip:]
		skip = 0
		pr.Phase = phases[s.Pass]
		x, z := s.RX*regionSize+r.off[0], s.RZ*regionSize+r.off[2]
		y := min(r.plan.Hi[1]+r.off[1]+8, 316)
		do("/tickingarea remove mapdrop")
		do(fmt.Sprintf("/tickingarea add %d 0 %d %d 0 %d mapdrop true", x, z, x+regionSize-1, z+regionSize-1))
		do(fmt.Sprintf("/tp @s %d %d %d", x+regionSize/2, y, z+regionSize/2))

		// Later boxes are painted over earlier ones, so order matters. When the game refuses a command, everything
		// from that command on is sent again, and progress only ever counts an unbroken run of finished commands.
		type reply struct {
			i   int
			r   result
			err error
		}
		replies := make(chan reply, 256)
		acked := make([]bool, len(ops))
		tries := map[int]int{}
		next, base, flying, back := 0, 0, 0, -1
		loadedAt, start := time.Now(), pr.Done
		var hold, cut time.Time
		for base < len(ops) {
			if back >= 0 && flying == 0 {
				clear(acked[back:])
				next, back = back, -1
			}
			for back < 0 && next < len(ops) && flying < int(window) && !time.Now().Before(hold) {
				i := next
				next++
				id, ch, err := r.bot.send(ops[i].Command(r.plan.States, r.off))
				if err != nil {
					return err
				}
				flying++
				go func() {
					t := time.NewTimer(20 * time.Second)
					defer t.Stop()
					select {
					case res := <-ch:
						replies <- reply{i: i, r: res}
					case <-t.C:
						r.bot.drop(id)
						replies <- reply{i: i, err: errNoReply}
					case <-r.bot.ctx.Done():
					case <-ctx.Done():
					}
				}()
			}
			var wake <-chan time.Time
			if d := time.Until(hold); d > 0 && flying == 0 {
				wake = time.After(d)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-r.bot.ctx.Done():
				return r.bot.Err()
			case <-wake:
			case a := <-replies:
				flying--
				v := vRetry
				if a.err == nil {
					v = judge(a.r)
				}
				if v == vRetry || v == vSlow {
					tries[a.i]++
					switch {
					case v == vRetry: // not loaded yet, or no answer
						hold = time.Now().Add(400 * time.Millisecond)
					case time.Since(cut) > 300*time.Millisecond: // the game is saturated: ease off once per burst
						ceiling = max(4, window)
						window, cut = max(2, window*0.7), time.Now()
						hold = time.Now().Add(100 * time.Millisecond)
					}
					// Loading an area can take a while. After that, a block that still can't be placed is reported.
					if v == vSlow || time.Since(loadedAt) < 45*time.Second || a.err != nil && tries[a.i] < 3 {
						if back < 0 || a.i < back {
							back = a.i
						}
						continue
					}
					v = vFailed
				}
				switch v {
				case vStop:
					return stopReason(a.r, r.bot.Name())
				case vFailed:
					if !acked[a.i] {
						pr.Failed++
						if len(pr.Samples) < 12 {
							pr.Samples = append(pr.Samples, fmt.Sprintf("%s  (%s %s)", ops[a.i].Command(r.plan.States, r.off), strings.TrimPrefix(a.r.message, "commands."), strings.Join(a.r.params, " ")))
						}
					}
				default:
					if window < ceiling*0.8 {
						window = min(128, window+0.5)
					} else {
						ceiling = min(128, ceiling+1/window)
						window = min(128, window+1/window)
					}
				}
				acked[a.i] = true
				limit := len(ops)
				if back >= 0 {
					limit = back
				}
				for base < limit && acked[base] {
					base++
				}
				pr.Done = start + base
				if s := time.Since(began).Seconds(); s > 12 {
					pr.Rate = float64(pr.Done-first) / s
				}
				r.note(pr)
			}
		}
	}
	return nil
}

// Account is an optional Microsoft account for the builder. The password is only ever typed on Microsoft's own page.
type Account struct {
	file string
	mu   sync.Mutex
	src  oauth2.TokenSource
	Code string
	URL  string
	Err  string
	stop context.CancelFunc
}

func openAccount(dir string) *Account {
	a := &Account{file: filepath.Join(dir, "account.json")}
	if b, err := os.ReadFile(a.file); err == nil {
		var t oauth2.Token
		if json.Unmarshal(b, &t) == nil {
			a.src = &savedSource{src: auth.RefreshTokenSourceWriter(&t, io.Discard), file: a.file}
		}
	}
	return a
}

type savedSource struct {
	src  oauth2.TokenSource
	file string
	last string
	mu   sync.Mutex
}

func (s *savedSource) Token() (*oauth2.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, err := s.src.Token()
	if err == nil && t.AccessToken != s.last {
		s.last = t.AccessToken
		if b, e := json.Marshal(t); e == nil {
			_ = os.WriteFile(s.file, b, 0o600)
		}
	}
	return t, err
}

var codeRe = regexp.MustCompile(`Authenticate at (\S+) using the code (\S+?)\.`)

type codeWriter struct{ a *Account }

func (w codeWriter) Write(p []byte) (int, error) {
	if m := codeRe.FindSubmatch(p); m != nil {
		w.a.mu.Lock()
		w.a.URL, w.a.Code = string(m[1]), string(m[2])
		w.a.mu.Unlock()
	}
	return len(p), nil
}

func (a *Account) SignIn() {
	a.SignOut()
	ctx, stop := context.WithTimeout(context.Background(), 14*time.Minute)
	a.mu.Lock()
	a.stop = stop
	a.mu.Unlock()
	go func() {
		defer stop()
		t, err := auth.RequestLiveTokenContext(ctx, codeWriter{a})
		a.mu.Lock()
		defer a.mu.Unlock()
		a.Code, a.URL = "", ""
		if err != nil {
			if ctx.Err() == nil {
				a.Err = "Couldn't sign in: " + err.Error()
			}
			return
		}
		if b, e := json.Marshal(t); e == nil {
			_ = os.WriteFile(a.file, b, 0o600)
		}
		a.src = &savedSource{src: auth.RefreshTokenSourceWriter(t, io.Discard), file: a.file}
	}()
}

func (a *Account) SignOut() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stop != nil {
		a.stop()
	}
	a.src, a.Code, a.URL, a.Err = nil, "", "", ""
	_ = os.Remove(a.file)
}

func (a *Account) Source() oauth2.TokenSource {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.src
}
