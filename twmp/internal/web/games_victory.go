package web

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/victory"
	"github.com/mrdon/twvault/twmp/internal/victory/referee"
)

// How a game is won, on the new-game form and the game page
// (docs/victories.md).

// victoryForm is the form's "How to win" section. For is the length and
// turns a day the numbers were filled in for: a number left as filled
// in follows a change of either, one the creator typed stays.
type victoryForm struct {
	Lengths []int
	Days    int
	For     string
	Rows    []winRow
}

// winRow is one win: on or off, and its parameters.
type winRow struct {
	Win    victory.Win
	Label  string
	Unit   string // what Amount counts
	On     bool
	Amount int64
	Level  int // bases only
	// Fighters is the fighters each guarded sector needs (area only).
	Fighters int
	Hold     int
}

func (r winRow) Bases() bool { return r.Win == victory.Bases }
func (r winRow) Area() bool  { return r.Win == victory.Area }

func turnsPerDay(v settings.Values) int { return v["turns_per_day"] }

// victoryFormFor fills the section from rules (nil: all off).
func victoryFormFor(r *victory.Rules, turns int) victoryForm {
	days := victory.DefaultLength
	if r != nil {
		days = r.Days
	}
	f := victoryForm{Lengths: victory.Lengths, Days: days, For: fmt.Sprintf("%d:%d", days, turns)}
	def := victory.Defaults(days, turns)
	for _, w := range victory.Wins {
		t, on := def.Target(w)
		if r != nil {
			if rt, ok := r.Target(w); ok {
				t = rt
			} else {
				on = false
			}
		}
		f.Rows = append(f.Rows, winRow{Win: w, Label: w.Label(), Unit: unit(w), On: on,
			Amount: t.Amount, Level: t.Level, Fighters: t.Fighters, Hold: t.Hold})
	}
	return f
}

func unit(w victory.Win) string {
	switch w {
	case victory.Money:
		return "Credits"
	case victory.Experience:
		return "Points"
	case victory.Bases:
		return "Planets"
	case victory.Area:
		return "% of sectors"
	}
	return ""
}

// victoryFromForm reads the section. A number still as it was filled in
// for the form's old length and turns takes the default for the new ones.
// A form without the section (older pages, scripts) makes a game with
// no wins or end date, as before wins.
func victoryFromForm(form url.Values, turns int) (*victory.Rules, string) {
	if !form.Has("length") {
		return nil, ""
	}
	days, err := strconv.Atoi(form.Get("length"))
	if err != nil {
		return nil, "Choose how long the game lasts."
	}
	var was victory.Rules
	var wasDays, wasTurns int
	if _, err := fmt.Sscanf(form.Get("targets_for"), "%d:%d", &wasDays, &wasTurns); err == nil {
		was = victory.Defaults(wasDays, wasTurns)
	}
	now := victory.Defaults(days, turns)
	r := &victory.Rules{Days: days}
	for _, w := range victory.Wins {
		if form.Get("win_"+string(w)) == "" {
			continue
		}
		old, _ := was.Target(w)
		def, _ := now.Target(w)
		t := victory.Target{Win: w}
		var bad string
		num := func(name string, oldV, defV int64, label string) int64 {
			s := strings.ReplaceAll(strings.TrimSpace(form.Get(name+"_"+string(w))), ",", "")
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				if bad == "" {
					bad = w.Label() + ": " + label + " needs a number."
				}
				return 0
			}
			if n == oldV && oldV != defV {
				return defV
			}
			return n
		}
		t.Amount = num("amount", old.Amount, def.Amount, strings.ToLower(unit(w)))
		t.Hold = int(num("hold", int64(old.Hold), int64(def.Hold), "days held"))
		switch w {
		case victory.Bases:
			t.Level = int(num("level", int64(old.Level), int64(def.Level), "citadel level"))
		case victory.Area:
			t.Fighters = int(num("fighters", int64(old.Fighters), int64(def.Fighters), "fighters"))
		}
		if bad != "" {
			return r, bad
		}
		r.Targets = append(r.Targets, t)
	}
	return r, ""
}

// gameVictory is the game page's section: the end date, what wins, and
// how it ended.
type gameVictory struct {
	EndsAt *time.Time
	Over   bool
	Wins   []string // "Most money: 2,000,000 credits"
	Result *referee.Result
}

func (s *Server) gameVictory(ctx context.Context, u *universes.Universe) *gameVictory {
	if u.Victory == nil {
		return nil
	}
	v := &gameVictory{EndsAt: u.EndsAt, Over: u.Over()}
	for _, t := range u.Victory.Targets {
		v.Wins = append(v.Wins, t.Win.Label()+": "+victory.Describe(t))
	}
	res, err := referee.GameResult(ctx, s.auth.Pool, u.ID)
	if err != nil {
		log.Error("twmp: game result", "universe", u.ID, "err", err)
	}
	v.Result = res
	return v
}
