package world

import "time"

// Wins is what a game's rules ask for each win a rival can race for on
// its own (docs/victories.md). The rules are public: every player sees
// them on the game page, so a rival may plan by them. Zero is a win
// that is off, or a game whose rules the rival wasn't given.
type Wins struct {
	Money        int64 // credits, bank and treasuries
	Experience   int
	Bases        int // planets with citadels of BaseLevel
	BaseLevel    int
	Area         int // percent of the universe's sectors held
	AreaFighters int // fighters in each
	// Sectors is the universe's size, Days the game's length (0: 30)
	// and Began its first day, all on the game's page: a rival weighs
	// its progress against the pace of each win by them
	// (brain/progress.go).
	Sectors int
	Days    int
	Began   time.Time
	// Score is the Time win: the highest score when the last day ends
	// wins (victory/score.go). Every part of the score is then worth
	// racing for, targets or not, and the end is real: work that
	// finishes after it scores nothing.
	Score bool
}

// DaysLeft is the game days after today in a scored game (Wins.Score);
// ok is false in a game without a real end.
func (w *World) DaysLeft() (left int, ok bool) {
	if !w.Wins.Score || w.Wins.Began.IsZero() {
		return 0, false
	}
	days := w.Wins.Days
	if days <= 0 {
		days = 30
	}
	day := w.Age(w.Wins.Began.Format(time.DateOnly)) + 1
	if day < 1 || day > 1<<10 {
		return 0, false
	}
	return max(0, days-day), true
}
