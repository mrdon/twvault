package replays

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/events"
)

// Highlight kinds, and what each is tagged from (docs/events.md).
const (
	KindAttack  = "attack"  // combat: the player attacked a ship, fighters or a port
	KindAmbush  = "ambush"  // notice attacked: fighters hit the player's ship
	KindMines   = "mines"   // notice mine_hit
	KindKill    = "kill"    // notice destroyed_ship
	KindDeath   = "death"   // notice ship_destroyed
	KindEscape  = "escape"  // notice escape_pod
	KindPort    = "port"    // notice port_destroyed
	KindPlanet  = "planet"  // notice planet_created
	KindClaim   = "claim"   // notice planet_claimed
	KindBusted  = "busted"  // notice busted
	KindRobbery = "robbery" // notice robbed
	KindTheft   = "theft"   // notice stole
	KindFed     = "fed"     // notice fed_attacked
	KindReward  = "reward"  // notice reward_claimed
	KindTrade   = "trade"   // trade done for at least BigTrade credits
	KindRank    = "rank"    // status: the rank title changed
)

// BigTrade is the fewest credits a single trade must move to be a
// highlight. A new trader's whole hold of equipment is about 1,500.
const BigTrade = 10000

// How much of the session a highlight plays: from a few turns before the
// moment (the command that led to it), but never more than Lead before,
// to Tail after.
const (
	LeadTurns = 3
	Lead      = 15 * time.Second
	Tail      = 4 * time.Second
	// mergeTurns: the same kind of moment against the same target this
	// close is one highlight (a port attacked round after round).
	mergeTurns = 6
)

// Moment is a tagged highlight in a recording. Times are on the game's
// clock from the recording's start.
type Moment struct {
	Kind, Text string
	Seq        int64         // the turn it happened in
	At         time.Duration // when the game showed it
	Start, End time.Duration // what to play

	subject string // for merging repeats
	sums    [2]int // attack: fighters lost and destroyed so far
}

// Tagger finds highlights in a session's event stream. Feed it each line
// with the time it was written, then call Moments. It reads only the L2
// events of the player's own session, so it sees only what they saw.
type Tagger struct {
	turnAt  map[int64]time.Duration
	last    time.Duration
	rank    string
	target  events.Confirm // the last attack the player confirmed
	moments []*Moment
}

// NewTagger starts tagging a session.
func NewTagger() *Tagger { return &Tagger{turnAt: map[int64]time.Duration{}} }

// Event takes one line of the event stream, written at time at.
func (t *Tagger) Event(at time.Duration, line []byte) {
	var h struct {
		Type string `json:"type"`
		Seq  int64  `json:"seq"`
	}
	if json.Unmarshal(line, &h) != nil {
		return
	}
	t.last = max(t.last, at)
	switch h.Type {
	case events.TypeTurn:
		t.turnAt[h.Seq] = at
	case events.TypeNotice:
		var n events.Notice
		if json.Unmarshal(line, &n) == nil {
			t.notice(&n)
		}
	case events.TypeConfirm:
		var c events.Confirm
		if json.Unmarshal(line, &c) == nil && strings.HasPrefix(c.Action, "attack_") {
			t.target = c
		}
	case events.TypeCombat:
		var c events.Combat
		if json.Unmarshal(line, &c) == nil {
			t.combat(&c)
		}
	case events.TypeTrade:
		var tr events.Trade
		if json.Unmarshal(line, &tr) == nil {
			t.trade(&tr)
		}
	case events.TypeStatus:
		var s events.Status
		if json.Unmarshal(line, &s) == nil && s.Rank != "" {
			if t.rank != "" && s.Rank != t.rank {
				t.add(s.Seq, KindRank, "", fmt.Sprintf("Now %s %s (was %s)", article(s.Rank), s.Rank, t.rank))
			}
			t.rank = s.Rank
		}
	}
}

func (t *Tagger) notice(n *events.Notice) {
	who, count, sector := n.Who, deref(n.Count), ""
	if n.Sector != nil {
		sector = fmt.Sprintf(" in sector %d", *n.Sector)
	}
	switch n.Kind {
	case "attacked":
		by := ""
		if who != "" {
			by = who + "'s "
		}
		t.add(n.Seq, KindAmbush, who, fmt.Sprintf("%sfighters attacked your ship%s: %s lost", capFirst(by), sector, plural(count, "fighter")))
	case "mine_hit":
		t.add(n.Seq, KindMines, "", fmt.Sprintf("Hit %s%s", plural(count, "mine"), sector))
	case "destroyed_ship":
		t.climax(t.add(n.Seq, KindKill, who, fmt.Sprintf("Destroyed %s ship", possessive(who))))
	case "ship_destroyed":
		text := "Your ship was destroyed"
		if who != "" {
			text += " by " + who
		}
		t.climax(t.add(n.Seq, KindDeath, "", text))
	case "escape_pod":
		to := strings.Replace(sector, " in ", " to ", 1)
		if d := t.recent(n.Seq, KindDeath); d != nil {
			d.Text += "; escaped in a pod" + to
			return
		}
		t.add(n.Seq, KindEscape, "", "Escaped in a pod"+to)
	case "port_destroyed":
		t.climax(t.add(n.Seq, KindPort, who, fmt.Sprintf("Destroyed the port %s%s", who, sector)))
	case "planet_created":
		t.add(n.Seq, KindPlanet, n.Planet, fmt.Sprintf("Made the planet %s%s", n.Planet, sector))
	case "planet_claimed":
		text := "Claimed a planet"
		if n.Planet != "" {
			text = "Claimed the planet " + n.Planet
		}
		t.add(n.Seq, KindClaim, n.Planet, text)
	case "busted":
		t.add(n.Seq, KindBusted, "", "Busted at a port")
	case "robbed":
		t.add(n.Seq, KindRobbery, "", fmt.Sprintf("Robbed %s credits from a port%s", commas(count), sector))
	case "stole":
		t.add(n.Seq, KindTheft, "", fmt.Sprintf("Stole %s of %s", plural(count, "hold"), product(n.Product)))
	case "fed_attacked":
		t.add(n.Seq, KindFed, "", "The Federation shot down your fighters"+sector)
	case "reward_claimed":
		t.add(n.Seq, KindReward, who, fmt.Sprintf("Collected a %s credit reward for %s", commas(count), who))
	}
}

func (t *Tagger) combat(c *events.Combat) {
	who := c.Who
	if who == "" && c.Port == "" {
		who = t.target.Who // the attack's confirm named the target
	}
	what := possessive(who) + " fighters"
	switch {
	case c.Port != "":
		what = "the port " + c.Port
	case t.target.Action == "attack_ship" && t.target.Seq >= c.Seq-mergeTurns:
		ship := strings.Trim(t.target.Ship, "* ")
		if ship == "" {
			ship = "ship"
		}
		what = possessive(who) + " " + ship
	case who == "":
		what = "fighters"
	}
	for _, k := range []string{KindKill, KindPort, KindDeath} {
		if t.recent(c.Seq, k) != nil {
			return // the report after the end of the fight: part of that highlight
		}
	}
	m := t.add(c.Seq, KindAttack, what, "")
	m.sums[0] += c.Lost
	m.sums[1] += deref(c.Killed)
	m.Text = fmt.Sprintf("Attacked %s: lost %s", what, plural(m.sums[0], "fighter"))
	if m.sums[1] > 0 {
		m.Text += fmt.Sprintf(", destroyed %s", commas(m.sums[1]))
	}
}

func (t *Tagger) trade(tr *events.Trade) {
	if tr.Step != events.TradeDone || tr.Price == nil || *tr.Price < BigTrade {
		return
	}
	verb := "Sold"
	if tr.Side == "buy" {
		verb = "Bought"
	}
	t.add(tr.Seq, KindTrade, "", fmt.Sprintf("%s %s of %s for %s credits", verb,
		plural(deref(tr.Quantity), "hold"), product(tr.Product), commas(int(*tr.Price))))
}

// add tags a moment in turn seq, or returns the recent one of the same
// kind and subject it continues.
func (t *Tagger) add(seq int64, kind, subject, text string) *Moment {
	for i := len(t.moments) - 1; i >= 0; i-- {
		m := t.moments[i]
		if seq-m.Seq > mergeTurns {
			break
		}
		if m.Kind == kind && m.subject == subject && subject != "" {
			m.Seq, m.At = seq, t.at(seq)
			return m
		}
	}
	m := &Moment{Kind: kind, Text: text, Seq: seq, At: t.at(seq), subject: subject}
	m.Start = m.At
	if seq > LeadTurns {
		if at, ok := t.turnAt[seq-LeadTurns]; ok {
			m.Start = at
		}
	}
	t.moments = append(t.moments, m)
	return m
}

// climax folds the fighting that led up to m (a ship or port destroyed)
// into it: one highlight tells the whole fight.
func (t *Tagger) climax(m *Moment) {
	kept := t.moments[:0]
	for _, o := range t.moments {
		if o != m && m.Seq-o.Seq <= mergeTurns &&
			(o.Kind == KindAttack || o.Kind == KindAmbush || o.Kind == KindMines) {
			m.Start = min(m.Start, o.Start)
			continue
		}
		kept = append(kept, o)
	}
	t.moments = kept
}

// recent is the last moment of kind tagged within mergeTurns of seq.
func (t *Tagger) recent(seq int64, kind string) *Moment {
	for i := len(t.moments) - 1; i >= 0 && seq-t.moments[i].Seq <= mergeTurns; i-- {
		if t.moments[i].Kind == kind {
			return t.moments[i]
		}
	}
	return nil
}

// at is when turn seq was shown: its L2 events follow its turn line.
func (t *Tagger) at(seq int64) time.Duration {
	if at, ok := t.turnAt[seq]; ok {
		return at
	}
	return t.last
}

// Moments returns the highlights found, in the order they happened.
// end is the session's length.
func (t *Tagger) Moments(end time.Duration) []Moment {
	end = max(end, t.last)
	out := make([]Moment, 0, len(t.moments))
	for _, m := range t.moments {
		mm := *m
		mm.Start = max(0, mm.Start, mm.At-Lead)
		mm.End = min(end, mm.At+Tail)
		out = append(out, mm)
	}
	return out
}

func deref(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return commas(n) + " " + unit + "s"
}

func commas(n int) string {
	s := fmt.Sprint(n)
	if n < 0 {
		return "-" + commas(-n)
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func possessive(name string) string {
	if name == "" {
		return "a"
	}
	if strings.HasSuffix(name, "s") {
		return name + "'"
	}
	return name + "'s"
}

func product(p string) string {
	return strings.ReplaceAll(p, "_", " ")
}

func article(word string) string {
	if word != "" && strings.ContainsRune("AEIOUaeiou", rune(word[0])) {
		return "an"
	}
	return "a"
}

func capFirst(s string) string {
	if s == "" {
		return "Enemy "
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
