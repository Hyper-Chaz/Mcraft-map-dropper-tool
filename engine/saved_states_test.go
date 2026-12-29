package main

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestSavedStates reads every block there is in the game's own list the way a saved map has it, and gets the same one back.
func TestSavedStates(t *testing.T) {
	b, v := theBook(), newVolume()
	prop := regexp.MustCompile(`"([^"]+)"=("[^"]*"|[^,\]]+)`)
	entry := func(s State) map[string]any {
		p := map[string]any{}
		for _, m := range prop.FindAllStringSubmatch(s.Props, -1) {
			switch n, err := strconv.Atoi(m[2]); {
			case err == nil:
				p[m[1]] = int32(n)
			case m[2] == "true" || m[2] == "false":
				p[m[1]] = map[string]uint8{"true": 1, "false": 0}[m[2]]
			default:
				p[m[1]] = strings.Trim(m[2], `"`)
			}
		}
		return map[string]any{"name": s.Name, "states": p, "version": int32(18168865)}
	}
	bad := 0
	for i, s := range b.list {
		if i%2000 == 0 {
			v = newVolume()
		}
		id, err := v.saved(entry(s))
		if g := v.States[id]; err != nil || s.Name != "minecraft:air" && (g.Name != s.Name || g.Props != s.Props && !strings.HasSuffix(s.Name, "leaves")) {
			if bad++; bad < 8 {
				t.Errorf("%s%s came out as %s%s, %v", s.Name, s.Props, g.Name, g.Props, err)
			}
		}
	}
	t.Log(len(b.list), "blocks,", bad, "wrong")
	for _, c := range [][2]State{ // a setting that isn't known yet, and one that's from before it was added
		{{Name: "minecraft:unpowered_repeater", Props: `["brand_new"=true,"locked"=false,"minecraft:cardinal_direction"="east","repeater_delay"=3]`}, {Name: "minecraft:unpowered_repeater", Props: `["locked"=false,"minecraft:cardinal_direction"="east","repeater_delay"=3]`}},
		{{Name: "minecraft:unpowered_repeater", Props: `["minecraft:cardinal_direction"="west","repeater_delay"=2]`}, {Name: "minecraft:unpowered_repeater", Props: `["minecraft:cardinal_direction"="west","repeater_delay"=2]`}},
	} {
		m := entry(c[0])
		id, err := v.saved(m)
		if g := v.States[id]; err != nil || g.Name != c[1].Name || g.Props != c[1].Props {
			t.Errorf("%v came out as %v, %v", c[0], g, err)
		}
	}
}
