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
}
