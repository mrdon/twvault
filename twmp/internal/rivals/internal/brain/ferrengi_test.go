package brain

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// The answer to a Ferrengi's hail, from the measured odds (ferrengi.go).
func TestHailAnswer(t *testing.T) {
	cases := []struct {
		name                     string
		bold                     int
		fighters, shields, empty int
		theirs                   int
		fled                     bool
		want                     string
	}{
		{"merchant: too few to destroy it, holds empty: flee", 5, 300, 500, 60, 360, false, "retreat"},
		{"fled already today: surrender", 5, 300, 500, 60, 360, true, "surrender"},
		{"holds full: surrender the cargo", 5, 300, 500, 0, 360, false, "surrender"},
		{"no shields for two shots: surrender", 5, 300, 100, 60, 360, false, "surrender"},
		{"1.7 times its fighters at Boldness 4", 4, 620, 500, 60, 360, false, "attack"},
		{"1.6 times is short at Boldness 4", 4, 580, 500, 60, 360, false, "retreat"},
		{"bold: 1.3 times", 10, 470, 500, 60, 360, false, "attack"},
		{"never under 1.3 times", 10, 450, 500, 60, 360, false, "retreat"},
	}
	for _, c := range cases {
		w := world.New()
		w.Ships = map[int]events.ShipSpec{1: {Class: "AldenShrike Merchant Cruiser", FightersPerAttack: 1000}}
		w.Status = events.Status{ShipType: "AldenShrike Merchant Cruiser", Fighters: &c.fighters,
			Shields: &c.shields, HoldsEmpty: &c.empty}
		w.Encounter = &events.Encounter{Kind: "ship", Who: "Puffiv Deamshiav", Fighters: &c.theirs}
		if c.fled {
			w.Flee("Puffiv Deamshiav")
		}
		r := &agent.Rival{W: w, P: agent.Persona{Boldness: c.bold}}
		if got := hailAnswer(r); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
