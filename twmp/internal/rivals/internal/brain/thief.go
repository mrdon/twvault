package brain

import (
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
)

// Thief is a steal-focus day of an Evil persona: a merchant's errands,
// then the evil path's next stage before trading (goals/evil.go), in
// the order veterans play it. A thief trades for money and a ship with
// holds first (any day's errands buy them); then, short of the
// experience it wants, it busts planets if it is impatient enough to
// pay for experience; with the experience but not the alignment, it
// kills colonists; once evil, it sell-steals for a share of the day's
// turns that grows with Villainy, and trades the rest. Each stage runs
// once a day at most.
func Thief() Planner { return thief(&today{}) }

func thief(t *today) Planner {
	d := &t.Thief
	return plan(t, func(r *agent.Rival) agent.Goal {
		w, p := r.W, r.P
		switch {
		case w.InPod():
			return nil
		case !d.Busted && goals.WantPlanetBust(w, p):
			d.Busted = true
			return &goals.PlanetBust{}
		case !d.Jettisoned && goals.WantJettison(w, p):
			d.Jettisoned = true
			return &goals.Jettison{}
		case !d.Stole && goals.CanSteal(w, p):
			d.Stole = true
			return &goals.SellSteal{Turns: goals.StealTurns(r)}
		}
		return nil
	})
}
