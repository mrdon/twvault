package goals

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
)

// The cash a rival cloaks from is set by whether it knows it is hunted
// and leaned by the persona; a thief always counts itself hunted.
func TestCloakAt(t *testing.T) {
	for _, c := range []struct {
		persona string
		threat  bool
		want    int64
	}{
		{"merchant", false, 3260000}, // Caution 4, Hoard 7: 163%
		{"merchant", true, 652000},
		{"reckless", false, 5360000}, // Caution 0, Hoard 3: 268%
		{"reckless", true, 1072000},
		{"careful", true, 100000}, // Caution 9, Hoard 7: 13%, but four nights' cloaks at least
		{"thief", false, 488000},  // evil: hunted whatever it saw; Caution 4, Hoard 4: 122%
	} {
		w := threatened(false)
		if c.threat {
			w.Killers = map[string]string{"Krell": "2026-12-09"} // in yesterday's news
		}
		if got := cloakAt(w, agent.Presets[c.persona]); got != c.want {
			t.Errorf("%s, threat %v: cloaks from %d, want %d", c.persona, c.threat, got, c.want)
		}
	}
}

// A rival with a cloak aboard and the cash to protect ends its day
// parked and cloaked, reckless or not; buying, it takes a night per
// 250,000 aboard, up to five, and none while it has one.
func TestCloakTonight(t *testing.T) {
	w := threatened(false)
	c := int64(6000000)
	w.Status.Credits = &c
	turns := 5
	w.Status.Turns = &turns
	w.Status.Gear = &events.Gear{}
	if got := cloaksToBuy(w, agent.Presets["reckless"], 1000000); got != 5 {
		t.Errorf("6M aboard: buys %d cloaks, want 5", got)
	}
	if WantPark(&agent.Rival{W: w, P: agent.Presets["reckless"]}) {
		t.Error("no cloak aboard, reckless, no threat: no parking")
	}
	w.Status.Gear.Cloaks = 1
	if !WantPark(&agent.Rival{W: w, P: agent.Presets["reckless"]}) {
		t.Error("reckless with 6M aboard and a cloak: should park cloaked")
	}
	w.ForgetCloak = true
	if CloakTonight(w, agent.Presets["reckless"]) {
		t.Error("a night it forgets: no cloak")
	}
	w.ForgetCloak = false
	if got := cloaksToBuy(w, agent.Presets["reckless"], 1000000); got != 0 {
		t.Errorf("a cloak aboard: buys %d more", got)
	}
	c = 3000000
	if WantPark(&agent.Rival{W: w, P: agent.Presets["reckless"]}) {
		t.Error("reckless, 3M aboard, no threat: not worth a cloak")
	}
	w.Status.Gear.Cloaks = 0
	c = 1000000
	if got := cloaksToBuy(w, agent.Presets["thief"], 1000000); got != 4 {
		t.Errorf("thief with 1M aboard: buys %d cloaks, want 4", got)
	}
}

// A rich thief leaves its Freighter for a StarMaster, which carries its
// army; a poor one, and a merchant who saw no hunter, keep it.
func TestRichShip(t *testing.T) {
	w := threatened(false)
	c := int64(1000000)
	w.Status.Credits = &c
	if s, ok := NextShip(w, agent.Presets["thief"]); !ok || s.Class != "StarMaster" {
		t.Errorf("rich thief: next ship %q %v, want StarMaster", s.Class, ok)
	}
	// An armed stranger (the StarMaster threatened(true) saw) doesn't
	// make a merchant hunted: only a deed does.
	w = threatened(true)
	w.Status.Credits = &c
	if s, ok := NextShip(w, agent.Presets["merchant"]); ok {
		t.Errorf("merchant, armed stranger seen: next ship %q", s.Class)
	}
	w = threatened(false)
	w.Status.Credits = &c
	if s, ok := NextShip(w, agent.Presets["merchant"]); ok {
		t.Errorf("merchant, no threat: next ship %q", s.Class)
	}
	c = 300000
	w = threatened(false)
	w.Status.Credits = &c
	if s, ok := NextShip(w, agent.Presets["thief"]); ok {
		t.Errorf("thief with 300k: next ship %q", s.Class)
	}
}
