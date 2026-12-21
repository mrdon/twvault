package goals

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Alignment is a choice. Being good (500+) buys the Federal commission
// and with it the Imperial StarShip and TransWarp, a builder's tools
// (commission.go, transwarp.go). Being evil (below 0) frees a trader
// of the login tax, and from -100 opens the ports' thievery.
//
// What moves it, measured in seasons and probes (bot-playbook.md):
// the login tax itself raises alignment by about 1 per 1,500 credits
// paid (a pirate paying 176,000 a day gained 118), plus 1 a day; trading
// does nothing else; destroying a good trader's ship cost a pirate
// about 40; a planet bust -40 (40,000 credits); each steal about -3
// (only from -100). The cheapest is jettisoning colonists, free at
// Terra: 1 a hold, for the first jettison of the day, a few turns for
// the trip. A hunter that paid its tax drifted to +850..+1,700 in 20
// days and so paid 10% a day on all it carried.
//
// So a hunter, which has no use for the commission, stays evil on
// purpose: once alignment is above outlawLine it fetches colonists and
// jettisons them (Jettison, the thief's own goal), or buys a contract
// in the StarDock's Underground (bounty.go). Below 0 the tax
// never comes, so nothing pushes it back up but the 1 a day. FedSpace's
// protection (alignment 0+, under 1,000 experience, 50 fighters or
// fewer) never covered a hunter's armed ship, and evil thieves have
// docked at the StarDock all season unharmed.

// outlawLine is the alignment from which an outlaw jettisons: a margin
// below 0 for the drift, so it seldom spends the trip.
const outlawLine = -10

// Outlaw says whether the rival keeps its alignment below 0 on
// purpose: a hunter not already on the evil path (thieves get there by
// their own goals) and with no use for the commission.
func Outlaw(p agent.Persona) bool {
	return knobs.K.Outlaw > 0 && p.Hunts() && !p.Evil() && !starShipStage(p)
}

// WantOutlaw says whether an outlaw should jettison colonists today:
// it is above outlawLine, today's jettison would count, and it will
// carry enough tonight to be taxed.
func WantOutlaw(w *world.World, p agent.Persona) bool {
	return Outlaw(p) && w.Status.Alignment != nil && w.Alignment() > outlawLine && !w.Crime.Jettisoned && !w.TerraEmpty &&
		!w.InPod() && w.Turns() > 30 && w.Wealth() >= taxedFrom/2
}
