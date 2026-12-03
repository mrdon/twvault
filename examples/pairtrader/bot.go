// Package pairtrader is a minimal pair-port trading bot for TW2002 that
// plays from the event stream alone (docs/events.md): it reads the L2
// events (status, sector, trade, notice) and each turn's prompt kind, and
// types through the input channel's send command. It never reads the
// game's text, so it shows what a helper can do with events alone.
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
	"time"

	"github.com/mrdon/twvault/internal/events"
)

// quiet is how long the stream stays still after a turn before the bot
// answers it: the turn's L2 events follow its line, and nothing marks
// the last of them.
const quiet = 300 * time.Millisecond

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

	prompt  string           // the last turn's prompt kind
	trade   *events.Trade    // the last trade step of the last turn
	notices []*events.Notice // of the last turn

	Pair   *Pair           // the ports chosen, once found
	Done   []*events.Trade // trades that went through
	sells  int             // completed sells at Pair.Sell
	target int             // the port sector to go to next
	moving int             // the sector a move was asked for, at its number prompt
	docked bool            // a dock is under way; its trades are in progress
	tries  int             // docks in a row at target without a trade
	quit   bool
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
	fresh := false // a turn not yet answered
	for {
		var timer <-chan time.Time
		if fresh && b.reply == "" {
			timer = time.After(quiet)
		}
		select {
		case l, ok := <-lines:
			if !ok {
				return errors.New("the event stream ended before the game exited")
			}
			done, err := b.event(l, &fresh)
			if done || err != nil {
				return err
			}
		case <-timer:
			fresh = false
			if err := b.act(); err != nil {
				return err
			}
		}
	}
}

// event takes one line of the stream. It reports whether the game exited.
func (b *Bot) event(line []byte, fresh *bool) (bool, error) {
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
		return false, fmt.Errorf("send %s failed: %s", h.ID, h.Error)
	case events.TypeTurn:
		if h.InReplyTo != "" && h.InReplyTo == b.reply {
			b.reply = ""
		}
		b.prompt, b.trade, b.notices, *fresh = h.Prompt.Kind, nil, nil, true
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
		b.trade = &t
		if t.Step == events.TradeDone {
			b.Done = append(b.Done, &t)
			b.Logf("trade: %s %d %s for %d at %d", t.Side, *t.Quantity, t.Product, *t.Price, b.here)
		}
	case events.TypeNotice:
		var n events.Notice
		json.Unmarshal(line, &n)
		b.notices = append(b.notices, &n)
		b.Logf("notice: %s %s", n.Kind, n.Who)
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
	if s.Cargo != nil {
		b.status.Cargo = s.Cargo
	}
}

// say sends keys, typed when the game waits at a prompt of kind.
func (b *Bot) say(keys, kind string) {
	b.nextID++
	b.reply = fmt.Sprintf("bot%d", b.nextID)
	line, _ := json.Marshal(events.Send{Type: events.TypeSend, ID: b.reply, Keys: keys,
		WaitFor: []string{kind}, TimeoutMS: 60000})
	b.send(line)
}

// act answers the prompt the game waits at.
func (b *Bot) act() error {
	switch b.prompt {
	case events.PromptPause:
		b.say("\r", b.prompt)
	case events.PromptMenu:
		switch {
		case b.docked:
			b.say("t", b.prompt) // trade, not attack
		case b.status.Sector == nil:
			b.say("b", b.prompt) // a new trader: use the BBS name
		default:
			return fmt.Errorf("a menu the bot does not know")
		}
	case events.PromptText:
		b.say(b.Ship+"\r", b.prompt)
	case events.PromptYesNo:
		b.say("y", b.prompt) // the ship's name, a warning about the sector, quitting
	case events.PromptNumber:
		if b.moving == 0 {
			return fmt.Errorf("a number prompt the bot did not ask for")
		}
		b.say(fmt.Sprint(b.moving, "\r"), b.prompt)
		b.moving = 0
	case events.PromptPortHaggle:
		return b.haggle()
	case events.PromptCommand:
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
