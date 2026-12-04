package tw103d

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// bank deposits or withdraws credits at the StarDock's Galactic Bank,
// or (with neither) shows the balance; bank events carry the results.
type bank struct {
	st      *state
	op      string // d, w, e
	n       amount
	docked  bool
	entered bool // in the bank
	asked   bool // the op typed
	done    bool // the op answered
	moved   bool // a deposit or withdrawal went through
	balance int64
	why     string // the game's answer to the amount
}

// bankMax is the most an account holds: "Sorry, you may not have more
// than 100,000 credits in your account." (1.03d)
const bankMax = 100000

func newBank(st *state, deposit, withdraw json.RawMessage) (events.Actor, error) {
	b := &bank{st: st, op: "e", balance: -1}
	set := func(raw json.RawMessage, op, name string) error {
		if len(raw) == 0 || string(raw) == "null" {
			return nil
		}
		if b.op != "e" {
			return fmt.Errorf("bank takes deposit or withdraw, not both")
		}
		var s string
		if json.Unmarshal(raw, &s) == nil && s == "all" {
			b.op, b.n = op, most
			return nil
		}
		n, err := number(raw, name, false)
		if err != nil {
			return err
		}
		if n <= 0 {
			return fmt.Errorf("%s: want a number above 0 or \"all\"", name)
		}
		b.op, b.n = op, n
		return nil
	}
	if err := set(deposit, "d", "deposit"); err != nil {
		return nil, err
	}
	if err := set(withdraw, "w", "withdraw"); err != nil {
		return nil, err
	}
	return b, nil
}

func (b *bank) Start() []string { return []string{events.PromptCommand, events.PromptStardock} }

// "How many credits do you want to deposit? (900,000)": the most.
var depositMaxRe = regexp.MustCompile(`\(([\d,]+)\)\s*$`)

func (b *bank) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if b.st.prompt.Kind == events.PromptStardock {
			return b.atDock(b.st.prompt)
		}
		v := b.st.view
		if v == nil || v.Sector != b.st.sector || v.Port == nil || v.Port.Class != 9 {
			return fail(events.ReasonNoPort, "the Galactic Bank is at the StarDock")
		}
		return keys("p")
	}
	for _, e := range evs {
		if bk, ok := e.(*events.Bank); ok {
			if bk.Balance != nil {
				b.balance = *bk.Balance
			}
			if bk.Action != "balance" && bk.Amount != nil {
				b.moved = true
			}
		}
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptMenu:
		if strings.HasPrefix(line, "Enter your choice") && !b.docked {
			b.docked = true
			return keys("s")
		}
	case events.PromptStardock:
		if b.done && b.why == "" {
			b.why = said(t)
		}
		return b.atDock(t.Prompt)
	case events.PromptNumber:
		if b.asked && !b.done {
			b.done = true
			return keys(b.count(line))
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		switch {
		case !b.done:
			return fail(events.ReasonUnexpected, "did not reach the bank: "+said(t))
		case b.op != "e" && !b.moved:
			return fail(events.ReasonRefused, b.why)
		}
		return ok()
	}
	return unexpected(t)
}

// atDock enters the bank, makes the op, then leaves it and the StarDock.
func (b *bank) atDock(p events.Prompt) events.Step {
	line := strings.TrimSpace(p.Line)
	switch {
	case strings.HasPrefix(line, "<Galactic Bank>"):
		b.entered = true
		if !b.asked {
			b.asked = true
			if b.op == "e" {
				b.done = true // the balance shows with no question
			}
			return keys(b.op)
		}
		return keys("l")
	case b.entered || b.asked:
		return keys("l") // out of the StarDock
	}
	return keys("g")
}

// count answers how many credits: "all" is the most the deposit prompt
// offers, or the balance the bank last showed.
func (b *bank) count(line string) string {
	if b.n != most {
		return fmt.Sprint(int64(b.n), "\r")
	}
	if m := depositMaxRe.FindStringSubmatch(line); m != nil && b.op == "d" {
		n, _ := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
		if b.balance >= 0 {
			n = min(n, bankMax-b.balance)
		}
		return strconv.FormatInt(max(n, 0), 10) + "\r"
	}
	if b.op == "w" && b.balance > 0 {
		return strconv.FormatInt(b.balance, 10) + "\r"
	}
	return "0\r"
}
