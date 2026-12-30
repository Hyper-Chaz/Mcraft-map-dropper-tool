package main

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

// TestServe keeps the simulated Xbox open, for trying the app by hand.
func TestServe(t *testing.T) {
	if os.Getenv("SERVE") == "" {
		t.Skip()
	}
	h := startHost(t)
	h.perTick = 40
	if f := os.Getenv("FARM"); f != "" {
		h.farmland(t, f)
		h.player = [3]float32{150.5, -53, 150.5}
	}
	if os.Getenv("LAND") != "" { // a flat world whose land can be seen
		h.flatten(200)
		h.land, h.player = true, [3]float32{40.5, -60, 30.5}
	}
	if os.Getenv("TOUCHY") != "" { // drops the builder for asking about several things at once
		h.touchy = func(c string, _ int) bool { return strings.Contains(c, "hasitem=[") }
	}
	if os.Getenv("WALK") != "" { // a player who strides about, far enough to go out of sight
		h.asks, h.sight = "feet", 60
		go func() {
			was := h.guest
			for i := 0; ; i++ {
				time.Sleep(50 * time.Millisecond)
				h.mu.Lock()
				if h.guest != was {
					was, h.away = h.guest, false
				}
				a := float64(i) / 20 * 5 / 90
				h.player = [3]float32{90*float32(math.Sin(a)) + 20, -60, 90*float32(1-math.Cos(a)) + 10}
				if h.guest != nil && !h.away {
					if d := math.Hypot(float64(h.player[0]), float64(h.player[2])); d > 60 {
						h.away = true
						_ = h.guest.WritePacket(&packet.RemoveActor{EntityUniqueID: 7})
					} else {
						_ = h.guest.WritePacket(&packet.MovePlayer{EntityRuntimeID: 7, Position: [3]float32{h.player[0], h.player[1] + 1.62, h.player[2]}})
					}
				}
				h.mu.Unlock()
			}
		}()
	}
	if os.Getenv("HILLS") != "" { // an ordinary world
		h.hills(t, 125)
		h.player = [3]float32{20.5, 80, 20.5}
	}
	if os.Getenv("HUT") != "" { // something the player made
		for x := int32(0); x < 6; x++ {
			for y := int32(-60); y < -56; y++ {
				h.blocks[[3]int32{x, y, 0}] = "minecraft:oak_planks"
			}
		}
		h.blocks[[3]int32{2, -60, 1}] = `minecraft:chest["minecraft:cardinal_direction"="north"]`
	}
	if os.Getenv("SNOW") != "" {
		h.snowKingdom(110)
	}
	if os.Getenv("HOST_ADDR") != "" {
		fmt.Println("open")
		for {
			time.Sleep(5 * time.Second)
			h.mu.Lock()
			fmt.Println("blocks", len(h.blocks), "commands", h.count, "refused by rules", h.bad)
			h.mu.Unlock()
		}
	}
	for _, v := range []string{"1.20.6", "1.12.2"} {
		b, _ := os.ReadFile(zipJava(t, v))
		_ = os.WriteFile("/tmp/map-"+v+".zip", b, 0o644)
	}
	_ = os.WriteFile("/tmp/host.addr", []byte(h.addr.String()), 0o644)
	fmt.Println("open at", h.addr)
	time.Sleep(20 * time.Minute)
}
