package goals

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Every rival keeps its money on a planet once it is rich. Credits
// aboard cost a good trader 10% at each login and are what a hunter
// takes from a destroyed ship; the bank holds only 100,000. Seasons
// showed the leak: three merchants paid 2.3M each in login tax over 20
// days, a pirate 2.1M, and a thief lost 3.46M to one kill. A citadel's
// treasury is neither taxed nor lootable (from level 2 nobody lands
// without killing the planet's fighters), so the planet pays for its
// Genesis torpedo and a few hundred turns of colonists within days.
//
// One path for everyone (estate.go, colonize.go, haul.go, remain.go):
// a builder builds for its own sake from GenesisAt; anyone else makes
// one planet once its wealth passes vaultAt, builds it only to
// topLevel, spends at most vaultTurns a day on it, and keeps trading,
// hunting or stealing as before.

// Vaults says whether the rival keeps its money on a planet: a
// builder always, anyone else once rich enough (vaultAt) and from then
// on, as long as it has the planet.
func Vaults(w *world.World, p agent.Persona) bool {
	return Builder(p) || hasEstate(w) || w.Wealth() >= vaultAt(w, p)
}

// hasEstate says whether the rival owns a planet it keeps. A thief's
// planet bust (evil.go) holds one only for the steps between Genesis
// and the detonator, inside one goal.
func hasEstate(w *world.World) bool { return len(w.Estate.Planets) > 0 }

// vaultAt is the wealth (credits aboard and the bank) from which a
// non-builder makes a planet for its money: knobs.K.VaultAt for a
// merchant, leaned by the persona. Caution counts twice (a careful
// trader wants a safe store early: about a fifth of the knob), Build
// lowers it and Hoard raises it (a hoarder keeps its cash at hand). A
// merchant (Hoard 7, Build 2, Caution 4) gets the knob, a reckless
// trader 1.36 times it, a pirate 1.0, a thief 0.86.
//
// Its reasons are the tax and the hunters. A rival below 0 alignment
// pays no tax; if it also has no reason to think it is hunted (hunted:
// an evil persona always does), only a richer one bothers.
func vaultAt(w *world.World, p agent.Persona) int64 {
	at := int64(knobs.K.VaultAt) * int64(max(2, 17+p.Hoard-p.Build-2*p.Caution())) / 14
	if !taxed(w) && !hunted(w, p) {
		at *= 2
	}
	return at
}

// taxed says whether the game takes the login tax from the rival:
// 1.03d taxes only alignment 0 and up (seasons: none at -28, 10% at
// +21). Unknown counts as taxed.
func taxed(w *world.World) bool { return w.Status.Alignment == nil || w.Alignment() >= 0 }

// topLevel is the citadel level the rival builds to: a builder all the
// way (citadelNeed), anyone else knobs.K.VaultLevel: level 2's
// fighters keep landers off the treasury and let it sleep in the
// citadel (remain.go).
func topLevel(p agent.Persona) int {
	if Builder(p) {
		return len(citadelNeed)
	}
	return min(knobs.K.VaultLevel, len(citadelNeed))
}

// colonistGoal is the colonists (thousands) the rival wants on planet
// n: a builder knobs.K.ColonistGoal (more with the TransWarp drive, as
// its planets make goods for market); anyone else enough for the
// planet's next citadel level up to topLevel, and a tenth more for the
// trips that fall short. A step at a time: in seasons a merchant
// that carried colonists for level 2 first started level 1 a week
// after its Genesis, paying the tax all the while.
func colonistGoal(w *world.World, p agent.Persona, n world.Planet) int {
	if !Builder(p) {
		return citadelNeed[max(1, min(n.Citadel+1, topLevel(p)))][0] * 11 / 10
	}
	goal := knobs.K.ColonistGoal
	if w.HasDrive() {
		goal = max(goal, knobs.K.ColonistGoalISS) // colonists are what the planets make goods with
	}
	return goal
}

// VaultTurns is the most turns a day a non-builder spends on its
// planet's slow work (colonists, products): knobs.K.VaultTurns at
// Build 5, leaned by Build. Builders: no limit (0).
func VaultTurns(p agent.Persona) int {
	if Builder(p) {
		return 0
	}
	return agent.Scale(knobs.K.VaultTurns, p.Build)
}

// keepAboard is the credits the rival keeps aboard rather than in the
// treasury: working capital for a load (working), and for a hunter a
// float to buy fighters with on the day it finds a ship worth them
// (arm.go buys with the credits aboard), knobs.K.HuntFloat at Raid 10.
func keepAboard(w *world.World, p agent.Persona) int64 {
	n := working(w)
	if p.Hunts() {
		n += int64(knobs.K.HuntFloat * p.Raid / 10)
	}
	return n
}

// toStash is what to put in the treasury: what is aboard above
// keepAboard, as far as knobs.K.TreasuryCap goes; negative is what to
// take out to bring the ship back to it, or the treasuries back to the
// cap.
func toStash(w *world.World, p agent.Persona) int64 {
	n := w.Credits() - keepAboard(w, p)
	if c := int64(knobs.K.TreasuryCap); c > 0 {
		n = min(n, c-w.Treasuries())
	}
	return n
}
