package goals

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// foundBase is a rich merchant with a level 1 planet in 809 that a
// raider's mines report found, and a StarDock to buy a torpedo at.
func foundBase(t *testing.T) *world.World {
	t.Helper()
	w := richWorld(5_000_000, 100)
	w.Status.Trader = "Pat Trader"
	w.Date = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	w.Dock = 700
	w.Apply(events.TypeNotice, []byte(`{"type":"notice","kind":"planet_created","planet":"Trader Prime","sector":809}`))
	w.Apply(events.TypePlanet, []byte(`{"type":"planet","number":3,"sector":809,"name":"Trader Prime","owner":"Pat Trader","citadel":1,"treasury":300000,
		"products":[{"product":"fuel_ore","colonists":100,"amount":10},{"product":"organics","colonists":125},{"product":"equipment","colonists":275}]}`))
	w.Apply(events.TypeDone, []byte(`{"type":"done","action":"liftoff","ok":true}`))
	w.Date = w.Date.AddDate(0, 0, 1)
	w.Apply(events.TypeNotice, []byte(`{"type":"notice","kind":"mines_detonated","sector":809,"count":40,"who":"Rex Raider"}`))
	if w.StarDock() == 0 {
		t.Fatal("no StarDock")
	}
	return w
}

// A found base is left: no more investment in it, money and colonists
// to be taken off, and a new planet wanted in its place. A reckless
// trader keeps building where it was found.
func TestAbandonFound(t *testing.T) {
	merchant := agent.Presets["merchant"]
	w := foundBase(t)
	if WantGenesis(w, merchant) {
		t.Fatal("a second planet wanted before the first was found")
	}
	left := AbandonFound(w, merchant)
	if len(left) != 1 || len(w.Estate.Planets) != 0 || len(w.Estate.Abandoned) != 1 {
		t.Fatalf("abandoned %v, estate %+v", left, w.Estate)
	}
	pl := w.Estate.Abandoned[0]
	if !pl.Strip || pl.Why != "found by Rex Raider" {
		t.Errorf("abandoned planet: %+v", pl)
	}
	if !WantGenesis(w, merchant) {
		t.Error("no new planet wanted after abandoning the found one")
	}
	if vault(w, merchant) != nil || WantColonize(w, merchant) != nil {
		t.Error("the abandoned planet is still invested in")
	}
	// The treasury is worth a trip at once; the colonists wait for a
	// new planet to go to.
	empty, turns := 50, 500
	w.Status.HoldsEmpty, w.Status.Turns = &empty, &turns
	w.Here = 809
	if WantStrip(w, merchant) != pl {
		t.Error("its treasury isn't taken out")
	}
	pl.Treasury = 0
	if WantStrip(w, merchant) != nil {
		t.Error("a colonist trip with no new planet for them")
	}
	w.Estate.Planets = []*world.Planet{{Number: 9, Sector: 900, Name: "Trader II"}}
	if WantStrip(w, merchant) != pl {
		t.Error("its colonists aren't ferried to the new planet")
	}

	reckless := agent.Presets["reckless"]
	w = foundBase(t)
	if left := AbandonFound(w, reckless); len(left) != 0 {
		t.Errorf("a reckless trader abandoned %v", left)
	}
}

// A new planet doesn't take an abandoned one's name: the mail names a
// planet only by its name.
func TestPlanetNameAfterAbandon(t *testing.T) {
	w := world.New()
	w.Estate.Abandoned = []*world.Planet{{Name: "Oro Prime"}}
	r := &agent.Rival{W: w, Name: "Pat Oro"}
	if n := planetName(r); n != "Oro II" {
		t.Errorf("name: %q", n)
	}
	w.Estate.Planets = []*world.Planet{{Name: "Oro II"}}
	if n := planetName(r); n != "Oro III" {
		t.Errorf("name: %q", n)
	}
}

// Abandoned planets still its own count for the bases win as any other
// it owns: the race makes only the bases still missing.
func TestAbandonedBases(t *testing.T) {
	baron := agent.Presets["baron"]
	w := world.New()
	w.Ambition = string(agent.PlanetBases)
	w.Wins.Bases, w.Wins.BaseLevel = 3, 3
	w.Estate.Abandoned = []*world.Planet{{Number: 3, Citadel: 3}, {Number: 4, Citadel: 1}}
	w.Estate.Planets = []*world.Planet{{Number: 5, Citadel: 1}}
	if !Racing(w, baron) || maxPlanets(w, baron) != 2 {
		t.Errorf("racing %v, planets wanted %d", Racing(w, baron), maxPlanets(w, baron))
	}
	w.Estate.Planets = []*world.Planet{{Number: 5, Citadel: 3}, {Number: 6, Citadel: 3}}
	if Racing(w, baron) {
		t.Error("three bases owned at level 3, one abandoned: still racing")
	}
}

// A raider goes back to look at a base it abandoned every few days,
// the keener the sooner; anyone else leaves it.
func TestRevisit(t *testing.T) {
	defer func(k knobs.Knobs) { knobs.K = k }(knobs.K)
	knobs.K.PlanetTrips = max(knobs.K.PlanetTrips, 1)
	pirate := agent.Presets["pirate"]
	w := world.New()
	w.Date = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	turns := 500
	w.Status.Turns = &turns
	w.Here = 809
	pl := &world.Planet{Number: 3, Sector: 809, Name: "Oro Prime", Left: "2026-12-08"}
	w.Estate.Abandoned = []*world.Planet{pl}
	every := revisitEvery(pirate, pl)
	if every < 2 || every > 5 {
		t.Errorf("a pirate looks every %d days", every)
	}
	if WantRevisit(w, pirate) != nil {
		t.Error("back two days after leaving it")
	}
	w.Date = w.Date.AddDate(0, 0, every)
	if WantRevisit(w, pirate) != pl {
		t.Fatal("never back to look")
	}
	g := Revisit(w, pl)
	if g.Prize == nil || g.Prize.Number != 3 || pl.Visited != w.Date.Format("2006-01-02") || WantRevisit(w, pirate) != nil {
		t.Errorf("revisit: %+v, visited %q", g.Prize, pl.Visited)
	}
	if WantRevisit(w, agent.Presets["merchant"]) != nil {
		t.Error("a merchant goes back")
	}
}
