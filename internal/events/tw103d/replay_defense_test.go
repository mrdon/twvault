package tw103d

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/events/twtext"
)

// A citadel's defences, replayed on a session a rival played on
// registered 1.03d (December 2026 probe): planets at levels 1, 2, 3 and
// 5, each with 8,000 fuel ore; the ship with 2,000 shields.
func TestReplayPlanetDefense(t *testing.T) {
	for _, c := range []struct {
		start  int64
		action string
		args   string
		err    string
	}{
		{12, "planet_defense", `{"military":0,"atmos":100,"sector":10}`, "This Citadel does not have a Combat Control Computer"},
		// Level 2: the reaction is set, the cannon refused.
		{18, "planet_defense", `{"military":100,"atmos":50}`, "This Citadel does not have a Quasar Cannon"},
		// Below level 5 the shield system takes shields, unshown.
		{24, "planet_shields", `{"leave":20}`, ""},
		{33, "planet_defense", `{"military":0,"atmos":100,"sector":10}`, ""},
		{47, "planet_defense", `{"sector":0}`, ""},
		{53, "planet_shields", `{"leave":500}`, "You don't have the shields, you only have 180 tens of shields"},
		{58, "planet_shields", `{"leave":50}`, ""},
		{64, "planet_shields", `{"leave":"max"}`, ""},
		{70, "planet_shields", `{"take":100}`, "Your ship is structurally limited to 400 shield points."},
		{75, "planet_shields", `{"take":20}`, ""},
	} {
		d := replay(t, "103d_citadel_defense.jsonl", c.start, c.action, c.args)
		if c.err == "" && !d.OK || c.err != "" && (d.OK || d.Reason != "refused" || d.Error != c.err) {
			t.Errorf("%d %s %s: %+v", c.start, c.action, c.args, d)
		}
	}
	// The redisplay after each carries the levels set.
	dec := &twtext.Decoder{}
	got := map[int64]events.PlanetInfo{}
	for _, tr := range capture(t, "103d_citadel_defense.jsonl") {
		for _, e := range dec.Turn(tr) {
			if p, ok := e.(*events.PlanetInfo); ok {
				got[tr.Seq] = *p
			}
		}
	}
	p := got[44]
	if p.QCannonAtmos == nil || *p.QCannonAtmos != 100 || *p.QCannonSector != 10 || *p.MilitaryReaction != 0 || *p.QCannonPower != 80 {
		t.Errorf("level 3 after: %+v", p)
	}
	if p := got[70]; p.PlanetShields == nil || *p.PlanetShields != 180 {
		t.Errorf("level 5 after max: %+v", p)
	}
}
