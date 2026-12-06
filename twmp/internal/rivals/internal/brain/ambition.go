package brain

import (
	"math/rand/v2"
	"slices"
	"time"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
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

// Reconsider settles today's ambition in the rival's memory, and logs
// it.
func Reconsider(r *agent.Rival) {
	w := r.W
	t := targets(w.Wins)
	today := w.Date.Format(time.DateOnly)
	if w.Ambition == "" {
		w.Ambition, w.AmbitionDate = string(r.P.Ambition), today
		opts := r.P.AmbitionScores(nil)
		if t.known() {
			t.weigh(w, opts)
			if a := agent.Ambition(w.Ambition); a != agent.NoAmbition && !t.on(a) {
				// Drawn for a win this game doesn't have: drawn again
				// among those it has. A contender stays one, as on
				// reconsidering: with money off in new games, merchants
				// that drew it otherwise fell to "just a trader".
				wins := slices.Clone(opts)
				for i := range wins {
					wins[i].Off = wins[i].Off || wins[i].Name == string(agent.NoAmbition)
				}
				w.Ambition = agent.Pick(wins, planRand(r)).Name
				if w.Ambition == "" {
					w.Ambition = string(agent.NoAmbition) // no win it can take
				}
				r.Logf("ambition %s is not a win in this game", r.P.Ambition)
			}
		}
		r.Logf("ambition %s, from day one: %s", w.Ambition, scoresText(opts, w.Ambition))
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
