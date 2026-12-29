package main

import (
	"regexp"
	"strings"
)

// A newer version of a map can take the place of one that's already built, on the same spot. Most of it is the same, so
// only the blocks that differ are touched, and the whole of it needn't go up again.

// swapped says whether all that's waiting is builds that stay where they are and become another version of themselves.
func (s *studio) swapped(w *World) bool {
	if len(w.Gone) > 0 {
		return false
	}
	any := false
	for _, it := range w.Items {
		n, b := s.snap(w, it), it.Built
		if b == nil || it.Partial || len(it.Stale) > 0 {
			return false
		}
		if b.same(n) {
			continue
		}
		if b.Src.Kind != "lib" || n.Src.Kind != "lib" || b.Src.ID == n.Src.ID || b.X != n.X || b.Y != n.Y || b.Z != n.Z || b.Rot != n.Rot || b.Fit != n.Fit || b.Box.X2 != n.Box.X2 || b.Box.Z2 != n.Box.Z2 {
			return false
		}
		any = true
	}
	return any
}

var busyProps = regexp.MustCompile(`"(redstone_signal|powered_bit|triggered_bit|button_pressed_bit|rail_data_bit|output_lit_bit|toggle_bit|update_bit|occupied_bit|locked)"=[^,\]]*,?`)

// calm is a block without the marks of being at work, so that a lamp that's come on isn't taken for one somebody changed.
func calm(st State) State {
	n := strings.TrimPrefix(st.Name, "minecraft:")
	switch n {
	case "lit_redstone_lamp", "lit_redstone_ore", "lit_deepslate_redstone_ore", "lit_furnace", "lit_blast_furnace", "lit_smoker":
		n = strings.TrimPrefix(n, "lit_")
	case "unlit_redstone_torch":
		n = "redstone_torch"
	case "powered_repeater", "powered_comparator":
		n = "un" + n
	case "daylight_detector_inverted":
		n = "daylight_detector"
	}
	return State{Name: "minecraft:" + n, Props: strings.ReplaceAll(busyProps.ReplaceAllString(st.Props, ""), ",]", "]"), Pass: st.Pass}
}

func calmed(l []State) []State {
	out := make([]State, len(l))
	for i, st := range l {
		out[i] = calm(st)
	}
	return out
}
