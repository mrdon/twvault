package replays

import (
	"encoding/json"
	"fmt"
	"github.com/mrdon/twvault/twmp/internal/textfmt"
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
	KindClaim   = "claim"   // notice planet_claimed, of a planet nobody else owned
	KindCapture = "capture" // notice planet_claimed, of another's planet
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
// moment (the command that led to it), and at least MinLead, but never
// more than Lead before, to Tail after.
const (
	LeadTurns = 3
	MinLead   = 5 * time.Second
	Lead      = 15 * time.Second
	Tail      = 4 * time.Second
	// mergeTurns: the same kind of moment against the same target this
	// close is one highlight (a port attacked round after round).
	mergeTurns = 6
	// A climax (a ship destroyed, a planet captured) takes in the fight
	// against the same foe up to fightSpan before it, and plays from up
	// to ClimaxLead before it (pace.go squeezes the pauses).
	fightSpan  = 60 * time.Second
	ClimaxLead = 45 * time.Second
	// A capture plays from the warp into the planet's sector, so the
	// mines, the Quasar cannon and the fighters that met the invader
	// are in it, if that was at most ArrivalLead before.
	ArrivalLead = 3 * time.Minute
)

// Moment is a tagged highlight in a recording. Times are on the game's
// clock from the recording's start.
type Moment struct {
	Kind, Text string
	Seq        int64         // the turn it happened in
	At         time.Duration // when the game showed it
	Start, End time.Duration // what to play
	// Value is how big it was, to rank the best moments by: a kill's
	// experience gained; a capture's fighters destroyed taking it, and
	// 1,000 a citadel level.
	Value int64

	subject string // for merging repeats
	foe     string // attack: the trader or planet ("planet X") fought
	sums    [2]int // attack: fighters lost and destroyed so far
	climax  bool
	lead    time.Duration // how far before At it may play from, if not the default
}

// seenPlanet is what the player last saw of a planet.
type seenPlanet struct {
	owner   string
	citadel int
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
	trader  string // the player's name
	exp     int    // their experience, -1 unknown
	gain    [2]int // the last rise in experience: turn, points
	planets map[string]seenPlanet
	// The player's sector, and when they set off for it: the turn
	// before the one that showed them there, so the warp plays.
	sector            int
	turnPrev, turnCur time.Duration
	arrived           time.Duration // -1 once a planet was taken there
}

// NewTagger starts tagging a session.
func NewTagger() *Tagger {
	return &Tagger{turnAt: map[int64]time.Duration{}, exp: -1, planets: map[string]seenPlanet{}}
}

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
		t.turnPrev, t.turnCur = t.turnCur, at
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
		if json.Unmarshal(line, &s) == nil {
			t.status(&s)
		}
	case events.TypePlanet:
		var p events.PlanetInfo
		if json.Unmarshal(line, &p) == nil && p.Name != "" {
			t.planets[p.Name] = seenPlanet{owner: p.Owner, citadel: deref(p.Citadel)}
		}
	case events.TypePlanetScan:
		var p events.PlanetScan
		if json.Unmarshal(line, &p) == nil {
			for _, sp := range p.Planets {
				if !sp.Shielded {
					t.planets[sp.Name] = seenPlanet{owner: sp.Owner, citadel: sp.Citadel}
				}
			}
		}
	}
}

func (t *Tagger) status(s *events.Status) {
	if s.Trader != "" {
		t.trader = s.Trader
	}
	if s.Sector != nil && *s.Sector != t.sector {
		t.sector, t.arrived = *s.Sector, t.turnPrev
	}
	if s.Experience != nil {
		if n := *s.Experience - t.exp; t.exp >= 0 && n > 0 {
			t.gain = [2]int{int(s.Seq), n}
			if k := t.recent(s.Seq, KindKill); k != nil && k.Seq < s.Seq && k.Value == 0 {
				k.Value = int64(n) // shown after the kill's report
			}
		}
		t.exp = *s.Experience
	}
	if s.Rank != "" {
		if t.rank != "" && s.Rank != t.rank {
			t.add(s.Seq, KindRank, "", fmt.Sprintf("Now %s %s (was %s)", article(s.Rank), s.Rank, t.rank))
		}
		t.rank = s.Rank
	}
}

func (t *Tagger) notice(n *events.Notice) {
	who, count, sector := n.Who, deref(n.Count), ""
	if n.Sector != nil {
		sector = fmt.Sprintf(" in sector %d", *n.Sector)
	}
	switch n.Kind {
	case "attacked":
		if count == 0 {
			return // the shields took it: nothing to watch
		}
		by := ""
		if who != "" {
			by = who + "'s "
		}
		t.add(n.Seq, KindAmbush, who, fmt.Sprintf("%sfighters attacked your ship%s: %s lost", capFirst(by), sector, plural(count, "fighter")))
	case "mine_hit":
		t.add(n.Seq, KindMines, "", fmt.Sprintf("Hit %s%s", plural(count, "mine"), sector))
	case "destroyed_ship":
		m := t.add(n.Seq, KindKill, who, fmt.Sprintf("Destroyed %s ship", possessive(who)))
		if t.gain[0] == int(n.Seq) && m.Value == 0 {
			m.Value = int64(t.gain[1]) // the status before the report
		}
		t.climax(m, who, -1)
	case "ship_destroyed":
		text := "Your ship was destroyed"
		if who != "" {
			text += " by " + who
		}
		t.climax(t.add(n.Seq, KindDeath, "", text), who, -1)
	case "escape_pod":
		to := strings.Replace(sector, " in ", " to ", 1)
		if d := t.recent(n.Seq, KindDeath); d != nil {
			d.Text += "; escaped in a pod" + to
			return
		}
		t.add(n.Seq, KindEscape, "", "Escaped in a pod"+to)
	case "port_destroyed":
		t.climax(t.add(n.Seq, KindPort, who, fmt.Sprintf("Destroyed the port %s%s", who, sector)), "", -1)
	case "planet_created":
		t.add(n.Seq, KindPlanet, n.Planet, fmt.Sprintf("Made the planet %s%s", n.Planet, sector))
	case "planet_claimed":
		p := t.planets[n.Planet]
		switch {
		case n.Planet == "":
			t.add(n.Seq, KindClaim, "", "Claimed a planet")
		case t.trader != "" && strings.EqualFold(p.owner, t.trader):
			// already theirs: claimed again, or for their corporation
		case p.owner != "":
			m := t.add(n.Seq, KindCapture, n.Planet, "Captured "+n.Planet+" from "+p.owner)
			since := time.Duration(-1)
			if n.Sector != nil && *n.Sector == t.sector && t.arrived >= 0 && m.At-t.arrived <= ArrivalLead {
				since = t.arrived
				m.Start, m.lead = min(m.Start, since), ArrivalLead
			}
			killed := t.climax(m, "planet "+n.Planet, since)
			m.Value = max(m.Value, int64(killed+1000*p.citadel))
			t.arrived = -1 // the next planet taken here: its own fight only
		default:
			t.add(n.Seq, KindClaim, n.Planet, "Claimed the planet "+n.Planet)
		}
		t.planets[n.Planet] = seenPlanet{owner: t.trader, citadel: p.citadel}
	case "busted":
		t.add(n.Seq, KindBusted, "", "Busted at a port")
	case "robbed":
		t.add(n.Seq, KindRobbery, "", fmt.Sprintf("Robbed %s credits from a port%s", textfmt.Comma(count), sector))
	case "stole":
		t.add(n.Seq, KindTheft, "", fmt.Sprintf("Stole %s of %s", plural(count, "hold"), product(n.Product)))
	case "fed_attacked":
		t.add(n.Seq, KindFed, "", "The Federation shot down your fighters"+sector)
	case "reward_claimed":
		t.add(n.Seq, KindReward, who, fmt.Sprintf("Collected a %s credit reward for %s", textfmt.Comma(count), who))
	}
}

func (t *Tagger) combat(c *events.Combat) {
	who := c.Who
	if who == "" && c.Port == "" {
		who = t.target.Who // the attack's confirm named the target
	}
	what, foe := possessive(who)+" fighters", who
	switch {
	case c.Planet != "":
		what, foe = "the planet "+c.Planet, "planet "+c.Planet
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
	for _, k := range []string{KindKill, KindPort, KindDeath, KindCapture} {
		if t.recent(c.Seq, k) != nil {
			return // the report after the end of the fight: part of that highlight
		}
	}
	m := t.add(c.Seq, KindAttack, what, "")
	m.foe = foe
	m.sums[0] += c.Lost
	m.sums[1] += deref(c.Killed)
	m.Text = fmt.Sprintf("Attacked %s: lost %s", what, plural(m.sums[0], "fighter"))
	if m.sums[1] > 0 {
		m.Text += fmt.Sprintf(", destroyed %s", textfmt.Comma(m.sums[1]))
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
		plural(deref(tr.Quantity), "hold"), product(tr.Product), textfmt.Comma(int(*tr.Price))))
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
	m.Start = max(0, m.At-MinLead) // fast turns (a helper's) are a blur
	if seq > LeadTurns {
		if at, ok := t.turnAt[seq-LeadTurns]; ok {
			m.Start = min(m.Start, at)
		}
	}
	t.moments = append(t.moments, m)
	return m
}

// climax folds the fighting that led up to m (a ship or port destroyed,
// a planet captured) into it: one highlight tells the whole fight. That
// is the fighting just before it, and the attacks on foe (a trader, or
// "planet X") and what hit back in the fightSpan before, or since since
// (the arrival in a captured planet's sector; -1 for none). It returns
// the fighters the attacks on foe destroyed.
func (t *Tagger) climax(m *Moment, foe string, since time.Duration) (killed int) {
	m.climax = true
	kept := t.moments[:0]
	for _, o := range t.moments {
		fight := o.Kind == KindAttack || o.Kind == KindAmbush || o.Kind == KindMines
		near := m.Seq-o.Seq <= mergeTurns || foe != "" && m.At-o.At <= fightSpan
		visit := since >= 0 && o.At >= since // met on arrival, or fought for it
		if o != m && fight && (visit || near && (m.Seq-o.Seq <= mergeTurns || o.Kind != KindAttack || o.foe == foe)) {
			m.Start = min(m.Start, o.Start)
			if foe != "" && o.foe == foe {
				killed += o.sums[1]
			}
			continue
		}
		kept = append(kept, o)
	}
	t.moments = kept
	return killed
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
		lead := Lead
		if m.climax {
			lead = ClimaxLead
		}
		if m.lead > 0 {
			lead = m.lead
		}
		mm.Start = max(0, mm.Start, mm.At-lead)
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
	return textfmt.Comma(n) + " " + unit + "s"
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
