package pairtrader

import (
	"io"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
	_ "github.com/mrdon/twvault/internal/events/decoders"
	"github.com/mrdon/twvault/internal/game"
)

// The acceptance test that events suffice: a new trader in a new 1.03d
// universe, played by the bot from the event stream and the input
// channel alone, finds two adjacent ports, and trades a product from
// one to the other and back again, ending with more credits.
func TestPairTrade103d(t *testing.T) {
	if testing.Short() {
		t.Skip("creates a universe and plays a session")
	}
	v, _ := game.Lookup("1.03d")
	dirs := game.Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	s := &game.Session{Version: v, GameDir: dirs.GameDir(v), Caller: game.Caller{Name: "Bot", Node: 1}}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatal(err)
	}

	// The bot gets the stream as JSON lines, as a helper tailing
	// --events would, and its commands go in as --events-in lines.
	pr, pw := io.Pipe()
	s.Out, s.In = io.Discard, dos.NewInput()
	s.Events = events.New(pw, events.Options{})
	bot := &Bot{Ship: "Hauler", Rounds: 2, Logf: t.Logf}
	botDone := make(chan error, 1)
	go func() {
		err := bot.Run(pr, s.Events.Command)
		// Keep the stream drained so the game never blocks on it.
		go io.Copy(io.Discard, pr)
		botDone <- err
	}()
	gameDone := make(chan error, 1)
	go func() { gameDone <- s.Run() }()

	select {
	case err := <-botDone:
		if err != nil {
			t.Fatalf("bot: %v", err)
		}
	case <-time.After(10 * time.Minute): // CI runs every package at once
		t.Fatal("the bot took too long")
	}
	if err := <-gameDone; err != nil {
		t.Fatalf("game: %v", err)
	}
	s.Events.Close()
	pw.Close()

	if bot.Pair == nil {
		t.Fatal("no pair of ports found")
	}
	var bought, sold int
	var spent, earned int64
	for _, tr := range bot.Done {
		if tr.Product != bot.Pair.Product {
			continue
		}
		switch {
		case tr.Side == "buy" && *tr.Sector == bot.Pair.Buy:
			bought++
			spent += *tr.Price
		case tr.Side == "sell" && *tr.Sector == bot.Pair.Sell:
			sold++
			earned += *tr.Price
		}
	}
	t.Logf("pair %+v: %d buys for %d, %d sells for %d", *bot.Pair, bought, spent, sold, earned)
	if bought < 2 || sold < 2 {
		t.Errorf("wanted two buys and two sells, a round trip and back")
	}
	if earned <= spent {
		t.Errorf("the trading lost money")
	}
}
