package main

import (
	"archive/zip"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestFarm opens the Red Barn Farm world, checks every block against the design, then builds it in the simulated
// host while checking that each block that needs a neighbour already has it.
func TestFarm(t *testing.T) {
	file := os.Getenv("FARM")
	if file == "" {
		t.Skip("set FARM and FARM_DESIGN")
	}
	v, err := LoadMap(file, "Red Barn Farm.mcworld", t.TempDir(), Area{Auto: true}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(os.Getenv("FARM_DESIGN"))
	var design [][5]any
	if err := json.Unmarshal(b, &design); err != nil {
		t.Fatal(err)
	}
	bad := 0
	for _, d := range design {
		x, y, z := int32(d[0].(float64)), int32(d[1].(float64))-61, int32(d[2].(float64))
		s := v.States[v.At(x, y, z)]
		name, props, _ := strings.Cut(d[3].(string), " ")
		ok := s.Name == "minecraft:"+name
		for _, kv := range propRe.FindAllString(props, -1) {
			ok = ok && strings.Contains(s.Props, kv)
		}
		if !ok {
			if bad++; bad < 5 {
				t.Logf("%v: want %v got %s%s", d[:3], d[3], s.Name, s.Props)
			}
		}
	}
	t.Logf("%q spawn %v, %d design blocks, %d wrong, unknown %v skipped %v", v.Name, v.Spawn, len(design), bad, v.Unknown, v.Skipped)
	if bad > 0 {
		t.Error("the world file doesn't match the design")
	}
	p, err := makePlan(v, Options{Clear: true}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	h := &fakeXbox{t: t, blocks: map[[3]int32]string{}, op: true, cheats: true, names: vanilla(t), bad: map[string]int{}}
	h.area = [4]int32{-1 << 30, -1 << 30, 1 << 30, 1 << 30}
	at := func(x, y, z int32) string {
		n, _, _ := strings.Cut(strings.TrimPrefix(h.blocks[[3]int32{x, y, z}], "minecraft:"), "[")
		return n
	}
	floating := map[string]int{}
	lowest := false
	for _, s := range p.Steps {
		for _, o := range s.Ops {
			if o.State == 0 && o.Y1 <= -61 {
				lowest = true
			}
			h.command(o.Command(p.States, [3]int32{}))
			n := strings.TrimPrefix(p.States[o.State].Name, "minecraft:")
			pr := p.States[o.State].Props
			for x := o.X1; x <= o.X2; x++ {
				for z := o.Z1; z <= o.Z2; z++ {
					y := int32(o.Y1)
					under, over := at(x, y-1, z), at(x, int32(o.Y2)+1, z)
					ok := true
					switch n {
					case "wheat", "carrots", "potatoes", "beetroot", "pumpkin_stem", "melon_stem":
						ok = under == "farmland"
					case "sweet_berry_bush":
						ok = under == "grass_block"
					case "waterlily":
						ok = under == "water"
					case "reeds":
						ok = under == "reeds" || under == "grass_block" && (at(x+1, y-1, z) == "water" || at(x-1, y-1, z) == "water" || at(x, y-1, z+1) == "water" || at(x, y-1, z-1) == "water")
					case "lantern":
						ok = strings.Contains(pr, `"hanging"=true`) && over != "" || strings.Contains(pr, `"hanging"=false`) && under != ""
					case "ladder":
						d := [2]int32{1, 0} // the wall behind it
						for f, w := range map[string][2]int32{`=2`: {0, 1}, `=3`: {0, -1}, `=5`: {-1, 0}} {
							if strings.Contains(pr, f) {
								d = w
							}
						}
						for yy := y; yy <= int32(o.Y2); yy++ {
							ok = ok && at(x+d[0], yy, z+d[1]) != ""
						}
					}
					if !ok {
						floating[n+" on "+under]++
					}
				}
			}
		}
	}
	t.Logf("%d commands", p.Total)
	if len(floating) > 0 {
		t.Errorf("placed before their support: %v", floating)
	}
	if lowest {
		t.Error("the ground was cleared")
	}
	compare(t, v, h, [3]int32{})
	z, _ := zip.OpenReader(file)
	for _, f := range z.File {
		t.Log(f.Name, f.UncompressedSize64)
	}
}
