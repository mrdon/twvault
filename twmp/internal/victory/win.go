package victory

import (
	"fmt"
	"slices"
)

// Win is a way to win, by the ID stored in a universe's rules, its
// progress and its bulletins.
type Win string

// Condition is one way to win: everything about it lives in its own file
// (money.go, bases.go, ...), and the rest of the package (checks, holds,
// warnings, settling, storage and the form) works for any of them. To
// add a win, add a file with its Win ID and a Condition, registered in
// the file's init; docs/victories.md says more.
type Condition interface {
	// ID is the win's stored ID.
	ID() Win
	// Label is its name as players see it: "Most money".
	Label() string
	// Unit is what a target's Amount counts, on the form: "Credits".
	Unit() string
	// Most is the largest Amount a creator may set: past it, a typo.
	Most() int64
	// Params are the win's own parameters besides Amount and Hold, for
	// the form.
	Params() []Param
	// Default is the target the form starts from at a pace.
	Default(p Pace) Target
	// On says whether a new game starts with the win on. One that
	// starts off is still on the form, its target filled in, for a
	// creator to switch on.
	On() bool
	// Check validates the target's own parameters (Params); Amount and
	// Hold are checked for every win.
	Check(t Target) error
	// Measure is a trader's progress toward t.
	Measure(t Target, s Standing) Progress
	// Reached is a trader's progress p toward t in words, for their
	// own eyes only: "2 of 3 planets with level 4 citadels".
	Reached(t Target, p Progress) string
	// Describe is the target in words, without its hold: "1,500,000
	// credits".
	Describe(t Target) string
	// Warn and Complete are the bulletins, in the Daily Log's voice,
	// when who passes WarnAt of t, and meets a t that must be held.
	// Neither may say where anything is.
	Warn(t Target, who string) string
	Complete(t Target, who string) string
}

// surger is a win that also tells everyone when a trader's value
// rises sharply in one game day (Check): a call to answer it before
// the target falls.
type surger interface {
	// SurgeAt is the rise in one game day that is told.
	SurgeAt(t Target) int64
	// Surge is the bulletin, in the Daily Log's voice; it may not say
	// where anything is.
	Surge(t Target, who string) string
}

// noter is a win with a soft note for the form on a target the
// creator may want to reconsider, "" for none. It never rejects one.
type noter interface {
	Note(t Target) string
}

// Param is one of a win's own parameters, on the form and in errors.
type Param struct {
	Key  string // the form field: "level" names level_bases
	Name string // in errors and beside the input: "citadel level"
	Aria string // the input's accessible name, after the win's label
	Min  int
	Max  int // shown on the form; 0: none (Check still limits it)
	Of   func(*Target) *int
}

type registered struct {
	place int
	c     Condition
}

var conditions []registered

// Wins are the wins built so far, in the order pages list them.
var Wins []Win

// register adds a win. place orders the wins on pages (and in
// Defaults), smallest first.
func register(place int, c Condition) {
	if _, ok := Lookup(c.ID()); ok {
		panic(fmt.Sprintf("victory: %s registered twice", c.ID()))
	}
	conditions = append(conditions, registered{place, c})
	slices.SortStableFunc(conditions, func(a, b registered) int { return a.place - b.place })
	Wins = Wins[:0]
	for _, r := range conditions {
		Wins = append(Wins, r.c.ID())
	}
}

// Lookup is the win with ID w.
func Lookup(w Win) (Condition, bool) {
	for _, r := range conditions {
		if r.c.ID() == w {
			return r.c, true
		}
	}
	return nil, false
}

// Label is the win's name as players see it.
func (w Win) Label() string {
	if w == Time {
		return TimeLabel
	}
	if c, ok := Lookup(w); ok {
		return c.Label()
	}
	return string(w)
}
