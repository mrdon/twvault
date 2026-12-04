package tw103d

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// mailMax is what the game's message line takes: "Enter message [160
// chars]".
const mailMax = 160

// mailLine makes a body one line the game takes: no line breaks or
// control keys (Enter would send it early), and no longer than it reads.
func mailLine(body string) (string, error) {
	b := strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || r > 0x7e {
			return ' ' // a DOS door takes plain ASCII
		}
		return r
	}, body)), " ")
	switch {
	case b == "":
		return "", fmt.Errorf("body is empty")
	case len(b) > mailMax:
		return "", fmt.Errorf("body is %d characters; the game takes %d", len(b), mailMax)
	}
	return b, nil
}

// "Do you mean BOB?": the game's guess at a partial name, one trader at
// a time.
var meanRe = regexp.MustCompile(`^Do you mean (.+)\?$`)

// mail sends a trader a message from the computer (C, S): it waits in
// their mail for their next login.
type mail struct {
	st      *state
	to      string
	body    string
	started bool // S typed
	named   bool // the name typed
	chosen  bool // said yes to a trader
	sent    bool
}

func newMail(st *state, to, body string) (events.Actor, error) {
	if strings.TrimSpace(to) == "" {
		return nil, fmt.Errorf("mail needs who: the trader's name")
	}
	b, err := mailLine(body)
	if err != nil {
		return nil, err
	}
	return &mail{st: st, to: strings.TrimSpace(to), body: b}, nil
}

func (m *mail) Start() []string { return []string{events.PromptCommand, events.PromptComputer} }

func (m *mail) Step(t *events.Turn, _ []events.Semantic) events.Step {
	if t == nil {
		if m.st.prompt.Kind == events.PromptComputer {
			m.started = true
			return keys("s")
		}
		return keys("c")
	}
	line := strings.TrimSpace(t.Prompt.Line)
	if strings.Contains(t.Text, "Transmission sent") {
		m.sent = true
	}
	switch t.Prompt.Kind {
	case events.PromptComputer:
		if !m.started {
			m.started = true
			return keys("s")
		}
		return keys("q")
	case events.PromptYesNo:
		switch {
		case strings.HasPrefix(line, "Sysop: Is this a message FROM"):
			return keys("y") // from the player, not the Federation
		case meanRe.MatchString(line):
			if strings.EqualFold(meanRe.FindStringSubmatch(line)[1], m.to) && !m.chosen {
				m.chosen = true
				return keys("y")
			}
			return keys("n")
		}
	case events.PromptText:
		switch {
		case strings.HasPrefix(line, "Which Trader ?") && !m.named:
			m.named = true
			return keys(m.to + "\r")
		case strings.HasPrefix(line, "Enter message") && m.chosen:
			return keys(m.body + "\r")
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		switch {
		case m.sent:
			return ok()
		case !m.chosen:
			return fail(events.ReasonNoTarget, fmt.Sprintf("no trader named %s", m.to))
		}
		return fail(events.ReasonRefused, said(t))
	}
	return unexpected(t)
}

// announce posts to the daily log every trader can read (C, A).
type announce struct {
	st      *state
	body    string
	started bool
	sent    bool
}

func newAnnounce(st *state, body string) (events.Actor, error) {
	b, err := mailLine(body)
	if err != nil {
		return nil, err
	}
	return &announce{st: st, body: b}, nil
}

func (a *announce) Start() []string { return []string{events.PromptCommand, events.PromptComputer} }

func (a *announce) Step(t *events.Turn, _ []events.Semantic) events.Step {
	if t == nil {
		if a.st.prompt.Kind == events.PromptComputer {
			a.started = true
			return keys("a")
		}
		return keys("c")
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptComputer:
		if !a.started {
			a.started = true
			return keys("a")
		}
		return keys("q")
	case events.PromptText:
		if strings.HasPrefix(line, "Enter your general announcement") {
			return keys(a.body + "\r")
		}
	case events.PromptYesNo:
		if strings.HasPrefix(line, "Is this what you want to send universally?") {
			a.sent = true
			return keys("y")
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		if a.sent {
			return ok()
		}
		return fail(events.ReasonRefused, said(t))
	}
	return unexpected(t)
}
