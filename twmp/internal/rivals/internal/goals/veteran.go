package goals

import (
	"time"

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
// race is the rival's, and it can reach the Emporium with a ship that
// carries torpedoes; and either its riches cover the whole gap (bought
// sooner, the money would only have earned less: a treasury pays 4% a
// night), or time presses (expDue) and it has a trip's worth. Busting
// is limited by turns: a merchant that waits for the whole price
// (money off, seasons: days 29-30) has too few days left to spend it.
func WantExperience(w *world.World, p agent.Persona) bool {
	if !ExpRace(w, p) || w.StarDock() == 0 || w.InPod() || genesisRoom(w) <= 0 ||
		w.Turns() <= turnsTo(w, w.StarDock())+knobs.K.BankTurns+10 {
		return false
	}
	if riches(w) >= buyCost(w)+working(w) {
		return true
	}
	return expDue(w) && riches(w) >= bustCost(w)*int64(genesisRoom(w))+working(w)
}

// expHold is the days an experience target must be held to win (the
// referee's default, victory.expHold): the gap must be bought that
// many days before the game ends.
const expHold = 1

// daysLeft is the game days left counting today, -1 if the game's
// length isn't known.
func daysLeft(w *world.World) int {
	t := w.Wins
	if t.Began.IsZero() {
		return -1
	}
	days := t.Days
	if days <= 0 {
		days = 30
	}
	return days - w.Age(t.Began.Format(time.DateOnly))
}

// bustDay is the experience a day of busting buys in the rival's ship
// (bustScore), or the seasons' measure (about 9,000) without one.
func bustDay(w *world.World) int {
	if s, ok := CurrentShip(w); ok && s.MaxGenesis > 0 {
		return bustScore(s) * bustExp / 10 // bustScore counts tenths
	}
	return 9000
}

// expDue says whether time presses on the purchase: starting tomorrow,
// the days left to buy in (less the hold) at a day's busting would not
// cover the gap (or what its riches buy of it) with ExpLate percent to
// spare. With 22,000 to buy at
// 9,600 a day (a StarMaster) it is due from day 27 of 30.
func expDue(w *world.World) bool {
	left := daysLeft(w)
	if left < 0 {
		return false
	}
	// What its riches can buy, if less than the gap: bought sooner, the
	// money only earns less (a treasury pays 4% a night).
	want := min(int64(expGap(w)), riches(w)/max(expCost(w), 1))
	tomorrow := max(left-expHold-1, 0)
	return int64(tomorrow)*int64(bustDay(w))*100 < want*int64(100+knobs.K.ExpLate)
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
	// Never the price of more than today's turns can bust: what is
	// left aboard overnight is a pirate's loot.
	today := int64(max(w.Turns()*10/bustTurns10, loops)) * bustCost(w)
	all = min(all, today+working(w)-w.Wealth(), w.Treasuries())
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

// bustTurns10 is the turns a bust takes, trips included, in tenths
// (seasons: about 2.5).
const bustTurns10 = 25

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

// exposed says whether the rival's own standing makes it the hunters'
// prey: it races for experience and its listing is close to the
// target, as world.Contender judges others.
func exposed(w *world.World, p agent.Persona) bool {
	return knobs.K.LeaderHunt > 0 && trader(w, p) && w.Wins.Experience > 0 &&
		w.Experience()*100 >= w.Wins.Experience*knobs.K.LeaderNear
}
