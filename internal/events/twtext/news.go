package twtext

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// The game's public news and trader rankings: what TW2002 shows every
// player, whoever asks. 1.03d prints the day's Daily Journal at login
// (and its history from the computer's D), and the trader rankings from
// the computer's L. Both page with [Pause], so the parsers here keep
// state from turn to turn.

var (
	journalHead = regexp.MustCompile(`Daily Journal S\.D\. (\d\d/\d\d/\d\d)`)
	announced   = regexp.MustCompile(`^(.+?) posted this universal announcement:$`)
	ferrengi    = regexp.MustCompile(`^The Ferrengi moved at `)
	attackedBy  = regexp.MustCompile(`^(.+?) was attacked by `)
	destroyedBy = regexp.MustCompile(`^(.+?) DESTROYED `)
	planetBy    = regexp.MustCompile(`^(.+?) DESTROYED the planet (.+)$`)
	// A planet's fighters beaten and its surface landed on, and a
	// trader its quasar cannon fired on (seen December 2026).
	invadedBy  = regexp.MustCompile(`^(.+?) invaded (.+)$`)
	blastedBy  = regexp.MustCompile(`^(.+?) was blasted by a Quasar Cannon!`)
	repelledBy = regexp.MustCompile(`^(.+?) was defeated invading (.+)$`)
	shieldsBy  = regexp.MustCompile(`^(.+?) destroyed the Shields on (.+)$`)
	wasDestroy = regexp.MustCompile(`^(.+?)(?:'s .+)? was destroyed\b|^(.+?) blundered into `)
	// The game breaks a long entry before its date ("... at 02:37:29 PM
	// on" then "12/03/38"): the line ends on a word that needs the next.
	dangling = regexp.MustCompile(`\s(?:on|at)$`)
	dateOnly = regexp.MustCompile(`^\d\d/\d\d/\d\d$`)
)

// wrapAt: the game breaks an announcement's text into lines of about 75
// characters, so a body line this long was broken and goes on.
const wrapAt = 60

// journal parses the Daily Journal, an entry per news event.
type journal struct {
	on      bool   // a journal is being shown
	date    string // the day of the entries shown now
	pending *events.News
	body    bool // pending is an announcement still waiting for its text
	last    int  // the length of pending's last line
}

// turn returns the entries the turn's text completes.
func (j *journal) turn(text string) []*events.News {
	paged := strings.HasSuffix(strings.TrimRight(text, " \n"), "[Pause]")
	if m := journalHead.FindStringSubmatchIndex(text); m != nil {
		j.on, j.date = true, text[m[2]:m[3]]
		text = text[m[0]:]
	} else if j.on && (!paged || strings.Contains(text, "Initializing...")) {
		// The journal ended at the last page: this is what came next.
		j.on = false
		return j.flush(nil)
	}
	if !j.on {
		return nil
	}
	var out []*events.News
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "" || line == "[Pause]" || strings.Contains(line, "-=-=-"):
			if m := journalHead.FindStringSubmatch(line); m != nil {
				out = j.flush(out)
				j.date = m[1]
			}
			continue
		case j.pending != nil && !j.body && (j.dangles() || dateOnly.MatchString(line)):
			// The rest of an entry the game broke before its date.
			j.pending.Text += " " + line
			j.last = len(line)
			continue
		case j.pending != nil && (j.body || j.wraps() || strings.HasPrefix(line, `"`)):
			// An announcement's text, or a taunt after a kill.
			j.pending.Text += "\n" + line
			j.body, j.last = false, len(line)
			continue
		}
		out = j.flush(out)
		j.start(line)
	}
	if !paged {
		j.on = false
		return j.flush(out)
	}
	if j.pending != nil && !j.body && !j.wraps() && !j.dangles() {
		out = j.flush(out) // complete, unless the next page goes on with it
	}
	return out
}

// wraps reports whether the pending entry's last line was broken and
// goes on in the next: only announcements, the players' own words, are.
func (j *journal) wraps() bool {
	return j.pending.Kind == "announcement" && j.last >= wrapAt
}

// dangles reports whether the pending entry stops on a word that its
// next line finishes (dangling).
func (j *journal) dangles() bool {
	return dangling.MatchString(j.pending.Text)
}

// start begins an entry with its first line.
func (j *journal) start(line string) {
	line = strings.TrimSpace(strings.Trim(line, "█"))
	n := &events.News{Date: j.date, Text: line}
	j.body, j.last = false, len(line)
	switch {
	case announced.MatchString(line):
		n.Kind, n.Who = "announcement", announced.FindStringSubmatch(line)[1]
		j.body = true
	case ferrengi.MatchString(line):
		n.Kind = "ferrengi"
	case attackedBy.MatchString(line):
		n.Kind, n.Who = "attacked", attackedBy.FindStringSubmatch(line)[1]
	case planetBy.MatchString(line):
		m := planetBy.FindStringSubmatch(line)
		n.Kind, n.Who, n.Planet = "planet_destroyed", m[1], strings.TrimSpace(m[2])
	case invadedBy.MatchString(line):
		m := invadedBy.FindStringSubmatch(line)
		n.Kind, n.Who, n.Planet = "invaded", m[1], strings.TrimSpace(m[2])
	case repelledBy.MatchString(line):
		m := repelledBy.FindStringSubmatch(line)
		n.Kind, n.Who, n.Planet = "repelled", m[1], strings.TrimSpace(m[2])
	case shieldsBy.MatchString(line):
		m := shieldsBy.FindStringSubmatch(line)
		n.Kind, n.Who, n.Planet = "shields_destroyed", m[1], strings.TrimSpace(m[2])
	case blastedBy.MatchString(line):
		n.Kind, n.Who = "blasted", blastedBy.FindStringSubmatch(line)[1]
	case destroyedBy.MatchString(line):
		n.Kind, n.Who = "destroyed", destroyedBy.FindStringSubmatch(line)[1]
	case wasDestroy.MatchString(line):
		m := wasDestroy.FindStringSubmatch(line)
		n.Kind, n.Who = "lost", m[1]+m[2]
	}
	j.pending = n
}

func (j *journal) flush(out []*events.News) []*events.News {
	if j.pending != nil {
		out = append(out, j.pending)
		j.pending, j.body = nil, false
	}
	return out
}

// rankings parses the trader rankings, by titles or by values.
type rankings struct {
	cols    [][2]int // the columns, from the dashed line under the heading
	values  bool     // the second column holds experience and alignment
	traders []events.Ranked
}

var dashes = regexp.MustCompile(`-+`)

// turn returns the rankings once the list has ended.
func (r *rankings) turn(text string) *events.Rankings {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if strings.Contains(line, "Trader Rankings :") {
			r.cols, r.traders = nil, nil
			for _, h := range lines[i+1:] {
				if strings.HasPrefix(h, "---") {
					for _, m := range dashes.FindAllStringIndex(h, -1) {
						r.cols = append(r.cols, [2]int{m[0], m[1]})
					}
					break
				}
				if strings.Contains(h, "Rank") {
					r.values = strings.Contains(h, "Alignment")
				}
			}
			lines = lines[i+1:]
			break
		}
	}
	if len(r.cols) < 5 {
		return nil
	}
	n := len(r.traders)
	for _, line := range lines {
		if t, ok := r.row(line); ok {
			r.traders = append(r.traders, t)
		}
	}
	if len(r.traders) == n && n > 0 {
		r.cols, r.traders = nil, nil // a page of something else: the list was left
		return nil
	}
	if strings.HasSuffix(strings.TrimRight(text, " \n"), "[Pause]") {
		return nil // more on the next page
	}
	out := &events.Rankings{Traders: r.traders}
	if out.Traders == nil {
		out.Traders = []events.Ranked{}
	}
	r.cols, r.traders = nil, nil
	return out
}

// row parses one trader's line by the heading's columns.
func (r *rankings) row(line string) (events.Ranked, bool) {
	col := func(i int) string {
		a, b := r.cols[i][0], r.cols[i][1]
		if i == len(r.cols)-1 {
			b = len(line)
		}
		if a >= len(line) {
			return ""
		}
		return strings.TrimSpace(line[a:min(b, len(line))])
	}
	pos, err := strconv.Atoi(col(0))
	if err != nil || col(3) == "" {
		return events.Ranked{}, false
	}
	t := events.Ranked{Rank: pos, Name: col(3), Ship: strings.TrimSpace(strings.Trim(col(4), "#"))}
	if f := strings.Fields(col(1)); r.values && len(f) == 2 {
		t.Experience, t.Alignment = atoiPtr(f[0]), atoiPtr(f[1])
	} else if !r.values {
		t.Title = col(1)
	}
	if c, err := strconv.Atoi(col(2)); err == nil {
		t.Corp = &c
	}
	return t, true
}

func atoiPtr(s string) *int {
	n, err := strconv.Atoi(strings.ReplaceAll(s, ",", ""))
	if err != nil {
		return nil
	}
	return &n
}
