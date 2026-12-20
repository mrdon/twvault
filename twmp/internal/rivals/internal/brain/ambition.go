package brain

import (
	"math/rand/v2"
	"slices"
	"time"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
)

// The ambition layer (victories.md): above the daily focus, the win a
// rival reaches for. It starts as the persona's day-one draw, and every
// knobs.K.AmbitionDays it is reconsidered from the flavors and the
// rival's own state. Where the rival knows the game's wins (world.Wins),
// each ambition's score is moved by its progress toward that win
// against the pace that takes it (progress.go), so a rival pursues the
// win it is best placed to take: in seasons a baron that drew area of
// control on day one kept it all season while its flavors and its
// planets both said bases. It changes only when another clearly wins:
// another must beat the current one by knobs.K.AmbitionHold or by
// knobs.K.AmbitionMargin percent, whichever is more (Civ V's
// commitment, so it doesn't flip-flop); "just a trader" holds by both.
// A stubborn rival never changes.
//
// A rival reaches only for wins its persona can work (fits): in seasons
// a baron and a thief drew area of control, built realms out of the
// warlord's sectors and never came near the win themselves. Stubborn
// is stubborn among those: an ambition it can't work is drawn again.

// Reconsider settles today's ambition in the rival's memory, and logs
// it; then whether the rival spoils today (spoiler.go).
func Reconsider(r *agent.Rival) {
	reconsider(r)
	spoil(r)
}

func reconsider(r *agent.Rival) {
	w := r.W
	t := targets(w.Wins)
	today := w.Date.Format(time.DateOnly)
	if w.Ambition == "" {
		w.Ambition, w.AmbitionDate = string(r.P.Ambition), today
		opts := r.P.AmbitionScores(nil)
		fit(r.P, opts)
		if t.known() {
			t.weigh(w, opts)
		}
		if a := agent.Ambition(w.Ambition); a != agent.NoAmbition && (t.known() && !t.on(a) || !fits(r.P, a)) {
			redraw(r, opts, "ambition %s is not a win in this game or one it can work", r.P.Ambition)
		} else if idle(r, t) {
			redraw(r, opts, "ambition none in a game with wins")
		}
		r.Logf("ambition %s, from day one: %s", w.Ambition, scoresText(opts, w.Ambition))
		return
	}
	if a := agent.Ambition(w.Ambition); a != agent.NoAmbition && (!fits(r.P, a) || t.known() && !t.on(a)) || idle(r, t) {
		// Remembered from before rivals kept to wins they can work, or
		// from before "none" was drawn again in games with wins, or a
		// win this game doesn't have (capitals, remembered from the
		// days scored games looked like games without wins).
		opts := r.P.AmbitionScores(w)
		fit(r.P, opts)
		if t.known() {
			t.weigh(w, opts)
		}
		w.AmbitionDate = today
		redraw(r, opts, "ambition %s is not one it can work or a win in this game, or none in a game with wins", a)
		r.Logf("ambition %s: %s", w.Ambition, scoresText(opts, w.Ambition))
		return
	}
	if w.Age(w.AmbitionDate) < knobs.K.AmbitionDays {
		return
	}
	w.AmbitionDate = today
	if r.P.Trait == agent.Stubborn {
		r.Logf("ambition %s: stubborn, never reconsidered", w.Ambition)
		return
	}
	opts := r.P.AmbitionScores(w)
	fit(r.P, opts)
	if t.known() && w.Ambition != string(agent.NoAmbition) {
		t.weigh(w, opts)
	}
	cur := 0
	for _, o := range opts {
		if o.Name == w.Ambition {
			cur = o.Score
		}
	}
	hold := knobs.K.AmbitionHold
	if w.Ambition == string(agent.NoAmbition) {
		// "Just a trader" is a temperament, not a plan waiting for
		// money: without this, every such merchant turned to most money
		// within a week of getting rich, and the cast was gone.
		hold *= 2
	}
	held := (cur + hold) * (100 + knobs.K.AmbitionMargin) / 100
	if w.Ambition != string(agent.NoAmbition) {
		// The hold or the margin, whichever is more, not both: on a
		// weak ambition the two came to twice its score, and in seasons
		// a baron's area of control (9) held off bases (18) all month,
		// never building the planets that would have shown it the way.
		held = max(cur+hold, cur*(100+knobs.K.AmbitionMargin)/100)
	}
	for _, o := range agent.Ranked(opts) {
		if o.Name == w.Ambition {
			break // nothing scores above the current one
		}
		if t.known() && o.Name == string(agent.NoAmbition) {
			// A contender that is behind on its win picks another win,
			// not a temperament: in seasons a warlord gave up its realm
			// for "just a trader" (unweighed, 9) on day 15.
			continue
		}
		if o.Score > held {
			r.Logf("ambition %s -> %s: %s beats %d (%d held); %s", w.Ambition, o.Name, o.Why, held, cur,
				agent.Brief(opts))
			w.Ambition = o.Name
			return
		}
	}
	r.Logf("ambition %s kept (%d, %d held): %s", w.Ambition, cur, held, agent.Brief(opts))
}

// idle says whether the rival holds "just a trader" in a game with a
// win it can work. In victory games (seasons, round 4) "none" kept 2
// mixed merchants, 2 thieves and 8 of 15 money-on merchants without a
// win plan all season, its doubled hold never beaten; a temperament is
// for games without wins, where nothing is raced.
func idle(r *agent.Rival, t targets) bool {
	if r.W.Ambition != string(agent.NoAmbition) || !t.known() {
		return false
	}
	for _, a := range agent.Ambitions {
		if a != agent.NoAmbition && t.on(a) && fits(r.P, a) {
			return true
		}
	}
	return false
}

// redraw picks the ambition again among opts, a win before "just a
// trader": a contender stays one, as on reconsidering (with money off in
// new games, merchants that drew it otherwise fell to "just a trader").
func redraw(r *agent.Rival, opts []agent.Option, format string, args ...any) {
	wins := slices.Clone(opts)
	for i := range wins {
		wins[i].Off = wins[i].Off || wins[i].Name == string(agent.NoAmbition)
	}
	r.W.Ambition = agent.Pick(wins, planRand(r)).Name
	if r.W.Ambition == "" {
		r.W.Ambition = string(agent.NoAmbition) // no win it can take
	}
	r.Logf(format, args...)
}

// fits says whether a persona can work ambition a with the goals rivals
// have, and if not, why. Area is worked by a realm (goals.Warlord), and
// only a rival with no other path builds one well: a hunter's fighters
// are its army, a builder's money goes to its planets, and a thief's
// day to its evil path; in seasons barons and thieves that drew area
// took the warlord's sectors (71 over 5 mixed seasons) and reached a
// fifth of the target. Bases are worked by a builder's estate
// (goals.Builder): a merchant that drew them only stopped racing for
// experience (goals/veteran.go), and a thief busts planets rather than
// keeps them. Experience is raced by a trader buying it with planet
// busts, a hunter by its kills and a thief by its busts; a builder or a
// warlord gains it only on the way. Money is raced by trading,
// stealing or looting, not by a builder, whose money goes into its
// planets. Capitals and "just a trader" suit anyone.
func fits(p agent.Persona, a agent.Ambition) bool { return unfit(p, a) == "" }

func unfit(p agent.Persona, a agent.Ambition) string {
	switch a {
	case agent.AreaOfControl:
		switch {
		case p.Hunts():
			return "a hunter"
		case goals.Builder(p):
			return "a builder"
		case p.Evil():
			return "a thief"
		}
	case agent.PlanetBases:
		switch {
		case !goals.Builder(p):
			return "not a builder"
		case p.Evil():
			return "a thief"
		}
	case agent.MostMoney:
		if goals.Builder(p) {
			return "a builder"
		}
	case agent.MostExperience:
		if !p.Hunts() && !p.Evil() && (p.Trade < traderFrom || goals.Builder(p)) {
			return "neither trader, hunter nor thief"
		}
	}
	return ""
}

// traderFrom is the Trade from which a rival races for experience by
// buying it (goals/veteran.go's trader).
const traderFrom = 8

// fit turns off the ambitions the persona can't work.
func fit(p agent.Persona, opts []agent.Option) {
	for i, o := range opts {
		if why := unfit(p, agent.Ambition(o.Name)); why != "" {
			opts[i].Score = 0
			opts[i].Why += "; not for " + why
		}
	}
}

// scoresText is the chosen ambition's reasons and the others' scores.
func scoresText(opts []agent.Option, chosen string) string {
	why := ""
	for _, o := range opts {
		if o.Name == chosen {
			why = o.Why
		}
	}
	return why + "; all: " + agent.Brief(opts)
}

// planRand is the Strategist's seeded source.
func planRand(r *agent.Rival) *rand.Rand {
	if r.Plan != nil {
		return r.Plan
	}
	return r.Rand
}
