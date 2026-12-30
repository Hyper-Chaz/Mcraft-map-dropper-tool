package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"time"
)

// When the builder leaves without being asked to, this writes down why, as far as it can be known: what the console said,
// what he was doing, and whether it was MapDrop itself that stopped. It's kept in a file, because by the time the player
// copies a report they've often joined again or opened the app afresh.

type sentCmd struct {
	at time.Time
	s  string
}

// noted keeps the last few commands, and how many there were lately. b.mu is held.
func (b *Bot) noted(cmd string) {
	now := time.Now()
	if now.Sub(b.countAt) > 10*time.Second {
		b.countWas, b.count, b.long, b.countAt = b.count, 0, 0, now
	}
	b.count++
	b.long = max(b.long, len(cmd))
	b.last[b.lastN%len(b.last)] = sentCmd{now, cmd}
	b.lastN++
}

var named = regexp.MustCompile(`"[^"]*"`)

// plainly shortens a command for the report, without anyone's name or what was said.
func plainly(c string) string {
	n := len(c)
	f := strings.Fields(c)
	if len(f) > 0 && strings.Contains("/tell /msg /w /me /say /tellraw /title /titleraw", f[0]) {
		return fmt.Sprintf("%s ... (%d characters)", f[0], n)
	}
	if c = named.ReplaceAllString(c, `"..."`); len(c) > 150 {
		c = c[:150] + "..."
	}
	return fmt.Sprintf("%s (%d characters)", c, n)
}

func (a *app) boxFile(n string) string { return filepath.Join(a.dir, n) }

// box adds an entry to what's kept, newest first.
func (a *app) box(s string) {
	old, _ := os.ReadFile(a.boxFile("left.txt"))
	l := append([]string{time.Now().Format("2 Jan 15:04:05") + ", MapDrop " + version + ": " + s}, strings.Split(strings.TrimSpace(string(old)), "\n\n")...)
	_ = os.WriteFile(a.boxFile("left.txt"), []byte(strings.TrimSpace(strings.Join(l[:min(len(l), 4)], "\n\n"))), 0o600)
}

func (a *app) boxReport() string {
	b, _ := os.ReadFile(a.boxFile("left.txt"))
	if len(b) == 0 {
		return ""
	}
	return "When Brickie left without being asked, newest first:\n" + string(b) + "\n\n"
}

// openBox looks for signs that MapDrop stopped while the builder was in a world last time, then has the next crash written
// to a file.
func (a *app) openBox() {
	crash, _ := os.ReadFile(a.boxFile("crash.txt"))
	var was struct {
		Since, Seen int64
		Doing       string
	}
	if b, err := os.ReadFile(a.boxFile("inside.json")); err == nil && json.Unmarshal(b, &was) == nil {
		s := fmt.Sprintf("MapDrop itself stopped while Brickie was in the world. He'd been in for %d s. It was last known to be running at %s, %s.", was.Seen-was.Since, time.Unix(was.Seen, 0).Format("15:04:05"), was.Doing)
		if len(crash) == 0 {
			s += " It didn't crash, so the phone stopped it or the app was closed."
		}
		a.box(s)
	}
	if len(crash) > 0 {
		a.box("MapDrop crashed:\n" + strings.ReplaceAll(string(crash[:min(len(crash), 1800)]), "\n\n", "\n"))
	}
	_ = os.Remove(a.boxFile("inside.json"))
	if f, err := os.Create(a.boxFile("crash.txt")); err == nil {
		_ = debug.SetCrashOutput(f, debug.CrashOptions{})
		_ = f.Close()
	}
}

// doing says what the builder is up to, for the record.
func (a *app) doing(b *Bot) string {
	a.mu.Lock()
	busy, run := a.busy, a.running
	a.mu.Unlock()
	switch {
	case b.live.looking():
		return "looking in a bag"
	case run:
		return "building"
	case busy != "":
		return "busy: " + busy
	}
	return "not doing anything"
}

// watchOver stays with the builder until he leaves, and writes down why if nobody asked him to.
func (a *app) watchOver(b *Bot) {
	since, doing := time.Now(), "just joined"
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		j, _ := json.Marshal(map[string]any{"Since": since.Unix(), "Seen": time.Now().Unix(), "Doing": doing})
		_ = os.WriteFile(a.boxFile("inside.json"), j, 0o600)
		select {
		case <-t.C:
			doing = a.doing(b)
			continue
		case <-b.ctx.Done():
		}
		break
	}
	_ = os.Remove(a.boxFile("inside.json"))
	time.Sleep(300 * time.Millisecond) // the reason can arrive a moment after the connection goes
	if b.bye.Load() {
		return
	}
	b.mu.Lock()
	var l []string
	for i := max(0, b.lastN-len(b.last)); i < b.lastN; i++ {
		c := b.last[i%len(b.last)]
		l = append(l, fmt.Sprintf("  %.1f s before: %s", time.Since(c.at).Seconds(), plainly(c.s)))
	}
	n, was, long, err := b.count, b.countWas, b.long, b.err
	waiting := len(b.waiting)
	b.mu.Unlock()
	look, ago := b.live.lastLook()
	s := fmt.Sprintf("The console dropped Brickie after %.0f s, while %s. The reason given was: %v\n%d commands in the last few seconds and %d in the 10 before, longest %d, %d without an answer.", time.Since(since).Seconds(), doing, err, n, was, long, waiting)
	if look != "" {
		s += fmt.Sprintf("\nHe finished looking in a bag %.0f s before: %s", ago.Seconds(), look)
	}
	a.box(s + "\nThe last ones were:\n" + strings.Join(l, "\n"))
	if look != "" && ago < 20*time.Second { // it came just after a look, so be careful with the next one
		a.studio.mu.Lock()
		if c := &a.studio.conf; !a.studio.shyNew {
			c.Shy, c.ShyIn, a.studio.shyNew = c.Shy+1, version, true
			a.studio.saveConf()
		}
		a.studio.mu.Unlock()
	}
}

// lastLook is how the last finished look in a bag went, and how long ago that was.
func (l *live) lastLook() (string, time.Duration) {
	l.folk.mu.Lock()
	defer l.folk.mu.Unlock()
	return l.folk.look, time.Since(l.folk.lookAt)
}
