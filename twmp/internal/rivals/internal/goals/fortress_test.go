package goals

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A merchant takes its vault on to the cannon once its treasury is
// worth it, and keeps the cannon's fuel ore up to CannonFuel: never
// sold.
func TestFortressLevel(t *testing.T) {
	w := world.New()
	m := agent.Presets["merchant"]
	pl := &world.Planet{Number: 3, Citadel: 2, Colonists: [3]int{1000, 500, 600}, Amount: [3]int{900, 900, 900}, Treasury: 500_000}
	w.Estate.Planets = []*world.Planet{pl}
	if topLevel(w, m) != 2 || WantCitadel(w, m) != nil {
		t.Error("a merchant with 500k stops at level 2")
	}
	pl.Treasury = int64(knobs.K.FortressAt)
	if topLevel(w, m) != cannonLevel || WantCitadel(w, m) == nil {
		t.Error("a merchant with FortressAt builds the cannon")
	}
	if g := colonistGoal(w, m, *pl); g != 2200 {
		t.Errorf("colonists for level 3: %d", g)
	}
	pl.Citadel = 3
	if k := keep(w, pl, *pl, 0); k != knobs.K.CannonFuel {
		t.Errorf("fuel ore kept: %d", k)
	}
}

// The raider's reckoning of a cannon: from the display, from a blast,
// or guessed at level 3; a photon aboard silences it.
func TestCannonHit(t *testing.T) {
	w := world.New()
	w.Date = time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	pr := &world.Prize{Name: "Fort", Known: true, Citadel: 3, Cannon: true, Fuel: 9000, Atmos: 100, SectLvl: 30}
	// Entering: 9,000 × 30 / 300; landing: what is left × 100%.
	if h := cannonHit(pr); h != 900+6300 {
		t.Errorf("from the display: %d", h)
	}
	pr.Blast = 9000
	if h := cannonHit(pr); h != 9000 {
		t.Errorf("a bigger blast: %d", h)
	}
	unseen := &world.Prize{Name: "X", Citadel: 3}
	if h := cannonHit(unseen); h != knobs.K.CannonGuess {
		t.Errorf("guessed: %d", h)
	}
	figs, sh := 8000, 0
	w.Status.Fighters, w.Status.Shields = &figs, &sh
	if survives(w, pr) {
		t.Error("8,000 fighters against a 9,000 blast")
	}
	figs = 20000
	if !survives(w, pr) {
		t.Error("20,000 fighters survive it")
	}
	if c := planetCost(w, pr); c != 9000 {
		t.Errorf("cost of the strike alone: %d", c)
	}
	pr.Fighters, pr.Military = 1000, 100
	if h := strikeHit(w, pr); h != 9000+2100 {
		t.Errorf("cannon and reaction: %d", h)
	}
	if c := fightCost(w, pr, false); c != 0 {
		t.Errorf("all its fighters were sent: %d", c)
	}
}
