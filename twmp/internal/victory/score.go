package victory

import "strings"

// The score (docs/victories.md, "Score"), Civilization V style: one
// number for how well a trader is doing, from what the census reads.
// It decides the Time win (Rules.Timed): when the game's last day ends,
// the highest score wins, the richer in a tie. Alignment never scores.
//
// The referee scores every trader at every census (stats_history.go)
// and keeps it in the history. While the game is live only the totals
// of each day's last census are published (score_public.go):
// a narrow exception to the fog of war.

// Time is the Time win: the highest score when the game's last day
// ends. It is no Condition: it has no target to race to, and it is on
// unless the game has no end date (Rules.Endless).
const Time Win = "time"

// TimeLabel is the Time win's name as players see it.
const TimeLabel = "Time"

// scoreWeight is one part of the score: Points for every Per of what
// it counts.
type scoreWeight struct {
	Key, Label, Short string
	Per               int64
	Points            int64
}

// scoreWeights are the score's parts, in the order pages list them.
// First draft (December 2026), kept in one table to tune.
var scoreWeights = []scoreWeight{
	{"experience", "Experience", "Exp.", 100, 1},
	{"worth", "Net worth", "Worth", 10_000, 1}, // credits aboard, bank and own planets' treasuries
	// Colonists, not planets: a Genesis torpedo's empty planet scored
	// 50, half a million credits' worth, and rivals in a 7-day game
	// could have won on torpedoes alone. Colonists cost a day's hauling,
	// and a citadel level (500,000 colonists and 4 days for the first)
	// is the real work, so it scores most. Colonists are free and
	// Terra is often a warp or two from a Genesis planet: at 1 per
	// 25,000 a day's hauling outscored a day's trading 5 to 20 times
	// (dist/score-cost.md), so Terra's whole stock is now 100.
	{"colonists", "Colonists (1,000s)", "Colon.", 100, 1},        // on their own planets
	{"citadels", "Citadel levels", "Citadels", 1, 100},          // summed over their own planets
	{"sectors", "Sectors held (50+ fighters)", "Sectors", 1, 2}, // ScoreFighters of their own
	{"capitals", "Capitals held", "Capitals", 1, 100},           // 0 until Capitals is built
	// Traders' ships most: a kill means finding a rival who hides and
	// beating what guards it. Aliens' some: a Ferrengi fights back,
	// but they come to you.
	{"kills", "Traders' ships destroyed", "Kills", 1, 100}, // other traders' ships, all game
	{"aliens", "Alien ships destroyed", "Aliens", 1, 10},
}

// ScoreInput is what a trader's score counts, in each part's own unit
// (scoreWeights, by place).
type ScoreInput struct {
	Experience, Worth, Colonists, Citadels, Sectors, Capitals, Kills, Aliens int64
}

func (in ScoreInput) values() []int64 {
	return []int64{in.Experience, in.Worth, in.Colonists, in.Citadels, in.Sectors, in.Capitals, in.Kills, in.Aliens}
}

// Scored is a trader's score: the total and each part's points, by
// key, as census_history keeps it.
type Scored struct {
	Total int64            `json:"total"`
	Parts map[string]int64 `json:"parts"`
}

// ScoreOf is the score of in.
func ScoreOf(in ScoreInput) Scored {
	s := Scored{Parts: map[string]int64{}}
	for i, v := range in.values() {
		w := scoreWeights[i]
		p := max(v, 0) / w.Per * w.Points
		s.Parts[w.Key] = p
		s.Total += p
	}
	return s
}

// ScorePart is one part of a score, for pages.
type ScorePart struct {
	Key, Label string
	// Short is its column heading.
	Short string
	// Rule is how it counts: "1 per 100", "50 each".
	Rule string
}

// ScoreParts are the score's parts, in order.
func ScoreParts() []ScorePart {
	var out []ScorePart
	for _, w := range scoreWeights {
		rule := Comma(w.Points) + " each"
		if w.Per > 1 {
			rule = Comma(w.Points) + " per " + Comma(w.Per)
		}
		out = append(out, ScorePart{Key: w.Key, Label: w.Label, Short: w.Short, Rule: rule})
	}
	return out
}

// ScoreFighters is the fighters a sector needs to score as held: the
// area of control win's default. One fighter a sector made a held
// sector worth 2 points for about 200 credits (20,000 of net worth),
// and a universe of single fighters is cheap to lay; 50 is a real
// stack, and one a scout still clears.
const ScoreFighters = areaFighters

// scoreInputOf is a history row's trader as the score counts them,
// with kills their ships destroyed so far.
func scoreInputOf(h histTrader, kills int64) ScoreInput {
	in := ScoreInput{Experience: h.Exp, Worth: h.Worth, Colonists: h.Colonists, Sectors: int64(h.strong()),
		Kills: kills, Aliens: h.Aliens}
	for _, p := range h.Planets {
		in.Citadels += int64(p[2])
	}
	return in
}

// isTime says w is the Time win, by its stored ID.
func isTime(w string) bool { return strings.EqualFold(w, string(Time)) }
