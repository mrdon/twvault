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
// rival's game: a trader at heart (no builder), a thief, or a hunter
// whose ambition is experience, with no ambition for area, bases or
// capitals.
//
// Thieves and pirates bust for experience as merchants do: at day 30 of
// mixed seasons a thief kept 3.3-6.5M in its treasuries at 4,900
// experience and a pirate 1.7-4.9M at 9,700, about 6,000-9,000 points
// each that nobody spent. Busting is no cost to the evil path: -40
// alignment a planet (seasons: a merchant busted from 321 to -14,737
// and the StarDock still sold it torpedoes), and a thief only needs to
// be below -100 to steal, with more experience making each steal
// safer. A pirate's money buys its fighters first (arming, holds.go),
// so it busts only what is left over, and only when it races for
// experience: one after money has no use for it.
func trader(w *world.World, p agent.Persona) bool {
	switch agent.Ambition(w.Ambition) {
	case agent.AreaOfControl, agent.PlanetBases, agent.Capitals:
		return false
	}
	switch {
	case Builder(p):
		return false
	case p.Hunts():
		return agent.Ambition(w.Ambition) == agent.MostExperience
	case p.Evil():
		return true
	}
	return p.Trade >= 8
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

// expAim is the experience a racer buys up to: the target, and a kill's
// worth more when it knows of a hunter (hunted). A ship kill takes
// about a tenth of the victim's experience, so from target×10/9 one
// kill can't break the hold (26,000 needs 28,900), and hunters dig
// leaders out of their citadels. The
// buffer is bought only once the target is reached (WantExperience), so
// it never delays the win, and with money off what is left buys nothing
// else. Never past the game's cap, where a gain is dropped whole.
func expAim(w *world.World, p agent.Persona) int {
	t := w.Wins.Experience
	if t <= 0 || !hunted(w, p) {
		return max(t, 0) // nobody to take it: the target is enough
	}
	return max(t, min(t*10/9+bustExp, maxExperience-bustExp))
}

// aimGap is the experience still to buy to expAim, 0 if the win is off.
func aimGap(w *world.World, p agent.Persona) int {
	if w.Wins.Experience <= 0 || w.Status.Experience == nil {
		return 0
	}
	return max(0, expAim(w, p)-w.Experience())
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
	if knobs.K.BuyExperience == 0 || !trader(w, p) || aimGap(w, p) == 0 {
		return false
	}
	if w.Wins.Money <= 0 {
		return true
	}
	if buyCost(w) >= w.Wins.Money {
		return false // dearer than the money target: never sooner
	}
	// Both wins wait on the same riches, so compare the days: money is
	// won the day riches reach the target; experience the day they
	// reach the gap's price, plus the days of busting it and the hold.
	// Comparing prices alone chose experience whenever it was the
	// cheaper and nobody reached 12,000,000, though the busting and the
	// hold cost the experience race 2-4 days.
	//
	// Counting the start as expSoon does (the interest the rest of the
	// treasury earns while busting) was tried: money-on solo merchants
	// then switched to experience on day 27, and one ended at 24,650
	// with its money spent where money had won on day 30: busting days
	// trade less, and the day's draw earns no interest. So the whole
	// price is the measure; money has no hold, so a tie is money's.
	rate := max(bustDay(w), 1)
	busting := (expGap(w)+rate-1)/rate - 1 + expHold
	money, exp := richDays(w, w.Wins.Money), richDays(w, buyCost(w)+working(w))+busting
	// Near the end neither may come in time: the nearer is kept.
	// Switching late from a narrow money race to an experience race
	// that needs the hold won fewer seasons (seasons, money on: 3 of 5
	// won against 2 of 5).
	return exp < money
}

// richDays is the days until the rival's riches reach want, on its
// trading (the last pair's credits a turn, a day's turns) and its
// treasuries' interest, all it earns going to them: 0 if they have, 99
// if they never would within that.
func richDays(w *world.World, want int64) int {
	r, t := riches(w), w.Treasuries()
	turns := 300
	if w.TurnsAtLogin != nil && *w.TurnsAtLogin > 0 {
		turns = *w.TurnsAtLogin
	}
	trade := int64(max(w.TurnWorth, 0) * turns)
	for d := 0; d < 99; d++ {
		if r >= want {
			return d
		}
		interest := int64(float64(t) * world.TreasuryRate)
		r += trade + interest
		if len(w.Estate.Planets) > 0 {
			t += trade + interest
		}
	}
	return 99
}

// WantExperience says whether to buy experience now: the experience
// race is the rival's, and it can reach the Emporium with a ship that
// carries torpedoes; and either its riches cover the whole gap (bought
// sooner, the money would only have earned less: a treasury pays 4% a
// night), or they will by the time the gap is bust (expSoon), or time
// presses (expDue) and it has a trip's worth. Past the target it buys
// the kill buffer (expAim) with what is left. Busting is limited by
// turns: a merchant that waits for the whole price (money off, seasons:
// days 29-30) has too few days left to spend it.
func WantExperience(w *world.World, p agent.Persona) bool {
	if !canBust(w, p) {
		return false
	}
	trip := bustCost(w)*int64(genesisRoom(w)) + working(w)
	if expGap(w) == 0 {
		return riches(w) >= trip // the buffer, as far as the money goes
	}
	if riches(w) >= buyCost(w)+working(w) || expSoon(w) {
		return true
	}
	if expDue(w) && riches(w) >= trip {
		return true
	}
	// Early, under threat, it keeps the price of a ship: a merchant
	// that converted everything and was then destroyed flew an escape
	// pod for the last 8 days, earning 3,000 a day.
	return expThreat(w, p) && riches(w) >= trip+int64(knobs.K.ExpKeep)
}

// expThreat says whether the rival should convert its riches now for
// fear of a hunter. A pirate that digs a trader out takes its whole
// treasury (seasons, merchant and pirate: 4.0M on day 21 and 6.7M on
// day 26 from level 3 planets, which left the merchants at 5,000
// experience), where a kill costs a tenth of its experience. Converted
// early, the money earns no more interest (4% a night): the price of
// keeping it. So it converts once it knows of a hunter (hunted) and has
// knobs.K.ExpThreat, and once a treasury of its was emptied, whatever
// it has (the raider may be unnamed, so not a hunter it knows).
//
// Once begun it converts down to a trip's worth, not to ExpThreat: a
// merchant that stopped at the line kept 2.7M in its treasury for a
// pirate to take. A trader's alignment falls below 0 only by busting
// (-40 a planet; trading raises it), so that is the sign it has begun;
// not a pirate's, which an outlaw keeps below 0 (outlaw.go).
//
// A thief never converts early for fear: its alignment is below 0
// from stealing, it counts itself hunted always (cloak.go), and what
// it keeps behind its citadel's fighters is safer than experience,
// which a kill takes a tenth of. No mixed season's pirate emptied a
// thief's treasury (it dug at one for days and evicted nobody), and
// converting early under a hunter left a mixed thief at 14,100 on day
// 30, where the base run's thief of that seed held riches worth 15,300
// in experience: the treasury's 4% a night. It converts as the end presses (expDue), or once robbed.
func expThreat(w *world.World, p agent.Persona) bool {
	if knobs.K.ExpThreat <= 0 {
		return false
	}
	if robbed(w) {
		return true
	}
	if p.Evil() {
		return false
	}
	begun := !p.Hunts() && w.Status.Alignment != nil && w.Alignment() < 0
	return hunted(w, p) && (begun || riches(w) >= int64(knobs.K.ExpThreat))
}

// robbed says whether one of the rival's treasuries was emptied lately
// (world.Planet.Robbed): a pirate that found it once comes back every
// other day (seasons: 0.2-0.5M a raid from day 12 on, the merchant
// ending at 5,000 experience), so what comes in is converted at once.
func robbed(w *world.World) bool {
	for _, pl := range w.Estate.Planets {
		if pl.Robbed != "" && w.Age(pl.Robbed) <= knobs.K.GrudgeDays {
			return true
		}
	}
	return false
}

// canBust says whether the rival races for experience and can make a
// trip of planet busts today.
func canBust(w *world.World, p agent.Persona) bool {
	return ExpRace(w, p) && w.StarDock() != 0 && !w.InPod() && genesisRoom(w) > 0 &&
		w.Turns() > turnsTo(w, w.StarDock())+knobs.K.BankTurns+10
}

// expSoon says whether starting today wins soonest: the days its ship
// needs to bust the gap, today first, and its riches by the last of
// them cover the price. What it draws each day is only that day's
// busts, so the rest of a treasury still earns its 4% a night (less a
// day's busts, so as not to count interest on money already spent).
// Interest was most of a merchant's late income (seasons: 370,000 of
// 550,000 a day at 9M), so waiting for the whole price lost days.
func expSoon(w *world.World) bool {
	rate := bustDay(w)
	if rate <= 0 {
		return false
	}
	days := (expGap(w) + rate - 1) / rate
	day := int64(rate) * expCost(w)
	rest := max(0, w.Treasuries()-day)
	later := int64(float64(rest) * world.TreasuryRate * float64(days-1))
	return riches(w)+later >= buyCost(w)+working(w)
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
	loops := min(genesisRoom(w), (aimGap(w, p)+bustExp-1)/bustExp)
	trip := int64(loops) * bustCost(w)
	short := w.Wealth() < trip+working(w)
	all := int64(aimGap(w, p))*expCost(w)*int64(100+knobs.K.ExpSpare)/100 + working(w) - w.Wealth()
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
