package goals

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Credits aboard are what a hunter takes from a ship it destroys; the
// bank (100,000 at most) and a planet's treasury are out of its reach.
// A rival carrying a lot answers that the way a smart player does,
// whatever its temper:
//
//   - it sleeps cloaked (gear.go: total in 1.03d, 25,000 a night), as
//     soon as the cash at risk outweighs the cloak by enough;
//   - and, if it knows it is hunted, it flies a ship that can carry an
//     army (worth, ships.go) and carries one (DefenceFighters), so a
//     night it can't cloak still costs a hunter more than it brings.
//
// The persona sets where "a lot" starts (cloakAt), not whether it
// cloaks at all: a reckless trader shrugs off a few hundred thousand,
// but not millions.

// cloaksCarried is the most cloaks a ship carries (1.03d: "Your ship
// can only carry 5 Cloaking units").
const cloaksCarried = 5

// AtRisk is the credits a hunter would find aboard.
func AtRisk(w *world.World) int64 { return w.Credits() }

// hunted says whether the rival believes someone may come for its
// ship: someone attacked it or the news named a killer lately (and,
// for the most careful, an armed stranger was seen: menace, park.go),
// or it is evil: below 0 alignment it pays no login tax, so it carries
// its cash, and hunters know it (knobs.K.HuntEvil). Armed strangers
// don't count for the rest: a rich merchant in a StarMaster would
// make every other rich merchant arm, and so on.
func hunted(w *world.World, p agent.Persona) bool {
	if p.Evil() {
		return true
	}
	m, _ := menace(w, p)
	return m > 0
}

// cloakLean is the percent by which the persona moves the cash it
// cloaks from. Caution counts squared, so the line rises steeply
// toward the bold end: a reckless trader shrugs off a hunter for far
// longer than a merchant, but not for millions. A hoarder's dislike of
// paying 25,000 a night raises it a little. 100 at Caution 5, Hoard 5;
// a reckless trader (Caution 0, Hoard 3) 268, a merchant (4, 7) 163,
// a thief (4, 4) 122, a careful trader (9, 7) 13.
func cloakLean(p agent.Persona) int64 {
	c := int64(11 - p.Caution())
	return c * c * int64(5+p.Hoard) * 100 / 360
}

// cloakAt is the credits aboard from which the rival sleeps cloaked:
// knobs.K.CloakAboard when hunted or its table is hostile
// (hostileTable, park.go: the early kills came before any news),
// knobs.K.CloakQuiet when it has seen no sign of a hunter (a hunter
// may still be out there, unseen), leaned by cloakLean; never under
// four nights' cloaks.
func cloakAt(w *world.World, p agent.Persona) int64 {
	base := int64(knobs.K.CloakQuiet)
	if hunted(w, p) || hostileTable(w) != "" {
		base = int64(knobs.K.CloakAboard)
	}
	return max(4*Price(w, "cloaks"), base*cloakLean(p)/100)
}

// Rich says whether the rival carries enough to be worth a cloak.
func Rich(w *world.World, p agent.Persona) bool {
	return !w.InPod() && AtRisk(w) >= cloakAt(w, p)
}

// WantCloak says whether the rival means to sleep cloaked tonight.
func WantCloak(w *world.World, p agent.Persona) bool { return Rich(w, p) }

// CloakTonight says whether the rival has a cloak aboard and means to
// use it: its day ends parked (Wary) so that it quits cloaked.
func CloakTonight(w *world.World, p agent.Persona) bool {
	g := w.Status.Gear
	return !w.NoCloaks && g != nil && g.Cloaks > 0 && !w.ForgetCloak && WantCloak(w, p)
}

// cloaksToBuy is the cloaks to buy on a trip to the Emporium: none
// while some are aboard (one trip covers several nights), else one
// night per 250,000 aboard, up to a ship's five, so a rival that just
// crossed the line doesn't stock nights it may not need.
func cloaksToBuy(w *world.World, p agent.Persona, left int64) int {
	g := w.Status.Gear
	if w.NoCloaks || g == nil || g.Cloaks > 0 || !WantCloak(w, p) || hasBed(w, p) {
		return 0 // a citadel to sleep in (remain.go) needs no cloak
	}
	price := Price(w, "cloaks")
	n := int(min(int64(cloaksCarried), max(1, AtRisk(w)/(10*price)), left/price))
	return max(0, n)
}

// richFighters is the fighters a rich rival that knows it is hunted
// wants aboard: knobs.K.RichFighters at Caution 5, none for a reckless
// one, twice it for the most careful (as far as the ship carries).
// With the ship's shields this makes a hunter arm well past its usual
// army (HuntArmy) for it (a StarMaster's 2,000 and 1,000 shields take
// about 4,100 from another), so the nights it can't cloak (no cloak
// bought, the money just made) aren't a free kill.
func richFighters(w *world.World, p agent.Persona) int {
	if !Rich(w, p) || !hunted(w, p) {
		return 0
	}
	return armySize(p)
}

// armySize is the army a rich, hunted rival carries, by its Caution.
func armySize(p agent.Persona) int { return knobs.K.RichFighters * p.Caution() / 5 }
