package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// Commands: sending them from the phone, choosing who and what from lists the game itself keeps up to date.

// thing is a mob, a dropped item or anything else that isn't a player.
type thing struct {
	Type, Name string
	Pos        mgl32.Vec3
	unique     int64
}

// game is what the console tells the builder about the world, other than its blocks.
type game struct {
	things map[uint64]*thing
	rules  map[string]any
	diff   int32
	cmds   *packet.AvailableCommands
	mobs   []string
	ver    int // goes up when the lists change
}

func (l *live) startGame(rules []protocol.GameRule, diff int32) {
	l.game = game{things: map[uint64]*thing{}, rules: map[string]any{}, diff: diff}
	for _, r := range rules {
		l.game.rules[strings.ToLower(r.Name)] = r.Value
	}
}

// watch is shown the same packets as see, for everything that isn't a block.
func (l *live) watch(pk packet.Packet) {
	name := func(m protocol.EntityMetadata, t *thing) {
		if n, ok := m[protocol.EntityDataKeyName].(string); ok {
			t.Name = n
		}
	}
	defer func() { // as in see, nothing the console sends may cost the connection
		if r := recover(); r != nil {
			joinTrace.see(fmt.Sprintf("couldn't read a %T: %v", pk, r))
		}
	}()
	g := &l.game
	switch k := pk.(type) {
	case *packet.AddActor:
		t := &thing{Type: strings.TrimPrefix(k.EntityType, "minecraft:"), Pos: k.Position, unique: k.EntityUniqueID}
		name(k.EntityMetadata, t)
		l.mu.Lock()
		g.things[k.EntityRuntimeID] = t
		l.mu.Unlock()
	case *packet.AddItemActor:
		l.mu.Lock()
		g.things[k.EntityRuntimeID] = &thing{Type: "item", Pos: k.Position, unique: k.EntityUniqueID}
		l.mu.Unlock()
	case *packet.RemoveActor:
		l.mu.Lock()
		for id, t := range g.things {
			if t.unique == k.EntityUniqueID {
				delete(g.things, id)
			}
		}
		l.mu.Unlock()
	case *packet.MoveActorAbsolute:
		l.mu.Lock()
		if t := g.things[k.EntityRuntimeID]; t != nil {
			t.Pos = k.Position
		}
		l.mu.Unlock()
	case *packet.MoveActorDelta:
		l.mu.Lock()
		if t := g.things[k.EntityRuntimeID]; t != nil {
			for i, o := range []protocol.Optional[float32]{k.PositionX, k.PositionY, k.PositionZ} {
				if v, ok := o.Value(); ok {
					t.Pos[i] = v
				}
			}
		}
		l.mu.Unlock()
	case *packet.SetActorData:
		l.mu.Lock()
		if t := g.things[k.EntityRuntimeID]; t != nil {
			name(k.EntityMetadata, t)
		}
		l.mu.Unlock()
	case *packet.ChangeDimension:
		l.mu.Lock()
		clear(g.things)
		l.mu.Unlock()
	case *packet.GameRulesChanged:
		l.mu.Lock()
		for _, r := range k.GameRules {
			g.rules[strings.ToLower(r.Name)] = r.Value
		}
		l.mu.Unlock()
	case *packet.SetDifficulty:
		l.mu.Lock()
		g.diff = int32(k.Difficulty)
		l.mu.Unlock()
	case *packet.AvailableCommands:
		l.mu.Lock()
		g.cmds = k
		g.ver++
		l.mu.Unlock()
	case *packet.AvailableActorIdentifiers:
		var m map[string]any
		if nbt.UnmarshalEncoding(k.SerialisedEntityIdentifiers, &m, nbt.NetworkLittleEndian) != nil {
			return
		}
		ids := []string{}
		all, _ := m["idlist"].([]any)
		for _, x := range all {
			e, _ := x.(map[string]any)
			id, _ := e["id"].(string)
			if can, known := e["summonable"]; id != "" && (!known || asInt(can) != 0) {
				ids = append(ids, strings.TrimPrefix(id, "minecraft:"))
			}
		}
		l.mu.Lock()
		if len(ids) > 0 {
			g.mobs = ids
			g.ver++
		}
		l.mu.Unlock()
	}
}

// rule gives a game rule's value as the console last reported it.
func (l *live) rule(n string) (any, bool) {
	if l == nil {
		return nil, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	v, ok := l.game.rules[strings.ToLower(n)]
	return v, ok
}

// words finds the values the game accepts for one of its own lists, such as Item or Effect.
func (g *game) words(list string) (out []string) {
	if g.cmds == nil {
		return nil
	}
	for _, e := range g.cmds.Enums {
		if strings.EqualFold(e.Type, list) {
			for _, i := range e.ValueIndices {
				if int(i) < len(g.cmds.EnumValues) {
					out = append(out, strings.TrimPrefix(g.cmds.EnumValues[i], "minecraft:"))
				}
			}
			return
		}
	}
	for _, e := range g.cmds.DynamicEnums {
		if strings.EqualFold(e.Type, list) {
			for _, v := range e.Values {
				out = append(out, strings.TrimPrefix(v, "minecraft:"))
			}
		}
	}
	return
}

// Used where the game hasn't sent its own list.
var (
	usualMobs = strings.Fields(`allay armadillo axolotl bat bee blaze bogged breeze camel cat cave_spider chicken cod cow creaking creeper dolphin donkey drowned elder_guardian ender_dragon enderman endermite
		evocation_illager fox frog ghast glow_squid goat guardian happy_ghast hoglin horse husk iron_golem llama magma_cube mooshroom mule ocelot panda parrot phantom pig piglin piglin_brute pillager polar_bear
		pufferfish rabbit ravager salmon sheep shulker silverfish skeleton skeleton_horse slime sniffer snow_golem spider squid stray strider tadpole trader_llama tropicalfish turtle vex villager_v2 vindicator
		wandering_trader warden witch wither wither_skeleton wolf zoglin zombie zombie_horse zombie_pigman zombie_villager_v2 armor_stand boat minecart tnt lightning_bolt xp_orb`)
	usualEffects = strings.Fields(`speed slowness haste mining_fatigue strength instant_health instant_damage jump_boost nausea regeneration resistance fire_resistance water_breathing invisibility blindness
		night_vision hunger weakness poison wither health_boost absorption saturation levitation fatal_poison conduit_power slow_falling bad_omen village_hero darkness`)
	usualEnchants = strings.Fields(`protection fire_protection feather_falling blast_protection projectile_protection thorns respiration depth_strider aqua_affinity sharpness smite bane_of_arthropods knockback
		fire_aspect looting efficiency silk_touch unbreaking fortune power punch flame infinity luck_of_the_sea lure frost_walker mending binding vanishing impaling riptide loyalty channeling multishot piercing
		quick_charge soul_speed swift_sneak wind_burst density breach`)
	usualPlaces = strings.Fields(`village temple mineshaft stronghold fortress monument mansion shipwreck buried_treasure ruins pillager_outpost ruined_portal bastion_remnant ancient_city trail_ruins trial_chambers end_city`)
	usualBiomes = strings.Fields(`plains sunflower_plains forest flower_forest birch_forest roofed_forest cherry_grove pale_garden taiga mega_taiga cold_taiga savanna jungle bamboo_jungle desert mesa swampland
		mangrove_swamp meadow grove snowy_slopes jagged_peaks frozen_peaks stony_peaks extreme_hills ice_plains ice_plains_spikes mushroom_island beach river ocean deep_ocean warm_ocean frozen_ocean lush_caves
		dripstone_caves deep_dark hell crimson_forest warped_forest soulsand_valley basalt_deltas the_end`)
	topLevel = map[string]int{"protection": 4, "fire_protection": 4, "feather_falling": 4, "blast_protection": 4, "projectile_protection": 4, "thorns": 3, "respiration": 3, "depth_strider": 3, "aqua_affinity": 1,
		"sharpness": 5, "smite": 5, "bane_of_arthropods": 5, "knockback": 2, "fire_aspect": 2, "looting": 3, "efficiency": 5, "silk_touch": 1, "unbreaking": 3, "fortune": 3, "power": 5, "punch": 2, "flame": 1, "infinity": 1,
		"luck_of_the_sea": 3, "lure": 3, "frost_walker": 2, "mending": 1, "binding": 1, "vanishing": 1, "impaling": 5, "riptide": 3, "loyalty": 3, "channeling": 1, "multishot": 1, "piercing": 4, "quick_charge": 3,
		"soul_speed": 3, "swift_sneak": 3, "wind_burst": 3, "density": 5, "breach": 4, "lunge": 3}
	odd = map[string]string{"villager_v2": "Villager", "zombie_villager_v2": "Zombie villager", "zombie_pigman": "Zombified piglin", "evocation_illager": "Evoker", "tropicalfish": "Tropical fish", "item": "Dropped items", "xp_orb": "Experience orb",
		"tnt": "Lit TNT", "roofed_forest": "Dark forest", "swampland": "Swamp", "cold_taiga": "Snowy taiga", "mega_taiga": "Old growth taiga", "mesa": "Badlands", "ice_plains": "Snowy plains", "ice_plains_spikes": "Ice spikes",
		"extreme_hills": "Windswept hills", "mushroom_island": "Mushroom fields", "hell": "Nether wastes", "soulsand_valley": "Soul sand valley", "the_end": "The End", "temple": "Desert or jungle temple, igloo or witch hut",
		"fortress": "Nether fortress", "monument": "Ocean monument", "mansion": "Woodland mansion", "ruins": "Ocean ruins", "binding": "Curse of binding", "vanishing": "Curse of vanishing", "appleenchanted": "Enchanted golden apple"}
	usualItems = strings.Fields(`wooden_sword stone_sword iron_sword golden_sword diamond_sword netherite_sword iron_pickaxe diamond_pickaxe netherite_pickaxe iron_axe diamond_axe netherite_axe diamond_shovel diamond_hoe
		bow crossbow trident mace shield arrow iron_helmet iron_chestplate iron_leggings iron_boots diamond_helmet diamond_chestplate diamond_leggings diamond_boots netherite_helmet netherite_chestplate netherite_leggings
		netherite_boots elytra firework_rocket totem_of_undying bread cooked_beef golden_apple enchanted_golden_apple golden_carrot apple ender_pearl ender_eye experience_bottle bucket water_bucket lava_bucket flint_and_steel
		shears fishing_rod compass clock map name_tag lead saddle spyglass coal iron_ingot gold_ingot diamond emerald netherite_ingot redstone lapis_lazuli blaze_rod string leather book paper stick bone_meal`)
)

func title(id string) string {
	if n, ok := odd[id]; ok {
		return n
	}
	if strings.HasSuffix(id, "_spawn_egg") {
		return title(strings.TrimSuffix(id, "_spawn_egg")) + " spawn egg"
	}
	return friendlyName(id)
}

// gameRules are the switches worth showing, with what each does when it's on.
var gameRules = [][3]string{
	{"keepinventory", "Keep items when you die", "Play"}, {"pvp", "Players can hurt each other", "Play"}, {"naturalregeneration", "Health comes back by itself", "Play"}, {"falldamage", "Falling hurts", "Play"},
	{"firedamage", "Fire hurts", "Play"}, {"drowningdamage", "Drowning hurts", "Play"}, {"freezedamage", "Freezing hurts", "Play"}, {"doimmediaterespawn", "Come back at once after dying", "Play"},
	{"dodaylightcycle", "Day turns to night", "World"}, {"doweathercycle", "Weather changes", "World"}, {"domobspawning", "Mobs appear by themselves", "World"}, {"doinsomnia", "Phantoms come if you don't sleep", "World"},
	{"mobgriefing", "Mobs can damage blocks", "World"}, {"dofiretick", "Fire spreads", "World"}, {"tntexplodes", "TNT explodes", "World"}, {"respawnblocksexplode", "Beds and anchors explode in the wrong place", "World"},
	{"dotiledrops", "Broken blocks drop items", "World"}, {"domobloot", "Mobs drop loot", "World"}, {"doentitydrops", "Minecarts and boats drop when broken", "World"},
	{"showcoordinates", "Show coordinates", "Screen"}, {"showdaysplayed", "Show days played", "Screen"}, {"locatorbar", "Show other players on the locator bar", "Screen"}, {"showdeathmessages", "Say when someone dies", "Screen"},
	{"sendcommandfeedback", "Show command replies in the chat", "Screen"}, {"commandblocksenabled", "Command blocks work", "Commands"}, {"commandblockoutput", "Command blocks report in the chat", "Commands"},
}

// lists gives everything there is to choose from in this world.
func (l *live) lists() map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	g := &l.game
	pick := func(a, b []string) []string {
		if len(a) > 0 {
			return a
		}
		return b
	}
	named := func(ids []string) [][2]string {
		out, seen := [][2]string{}, map[string]bool{}
		for _, id := range ids {
			if t := title(id); !seen[id] {
				seen[id] = true
				out = append(out, [2]string{id, t})
			}
		}
		sort.SliceStable(out, func(i, j int) bool { return natural(out[i][1]) < natural(out[j][1]) })
		return out
	}
	have := g.words("Item")
	if len(have) == 0 {
		for _, e := range l.conn.GameData().Items {
			if n := strings.TrimPrefix(e.Name, "minecraft:"); !strings.HasPrefix(n, "item.") && n != "air" {
				have = append(have, n)
			}
		}
	}
	items := [][3]string{}
	for _, x := range named(pick(have, usualItems)) {
		c := tint(x[0])
		if k, ok := lookTable()[x[0]]; ok {
			items = append(items, [3]string{x[0], x[1], fmt.Sprintf("#%06x", k[0])})
		} else {
			items = append(items, [3]string{x[0], x[1], fmt.Sprintf("~%02x%02x%02x", c.R, c.G, c.B)}) // not a block
		}
	}
	mobs := []string{}
	for _, m := range pick(g.mobs, pick(g.words("EntityType"), usualMobs)) {
		if m != "player" && m != "npc" && m != "agent" && m != "villager" && m != "zombie_villager" && !strings.HasPrefix(m, "tripod") && !strings.HasPrefix(m, "chalkboard") {
			mobs = append(mobs, m)
		}
	}
	ench := [][3]any{}
	for _, e := range named(pick(g.words("Enchant"), usualEnchants)) {
		n := topLevel[e[0]]
		ench = append(ench, [3]any{e[0], e[1], max(1, n)})
	}
	return map[string]any{"ver": g.ver, "items": items, "mobs": named(mobs), "effects": named(pick(g.words("Effect"), usualEffects)), "enchants": ench,
		"structures": named(pick(g.words("StructureFeature"), usualPlaces)), "biomes": named(pick(g.words("Biome"), usualBiomes)), "rules": gameRules, "known": g.cmds != nil, "usual": usualItems, "kits": kits}
}

// nearby is what changes from one second to the next: who's here, what's near the builder, and how the rules stand.
func (l *live) nearby() map[string]any {
	me := l.where()
	l.mu.Lock()
	defer l.mu.Unlock()
	g := &l.game
	own := l.conn.IdentityData().DisplayName
	players := []map[string]any{}
	at := map[string]*person{}
	for _, p := range l.people {
		at[p.Name] = p
	}
	names := map[string]bool{}
	for _, n := range l.names {
		names[n] = true
	}
	for n := range at {
		names[n] = true
	}
	for n := range names {
		if n == own || n == "" {
			continue
		}
		m := map[string]any{"name": n}
		if p := at[n]; p != nil {
			m["pos"] = floor3(p.Pos)
		}
		players = append(players, m)
	}
	sort.Slice(players, func(i, j int) bool { return players[i]["name"].(string) < players[j]["name"].(string) })
	type one struct {
		ID   string   `json:"id"`
		Name string   `json:"name,omitempty"`
		Pos  [3]int32 `json:"pos"`
		Away int32    `json:"away"`
		Sel  string   `json:"sel"`
	}
	type kind struct {
		Type string `json:"type"`
		Name string `json:"name"`
		N    int    `json:"n"`
		List []one  `json:"list"`
	}
	by := map[string]*kind{}
	for id, t := range g.things {
		if t.Type == "" || t.Type == "player" {
			continue
		}
		k := by[t.Type]
		if k == nil {
			k = &kind{Type: t.Type, Name: title(t.Type)}
			by[t.Type] = k
		}
		p := floor3(t.Pos)
		k.N++
		// The game can't be given one mob's number, so it's picked out as the nearest of its kind to where it stands.
		k.List = append(k.List, one{ID: strconv.FormatUint(id, 10), Name: t.Name, Pos: p, Away: int32(math.Round(float64(t.Pos.Sub(me).Len()))), Sel: fmt.Sprintf("@e[type=%s,x=%d,y=%d,z=%d,c=1]", t.Type, p[0], p[1], p[2])})
	}
	kinds := []*kind{}
	for _, k := range by {
		sort.Slice(k.List, func(i, j int) bool { return k.List[i].Away < k.List[j].Away })
		k.List = k.List[:min(len(k.List), 30)]
		kinds = append(kinds, k)
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i].Name < kinds[j].Name })
	rules := map[string]any{}
	for k, v := range g.rules {
		rules[k] = v
	}
	return map[string]any{"joined": true, "me": own, "at": floor3(me.Sub(mgl32.Vec3{0, 1.62, 0})), "players": players, "kinds": kinds, "rules": rules, "difficulty": g.diff, "ver": g.ver}
}

func floor3(p mgl32.Vec3) (o [3]int32) {
	for i := range o {
		o[i] = int32(math.Floor(float64(p[i])))
	}
	return
}

// said is what became of one command.
type said struct {
	Cmd   string `json:"cmd"`
	State string `json:"state"` // ok, bad, or odd if the game's reply isn't one MapDrop knows
	Text  string `json:"text"`
	Stop  bool   `json:"stop,omitempty"` // the builder isn't an Operator, or cheats are off
}

var plainReplies = map[string]string{
	"generic.syntax": "The game didn't understand %2, after %1", "generic.unknown": "Brickie isn't allowed to do that yet, or there's no such command. On the console, pause and set him to Operator in the player list.",
	"generic.disabled": "Cheats are off in this world. Turn them on in the world's settings.", "generic.error.permissions": "Brickie isn't allowed to do that. On the console, pause and set him to Operator in the player list.",
	"generic.notargetmatch": "Nobody and nothing matched that.", "generic.toomanytargets": "That matches more than one, and this command only takes one.", "generic.targetnotplayer": "That only works on players.",
	"generic.num.invalid": "%1 isn't a number.", "generic.num.toobig": "%1 is too big. The most is %2.", "generic.num.toosmall": "%1 is too small. The least is %2.", "generic.parameter.invalid": "%1 isn't something the game knows.",
	"generic.outofworld": "That spot isn't loaded, or is outside the world.", "generic.running": "The game is still busy with the last command.", "generic.too.many.requests": "That was too many at once. Try again.",
	"give.success": "Gave %2 %1 to %3.", "give.item.notfound": "There's no item called %1.", "enchant.noitem": "They aren't holding anything.", "enchant.cantenchant": "That can't go on what they're holding.",
	"enchant.cantcombine": "That doesn't mix with what's already on it.", "enchant.success": "Enchanted what %1 is holding.", "enchant.notfound": "There's no enchantment called %1.",
	"effect.success": "Done.", "effect.failure.notactive": "They don't have that effect.", "effect.failure.notactive.all": "They don't have any effects.", "effect.notfound": "There's no effect called %1.",
	"clear.failure.no.items": "%1 has nothing to clear.", "kill.successful": "Killed %1.", "summon.success": "It's here.", "summon.failed": "It couldn't be put there.", "time.set": "The time is now %1.", "time.added": "Moved the time on by %1.",
	"weather.clear": "The sky is clearing.", "weather.rain": "Here comes the rain.", "weather.thunder": "Here comes the thunder.", "weather.disabled": "Weather is switched off by a game rule.",
	"gamerule.success": "%1 is now %2.", "gamerule.norule": "There's no game rule called %1.", "difficulty.success": "Difficulty is now %1.", "players.list": "%1 of %2 players are here.",
	"locate.structure.fail.nostructurefound": "There isn't one near here.", "locate.biome.fail": "There isn't one near here.", "locate.fail.nostructurefound": "There isn't one near here.",
	"locate.structure.fail.incorrectdimension": "That isn't found in this dimension.", "tp.safeteleportfail": "There isn't room to stand there.", "tp.far": "That spot is too far away to load.", "xp.success": "Gave %1 experience to %2.",
	"xp.success.levels": "Gave %1 levels to %2.", "xp.success.negative.levels": "Took %1 levels from %2.",
}

// doneKeys are replies to things that worked but don't say success.
var doneKeys = []string{"time.set", "time.added", "time.query", "weather.clear", "weather.rain", "weather.thunder", "players.list", "gamerule.", "kill.successful", "seed.", "help.", "daylock.", "locate.biome.success", "tag.list", "scoreboard.players.list", "testfor.", "difficulty.usage"}

// plainReply puts the game's reply into words. Its replies are keys, such as commands.give.success, with the details apart.
func plainReply(r result) (state, text string) {
	k := strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(r.message, "%"), "commands."))
	t, known := plainReplies[k]
	details := make([]string, len(r.params))
	for i, p := range r.params {
		if details[i] = detail(p); i < 9 {
			t = strings.ReplaceAll(t, "%"+strconv.Itoa(i+1), details[i])
		}
	}
	if missing.MatchString(t) {
		if t = missing.ReplaceAllString(t, ""); strings.HasSuffix(k, "success") {
			t = "Done."
		}
	}
	has := func(l ...string) bool {
		return slices.ContainsFunc(l, func(s string) bool { return strings.Contains(k, s) })
	}
	switch {
	case k == "":
		state = map[bool]string{true: "ok", false: "odd"}[r.ok]
	case has("success") && !has("unsuccess"):
		state = "ok"
	case has("generic.", "fail", "notfound", "invalid", "cant", "noitem", "error", "outofworld", "norule", "toomany", "disabled", "unknown", "usage"):
		state = "bad"
	case slices.ContainsFunc(doneKeys, func(s string) bool { return strings.HasPrefix(k, s) }):
		state = "ok"
	default:
		state = map[bool]string{true: "ok", false: "odd"}[r.ok]
	}
	if strings.HasPrefix(k, "locate.") && state == "ok" { // the name of the place, then where it is and perhaps how far
		var n []string
		for _, d := range details {
			if _, err := strconv.Atoi(d); err == nil {
				n = append(n, d)
			}
		}
		switch len(n) {
		case 2:
			return state, fmt.Sprintf("Found at X %s, Z %s.", n[0], n[1])
		case 3:
			return state, fmt.Sprintf("Found at X %s, Z %s, about %s blocks away.", n[0], n[1], n[2])
		case 4:
			return state, fmt.Sprintf("Found at X %s, Y %s, Z %s, about %s blocks away.", n[0], n[1], n[2], n[3])
		}
	}
	if !known {
		words := strings.TrimSpace(strings.TrimPrefix(r.message, "commands.") + " " + strings.Join(details, ", "))
		switch {
		case !strings.HasPrefix(strings.TrimPrefix(r.message, "%"), "commands.") && r.message != "": // plain words already
			t = strings.TrimSpace(r.message + " " + strings.Join(details, " "))
		case state == "ok" && len(r.params) == 0:
			t = "Done."
		case state == "ok":
			t = "Done. The game said: " + strings.Join(details, ", ")
		case words == "":
			t = "The game took it, but said nothing."
		default:
			t = "The game said: " + words
		}
	}
	return state, t
}

// detail tidies something the game filled in, which may itself be the key of a name, such as %item.diamond.name.
func detail(p string) string {
	k, isKey := strings.CutPrefix(strings.TrimSpace(p), "%")
	if f := strings.Split(k, "."); isKey && len(f) > 1 {
		if f[len(f)-1] == "name" {
			f = f[:len(f)-1]
		}
		return strings.ToLower(title(f[len(f)-1]))
	}
	return strings.ReplaceAll(k, "minecraft:", "")
}

var (
	missing  = regexp.MustCompile(`,? ?(after )?%\d`)
	unseen   = regexp.MustCompile(`[\x00-\x1f]`)
	picks    = regexp.MustCompile(`@([aeprs])\b(\[[^\]]*\])?`)
	tileRule = regexp.MustCompile(`(?i)^/gamerule\s+dotiledrops\s+(true|false)\s*$`)
)

// meddles says whether a command could upset a build: move the builder, empty his hands or change what he relies on.
func meddles(c, own string) bool {
	f := strings.Fields(strings.ToLower(strings.TrimPrefix(c, "/")))
	if len(f) == 0 || slices.Contains([]string{"stop", "reload", "kick", "deop", "op", "fill", "clone", "structure", "spreadplayers", "setblock", "tickingarea", "scoreboard", "function"}, f[0]) || f[0] == "gamerule" && len(f) > 1 && f[1] == "dotiledrops" {
		return true
	}
	as := f[0] == "execute" && len(f) > 1 && f[1] == "as" // then @s is whoever that names
	for _, m := range picks.FindAllStringSubmatch(c, -1) {
		switch in := m[2]; m[1] {
		case "s":
			if !as {
				return true
			}
		case "a":
			if !strings.Contains(in, "name=") {
				return true
			}
		case "e":
			if !strings.Contains(in, "type=") || strings.Contains(in, "type=!") || strings.Contains(in, "type=player") {
				return true
			}
		default:
			return true
		}
	}
	return strings.Contains(strings.ReplaceAll(strings.ReplaceAll(c, `name=!"`+own+`"`, ""), "name=!"+own, ""), own)
}

// command runs commands one after another and says how each went.
func (s *studio) command(ctx context.Context, lines []string) ([]said, error) {
	a := s.a
	a.mu.Lock()
	bot, busy := a.bot, a.running || a.busy != ""
	a.mu.Unlock()
	if bot == nil || bot.Err() != nil {
		return nil, errors.New("Join your world first.")
	}
	if len(lines) == 0 || len(lines) > 60 {
		return nil, errors.New("There's nothing to send.")
	}
	for i, c := range lines {
		c = strings.TrimSpace(unseen.ReplaceAllString(c, " "))
		if c == "" || c == "/" {
			return nil, errors.New("There's nothing to send.")
		}
		if len(c) > 2000 {
			return nil, errors.New("That command is too long.")
		}
		if !strings.HasPrefix(c, "/") {
			c = "/" + c
		}
		if lines[i] = c; busy && meddles(c, bot.Name()) {
			return nil, errors.New("That one could get in Brickie's way while he's building. Pause him first.")
		}
	}
	var out []said
	for _, c := range lines {
		for try := 0; ; try++ {
			r, err := bot.Do(ctx, c, 10*time.Second)
			if errors.Is(err, errNoReply) {
				out = append(out, said{Cmd: c, State: "odd", Text: "The game didn't answer. Look on the console to see if it worked."})
				break
			}
			if err != nil {
				return out, err
			}
			v := judge(r)
			if v == vSlow && try < 5 {
				time.Sleep(250 * time.Millisecond)
				continue
			}
			joinTrace.see(fmt.Sprintf("command /%s: the game said %q with %d details", strings.Fields(c[1:] + " ?")[0], r.message, len(r.params)))
			x := said{Cmd: c, Stop: v == vStop}
			x.State, x.Text = plainReply(r)
			if m := tileRule.FindStringSubmatch(c); m != nil && x.State == "ok" { // builds switch this off and back, so they need to know
				d := strings.ToLower(m[1])
				bot.drops.Store(&d)
			}
			if name := strings.Fields(c[1:] + " ?")[0]; strings.HasSuffix(r.message, "generic.unknown") && bot.live.lacks(name) {
				x.Stop, x.Text = false, "There's no command called /"+name+" in this version of the game."
			}
			for _, m := range r.more { // such as the names after the number of players
				if t := strings.TrimSpace(strings.Join(m.params, ", ")); t != "" {
					x.Text += " " + t
				}
			}
			out = append(out, x)
			break
		}
		if out[len(out)-1].Stop {
			break
		}
	}
	return out, nil
}

// commandsGet and commandsPost answer the Commands screen.
func (s *studio) commandsGet(w http.ResponseWriter, r *http.Request) {
	l := s.a.land()
	var v map[string]any
	switch {
	case r.URL.Path == "/w/cmd/hint":
		v = l.hint(r.URL.Query().Get("text"))
	case l == nil:
		v = map[string]any{"joined": false}
	case r.URL.Path == "/w/cmd/lists":
		v = l.lists()
	default:
		v = l.nearby()
	}
	s.mu.Lock()
	v["recent"], v["fav"], v["who"], v["buttons"], v["places"] = s.conf.Recent, s.conf.Fav, s.conf.Who, append([]Button{}, s.conf.Buttons...), append([]Place{}, s.world().Places...)
	s.mu.Unlock()
	_ = json.NewEncoder(w).Encode(v)
}

func (s *studio) commandsPost(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Lines []string
		Typed bool   // typed by hand, so it goes in the list of recent ones
		Fav   string // keep, or let go of, a favourite
		Who   string // the player picked last, to start from next time
	}
	reply := func(v map[string]any) { _ = json.NewEncoder(w).Encode(v) }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&q); err != nil {
		reply(map[string]any{"error": err.Error()})
		return
	}
	without := func(l []string, c string) []string {
		return slices.DeleteFunc(slices.Clone(l), func(x string) bool { return x == c })
	}
	if q.Who != "" {
		s.mu.Lock()
		s.conf.Who = q.Who
		s.saveConf()
		s.mu.Unlock()
		reply(map[string]any{})
		return
	}
	if q.Fav != "" {
		s.mu.Lock()
		if slices.Contains(s.conf.Fav, q.Fav) {
			s.conf.Fav = without(s.conf.Fav, q.Fav)
		} else {
			s.conf.Fav = append([]string{q.Fav}, s.conf.Fav...)
			s.conf.Fav = s.conf.Fav[:min(len(s.conf.Fav), 30)]
		}
		s.saveConf()
		s.mu.Unlock()
		reply(map[string]any{})
		return
	}
	ctx, stop := context.WithTimeout(r.Context(), 90*time.Second)
	defer stop()
	out, err := s.command(ctx, q.Lines)
	if q.Typed && len(out) > 0 && !out[0].Stop {
		s.mu.Lock()
		s.conf.Recent = append([]string{q.Lines[0]}, without(s.conf.Recent, q.Lines[0])...)
		s.conf.Recent = s.conf.Recent[:min(len(s.conf.Recent), 20)]
		s.saveConf()
		s.mu.Unlock()
	}
	v := map[string]any{"said": out}
	if err != nil {
		v["error"] = friendly(err)
	}
	reply(v)
}

func spot3(p [3]int32) string { return fmt.Sprintf("%d %d %d", p[0], p[1], p[2]) }

// lacks says the game has shown the builder its Operator commands, and this isn't one of them.
func (l *live) lacks(name string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.game.cmds != nil && l.game.find("gamemode") != nil && l.game.find(name) == nil
}
