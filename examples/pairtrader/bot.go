// Package pairtrader is a minimal pair-port trading bot for TW2002 that
// plays from the event stream alone (docs/events.md): it reads the L2
// events (status, sector, trade) and each turn's prompt kind, and plays
// through the input channel: named actions (do) to move and trade, and
// send for the few prompts of logging in and quitting. It never reads
// the game's text, so it shows what a helper can do with events alone.
//
// It explores from where it starts until it knows two adjacent ports,
// one selling what the other buys, then buys at one and sells at the
// other, back and forth, and quits.
package pairtrader

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/mrdon/twvault/internal/events"
)

// Bot plays one session.
type Bot struct {
	Ship   string // the name to give a new ship
	Rounds int    // buy-and-sell round trips to make before quitting
	Logf   func(format string, args ...any)

	send   func(line []byte)
	known  map[int]*events.Sector
	status events.Status // the latest values seen
	here   int
	nextID int
	reply  string // the id of the send awaiting its turn
	acting string // the id of the action awaiting its done

	prompt string // the last turn's prompt kind

	Pair       *Pair           // the ports chosen, once found
	Done       []*events.Trade // trades that went through
	sells      int             // completed sells at Pair.Sell
	target     int             // the port sector to go to next
	tries      int             // docks in a row at target without a trade
	outOfTurns bool
	inTurn     bool // a turn was read, its turn_end not yet
	quit       bool
}

// Run plays: it reads the event stream from r until the game exits, and
// writes input channel commands with send, a JSON line each.
func (b *Bot) Run(r io.Reader, send func(line []byte)) error {
	b.send, b.known = send, map[int]*events.Sector{}
	if b.Logf == nil {
		b.Logf = func(string, ...any) {}
	}
	lines := make(chan []byte, 256)
	go func() {
		sc := bufio.NewScanner(r)
		sc.Buffer(nil, 4<<20)
		for sc.Scan() {
			lines <- append([]byte(nil), sc.Bytes()...)
		}
		close(lines)
	}()
	for l := range lines {
		done, err := b.event(l)
		if done || err != nil {
			return err
		}
	}
	return errors.New("the event stream ended before the game exited")
}

// event takes one line of the stream. It reports whether the game exited.
// The bot acts at a turn's turn_end, once all its events are in, unless
// it still waits for the reply to what it sent, or for an action's done.
// An action that ends without typing has its done after the last
// turn_end; the bot acts then.
func (b *Bot) event(line []byte) (bool, error) {
	var h struct {
		Type      string `json:"type"`
		ID        string `json:"id"`
		InReplyTo string `json:"in_reply_to"`
		Error     string `json:"error"`
		Prompt    events.Prompt
	}
	if err := json.Unmarshal(line, &h); err != nil {
		return false, fmt.Errorf("bad event %q: %v", line, err)
	}
	switch h.Type {
	case events.TypeExit:
		return true, nil
	case events.TypeError:
		return false, fmt.Errorf("command %s failed: %s", h.ID, h.Error)
	case events.TypeTurn:
		if h.InReplyTo != "" && h.InReplyTo == b.reply {
			b.reply = ""
		}
		b.prompt = h.Prompt.Kind
	case events.TypeDone:
		var d events.Done
		json.Unmarshal(line, &d)
		if d.ID != b.acting {
			break
		}
		b.acting = ""
		if err := b.finished(&d); err != nil {
			return false, err
		}
		if !b.inTurn {
			return false, b.act()
		}
	case events.TypeTurnEnd:
		b.inTurn = false
		if b.reply == "" && b.acting == "" {
			return false, b.act()
		}
	case events.TypeStatus:
		var s events.Status
		json.Unmarshal(line, &s)
		b.merge(&s)
	case events.TypeSector:
		var s events.Sector
		json.Unmarshal(line, &s)
		b.known[s.Sector], b.here = &s, s.Sector
	case events.TypeTrade:
		var t events.Trade
		json.Unmarshal(line, &t)
		if t.Step == events.TradeDone {
			b.Done = append(b.Done, &t)
			b.Logf("trade: %s %d %s for %d at %d", t.Side, *t.Quantity, t.Product, *t.Price, b.here)
		}
	}
	if h.Type == events.TypeTurn {
		b.inTurn = true
	}
	return false, nil
}

// merge keeps the fields a status event has.
func (b *Bot) merge(s *events.Status) {
	if s.Sector != nil {
		b.status.Sector, b.here = s.Sector, *s.Sector
	}
	if s.Turns != nil {
		b.status.Turns = s.Turns
	}
	if s.Credits != nil {
		b.status.Credits = s.Credits
	}
}

func (b *Bot) id() string {
	b.nextID++
	return fmt.Sprintf("bot%d", b.nextID)
}

// say sends keys, typed when the game waits at a prompt of kind.
func (b *Bot) say(keys, kind string) {
	b.reply = b.id()
	line, _ := json.Marshal(events.Send{Type: events.TypeSend, ID: b.reply, Keys: keys,
		WaitFor: []string{kind}, TimeoutMS: 60000})
	b.send(line)
}

// do runs a named action.
func (b *Bot) do(action string, args map[string]any) {
	b.acting = b.id()
	args["type"], args["id"], args["action"] = events.TypeDo, b.acting, action
	line, _ := json.Marshal(args)
	b.send(line)
}

// act answers the prompt the game waits at.
func (b *Bot) act() error {
	switch b.prompt {
	case events.PromptPause:
		b.say("\r", b.prompt)
	case events.PromptMenu:
		if b.status.Sector != nil {
			return fmt.Errorf("a menu the bot does not know")
		}
		b.say("b", b.prompt) // a new trader: use the BBS name
	case events.PromptText:
		b.say(b.Ship+"\r", b.prompt)
	case events.PromptYesNo:
		b.say("y", b.prompt) // the ship's name, quitting
	case events.PromptCommand:
		if b.outOfTurns {
			return b.leave("out of turns")
		}
		return b.command()
	case events.PromptUnknown:
		if !b.quit {
			return fmt.Errorf("an unknown prompt")
		}
	default:
		return fmt.Errorf("a %s prompt the bot does not know", b.prompt)
	}
	return nil
}
