package main

import (
	"context"
	"testing"
	"time"

	"github.com/df-mc/go-nethernet/discovery"
)

// TestStrictConsole joins a host that, like a real console, never sees a packet too big for the network.
func TestStrictConsole(t *testing.T) {
	h := startHost(t)
	f, err := newFinder(h.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer f.l.Close()
	for len(f.Hosts()) == 0 {
		time.Sleep(100 * time.Millisecond)
	}
	discovery.Trace = joinTrace.add // the simulated host drops packets over 1472 bytes, as every test's does
	for _, w := range []way{{}, {bundled: true}, {identity: true}} {
		joinTrace.reset(w.String())
		b, err := joinOnce(context.Background(), f, f.Hosts()[0], nil, w)
		if b != nil {
			b.Close()
		}
		t.Logf("%s: joined=%v\n%.700s", w, err == nil, joinTrace)
		if (err == nil) == w.identity {
			t.Errorf("%s: unexpected result %v", w, err)
		}
	}
}

func TestTrace(t *testing.T) {
	h := startHost(t)
	f, err := newFinder(h.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer f.l.Close()
	for len(f.Hosts()) == 0 {
		time.Sleep(100 * time.Millisecond)
	}
	joinTrace.reset("test")
	b, err := join(context.Background(), f, f.Hosts()[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	b.Close()
	t.Logf("%s\n%s", joinTrace.stage(), joinTrace)
}
