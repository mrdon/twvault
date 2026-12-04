// Package agent is what goals and the brain share: a rival in play (its
// driver, beliefs, random source and log) and the Goal interface. It
// sits between the driver and world below and the goals and brain
// above, so neither of those imports the other.
package agent

import (
	"context"
	"fmt"
	"math/rand/v2"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/driver"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Rival is one rival playing its day.
type Rival struct {
	Name string // its trader name (the caller's name)
	Ship string // the name it gives a new ship
	D    *driver.Driver
	W    *world.World
	// Rand is seeded per rival, universe and day, so the same day
	// decides the same way.
	Rand *rand.Rand
	Logf func(format string, args ...any)
}

// Do runs a named action and turns a done that isn't ok into a
// *Failed error, so goals can return it as it is.
func (r *Rival) Do(ctx context.Context, action string, args map[string]any) (*events.Done, error) {
	d, err := r.D.Do(ctx, action, args)
	if err != nil {
		return nil, err
	}
	if !d.OK {
		return d, &Failed{Done: d}
	}
	return d, nil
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
