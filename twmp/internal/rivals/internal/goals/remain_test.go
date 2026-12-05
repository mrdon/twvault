package goals

import (
	"testing"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A baron or careful rival sleeps in a citadel of level 2 or more in
// reach of its turns, the nearest first; not at level 1 (anyone can
// land and evict it), not a merchant, and not past its turns.
func TestBed(t *testing.T) {
	defer func(k knobs.Knobs) { knobs.K = k }(knobs.K)
	bed := func(level, turns int, persona string) *world.Planet {
		w := lineWorld() // planet 3 in 24, five moves from 1
		w.Here = 1
		w.Estate.Planets[0].Citadel = level
		w.Status.Turns = &turns
		return Bed(w, agent.Presets[persona])
	}
	if bed(2, 100, "baron") == nil || bed(3, 100, "careful") == nil {
		t.Error("level 2 and 3 citadels in reach: should sleep there")
	}
	if bed(1, 100, "baron") != nil {
		t.Error("level 1: anyone can evict the sleeper")
	}
	if bed(2, 100, "merchant") != nil {
		t.Error("a merchant keeps no planet to sleep in")
	}
	if bed(2, 10, "baron") != nil {
		t.Error("6 moves away with 10 turns: out of reach")
	}
	knobs.K.CitadelSleep = 0
	if bed(2, 100, "baron") != nil {
		t.Error("CitadelSleep 0: no citadel beds")
	}
}

// The citadel takes over from parking: a threatened baron with one in
// reach heads there when its turns are down to the trip, and doesn't
// park.
func TestRemainBeforePark(t *testing.T) {
	w := lineWorld()
	w.Here = 1
	w.Estate.Planets[0].Citadel = 2
	r := &agent.Rival{W: w, P: agent.Presets["baron"], Focus: agent.Defend}
	n := 25
	w.Status.Turns = &n
	if !WantRemain(r) || WantPark(r) {
		t.Errorf("25 turns, 6 moves to the citadel: remain %v park %v", WantRemain(r), WantPark(r))
	}
	if _, ok := Night(r).(*Remain); !ok {
		t.Error("an early night should be in the citadel")
	}
	n = 100
	if WantRemain(r) {
		t.Error("100 turns: too early for bed")
	}
	w.Estate.NoBed = true
	if _, ok := Night(r).(*Park); !ok || WantRemain(r) {
		t.Error("the citadel failed tonight: park as before")
	}
}
