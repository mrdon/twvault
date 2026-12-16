package ending

// Facts is everything an ending shows, taken from the game at its result.
type Facts struct {
	V       int      `json:"v"`       // format version: 1
	Game    string   `json:"game"`    // the game's name
	Day     int      `json:"day"`     // the day number of the result
	Days    int      `json:"days"`    // the game's length; 0: no end date
	How     string   `json:"how"`     // "won" or "end_date" (settled: who finished ahead)
	Winner  string   `json:"winner"`  // the winner's trader name; "" when nobody finished ahead
	Rival   bool     `json:"rival"`   // the winner is a computer rival
	Target  Target   `json:"target"`  // the win (for end_date: the leader's best win)
	Traders []Trader `json:"traders"` // every trader, in final order: the winner first
}

// Target is the win, as the ending words it.
type Target struct {
	Win      string `json:"win"`             // "area", "bases", "capitals", "money", "experience", "time"
	Label    string `json:"label"`           // "Planet bases"
	Desc     string `json:"desc"`            // "3 planets with level 4 citadels"
	Hold     string `json:"hold"`            // "held 2 days", "held 1 day", or "at a census"
	Amount   int64  `json:"amount"`          // the target's number (credits, points, planets, percent)
	Level    int    `json:"level,omitempty"` // bases: citadel level
	Each     int    `json:"each,omitempty"`  // area: fighters in each sector
	HoldDays int    `json:"hold_days,omitempty"`
}

// Trader is one trader's finish.
type Trader struct {
	Name       string   `json:"name"`
	Rival      bool     `json:"rival,omitempty"`
	Alignment  int      `json:"alignment"` // 1.03d's: 0 or more good, below 0 evil
	Ship       string   `json:"ship"`      // ship class name, "" unknown
	Rank       string   `json:"rank"`      // title, as the game shows it
	Credits    int64    `json:"credits"`   // aboard
	Bank       int64    `json:"bank"`
	Treasuries int64    `json:"treasuries"` // their planets' citadel treasuries
	Experience int64    `json:"experience"`
	Planets    int      `json:"planets"`
	Bases      []string `json:"bases,omitempty"`   // names of their planets with the highest citadels, highest first (at most 3)
	Sectors    int      `json:"sectors,omitempty"` // sectors their fighters guard (area)
	Win        string   `json:"win"`               // their best win's ID
	WinLabel   string   `json:"win_label"`
	Pct        int      `json:"pct"`  // 0-100 toward it (the winner of a "won" result: 100)
	Note       string   `json:"note"` // "4 planets, one at citadel level 4: 78% of the way"
	// Score is their score at the result (twmp/internal/victory's
	// score.go); 0 in facts from before scores.
	Score int64 `json:"score,omitempty"`
}

// wealth is everything the trader has: aboard, banked and in treasuries.
func (t *Trader) wealth() int64 { return t.Credits + t.Bank + t.Treasuries }

// find is the trader named, or nil.
func (f *Facts) find(name string) *Trader {
	if name == "" {
		return nil
	}
	for i := range f.Traders {
		if f.Traders[i].Name == name {
			return &f.Traders[i]
		}
	}
	return nil
}

// winner is the winning trader; nil when nobody finished ahead. A
// winner missing from Traders is taken to be the first, who should be.
func (f *Facts) winner() *Trader {
	if f.Winner == "" {
		return nil
	}
	if w := f.find(f.Winner); w != nil {
		return w
	}
	if len(f.Traders) > 0 {
		return &f.Traders[0]
	}
	return &Trader{Name: f.Winner, Rival: f.Rival}
}

// place is the trader's 1-based place in the final order; 0: absent.
func (f *Facts) place(name string) int {
	for i := range f.Traders {
		if f.Traders[i].Name == name {
			return i + 1
		}
	}
	return 0
}

// settled is a result reached at the end date, not by a win.
func (f *Facts) settled() bool { return f.How == "end_date" }

// dayOf is "27 of 30", or "27" for a game with no end date.
func (f *Facts) dayOf() string {
	if f.Days <= 0 {
		return itoa(f.Day)
	}
	return itoa(f.Day) + " of " + itoa(f.Days)
}
