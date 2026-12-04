// Package brain runs a rival's day: it logs in, works through an agenda
// of goals one step at a time, answers surprises with reflexes between
// steps, keeps to the day's budgets, and quits.
package brain

import (
	"context"
	"errors"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/driver"
)

// Budget bounds a day, so a rival can never loop or play forever.
type Budget struct {
	Turns    int // game turns to spend at most (0: all but a reserve)
	Actions  int // actions and sends at most
	Failures int // failed steps before giving up for the day
}

// reserve is the turns kept back, so the rival can always get home and
// quit.
const reserve = 2

// Outcome is how the day went.
type Outcome struct {
	Failures int
	Stopped  string // why the day ended
}

// Day plays the rival's day through to quitting.
func Day(ctx context.Context, r *agent.Rival, agenda []agent.Goal, b Budget) (Outcome, error) {
	var out Outcome
	if err := login(ctx, r); err != nil {
		return out, err
	}
	out.Stopped = play(ctx, r, agenda, b, &out)
	r.Logf("day over: %s", out.Stopped)
	return out, retire(ctx, r)
}

func play(ctx context.Context, r *agent.Rival, agenda []agent.Goal, b Budget, out *Outcome) string {
	for len(agenda) > 0 {
		switch {
		case b.Turns > 0 && r.W.TurnsUsed() >= b.Turns:
			return "turn budget spent"
		case r.W.Turns() >= 0 && r.W.Turns() <= reserve:
			return "out of turns"
		case b.Actions > 0 && r.D.Actions >= b.Actions:
			return "action budget spent"
		case b.Failures > 0 && out.Failures >= b.Failures:
			return "too many failures"
		case r.D.Exited():
			return "the game exited"
		}
		st, err := agenda[0].Step(ctx, r)
		if err != nil {
			out.Failures++
			if stop := reflex(ctx, r, agenda[0], err); stop != "" {
				return stop
			}
			continue
		}
		if st == agent.Done {
			agenda = agenda[1:]
		}
	}
	return "agenda done"
}

// reflex answers a failed step. It returns why the day must end, or "".
func reflex(ctx context.Context, r *agent.Rival, g agent.Goal, err error) string {
	r.Logf("%s: %v", g.Name(), err)
	var f *agent.Failed
	if !errors.As(err, &f) {
		return "error: " + err.Error() // the session itself failed
	}
	switch f.Done.Reason {
	case events.ReasonNoTurns:
		return "out of turns"
	case events.ReasonExited:
		return "the game exited"
	case events.ReasonBlocked:
		// Fighters stopped the ship. For now always the cautious answer.
		if _, err := r.Do(ctx, "retreat", nil); err != nil {
			r.Logf("retreat: %v", err)
		}
	case events.ReasonUnexpected, events.ReasonTimeout, events.ReasonWrongPrompt:
		if _, err := r.Do(ctx, "escape", nil); err != nil {
			r.Logf("escape: %v", err)
		}
	}
	return ""
}

func login(ctx context.Context, r *agent.Rival) error {
	if _, err := r.Do(ctx, "login", map[string]any{"ship": r.Ship}); err != nil {
		return err
	}
	if _, err := r.Do(ctx, "info", nil); err != nil { // the full status: turns, holds, credits
		return err
	}
	r.W.StartDay()
	return nil
}

// retire quits the game and waits for it to exit.
func retire(ctx context.Context, r *agent.Rival) error {
	if r.D.Exited() {
		return nil
	}
	if _, err := r.D.Do(ctx, "escape", nil); err != nil {
		return err
	}
	t, err := r.D.Send(ctx, "q", events.PromptCommand)
	if err != nil {
		return ignoreExit(err)
	}
	if t.Prompt.Kind == events.PromptYesNo {
		if _, err := r.D.Send(ctx, "y", events.PromptYesNo); err != nil {
			return ignoreExit(err)
		}
	}
	return r.D.Wait(ctx)
}

func ignoreExit(err error) error {
	if errors.Is(err, driver.ErrExited) {
		return nil
	}
	return err
}
