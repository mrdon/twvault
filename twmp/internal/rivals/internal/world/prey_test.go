package world

import (
	"strings"
	"testing"
	"time"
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
	if !w.Danger[21] {
		t.Error("21 should be marked dangerous: guards were seen there")
	}
	if w.Unsafe(21) == false {
		t.Error("21 should be unsafe until dared")
	}
	w.Dare(21)
	if w.Unsafe(21) {
		t.Error("21 dared but still unsafe")
	}
}
