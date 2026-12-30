package main

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

var oneID = uuid.New() // Player One

// whereIs answers the questions about where a player is, in the two ways a console might. h.mu is held.
func (h *fakeXbox) whereIs(s string) []protocol.CommandOutputMessage {
	switch {
	case !strings.HasPrefix(s, "/querytarget ") && !strings.Contains(s, " run testforblock ~ ~ ~ "):
		return nil
	case !h.op:
		return []protocol.CommandOutputMessage{{Message: "commands.generic.unknown", Parameters: []string{"execute"}}}
	}
	h.asked++
	p := h.player
	switch {
	case h.asks == "all" && strings.HasPrefix(s, "/querytarget "):
		return []protocol.CommandOutputMessage{{Success: true, Message: "commands.querytarget.success", Parameters: []string{fmt.Sprintf(`[{"dimension":0,"position":{"x":%f,"y":%f,"z":%f},"uniqueId":"7","yRot":12.5}]`, p[0], p[1]+1.62, p[2])}}}
	case h.nowhere && !strings.Contains(s, "hasitem"):
		return []protocol.CommandOutputMessage{{Message: "commands.generic.noTargetMatch"}}
	case h.asks == "feet" && strings.Contains(s, `name="Player One"`):
		f := func(v float32) string { return fmt.Sprint(int(math.Floor(float64(v)))) }
		if strings.HasSuffix(s, " barrier") {
			if h.curt { // won't say where it looked
				return []protocol.CommandOutputMessage{{Message: "commands.execute.failed", Parameters: []string{"testforblock", "Player One"}}}
			}
			return []protocol.CommandOutputMessage{{Message: "commands.testforblock.failed.tile", Parameters: []string{f(p[0]), f(p[1]), f(p[2]), "Air", "Barrier"}}}
		}
		h.loud++
		return []protocol.CommandOutputMessage{{Success: true, Message: "commands.testforblock.success", Parameters: []string{f(p[0]), f(p[1]), f(p[2])}}}
	}
	return []protocol.CommandOutputMessage{{Message: "commands.generic.noTargetMatch"}}
}

// TestPeople follows a player out of the builder's sight and back, on consoles that will and won't say where they are.
func TestPeople(t *testing.T) {
	for _, way := range []string{"feet", "curt", "all", ""} {
		t.Run("asks "+way, func(t *testing.T) {
			h := startHost(t)
			h.flatten(40)
			h.land, h.asks = true, way
			if way == "curt" {
				h.asks, h.curt = "feet", true
			}
			h.player = [3]float32{10.5, -60, 10.5}
			s := testStudio(t, h)
			l := s.a.land()
			one := func() map[string]any {
				for _, p := range l.state()["players"].([]map[string]any) {
					if p["name"] == "Player One" {
						return p
					}
				}
				return nil
			}
			wait := func(what string, secs int, ok func(p map[string]any) bool) {
				t.Helper()
				var p map[string]any
				for i := 0; i < secs*10; i++ {
					if p = one(); ok(p) {
						return
					}
					time.Sleep(100 * time.Millisecond)
				}
				t.Fatalf("waited too long for %s: %v", what, p)
			}
			at := func(x float32) func(p map[string]any) bool {
				return func(p map[string]any) bool { return p != nil && p["x"] == x && p["old"] == nil }
			}
			move := func(x float32) {
				h.mu.Lock()
				h.player[0] = x
				g := h.guest
				h.mu.Unlock()
				if !h.away {
					_ = g.WritePacket(&packet.MovePlayer{EntityRuntimeID: 7, Position: [3]float32{x, -58.38, 10.5}})
				}
			}
			wait("the player", 5, at(10.5))
			move(14.5)
			wait("a step", 3, at(14.5))
			// out of sight: the console says they've gone, and nothing after that
			h.away = true
			_ = h.guest.WritePacket(&packet.RemoveActor{EntityUniqueID: 7})
			move(600.5)
			if way == "" {
				wait("it to say they were last seen here", 10, func(p map[string]any) bool { return p != nil && p["x"] == float32(14.5) && p["old"] == true })
			} else {
				wait("a far-off place", 9, at(600.5))
				move(820.5)
				wait("another", 6, at(820.5))
			}
			if p := l.nearby()["players"].([]map[string]any); len(p) != 2 || (p[1]["pos"] != nil) != (way != "") {
				t.Error("the Commands screen has", p)
			}
			// back in sight, under a new number
			h.away = false
			_ = h.guest.WritePacket(&packet.AddPlayer{UUID: uuid.New(), Username: "Player One", EntityRuntimeID: 77, Position: [3]float32{20.5, -60, 10.5}, AbilityData: protocol.AbilityData{EntityUniqueID: 7}})
			wait("them back", 3, at(20.5))
			_ = h.guest.WritePacket(&packet.MovePlayer{EntityRuntimeID: 77, Position: [3]float32{21.5, -58.38, 10.5}})
			wait("them moving again", 3, at(21.5))
			if n := len(l.state()["players"].([]map[string]any)); n != 2 {
				t.Error("there are", n, "players on the map")
			}
			// nobody looking at the app means no questions
			time.Sleep(4500 * time.Millisecond)
			h.mu.Lock()
			n := h.asked
			h.mu.Unlock()
			time.Sleep(4500 * time.Millisecond)
			if h.mu.Lock(); h.asked != n {
				t.Error("still asking with the app closed")
			}
			h.mu.Unlock()
			// gone from the world altogether
			_ = h.guest.WritePacket(&packet.PlayerList{Entries: []protocol.PlayerListEntry{{ActionType: protocol.PlayerListActionRemove, UUID: oneID}}})
			wait("them to be gone", 3, func(p map[string]any) bool { return p == nil })
			t.Log(n, "questions asked,", h.loud, "of them shown in everyone's chat")
			if way == "feet" && h.loud > 0 {
				t.Error("asking where someone is filled the chat")
			}
		})
	}
}
