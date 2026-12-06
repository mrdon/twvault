package goals

import (
	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A veteran trader races for whichever win its money reaches first.
// Money is counted as it stands; experience can also be bought: a
// planet bust (evil.go) is 75 experience for a Genesis torpedo and an
// Atomic Detonator, 40,000 credits, so about 533 credits a point,
// where trading earns about one point a turn (two for a "great"
// haggle, each product, each dock). With the defaults (12,000,000 and
// 8,000) a merchant's experience gap costs less than the money target
// from the first week, so it trades and vaults as before until its
// riches cover the gap, then spends a day busting planets.
//
// Busting costs alignment, -40 a planet: a merchant ends the race evil,
// which also frees it of the login tax (outlaw.go). Nothing else of
// its game needs good alignment.

// trader says whether racing by money or bought experience is the
// rival's game: a trader at heart, with no builder's, hunter's or
// thief's path of its own, and no ambition for area, bases or
// capitals.
func trader(w *world.World, p agent.Persona) bool {
	switch agent.Ambition(w.Ambition) {
	case agent.AreaOfControl, agent.PlanetBases, agent.Capitals:
		return false
	}
	return p.Trade >= 8 && !Builder(p) && !p.Hunts() && !p.Evil()
}

// expCost is the credits a point of experience costs by planet busts.
func expCost(w *world.World) int64 { return (bustCost(w) + bustExp - 1) / bustExp }

// riches is everything the rival could spend: credits aboard, the bank
// and its treasuries, as the money win counts them.
func riches(w *world.World) int64 { return w.Wealth() + w.Treasuries() }

// expGap is the experience the experience win still needs, 0 if it is
// off or reached.
func expGap(w *world.World) int {
	if w.Wins.Experience <= 0 || w.Status.Experience == nil {
		return 0
	}
	return max(0, w.Wins.Experience-w.Experience())
}

// buyCost is what buying the experience gap costs, with
// knobs.K.ExpSpare percent spare for prices and a lost trip.
func buyCost(w *world.World) int64 {
	return int64(expGap(w)) * expCost(w) * int64(100+knobs.K.ExpSpare) / 100
}

// ExpRace says whether the rival races for experience rather than
// money: buying the gap takes less than the money target needs (or
// money is no win).
func ExpRace(w *world.World, p agent.Persona) bool {
	if knobs.K.BuyExperience == 0 || !trader(w, p) || expGap(w) == 0 {
		return false
	}
	return w.Wins.Money <= 0 || buyCost(w) < w.Wins.Money
}

// WantExperience says whether to buy experience now: the experience
// race is the rival's, its riches cover the whole gap (bought sooner,
// the money would only have earned less: a treasury pays 4% a night),
// and it can reach the Emporium with a ship that carries torpedoes.
func WantExperience(w *world.World, p agent.Persona) bool {
	return ExpRace(w, p) && riches(w) >= buyCost(w)+working(w) && w.StarDock() != 0 &&
		!w.InPod() && genesisRoom(w) > 0 && w.Turns() > turnsTo(w, w.StarDock())+knobs.K.BankTurns+10
}

// BuyExperience is the next errand of the purchase: credits from the
// treasury, then trips of planet busts. Unhunted, it draws the whole
// price at the first errand (one landing, not one a trip; again only
// when too little is left for a trip, as drawn says it was). A rival
// that knows of hunters draws knobs.K.ExpDraw trips' worth at a time,
// so a pirate never meets it with the treasury aboard. Nil when
// neither can be done.
func BuyExperience(w *world.World, p agent.Persona, drawn bool) agent.Goal {
	loops := min(genesisRoom(w), (expGap(w)+bustExp-1)/bustExp)
	trip := int64(loops) * bustCost(w)
	short := w.Wealth() < trip+working(w)
	all := buyCost(w) + working(w) - w.Wealth()
	if hunted(w, p) {
		all = min(all, int64(knobs.K.ExpDraw)*trip+working(w)-w.Wealth())
	} else if !drawn && all > 0 {
		short = true
	}
	if !short {
		return &PlanetBust{loops: loops}
	}
	if vault(w, p) == nil || w.Treasuries() <= 0 || all <= 0 {
		if w.Wealth() >= trip+working(w) {
			return &PlanetBust{loops: loops}
		}
		return nil
	}
	return &Stash{Draw: all}
}

// bustTrip is the turns a trip of planet busts takes beyond the busts
// themselves: to the Emporium, buying, and out to a sector to bust in
// (seasons: about 9; each bust about 1 more).
const bustTrip = 9

// bustScore is a ship's worth for buying experience: busts a day, its
// moves over the turns a bust takes when each trip carries its
// torpedoes. A Merchant Freighter's 2 torpedoes made about 80 busts a
// day, a T'Khasi Orion's 1 about 33; a StarMaster's 5, about 128.
func bustScore(s events.ShipSpec) int {
	g := s.MaxGenesis
	return s.MovesPerDay * g * 10 / (bustTrip + g)
}

// ExpWithin is the experience the rival has and could buy with all its
// riches: how near the experience win it is, now that experience can
// be bought (brain/progress.go).
func ExpWithin(w *world.World) int {
	return w.Experience() + int(riches(w)/max(expCost(w), 1))
}
