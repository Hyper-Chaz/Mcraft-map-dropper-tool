package main

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/nbt"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// The player's own world, as the console shows it to the builder. Every guest is told which land is in range and asks for
// the blocks, or it would see nothing. The builder does the same, and MapDrop draws the result. Reading changes nothing.

//go:embed assets/states.txt.gz
var statesGz []byte

// stateBook is every block this version of the game knows, in the game's own order. The console names blocks either by
// their place in this list or by a hash of their name and state.
type stateBook struct {
	list   []State
	byHash map[uint32]uint32
	place  map[string]uint32          // name and state, to place in the list
	keys   map[string]map[string]bool // the settings each block has
}

var theBook = sync.OnceValue(func() *stateBook {
	b := &stateBook{byHash: map[uint32]uint32{}, place: map[string]uint32{}, keys: map[string]map[string]bool{}}
	z, err := gzip.NewReader(bytes.NewReader(statesGz))
	if err != nil {
		return b
	}
	var all bytes.Buffer
	_, _ = all.ReadFrom(z)
	name := ""
	for _, l := range strings.Split(all.String(), "\n") {
		n, st, _ := strings.Cut(l, "\t")
		if n != "" {
			name = "minecraft:" + n
		}
		p := map[string]any{}
		h := fnv.New32a()
		str := func(s string) {
			_, _ = h.Write(binary.LittleEndian.AppendUint16(nil, uint16(len(s))))
			_, _ = h.Write([]byte(s))
		}
		_, _ = h.Write([]byte{10, 0, 0, 8})
		str("name")
		str(name)
		_, _ = h.Write([]byte{10})
		str("states")
		if st != "" {
			for _, kv := range strings.Split(st, ";") { // already in order
				k, v, _ := strings.Cut(kv, "=")
				switch v[0] {
				case 'b':
					p[k] = v[1:] == "1"
					_, _ = h.Write([]byte{1})
					str(k)
					_, _ = h.Write([]byte{v[1] - '0'})
				case 'i':
					i, _ := strconv.Atoi(v[1:])
					p[k] = int32(i)
					_, _ = h.Write([]byte{3})
					str(k)
					_, _ = h.Write(binary.LittleEndian.AppendUint32(nil, uint32(i)))
				default:
					p[k] = v[1:]
					_, _ = h.Write([]byte{8})
					str(k)
					str(v[1:])
				}
			}
		}
		_, _ = h.Write([]byte{0, 0})
		id := uint32(len(b.list))
		s := State{Name: name, Props: commandProps(p), Pass: classify(name, p)}
		if s.Pass == passSkip && (strings.HasSuffix(name, "water") || strings.HasSuffix(name, "lava")) {
			s.Pass = passLiquid // flowing water is worth seeing, even though it's never built
		}
		b.list = append(b.list, s)
		b.byHash[h.Sum32()] = id
		b.place[name+s.Props] = id
		if b.keys[name] == nil {
			b.keys[name] = map[string]bool{}
			for k := range p {
				b.keys[name][k] = true
			}
		}
	}
	return b
})

// has says whether the game's list holds a block with exactly these settings.
func (b *stateBook) has(name string, p map[string]any) bool {
	_, ok := b.place[name+commandProps(p)]
	return ok
}

// state looks a block up by the number the console used for it.
func (b *stateBook) state(id uint32, hashed bool) (State, bool) {
	if hashed {
		i, ok := b.byHash[id]
		if !ok {
			return State{}, false
		}
		id = i
	}
	if id >= uint32(len(b.list)) {
		return State{}, false
	}
	return b.list[id], true
}

// number is what the console calls a block.
func (b *stateBook) number(st State, hashed bool) (uint32, bool) {
	name := st.Name
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	i, ok := b.place[name+st.Props]
	if rid, found := stateRID(st); !ok && found { // some of its states may be left out, meaning the usual ones
		v := newVolume()
		s := v.States[v.InternRID(rid)]
		i, ok = b.place[s.Name+s.Props]
	}
	if ok && hashed {
		for h, j := range b.byHash {
			if j == i {
				return h, true
			}
		}
	}
	return i, ok
}

const (
	liveLow  = -4 // the lowest section of a world, at Y -64
	liveHigh = 24 // sections from bottom to top
	liveMax  = 3000
)

type liveCol struct {
	raw   [liveHigh][]byte
	patch map[int32]uint32 // blocks that changed since, by y<<8|z<<4|x counted from Y -64
	ver   uint32
	at    time.Time
	got   bool
	have  uint32 // which sections have been answered since the column was asked for, or was last in doubt
}

// live is the land and the players the builder has been shown.
type live struct {
	id     string
	conn   *minecraft.Conn
	book   *stateBook
	hashed bool
	where  func() mgl32.Vec3 // the builder

	mu     sync.Mutex
	dim    int32
	cols   map[[2]int32]*liveCol
	want   map[[2]int32]int8 // land the console says is in range, and how many sections up it goes
	asked  map[[2]int32]time.Time
	tries  map[[2]int32]int
	shown  map[[2]int32]uint32 // versions of each 128-block square given to the map
	people map[uint64]*person  // in sight
	far    map[string]*person  // out of sight, by name
	ids    map[uuid.UUID]int64 // each player's number. The game gives only this when they leave
	looked time.Time           // when the app last showed the map
	names  map[int64]string
	rides  map[int64]int64 // what each player is riding
	held   int
	off    bool              // the player switched live data off
	focus  map[[2]int32]bool // land that's being read whatever held and off say
	first  [4]int32          // the part of it to read first, in chunks
	run    map[[2]int32]bool // land read for the job in hand, kept as it was before anything changed
	runAt  time.Time         // when a job last stopped to ask something
	view   liveView          // how far the console shows the builder
	sought int               // how many columns jobs have had to read
	odd    map[uint32]int    // numbers that aren't in the list
	proof  string
	game   game
	folk   bodies
}

// liveView is the circle of land the console keeps the builder told about, in chunks.
type liveView struct{ x, z, r int32 }

// sees says whether the console tells the builder about changes to a column.
func (l *live) sees(c [2]int32) bool {
	return l.view.r > 0 && sq(c[0]-l.view.x)+sq(c[1]-l.view.z) <= sq(l.view.r)
}

// doubt marks a column as needing to be read again before it's relied on.
func (l *live) doubt(c [2]int32) {
	if col := l.cols[c]; col != nil && !l.focus[c] {
		col.have = 0
	}
	if l.held == 0 { // someone changed it while a job was waiting for an answer
		delete(l.run, c)
	}
}

func newLive(c *minecraft.Conn, where func() mgl32.Vec3) *live {
	g := c.GameData()
	l := &live{id: newID(), conn: c, book: theBook(), hashed: g.UseBlockNetworkIDHashes, where: where, dim: g.Dimension,
		people: map[uint64]*person{}, far: map[string]*person{}, ids: map[uuid.UUID]int64{}, names: map[int64]string{}, odd: map[uint32]int{}}
	l.clear()
	l.startGame(g.GameRules, g.Difficulty)
	return l
}

func (l *live) clear() {
	l.cols, l.want, l.asked, l.tries, l.shown = map[[2]int32]*liveCol{}, map[[2]int32]int8{}, map[[2]int32]time.Time{}, map[[2]int32]int{}, map[[2]int32]uint32{}
}

// hold keeps the reader quiet while something is being built. Afterwards everything in range is read again. What a job
// has read stays as it was before the job changed anything.
func (l *live) hold(on bool) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if on {
		if l.held++; l.held == 1 && (l.run == nil || time.Since(l.runAt) > 3*time.Minute) {
			l.run = map[[2]int32]bool{}
		}
		return
	}
	if l.held--; l.held == 0 {
		l.run = nil
		for c := range l.cols {
			l.doubt(c)
		}
		l.rested()
	}
}

// again has columns read afresh by the next job, because the player's been asked to change them.
func (l *live) again(cols map[[2]int32]bool) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for c := range cols {
		if delete(l.run, c); l.cols[c] != nil {
			l.cols[c].have = 0
		}
	}
}

// pause is hold(false) for a job that only looked, and stopped to ask something. What it read is still good.
func (l *live) pause() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.held--; l.held == 0 {
		l.runAt = time.Now()
		l.rested()
	}
}

func (l *live) rested() {
	clear(l.asked)
	clear(l.tries)
	if l.off {
		l.cols, l.shown, l.run = map[[2]int32]*liveCol{}, map[[2]int32]uint32{}, nil
	}
}

// enable switches reading on or off. Off means the land isn't asked for or kept.
func (l *live) enable(on bool) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.off = !on; on {
		clear(l.asked)
		clear(l.tries)
		return
	}
	l.cols, l.shown = map[[2]int32]*liveCol{}, map[[2]int32]uint32{}
}

func chunkOf(p mgl32.Vec3) [2]int32 {
	return [2]int32{int32(math.Floor(float64(p[0]))) >> 4, int32(math.Floor(float64(p[2]))) >> 4}
}

// see is shown everything the console sends the builder. It must be quick, as command replies wait behind it.
func (l *live) see(pk packet.Packet) {
	defer func() { // whatever the console sends, reading the land must never cost the connection
		if r := recover(); r != nil {
			joinTrace.see(fmt.Sprintf("couldn't read a %T: %v", pk, r))
		}
	}()
	switch k := pk.(type) {
	case *packet.LevelChunk:
		l.mu.Lock()
		defer l.mu.Unlock()
		if k.Dimension != l.dim {
			return
		}
		c := [2]int32{k.Position[0], k.Position[1]}
		if n, ask := k.SubChunkLimit.Value(); ask || k.SubChunkCount == 0 {
			if !ask || n < 0 || n > liveHigh {
				n = liveHigh
			}
			l.want[c] = int8(n)
			delete(l.asked, c) // sent again means changed
			delete(l.tries, c)
			l.doubt(c)
			return
		}
		if (l.held > 0 || l.off) && !l.focus[c] {
			l.doubt(c)
			return
		}
		b, col := slices.Clone(k.RawPayload), &liveCol{got: true, ver: 1, at: time.Now()}
		if old := l.cols[c]; old != nil {
			col.ver = old.ver + 1
		}
		for i := 0; i < int(k.SubChunkCount) && i < liveHigh; i++ {
			n, ok := storageSize(b)
			if !ok {
				break
			}
			col.raw[i], b = b[:n], b[n:]
		}
		l.cols[c] = col
	case *packet.SubChunk:
		l.mu.Lock()
		defer l.mu.Unlock()
		if k.Dimension != l.dim || l.off && l.focus == nil {
			return
		}
		for _, e := range k.SubChunkEntries {
			c, y := [2]int32{k.Position[0] + int32(e.Offset[0]), k.Position[2] + int32(e.Offset[2])}, k.Position[1]+int32(e.Offset[1])-liveLow
			if y < 0 || y >= liveHigh {
				continue
			}
			if l.held > 0 && !l.focus[c] { // a job relies on what was there before
				l.doubt(c)
				continue
			}
			if e.Result == protocol.SubChunkResultIndexOutOfBounds && l.focus[c] && l.cols[c] != nil {
				l.cols[c].have |= 1 << uint(y)
			}
			if e.Result != protocol.SubChunkResultSuccess && e.Result != protocol.SubChunkResultSuccessAllAir {
				if l.focus[c] { // not loaded yet, so ask again soon
					l.asked[c] = time.Now().Add(-2600 * time.Millisecond)
				}
				continue
			}
			col := l.cols[c]
			if col == nil {
				col = &liveCol{}
				l.cols[c] = col
			}
			raw, _ := e.RawPayload.Value()
			if e.Result == protocol.SubChunkResultSuccessAllAir {
				raw = nil
			}
			col.raw[y], col.got, col.at = slices.Clone(raw), true, time.Now()
			col.have |= 1 << uint(y)
			col.ver++
			for i := range col.patch {
				if i>>12 == y {
					delete(col.patch, i)
				}
			}
			l.tries[c] = 9                         // answered
			if n := int32(l.want[c]); l.whole(c) { // nothing stands above this any more
				clear(col.raw[n:])
				for i := range col.patch {
					if i>>12 >= n {
						delete(col.patch, i)
					}
				}
			}
		}
	case *packet.UpdateBlock:
		l.mu.Lock()
		if k.Layer == 0 {
			l.change(k.Position, k.NewBlockRuntimeID)
		} else { // water in a block, which isn't followed
			l.doubt([2]int32{k.Position[0] >> 4, k.Position[2] >> 4})
		}
		l.mu.Unlock()
	case *packet.BlockActorData:
		l.mu.Lock()
		l.doubt([2]int32{k.Position[0] >> 4, k.Position[2] >> 4})
		l.mu.Unlock()
	case *packet.NetworkChunkPublisherUpdate:
		l.mu.Lock()
		if v := (liveView{k.Position[0] >> 4, k.Position[2] >> 4, int32(k.Radius >> 4)}); v != l.view {
			l.view = v
			for c := range l.cols {
				if !l.sees(c) && !l.focus[c] {
					l.cols[c].have = 0
				}
			}
		}
		l.mu.Unlock()
	case *packet.UpdateSubChunkBlocks:
		l.mu.Lock()
		for _, c := range k.Blocks {
			l.change(c.BlockPos, c.BlockRuntimeID)
		}
		l.mu.Unlock()
	case *packet.AddPlayer:
		l.mu.Lock()
		l.met(k.EntityRuntimeID, k.AbilityData.EntityUniqueID, k.Username, k.Position)
		for _, e := range k.EntityLinks {
			l.rode(e)
		}
		l.mu.Unlock()
	case *packet.MovePlayer:
		l.mu.Lock()
		if p := l.people[k.EntityRuntimeID]; p != nil {
			p.Pos, p.at = k.Position.Sub(mgl32.Vec3{0, 1.62, 0}), time.Now()
		}
		l.mu.Unlock()
	case *packet.MoveActorAbsolute:
		l.mu.Lock()
		if p := l.people[k.EntityRuntimeID]; p != nil {
			p.Pos, p.at = k.Position, time.Now()
		}
		l.mu.Unlock()
	case *packet.MoveActorDelta:
		l.mu.Lock()
		if p := l.people[k.EntityRuntimeID]; p != nil {
			for i, o := range []protocol.Optional[float32]{k.PositionX, k.PositionY, k.PositionZ} {
				if v, ok := o.Value(); ok {
					p.Pos[i], p.at = v, time.Now()
				}
			}
		}
		l.mu.Unlock()
	case *packet.SetActorLink:
		l.mu.Lock()
		l.rode(k.EntityLink)
		l.mu.Unlock()
	case *packet.RemoveActor:
		l.mu.Lock()
		l.lost(k.EntityUniqueID)
		l.mu.Unlock()
	case *packet.PlayerList:
		l.mu.Lock()
		for _, e := range k.Entries {
			if e.ActionType == protocol.PlayerListActionAdd {
				l.names[e.EntityUniqueID], l.ids[e.UUID] = e.Username, e.EntityUniqueID
			} else if u, ok := l.ids[e.UUID]; ok {
				delete(l.ids, e.UUID)
				l.left(u)
			}
		}
		l.mu.Unlock()
	case *packet.ChangeDimension:
		l.mu.Lock()
		l.dim = k.Dimension
		l.clear()
		clear(l.people)
		clear(l.far)
		l.id = newID()
		l.mu.Unlock()
	}
}

func (l *live) change(p protocol.BlockPos, id uint32) {
	c, y := [2]int32{p[0] >> 4, p[2] >> 4}, p[1]-liveLow*16
	if n, known := l.want[c]; known && y>>4 >= int32(n) && y < liveHigh*16 { // it's taller than it was
		l.want[c] = int8(y>>4 + 1)
	}
	if l.held > 0 && !l.focus[c] {
		l.doubt(c)
		return
	}
	col := l.cols[c]
	if col != nil && y >= 0 && y < liveHigh*16 {
		if col.patch == nil {
			col.patch = map[int32]uint32{}
		}
		col.patch[y<<8|(p[2]&15)<<4|p[0]&15] = id
		col.ver++
		col.at = time.Now()
	}
}

// whole says whether every section of a column has been answered since it was asked for.
func (l *live) whole(c [2]int32) bool {
	n, known := l.want[c]
	all := uint32(1)<<uint(n) - 1
	return known && l.cols[c] != nil && l.cols[c].have&all == all
}

// ask requests the blocks of whatever is in range and hasn't been read, nearest first.
func (l *live) ask(ctx context.Context) {
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		me := chunkOf(l.where())
		l.mu.Lock()
		if (l.held > 0 || l.off) && l.focus == nil {
			l.mu.Unlock()
			continue
		}
		type job struct {
			c [2]int32
			d int32
		}
		var todo []job
		flying := 0
		now := time.Now()
		for c := range l.want {
			if l.focus != nil && (!l.focus[c] || l.view.r > 0 && !l.sees(c) && !(c[0] >= l.first[0] && c[1] >= l.first[1] && c[0] <= l.first[2] && c[1] <= l.first[3])) {
				continue
			}
			n, at := l.tries[c], l.asked[c]
			if l.focus == nil && n >= 9 || l.focus != nil && l.whole(c) {
				continue
			}
			if !at.IsZero() && now.Sub(at) < 3*time.Second {
				flying++
				continue
			}
			if n >= 4 && l.focus == nil {
				continue
			}
			todo = append(todo, job{c, sq(c[0]-me[0]) + sq(c[1]-me[1])})
		}
		sort.Slice(todo, func(i, j int) bool { return todo[i].d < todo[j].d })
		var out []packet.Packet
		most := 12
		if l.focus != nil { // someone's waiting for it
			most = 32
		}
		for _, j := range todo[:min(len(todo), max(0, most-flying))] {
			l.asked[j.c] = now
			l.tries[j.c]++
			q := &packet.SubChunkRequest{Dimension: l.dim, Position: protocol.SubChunkPos{j.c[0], 0, j.c[1]}}
			for y := int32(0); y < int32(l.want[j.c]); y++ {
				q.Offsets = append(q.Offsets, protocol.SubChunkOffset{0, int8(y + liveLow), 0})
			}
			out = append(out, q)
		}
		if most := liveMax + 2*len(l.run); len(l.cols) > most { // let go of what's farthest away
			keys := make([]job, 0, len(l.cols))
			for c := range l.cols {
				keys = append(keys, job{c, sq(c[0]-me[0]) + sq(c[1]-me[1])})
			}
			sort.Slice(keys, func(i, j int) bool { return keys[i].d > keys[j].d })
			for _, k := range keys[:len(keys)-most*9/10] {
				delete(l.cols, k.c)
			}
		}
		l.mu.Unlock()
		for _, p := range out {
			if l.conn.WritePacket(p) != nil {
				return
			}
		}
	}
}

// storage reads one layer of blocks: its palette of numbers, and which of them each block is. n is how long it was.
func storage(b []byte) (pal []uint32, at func(i int32) uint32, n int, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	bits := int(b[0] >> 1)
	p := 1
	num := func() uint32 {
		v, k := binary.Uvarint(b[p:])
		if k <= 0 {
			panic("short")
		}
		p += k
		return uint32(int32(uint32(v)>>1) ^ -int32(v&1))
	}
	if bits == 0 {
		return []uint32{num()}, func(int32) uint32 { return 0 }, p, true
	}
	if bits > 16 {
		return nil, nil, 0, false
	}
	per := int32(32 / bits)
	words := (4096 + int(per) - 1) / int(per)
	w := b[p : p+words*4]
	p += words * 4
	c := int32(num())
	if c < 0 || c > 4096 {
		return nil, nil, 0, false
	}
	pal = make([]uint32, c)
	for i := range pal {
		pal[i] = num()
	}
	mask := uint32(1)<<bits - 1
	return pal, func(i int32) uint32 {
		v := binary.LittleEndian.Uint32(w[i/per*4:]) >> (int(i%per) * bits) & mask
		if v >= uint32(len(pal)) {
			return 0
		}
		return v
	}, p, true
}

// layers splits a section into its layers of blocks. What's left over is the records of signs, chests and so on.
func layers(b []byte) (l [][]byte, rest []byte, ok bool) {
	if len(b) < 2 {
		return nil, nil, len(b) == 0
	}
	n, p := 1, 1
	switch b[0] {
	case 1:
	case 8:
		n, p = int(b[1]), 2
	case 9:
		n, p = int(b[1]), 3
	default:
		return nil, nil, false
	}
	for range n {
		if p >= len(b) {
			return l, nil, false
		}
		_, _, k, ok := storage(b[p:])
		if !ok {
			return l, nil, false
		}
		l = append(l, b[p:p+k])
		p += k
	}
	return l, b[p:], true
}

func storageSize(b []byte) (int, bool) {
	_, rest, ok := layers(b)
	return len(b) - len(rest), ok
}

// repaint shows changes on the map in the places the builder can't see from where he's ended up, as the console doesn't
// tell him about those. The land there is read again the next time he's near.
func (l *live) repaint(v *Volume) {
	if l == nil {
		return
	}
	ids, known := make([]uint32, len(v.States)), make([]bool, len(v.States))
	for i, st := range v.States {
		if i > 0 {
			if st.Name == digName {
				st = v.States[0]
			}
			ids[i], known[i] = l.book.number(st, l.hashed)
		}
	}
	at := map[[2]int32]bool{}
	l.mu.Lock()
	defer l.mu.Unlock()
	eachBlock(v, func(x, y, z int32, id uint16, _ bool) {
		c := [2]int32{x >> 4, z >> 4}
		col, h := l.cols[c], y-liveLow*16
		if !known[id] || col == nil || l.sees(c) || h < 0 || h >= liveHigh*16 {
			return
		}
		if n, ok := l.want[c]; ok && h>>4 >= int32(n) {
			l.want[c] = int8(h>>4 + 1)
		}
		if col.patch == nil {
			col.patch = map[int32]uint32{}
		}
		col.patch[h<<8|(z&15)<<4|x&15] = ids[id]
		if !at[c] {
			at[c] = true
			col.ver++
			col.at = time.Now()
		}
	})
}

// fill puts one column's blocks into a volume, whose sections are counted from ox, Y -64 and oz.
func (l *live) fill(v *Volume, c [2]int32, col *liveCol, ox, oz int32, known map[uint32]uint16) {
	id := func(n uint32) uint16 {
		if i, ok := known[n]; ok {
			return i
		}
		s, ok := l.book.state(n, l.hashed)
		if !ok {
			l.odd[n]++
			s = State{Name: "minecraft:unknown", Pass: passSolid}
		}
		i := uint16(0)
		if s.Name != "minecraft:air" {
			i = v.intern(s)
		}
		known[n] = i
		return i
	}
	for y, raw := range col.raw {
		ls, _, _ := layers(raw)
		if len(ls) == 0 {
			continue
		}
		pal, at, _, ok := storage(ls[0])
		if !ok {
			continue
		}
		ids := make([]uint16, max(1, len(pal)))
		some := false
		for i, n := range pal {
			ids[i] = id(n)
			some = some || ids[i] != 0
		}
		if !some {
			continue
		}
		s := v.section(c[0]-ox>>4, int32(y), c[1]-oz>>4)
		for i := int32(0); i < 4096; i++ { // sent X first, then Z, then Y
			s.B[(i&15)<<8|(i>>4&15)<<4|i>>8] = ids[at(i)]
		}
		if len(ls) > 1 {
			if pal, at, _, ok := storage(ls[1]); ok {
				wet := make([]bool, max(1, len(pal)))
				any := false
				for i, n := range pal {
					b, _ := l.book.state(n, l.hashed)
					wet[i] = strings.HasSuffix(b.Name, "water")
					any = any || wet[i]
				}
				if any {
					s.Water = map[uint16]struct{}{}
					for i := int32(0); i < 4096; i++ {
						if wet[at(i)] {
							s.Water[uint16((i&15)<<8|(i>>4&15)<<4|i>>8)] = struct{}{}
						}
					}
				}
			}
		}
	}
	for i, n := range col.patch {
		v.Set(c[0]<<4-ox+i&15, i>>8, c[1]<<4-oz+i>>4&15, id(n))
	}
}

// model is a window on the live land. Its corner has to be on a chunk.
func (l *live) model(ox, oz, w, d int32) *Model {
	ox, oz = ox&^15, oz&^15
	w, d = max(16, min(1024, w)), max(16, min(1024, d))
	m := &Model{Name: "Your world", W: w, D: d, H: 32, Ground: 0}
	l.mu.Lock()
	for c, col := range l.cols {
		if x, z := c[0]<<4-ox, c[1]<<4-oz; x < 0 || z < 0 || x >= w || z >= d {
			continue
		}
		for y := int32(liveHigh - 1); y >= 0 && (y+1)*16 > m.H; y-- {
			if col.raw[y] != nil {
				m.H = (y + 1) * 16
			}
		}
		for i := range col.patch {
			m.H = max(m.H, i>>12<<4+16)
		}
	}
	l.mu.Unlock()
	read := func(x1, z1, x2, z2 int32) *Volume {
		v := newVolume()
		v.Name, v.Format = m.Name, "World"
		known := map[uint32]uint16{}
		l.mu.Lock()
		defer l.mu.Unlock()
		for cx := (x1 + ox) >> 4; cx <= (x2+ox)>>4; cx++ {
			for cz := (z1 + oz) >> 4; cz <= (z2+oz)>>4; cz++ {
				if col := l.cols[[2]int32{cx, cz}]; col != nil {
					l.fill(v, [2]int32{cx, cz}, col, ox, oz, known)
				}
			}
		}
		return v
	}
	m.src = func(x1, z1, x2, z2 int32) (Win, error) { return Win{V: read(x1, z1, x2, z2)}, nil }
	m.ext = func(x1, z1, x2, z2 int32) (out []Extra) {
		l.mu.Lock()
		defer l.mu.Unlock()
		for cx := (x1 + ox) >> 4; cx <= (x2+ox)>>4; cx++ {
			for cz := (z1 + oz) >> 4; cz <= (z2+oz)>>4; cz++ {
				col := l.cols[[2]int32{cx, cz}]
				if col == nil {
					continue
				}
				for _, raw := range col.raw {
					_, rest, ok := layers(raw)
					if !ok || len(rest) == 0 {
						continue
					}
					buf := bytes.NewBuffer(rest)
					dec := nbt.NewDecoderWithEncoding(buf, nbt.NetworkLittleEndian)
					for buf.Len() > 0 {
						var r map[string]any
						if dec.Decode(&r) != nil {
							break
						}
						if e, ok := bedrockExtra(r); ok {
							e.X, e.Y, e.Z = e.X-ox, e.Y+64, e.Z-oz
							out = append(out, e)
						}
					}
				}
			}
		}
		return
	}
	// The ground, for saying how high things are: the usual height of the land in the middle.
	var hs []int32
	if v := read(w/2-8, d/2-8, w/2+7, d/2+7); len(v.Sections) > 0 {
		lk := make([]look, len(v.States))
		for i, s := range v.States {
			lk[i] = lookOf(s)
		}
		for x := w/2 - 8; x < w/2+8; x += 2 {
			for z := d/2 - 8; z < d/2+8; z += 2 {
				for y := m.H - 1; y > 0; y-- {
					if k := lk[v.At(x, y, z)]; k.Shape == shCube && !k.Leaves {
						hs = append(hs, y)
						break
					}
				}
			}
		}
	}
	if len(hs) > 0 {
		slices.Sort(hs)
		m.Ground = hs[len(hs)/2]
	}
	return m
}

// state is what the map screen needs: which squares have been read, and who's where.
func (l *live) state() map[string]any {
	me := l.where()
	l.mu.Lock()
	defer l.mu.Unlock()
	type sum struct {
		ver uint32
		at  time.Time
	}
	r := map[[2]int32]*sum{}
	got, waiting := 0, 0
	b := [4]int32{1 << 30, 1 << 30, -1 << 30, -1 << 30}
	for c, col := range l.cols {
		if !col.got {
			continue
		}
		got++
		b = [4]int32{min(b[0], c[0]<<4), min(b[1], c[1]<<4), max(b[2], c[0]<<4+15), max(b[3], c[1]<<4+15)}
		k := [2]int32{c[0] >> 3, c[1] >> 3}
		if r[k] == nil {
			r[k] = &sum{}
		}
		r[k].ver += col.ver
		if col.at.After(r[k].at) {
			r[k].at = col.at
		}
	}
	for c := range l.want {
		if n := l.tries[c]; n < 4 {
			waiting++
		}
	}
	squares := [][3]int64{}
	for k, s := range r {
		if time.Since(s.at) > 500*time.Millisecond || l.shown[k] == 0 { // don't redraw a square for every piece that arrives
			l.shown[k] = s.ver
		}
		squares = append(squares, [3]int64{int64(k[0]), int64(k[1]), int64(l.shown[k])})
	}
	sort.Slice(squares, func(i, j int) bool {
		return squares[i][0] < squares[j][0] || squares[i][0] == squares[j][0] && squares[i][1] < squares[j][1]
	})
	players := []map[string]any{}
	l.looked = time.Now()
	for _, p := range l.whereabouts() {
		m := map[string]any{"name": p.Name}
		l.folk.mu.Lock()
		if b := l.folk.by[p.Name]; b != nil {
			m["ver"], m["host"] = b.skinVer, b.host
		}
		l.folk.mu.Unlock()
		if !p.at.IsZero() {
			m["x"], m["y"], m["z"] = p.Pos[0], p.Pos[1], p.Pos[2]
			if d := time.Since(p.at); d > staleAfter {
				m["old"] = true
			}
		}
		players = append(players, m)
	}
	out := map[string]any{"id": l.id, "squares": squares, "got": got, "waiting": waiting, "players": players, "dim": l.dim, "proof": l.proof,
		"me": [3]float32{me[0], me[1] - 1.62, me[2]}}
	if got > 0 {
		out["box"] = b
	}
	return out
}

// others names the players who aren't the builder.
func (l *live) others() (out []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	own := l.conn.IdentityData().DisplayName
	seen := map[string]bool{own: true, "": true}
	for _, n := range l.names {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	for _, p := range l.people {
		if !seen[p.Name] {
			seen[p.Name] = true
			out = append(out, p.Name)
		}
	}
	sort.Strings(out)
	return
}

var hurts = []string{"lava", "fire", "magma", "cactus", "sweet_berry", "powder_snow", "wither_rose"}

// footing finds where someone can stand at or above a block: room for feet and head, on something that won't hurt.
// known is false where the land hasn't been read.
func (l *live) footing(x, y, z int32) (feet int32, known bool, err error) {
	m := l.model(x&^15, z&^15, 16, 16)
	w, _ := m.win(x&15, z&15, x&15, z&15)
	if len(w.V.Sections) == 0 {
		return y + 1, false, nil
	}
	at := func(y int32) State { return w.V.States[w.V.At(x&15, y+64, z&15)] }
	clear := func(s State) bool {
		k := lookOf(s)
		return s.Name == "minecraft:air" || k.Shape == shNone || k.Shape == shPlant || k.Shape == shLiquid || strings.Contains(s.Name, "carpet") || strings.Contains(s.Name, "torch")
	}
	bad := func(s State) bool { return hasAnyOf(s.Name, hurts...) }
	for f := y; f < min(y+48, 318); f++ {
		if f == y && !clear(at(y)) {
			continue
		}
		if !clear(at(f)) || !clear(at(f+1)) {
			continue
		}
		if bad(at(f)) || bad(at(f+1)) || bad(at(f-1)) {
			return 0, true, errors.New("That spot isn't safe to stand on. Pick another block.")
		}
		return f, true, nil
	}
	return 0, true, errors.New("There's no room to stand there. Pick another block.")
}

// go moves the builder or a player. how is "tome" (the builder goes to a player), "go" (the builder goes to a block)
// or "bring" (a player goes to a block).
func (a *app) move(how, name string, x, y, z int32) error {
	a.mu.Lock()
	bot, busy := a.bot, a.running || a.busy != ""
	a.mu.Unlock()
	switch {
	case bot == nil || bot.Err() != nil:
		return errors.New("Join your Xbox world first.")
	case busy:
		return errors.New("Brickie is busy building. Pause it first.")
	}
	ctx, stop := context.WithTimeout(context.Background(), 12*time.Second)
	defer stop()
	who := `"` + strings.ReplaceAll(name, `"`, "") + `"`
	if how != "go" && name == "" {
		l := bot.live.others()
		if len(l) == 0 {
			return errors.New("MapDrop can't see another player in this world yet. Wait a few seconds and try again.")
		}
		who = `"` + strings.ReplaceAll(l[0], `"`, "") + `"`
	}
	to, sure := mgl32.Vec3{}, false // where they should end up, if that's known
	cmd := "/tp @s " + who
	if how != "tome" {
		f, _, err := bot.live.footing(x, y, z)
		if err != nil {
			return err
		}
		if cmd = "/tp @s"; how == "bring" {
			cmd = "/tp " + who
		}
		to, sure = mgl32.Vec3{float32(x) + .5, float32(f), float32(z) + .5}, true
		cmd = fmt.Sprintf("%s %.1f %d %.1f", cmd, to[0], f, to[2])
	}
	there := func() bool {
		if !sure || how == "bring" {
			return false
		}
		d := bot.live.where().Sub(mgl32.Vec3{0, 1.62, 0}).Sub(to)
		return math.Hypot(float64(d[0]), float64(d[2])) < 1.5 && math.Abs(float64(d[1])) < 3
	}
	for try := 0; ; try++ {
		r, err := bot.Do(ctx, cmd, 10*time.Second)
		if err != nil {
			if errors.Is(err, errNoReply) {
				return errors.New("The world isn't answering commands. Check that cheats are on, then try again.")
			}
			return err
		}
		v := judge(r)
		joinTrace.see(fmt.Sprintf("teleport: %s, and the game said %q %v", strings.ReplaceAll(cmd, who, "a player"), r.message, r.params))
		if v == vStop {
			return stopReason(r, bot.Name())
		}
		for i := 0; i < 20 && !there(); i++ { // the new position arrives just behind the reply
			if v == vDone && i >= 5 {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if v == vDone || there() {
			return nil
		}
		if strings.HasSuffix(r.message, "noTargetMatch") && how != "bring" && try == 0 { // a dead player can't be moved, so get up first
			id := bot.conn.GameData().EntityRuntimeID
			_ = bot.conn.WritePacket(&packet.PlayerAction{EntityRuntimeID: id, ActionType: protocol.PlayerActionRespawn})
			_ = bot.conn.WritePacket(&packet.Respawn{State: packet.RespawnStateClientReadyToSpawn, EntityRuntimeID: id})
			time.Sleep(1200 * time.Millisecond)
			_, _ = bot.Do(ctx, "/gamemode creative @s", 5*time.Second)
			continue
		}
		if (v == vRetry || v == vSlow || strings.HasSuffix(r.message, "tp.far")) && try < 3 {
			time.Sleep(500 * time.Millisecond)
			continue
		}
		why := map[string]string{"tp.far": "That spot is too far away for the game to load.", "notSameDimension": "You're in different dimensions, such as the Nether and the Overworld.", "noTargetMatch": "The game couldn't find that player.", "safeTeleportFail": "There isn't room to stand there."}
		for k, t := range why {
			if strings.HasSuffix(r.message, k) {
				return errors.New(t)
			}
		}
		return fmt.Errorf("Minecraft wouldn't do that teleport.\nIt said: %s. Tap Copy report and paste it into the chat.", strings.TrimSpace(r.message+" "+strings.Join(r.params, " ")))
	}
}

// prove checks a few blocks that were read against the game itself, once the builder may run commands.
func (l *live) prove(ctx context.Context, bot *Bot) {
	for wait := 3 * time.Second; ; wait = min(time.Minute, wait*3/2) {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		l.mu.Lock()
		quiet, n := l.held > 0 || l.off, len(l.cols)
		l.mu.Unlock()
		if quiet || n < 4 {
			continue
		}
		p := l.where()
		x, z := int32(math.Floor(float64(p[0]))), int32(math.Floor(float64(p[2])))
		m := l.model(x&^15, z&^15, 16, 16)
		w, _ := m.win(0, 0, 15, 15)
		type spot struct {
			x, y, z int32
			s       State
		}
		seen := map[string]bool{}
		var l3 []spot
		for y := m.H - 1; y >= 0 && len(l3) < 3; y-- {
			for i := int32(0); i < 256 && len(l3) < 3; i++ {
				s := w.V.States[w.V.At(i&15, y, i>>4)]
				if s.Name == "minecraft:air" || s.Pass != passSolid || seen[s.Name] || strings.Contains(s.Name, "leaves") {
					continue
				}
				seen[s.Name] = true
				l3 = append(l3, spot{x&^15 + i&15, y - 64, z&^15 + i>>4, s})
			}
		}
		if len(l3) == 0 {
			continue
		}
		right, wrong := 0, 0
		for _, q := range l3 {
			r, err := bot.Do(ctx, fmt.Sprintf("/testforblock %d %d %d %s", q.x, q.y, q.z, strings.TrimPrefix(q.s.Name, "minecraft:")), 6*time.Second)
			if err != nil || judge(r) == vStop {
				break // not an Operator yet
			}
			if judge(r) == vDone {
				right++
			} else if strings.Contains(r.message, "failed") {
				wrong++
			}
			joinTrace.see(fmt.Sprintf("checked %d %d %d: read as %s, the game says %s %v", q.x, q.y, q.z, q.s.Name, r.message, r.params))
		}
		if right+wrong == 0 {
			continue
		}
		l.mu.Lock()
		l.proof = "right"
		if wrong > 0 {
			l.proof = "wrong"
		}
		l.mu.Unlock()
		return
	}
}

// report adds what was read to the report the player can copy.
func (l *live) report() string {
	if l == nil {
		return ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	n, secs := 0, 0
	for _, c := range l.cols {
		if c.got {
			n++
		}
		for _, r := range c.raw {
			if r != nil {
				secs++
			}
		}
	}
	s := fmt.Sprintf("Your world: %d chunks read of %d in range, %d sections, dimension %d, blocks named by %s, %d numbers not in the list, check: %s", n, len(l.want), secs, l.dim, map[bool]string{true: "hash", false: "place in the list"}[l.hashed], len(l.odd), l.proof)
	k := 0
	if l.game.cmds != nil {
		k = len(l.game.cmds.Commands)
	}
	s += fmt.Sprintf("\nCommands: %d known, %d items, %d kinds of mob, %d mobs and items in sight, %d game rules", k, len(l.game.words("Item")), len(l.game.mobs), len(l.game.things), len(l.game.rules))
	me := chunkOf(l.where())
	if c := l.cols[me]; c != nil {
		for y, r := range c.raw {
			if ls, _, ok := layers(r); ok && len(ls) > 0 {
				pal, _, _, _ := storage(ls[0])
				names := []string{}
				for _, p := range pal[:min(8, len(pal))] {
					b, _ := l.book.state(p, l.hashed)
					names = append(names, fmt.Sprintf("%d=%s", p, strings.TrimPrefix(b.Name, "minecraft:")))
				}
				s += fmt.Sprintf("\n  Y %d: %s", (y+liveLow)*16, strings.Join(names, ", "))
			}
		}
	}
	return s
}
