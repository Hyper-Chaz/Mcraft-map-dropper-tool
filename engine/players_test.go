package main

import (
	"encoding/json"
	"image"
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

type carried struct {
	id string
	n  int
}

var extraItems = strings.Fields("oak_planks torch cobblestone dirt stone oak_log glass chest crafting_table turtle_helmet")

// itemNumbers is the console's list of items: the usual ones, and every block.
var itemNumbers = sync.OnceValue(func() (l []protocol.ItemEntry) {
	seen := map[string]bool{"air": true}
	add := func(n string) {
		if !seen[n] {
			seen[n] = true
			l = append(l, protocol.ItemEntry{Name: "minecraft:" + n, RuntimeID: int16(len(l) + 1), Data: map[string]any{}})
		}
	}
	for _, n := range append(append([]string{}, usualItems...), extraItems...) {
		add(n)
	}
	for _, s := range theBook().list {
		add(bare(s))
	}
	return
})

func stackOf(id string, n int, nbt map[string]any) protocol.ItemInstance {
	for _, e := range itemNumbers() {
		if e.Name == "minecraft:"+id {
			return protocol.ItemInstance{StackNetworkID: 1, Stack: protocol.ItemStack{ItemType: protocol.ItemType{NetworkID: int32(e.RuntimeID)}, Count: uint16(n), NBTData: nbt}}
		}
	}
	return protocol.ItemInstance{}
}

func enchanted(l ...int16) map[string]any {
	var e []any
	for i := 0; i+1 < len(l); i += 2 {
		e = append(e, map[string]any{"id": l[i], "lvl": l[i+1]})
	}
	return map[string]any{"ench": e}
}

// dress shows the guest who's in the world and what they have on, as a console does.
func (h *fakeXbox) dress(c *minecraft.Conn) {
	if h.bag == nil {
		h.level, h.mode = 27, "survival"
		h.bag = map[string]map[int]carried{
			"slot.hotbar":     {0: {"diamond_axe", 1}, 1: {"iron_sword", 1}, 2: {"torch", 37}, 4: {"bread", 12}, 8: {"oak_planks", 64}},
			"slot.inventory":  {0: {"cobblestone", 64}, 1: {"cobblestone", 64}, 2: {"cobblestone", 9}, 7: {"diamond", 23}, 13: {"golden_apple", 2}, 26: {"water_bucket", 1}},
			"slot.enderchest": {5: {"emerald", 41}},
		}
	}
	_ = c.WritePacket(&packet.PlayerList{Entries: []protocol.PlayerListEntry{{UUID: oneID, EntityUniqueID: 7, Username: "Player One", BuildPlatform: 13, Host: true, Skin: testSkin()}}})
	_ = c.WritePacket(&packet.MobArmourEquipment{EntityRuntimeID: 7, Helmet: stackOf("iron_helmet", 1, nil), Chestplate: stackOf("diamond_chestplate", 1, enchanted(0, 4, 17, 3)), Boots: stackOf("diamond_boots", 1, enchanted(2, 4))})
	_ = c.WritePacket(&packet.MobEquipment{EntityRuntimeID: 7, NewItem: stackOf("diamond_axe", 1, enchanted(15, 5, 17, 3)), HotBarSlot: 0})
}

// testSkin is a plain skin with a red face, a blue front and one see-through layer.
func testSkin() protocol.Skin {
	img := plainSkin("Player One")
	return protocol.Skin{SkinID: "test", SkinResourcePatch: []byte(`{"geometry":{"default":"geometry.humanoid.custom"}}`), SkinImageWidth: 64, SkinImageHeight: 64, SkinData: img.Pix, SkinGeometry: []byte("null"), ArmSize: protocol.ArmSizeWide}
}

var (
	oneSel  = regexp.MustCompile(`^/execute (?:in (\w+) positioned 0 80 0 )?if entity @a\[name="Player One",(.*)\] run testforblock .* barrier$`)
	loudSel = regexp.MustCompile(`^/testfor @a\[name="Player One",(.*)\]$`)
	hasRe   = regexp.MustCompile(`\{item=(\w+),location=([\w.]+)((?:,\w+=[\d.]+)*)\}`)
)

// says answers a yes or no question about Player One. h.mu is held.
func (h *fakeXbox) says(s string) []protocol.CommandOutputMessage {
	m := oneSel.FindStringSubmatch(s)
	loud := loudSel.FindStringSubmatch(s)
	if loud != nil {
		m = []string{s, "", loud[1]}
	}
	if m == nil || h.bag == nil {
		return nil
	}
	if !h.op {
		return []protocol.CommandOutputMessage{{Message: "commands.generic.unknown", Parameters: []string{"execute"}}}
	}
	h.quizzed++
	if h.perTick > 0 {
		if t := time.Now().UnixMilli() / 50; t != h.tick {
			h.tick, h.used = t, 0
		}
		if h.used++; h.used > h.perTick {
			return []protocol.CommandOutputMessage{{Message: "commands.generic.too.many.requests"}}
		}
	}
	no := []protocol.CommandOutputMessage{{Message: "commands.execute.falseConditionWithEntity", Parameters: []string{"if entity", "Player One"}}}
	yes := []protocol.CommandOutputMessage{{Message: "commands.testforblock.failed.tile", Parameters: []string{"0", "-60", "0", "Air", "Barrier"}}}
	if h.curt {
		yes, no = []protocol.CommandOutputMessage{{Message: "commands.execute.failed"}}, []protocol.CommandOutputMessage{{Message: "commands.execute.failed"}}
	}
	if loud != nil {
		if !h.hushed {
			h.loud++
		}
		yes, no = []protocol.CommandOutputMessage{{Success: true, Message: "commands.testfor.success", Parameters: []string{"Player One"}}}, []protocol.CommandOutputMessage{{Message: "commands.generic.noTargetMatch"}}
	}
	is := func(b bool) []protocol.CommandOutputMessage {
		if b {
			return yes
		}
		return no
	}
	w := m[2]
	switch {
	case w == "rm=0":
		return is((m[1] == "" || m[1] == "overworld") && !h.away)
	case strings.HasPrefix(w, "lm="):
		n, _ := strconv.Atoi(w[3:])
		return is(h.level >= n)
	case strings.HasPrefix(w, "m="):
		return is(w[2:] == h.mode)
	}
	for _, c := range hasRe.FindAllStringSubmatch(w, -1) {
		slot, lo, hi := -1, 1, math.MaxInt32
		for _, p := range strings.Split(strings.Trim(c[3], ","), ",") {
			k, v, _ := strings.Cut(p, "=")
			switch {
			case k == "slot":
				slot, _ = strconv.Atoi(v)
			case k == "quantity" && strings.HasSuffix(v, ".."):
				lo, _ = strconv.Atoi(strings.TrimSuffix(v, ".."))
			case k == "quantity":
				lo, _ = strconv.Atoi(v)
				if hi = lo; h.plain && lo == 0 {
					return []protocol.CommandOutputMessage{{Message: "commands.generic.syntax", Parameters: []string{"", "quantity", "=0"}}}
				}
			}
		}
		n := 0
		for i, x := range h.bag[c[2]] {
			if x.id == c[1] && (slot < 0 || slot == i) {
				n += x.n
			}
		}
		if n < lo || n > hi {
			return no
		}
	}
	return yes
}

// handOver changes what Player One carries.
func (h *fakeXbox) handOver(f []string) string {
	s := strings.Join(f, " ")
	if !strings.Contains(s, `"Player One"`) {
		return ""
	}
	r := strings.Fields(strings.Replace(s, `"Player One"`, "P", 1))
	switch r[0] {
	case "/give":
		n := 1
		if len(r) > 3 {
			n, _ = strconv.Atoi(r[3])
		}
		for i := range 27 {
			if h.bag["slot.inventory"][i].n == 0 {
				h.bag["slot.inventory"][i] = carried{r[2], n}
				break
			}
		}
	case "/replaceitem": // /replaceitem entity P slot.hotbar 3 air
		n, _ := strconv.Atoi(r[4])
		delete(h.bag[r[3]], n)
		return "commands.replaceitem.success.entity"
	}
	return ""
}

func (s *studio) getJSON(t *testing.T, path string, into any) {
	t.Helper()
	w := httptest.NewRecorder()
	s.get(w, httptest.NewRequest(http.MethodGet, path, nil))
	if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
		t.Fatal(path, err, w.Body.String())
	}
}

type seenPlayer struct {
	Name, Mode, On, Place string
	Host, Near            bool
	Level                 int
	Pos                   [3]int32
	Wear                  [wearAll]*gear
	Slot                  int
	Bag                   struct {
		Busy     bool
		Done, Of int
		Error    string
		Items    []gear
	}
}

// TestPlayers lists the players, with what they wear, and reads what one of them carries.
func TestPlayers(t *testing.T) {
	for _, way := range []string{"", "plain", "curt", "strict"} {
		t.Run("a console that's "+way, func(t *testing.T) {
			h := startHost(t)
			h.flatten(40)
			h.land, h.asks, h.plain, h.curt = true, "feet", way == "plain", way == "curt"
			if way == "strict" { // drops anyone who sends what a player's game wouldn't
				h.touchy = func(c string, n int) bool { return len(c) > 256 || n > 60 }
			}
			h.player = [3]float32{10.5, -60, 10.5}
			s := testStudio(t, h)
			var p seenPlayer
			var l struct{ Players []seenPlayer }
			for i := 0; ; i++ {
				s.getJSON(t, "/w/players?name=Player+One", &l)
				if len(l.Players) == 1 && (l.Players[0].Level == 27 || way == "curt") && l.Players[0].Wear[wearHand] != nil {
					p = l.Players[0]
					break
				}
				if i > 60 {
					t.Fatalf("never learnt about the player: %+v", l)
				}
				time.Sleep(100 * time.Millisecond)
			}
			if p.Mode != "Survival" || !p.Host || p.On != "Xbox" || !p.Near {
				t.Errorf("wrong about the player: %+v", p)
			}
			if c := p.Wear[wearChest]; c == nil || c.ID != "diamond_chestplate" || len(c.Ench) != 2 || c.Ench[0].Name != "Protection" || c.Ench[0].Level != 4 {
				t.Errorf("wrong chestplate: %+v", c)
			}
			if p.Wear[wearLegs] != nil || p.Wear[wearHand].ID != "diamond_axe" || p.Slot != 0 {
				t.Error("wrong about the rest")
			}
			look := func(ender bool, item string) seenPlayer {
				t.Helper()
				if err := s.lookIn("Player One", ender, item); err != nil {
					t.Fatal(err)
				}
				for i := 0; i < 2400; i++ {
					s.getJSON(t, "/w/players?name=Player+One", &l)
					if !l.Players[0].Bag.Busy {
						return l.Players[0]
					}
					time.Sleep(50 * time.Millisecond)
				}
				t.Fatal("it never finished looking")
				return seenPlayer{}
			}
			began := time.Now()
			p = look(true, "")
			t.Logf("%d questions in %.1f s", h.quizzed, time.Since(began).Seconds())
			if p.Bag.Error != "" {
				t.Fatal(p.Bag.Error)
			}
			same := func() {
				t.Helper()
				n := 0
				for _, l := range h.bag {
					n += len(l)
				}
				if len(p.Bag.Items) != n {
					t.Errorf("found %d stacks, not %d: %+v", len(p.Bag.Items), n, p.Bag.Items)
				}
				loc := map[string]string{"hotbar": "slot.hotbar", "bag": "slot.inventory", "ender": "slot.enderchest"}
				for _, g := range p.Bag.Items {
					if w := h.bag[loc[g.Where]][g.Slot]; w.id != g.ID || w.n != g.N {
						t.Errorf("%s %d has %+v, not %d of %s", g.Where, g.Slot, w, g.N, g.ID)
					}
				}
			}
			same()
			// give one thing and take another, then look only for those
			if _, err := s.command(t.Context(), []string{`/give "Player One" emerald 5`, `/replaceitem entity "Player One" slot.hotbar 2 air`}); err != nil {
				t.Fatal(err)
			}
			look(false, "emerald")
			p = look(false, "torch")
			same()
			if way == "curt" {
				if h.hushed || s.conf.Hushed {
					t.Error("the chat was left without replies", h.hushed, s.conf.Hushed)
				}
				if p.Level != 27 {
					t.Error("the level is", p.Level)
				}
				h.hushed, s.conf.Hushed = true, true // as if the connection was lost part way
				s.state()
				for i := 0; s.conf.Hushed && i < 50; i++ {
					time.Sleep(50 * time.Millisecond)
				}
				if h.hushed || s.conf.Hushed {
					t.Error("the chat was not put back", h.hushed, s.conf.Hushed)
				}
			}
			if h.loud > 1 || h.loud > 0 && way != "curt" {
				t.Error(h.loud, "questions would have shown in the chat")
			}
			for _, u := range []string{"face.png", "skin.png", "shape"} {
				w := httptest.NewRecorder()
				if s.get(w, httptest.NewRequest(http.MethodGet, "/w/player/"+u+"?name=Player+One", nil)); w.Code != 200 || w.Body.Len() < 200 {
					t.Error(u, w.Code, w.Body.Len())
				}
			}
			h.mu.Lock()
			h.op = false
			h.mu.Unlock()
			if p = look(false, ""); !strings.Contains(p.Bag.Error, "Operator") {
				t.Error("without Operator it says", p.Bag.Error)
			}
		})
	}
}

// TestFigure checks that skins land on the right parts of the body, in each form a skin can take.
func TestFigure(t *testing.T) {
	sk := testSkin()
	std := figureOf(&sk, "x")
	face := func(f *figure, x, y int) [3]uint8 { c := f.face().NRGBAAt(x, y); return [3]uint8{c.R, c.G, c.B} }
	img := plainSkin("Player One")
	c := img.NRGBAAt(8+1, 8+4) // the white of an eye, on the left as you look at them
	if got := face(std, 12, 36); got != [3]uint8{c.R, c.G, c.B} {
		t.Error("the eye is", got, "not", c)
	}
	// The same body, sent as a shape of its own, should come out the same.
	var bones []map[string]any
	for _, b := range standard(false, false) {
		var cubes []map[string]any
		for _, c := range b.Cubes {
			m := map[string]any{"origin": c.Origin, "size": c.Size, "uv": c.UV}
			if c.Inflate != nil {
				m["inflate"] = *c.Inflate
			}
			cubes = append(cubes, m)
		}
		bones = append(bones, map[string]any{"name": b.Name, "pivot": b.Pivot, "cubes": cubes})
	}
	own := sk
	own.SkinResourcePatch = []byte(`{"geometry":{"default":"geometry.persona_1"}}`)
	own.SkinGeometry, _ = json.Marshal(map[string]any{"format_version": "1.14.0", "minecraft:geometry": []any{map[string]any{"description": map[string]any{"identifier": "geometry.persona_1", "texture_width": 64, "texture_height": 64}, "bones": bones}}})
	f := figureOf(&own, "x")
	if len(f.verts) != len(std.verts) {
		t.Fatal(len(f.verts), "corners, not", len(std.verts))
	}
	for i := range f.verts {
		if f.verts[i] != std.verts[i] {
			t.Fatal("corner", i, "is", f.verts[i], "not", std.verts[i])
		}
	}
	// The right arm hangs on the left of the picture, and the face looks out of it.
	for _, v := range std.verts {
		if v.limb == 2 && v.p[0] > -3.7 || v.limb == 3 && v.p[0] < 3.7 {
			t.Fatal("an arm is on the wrong side:", v)
		}
	}
	for _, bad := range [][]byte{nil, []byte("{"), []byte(`{"minecraft:geometry":3}`), []byte(`{"geometry.persona_1":{"bones":[{"name":"a","parent":"a"},{"name":"b","parent":"c"},{"name":"c","parent":"b","cubes":[{"uv":{"north":{}}}]}]}}`)} {
		own.SkinGeometry = bad
		if f := figureOf(&own, "x"); len(f.verts) != len(std.verts) {
			t.Error("a shape that can't be read gave", len(f.verts), "corners")
		}
	}
	w := [wearAll]*gear{{ID: "iron_helmet"}, {ID: "elytra"}, {ID: "leather_leggings", dye: 0xff00ff00}, {ID: "diamond_boots", Ench: []ench{{"feather_falling", "", 4}}}, {ID: "netherite_sword"}, {ID: "chest"}}
	out, pic := std.dressed(w)
	if len(out.V) != 8*len(out.L) || !out.Held || pic.Rect != image.Rect(0, 0, 128, 192) {
		t.Error("the dressed figure is wrong:", len(out.V), len(out.L), out.Held, pic.Rect)
	}
	for i, v := range out.V {
		if i%8 > 5 && (v < 0 || v > 1) {
			t.Fatal("a corner's picture is off the edge:", v)
		}
	}
}

// TestIcons draws a picture of everything the game names, and checks none comes out blank.
func TestIcons(t *testing.T) {
	names := append([]string{}, usualItems...)
	for _, s := range theBook().list {
		names = append(names, bare(s))
	}
	for _, n := range names {
		any := false
		for _, v := range iconOf(n).Pix {
			any = any || v > 0
		}
		if !any && n != "air" {
			t.Error("no picture of", n)
		}
	}
	for _, id := range []string{"diamond_pickaxe", "bow", "netherite_boots", "elytra", "trident", "mace"} {
		if len(fitting(id)) < 3 {
			t.Error(id, "takes only", fitting(id))
		}
	}
	if len(fitting("dirt")) != 0 {
		t.Error("dirt can be enchanted")
	}
}

// TestDropped has a console that drops the builder when he looks in a bag. He should go more carefully the next time, and
// give up after that, until there's a newer MapDrop.
func TestDropped(t *testing.T) {
	h := startHost(t)
	h.flatten(40)
	h.land, h.asks = true, "feet"
	h.player = [3]float32{10.5, -60, 10.5}
	h.touchy = func(c string, _ int) bool { return strings.Contains(c, "hasitem=[") }
	s := testStudio(t, h)
	time.Sleep(500 * time.Millisecond)
	if err := s.lookIn("Player One", false, ""); err != nil {
		t.Fatal(err)
	}
	for i := 0; s.a.bot.Err() == nil || !s.dropped(); i++ {
		if i > 200 {
			t.Fatal("not dropped")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if s.conf.Shy != 1 || !strings.Contains(s.conf.ShyWhy, "longest") {
		t.Fatal(s.conf.Shy, s.conf.ShyWhy)
	}
	t.Log(s.conf.ShyWhy)
}

func (s *studio) dropped() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conf.Shy > 0
}

// TestCareful looks in a bag after the builder has been dropped for it once, on a console that would drop him again for
// asking about several things at once or quickly. After twice, he leaves it alone until there's a newer MapDrop.
func TestCareful(t *testing.T) {
	h := startHost(t)
	h.flatten(40)
	h.land, h.asks = true, "feet"
	h.player = [3]float32{10.5, -60, 10.5}
	h.touchy = func(c string, n int) bool { return strings.Contains(c, "hasitem=[") || n > 20 }
	s := testStudio(t, h)
	s.conf.Shy, s.conf.ShyIn = 1, version
	time.Sleep(500 * time.Millisecond)
	if err := s.lookIn("Player One", false, ""); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	var l struct{ Players []seenPlayer }
	for {
		time.Sleep(50 * time.Millisecond)
		if s.getJSON(t, "/w/players?name=Player+One", &l); len(l.Players) != 1 {
			t.Fatal("dropped again: ", s.conf.ShyWhy)
		}
		if !l.Players[0].Bag.Busy {
			break
		}
	}
	n := len(h.bag["slot.hotbar"]) + len(h.bag["slot.inventory"])
	if b := l.Players[0].Bag; b.Error != "" || len(b.Items) != n {
		t.Error(b.Error, len(b.Items), "stacks, not", n)
	}
	t.Logf("%.0f s", time.Since(began).Seconds())
	s.conf.Shy = 2
	if err := s.lookIn("Player One", false, ""); err == nil {
		t.Error("tried a third time")
	}
	s.conf.ShyIn = "0.1"
	if err := s.lookIn("Player One", false, "dirt"); err != nil {
		t.Error("a newer MapDrop still won't try:", err)
	}
	time.Sleep(time.Second)
}
