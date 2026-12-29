package main

import (
	"strings"
	"time"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// Someone who has just joined stands behind a loading screen until their game says it has closed. Until then the console
// quietly throws away whatever they do by hand, though it still runs their commands. A game says so by itself; until 0.15.1
// Brickie never did, so every tap on a sign went nowhere and signs stayed blank. It's said just before the first thing is
// done by hand, and once is enough.

// wake says the builder's loading screen has closed, and waits for the console to let him use his hands.
func (b *Bot) wake() {
	if b.awake.Swap(true) {
		return
	}
	say := func(kinds ...int32) {
		_ = b.conn.WritePacket(&packet.Interact{ActionType: packet.InteractActionMouseOverEntity})
		for _, k := range kinds {
			_ = b.conn.WritePacket(&packet.ServerBoundLoadingScreen{Type: k})
		}
	}
	before := b.layers()
	say(packet.LoadingScreenTypeEnd)
	if !b.free(1500*time.Millisecond) && strings.Contains(before, "loading") {
		say(packet.LoadingScreenTypeStart, packet.LoadingScreenTypeEnd) // as a game does from the start
		b.free(1500 * time.Millisecond)
	}
	joinTrace.hand("Told the console the loading screen has closed. What Brickie may do, before: " + before + "; after: " + b.layers())
}

// free waits until the console has taken the loading screen's limits off.
func (b *Bot) free(wait time.Duration) bool {
	for end := time.Now().Add(wait); time.Now().Before(end) && b.ctx.Err() == nil; time.Sleep(50 * time.Millisecond) {
		if a := b.able.Load(); a != nil && !strings.Contains(b.layers(), "loading") {
			time.Sleep(100 * time.Millisecond)
			return true
		}
	}
	return false
}

// may keeps what the console says the builder is allowed to do.
func (b *Bot) may(k *packet.UpdateAbilities) {
	if k.AbilityData.EntityUniqueID == b.conn.GameData().EntityUniqueID {
		b.able.Store(&k.AbilityData)
	}
}

// layers names the sets of rules the console has put on the builder.
func (b *Bot) layers() string {
	a := b.able.Load()
	if a == nil {
		return "not told"
	}
	var out []string
	for _, l := range a.Layers {
		n := map[uint16]string{protocol.AbilityLayerTypeCustomCache: "cache", protocol.AbilityLayerTypeBase: "base", protocol.AbilityLayerTypeSpectator: "spectator", protocol.AbilityLayerTypeCommands: "commands", protocol.AbilityLayerTypeEditor: "editor", protocol.AbilityLayerTypeLoadingScreen: "loading screen"}[l.Type]
		if n == "" {
			n = "other"
		}
		if l.Type != protocol.AbilityLayerTypeLoadingScreen && l.Abilities&protocol.AbilityBuild != 0 && l.Values&protocol.AbilityBuild == 0 {
			n += " (no building)"
		}
		out = append(out, n)
	}
	return strings.Join(out, ", ")
}

// flying says whether the console has the builder in the air.
func (b *Bot) flying() bool {
	if a := b.able.Load(); a != nil {
		for _, l := range a.Layers {
			if l.Type == protocol.AbilityLayerTypeBase && l.Values&protocol.AbilityFlying != 0 {
				return true
			}
		}
	}
	return false
}
