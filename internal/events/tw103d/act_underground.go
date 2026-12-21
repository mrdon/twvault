package tw103d

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// The StarDock's two ways to move alignment, measured on the emulator
// in December 2026 (registered 1.03d,
// twtext/testdata/103d_underground.jsonl):
//
//   - The Tavern's grimy trader (T, T) sells, asked about UNDERGROUND,
//     what he knows (600 or 1,500 credits, by the trader) and then the
//     Underground's password (0 credits seen): `The password today is
//     "BEWARE THE JAWS THAT BITE!"`.
//   - The Underground is U at the StarDock (not on its menu). The door
//     asks "Your reply :"; a wrong password is a threat, and the game's
//     strings escalate on later tries to a beating that takes every
//     credit, then death. Alignment 200 or more is turned away at the
//     door ("We don't want your kind in here!"; 193 was let in). Inside,
//     P places a contract on any trader by name: alignment goes down a
//     point for each 250 credits offered (20,000: -80; 400,000: -1,600).
//     The doorman asks for a new password first: no, or it changes for
//     everyone.
//   - The police (P, P) post a reward on a trader on the Ten Most Wanted
//     List, by its rank: alignment goes up a point for each 1,000
//     credits (30,000: +30; 900,000: +900). Only evil traders the
//     Federation already wants are listed.
//
// Each docks at the StarDock (P, S), does its errand and leaves the
// StarDock (L, L): it ends at the command prompt.

func init() {
	moreActions["underground_password"] = func(st *state, _ []byte) (events.Actor, error) {
		return newDockErrand(st, &ugPassword{}), nil
	}
	moreActions["underground_bounty"] = newUndergroundBounty
	moreActions["police_bounty"] = newPoliceBounty
}

// errand is the part of a StarDock action done inside: at each prompt
// past the landing, step says what to type, or done when it is over and
// the action should leave the StarDock.
type errand interface {
	// see reads each turn's text, the StarDock's own included.
	see(t *events.Turn)
	step(t *events.Turn, line string) (keys string, done bool)
	// first is the key typed at "<StarDock> Where to?" to begin.
	first() string
	finish() events.Step
}

// dockErrand lands at the StarDock, runs its errand, and leaves.
type dockErrand struct {
	st     *state
	e      errand
	docked bool // S typed at the port menu
	begun  bool // the errand's first key typed at the StarDock
	over   bool // the errand is done: leave
}

func newDockErrand(st *state, e errand) *dockErrand { return &dockErrand{st: st, e: e} }

func (d *dockErrand) Start() []string { return []string{events.PromptCommand, events.PromptStardock} }

func (d *dockErrand) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if d.st.prompt.Kind == events.PromptStardock {
			return d.inside(d.st.prompt.Line, nil)
		}
		v := d.st.view
		if v == nil || v.Sector != d.st.sector || v.Port == nil || v.Port.Class != 9 {
			return fail(events.ReasonNoPort, "not at the StarDock")
		}
		return keys("p")
	}
	d.e.see(t)
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptCommand:
		if !d.begun {
			return fail(events.ReasonUnexpected, "did not reach the StarDock: "+said(t))
		}
		return d.e.finish()
	case events.PromptMenu:
		if strings.HasPrefix(line, "Enter your choice") && !d.docked {
			d.docked = true
			return keys("s")
		}
	case events.PromptPause:
		return keys("\r")
	}
	return d.inside(line, t)
}

// inside works the StarDock's own prompts: the errand's, then out.
func (d *dockErrand) inside(line string, t *events.Turn) events.Step {
	if strings.HasPrefix(line, "<StarDock>") {
		if !d.begun {
			d.begun = true
			return keys(d.e.first())
		}
		d.over = true
		return keys("l")
	}
	if t == nil {
		return keys("l") // started in another shop: out to the StarDock first
	}
	if !d.over {
		if k, done := d.e.step(t, line); !done {
			if k == "" {
				return unexpected(t)
			}
			return keys(k)
		}
		d.over = true
	}
	if t.Prompt.Kind == events.PromptStardock {
		return keys("l")
	}
	return unexpected(t)
}

var ugPasswordRe = regexp.MustCompile(`The password today is "(.*)"`)

// ugPassword asks the Tavern's grimy trader about the Underground and
// buys its password.
type ugPassword struct {
	asked    bool // UNDERGROUND typed
	password string
	why      string
	reason   string
}

func (*ugPassword) first() string { return "t" }

func (u *ugPassword) see(t *events.Turn) {
	if m := ugPasswordRe.FindStringSubmatch(t.Text); m != nil {
		u.password = m[1]
	}
	if strings.Contains(t.Text, "Tryin to cheat me eh?") {
		u.why, u.reason = "not enough credits for the grimy trader", events.ReasonCredits
	}
}

func (u *ugPassword) step(t *events.Turn, line string) (string, bool) {
	switch {
	case strings.HasPrefix(line, "<Tavern>"):
		if !u.asked {
			return "t", false
		}
		return "", true
	case line == ">":
		if !u.asked {
			u.asked = true
			return "UNDERGROUND\r", false
		}
		return "\r", false // done talking
	case t.Prompt.Kind == events.PromptYesNo && u.why == "":
		// "Would ye pay me 600 credits for it?", "Would ye like to know
		// the password to get in?", "The password will cost ya 0, will
		// ye pay?"
		return "y", false
	case t.Prompt.Kind == events.PromptYesNo:
		return "n", false
	}
	return "", false
}

func (u *ugPassword) finish() events.Step {
	if u.password == "" {
		return fail(cmpOr(u.reason, events.ReasonRefused), cmpOr(u.why, "the grimy trader told no password"))
	}
	s := ok()
	s.Done.Password = u.password
	return s
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// bountyArgs are a bounty action's arguments.
type bountyArgs struct {
	Who      string          `json:"who"`
	Credits  json.RawMessage `json:"credits"`
	Password string          `json:"password"`
}

func readBounty(action string, line []byte) (bountyArgs, int, error) {
	var a bountyArgs
	if err := json.Unmarshal(line, &a); err != nil {
		return a, 0, fmt.Errorf("bad arguments: %v", err)
	}
	a.Who = strings.TrimSpace(a.Who)
	if a.Who == "" || strings.ContainsAny(a.Who, "\r\n") {
		return a, 0, fmt.Errorf("%s needs who: a trader's name", action)
	}
	var n int
	if len(a.Credits) == 0 || json.Unmarshal(a.Credits, &n) != nil || n <= 0 {
		return a, 0, fmt.Errorf("%s needs credits: a number above 0", action)
	}
	return a, n, nil
}

// alignmentBy is the change a bounty's "For this noble act your
// alignment went up by 30 point(s)." says, signed.
var alignmentByRe = regexp.MustCompile(`your alignment went (up|down) by ([\d,]+) point`)

func alignmentBy(text string) *int {
	m := alignmentByRe.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	n, _ := strconv.Atoi(strings.ReplaceAll(m[2], ",", ""))
	if m[1] == "down" {
		n = -n
	}
	return &n
}

// ugBounty enters the Underground with the password and places a
// contract on who.
type ugBounty struct {
	who, password string
	credits       int
	tried         bool // the password typed
	in            bool // through the door
	asked         bool // P typed inside
	named         bool // the name typed
	offered       bool // the credits typed
	moved         *int
	why, reason   string
}

func newUndergroundBounty(st *state, line []byte) (events.Actor, error) {
	a, n, err := readBounty("underground_bounty", line)
	if err != nil {
		return nil, err
	}
	pw := strings.TrimSpace(a.Password)
	if pw == "" || strings.ContainsAny(pw, "\r\n") {
		return nil, fmt.Errorf("underground_bounty needs password: the Underground's, from underground_password")
	}
	return newDockErrand(st, &ugBounty{who: a.Who, password: pw, credits: n}), nil
}

func (*ugBounty) first() string { return "u" }

func (u *ugBounty) step(t *events.Turn, line string) (string, bool) {
	switch {
	case line == "Your reply :" && !u.tried:
		u.tried = true
		return u.password + "\r", false
	case strings.HasPrefix(line, `"Can you give me a new password?"`):
		return "n", false // keep the password as it is, for everyone
	case strings.HasPrefix(line, "<Underground>"):
		if !u.asked && u.why == "" {
			u.asked = true
			return "p", false
		}
		return "", true
	case strings.HasPrefix(line, "Which Trader ?") && !u.named:
		u.named = true
		return u.who + "\r", false
	case strings.HasPrefix(line, "Do you mean "):
		// The game offers each trader the name matches: only the one
		// meant is taken.
		if name := strings.TrimSuffix(strings.TrimPrefix(line, "Do you mean "), "?"); strings.EqualFold(name, u.who) {
			return "y", false
		}
		u.why, u.reason = "no trader named "+u.who, events.ReasonNoTarget
		return "n", false
	case strings.HasPrefix(line, "How much do you want to offer?") && !u.offered:
		u.offered = true
		return strconv.Itoa(u.credits) + "\r", false
	case strings.HasPrefix(line, "<StarDock>"):
		return "", true
	}
	return "", false
}

// see notes how the door and the contract went.
func (u *ugBounty) see(t *events.Turn) {
	text := t.Text
	switch {
	case strings.Contains(text, "The magnetic shielding goes down"):
		u.in = true
	case strings.Contains(text, "We don't want your kind in here!"):
		u.why, u.reason = "the Underground turns away good traders (alignment 200 or more)", events.ReasonRefused
	case u.tried && !u.in && u.why == "":
		u.why, u.reason = "wrong password: the Underground's door turned you away", events.ReasonRefused
	case strings.Contains(text, "Unknown Trader!"):
		u.why, u.reason = "no trader named "+u.who, events.ReasonNoTarget
	case strings.Contains(text, "Ya ain't got the dough!"):
		u.why, u.reason = "not that many credits aboard", events.ReasonCredits
	}
	if strings.Contains(text, "For this malevolent act") {
		u.moved = alignmentBy(text)
	}
}

func (u *ugBounty) finish() events.Step {
	if u.moved == nil {
		return fail(cmpOr(u.reason, events.ReasonRefused), cmpOr(u.why, "no contract was placed"))
	}
	s := ok()
	s.Done.Alignment = u.moved
	return s
}

// wantedRowRe is a row of the Ten Most Wanted List: "  1 Conniving   **
// Cat                                1            12,000".
var wantedRowRe = regexp.MustCompile(`^\s*(\d+)\s+(.+?)\s+(\*\*|\d+)\s+(.+?)\s+(\d+)\s+([\d,]+)$`)

// wantedRank is who's rank on the Ten Most Wanted List text shows, and
// the names listed.
func wantedRank(text, who string) (int, []string) {
	var names []string
	for _, l := range strings.Split(text, "\n") {
		m := wantedRowRe.FindStringSubmatch(strings.TrimRight(l, " \r"))
		if m == nil {
			continue
		}
		names = append(names, m[4])
		if strings.EqualFold(m[4], who) {
			n, _ := strconv.Atoi(m[1])
			return n, names
		}
	}
	return 0, names
}

// policeBounty posts a Federal reward on who, a trader on the Ten Most
// Wanted List.
type policeBounty struct {
	who         string
	credits     int
	asked       bool // P typed at the police
	ranked      bool // the rank (or nothing) typed
	offered     bool
	moved       *int
	why, reason string
}

func newPoliceBounty(st *state, line []byte) (events.Actor, error) {
	a, n, err := readBounty("police_bounty", line)
	if err != nil {
		return nil, err
	}
	return newDockErrand(st, &policeBounty{who: a.Who, credits: n}), nil
}

func (*policeBounty) first() string { return "p" }

func (p *policeBounty) see(t *events.Turn) {
	switch {
	case strings.Contains(t.Text, "There are no outstanding Federal Bounties"):
		p.why, p.reason = "no one is on the Ten Most Wanted List", events.ReasonNoTarget
	case strings.Contains(t.Text, "you do not have that many credits"):
		p.why, p.reason = "not that many credits aboard", events.ReasonCredits
	case strings.Contains(t.Text, "For this noble act"):
		p.moved = alignmentBy(t.Text)
	}
}

func (p *policeBounty) step(t *events.Turn, line string) (string, bool) {
	switch {
	case strings.HasPrefix(line, "<FedPolice>"):
		if !p.asked && p.why == "" {
			p.asked = true
			return "p", false
		}
		return "", true
	case strings.HasSuffix(line, "(Enter Rank #)") && !p.ranked:
		p.ranked = true
		n, names := wantedRank(t.Text, p.who)
		if n == 0 {
			p.why, p.reason = p.who+" is not on the Ten Most Wanted List", events.ReasonNoTarget
			if len(names) > 0 {
				p.why += " (it lists " + strings.Join(names, ", ") + ")"
			}
			return "\r", false // "Changed your mind eh? Too bad."
		}
		return strconv.Itoa(n) + "\r", false
	case strings.HasPrefix(line, "How much reward do you want to offer?") && !p.offered:
		p.offered = true
		return strconv.Itoa(p.credits) + "\r", false
	case strings.HasPrefix(line, "<StarDock>"):
		return "", true
	}
	return "", false
}

func (p *policeBounty) finish() events.Step {
	if p.moved == nil {
		return fail(cmpOr(p.reason, events.ReasonRefused), cmpOr(p.why, "no reward was posted"))
	}
	s := ok()
	s.Done.Alignment = p.moved
	return s
}
