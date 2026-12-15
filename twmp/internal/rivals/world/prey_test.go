package world

import (
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
)

// A hunter's day (a registered 1.03d session): it found Vic Target's
// Merchant Cruiser parked in 21, sent 100 fighters, destroyed it and
// found 300 credits aboard, then listed the rankings.
func TestWorldFromAKill(t *testing.T) {
	w := replay(t, "day_kill.jsonl")
	f := w.Fights
	if f.Kills != 1 || f.Loot != 300 || f.Attacks != 1 || f.FightersLost != 37 {
		t.Errorf("fights: %+v", f)
	}
	if c := w.LastCombat; c == nil || c.Who != "Vic Target" || c.Left == nil || *c.Left != 263 {
		t.Errorf("last combat: %+v", w.LastCombat)
	}
	if r, ok := w.Ranks["Vic Target"]; !ok || !strings.Contains(r.Ship, "Escape Pod") {
		t.Errorf("rankings: %+v", w.Ranks)
	}
	if !w.FedSpace(3) || w.FedSpace(21) {
		t.Error("FedSpace: Sol's sectors are the Federation's, 21 is not")
	}
}

// A hunter stopped by 15 of Vic Target's fighters guarding 21 fights
// them off (30 sent, 29 lost); the target's ship is then seen there.
func TestWorldFromGuards(t *testing.T) {
	defer func(k int) { knobs.K.TrickleGuards = k }(knobs.K.TrickleGuards)
	knobs.K.TrickleGuards = 10 // 15 guards: danger, not a flag
	w := replay(t, "day_guards.jsonl")
	w.Date = time.Now()
	if e := w.Encounter; e == nil || e.Fighters == nil || *e.Fighters != 15 || e.Who != "Vic Target" {
		t.Errorf("encounter: %+v", w.Encounter)
	}
	if w.Fights.FightersLost != 30 || w.Fights.Attacks != 2 {
		t.Errorf("fights: %+v", w.Fights) // 29 to the guards, 1 to the ship
	}
	if s := w.Others["Vic Target"]; s == nil || s.Sector != 21 {
		t.Errorf("sighting: %+v", w.Others)
	}
	// The game redisplays 21 after the fight with no guards left: the
	// danger their encounter marked is gone with them. (21 stays
	// unsafe: the rival then put it on the game's avoid list.)
	if w.Danger[21] {
		t.Error("21 should be safe: its guards were all destroyed")
	}
}

// A session's date carries its wall-clock time and zone. In the evening
// in MST it is already tomorrow in UTC; a ship seen then is still seen
// today, or a HuntAge 0 hunter finds no prey all evening.
func TestSeenTodayInTheEvening(t *testing.T) {
	w := New()
	w.Date = time.Date(2026, 12, 9, 22, 30, 0, 0, time.FixedZone("MST", -7*3600))
	fighters := 300
	w.see(&events.SectorView{Sector: 155, Traders: []events.Trader{
		{Name: "Varn Hauler", ShipType: "Dzerhinsky Merchant Freighter", Fighters: &fighters}}})
	if got := w.Prey(0); len(got) != 1 || got[0].Age != 0 {
		t.Errorf("prey seen this evening: %+v", got)
	}
	if a := w.Age(day(w, 1)); a != 1 {
		t.Errorf("yesterday's age: %d", a)
	}
	w.Ports[155] = &PortInfo{}
	w.report(w.Ports[155], []events.Product{{}})
	if !w.ReportedToday(155) {
		t.Error("a port report from this evening is not today's")
	}
	p := Pair{Buy: 155, Sell: 843, Product: "fuel_ore"}
	w.Drop(p)
	w.Date = w.Date.AddDate(0, 0, knobs.K.RetryAfter)
	if w.Resting(p) {
		t.Errorf("pair still resting after RetryAfter (%d) days", knobs.K.RetryAfter)
	}
}
