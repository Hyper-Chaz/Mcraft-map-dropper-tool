package main

import (
	"fmt"
	"testing"
	"time"
)

// TestPickLive taps the ground in the 3D view of the player's own world. What's found has to be where it really is, as
// Brickie and the player are sent there.
func TestPickLive(t *testing.T) {
	h := startHost(t)
	h.flatten(80)
	h.land = true
	s := testStudio(t, h)
	var l *live
	for i := 0; i < 200; i++ {
		if l = s.a.land(); l != nil && l.knows(Box{-48, -48, 47, 47, 0}) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if l == nil || !l.knows(Box{-48, -48, 47, 47, 0}) {
		t.Fatal("the land never came")
	}
	for _, c := range [][2]int32{{-40, -40}, {-1, 0}, {0, 0}, {17, 30}, {44, -7}, {40, 41}} {
		var f struct {
			Hit   bool
			World [3]int32
		}
		x, z := c[0]+48, c[1]+48
		s.getJSON(t, fmt.Sprintf("/w/pick?live=1&ox=-48&oz=-48&w=96&d=96&cut=10000&rx=%d.5&ry=70&rz=%d.5&dx=0&dy=-1&dz=0", x, z), &f)
		if !f.Hit || f.World != [3]int32{c[0], -61, c[1]} {
			t.Errorf("a tap at %v found %+v", c, f)
		}
	}
}
