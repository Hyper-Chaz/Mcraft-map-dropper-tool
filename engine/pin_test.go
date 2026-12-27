package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
)

// TestPin prints a fingerprint of every command sent for known maps.
func TestPin(t *testing.T) {
	out := ""
	add := func(name string, v *Volume, o Options, off [3]int32) {
		p, err := makePlan(v, o, func(string) {})
		if err != nil {
			t.Fatal(err)
		}
		h, n := sha256.New(), 0
		for _, s := range p.Steps {
			for _, op := range s.Ops {
				fmt.Fprintln(h, op.Command(p.States, off))
				n++
			}
		}
		out += fmt.Sprintf("%s %d %x\n", name, n, h.Sum(nil)[:12])
	}
	for _, ver := range []string{"1.8.9", "1.12.2", "1.20.6"} {
		v := load(t, zipJava(t, ver), "map.zip")
		add(ver, v, Options{Clear: true}, [3]int32{3, -40, 9})
		v = load(t, zipJava(t, ver), "map.zip")
		add(ver+" no deep rock", v, Options{Clear: true, Depth: 10}, [3]int32{3, -40, 9})
	}
	fmt.Print(out)
	if want, err := os.ReadFile("testdata/pins.txt"); err != nil || string(want) != out {
		t.Errorf("the commands have changed:\n%s", want)
	}
}
