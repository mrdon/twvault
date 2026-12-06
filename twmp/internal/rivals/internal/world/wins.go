package world

// Wins is what a game's rules ask for each win a rival can race for on
// its own (docs/victories.md). The rules are public: every player sees
// them on the game page, so a rival may plan by them. Zero is a win
// that is off, or a game whose rules the rival wasn't given.
type Wins struct {
	Money      int64 // credits, bank and treasuries
	Experience int
}
