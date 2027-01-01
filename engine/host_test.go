package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"log/slog"
	"math"
	"math/rand/v2"
	"net"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/df-mc/go-nethernet"
	"github.com/df-mc/go-nethernet/discovery"
	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// fakeXbox is a stand-in for a world hosted by a console: LAN discovery, a real NetherNet connection and login,
// and the subset of commands the builder uses, with the game's limits and error messages.
type fakeXbox struct {
	t       testing.TB
	addr    *net.UDPAddr
	mu      sync.Mutex
	blocks  map[[3]int32]string
	area    [4]int32
	areaAt  time.Time
	marks   map[string]bool // hidden marks left in the world
	op      bool
	cheats  bool
	perTick int // commands handled per 50 ms, 0 for no limit
	tick    int64
	used    int
	refused int
	dropAt  int // close the connection after this many commands
	count   int
	names   map[string]map[string]map[string]bool
	bad     map[string]int
	drops   bool
	chests  map[[3]int32]map[int]string
	guest   *minecraft.Conn // the builder. Only one guest at a time
	rude    bool            // drops the builder at its first click
	holds   string
	signs   map[[3]int32]string
	pots    map[[3]int32]string
	beds    int
	player  [3]float32
	went    []string
	away    bool   // the other player is out of the guest's sight
	asks    string // how this console can say where they are: "feet", "all" or nothing
	asked   int
	bag     map[string]map[int]carried // what Player One carries, by place and slot
	level   int
	mode    string
	since   time.Time
	burst   int
	tooLong atomic.Int32
	touchy  func(cmd string, waiting int) bool // whether to drop the builder over a command, given how many came at once
	sight   float32                            // how far off the builder can see a player, if that's being tested
	nowhere bool                               // won't say where a player is
	hushed  bool                               // replies to commands are kept out of the chat
	plain   bool                               // can't be asked about having none of something
	quizzed int
	sent    []string // everything from the Commands screen
	land    bool     // shows guests the land, as a real console does
	lands   map[string]uint32
	tall    int32 // sections the land goes up, if more than 9
	deaf    int   // clicks ignored for naming the wrong block
	loading bool  // the guest is still behind a loading screen, so nothing done by hand counts
	early   int   // things done by hand that were thrown away for that
	curt    bool  // doesn't say where a player is when the answer is no
	loud    int   // answers about players that everyone's chat shows
	popped  int
	stuck   bool     // signs that are already up can't be opened
	hush    bool     // whoever writes a sign isn't told
	turn    int      // which way the helper faces, in sixteenths from south
	never   [3]int32 // a place where nothing can be put
	nodoor  [3]int32 // a place where no command can put a door
	looks   int      // which way the helper faces, as a bed's direction
	shy     bool     // turns the second guest away
	strict  bool     // half a door or tall plant is gone by the next tick, and a top half needs its bottom half, as reported from a real Xbox
	alone   map[[3]int32]bool
	at      int64               // the tick alone was last looked at
	seat    [2]int32            // the chunk the builder is in
	told    map[[3]int32][]byte // the sections he's been given
	reads   int                 // how many columns he has asked for
	lag     time.Duration       // how long land takes to come
	slow    int                 // chunks sent each 50 ms, 0 for all at once
	near    int32               // how many chunks he can see, if not 6
}

func vanilla(t testing.TB) map[string]map[string]map[string]bool {
	b, err := os.ReadFile("../data/mojang-blocks.json")
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Props []struct {
			Name   string `json:"name"`
			Values []struct {
				Value any `json:"value"`
			} `json:"values"`
		} `json:"block_properties"`
		Items []struct {
			Name  string `json:"name"`
			Props []struct {
				Name string `json:"name"`
			} `json:"properties"`
		} `json:"data_items"`
	}
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	vals := map[string]map[string]bool{}
	for _, p := range d.Props {
		vals[p.Name] = map[string]bool{}
		for _, v := range p.Values {
			s := fmt.Sprint(v.Value)
			if x, ok := v.Value.(string); ok {
				s = strconv.Quote(x)
			}
			vals[p.Name][s] = true
		}
	}
	out := map[string]map[string]map[string]bool{}
	for _, i := range d.Items {
		m := map[string]map[string]bool{}
		for _, p := range i.Props {
			m[p.Name] = vals[p.Name]
		}
		out[i.Name] = m
	}
	return out
}

// plainSignals keeps the listener from replacing the announced world details with its own.
type plainSignals struct{ nethernet.Signaling }

func (plainSignals) PongData([]byte) {}

func startHost(t testing.TB) *fakeXbox {
	h := &fakeXbox{t: t, blocks: map[[3]int32]string{}, op: true, cheats: true, names: vanilla(t), bad: map[string]int{}, drops: true, signs: map[[3]int32]string{}, pots: map[[3]int32]string{}}
	l, addr := listenLAN(t)
	h.addr = addr
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go h.serve(c.(*minecraft.Conn))
		}
	}()
	return h
}

// listenLAN announces a world on the network the way a console does, and accepts connections to it.
func listenLAN(t testing.TB) (*minecraft.Listener, *net.UDPAddr) {
	var u *net.UDPAddr
	if a := os.Getenv("HOST_ADDR"); a != "" { // a fixed address, such as :7551, to be found by a real broadcast
		u, _ = net.ResolveUDPAddr("udp4", a)
	} else {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		u = c.LocalAddr().(*net.UDPAddr)
		c.Close()
	}
	addr := u.String()
	if u.IP == nil {
		addr = fmt.Sprintf(":%d", u.Port)
	}
	d, err := discovery.ListenConfig{NetworkID: rand.Uint64(), DisableRequests: true, Log: quietLog, MaxPacket: 1472}.Listen(addr)
	if err != nil {
		t.Fatal(err)
	}
	d.ServerData(&discovery.ServerData{ServerName: "TestXbox", LevelName: "My Flat World", Protocol: protocol.CurrentProtocol, Version: protocol.CurrentVersion, GameType: 1, PlayerCount: 1, MaxPlayerCount: 8, AcceptsOnlineAuth: true, AcceptsSelfSignedAuth: os.Getenv("NO_GUESTS") == "", Nonce: "abc123", ConnectionType: 4})
	l, err := minecraft.ListenConfig{AuthenticationDisabled: true, ErrorLog: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug})), StatusProvider: minecraft.NewStatusProvider("x", "y")}.ListenNetwork(minecraft.NetherNet{Signaling: plainSignals{d}, ListenConfig: nethernet.ListenConfig{AllowAnonymous: true}}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close(); d.Close() })
	return l, u
}

var cmdRe = regexp.MustCompile(`^/(fill|setblock) ((?:-?\d+ )+)(\S+)(?: (\[.*\]))?$`)
var propRe = regexp.MustCompile(`"([^"]+)"=("[^"]*"|[^,\]]+)`)

func (h *fakeXbox) serve(c *minecraft.Conn) {
	defer c.Close()
	h.mu.Lock()
	if h.guest != nil { // what a real Xbox does when a second guest joins from the same phone
		_ = h.guest.Close()
	}
	h.guest = c
	h.mu.Unlock()
	if c.ClientData().Nonce != "abc123" {
		h.t.Error("the builder didn't return the host's nonce")
	}
	if err := c.StartGame(minecraft.GameData{WorldName: "My Flat World", EntityRuntimeID: 1, EntityUniqueID: 1, PlayerPosition: h.spawnAt(), WorldGameMode: 1, ChunkRadius: 8, BaseGameVersion: "1.26.70", Difficulty: 2, GameRules: []protocol.GameRule{{Name: "dotiledrops", Value: true}, {Name: "keepinventory", Value: false}, {Name: "dodaylightcycle", Value: true}, {Name: "doweathercycle", Value: true}, {Name: "mobgriefing", Value: true}, {Name: "pvp", Value: true}, {Name: "showcoordinates", Value: true}, {Name: "domobspawning", Value: true}, {Name: "tntexplodes", Value: true}}, Items: itemNumbers()}); err != nil {
		return
	}
	h.mu.Lock()
	h.loading = true
	h.mu.Unlock()
	h.lets(c, true)
	if h.land {
		_ = c.WritePacket(&packet.PlayerList{Entries: []protocol.PlayerListEntry{{UUID: oneID, EntityUniqueID: 7, Username: "Player One"}}})
		_ = c.WritePacket(&packet.AddPlayer{UUID: uuid.New(), Username: "Player One", EntityRuntimeID: 7, Position: h.player, AbilityData: protocol.AbilityData{EntityUniqueID: 7}})
		h.around(c, 0, 0, 6)
		h.company(c)
	}
	for {
		pk, err := c.ReadPacket()
		if err != nil {
			return
		}
		h.byHand(c, pk)
		if q, ok := pk.(*packet.SubChunkRequest); ok && h.land {
			h.mu.Lock()
			o := &packet.SubChunk{Dimension: q.Dimension, Position: q.Position}
			h.reads++
			far := !h.inView([2]int32{q.Position[0], q.Position[2]})
			for _, f := range q.Offsets {
				if far {
					o.SubChunkEntries = append(o.SubChunkEntries, protocol.SubChunkEntry{Offset: f, Result: protocol.SubChunkResultChunkNotFound})
					continue
				}
				e := protocol.SubChunkEntry{Offset: f, Result: protocol.SubChunkResultSuccessAllAir}
				b := h.section(q.Position[0]+int32(f[0]), q.Position[1]+int32(f[1]), q.Position[2]+int32(f[2]))
				if b != nil {
					e.Result, e.RawPayload = protocol.SubChunkResultSuccess, protocol.Option(b)
				}
				if h.told == nil {
					h.told = map[[3]int32][]byte{}
				}
				h.told[[3]int32{q.Position[0] + int32(f[0]), q.Position[1] + int32(f[1]), q.Position[2] + int32(f[2])}] = b
				o.SubChunkEntries = append(o.SubChunkEntries, e)
			}
			lag := h.lag
			h.mu.Unlock()
			if lag > 0 {
				time.AfterFunc(lag, func() { _ = c.WritePacket(o) })
			} else {
				_ = c.WritePacket(o)
			}
		}
		r, ok := pk.(*packet.CommandRequest)
		if !ok {
			continue
		}
		if len(r.CommandLine) > 512 { // a real Xbox stops answering and drops whoever sent it
			h.tooLong.Add(1)
			return
		}
		h.mu.Lock()
		if now := time.Now(); now.Sub(h.since) > 50*time.Millisecond {
			h.since, h.burst = now, 0
		}
		if h.burst++; h.touchy != nil && h.touchy(r.CommandLine, h.burst) {
			h.mu.Unlock()
			return
		}
		l := h.says(r.CommandLine)
		if l == nil {
			l = h.whereIs(r.CommandLine)
		}
		if l != nil {
			h.mu.Unlock()
			n := uint32(1)
			if strings.HasPrefix(r.CommandLine, "/testfor @a[") && !l[0].Success {
				n = 0
			}
			_ = c.WritePacket(&packet.CommandOutput{CommandOrigin: r.CommandOrigin, OutputType: packet.CommandOutputTypeAllOutput, SuccessCount: n, OutputMessages: l})
			continue
		}
		n, msg := h.command(r.CommandLine)
		h.count++
		drop := h.dropAt > 0 && h.count == h.dropAt
		h.mu.Unlock()
		if drop {
			return
		}
		_ = c.WritePacket(&packet.CommandOutput{CommandOrigin: r.CommandOrigin, OutputType: packet.CommandOutputTypeAllOutput, SuccessCount: n, OutputMessages: h.replies(n > 0, msg)})
	}
}

// lets tells the guest what they may do. A loading screen adds a layer of its own.
func (h *fakeXbox) lets(c *minecraft.Conn, loading bool) {
	l := []protocol.AbilityLayer{{Type: protocol.AbilityLayerTypeBase, Abilities: protocol.AbilityCount - 1, Values: protocol.AbilityBuild}}
	if loading {
		l = append(l, protocol.AbilityLayer{Type: protocol.AbilityLayerTypeLoadingScreen, Abilities: protocol.AbilityBuild | protocol.AbilityInvulnerable, Values: protocol.AbilityInvulnerable})
	}
	_ = c.WritePacket(&packet.UpdateAbilities{AbilityData: protocol.AbilityData{EntityUniqueID: 1, Layers: l}})
}

// byHand answers what the helper does with its hands: opening and writing signs, and planting pots.
func (h *fakeXbox) byHand(c *minecraft.Conn, pk packet.Packet) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := pk.(*packet.InventoryTransaction); ok && h.rude {
		h.rude = false
		_ = c.Close()
		return
	}
	if h.shy {
		return
	}
	if l, ok := pk.(*packet.ServerBoundLoadingScreen); ok && l.Type == packet.LoadingScreenTypeEnd {
		h.loading = false
		h.lets(c, false)
	}
	if h.loading { // as a real console does, without a word
		switch pk.(type) {
		case *packet.InventoryTransaction, *packet.BlockActorData:
			h.early++
			return
		}
	}
	switch p := pk.(type) {
	case *packet.InventoryTransaction:
		u, ok := p.TransactionData.(*protocol.UseItemTransactionData)
		if !ok {
			return
		}
		at := [3]int32(u.BlockPosition)
		if u.BlockRuntimeID != h.number(at) { // a real console ignores a click that names the wrong block
			h.deaf++
			return
		}
		switch b := h.blocks[at]; {
		case strings.HasSuffix(h.holds, "_sign") && u.BlockFace > 0:
			p := at
			p[[6]int{1, 1, 2, 2, 0, 0}[u.BlockFace]] += [6]int32{-1, 1, -1, 1, -1, 1}[u.BlockFace]
			if h.blocks[p] != "" || b == "" {
				return
			}
			w := map[string]string{"oak_sign": "", "dark_oak_sign": "darkoak_"}
			n, ok := w[h.holds]
			if !ok {
				n = strings.TrimSuffix(h.holds, "sign")
			}
			if u.BlockFace == 1 {
				h.blocks[p] = fmt.Sprintf(`minecraft:%sstanding_sign["ground_sign_direction"=%d]`, n, h.turn)
			} else {
				h.blocks[p] = fmt.Sprintf(`minecraft:%swall_sign["facing_direction"=%d]`, n, u.BlockFace)
			}
			delete(h.signs, p)
			_ = c.WritePacket(&packet.UpdateBlock{Position: protocol.BlockPos(p), NewBlockRuntimeID: h.number(p), Flags: packet.BlockUpdateNetwork})
			_ = c.WritePacket(&packet.OpenSign{Position: protocol.BlockPos(p), FrontSide: true})
		case strings.Contains(b, "_sign") && h.holds == "" && h.stuck:
			h.deaf++
		case strings.Contains(b, "_sign") && h.holds == "":
			_ = c.WritePacket(&packet.OpenSign{Position: u.BlockPosition, FrontSide: true})
		case h.holds == "bed" && u.BlockFace == 1:
			d := [4][2]int32{{0, 1}, {-1, 0}, {0, -1}, {1, 0}}[h.looks]
			foot, head := [3]int32{at[0], at[1] + 1, at[2]}, [3]int32{at[0] + d[0], at[1] + 1, at[2] + d[1]}
			if h.blocks[foot] == "" && h.blocks[head] == "" {
				h.blocks[foot] = fmt.Sprintf(`minecraft:bed["direction"=%d,"head_piece_bit"=false,"occupied_bit"=false]`, h.looks)
				h.blocks[head] = fmt.Sprintf(`minecraft:bed["direction"=%d,"head_piece_bit"=true,"occupied_bit"=false]`, h.looks)
				h.beds++
			}
		case strings.HasSuffix(h.holds, "_door") && u.BlockFace == 1:
			low, up := [3]int32{at[0], at[1] + 1, at[2]}, [3]int32{at[0], at[1] + 2, at[2]}
			if h.blocks[low] == "" && h.blocks[up] == "" {
				f := `minecraft:` + h.holds + `["door_hinge_bit"=false,"minecraft:cardinal_direction"="` + [4]string{"west", "north", "east", "south"}[h.looks] + `","open_bit"=false,"upper_block_bit"=`
				h.blocks[low], h.blocks[up] = f+"false]", f+"true]"
			}
		case strings.Contains(b, "flower_pot") && h.holds != "":
			h.pots[at] = h.holds
			_ = c.WritePacket(&packet.BlockActorData{Position: u.BlockPosition, NBTData: map[string]any{"id": "FlowerPot", "PlantBlock": map[string]any{"name": "minecraft:" + h.holds}}})
		}
	case *packet.BlockActorData:
		f, _ := p.NBTData["FrontText"].(map[string]any)
		h.signs[[3]int32(p.Position)], _ = f["Text"].(string)
		if !h.hush {
			_ = c.WritePacket(p)
		}
	}
}

func (h *fakeXbox) command(s string) (uint32, string) {
	if f := strings.Fields(s); len(f) > 5 && h.op && h.cheats && (f[0] == "/tp" && len(f) == 9 && f[5] == "facing" || f[0] == "/replaceitem" && f[1] == "entity" && f[2] == "@s") {
		if f[0] == "/tp" {
			var p [3]float64
			for i := range p {
				p[i], _ = strconv.ParseFloat(f[2+i], 64)
			}
			lx, _ := strconv.ParseFloat(f[6], 64)
			lz, _ := strconv.ParseFloat(f[8], 64)
			yaw := math.Atan2(-(lx-p[0]), lz-p[2]) * 180 / math.Pi
			h.turn = int(math.Floor((yaw+180)*16/360+.5)) & 15
			switch dx, dz := lx-p[0], lz-p[2]; {
			case math.Abs(dz) > math.Abs(dx) && dz > 0:
				h.looks = 0
			case math.Abs(dz) > math.Abs(dx):
				h.looks = 2
			case dx < 0:
				h.looks = 1
			default:
				h.looks = 3
			}
			_ = h.guest.WritePacket(&packet.MovePlayer{EntityRuntimeID: 1, Position: [3]float32{float32(p[0]), float32(p[1]) + 1.62, float32(p[2])}, Mode: packet.MoveModeTeleport})
			return 1, "commands.tp.success"
		}
		h.holds = f[5]
		_ = h.guest.WritePacket(&packet.InventorySlot{WindowID: protocol.WindowIDInventory, NewItem: protocol.ItemInstance{StackNetworkID: 1, Stack: protocol.ItemStack{ItemType: protocol.ItemType{NetworkID: 5}, Count: 1}}})
		return 1, "commands.replaceitem.success"
	}
	if s == "/tp @s ~ ~ ~" { // a job is starting: whatever the test changed by itself has been seen by now
		h.tell()
	}
	switch {
	case !h.op:
		return 0, "commands.generic.unknown"
	case !h.cheats:
		return 0, "commands.generic.disabled"
	case h.land && h.plays(s) != "":
		return 0, h.plays(s) // the count can't be relied on
	case h.land && strings.HasPrefix(s, "/tp @s \"Player One\""), h.land && strings.HasPrefix(s, "/tp @s ") && !strings.Contains(s, "~"):
		p := h.player
		if !strings.Contains(s, "Chaz") {
			fmt.Sscanf(s, "/tp @s %f %f %f", &p[0], &p[1], &p[2])
		}
		h.went = append(h.went, s)
		if d := math.Hypot(float64(p[0]-h.player[0]), float64(p[2]-h.player[2])); h.sight > 0 && (d > float64(h.sight)) != h.away {
			if h.away = !h.away; h.away {
				_ = h.guest.WritePacket(&packet.RemoveActor{EntityUniqueID: 7})
			} else {
				_ = h.guest.WritePacket(&packet.AddPlayer{UUID: uuid.New(), Username: "Player One", EntityRuntimeID: 7, Position: h.player, AbilityData: protocol.AbilityData{EntityUniqueID: 7}})
				h.dress(h.guest)
			}
		}
		_ = h.guest.WritePacket(&packet.MovePlayer{EntityRuntimeID: 1, Position: [3]float32{p[0], p[1] + 1.62, p[2]}, Mode: packet.MoveModeTeleport})
		g := h.guest
		go h.around(g, int32(math.Floor(float64(p[0]))), int32(math.Floor(float64(p[2]))), 6)
		if !strings.Contains(s, "Chaz") {
			return 0, "commands.tp.success.coordinates" // the real reply for a position. The count can't be relied on
		}
		return 1, "commands.tp.success"
	case h.land && strings.HasPrefix(s, "/tp \"Player One\" "):
		h.went = append(h.went, s)
		fmt.Sscanf(s, "/tp \"Player One\" %f %f %f", &h.player[0], &h.player[1], &h.player[2])
		_ = h.guest.WritePacket(&packet.MovePlayer{EntityRuntimeID: 7, Position: [3]float32{h.player[0], h.player[1] + 1.62, h.player[2]}})
		return 1, "commands.tp.success"
	case strings.HasPrefix(s, "/summon minecart "), strings.HasPrefix(s, "/kill @e[type=minecart,"):
		return 1, "commands.summon.success"
	case strings.HasPrefix(s, "/tp "), strings.HasPrefix(s, "/gamemode "):
		return 1, "commands.tp.success"
	case strings.HasPrefix(s, "/gamerule dotiledrops "):
		h.drops = strings.HasSuffix(s, "true")
		return 1, "commands.gamerule.success"
	case s == "/clear @s":
		h.holds = ""
		return 1, "commands.clear.success"
	case strings.HasPrefix(s, "/scoreboard objectives "):
		f := strings.Fields(s)
		if h.marks == nil {
			h.marks = map[string]bool{}
		}
		switch had := h.marks[f[3]]; {
		case f[2] == "remove":
			delete(h.marks, f[3])
			return 1, "commands.scoreboard.objectives.remove.success"
		case had:
			return 0, "commands.scoreboard.objectives.add.alreadyExists"
		}
		h.marks[f[3]] = true
		return 1, "commands.scoreboard.objectives.add.success"
	case strings.HasPrefix(s, "/tickingarea remove"):
		h.area = [4]int32{}
		return 1, "commands.tickingarea-remove.success"
	case strings.HasPrefix(s, "/tickingarea add "):
		var y int32
		fmt.Sscanf(s, "/tickingarea add %d %d %d %d %d %d", &h.area[0], &y, &h.area[1], &h.area[2], &y, &h.area[3])
		h.areaAt = time.Now().Add(150 * time.Millisecond)
		return 1, "commands.tickingarea-add-bounds.success"
	}
	if f := strings.Fields(s); f[0] == "/testforblock" && len(f) >= 5 {
		var p [3]int32
		for i := range p {
			n, _ := strconv.Atoi(f[1+i])
			p[i] = int32(n)
		}
		b := h.blocks[p]
		if len(f) == 5 { // a name alone matches the block in any state
			if !h.land && (time.Now().Before(h.areaAt) || p[0] < h.area[0] || p[0] > h.area[2] || p[2] < h.area[1] || p[2] > h.area[3]) {
				return 0, "commands.testforblock.outOfWorld"
			}
			if n, _, _ := strings.Cut(b, "["); f[4] == "air" && b == "" || n == "minecraft:"+f[4] {
				return 1, "commands.testforblock.success"
			}
			return 0, "commands.testforblock.failed"
		}
		ok := strings.HasPrefix(b, "minecraft:"+f[4]) && len(f) == 6
		if ok {
			for _, kv := range propRe.FindAllString(f[5], -1) {
				ok = ok && strings.Contains(b, kv)
			}
		}
		if !ok {
			return 0, "commands.testforblock.failed.tile"
		}
		return 1, "commands.testforblock.success"
	}
	if strings.HasPrefix(s, "/testforblocks ") {
		var a [9]int32
		if n, _ := fmt.Sscanf(s, "/testforblocks %d %d %d %d %d %d %d %d %d", &a[0], &a[1], &a[2], &a[3], &a[4], &a[5], &a[6], &a[7], &a[8]); n != 9 {
			h.bad["syntax: "+s]++
			return 0, "commands.generic.syntax"
		}
		if time.Now().Before(h.areaAt) || a[0] < h.area[0] || a[3] > h.area[2] || a[2] < h.area[1] || a[5] > h.area[3] || a[7]+a[4]-a[1] > 319 {
			return 0, "commands.compare.outOfWorld"
		}
		if (a[3]-a[0]+1)*(a[4]-a[1]+1)*(a[5]-a[2]+1) > 524288 {
			return 0, "commands.compare.tooManyBlocks"
		}
		for x := a[0]; x <= a[3]; x++ {
			for y := a[1]; y <= a[4]; y++ {
				for z := a[2]; z <= a[5]; z++ {
					if h.blocks[[3]int32{x, y, z}] != h.blocks[[3]int32{x - a[0] + a[6], y - a[1] + a[7], z - a[2] + a[8]}] {
						return 0, "commands.compare.failed"
					}
				}
			}
		}
		return 1, "commands.compare.success"
	}
	if f := strings.Fields(s); f[0] == "/replaceitem" && len(f) == 10 && f[1] == "block" && f[5] == "slot.container" {
		var p [3]int32
		for i := range p {
			n, _ := strconv.Atoi(f[2+i])
			p[i] = int32(n)
		}
		slot, _ := strconv.Atoi(f[6])
		if time.Now().Before(h.areaAt) || p[0] < h.area[0] || p[0] > h.area[2] || p[2] < h.area[1] || p[2] > h.area[3] {
			return 0, "commands.setblock.outOfWorld"
		}
		if n := h.blocks[p]; !hasAny(n, "chest", "barrel", "furnace", "hopper", "dispenser", "dropper", "brewing_stand", "shulker_box", "crafter", "smoker") || slot > 26 {
			return 0, "commands.replaceitem.noContainer"
		}
		if h.chests == nil {
			h.chests = map[[3]int32]map[int]string{}
		}
		if h.chests[p] == nil {
			h.chests[p] = map[int]string{}
		}
		h.chests[p][slot] = strings.Join(f[7:], " ")
		return 1, "commands.replaceitem.success"
	}
	if h.perTick > 0 {
		if n := time.Now().UnixMilli() / 50; n != h.tick {
			h.tick, h.used = n, 0
		}
		if h.used++; h.used > h.perTick {
			h.refused++
			return 0, "commands.generic.too.many.requests"
		}
	}
	m := cmdRe.FindStringSubmatch(s)
	if m == nil {
		h.bad["syntax: "+s]++
		return 0, "commands.generic.syntax"
	}
	var p []int32
	for _, f := range strings.Fields(m[2]) {
		n, _ := strconv.Atoi(f)
		p = append(p, int32(n))
	}
	if m[1] == "setblock" {
		p = append(p, p...)
	}
	if len(p) != 6 {
		h.bad["syntax: "+s]++
		return 0, "commands.generic.syntax"
	}
	name := "minecraft:" + m[3]
	want, ok := h.names[name]
	if !ok {
		h.bad["block: "+name]++
		return 0, "commands.generic.syntax"
	}
	for _, kv := range propRe.FindAllStringSubmatch(m[4], -1) {
		if vals, ok := want[kv[1]]; !ok || !vals[kv[2]] {
			h.bad["state: "+name+" "+kv[0]]++
			return 0, "commands.generic.syntax"
		}
	}
	if p[1] < -64 || p[4] > 319 || time.Now().Before(h.areaAt) || p[0] < h.area[0] || p[3] > h.area[2] || p[2] < h.area[1] || p[5] > h.area[3] {
		return 0, "commands." + m[1] + ".outOfWorld"
	}
	if (p[3]-p[0]+1)*(p[4]-p[1]+1)*(p[5]-p[2]+1) > 32768 {
		h.bad["too many blocks"]++
		return 0, "commands.fill.tooManyBlocks"
	}
	if h.never != [3]int32{} && [3]int32(p[:3]) == h.never && m[1] == "setblock" {
		return 0, "commands.setblock.failed"
	}
	if h.nodoor == [3]int32(p[:3]) && strings.HasSuffix(name, "_door") {
		return 0, "commands.setblock.failed"
	}
	if h.strict {
		half := func(k [3]int32, bit string) bool {
			return strings.HasPrefix(h.blocks[k], name+"[") && strings.Contains(h.blocks[k], `"upper_block_bit"=`+bit)
		}
		if now := time.Now().UnixMilli() / 50; now != h.at {
			for k := range h.alone {
				if b := h.blocks[k]; strings.Contains(b, `"upper_block_bit"=false`) && !strings.Contains(h.blocks[[3]int32{k[0], k[1] + 1, k[2]}], `"upper_block_bit"=true`) {
					delete(h.blocks, k)
					h.popped++
				}
			}
			h.at, h.alone = now, map[[3]int32]bool{}
		}
		if strings.Contains(m[4], `"upper_block_bit"=true`) {
			for x := p[0]; x <= p[3]; x++ {
				for z := p[2]; z <= p[5]; z++ {
					if !half([3]int32{x, p[1] - 1, z}, "false") {
						return 0, "commands." + m[1] + ".failed"
					}
				}
			}
		} else if strings.Contains(m[4], `"upper_block_bit"=false`) {
			for x := p[0]; x <= p[3]; x++ {
				for z := p[2]; z <= p[5]; z++ {
					h.alone[[3]int32{x, p[1], z}] = true
				}
			}
		}
	}
	v, n := name+m[4], uint32(0)
	for x := p[0]; x <= p[3]; x++ {
		for y := p[1]; y <= p[4]; y++ {
			for z := p[2]; z <= p[5]; z++ {
				k := [3]int32{x, y, z}
				if name == "minecraft:air" {
					if _, ok := h.blocks[k]; ok {
						delete(h.blocks, k)
						n++
					}
				} else if h.blocks[k] != v {
					h.blocks[k] = v
					n++
				}
			}
		}
	}
	if n == 0 {
		if m[1] == "setblock" {
			return 0, "commands.setblock.noChange"
		}
		return 0, "commands.fill.failed"
	}
	if m[1] == "fill" && h.guest != nil && h.land {
		for cx := p[0] >> 4; cx <= p[3]>>4; cx++ {
			for cz := p[2] >> 4; cz <= p[5]>>4; cz++ {
				if h.inView([2]int32{cx, cz}) {
					_ = h.guest.WritePacket(&packet.LevelChunk{Position: protocol.ChunkPos{cx, cz}, SubChunkLimit: protocol.Option(max(9, h.tall))})
				}
			}
		}
	}
	if m[1] == "setblock" && h.guest != nil {
		_ = h.guest.WritePacket(&packet.UpdateBlock{Position: protocol.BlockPos(p[:3]), NewBlockRuntimeID: h.number([3]int32(p[:3])), Flags: packet.BlockUpdateNetwork})
	}
	return 1, "commands.fill.success"
}

// number is this console's own number for the block in a place. It isn't in any list, as after a game update.
func (h *fakeXbox) number(at [3]int32) uint32 {
	if h.land {
		return h.real(h.blocks[at])
	}
	f := fnv.New32a()
	_, _ = f.Write([]byte(h.blocks[at]))
	return f.Sum32() % 26000
}

// real is the block's number in the game's own list.
func (h *fakeXbox) real(b string) uint32 {
	if n, ok := h.lands[b]; ok {
		return n
	}
	name, props, _ := strings.Cut(b, "[")
	if name == "" {
		name = "minecraft:air"
	}
	if props != "" {
		props = "[" + props
	}
	n, ok := theBook().number(State{Name: name, Props: props}, false)
	if !ok {
		h.t.Error("not in the game's list:", b)
	}
	if h.lands == nil {
		h.lands = map[string]uint32{}
	}
	h.lands[b] = n
	return n
}

// section packs 16 by 16 by 16 blocks the way the game sends them, or gives nil if it's all air.
func (h *fakeXbox) section(cx, cy, cz int32) []byte {
	pal, at := []uint32{}, map[uint32]int{}
	var ids [4096]int
	some := false
	for i := int32(0); i < 4096; i++ {
		b := h.blocks[[3]int32{cx<<4 + i>>8, cy<<4 + i&15, cz<<4 + i>>4&15}]
		some = some || b != ""
		n := h.real(b)
		if _, ok := at[n]; !ok {
			at[n] = len(pal)
			pal = append(pal, n)
		}
		ids[i] = at[n]
	}
	if !some {
		return nil
	}
	bits := 1
	for _, b := range []int{1, 2, 3, 4, 5, 6, 8, 16} {
		if bits = b; len(pal) <= 1<<b {
			break
		}
	}
	out := []byte{9, 1, byte(int8(cy)), byte(bits<<1 | 1)}
	per := 32 / bits
	for i := 0; i < 4096; i += per {
		w := uint32(0)
		for j := 0; j < per && i+j < 4096; j++ {
			w |= uint32(ids[i+j]) << (j * bits)
		}
		out = binary.LittleEndian.AppendUint32(out, w)
	}
	out = binary.AppendVarint(out, int64(len(pal)))
	for _, n := range pal {
		out = binary.AppendVarint(out, int64(n))
	}
	add := func(at [3]int32, m map[string]any) { // the records of signs and pots follow the blocks
		if at[0]>>4 == cx && at[1]>>4 == cy && at[2]>>4 == cz {
			m["x"], m["y"], m["z"] = at[0], at[1], at[2]
			b, err := nbt.MarshalEncoding(m, nbt.NetworkLittleEndian)
			if err != nil {
				h.t.Error(err)
			}
			out = append(out, b...)
		}
	}
	for at, t := range h.signs {
		add(at, map[string]any{"id": "Sign", "FrontText": map[string]any{"Text": t}, "BackText": map[string]any{"Text": ""}})
	}
	for at, p := range h.pots {
		add(at, map[string]any{"id": "FlowerPot", "PlantBlock": map[string]any{"name": "minecraft:" + p}})
	}
	return out
}

func (h *fakeXbox) inView(c [2]int32) bool {
	r := int32(6)
	if h.near > 0 {
		r = h.near
	}
	dx, dz := c[0]-h.seat[0], c[1]-h.seat[1]
	return dx >= -r && dx <= r && dz >= -r && dz <= r
}

// tell sends word of land that has changed since it was given, as a console does whoever changes it.
func (h *fakeXbox) tell() {
	if h.guest == nil {
		return
	}
	off := map[[2]int32]bool{}
	for k, b := range h.told {
		if c := [2]int32{k[0], k[2]}; !off[c] && h.inView(c) && !bytes.Equal(b, h.section(k[0], k[1], k[2])) {
			off[c] = true
			_ = h.guest.WritePacket(&packet.LevelChunk{Position: protocol.ChunkPos(c), SubChunkLimit: protocol.Option(max(9, h.tall))})
		}
	}
}

// around sends word of the land round a spot.
func (h *fakeXbox) around(c *minecraft.Conn, x, z, r int32) {
	h.mu.Lock()
	if h.near > 0 {
		r = h.near
	}
	h.seat = [2]int32{x >> 4, z >> 4}
	lag, slow := h.lag, h.slow
	h.mu.Unlock()
	_ = c.WritePacket(&packet.NetworkChunkPublisherUpdate{Position: protocol.BlockPos{x, 100, z}, Radius: uint32(r) * 16})
	if slow > 0 { // nearest first, a few each tick
		time.Sleep(lag)
		var l [][2]int32
		for dx := -r; dx <= r; dx++ {
			for dz := -r; dz <= r; dz++ {
				if dx*dx+dz*dz <= r*r {
					l = append(l, [2]int32{dx, dz})
				}
			}
		}
		sort.Slice(l, func(i, j int) bool { return l[i][0]*l[i][0]+l[i][1]*l[i][1] < l[j][0]*l[j][0]+l[j][1]*l[j][1] })
		for i, d := range l {
			if i%slow == 0 {
				time.Sleep(50 * time.Millisecond)
				h.mu.Lock()
				moved := h.seat != [2]int32{x >> 4, z >> 4}
				h.mu.Unlock()
				if moved {
					return
				}
			}
			_ = c.WritePacket(&packet.LevelChunk{Position: protocol.ChunkPos{x>>4 + d[0], z>>4 + d[1]}, SubChunkLimit: protocol.Option(max(9, h.tall))})
		}
		return
	}
	for dx := -r; dx <= r; dx++ {
		for dz := -r; dz <= r; dz++ {
			_ = c.WritePacket(&packet.LevelChunk{Position: protocol.ChunkPos{x>>4 + dx, z>>4 + dz}, SubChunkLimit: protocol.Option(max(9, h.tall))})
		}
	}
}

// spawnAt is where the game says a guest starts. A real one gives a height far above the sky until the guest has landed.
func (h *fakeXbox) spawnAt() [3]float32 {
	if h.land {
		return [3]float32{0, 32769.62, 0}
	}
	return [3]float32{0, -59, 0}
}
