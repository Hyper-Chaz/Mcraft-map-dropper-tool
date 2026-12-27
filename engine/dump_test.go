package main

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

// TestDump writes models for the picture checks: DUMP=dir WHAT='[{"kind":"preset","id":"castle"}]'
func TestDump(t *testing.T) {
	dir := os.Getenv("DUMP")
	if dir == "" {
		t.Skip()
	}
	var l []Source
	if err := json.Unmarshal([]byte(os.Getenv("WHAT")), &l); err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for i, s := range l {
		m, err := makeSource(s)
		if s.Kind == "file" {
			b, _ := os.ReadFile(s.ID)
			d, e := parseDesign(string(b))
			if e != nil {
				t.Fatal(e)
			}
			m, err = d.Build().finish()
		}
		if err != nil {
			t.Fatal(s.ID, err)
		}
		q := m.turned(s.turnForTest()).mesh(true)
		_ = os.WriteFile(fmt.Sprintf("%s/%d.bin", dir, i), q, 0o644)
		m = m.turned(s.turnForTest())
		out = append(out, map[string]any{"i": i, "name": s.ID + " " + s.Style + fmt.Sprint(" ", s.Size), "size": []int32{m.W, m.H, m.D}, "n": faces(q), "g": m.Ground})
	}
	b, _ := json.Marshal(out)
	_ = os.WriteFile(dir+"/list.json", b, 0o644)
}

func (s Source) turnForTest() int { return int(s.Hills) }
