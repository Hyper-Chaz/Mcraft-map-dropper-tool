package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/df-mc/go-nethernet"
	"github.com/df-mc/go-nethernet/discovery"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// Trace is a step-by-step record of the last attempt to join, for working out where it stopped. It never holds
// sign-in tokens or the contents of login packets.
type Trace struct {
	mu     sync.Mutex
	began  time.Time
	lines  []string
	last   string
	times  int
	land   []string // how reading the world went
	byHand []string // what happened with signs, beds and plants, kept apart so that joining can't crowd it out

	offered, answered, linked, loggedIn, started bool
}

var joinTrace = &Trace{began: time.Now()}

func (t *Trace) reset(what string) {
	t.mu.Lock()
	t.began, t.lines, t.last, t.times, t.land, t.byHand = time.Now(), nil, "", 0, nil, nil
	t.offered, t.answered, t.linked, t.loggedIn, t.started = false, false, false, false, false
	t.mu.Unlock()
	t.add("%s", what)
}

var secret = regexp.MustCompile(`[A-Za-z0-9_\-+/=.]{80,}`)

func (t *Trace) add(f string, a ...any) {
	s := secret.ReplaceAllString(fmt.Sprintf(f, a...), "...")
	if len(s) > 260 {
		s = s[:260] + "..."
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if s == t.last && len(t.lines) > 0 {
		t.times++
		t.lines[len(t.lines)-1] = fmt.Sprintf("%s  x%d", strings.TrimSuffix(t.lines[len(t.lines)-1], fmt.Sprintf("  x%d", t.times)), t.times+1)
		return
	}
	t.last, t.times = s, 0
	if len(t.lines) < 160 {
		t.lines = append(t.lines, fmt.Sprintf("%5.1fs %s", time.Since(t.began).Seconds(), s))
	}
}

// hand keeps a line about signs, beds and plants. An empty one starts a new list.
func (t *Trace) hand(s string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if s == "" {
		t.byHand = nil
	} else if len(t.byHand) < 40 {
		if len(s) > 700 {
			s = s[:700] + "..."
		}
		t.byHand = append(t.byHand, s)
	}
}

// see keeps a line about reading the world.
func (t *Trace) see(s string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.land) < 20 {
		t.land = append(t.land, s[:min(len(s), 400)])
	}
}

func (t *Trace) mark(b *bool) {
	t.mu.Lock()
	*b = true
	t.mu.Unlock()
}

func (t *Trace) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := strings.Join(t.lines, "\n")
	if len(t.byHand) > 0 {
		s = "MapDrop " + version + ". Signs, beds and plants:\n" + strings.Join(t.byHand, "\n") + "\n\nJoining:\n" + s
	}
	if len(t.land) > 0 {
		s = strings.Join(t.land, "\n") + "\n\n" + s
	}
	return s
}

// stage says in plain words how far the attempt got.
func (t *Trace) stage() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case t.started:
		return "It got into the world, but the world never finished loading."
	case t.loggedIn:
		return "The Xbox accepted MapDrop, but never sent the world."
	case t.linked:
		return "The two connected, but the Xbox never answered the login."
	case t.answered:
		return "The Xbox replied, but the direct connection between the two never opened."
	case t.offered:
		return "The Xbox never replied to the request to join."
	}
	return "The request to join was never sent."
}

// Enabled, Handle, WithAttrs and WithGroup let the networking libraries write to the trace.
type traceLog struct{ attrs []slog.Attr }

func (traceLog) Enabled(context.Context, slog.Level) bool { return true }
func (l traceLog) Handle(_ context.Context, r slog.Record) error {
	s := r.Message
	r.Attrs(func(a slog.Attr) bool {
		s += fmt.Sprintf(" %s=%v", a.Key, a.Value)
		return true
	})
	joinTrace.add("%s", s)
	return nil
}
func (l traceLog) WithAttrs(a []slog.Attr) slog.Handler { return l }
func (l traceLog) WithGroup(string) slog.Handler        { return l }

// tracedSignals notes the messages exchanged while the connection is being set up.
type tracedSignals struct{ *discovery.Listener }

func signalText(s *nethernet.Signal) string {
	switch s.Type {
	case nethernet.SignalTypeCandidate:
		return "address " + strings.Join(strings.Fields(s.Data)[:min(8, len(strings.Fields(s.Data)))], " ")
	case nethernet.SignalTypeError:
		return "error code " + s.Data
	}
	return fmt.Sprintf("%s (%d bytes)", s.Type, len(s.Data))
}

func (l tracedSignals) Signal(ctx context.Context, s *nethernet.Signal) error {
	err := l.Listener.Signal(ctx, s)
	if err != nil {
		joinTrace.add("couldn't send %s: %v", signalText(s), err)
	} else {
		joinTrace.add("sent %s", signalText(s))
		if s.Type == nethernet.SignalTypeOffer {
			joinTrace.mark(&joinTrace.offered)
		}
	}
	return err
}

type tracedNotifier struct{ nethernet.Notifier }

func (n tracedNotifier) NotifySignal(s *nethernet.Signal) bool {
	joinTrace.add("Xbox sent %s", signalText(s))
	if s.Type == nethernet.SignalTypeAnswer {
		joinTrace.mark(&joinTrace.answered)
	}
	return n.Notifier.NotifySignal(s)
}

func (l tracedSignals) Notify(n nethernet.Notifier) func() {
	return l.Listener.Notify(tracedNotifier{n})
}

var packetNames = sync.OnceValue(func() map[uint32]string {
	m := map[uint32]string{}
	for _, pool := range []packet.Pool{packet.NewServerPool(), packet.NewClientPool()} {
		for id, f := range pool {
			m[id] = reflect.TypeOf(f()).Elem().Name()
		}
	}
	return m
})

func tracePacket(h packet.Header, b []byte, _, _ net.Addr) {
	{
		joinTrace.mu.Lock()
		done := joinTrace.started && len(joinTrace.lines) > 120
		joinTrace.mu.Unlock()
		if done {
			return
		}
		n := packetNames()[h.PacketID]
		if n == "" {
			n = "packet " + strconv.Itoa(int(h.PacketID))
		}
		switch h.PacketID {
		case packet.IDRequestNetworkSettings:
			joinTrace.mark(&joinTrace.linked)
		case packet.IDStartGame:
			joinTrace.mark(&joinTrace.started)
		case packet.IDResourcePacksInfo:
			joinTrace.mark(&joinTrace.loggedIn)
		case packet.IDPlayStatus:
			if len(b) >= 4 {
				n += " " + strconv.Itoa(int(b[3])|int(b[0])<<24)
			}
		}
		joinTrace.add("packet %s (%d bytes)", n, len(b))
	}
}

func traceHost(h Host) string {
	return fmt.Sprintf("world on %s, guests %v, this app %s (protocol %d)", h.Version, h.Guest, protocol.CurrentVersion, protocol.CurrentProtocol)
}
