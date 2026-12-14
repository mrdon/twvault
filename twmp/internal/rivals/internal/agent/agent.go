// Package agent is what goals and the brain share: a rival in play (its
// driver, beliefs, random source and log) and the Goal interface. It
// sits between the driver and world below and the goals and brain
// above, so neither of those imports the other.
package agent

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/driver"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Rival is one rival playing its day.
type Rival struct {
	Name string // its trader name (the caller's name)
	Ship string // the name it gives a new ship
	P    Persona
	// Focus is what today is about, chosen at login by the Strategist
	// (brain/strategist.go); goals lean their numbers by it. Empty
	// until chosen.
	Focus Focus
	D     *driver.Driver
	W     *world.World
	// Rand is seeded per rival, universe and day, so the same day
	// decides the same way.
	Rand *rand.Rand
	// Plan is the Strategist's seeded source, apart from Rand, so a
	// change to a goal's draws never changes the day's focus or the
	// other way round. Nil: Rand.
	Plan *rand.Rand
	// Today is the day's plan so far, the brain's own (brain/today.go):
	// kept at a slice's end for the next slice of the same day.
	Today any
	Logf  func(format string, args ...any)
}

// Do runs a named action and turns a done that isn't ok into a
// *Failed error, so goals can return it as it is.
func (r *Rival) Do(ctx context.Context, action string, args map[string]any) (*events.Done, error) {
	if s, ok := args["sector"].(int); ok && action == "move" && s != r.W.Here && r.W.Unsafe(s) {
		// These sectors are where ships die: a goal that still aims at
		// one is refused here, never sent.
		d := &events.Done{Action: action, Reason: events.ReasonRefused,
			Error: fmt.Sprintf("sector %d is unsafe", s)}
		return d, &Failed{Done: d}
	}
	if s, ok := args["sector"].(int); ok && action == "move" && args["transwarp"] == nil {
		if ok, d, err := r.detour(ctx, s); ok {
			return d, err
		}
	}
	if s, ok := args["sector"].(int); ok && action == "move" && r.W.Avoids[s] && args["avoided"] == nil {
		// A sector the game avoids that got past the check above is one
		// the rival dared (a hunt, a way home): the move answers the
		// game's "Do you really want to warp there?" with yes rather
		// than ending avoided.
		args = maps.Clone(args)
		args["avoided"] = true
	}
	d, err := r.D.Do(ctx, action, args)
	if err != nil {
		return nil, err
	}
	if s, ok := args["sector"].(int); ok && action == "move" && !d.OK && d.Reason == events.ReasonNoRoute {
		// The game's plotter finds no way around the sectors it avoids,
		// but the rival may know one over warps it has seen: take its
		// first step, next door, which needs no plotter.
		if p := r.W.Path(func(n int) bool { return n == s }); len(p) > 1 {
			r.Logf("no course to %d: stepping to %d", s, p[0])
			return r.Do(ctx, "move", map[string]any{"sector": p[0]})
		}
	}
	if !d.OK {
		return d, &Failed{Done: d}
	}
	return d, nil
}

// NoRoute says whether err is a move the game found no way for.
func NoRoute(err error) bool {
	var f *Failed
	return errors.As(err, &f) && f.Done.Reason == events.ReasonNoRoute
}

// Failed is an action that ran and didn't do what was asked.
type Failed struct{ Done *events.Done }

func (f *Failed) Error() string {
	return fmt.Sprintf("%s: %s (%s)", f.Done.Action, f.Done.Reason, f.Done.Error)
}

// Status is where a goal stands after a step.
type Status int

const (
	Running Status = iota // call Step again
	Done                  // achieved, or nothing left worth doing
)

// Goal is something a rival works at, one action per Step, so the brain
// can check its reflexes and budgets in between.
type Goal interface {
	Name() string
	// Step does one action toward the goal. An error is a step that went
	// wrong; the brain's reflexes decide what happens next.
	Step(ctx context.Context, r *Rival) (Status, error)
}
