package main

import (
	"slices"
	"strings"
)

// Which enchantments go on what, and which won't sit together, as the game has it.

// fit is an enchantment that suits an item.
type fit struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Max   int      `json:"max"`
	Say   string   `json:"say"`
	Clash []string `json:"clash"` // others it won't go with
}

var enchantSays = map[string]string{
	"protection": "Less damage from most things", "fire_protection": "Less damage from fire", "feather_falling": "Falls hurt less", "blast_protection": "Less damage from explosions", "projectile_protection": "Less damage from arrows",
	"thorns": "Hurts whoever hits them", "respiration": "Breathe longer under water", "depth_strider": "Walk faster under water", "aqua_affinity": "Dig at full speed under water", "sharpness": "More damage",
	"smite": "More damage to the undead", "bane_of_arthropods": "More damage to spiders and the like", "knockback": "Knocks them further back", "fire_aspect": "Sets them on fire", "looting": "Mobs drop more",
	"efficiency": "Digs faster", "silk_touch": "Blocks come up whole", "unbreaking": "Wears out more slowly", "fortune": "More from each block", "power": "Arrows hurt more", "punch": "Arrows knock back", "flame": "Arrows set fire",
	"infinity": "Never runs out of arrows", "luck_of_the_sea": "Better catches", "lure": "Quicker bites", "frost_walker": "Freezes water underfoot", "mending": "Experience repairs it", "binding": "Can't be taken off",
	"vanishing": "Gone when they die", "impaling": "More damage in water", "riptide": "Pulls them along in water or rain", "loyalty": "Comes back when thrown", "channeling": "Calls lightning in a storm", "multishot": "Three arrows at once",
	"piercing": "Arrows go through", "quick_charge": "Loads faster", "soul_speed": "Faster on soul sand", "swift_sneak": "Sneak faster", "wind_burst": "Bounces them up on a hit", "density": "More damage from a fall", "breach": "Gets through armour", "lunge": "Leaps forward",
}

var enchantClash = [][]string{
	{"protection", "fire_protection", "blast_protection", "projectile_protection"}, {"sharpness", "smite", "bane_of_arthropods", "density", "breach"}, {"silk_touch", "fortune"}, {"depth_strider", "frost_walker"},
	{"infinity", "mending"}, {"riptide", "loyalty"}, {"riptide", "channeling"}, {"multishot", "piercing"},
}

// fitting lists the enchantments that go on an item, the ones people want most first.
func fitting(id string) []fit {
	end := func(l ...string) bool {
		return slices.ContainsFunc(l, func(s string) bool { return strings.HasSuffix(id, s) })
	}
	armour := []string{"protection", "fire_protection", "blast_protection", "projectile_protection"}
	last := []string{"unbreaking", "mending", "vanishing"}
	var l []string
	switch {
	case end("_helmet"):
		l = append(append(armour, "respiration", "aqua_affinity", "thorns"), append(last, "binding")...)
	case end("_chestplate"):
		l = append(append(armour, "thorns"), append(last, "binding")...)
	case end("_leggings"):
		l = append(append(armour, "swift_sneak", "thorns"), append(last, "binding")...)
	case end("_boots"):
		l = append(append(armour, "feather_falling", "depth_strider", "frost_walker", "soul_speed", "thorns"), append(last, "binding")...)
	case id == "elytra", end("_head", "skull", "carved_pumpkin"):
		if l = []string{"binding", "vanishing"}; id == "elytra" {
			l = []string{"unbreaking", "mending", "binding", "vanishing"}
		}
	case end("_sword"):
		l = append([]string{"sharpness", "smite", "bane_of_arthropods", "looting", "fire_aspect", "knockback"}, last...)
	case end("_spear"):
		l = append([]string{"sharpness", "smite", "bane_of_arthropods", "lunge", "looting", "fire_aspect", "knockback"}, last...)
	case id == "mace":
		l = append([]string{"density", "breach", "smite", "bane_of_arthropods", "wind_burst", "fire_aspect"}, last...)
	case end("_axe"):
		l = append([]string{"efficiency", "fortune", "silk_touch", "sharpness", "smite", "bane_of_arthropods"}, last...)
	case end("_pickaxe", "_shovel", "_hoe"):
		l = append([]string{"efficiency", "fortune", "silk_touch"}, last...)
	case id == "bow":
		l = append([]string{"power", "infinity", "flame", "punch"}, last...)
	case id == "crossbow":
		l = append([]string{"quick_charge", "multishot", "piercing"}, last...)
	case id == "trident":
		l = append([]string{"impaling", "loyalty", "riptide", "channeling"}, last...)
	case id == "fishing_rod":
		l = append([]string{"luck_of_the_sea", "lure"}, last...)
	case id == "shears":
		l = append([]string{"efficiency", "silk_touch"}, last...)
	case id == "shield", id == "flint_and_steel", id == "brush", end("on_a_stick"):
		l = last
	}
	out := []fit{}
	for _, e := range l {
		f := fit{ID: e, Name: title(e), Max: max(1, topLevel[e]), Say: enchantSays[e], Clash: []string{}}
		for _, c := range enchantClash {
			if slices.Contains(c, e) {
				for _, o := range c {
					if o != e && slices.Contains(l, o) {
						f.Clash = append(f.Clash, o)
					}
				}
			}
		}
		out = append(out, f)
	}
	return out
}
