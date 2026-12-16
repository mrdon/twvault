package turns

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/universes"
)

// A turn through Trade Wars Helper: the player sees the helper's PC,
// connects through it, makes a trader and sends the game a command.
// The helper's files are saved for the player, so the next turn's
// helper already knows the universe and doesn't ask its size again.
func TestPlayTurnWithHelper(t *testing.T) {
	svc, key := realService(t)
	ctx := context.Background()
	owner, _ := newPlayer(t, svc.Pool)
	other, _ := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, key, owner, other)
	if err := universes.SetHelper(ctx, svc.Pool, id, owner, "twhelp"); err != nil {
		t.Fatal(err)
	}

	// Chosen, but the game doesn't allow helpers: the plain game.
	turn, err := svc.OpenTurn(ctx, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	if turn.LocalScreen() {
		t.Error("a helper ran in a game that doesn't allow them")
	}
	scr := watchScreen(turn)
	playToCommand(t, scr, turn)
	endTurn(t, scr, turn)

	if err := universes.SetHelpers(ctx, svc.Pool, id, universes.Helpers{Period: true, Assist: true}); err != nil {
		t.Fatal(err)
	}
	// Allowed, and another player chose to play without one.
	if err := universes.SetHelper(ctx, svc.Pool, id, other, ""); err != nil {
		t.Fatal(err)
	}
	turn, err = svc.OpenTurn(ctx, id, other)
	if err != nil {
		t.Fatal(err)
	}
	if turn.LocalScreen() {
		t.Error("a helper ran for a player who chose none")
	}
	turn.Hangup()
	if err := waitTurn(t, turn, nil); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	turn, err = svc.OpenTurn(ctx, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	if !turn.LocalScreen() {
		t.Fatal("no helper")
	}
	scr = watchScreen(turn)
	pc := &pcScreen{t: t, scr: scr, turn: turn}
	// Readied for this game on the first call, TWHELP dials at once: no
	// data file picker, universe size or menu.
	pc.toCommand()
	noPrompts(t, scr)
	if _, err := os.Stat(filepath.Join(turn.helper.dir, "TURNSTES.TWH")); err != nil {
		t.Errorf("the helper's data file isn't named after the game: %v", err)
	}
	t.Logf("open to command prompt through the helper: %v", time.Since(start))
	// TWHELP asks the game for the trader's info (I) at the first
	// prompt, to fill its database; wait for it to finish.
	time.Sleep(3 * time.Second)
	pc.quiet()
	pc.seen = len(scr.plain())
	pc.typ("d")             // a command for the game, through the helper
	pc.wait("<Re-Display>") // the game's answer to D
	pc.wait("Warps to Sector")
	// The screen is sent as changes, so a prompt already on it may not
	// be sent again: wait for it to settle instead.
	pc.quiet()
	endTurn(t, scr, turn)

	var saved string
	if err := svc.Pool.QueryRow(ctx, `SELECT blob_key FROM universe_helper_data
		WHERE universe_id = $1 AND user_id = $2 AND helper = 'twhelp'`, id, owner).Scan(&saved); err != nil {
		t.Fatalf("helper files not saved: %v", err)
	}

	// The next turn restores the helper's files: its database exists.
	turn, err = svc.OpenTurn(ctx, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	scr = watchScreen(turn)
	pc = &pcScreen{t: t, scr: scr, turn: turn}
	pc.toCommand() // the game, at once
	noPrompts(t, scr)
	endTurn(t, scr, turn)
	var again string
	if err := svc.Pool.QueryRow(ctx, `SELECT blob_key FROM universe_helper_data
		WHERE universe_id = $1 AND user_id = $2 AND helper = 'twhelp'`, id, owner).Scan(&again); err != nil {
		t.Fatal(err)
	}
	if again == saved {
		t.Error("the second turn's helper files were written over the first's")
	}
	// The first files stay: the save before this call names them
	// (package saves), and loading it puts them back.
	if r, err := svc.Blobs.Get(ctx, saved); err != nil {
		t.Errorf("the replaced helper files were dropped: %v", err)
	} else {
		r.Close()
	}
}

// noPrompts fails if the helper asked anything before calling the game.
func noPrompts(t *testing.T, scr *screen) {
	t.Helper()
	for _, asked := range []string{"Enter number (1-30)", "How many sectors", "Press any key to proceed"} {
		if strings.Contains(scr.plain(), asked) {
			t.Errorf("the helper asked %q", asked)
		}
	}
}

// pcScreen reads the helper PC's screen: it is redrawn in place, so
// what matters is what appears after what was already read.
type pcScreen struct {
	t    *testing.T
	scr  *screen
	turn *Turn
	seen int
}

func (p *pcScreen) wait(text string) {
	p.t.Helper()
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		if i := strings.Index(p.scr.plain()[p.seen:], text); i >= 0 {
			p.seen += i + len(text)
			time.Sleep(300 * time.Millisecond) // let the screen finish
			return
		}
		select {
		case <-p.scr.eof:
			p.t.Fatalf("the turn ended waiting for %q:\n%s", text, tail(p.scr.plain()))
		case <-time.After(100 * time.Millisecond):
		}
	}
	p.t.Fatalf("no %q on the helper's screen:\n%s", text, tail(p.scr.plain()))
}

func (p *pcScreen) typ(keys string) {
	p.t.Helper()
	if _, err := p.turn.Write([]byte(keys)); err != nil {
		p.t.Fatal(err)
	}
}

// toCommand answers the game's new-trader questions, shown through the
// helper, until its command prompt.
func (p *pcScreen) toCommand() {
	p.t.Helper()
	answers := []struct{ prompt, keys string }{
		{"Command [", ""},
		{"[Pause]", "\r"},
		{"(B)BS Name", "n"},
		{"What Alias", "Zed\r"},
		{"name your ship", "Probe\r"},
		{"is what you want", "y"},
		{"Confirmed?", "y"},
	}
	for range 100 {
		p.quiet()
		fresh := p.scr.plain()[p.seen:]
		best, at := -1, -1
		for i, a := range answers {
			if j := strings.LastIndex(fresh, a.prompt); j > at {
				best, at = i, j
			}
		}
		if best < 0 {
			continue
		}
		p.seen += at + len(answers[best].prompt)
		if best == 0 {
			return
		}
		p.typ(answers[best].keys)
	}
	p.t.Fatalf("never reached the command prompt:\n%s", tail(p.scr.plain()))
}

// quiet waits for the screen to stop changing.
func (p *pcScreen) quiet() {
	prev, still := p.scr.plain(), 0
	for deadline := time.Now().Add(3 * time.Minute); still < 5 && time.Now().Before(deadline); {
		select {
		case <-p.scr.eof:
			p.t.Fatalf("the turn ended:\n%s", tail(p.scr.plain()))
		case <-time.After(100 * time.Millisecond):
		}
		if cur := p.scr.plain(); cur != prev {
			prev, still = cur, 0
		} else {
			still++
		}
	}
}
