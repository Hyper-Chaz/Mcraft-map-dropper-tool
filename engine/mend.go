package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// A door goes in as two commands, one for each half. If the game's clock ticks between the two, the bottom half can be
// gone again before the top half arrives, and the game then refuses the top half. mend goes back to the steps that were
// refused and puts both halves in together until they stay.

type redo struct {
	cmds []string // the bottom half and then the top half, or a single command
	x, z int32
	y    int32
}

var placeRe = regexp.MustCompile(`^(/setblock) (-?\d+) (-?\d+) (-?\d+) (\S+(?: \[.*\])?)$`)

const upperBit = `"upper_block_bit"=true`

// again works out what to send for one refused command.
func again(cmd string) (redo, bool) {
	m := placeRe.FindStringSubmatch(cmd)
	if m == nil {
		return redo{cmds: []string{cmd}}, false
	}
	n := func(i int) int32 { v, _ := strconv.Atoi(m[i]); return int32(v) }
	r := redo{cmds: []string{cmd}, x: n(2), y: n(3), z: n(4)}
	if strings.Contains(cmd, upperBit) {
		low := strings.Replace(m[5], upperBit, `"upper_block_bit"=false`, 1)
		r.cmds = []string{fmt.Sprintf("/setblock %d %d %d %s", r.x, r.y-1, r.z, low), cmd}
	}
	return r, true
}

// refused lists the steps to look at again. Only the first few refused steps are kept word for word, so when there were
// more than that, every door and tall plant in the plan is looked at.
func refused(n int, samples []string, p *Plan, off [3]int32) (out []redo) {
	seen := map[string]bool{}
	add := func(cmd string) {
		if r, ok := again(cmd); ok && !seen[cmd] {
			seen[cmd] = true
			out = append(out, r)
		}
	}
	for _, s := range samples {
		cmd, _, _ := strings.Cut(s, "  (")
		add(cmd)
	}
	if n <= len(samples) || p == nil {
		return
	}
	for _, st := range p.Steps {
		for _, o := range st.Ops {
			if !strings.Contains(p.States[o.State].Props, upperBit) {
				continue
			}
			for x := o.X1; x <= o.X2; x++ {
				for z := o.Z1; z <= o.Z2; z++ {
					q := o
					q.X1, q.X2, q.Z1, q.Z2 = x, x, z, z
					add(q.Command(p.States, off))
				}
			}
		}
	}
	return
}

// mend returns how many of the refused steps are now right, and the commands that still can't be done.
func mend(ctx context.Context, bot *Bot, l []redo) (fixed int, bad []string, err error) {
	if len(l) == 0 {
		return
	}
	_, _ = bot.Do(ctx, "/gamerule dotiledrops false", 5*time.Second)
	defer func() {
		c, stop := context.WithTimeout(context.Background(), 4*time.Second)
		defer stop()
		_, _ = bot.Do(c, "/tickingarea remove mapdrop", 2*time.Second)
		_, _ = bot.Do(c, "/gamerule dotiledrops "+bot.tileDrops(), 2*time.Second)
	}()
	region := func(r redo) [2]int32 { return [2]int32{r.x >> 6, r.z >> 6} }
	groups, order := map[[2]int32][]redo{}, [][2]int32{}
	for _, r := range l {
		k := region(r)
		if groups[k] == nil {
			order = append(order, k)
		}
		groups[k] = append(groups[k], r)
	}
	for _, k := range order {
		x, z := k[0]<<6, k[1]<<6
		_, _ = bot.Do(ctx, "/tickingarea remove mapdrop", 5*time.Second)
		_, _ = bot.Do(ctx, fmt.Sprintf("/tickingarea add %d 0 %d %d 0 %d mapdrop true", x, z, x+63, z+63), 5*time.Second)
		_, _ = bot.Do(ctx, fmt.Sprintf("/tp @s %d %d %d", x+32, min(316, groups[k][0].y+24), z+32), 5*time.Second)
		for _, r := range groups[k] {
			ok, why, err := bot.settle(ctx, r)
			if err != nil {
				return fixed, bad, err
			}
			if ok {
				fixed++
			} else {
				bad = append(bad, fmt.Sprintf("%s  (%s)", r.cmds[len(r.cmds)-1], strings.TrimPrefix(why, "commands.")))
			}
		}
	}
	return
}

// settle sends the halves of one door straight after each other until the game says that both are already there.
func (b *Bot) settle(ctx context.Context, r redo) (ok bool, why string, err error) {
	began := time.Now()
	for try := 0; try < 10; {
		var got []chan result
		cmds := r.cmds
		if len(cmds) == 2 && try > 1 && try%2 == 0 { // empty the doorway first
			for _, y := range []int32{r.y, r.y - 1} {
				if _, err := b.Do(ctx, fmt.Sprintf("/setblock %d %d %d air", r.x, y, r.z), 5*time.Second); err != nil && !errors.Is(err, errNoReply) {
					return false, "", err
				}
			}
		}
		for _, c := range cmds {
			_, ch, err := b.send(c)
			if err != nil {
				return false, "", err
			}
			got = append(got, ch)
		}
		still, wait := true, false
		for _, ch := range got {
			select {
			case a := <-ch:
				switch v := judge(a); {
				case v == vStop:
					return false, "", stopReason(a, b.Name())
				case v == vRetry || v == vSlow:
					wait, still = true, false
				case v == vFailed:
					why, still = a.message, false
				case a.ok: // it went in just now, so look again in a moment to see whether it stayed
					still = false
				}
			case <-time.After(10 * time.Second):
				return false, "no answer", nil
			case <-ctx.Done():
				return false, "", ctx.Err()
			case <-b.ctx.Done():
				return false, "", b.Err()
			}
		}
		if still {
			return true, "", nil
		}
		if wait && time.Since(began) < 20*time.Second { // the area is still loading, or the game is busy
			time.Sleep(300 * time.Millisecond)
			continue
		}
		try++
		time.Sleep(130 * time.Millisecond)
	}
	there := true // whatever it answered, is it there?
	for _, c := range r.cmds {
		m := placeRe.FindStringSubmatch(c)
		if m == nil {
			there = false
			break
		}
		a, err := b.Do(ctx, fmt.Sprintf("/testforblock %s %s %s %s", m[2], m[3], m[4], m[5]), 5*time.Second)
		if there = there && err == nil && judge(a) == vDone; !there {
			break
		}
	}
	if there {
		return true, "", nil
	}
	if why == "" {
		why = "it doesn't stay in place"
	}
	return false, why, nil
}

// hang puts in the doors that no command could, the way a player does: with the door in hand, by tapping the floor.
func hang(ctx context.Context, bot *Bot, bad []string) (left []string, err error) {
	var p *hands
	fails := 0
	for _, s := range bad {
		cmd, _, _ := strings.Cut(s, "  (")
		m, r := placeRe.FindStringSubmatch(cmd), redo{}
		if r, _ = again(cmd); m == nil || len(r.cmds) != 2 || fails >= 4 || ctx.Err() != nil {
			left = append(left, s)
			continue
		}
		name, props, _ := strings.Cut(m[5], " ")
		if !strings.HasSuffix(name, "_door") {
			left = append(left, s)
			continue
		}
		if p == nil {
			p = useHands(bot)
			defer p.Close()
			for _, c := range []string{"/gamemode creative @s", "/clear @s"} {
				if _, err := bot.Do(ctx, c, 5*time.Second); err != nil && !errors.Is(err, errNoReply) {
					return bad, err
				}
			}
			defer func() {
				c, stop := context.WithTimeout(context.Background(), 3*time.Second)
				defer stop()
				_, _ = bot.Do(c, "/clear @s", 2*time.Second)
				_, _ = bot.Do(c, "/tickingarea remove mapdrop", 2*time.Second)
			}()
		}
		_, _ = bot.Do(ctx, "/tickingarea remove mapdrop", 5*time.Second)
		_, _ = bot.Do(ctx, fmt.Sprintf("/tickingarea add %d 0 %d %d 0 %d mapdrop true", r.x-16, r.z-16, r.x+16, r.z+16), 5*time.Second)
		for i := 0; i < 20 && ctx.Err() == nil; i++ { // until it's loaded
			if a, err := bot.Do(ctx, fmt.Sprintf("/testforblock %d %d %d air", r.x, r.y+40, r.z), 5*time.Second); err != nil || judge(a) != vRetry {
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
		if p.door(ctx, bot, r.x, r.y-1, r.z, name, props) {
			fails = -1 << 20
		} else {
			fails++
			left = append(left, s)
		}
		if p.ctx.Err() != nil {
			return bad, errDropped
		}
	}
	return left, ctx.Err()
}

// secondLook mends what a finished run was refused, and returns the new count and list of refused steps.
func secondLook(ctx context.Context, bot *Bot, n int, samples []string, p *Plan, off [3]int32) (int, []string, error) {
	l := refused(n, samples, p, off)
	_, bad, err := mend(ctx, bot, l)
	if err == nil {
		bad, err = hang(ctx, bot, bad)
	}
	if err != nil {
		return n, samples, err
	}
	if n <= len(samples) {
		for _, s := range samples { // steps that can't be repeated on their own, such as a refused /fill
			if cmd, _, _ := strings.Cut(s, "  ("); !placeRe.MatchString(cmd) {
				bad = append(bad, s)
			}
		}
		return len(bad), bad, nil
	}
	other := 0
	for _, s := range samples {
		if !strings.Contains(s, upperBit) {
			other++
		}
	}
	// Every door is known now, so what's left is the share of the refused steps that weren't doors, and doors still bad.
	n = (n*other+len(samples)-1)/len(samples) + len(bad)
	return n, bad[:min(12, len(bad))], nil
}
