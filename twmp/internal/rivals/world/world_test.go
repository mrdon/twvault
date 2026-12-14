package world

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// replay feeds a captured day's event stream (a rival's session in a
// registered 1.03d, turns trimmed to their prompts) to a new World.
func replay(t *testing.T, name string) *World {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := New()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 4<<20)
	for sc.Scan() {
		var h struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(sc.Bytes(), &h); err != nil {
			t.Fatal(err)
		}
		w.Apply(h.Type, sc.Bytes())
	}
	return w
}

// A day with fighters in 986 (the rival retreated and had the game
// avoid it), the Shipyards' catalogue read, and a new ship bought.
func TestWorldFromADay(t *testing.T) {
	w := replay(t, "day_shipyard.jsonl")
	if len(w.Ships) != 15 || w.Ships[6].Class != "Colonial Transport" || w.Ships[6].MaxHolds != 250 {
		t.Errorf("ships: %d, #6 %+v", len(w.Ships), w.Ships[6])
	}
	if !w.Avoids[986] || !w.Unsafe(986) {
		t.Errorf("986 not avoided: avoids %v danger %v", w.Avoids, w.Danger)
	}
	if w.StarDock() == 0 {
		t.Error("no StarDock")
	}
	if !w.FedSpace(w.StarDock()) {
		t.Errorf("the StarDock's sector %d is shown in The Federation", w.StarDock())
	}
	if !strings.Contains(w.Status.ShipType, "Colonial Transport") {
		t.Errorf("ship type %q", w.Status.ShipType)
	}
	for _, p := range w.Pairs() {
		if w.Unsafe(p.Buy) || w.Unsafe(p.Sell) {
			t.Errorf("pair through danger: %+v", p)
		}
	}
	if p := w.Path(func(s int) bool { return s == 986 }); p != nil {
		t.Errorf("path into 986: %v", p)
	}
}

// What a rival remembers survives the night.
func TestMemory(t *testing.T) {
	w := replay(t, "day_shipyard.jsonl")
	p := Pair{Buy: 1, Sell: 2, Product: "equipment"}
	w.Drop(p)
	path := filepath.Join(t.TempDir(), "bots", "r.json")
	if err := w.Save(path); err != nil {
		t.Fatal(err)
	}
	m := New()
	if err := m.Load(path); err != nil {
		t.Fatal(err)
	}
	if len(m.Sectors) != len(w.Sectors) || len(m.Ships) != 15 || !m.Resting(p) || m.StarDock() != w.StarDock() {
		t.Errorf("remembered %d sectors of %d, %d ships, resting %v", len(m.Sectors), len(w.Sectors), len(m.Ships), m.Resting(p))
	}
	if err := New().Load(filepath.Join(t.TempDir(), "none.json")); err != nil {
		t.Errorf("first day: %v", err)
	}
}

// Mines in 986 destroy the ship as it warps in from 208 (a rival's day,
// cut to the sectors it saw and the end): the rival knows the ship was
// wrecked, then (as the brain has it do) reads the avoids, which now
// hold 986, and its status, an escape pod's.
func TestWrecked(t *testing.T) {
	w := replay(t, "day_wrecked.jsonl")
	if _, ok := w.Deaths[986]; !ok {
		t.Errorf("the ship's death in 986 not remembered: %v", w.Deaths)
	}
	if !w.Wrecked { // the brain clears it once it has reread the avoids
		t.Error("the wreck went unnoticed")
	}
	if !w.Avoids[986] || !w.InPod() || w.Holds() != 1 {
		t.Errorf("avoids %v, ship %q, holds %d", w.AvoidList(), w.Status.ShipType, w.Holds())
	}
	if p := w.Path(func(s int) bool { return s == 986 }); p != nil {
		t.Errorf("path into 986: %v", p)
	}
}

// A capped play counts down to its cap, not the game's turns: a slice's
// end is planned for as the day's end. GameTurns stays the game's.
func TestTurnsCap(t *testing.T) {
	w := New()
	left := 900
	w.Status.Turns = &left
	w.StartDay()
	if w.Turns() != 900 {
		t.Fatalf("uncapped: %d turns, want 900", w.Turns())
	}
	w.Cap = 100
	left = 840 // 60 spent
	if w.Turns() != 40 || w.GameTurns() != 840 {
		t.Errorf("cap 100, 60 spent: %d turns (game %d), want 40 (840)", w.Turns(), w.GameTurns())
	}
	left = 790 // past the cap
	if w.Turns() != 0 {
		t.Errorf("past the cap: %d turns, want 0", w.Turns())
	}
	w.Cap, left = 1000, 30 // the game has fewer than the cap leaves
	if w.Turns() != 30 {
		t.Errorf("game short of the cap: %d turns, want 30", w.Turns())
	}
}
