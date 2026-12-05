package rivals

import "github.com/mrdon/twvault/twmp/internal/rivals/internal/brain"

// SetPlanner scripts rivals' days in a test; the returned func restores
// the default.
func SetPlanner(f func(Day) brain.Planner) func() {
	old := planner
	planner = f
	return func() { planner = old }
}
