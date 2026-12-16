package assist

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// The game's public record for the model (TraderView.Victory and
// Rivals): what the game's pages show every member (the win rules, the
// day, the result, the rankings, the Daily Journal and the Daily Log's
// bulletins), joined with what the player's own session showed them of
// other traders. Never the referee's census: the player's progress is
// worked out here from their own state, as the referee would from the
// files, and other traders' only from what is public.
//
// No names reach the model: a trader's name is whatever its player
// typed. Each trader is a handle instead: "you", "rank N" by the latest
// rankings, or "trader A", "trader B"... for others, stable within one
// answer.

// GameRecord reads the game's public record now; the web app supplies
// it (Options.Game).
type GameRecord func(ctx context.Context) (GameFacts, error)

// GameFacts is the game's public record, as its pages show a member.
// Names here are for matching only and never passed on.
type GameFacts struct {
	Rules *victory.Rules // nil: a game without wins
	Day   int            // the game's day number (victory.DayNumber)
	Over  bool
	// Result is how the game ended, once it has.
	Result *GameResult
	// You is the name the player's trader plays under.
	You string
	// Rankings are the latest the game's page lists, at RankedAt.
	Rankings []events.Ranked
	RankedAt time.Time
	// Bulletins are the Daily Log's, newest first.
	Bulletins []GameBulletin
	// News is the game's Daily Journal, newest first.
	News []GameNews
	// Scores is the Score tab as the game page shows it: while live,
	// totals published daily, rounded (victory.PublicScores); nil
	// before any.
	Scores *victory.ScoreTable
}

// GameResult is how a game ended: Winner's name ("" for nobody), the
// win, and How ("won" or "end_date").
type GameResult struct {
	Winner, Win, How string
}

// GameBulletin is a Daily Log bulletin: Kind (victory's warn, complete,
// surge, won, settled), its Win, Who it is about when known, its Text
// (only to find Who in) and when it was told.
type GameBulletin struct {
	Kind, Win, Who, Text string
	At                   time.Time
}

// GameNews is a Daily Journal entry: Kind (docs/events.md news), Who
// it is about, and the game's date.
type GameNews struct {
	Kind, Who, Day string
}

// errNoRecord: the call has no game record (Options.Game).
var errNoRecord = errors.New("the game's record isn't available here")

// facts reads the game's record off the helper's goroutine (it reads
// the database), then hands it to f on the helper's.
func viewFacts[T any](ctx context.Context, v traderView, f func(*helper, GameFacts) T) (T, error) {
	var zero T
	rec, err := onHelper(ctx, v.h, func(h *helper) GameRecord { return h.opts.Game })
	if err != nil {
		return zero, err
	}
	if rec == nil {
		return zero, errNoRecord
	}
	g, err := rec(ctx)
	if err != nil {
		return zero, err
	}
	return onHelper(ctx, v.h, func(h *helper) T { return f(h, g) })
}

// KnownVictory is the game's win rules and the player's progress.
type KnownVictory struct {
	Day      int  `json:"day"`
	Days     int  `json:"days,omitempty"`
	DaysLeft *int `json:"days_left,omitempty"`
	Endless  bool `json:"endless,omitempty"`
	Over     bool `json:"over,omitempty"`
	// Result: who won (a handle), by which win, and how.
	Result *VictoryResult  `json:"result,omitempty"`
	Wins   []VictoryTarget `json:"wins"`
	// Scores is the game page's Score tab, by handle.
	Scores *KnownScores `json:"scores,omitempty"`
	Note   string       `json:"note,omitempty"`
}

// KnownScores is the game's public score table: as of Day, rounded to
// the nearest 100 while the game is live (Exact once it is over).
type KnownScores struct {
	Day     int          `json:"day"`
	Exact   bool         `json:"exact,omitempty"`
	Traders []KnownScore `json:"traders"`
}

// KnownScore is one trader's place and score, by handle.
type KnownScore struct {
	Who   string `json:"who"`
	Rank  int    `json:"rank"`
	Score int64  `json:"score"`
}

// VictoryResult is how the game ended.
type VictoryResult struct {
	Who string `json:"who,omitempty"`
	Win string `json:"win,omitempty"`
	How string `json:"how"`
}

// VictoryTarget is one win that is on, and the player's progress.
type VictoryTarget struct {
	Win      string `json:"win"`
	Target   string `json:"target"`
	Amount   int64  `json:"amount"`
	Level    int    `json:"citadel_level,omitempty"`
	Fighters int    `json:"fighters_each,omitempty"`
	// Sectors is the sectors the area win's percent comes to.
	Sectors int64 `json:"sectors_needed,omitempty"`
	Hold    int   `json:"hold_days,omitempty"`
	You     *Mine `json:"you,omitempty"`
}

// Mine is the player's own progress toward a win, from what their
// session showed them: Value in the win's unit, Share of the target
// (1 is met). From says what it was counted from.
type Mine struct {
	Value int64   `json:"value"`
	Share float64 `json:"share"`
	From  string  `json:"from"`
}

func (v traderView) Victory(ctx context.Context) (KnownVictory, error) {
	return viewFacts(ctx, v, (*helper).knownVictory)
}

func (h *helper) knownVictory(g GameFacts) KnownVictory {
	out := KnownVictory{Day: g.Day, Over: g.Over, Wins: []VictoryTarget{}}
	if g.Result != nil {
		hs := h.handles(g)
		out.Result = &VictoryResult{Who: hs.of(g.Result.Winner), Win: g.Result.Win, How: g.Result.How}
	}
	r := g.Rules
	if r == nil {
		out.Note = "This game has no wins: it plays on, ranked only by the game's own rankings."
		return out
	}
	out.Days, out.Endless = r.Days, r.Endless
	if !r.Endless {
		left := max(r.Days-g.Day, 0)
		out.DaysLeft = &left
		out.Note = "Days count only when someone plays. Time is on: if nobody wins first, the highest score when the last day ends wins; a tie goes to the most money."
	}
	if t := g.Scores; t != nil {
		hs := h.handles(g)
		ks := &KnownScores{Day: t.Day, Exact: t.Exact, Traders: []KnownScore{}}
		for _, row := range t.Rows {
			ks.Traders = append(ks.Traders, KnownScore{Who: hs.of(row.Name), Rank: row.Rank, Score: row.Score})
		}
		out.Scores = ks
	}
	for _, t := range r.Targets {
		vt := VictoryTarget{Win: string(t.Win), Target: victory.Describe(t), Amount: t.Amount, Level: t.Level,
			Fighters: t.Fighters, Hold: t.Hold}
		if t.Win == victory.Area {
			vt.Sectors = int64(math.Ceil(float64(t.Amount) * victory.Sectors / 100))
		}
		vt.You = h.mine(t)
		out.Wins = append(out.Wins, vt)
	}
	return out
}

// mine is the player's progress toward t, measured as the referee
// does (victory.Measure) on a standing built from their own status,
// bank, planets and fighters; nil when their status never showed what
// the win counts.
func (h *helper) mine(t victory.Target) *Mine {
	s := h.self.Status
	st := victory.Standing{Sectors: victory.Sectors, Bank: h.w.Bank, Fighters: h.ownFightersBySector()}
	for _, raw := range h.w.Estate.Planets {
		if raw.Corp != 0 {
			continue // a corporation's planet counts for no trader
		}
		p := h.w.Now(raw)
		st.Treasuries += p.Treasury
		st.Citadels = append(st.Citadels, p.Citadel)
	}
	var from string
	switch t.Win {
	case victory.Money:
		if s.Credits == nil {
			return nil
		}
		st.Credits = *s.Credits
		from = "credits aboard, the bank as last seen, your planets' treasuries as last displayed"
	case victory.Experience:
		if s.Experience == nil {
			return nil
		}
		st.Experience = int64(*s.Experience)
		if st.Experience >= 32_768 {
			st.Experience = 0 // 1.03d reads it as signed: reset at the next gain
		}
		from = "your status"
	case victory.Bases:
		from = "your own planets as last displayed (corporation planets don't count)"
	case victory.Area:
		from = "your own fighters as your listing, deploys and displays showed them"
		if h.nb.Fighters == nil || h.nb.Fighters.Listed == "" {
			from += "; never listed: list them (G at the command prompt) for a full count"
		}
	default:
		return nil
	}
	p := victory.Measure(t, st)
	return &Mine{Value: p.Value, Share: math.Round(p.Share*100) / 100, From: from}
}

// handles names traders for the model without their names.
type handles struct {
	you    []string
	ranks  map[string]int // lower-case name: rank
	others map[string]string
	names  []string // every known name, longest first, to find in text
}

func (h *helper) handles(g GameFacts) *handles {
	hs := &handles{ranks: map[string]int{}, others: map[string]string{}}
	for _, n := range []string{g.You, h.w.Status.Trader, h.self.Status.Trader} {
		if n = strings.TrimSpace(n); n != "" {
			hs.you = append(hs.you, strings.ToLower(n))
			hs.names = append(hs.names, n)
		}
	}
	for _, t := range h.rankings(g) {
		if t.Name != "" {
			hs.ranks[strings.ToLower(t.Name)] = t.Rank
			hs.names = append(hs.names, t.Name)
		}
	}
	slices.SortStableFunc(hs.names, func(a, b string) int { return len(b) - len(a) })
	return hs
}

// rankings are the game page's latest rankings, else those the
// player's own session last listed.
func (h *helper) rankings(g GameFacts) []events.Ranked {
	if len(g.Rankings) > 0 {
		return g.Rankings
	}
	var out []events.Ranked
	for _, t := range h.w.Ranks {
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b events.Ranked) int { return a.Rank - b.Rank })
	return out
}

// of is name's handle; "" for no name.
func (hs *handles) of(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	switch {
	case n == "":
		return ""
	case slices.Contains(hs.you, n):
		return "you"
	case strings.Contains(n, "ferrengi"):
		return "ferrengi"
	case strings.Contains(n, "your corp"):
		return "your corporation"
	}
	if r, ok := hs.ranks[n]; ok {
		return fmt.Sprintf("rank %d", r)
	}
	if o, ok := hs.others[n]; ok {
		return o
	}
	o := "trader " + letters(len(hs.others))
	hs.others[n] = o
	return o
}

// in is the handle of the trader text names: the longest known name in
// it, "" for none.
func (hs *handles) in(text string) string {
	for _, n := range hs.names {
		if strings.Contains(text, n) {
			return hs.of(n)
		}
	}
	return ""
}

// letters is A, B, ... Z, AA, AB...
func letters(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}
