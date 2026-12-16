package victory

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// The new-game form's "How to win" section, for any registered win:
// web renders the rows and hands back what was posted.

// Form is the section. For is the length and turns a day the numbers
// were filled in for: a number left as filled in follows a change of
// either, one the creator typed stays.
type Form struct {
	Lengths []int
	Days    int
	// Time is the Time win's row (Rules.Timed): on, the game ends after
	// Days and the highest score wins; off, it has no end date.
	Time TimeRow
	For  string
	Rows []FormRow
}

// TimeRow is the Time win on the form: on or off, nothing to tune but
// the game's length.
type TimeRow struct {
	Name  string // the form field
	Label string
	On    bool
}

// FormRow is one win: on or off, and its numbers.
type FormRow struct {
	Win    Win
	Label  string
	On     bool
	Amount Input
	Unit   string  // what Amount counts
	Params []Input // the win's own parameters
	Hold   Input
	// Note is a soft note on the target as filled in, "" for none.
	Note string
}

// Input is one number on the form.
type Input struct {
	Name  string // the form field: "amount_money"
	Value int64
	Min   int
	Max   int    // 0: no maximum on the form
	Aria  string // its accessible name
	Unit  string // shown after it ("citadel level"); Amount's is the row's
}

// FormFor fills the section from rules (nil: the defaults) for a game
// of turnsPerDay. A win that is off still shows its default target, so
// switching it on needs nothing more.
func FormFor(r *Rules, turnsPerDay int) Form {
	days, timed := DefaultLength, true
	if r != nil {
		days, timed = r.Days, r.Timed()
	}
	f := Form{Lengths: Lengths, Days: days, For: fmt.Sprintf("%d:%d", days, turnsPerDay),
		Time: TimeRow{Name: field("win", Time), Label: TimeLabel, On: timed}}
	def := Suggested(days, turnsPerDay)
	for _, w := range Wins {
		c, _ := Lookup(w)
		t, _ := def.Target(w)
		on := c.On()
		if r != nil {
			var rt Target
			if rt, on = r.Target(w); on {
				t = rt
			}
		}
		row := FormRow{Win: w, Label: c.Label(), On: on, Unit: c.Unit(),
			Amount: Input{Name: field("amount", w), Value: t.Amount, Min: 1, Aria: c.Label() + ": " + c.Unit()},
			Hold:   Input{Name: field("hold", w), Value: int64(t.Hold), Aria: c.Label() + ": days held"}}
		if n, ok := c.(noter); ok && on {
			row.Note = n.Note(t)
		}
		for _, p := range c.Params() {
			row.Params = append(row.Params, Input{Name: field(p.Key, w), Value: int64(*p.Of(&t)),
				Min: p.Min, Max: p.Max, Aria: c.Label() + ": " + p.Aria, Unit: p.Name})
		}
		f.Rows = append(f.Rows, row)
	}
	return f
}

func field(key string, w Win) string { return key + "_" + string(w) }

// ParseForm reads the section for a game of turnsPerDay, returning the
// rules and, if a number is missing, what to tell the creator; the
// rules are checked later, with the rest of the game (Rules.Check). A
// number still as it was filled in for the form's old length and turns
// takes the default for the new ones. A form without the section (older
// pages, scripts) makes a game with no wins or end date, as before wins.
func ParseForm(form url.Values, turnsPerDay int) (*Rules, string) {
	if !form.Has("length") {
		return nil, ""
	}
	days, err := strconv.Atoi(form.Get("length"))
	if err != nil {
		return nil, "Choose how long the game lasts."
	}
	var was Rules
	var wasDays, wasTurns int
	if _, err := fmt.Sscanf(form.Get("targets_for"), "%d:%d", &wasDays, &wasTurns); err == nil {
		was = Suggested(wasDays, wasTurns)
	}
	now := Suggested(days, turnsPerDay)
	r := &Rules{Days: days, Endless: form.Get(field("win", Time)) == ""}
	for _, w := range Wins {
		if form.Get(field("win", w)) == "" {
			continue
		}
		c, _ := Lookup(w)
		old, _ := was.Target(w)
		def, _ := now.Target(w)
		t := Target{Win: w}
		var bad string
		num := func(key string, oldV, defV int64, label string) int64 {
			s := strings.ReplaceAll(strings.TrimSpace(form.Get(field(key, w))), ",", "")
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				if bad == "" {
					bad = c.Label() + ": " + label + " needs a number."
				}
				return 0
			}
			if n == oldV && oldV != defV {
				return defV
			}
			return n
		}
		t.Amount = num("amount", old.Amount, def.Amount, strings.ToLower(c.Unit()))
		t.Hold = int(num("hold", int64(old.Hold), int64(def.Hold), "days held"))
		for _, p := range c.Params() {
			*p.Of(&t) = int(num(p.Key, int64(*p.Of(&old)), int64(*p.Of(&def)), p.Name))
		}
		if bad != "" {
			return r, bad
		}
		r.Targets = append(r.Targets, t)
	}
	return r, ""
}
