package main

import (
	"slices"
	"strings"

	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// Help with typing a command. The game tells every Operator which commands there are and what each part can be, so the
// suggestions always fit the version that's running.

// about says what a command does. Without the game's own list, these are the ones suggested.
var about = map[string]string{
	"give": "Give someone an item", "tp": "Teleport someone", "teleport": "Teleport someone", "effect": "Add or clear an effect", "enchant": "Enchant what someone is holding", "gamemode": "Change someone's game mode",
	"xp": "Give or take experience", "clear": "Empty someone's inventory", "kill": "Kill players or mobs", "summon": "Bring in a mob or thing", "time": "Set or move on the time", "weather": "Change the weather",
	"difficulty": "Set how hard it is", "gamerule": "Change a game rule", "locate": "Find the nearest structure or biome", "spawnpoint": "Set where someone comes back", "setworldspawn": "Set where new players start",
	"clearspawnpoint": "Forget someone's spawn point", "say": "Say something to everyone", "tell": "Send one person a message", "title": "Put big words on the screen", "playsound": "Play a sound", "stopsound": "Stop a sound",
	"music": "Control the music", "setblock": "Change one block", "fill": "Fill an area with a block", "clone": "Copy an area", "structure": "Save or load a structure", "execute": "Run a command as, or at, something else",
	"replaceitem": "Swap an item in a slot", "list": "See who's here", "ride": "Make things ride other things", "damage": "Hurt something", "camerashake": "Shake the camera", "fog": "Add or remove fog", "particle": "Show particles",
	"tag": "Tag players or mobs", "scoreboard": "Keep scores", "spreadplayers": "Scatter players about", "daylock": "Lock the time of day", "toggledownfall": "Start or stop the rain", "testfor": "Count what matches", "testforblock": "Check for a block",
	"tickingarea": "Keep an area running", "kick": "Send someone out of the world", "op": "Make someone an Operator", "deop": "Take Operator away", "help": "Explain a command", "hud": "Show or hide parts of the screen", "camera": "Move someone's camera",
	"inputpermission": "Stop someone moving or looking", "place": "Place a structure or feature", "loot": "Drop loot", "mobevent": "Allow or stop mob events", "me": "Say what you're doing", "recipe": "Unlock recipes", "schedule": "Run something later",
	"playanimation": "Play an animation", "function": "Run a function", "event": "Trigger an event", "dialogue": "Open an NPC's dialogue", "tellraw": "Send a formatted message", "titleraw": "Show formatted words", "transfer": "Send someone to another server",
}

type hintWord struct {
	Put  string `json:"put"`  // what goes in the box
	Show string `json:"show"` // what the button says
	Say  string `json:"say,omitempty"`
}

// pieces splits a command into words, keeping quoted text and brackets whole. open is true if the last one isn't finished.
func pieces(s string) (l []string, open bool) {
	var b strings.Builder
	quote, deep := false, 0
	for _, r := range s {
		switch {
		case r == '"':
			quote = !quote
		case quote:
		case r == '[' || r == '{':
			deep++
		case r == ']' || r == '}':
			deep--
		case r == ' ' && deep <= 0:
			if b.Len() > 0 {
				l = append(l, b.String())
				b.Reset()
			}
			continue
		}
		b.WriteRune(r)
	}
	if b.Len() > 0 {
		return append(l, b.String()), true
	}
	return l, false
}

// Kinds of value a command can take, as far as suggesting one goes.
const (
	pAny = iota
	pWord
	pTarget
	pWhole
	pNumber
	pSpot
	pRest
)

func (g *game) param(p protocol.CommandParameter) (kind int, words []string, label string) {
	i := int(p.Type & 0xffff)
	switch {
	case p.Type&protocol.CommandArgSoftEnum != 0:
		if i < len(g.cmds.DynamicEnums) {
			return pWord, g.cmds.DynamicEnums[i].Values, g.cmds.DynamicEnums[i].Type
		}
		return pAny, nil, "text"
	case p.Type&protocol.CommandArgEnum != 0:
		if i < len(g.cmds.Enums) {
			e := g.cmds.Enums[i]
			for _, v := range e.ValueIndices {
				if int(v) < len(g.cmds.EnumValues) {
					words = append(words, g.cmds.EnumValues[v])
				}
			}
			return pWord, words, e.Type
		}
		return pAny, nil, "text"
	case p.Type&protocol.CommandArgSuffixed != 0:
		return pAny, nil, "number"
	}
	switch i {
	case protocol.CommandArgTypeInt, protocol.CommandArgTypeWildcardInt:
		return pWhole, nil, "whole number"
	case protocol.CommandArgTypeFloat, protocol.CommandArgTypeRValue, protocol.CommandArgTypeCoordXInt, protocol.CommandArgTypeCoordXFloat, protocol.CommandArgTypeCoordYFloat, protocol.CommandArgTypeCoordZFloat:
		return pNumber, nil, "number"
	case protocol.CommandArgTypeTarget, protocol.CommandArgTypeStandaloneTarget, protocol.CommandArgTypeWildcardTarget, protocol.CommandArgTypeNonIDTarget:
		return pTarget, nil, "who"
	case protocol.CommandArgTypeBlockPosition, protocol.CommandArgTypePosition:
		return pSpot, nil, "x y z"
	case protocol.CommandArgTypeMessage, protocol.CommandArgTypeMessageRoot, protocol.CommandArgTypeMessageXP, protocol.CommandArgTypeRawText, protocol.CommandArgTypeJSON, protocol.CommandArgTypeJSONObjectFields, protocol.CommandArgTypeCommand, protocol.CommandArgTypeSlashCommand:
		return pRest, nil, "text"
	}
	return pAny, nil, "text"
}

func suits(kind int, words []string, s string) bool {
	switch kind {
	case pWord:
		// Lists such as items can hold more than the game sends, so only short lists have to match.
		return len(words) > 60 || slices.ContainsFunc(words, func(w string) bool {
			return strings.EqualFold(w, s) || strings.EqualFold(strings.TrimPrefix(w, "minecraft:"), strings.TrimPrefix(s, "minecraft:"))
		})
	case pWhole, pNumber:
		return s != "" && (strings.Trim(s, "0123456789.-+~^") == "")
	}
	return true
}

// hint suggests how a command could go on.
func (l *live) hint(text string) map[string]any {
	uses, next := []string{}, []hintWord{}
	out := func() map[string]any { return map[string]any{"uses": uses, "next": next} }
	words, open := pieces(strings.TrimLeft(text, " /"))
	var g *game
	names := []string{}
	if l != nil {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.game.cmds != nil {
			g = &l.game
			for _, c := range g.cmds.Commands {
				names = append(names, strings.TrimPrefix(c.Name, "/"))
				if int64(c.AliasesOffset) < int64(len(g.cmds.Enums)) {
					for _, v := range g.cmds.Enums[c.AliasesOffset].ValueIndices {
						if int(v) < len(g.cmds.EnumValues) {
							names = append(names, g.cmds.EnumValues[v])
						}
					}
				}
			}
		}

	}
	if g == nil {
		for n := range about {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	names = slices.Compact(names)
	if len(words) == 0 || len(words) == 1 && open {
		typed := ""
		if len(words) == 1 {
			typed = strings.ToLower(words[0])
		}
		if typed == "" { // the ones people use most
			names = slices.DeleteFunc([]string{"give", "tp", "effect", "gamemode", "summon", "time", "weather", "gamerule", "locate", "list"}, func(n string) bool { return !slices.Contains(names, n) })
		}
		for pass := range 2 {
			for _, n := range names {
				if first := strings.HasPrefix(n, typed); (first == (pass == 0)) && (first || strings.Contains(n, typed)) && len(next) < 12 {
					next = append(next, hintWord{Put: n + " ", Show: "/" + n, Say: about[n]})
				}
			}
		}
		return out()
	}
	if g == nil {
		return out()
	}
	c := g.find(words[0])
	if c == nil {
		return out()
	}
	done, part := words[1:], ""
	if open {
		done, part = words[1:len(words)-1], words[len(words)-1]
	}
	seen := map[string]bool{}
	offer := func(h hintWord) {
		if !seen[h.Put] && len(next) < 40 {
			seen[h.Put] = true
			next = append(next, h)
		}
	}
	for _, o := range c.Overloads {
		i, ok := 0, true // which part the words so far lead up to
		left := 0        // numbers still to come in a position
		for _, w := range done {
			if left > 0 {
				left--
				if left == 0 {
					i++
				}
				continue
			}
			if i >= len(o.Parameters) {
				ok = false
				break
			}
			k, vals, _ := g.param(o.Parameters[i])
			if ok = suits(k, vals, w); !ok {
				break
			}
			switch k {
			case pSpot:
				left = 2
			case pRest:
			default:
				i++
			}
		}
		if !ok {
			continue
		}
		use := "/" + strings.TrimPrefix(c.Name, "/")
		for j, p := range o.Parameters {
			_, vals, label := g.param(p)
			if len(vals) == 1 {
				use += " " + vals[0]
				continue
			}
			if len(vals) > 1 && len(vals) <= 4 {
				label = strings.Join(vals, "|")
			} else if p.Name != "" && len(vals) == 0 && label != "who" && label != "x y z" {
				label = p.Name
			}
			b := [2]string{"<", ">"}
			if p.Optional {
				b = [2]string{"[", "]"}
			}
			if j == i {
				label = "*" + label
			}
			use += " " + b[0] + label + b[1]
		}
		if len(uses) < 6 && !slices.Contains(uses, use) {
			uses = append(uses, use)
		}
		if i >= len(o.Parameters) {
			continue
		}
		k, vals, _ := g.param(o.Parameters[i])
		low := strings.ToLower(strings.Trim(part, `"`))
		switch k {
		case pTarget:
			own := l.conn.IdentityData().DisplayName
			here := make([]string, 0, len(l.names))
			for _, n := range l.names {
				here = append(here, n)
			}
			slices.Sort(here)
			for _, n := range here {
				if n != own && n != "" && strings.Contains(strings.ToLower(n), low) {
					offer(hintWord{Put: `"` + n + `" `, Show: n})
				}
			}
			for _, x := range [][2]string{{`@a[name=!"` + own + `"]`, "Everyone but Brickie"}, {"@a", "Everyone"}, {"@e", "Everything, mobs too"}, {"@p", "Nearest player to Brickie"}, {"@r", "Someone at random"}, {"@s", "Brickie himself"}} {
				if part == "" || strings.HasPrefix(x[0], part) {
					offer(hintWord{Put: x[0] + " ", Show: strings.SplitN(x[0], "[", 2)[0], Say: x[1]})
				}
			}
		case pWord:
			if len(vals) > 20 && low != "" { // the closest match first
				vals = slices.Clone(vals)
				slices.SortStableFunc(vals, func(a, b string) int { return len(a) - len(b) })
			}
			for pass := range 2 {
				for _, v := range vals {
					n := strings.TrimPrefix(v, "minecraft:")
					if first := strings.HasPrefix(strings.ToLower(n), low); first == (pass == 0) && (first || strings.Contains(strings.ToLower(n), low)) {
						offer(hintWord{Put: n + " ", Show: n})
					}
				}
			}
		case pSpot:
			if part == "" && left == 0 {
				offer(hintWord{Put: "~ ~ ~ ", Show: "~ ~ ~", Say: "Where Brickie is"})
				for _, p := range l.people {
					q := floor3(p.Pos)
					offer(hintWord{Put: spot3(q) + " ", Show: spot3(q), Say: "Where " + p.Name + " is"})
				}
			}
		}
	}
	return out()
}

func (g *game) find(name string) *protocol.Command {
	name = strings.ToLower(strings.TrimPrefix(name, "/"))
	c := g.cmds
	for i := range c.Commands {
		k := &c.Commands[i]
		if strings.EqualFold(strings.TrimPrefix(k.Name, "/"), name) || aliased(c, k, name) {
			return k
		}
	}
	return nil
}

func aliased(c *packet.AvailableCommands, k *protocol.Command, name string) bool {
	if int64(k.AliasesOffset) >= int64(len(c.Enums)) { // none
		return false
	}
	for _, v := range c.Enums[k.AliasesOffset].ValueIndices {
		if int(v) < len(c.EnumValues) && strings.EqualFold(c.EnumValues[v], name) {
			return true
		}
	}
	return false
}
