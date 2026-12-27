//go:build dragon

package main

import (
	"context"
	"encoding/binary"
	"log/slog"
	"testing"
	"time"

	"github.com/df-mc/dragonfly/server/block"
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/world"
	"github.com/df-mc/go-nethernet"
	"github.com/go-gl/mathgl/mgl64"
	"github.com/google/uuid"
	"github.com/sandertv/gophertunnel/minecraft"
	"github.com/sandertv/gophertunnel/minecraft/protocol"
	"github.com/sandertv/gophertunnel/minecraft/protocol/login"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// TestReadWorld asks whether a guest who has only joined can read every block round them, and where another player stands.
func TestReadWorld(t *testing.T) {
	d := startDragon(t)
	// uneven ground, with a few odd blocks
	d.tx(func(tx *world.Tx) {
		for x := -40; x < 40; x++ {
			for z := -40; z < 40; z++ {
				h := (x*x+z*z)/160 + (x*7+z*13)&3
				for y := 0; y < h; y++ {
					tx.SetBlock(cube.Pos{x, y, z}, block.Stone{}, nil)
				}
				if h > 4 {
					tx.SetBlock(cube.Pos{x, h, z}, block.Grass{}, nil)
				}
			}
		}
	})
	f, err := newFinder(d.addr)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100 && len(f.Hosts()) == 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	h := f.Hosts()[0]
	dial := func(name string) *minecraft.Conn {
		lg := slog.New(slog.DiscardHandler)
		c, err := minecraft.Dialer{ErrorLog: lg, ClientData: login.ClientData{Nonce: h.nonce, DeviceModel: "MapDrop"}, IdentityData: login.IdentityData{DisplayName: name, Identity: uuid.NewString()}}.
			DialContextNetwork(context.Background(), lan{minecraft.NetherNet{Signaling: f.l, Dialer: nethernet.Dialer{API: rtcAPI(), Log: lg, AllowIdentitylessServer: true}}, h.ID, false}, "0.0.0.0:19132")
		if err != nil {
			t.Fatal(err)
		}
		if err := c.DoSpawnContext(context.Background()); err != nil {
			t.Fatal(err)
		}
		return c
	}
	host := dial("Visitor")
	go func() {
		for {
			if _, err := host.ReadPacket(); err != nil {
				return
			}
		}
	}()
	time.Sleep(700 * time.Millisecond)
	d.tx(func(tx *world.Tx) { d.player(tx).Teleport(mgl64.Vec3{12.5, 30, -7.5}) })
	c := dial("MapDropScout")
	t0 := time.Now()
	_ = c.SetReadDeadline(time.Now().Add(6 * time.Second))
	_ = c.WritePacket(&packet.RequestChunkRadius{ChunkRadius: 6, MaxChunkRadius: 6})
	reg := world.DefaultBlockRegistry
	got := map[[3]int32]*[4096]uint32{}
	chunks, failed, bytesIn, where, last := 0, 0, 0, map[string][3]float32{}, time.Time{}
	for {
		pk, err := c.ReadPacket()
		if err != nil {
			break
		}
		switch p := pk.(type) {
		case *packet.LevelChunk:
			if _, ask := p.SubChunkLimit.Value(); !ask {
				t.Log("a chunk came whole, with", p.SubChunkCount, "sections")
				continue
			}
			q := &packet.SubChunkRequest{Position: protocol.SubChunkPos{p.Position[0], 0, p.Position[1]}}
			for y := int8(-4); y < 20; y++ {
				q.Offsets = append(q.Offsets, protocol.SubChunkOffset{0, y, 0})
			}
			chunks++
			_ = c.WritePacket(q)
		case *packet.SubChunk:
			for _, e := range p.SubChunkEntries {
				raw, ok := e.RawPayload.Value()
				if e.Result != protocol.SubChunkResultSuccess && e.Result != protocol.SubChunkResultSuccessAllAir {
					failed++
					continue
				}
				k := [3]int32{p.Position[0] + int32(e.Offset[0]), p.Position[1] + int32(e.Offset[1]), p.Position[2] + int32(e.Offset[2])}
				if !ok {
					raw = nil
				}
				ids, err := section(raw)
				if err != nil {
					t.Log("decode:", err)
				}
				got[k] = ids
				bytesIn += len(raw)
				last = time.Now()
			}
		case *packet.AddPlayer:
			where[p.Username] = p.Position
		}
	}
	wrong, n, solid := 0, 0, 0
	d.tx(func(tx *world.Tx) {
		for k, ids := range got {
			for i := range 4096 {
				w := tx.Block(cube.Pos{int(k[0])<<4 + i>>8, int(k[1])<<4 + i&15, int(k[2])<<4 + i>>4&15})
				e, ep := w.EncodeBlock()
				a, ap := "minecraft:air", map[string]any(nil)
				if ids != nil {
					b, _ := reg.BlockByRuntimeID(ids[i])
					a, ap = b.EncodeBlock()
				}
				if n++; a != "minecraft:air" {
					solid++
				}
				if a != e || commandProps(ap) != commandProps(ep) {
					if wrong++; wrong < 6 {
						t.Log(k, i, a, ap, "against", e, ep)
					}
				}
			}
		}
	})
	t.Logf("%d chunks, %d sections (%d not given), %d KB, all in after %.1f s; %d blocks compared, %d of them not air, %d wrong; players seen: %v", chunks, len(got), failed, bytesIn/1024, last.Sub(t0).Seconds(), n, solid, wrong, where)
}

// section reads one 16-block cube as it's sent over a network. Blocks run X, then Z, then Y.
func section(b []byte) (*[4096]uint32, error) {
	if len(b) == 0 {
		return nil, nil
	}
	p := 1
	layers := 1
	if b[0] >= 8 {
		layers, p = int(b[1]), 2
	}
	if b[0] == 9 {
		p = 3
	}
	if layers == 0 {
		return nil, nil
	}
	bits := int(b[p] >> 1)
	p++
	out := new([4096]uint32)
	varint := func() int32 {
		v, n := binary.Uvarint(b[p:])
		p += n
		return int32(v>>1) ^ -int32(v&1)
	}
	if bits == 0 {
		id := uint32(varint())
		for i := range out {
			out[i] = id
		}
		return out, nil
	}
	per := 32 / bits
	words := (4096 + per - 1) / per
	at := p
	p += words * 4
	pal := make([]uint32, varint())
	for i := range pal {
		pal[i] = uint32(varint())
	}
	for i := range out {
		w := binary.LittleEndian.Uint32(b[at+i/per*4:])
		out[i] = pal[w>>(i%per*bits)&(1<<bits-1)]
	}
	return out, nil
}
