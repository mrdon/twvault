package brain

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// A Ferrengi's hail, measured on the emulator (December 2026, Merchant
// Cruiser against Ferrengi Assault Traders of 300-360 fighters; the
// encounter shows its fighters, "Your fighters: 500 vs. theirs: 360"):
//
//   - Surrender takes all the cargo, and with the holds not full a
//     tenth of the holds as well ("NOT ENOUGH!": 6 of 60 with 0 or 30
//     aboard, none with 60 of 60). Seasons rebought those 6 holds for
//     4,000-8,000 and a trip.
//   - Fleeing got away every time the shields (then fighters) could take
//     the parting shot: 12-20% of the Ferrengi's fighters in damage
//     (43-61 from 263-360), a shield costing about 185. With neither
//     left the shot destroys the ship. The Ferrengi follows and hails
//     again.
//   - Attacking with more fighters than it has destroys it: 500, 600,
//     800 and 1,000 sent against 360 lost 354-411 and gave 45 experience,
//     6-14 alignment and a bounty of 21,000-52,000 (fighters cost about
//     168, so it costs about 20,000 net). 400 against 360 fell short:
//     all 400 lost, and a short attack's parting shot is heavy (84 from
//     186 left, 248 from 262). So a rival attacks only to destroy.
//
// Fighting is a bold rival's answer, worth its experience; surrender is
// cheap with full holds; fleeing saves the holds when the shields can
// take it.

// unknownFerrengi is the fighters a Ferrengi is assumed to have when the
// encounter didn't say (seen: 300-360).
const unknownFerrengi = 400

// hailAnswer is how the rival answers a hailing ship: "attack",
// "retreat" (flee) or "surrender".
func hailAnswer(r *agent.Rival) string {
	switch {
	case fightable(r):
		return "attack"
	case fleeable(r) && !r.W.Fled[r.W.Encounter.Who]:
		return "retreat"
	}
	return "surrender"
}

// theirFighters is the hailing ship's fighters, as the encounter showed.
func theirFighters(r *agent.Rival) int {
	if e := r.W.Encounter; e != nil && e.Fighters != nil {
		return *e.Fighters
	}
	return unknownFerrengi
}

// fightable says whether one attack destroys the hailing ship with the
// margin the rival's Boldness asks for: knobs.K.FerrengiFight tenths of
// its fighters at Boldness 5, a tenth less a point bolder, never under
// ferrengiFloor (an attack short of it loses every fighter sent).
func fightable(r *agent.Rival) bool {
	k := knobs.K.FerrengiFight
	fi := r.W.Status.Fighters
	if k < 0 || fi == nil || r.W.InPod() {
		return false
	}
	s, ok := r.W.ShipClass(r.W.Status.ShipType)
	if !ok {
		return false // one attack's fighters unknown
	}
	punch := min(*fi, s.FightersPerAttack)
	margin := max(ferrengiFloor, k+5-r.P.Boldness)
	return punch*10 >= theirFighters(r)*margin
}

// ferrengiFloor is the least margin (tenths) an attack is made with:
// 500 against 360 (1.39) destroyed it, 400 (1.11) did not.
const ferrengiFloor = 13

// fleeable says whether to flee a hailing ship rather than surrender:
// the shields take two parting shots (a fifth of its fighters each:
// the next Ferrengi may fire as the ship arrives) with knobs.K.FleeMargin
// to spare, and surrendering would cost holds (they aren't full), not
// just a load of cargo.
func fleeable(r *agent.Rival) bool {
	m := knobs.K.FleeMargin
	st := r.W.Status
	if m < 0 || st.Shields == nil || st.HoldsEmpty == nil {
		return false
	}
	return *st.Shields >= 2*theirFighters(r)/5+m && *st.HoldsEmpty > 0
}
