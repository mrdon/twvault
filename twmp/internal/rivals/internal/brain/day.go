// Package brain runs a rival's day: it logs in, works through an agenda
// of goals one step at a time, answers surprises with reflexes between
// steps, keeps to the day's budgets, and quits.
package brain

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/driver"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
)

// Budget bounds a day, so a rival can never loop or play forever.
type Budget struct {
	Turns    int // game turns to spend at most (0: all but a reserve)
	Actions  int // actions and sends at most
	Failures int // failed steps before giving up for the day, not counting interruptions
}

// reserve is the turns kept back, so the rival can always get home and
// quit.
const reserve = 2

// Outcome is how the day went.
type Outcome struct {
	Failures int
	Stopped  string // why the day ended
	// LastFailure is the last failed step, "goal: error", so a day
	// that gave up can be diagnosed from the server's log.
	LastFailure string
}

// Planner picks the rival's next goal when the last is done, or nil
// when the day has nothing more worth doing.
type Planner func(r *agent.Rival) agent.Goal

// Day plays the rival's day through to quitting.
func Day(ctx context.Context, r *agent.Rival, next Planner, b Budget) (Outcome, error) {
	var out Outcome
	if err := login(ctx, r); err != nil {
		if days, ok := lockedOut(r, err); ok {
			// Destroyed earlier today (another slice of the same day):
			// the game keeps the trader out. A day to sit out, not a
			// failure.
			out.Stopped = fmt.Sprintf("destroyed, back in %s", days)
			r.Logf("day over: %s", out.Stopped)
			return out, nil
		}
		if !r.D.Exited() && !errors.Is(err, driver.ErrExited) {
			return out, err
		}
		// Destroyed at login (fighters or a hunter where the ship was
		// left): 1.03d throws the trader out until tomorrow. The day is
		// over, not failed; a game that crashed instead still fails
		// the day, by its exit (PlayDay).
		out.Stopped = "the game exited at login"
		r.Logf("day over: %s (%v)", out.Stopped, err)
		return out, nil
	}
	out.Stopped = play(ctx, r, next, b, &out)
	if t, ok := r.Today.(*today); ok {
		keep(r, t) // the day so far, for its next slice (today.go)
	}
	r.Logf("day over: %s; turns by goal %v, %d jumps", out.Stopped, r.W.TurnsBy, r.W.Jumps)
	// Quitting is a few keys; past quitTime something is stuck, and the
	// caller drops carrier instead (the game saves and exits).
	qctx, cancel := context.WithTimeout(ctx, quitTime)
	defer cancel()
	if err := retire(qctx, r); err != nil {
		return out, fmt.Errorf("quitting: %w", err)
	}
	return out, nil
}

// quitTime bounds quitting, in wall time: a backstop only.
const quitTime = 2 * time.Minute

func play(ctx context.Context, r *agent.Rival, next Planner, b Budget, out *Outcome) string {
	g := next(r)
	hard := 0 // failures that count against the budget
	for g != nil {
		switch {
		case b.Turns > 0 && r.W.TurnsUsed() >= b.Turns:
			return "turn budget spent"
		case r.W.Turns() >= 0 && r.W.Turns() <= reserve:
			return "out of turns"
		case b.Actions > 0 && r.D.Actions >= b.Actions:
			return "action budget spent"
		case b.Failures > 0 && hard >= b.Failures:
			return "too many failures"
		case r.D.Exited():
			return "the game exited"
		}
		relist(ctx, r)
		avoidDanger(ctx, r)
		before := r.W.Turns()
		st, err := g.Step(ctx, r)
		if spent := before - r.W.Turns(); spent > 0 {
			if r.W.TurnsBy == nil {
				r.W.TurnsBy = map[string]int{}
			}
			r.W.TurnsBy[g.Name()] += spent
		}
		if err != nil {
			out.Failures++
			out.LastFailure = g.Name() + ": " + err.Error()
			if !interrupted(err) {
				hard++
			}
			if stop := reflex(ctx, r, g, err); stop != "" {
				return stop
			}
			continue
		}
		if st == agent.Done {
			g = next(r)
		}
	}
	if r.W.Parked {
		return "parked" // the planner's last errand: a good day's end
	}
	if r.W.Estate.Resting {
		return "resting" // a short day by choice (builder.go)
	}
	return "agenda done"
}

// interrupted says whether a step failed only because the game got in
// the way: a Ferrengi stopping the autopilot or hailing, fighters in the
// way. On a busy route that happens many times a day; the reflexes
// answer it and the goal goes on, so it doesn't count toward giving up
// (turns and actions still bound the day).
func interrupted(err error) bool {
	var f *agent.Failed
	if !errors.As(err, &f) {
		return false
	}
	switch f.Done.Reason {
	case events.ReasonStopped, events.ReasonBlocked:
		return true
	}
	return false
}

// reflex answers a failed step. It returns why the day must end, or "".
func reflex(ctx context.Context, r *agent.Rival, g agent.Goal, err error) string {
	r.Logf("%s: %v", g.Name(), err)
	var f *agent.Failed
	if errors.Is(err, driver.ErrExited) {
		return "the game exited" // destroyed mid-step: thrown out for the day
	}
	if !errors.As(err, &f) {
		return "error: " + err.Error() // the session itself failed
	}
	switch f.Done.Reason {
	case events.ReasonNoTurns:
		return "out of turns"
	case events.ReasonExited:
		return "the game exited"
	case events.ReasonUnexpected, events.ReasonTimeout, events.ReasonWrongPrompt:
		if !atEncounter(r) {
			unstick(ctx, r)
		}
	case events.ReasonBlocked:
		// Escape ends blocked at an encounter it may not have seen
		// begin (a hail waiting at login comes with no event): left
		// there, every step would end so.
		if !atEncounter(r) && r.D.Prompt() != events.PromptCommand && !r.D.Exited() {
			unstick(ctx, r)
		}
	}
	if b, ok := g.(*breakout); ok && atEncounter(r) {
		b.force(ctx, r) // walled in: this wall is worth what breach keeps back
	}
	if atEncounter(r) {
		settle(ctx, r)
	}
	return ""
}

// atEncounter says whether the game waits at an encounter: fighters
// that stopped the ship, or a ship's hail.
func atEncounter(r *agent.Rival) bool {
	e := r.W.Encounter
	return e != nil && e.Seq == r.D.Seq && !r.D.Exited()
}

// unstick gets back to the command prompt from wherever the game waits.
// Escape can't leave a ship's hail, and a hail doesn't always come with
// an encounter event (one waiting at login), so when escape fails the
// rival answers a hail as settle would, or else retreats from fighters:
// surrender types nothing unless a ship is hailing.
func unstick(ctx context.Context, r *agent.Rival) {
	_, err := r.Do(ctx, "escape", nil)
	if err == nil {
		return
	}
	r.Logf("escape: %v", err)
	if r.D.Prompt() == events.PromptMenu && !atEncounter(r) {
		// A menu with no encounter is the autopilot asking whether to
		// stop in a sector, which a move (seen twice in 15 warlord
		// seasons, on courses through toll fighters: a stale course,
		// which move now plots afresh) can answer "no" to without
		// end: yes stops it here, at the command prompt.
		if t, err := r.D.Send(ctx, "y", events.PromptMenu); err == nil && t.Prompt.Kind == events.PromptCommand {
			r.Logf("unstick: stopped the autopilot in %d", r.W.Here)
			return
		}
	}
	answers := []string{"surrender", "retreat"} // retreat: fighters, not a hail
	if e := r.W.Encounter; fleeable(r) && e != nil && e.Kind == "ship" && !r.W.Fled[e.Who] {
		answers = answers[1:]
		r.W.Flee(e.Who)
	}
	for _, a := range answers {
		if d, err := r.Do(ctx, a, nil); err == nil {
			r.Logf("%s: now in %v", a, deref(d.Sector))
			return
		}
	}
}

// settle answers an encounter: back off from fighters, or answer a
// hailing ship (a Ferrengi) by hailAnswer (ferrengi.go): destroy it when
// one attack surely does, flee when the shields take it and surrender
// would cost holds, else surrender. One fled from follows and hails
// again: it is fled once a day.
func settle(ctx context.Context, r *agent.Rival) {
	if breach(ctx, r) {
		return
	}
	answer := "retreat"
	var args map[string]any
	if e := r.W.Encounter; e.Kind == "ship" {
		switch answer = hailAnswer(r); answer {
		case "retreat":
			r.W.Flee(e.Who)
		case "attack":
			args = map[string]any{"fighters": "max"}
		}
	}
	before := r.W.Status
	d, err := r.Do(ctx, answer, args)
	if err != nil {
		r.Logf("%s: %v", answer, err)
		return
	}
	r.Logf("%s: now in %v", answer, deref(d.Sector))
	if r.W.Encounter.Kind == "ship" {
		// What the answer cost, for tuning FleeMargin and FerrengiFight.
		if _, err := r.Do(ctx, "info", nil); err == nil {
			a := r.W.Status
			r.Logf("%s cost: theirs %d shields %v->%v fighters %v->%v holds %v->%v cargo %d->%d credits %v->%v experience %v->%v wrecked %v",
				answer, theirFighters(r), deref(before.Shields), deref(a.Shields), deref(before.Fighters), deref(a.Fighters),
				deref(before.Holds), deref(a.Holds), cargo(before), cargo(a), deref(before.Credits), deref(a.Credits),
				deref(before.Experience), deref(a.Experience), r.W.Wrecked)
		}
	}
}

func login(ctx context.Context, r *agent.Rival) error {
	r.W.HeedScars = goals.HeedsScars(r.P) // before any notice of the night's losses
	if _, err := r.Do(ctx, "login", map[string]any{"ship": r.Ship}); err != nil {
		return err
	}
	if atEncounter(r) { // a Ferrengi waiting where the ship was left
		settle(ctx, r)
	}
	if r.D.Prompt() == events.PromptPlanet {
		// It slept in its citadel (goals/remain.go) and wakes on the
		// planet: the day's work starts in space, with the fighters it
		// left on guard.
		if n := r.W.Estate.BedFighters; n > 0 {
			r.W.Estate.BedFighters = 0
			if _, err := r.Do(ctx, "planet", map[string]any{"take": map[string]any{"fighters": n}}); err != nil {
				r.Logf("taking back %d fighters: %v", n, err)
			}
		}
		if _, err := r.Do(ctx, "liftoff", nil); err != nil {
			r.Logf("liftoff: %v", err)
			if atEncounter(r) { // fighters left in the sector overnight
				settle(ctx, r)
			}
		}
	}
	// The full status: turns, holds, credits. A Ferrengi met on waking
	// (lifting off from a citadel) follows a ship that flees and hails
	// again, so the answer may take more than one go.
	for i := 0; ; i++ {
		_, err := r.Do(ctx, "info", nil)
		if err == nil {
			break
		}
		if i == 2 {
			return err
		}
		unstick(ctx, r)
	}
	// The game status: where the StarDock is, if the sysop shows it.
	if _, err := r.Do(ctx, "game_status", nil); err != nil {
		r.Logf("game_status: %v", err)
	}
	// The rankings, daily for a rival that may hunt the experience
	// leader or spoil its race (spoiler.go): a trend needs a listing
	// every day (world/standing.go). They cost no turns.
	if (goals.HuntsLeaders(r.P) || maySpoil(r)) && r.W.Wins.Experience > 0 {
		if _, err := r.Do(ctx, "rankings", nil); err != nil {
			r.Logf("rankings: %v", err)
		}
	}
	// The sectors the game's course plotter avoids: where the ship was
	// destroyed, and danger the rival told it about.
	if _, err := r.Do(ctx, "avoid", nil); err != nil {
		r.Logf("avoid: %v", err)
	}
	forgive(ctx, r)
	// Last night's mail may say someone found a base (goals/abandon.go).
	for _, pl := range goals.AbandonFound(r.W, r.P) {
		r.Logf("estate: abandoning %s in %d (citadel %d, %dk colonists, treasury %d): %s",
			pl.Name, pl.Sector, pl.Citadel, pl.Population(), pl.Treasury, pl.Why)
	}
	r.W.StartDay()
	return nil
}

// forgive drops danger from guards seen long enough ago (world.Forgive)
// and has the game's plotter stop avoiding them too. The game can only
// clear its whole list, so the rest (where ships died, and danger
// still fresh) is avoided again.
func forgive(ctx context.Context, r *agent.Rival) {
	gone := r.W.Forgive()
	if len(gone) == 0 {
		return
	}
	r.Logf("forgiving guarded sectors %v: guards seldom stay", gone)
	listed := false
	for _, s := range gone {
		listed = listed || r.W.Avoids[s]
	}
	if !listed {
		return
	}
	keep := r.W.AvoidList()
	if _, err := r.Do(ctx, "avoid", map[string]any{"clear": true}); err != nil {
		r.Logf("avoid clear: %v", err)
		return
	}
	for _, s := range keep {
		if !slices.Contains(gone, s) {
			if _, err := r.Do(ctx, "avoid", map[string]any{"sector": s}); err != nil {
				r.Logf("avoid %d: %v", s, err)
			}
		}
	}
}

// relist rereads the game's avoids after the ship was destroyed: the
// game now avoids the sector that did it, and a rival that didn't know
// would warp its escape pod straight back in if it dared the sector
// (agent.Do answers the game's "Do you really want to warp there?"
// with yes for one).
func relist(ctx context.Context, r *agent.Rival) {
	if !r.W.Wrecked || r.D.Exited() {
		return
	}
	r.W.Wrecked = false
	if _, err := r.Do(ctx, "avoid", nil); err != nil {
		r.Logf("avoid: %v", err)
	}
	if _, err := r.Do(ctx, "info", nil); err != nil { // now an escape pod: its holds and gear
		r.Logf("info: %v", err)
	}
	r.Logf("ship destroyed: the game avoids %v", r.W.AvoidList())
}

// avoidDanger has the game's course plotter avoid sectors the rival has
// seen mines or others' fighters in, so its autopilot routes around
// them as the rival's own paths do.
func avoidDanger(ctx context.Context, r *agent.Rival) {
	for _, s := range r.W.SectorIDs() {
		if !r.W.Danger[s] || r.W.Avoids[s] || s == r.W.Here {
			continue
		}
		if _, err := r.Do(ctx, "avoid", map[string]any{"sector": s}); err != nil {
			r.Logf("avoid %d: %v", s, err)
			if r.W.Avoids == nil {
				r.W.Avoids = map[int]bool{}
			}
			r.W.Avoids[s] = true // don't ask again today
		} else {
			r.Logf("avoiding %d", s)
		}
	}
}

// retire quits the game and waits for it to exit.
func retire(ctx context.Context, r *agent.Rival) error {
	if r.D.Exited() {
		return nil
	}
	if !r.W.Cloaked && goals.CloakTonight(r.W, r.P) {
		// The day ran out before it parked (a steal or a hunt took the
		// last turns): the cloak hides the ship wherever it is.
		r.W.Cloaked = true
		r.Logf("quit: cloaking in %d, %d credits aboard", r.W.Here, goals.AtRisk(r.W))
	}
	// A Ferrengi fled from can hail again at once, and q typed at its
	// hail would wait for a command prompt that never comes.
	for i := 0; ; i++ {
		if atEncounter(r) {
			settle(ctx, r)
		}
		d, err := r.D.Do(ctx, "escape", nil)
		if err != nil {
			return ignoreExit(err)
		}
		if d.OK {
			break
		}
		if i == 2 {
			return fmt.Errorf("escape: %s", d.Error)
		}
		unstick(ctx, r)
	}
	t, err := r.D.Send(ctx, "q", events.PromptCommand)
	if err != nil {
		return ignoreExit(err)
	}
	if t.Prompt.Kind == events.PromptYesNo {
		if t, err = r.D.Send(ctx, "y", events.PromptYesNo); err != nil {
			return ignoreExit(err)
		}
		// A ship with a cloak aboard is asked once more whether to
		// engage it (one night, then it is used up); park.go decided.
		if t.Prompt.Kind == events.PromptYesNo {
			answer := "n"
			if r.W.Cloaked {
				answer = "y"
			}
			if _, err := r.D.Send(ctx, answer, events.PromptYesNo); err != nil {
				return ignoreExit(err)
			}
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

func cargo(s events.Status) int {
	if s.Cargo == nil {
		return -1
	}
	return s.Cargo.FuelOre + s.Cargo.Organics + s.Cargo.Equipment
}

func deref[T any](p *T) any {
	if p == nil {
		return "?"
	}
	return *p
}
