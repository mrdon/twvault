package goals

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// evilWorld is a rival in a 60-hold ship with this experience,
// alignment and money, the StarDock known.
func evilWorld(exp, align int, credits int64) *world.World {
	w := world.New()
	w.Status = events.Status{Experience: &exp, Alignment: &align, Credits: &credits,
		Holds: events.Ptr(60), HoldsEmpty: events.Ptr(60), Turns: events.Ptr(200)}
	w.Dock = 500
	return w
}

// The evil path's stages come in the veterans' order, and only for an
// Evil persona: merchants, pirates and barons never take it.
func TestEvilStages(t *testing.T) {
	thief := agent.Presets["thief"]
	for _, name := range []string{"merchant", "careful", "reckless", "raider", "pirate", "baron"} {
		p := agent.Presets[name]
		p.Villainy = min(10, p.Villainy+1) // the most jitter gives
		if p.Evil() {
			t.Errorf("%s is evil", name)
		}
		w := evilWorld(2000, -300, 1000000)
		if WantPlanetBust(w, p) || WantJettison(evilWorld(2000, 0, 0), p) || CanSteal(w, p) {
			t.Errorf("%s takes the evil path", name)
		}
	}
	if !thief.Evil() {
		t.Fatal("the thief preset is not evil")
	}
	// Short of experience, with money: bust planets.
	if w := evilWorld(200, 50, 400000); !WantPlanetBust(w, thief) || WantJettison(w, thief) || CanSteal(w, thief) {
		t.Errorf("low experience, rich: want a planet bust only")
	}
	// Poor: no busts; it trades for experience.
	if w := evilWorld(200, 50, 50000); WantPlanetBust(w, thief) {
		t.Errorf("poor: busts planets")
	}
	// The experience but not the alignment: jettison.
	if w := evilWorld(1200, 20, 50000); !WantJettison(w, thief) || CanSteal(w, thief) {
		t.Errorf("experienced, good: want jettison only")
	}
	// Evil and experienced: steal.
	if w := evilWorld(1200, -150, 50000); !CanSteal(w, thief) || WantJettison(w, thief) {
		t.Errorf("experienced, evil: want to steal only")
	}
}

// A bolder thief wants less experience and steals more holds at a time.
func TestBoldThievesRiskMore(t *testing.T) {
	timid, bold := agent.Presets["thief"], agent.Presets["thief"]
	timid.Boldness, bold.Boldness = 3, 9
	if StealExp(bold) >= StealExp(timid) {
		t.Errorf("experience wanted: bold %d, timid %d", StealExp(bold), StealExp(timid))
	}
	w := evilWorld(1000, -200, 0)
	if stealHolds(w, bold) <= stealHolds(w, timid) {
		t.Errorf("holds stolen: bold %d, timid %d", stealHolds(w, bold), stealHolds(w, timid))
	}
	if maxBusts(bold) <= maxBusts(timid) {
		t.Errorf("busts taken: bold %d, timid %d", maxBusts(bold), maxBusts(timid))
	}
}
