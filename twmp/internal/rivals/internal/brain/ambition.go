package brain

import (
	"time"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// The ambition layer (victories.md): above the daily focus, the win a
// rival reaches for. It starts as the persona's day-one draw, and every
// knobs.K.AmbitionDays it is reconsidered from the flavors and the
// rival's own state. It changes only when another clearly wins: the
// current one gets knobs.K.AmbitionHold for the commitment, and the
// other must beat that by knobs.K.AmbitionMargin percent (Civ V's
// commitment, so it doesn't flip-flop). A stubborn rival never changes.
// For now an ambition only tilts the focus scores and shows in the log;
// nothing checks a win.

// Reconsider settles today's ambition in the rival's memory, and logs
// it.
func Reconsider(r *agent.Rival) {
	w := r.W
	today := w.Date.Format(time.DateOnly)
	if w.Ambition == "" {
		w.Ambition, w.AmbitionDate = string(r.P.Ambition), today
		r.Logf("ambition %s, from day one: %s", w.Ambition, scoresText(r.P.AmbitionScores(nil), w.Ambition))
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
	for _, o := range agent.Ranked(opts) {
		if o.Name == w.Ambition {
			break // nothing scores above the current one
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
