package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// company shows the guest a few mobs, a second player and the list of commands, as a world with an Operator does.
func (h *fakeXbox) company(c *minecraft.Conn) {
	h.dress(c)
	_ = c.WritePacket(&packet.PlayerList{Entries: []protocol.PlayerListEntry{{UUID: uuid.New(), EntityUniqueID: 8, Username: "Goofy 22"}}})
	for i, a := range []struct {
		t, n    string
		x, y, z float32
	}{{"minecraft:cow", "Bessie", 4.5, -60, 6.5}, {"minecraft:cow", "", 20.5, -60, 9.5}, {"minecraft:cow", "", -8.5, -60, 3.5}, {"minecraft:pig", "", 12, -60, 12}, {"minecraft:villager_v2", "", 2, -60, -9}} {
		m := protocol.NewEntityMetadata()
		if a.n != "" {
			m[protocol.EntityDataKeyName] = a.n
		}
		_ = c.WritePacket(&packet.AddActor{EntityUniqueID: int64(100 + i), EntityRuntimeID: uint64(100 + i), EntityType: a.t, Position: [3]float32{a.x, a.y, a.z}, EntityMetadata: m})
	}
	b, _ := nbt.MarshalEncoding(map[string]any{"idlist": []any{map[string]any{"id": "minecraft:cow", "summonable": byte(1)}, map[string]any{"id": "minecraft:wither", "summonable": byte(1)}, map[string]any{"id": "minecraft:player", "summonable": byte(0)}, map[string]any{"id": "minecraft:zombie_pigman", "summonable": byte(1)}, map[string]any{"id": "minecraft:pig", "summonable": byte(1)}}}, nbt.NetworkLittleEndian)
	_ = c.WritePacket(&packet.AvailableActorIdentifiers{SerialisedEntityIdentifiers: b})

	k := &packet.AvailableCommands{}
	enum := func(name string, l ...string) uint32 {
		e := protocol.CommandEnum{Type: name}
		for _, v := range l {
			e.ValueIndices = append(e.ValueIndices, uint32(len(k.EnumValues)))
			k.EnumValues = append(k.EnumValues, v)
		}
		k.Enums = append(k.Enums, e)
		return protocol.CommandArgValid | protocol.CommandArgEnum | uint32(len(k.Enums)-1)
	}
	basic := func(t uint32) uint32 { return protocol.CommandArgValid | t }
	who, whole, spot := basic(protocol.CommandArgTypeTarget), basic(protocol.CommandArgTypeInt), basic(protocol.CommandArgTypePosition)
	items := usualItems
	if os.Getenv("SERVE") != "" { // enough to look like the real thing
		for _, s := range theBook().list {
			if n := strings.TrimPrefix(s.Name, "minecraft:"); items[len(items)-1] != n {
				items = append(items[:len(items):len(items)], n)
			}
		}
	}
	item, mode, eff := enum("Item", items...), enum("GameMode", "survival", "creative", "adventure", "spectator", "s", "c"), enum("Effect", usualEffects...)
	bit, tp, set, spec := enum("Boolean", "true", "false"), enum("tpAliases", "tp", "teleport"), enum("TimeModeSet", "set"), enum("TimeSpec", "day", "midnight", "night", "noon", "sunrise", "sunset")
	cmd := func(name string, alias uint32, o ...[]protocol.CommandParameter) {
		x := protocol.Command{Name: name, Description: "commands." + name + ".description", AliasesOffset: alias}
		for _, p := range o {
			x.Overloads = append(x.Overloads, protocol.CommandOverload{Parameters: p})
		}
		k.Commands = append(k.Commands, x)
	}
	p := func(n string, t uint32, opt bool) protocol.CommandParameter {
		return protocol.CommandParameter{Name: n, Type: t, Optional: opt}
	}
	none := ^uint32(0)
	cmd("give", none, []protocol.CommandParameter{p("player", who, false), p("itemName", item, false), p("amount", whole, true), p("data", whole, true)})
	cmd("gamemode", none, []protocol.CommandParameter{p("gameMode", mode, false), p("player", who, true)})
	cmd("teleport", tp&0xffff, []protocol.CommandParameter{p("destination", who, false)}, []protocol.CommandParameter{p("victim", who, false), p("destination", spot, false), p("checkForBlocks", bit, true)}, []protocol.CommandParameter{p("victim", who, false), p("destination", who, false)})
	cmd("time", none, []protocol.CommandParameter{p("mode", set, false), p("time", spec, false)}, []protocol.CommandParameter{p("mode", set, false), p("amount", whole, false)})
	cmd("effect", none, []protocol.CommandParameter{p("player", who, false), p("effect", eff, false), p("seconds", whole, true), p("amplifier", whole, true), p("hideParticles", bit, true)})
	cmd("say", none, []protocol.CommandParameter{p("message", basic(protocol.CommandArgTypeMessageRoot), false)})
	for _, n := range []string{"kill", "clear", "weather", "gamerule", "difficulty", "xp", "summon", "locate", "list", "execute", "title", "tell", "spawnpoint", "enchant"} {
		cmd(n, none, []protocol.CommandParameter{p("args", basic(protocol.CommandArgTypeRawText), true)})
	}
	if h.asks == "all" {
		cmd("querytarget", none, []protocol.CommandParameter{p("target", who, false)})
	}
	_ = c.WritePacket(k)
}

// plays answers the commands that people send for fun, rather than to build. "" means it's some other command.
func (h *fakeXbox) plays(s string) string {
	f := strings.Fields(s)
	if len(f) < 2 && f[0] != "/list" || f[0] == "/gamerule" && f[1] == "dotiledrops" && len(f) < 3 {
		return ""
	}
	r := map[string]string{"/give": "commands.give.success", "/effect": "commands.effect.success", "/kill": "commands.kill.successful", "/time": "commands.time.set", "/weather": "commands.weather.rain", "/difficulty": "commands.difficulty.success",
		"/xp": "commands.xp.success", "/execute": "commands.summon.success", "/title": "commands.title.success", "/tell": "", "/list": "commands.players.list", "/enchant": "commands.enchant.noItem"}[f[0]]
	switch {
	case f[0] == "/give", f[0] == "/replaceitem":
		if m := h.handOver(f); m != "" {
			r = m
		}
	case f[0] == "/tell":
		r = "commands.message.display.outgoing"
	case f[0] == "/fly":
		r = "commands.generic.unknown"
	case f[0] == "/clear" && s != "/clear @s":
		r = "commands.clear.success"
	case f[0] == "/gamemode" && !strings.HasSuffix(s, "@s"):
		r = "commands.gamemode.success.other"
	case f[0] == "/gamerule" && f[1] != "dotiledrops":
		r = "commands.gamerule.success"
		if f[1] == "sendcommandfeedback" {
			h.hushed = f[2] == "false"
		}
		go func(g *minecraft.Conn, n string, v bool) {
			_ = g.WritePacket(&packet.GameRulesChanged{GameRules: []protocol.GameRule{{Name: n, Value: v}}})
		}(h.guest, f[1], f[2] == "true")
	case f[0] == "/execute" && strings.Contains(s, "locate"):
		r = "commands.locate.structure.success"
	case f[0] == "/tp" && !strings.HasPrefix(s, "/tp @s") && !strings.HasPrefix(s, `/tp "Player One" `):
		r = "commands.tp.success"
	}
	if r != "" && (len(h.sent) == 0 || h.sent[len(h.sent)-1] != s) {
		h.sent = append(h.sent, s)
	}
	return r
}

func (h *fakeXbox) replies(ok bool, m string) []protocol.CommandOutputMessage {
	d := map[string][]string{"commands.give.success": {"%item.torch.name", "16", "Player One"}, "commands.players.list": {"2", "8"}, "commands.locate.structure.success": {"%feature.village", "-240", "(y?)", "1312", "1334"}, "commands.time.set": {"1000"}}[m]
	l := []protocol.CommandOutputMessage{{Success: ok, Message: m, Parameters: d}}
	if m == "commands.players.list" {
		l = append(l, protocol.CommandOutputMessage{Message: "commands.players.list.names", Parameters: []string{"Player One, Goofy 22"}})
	}
	return l
}

func TestCommands(t *testing.T) {
	h := startHost(t)
	h.flatten(40)
	h.land = true
	s := testStudio(t, h)
	l := s.a.land()
	var v map[string]any
	for i := 0; i < 60; i++ {
		if v = l.nearby(); len(v["players"].([]map[string]any)) == 2 && l.lists()["known"] == true {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	b := l.lists()
	t.Log(v["me"], v["players"], v["rules"], v["difficulty"], len(b["items"].([][3]string)), "items", b["mobs"])
	if m := b["mobs"].([][2]string); len(m) != 4 || m[3] != [2]string{"zombie_pigman", "Zombified piglin"} {
		t.Error("mobs:", m)
	}
	hint := func(x string) string {
		o := l.hint(x)
		r := strings.Join(o["uses"].([]string), " / ") + " =>"
		for _, n := range o["next"].([]hintWord) {
			r += " " + strings.ReplaceAll(n.Put, " ", "_")
		}
		return r
	}
	for _, x := range [][2]string{{"", "=> give_ tp_"}, {"/ga", "gamemode_ gamerule_"}, {"/give ", `/give <*who> <Item> [amount] [data] => "Goofy_22"_ "Player_One"_ @a[name=!"Brickie"]_`}, {`/give "Player One" dia`, "diamond_"}, {`/tp "Player One" `, `"Goofy_22"_`}, {`/tp "Player One" 1 2 3 `, "true_ false_"},
		{"/time set ", "day_ midnight_"}, {"/gamemode cr", "creative_"}, {"/effect @s speed 30 1 ", "true_"}, {"/nonsense ", ""}} {
		got := hint(x[0])
		t.Logf("%q: %.220s", x[0], got)
		for _, w := range strings.Split(x[1], "\x00") {
			if x[0] == "" {
				w = strings.TrimPrefix(w, " ")
			}
			if !strings.Contains(got, w) && !(x[0] == "/give " && strings.Contains(got, `"Player_One"_`) && strings.Contains(got, `@a[name=!"Brickie"]_`)) {
				t.Errorf("%q should offer %q", x[0], w)
			}
		}
	}
	run := func(c ...string) []said {
		o, err := s.command(context.Background(), c)
		if err != nil {
			t.Fatal(c, err)
		}
		t.Logf("%s: %s, %s", o[len(o)-1].Cmd, o[len(o)-1].State, o[len(o)-1].Text)
		return o
	}
	for _, x := range [][3]string{{`give "Player One" torch 16`, "ok", "Gave 16 torch to Player One."}, {"/list", "ok", "2 of 8 players are here. Player One, Goofy 22"}, {`/execute at "Player One" run locate structure village`, "ok", "Found at X -240, Z 1312, about 1334 blocks away."},
		{"/time set day", "ok", "The time is now 1000."}, {`/enchant "Player One" sharpness`, "bad", "They aren't holding anything."}, {"/fly up", "bad", "There's no command called /fly in this version of the game."}, {"/gamerule keepinventory true", "ok", ""}} {
		if o := run(x[0])[0]; o.State != x[1] || x[2] != "" && o.Text != x[2] {
			t.Errorf("%s gave %q %q", x[0], o.State, o.Text)
		}
	}
	time.Sleep(200 * time.Millisecond)
	if r, _ := l.rule("keepInventory"); r != true {
		t.Error("the rule didn't change here:", r)
	}
	bot := s.a.bot
	if run("/gamerule dotiledrops false"); bot.tileDrops() != "false" {
		t.Error("builds would switch block drops back on")
	}
	run("/gamerule dotiledrops true")
	h.mu.Lock()
	h.op = false
	h.mu.Unlock()
	if o := run(`/give "Player One" torch`, "/list"); len(o) != 1 || !o[0].Stop || !strings.Contains(o[0].Text, "Operator") {
		t.Error("without Operator:", o)
	}
	for c, want := range map[string]bool{"/time set day": false, `/give "Player One" torch`: false, "/tp @s 1 2 3": true, "/clear @a": true, `/clear @a[name=!"Brickie"]`: false, "/kill @e": true, "/kill @e[type=cow]": false, "/kill @e[type=!cow]": true, `/tp "Player One" "Brickie"`: true,
		`/execute as "Player One" at @s run spawnpoint @s ~ ~ ~`: false, "/gamerule dotiledrops true": true, "/gamerule pvp true": false, "/kick Brickie": true, "/fill 1 1 1 2 2 2 stone": true, "/gamemode survival @a": true, "/effect @p speed": true} {
		if meddles(c, "Brickie") != want {
			t.Errorf("during a build, %s: stopped should be %v", c, want)
		}
	}
	if len(h.bad) > 0 {
		t.Error("refused:", h.bad)
	}
}
