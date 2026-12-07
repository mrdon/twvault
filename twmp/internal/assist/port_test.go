package assist_test

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// shipyardDay is a real 1.03d session's event stream: a rival's day
// that docks at Amber (948), passes Thornastor (715) and the StarDock
// (593).
const shipyardDay = "../rivals/world/testdata/day_shipyard.jsonl"

// streamUntil is the capture's lines up to and including the first
// turn_end after the first line holding mark: a call that hung up there.
func streamUntil(t *testing.T, mark string) []byte {
	t.Helper()
	f, err := os.Open(shipyardDay)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out bytes.Buffer
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	found := false
	for sc.Scan() {
		line := sc.Text()
		out.WriteString(line + "\n")
		found = found || strings.Contains(line, mark)
		if found && strings.Contains(line, `"type":"turn_end"`) {
			return out.Bytes()
		}
	}
	t.Fatalf("no %s in the capture", mark)
	return nil
}

// replay runs the helper over a stream to its end and returns the last
// View it showed.
func replay(t *testing.T, store assist.Store, stream []byte) assist.View {
	t.Helper()
	v := &views{ch: make(chan struct{}, 1)}
	link := assist.Link{Events: bytes.NewReader(stream), Send: func([]byte) {}}
	if err := assist.Run(context.Background(), link, store, v.show, make(chan assist.Input)); err != nil {
		t.Fatal(err)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.last
}

func TestCapturedPortDocked(t *testing.T) {
	store := &memStore{}
	v := replay(t, store, streamUntil(t, `"type":"port","seq":177,`))
	p := v.Port
	if p == nil || p.Sector != 948 || p.Name != "Amber" || p.Class != 5 || p.Kind != "" {
		t.Fatalf("port %+v", p)
	}
	if p.Trades != "Buys organics · Sells fuel ore, equipment" || p.Seen != "Seen just now" {
		t.Fatalf("port %+v", p)
	}
	want := []assist.PortProduct{{Product: "Fuel Ore", Status: "Selling", Amount: 2140, Percent: 100},
		{Product: "Organics", Status: "Buying", Amount: 1337, Percent: 68},
		{Product: "Equipment", Status: "Selling", Amount: 1726, Percent: 74}}
	if len(p.Products) != len(want) {
		t.Fatalf("products %+v", p.Products)
	}
	for i := range want {
		if p.Products[i] != want[i] {
			t.Errorf("product %d: %+v, want %+v", i, p.Products[i], want[i])
		}
	}

	// The next call starts at Amber again: the report is the notebook's,
	// before any docking this call.
	v = replay(t, store, streamUntil(t, `"type":"sector","seq":5,`))
	p = v.Port
	if p == nil || p.Name != "Amber" || len(p.Products) != 3 || p.Products[1].Amount != 1337 || p.Seen != "Seen just now" {
		t.Fatalf("next call: %+v", p)
	}
	if !strings.Contains(store.saved(), `"port_seen":{"948":`) {
		t.Fatalf("notebook %s", store.saved())
	}
}

func TestCapturedPortNotDocked(t *testing.T) {
	v := replay(t, &memStore{}, streamUntil(t, `"type":"sector","seq":11,`))
	p := v.Port
	if p == nil || p.Sector != 715 || p.Name != "Thornastor" || p.Trades != "Buys fuel ore, equipment · Sells organics" ||
		p.Products != nil || p.Seen != "Not docked yet" {
		t.Fatalf("port %+v", p)
	}
}

func TestCapturedStarDock(t *testing.T) {
	v := replay(t, &memStore{}, streamUntil(t, `"type":"sector","seq":126,`))
	p := v.Port
	if p == nil || p.Sector != 593 || p.Name != "Stargate Alpha I" || p.Kind != "StarDock" || p.Trades != "" || p.Seen != "" {
		t.Fatalf("port %+v", p)
	}
}

func TestCapturedNoPort(t *testing.T) {
	// 346 has no port.
	if v := replay(t, &memStore{}, streamUntil(t, `"type":"sector","seq":13,`)); v.Port != nil {
		t.Fatalf("port %+v", v.Port)
	}
}
