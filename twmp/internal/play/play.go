// Package play is the seam between twmp's web app and a running game: the
// web side connects a caller's terminal to a Session; the server side
// restores the universe, runs the game and holds the turn lease.
package play

import (
	"context"
	"errors"
	"io"
)

// Sessions starts game sessions.
type Sessions interface {
	// Open starts userID's turn in the universe. It fails with
	// ErrBusy if someone else holds the turn, ErrNotMember if the
	// user hasn't joined.
	Open(ctx context.Context, universeID, userID string) (Session, error)
}

// Forwarder is Sessions that can fast forward a game a day, once every
// player has played since the day began (ErrNoForward otherwise).
// report, if not nil, gets each step as it happens, from the goroutine
// doing the work. The first step comes only once the game is held and
// may move on: an error before it is a refusal, and nothing changed.
type Forwarder interface {
	FastForward(ctx context.Context, universeID, userID string, report func(ForwardStep)) error
}

// Loader is Sessions that can load one of a game's saves (package
// saves): the owner's, the caller checks. Its refusals are saves'.
type Loader interface {
	LoadSave(ctx context.Context, universeID string, seq int, userID string) error
}

// The kinds of ForwardStep, in the order they come. StepRivals and
// StepRival come only for a game with rivals to play, StepGrant only
// for a rolling game.
const (
	StepRivals   = "rivals"   // who plays, with the turns each is owed
	StepRival    = "rival"    // a rival starts (Done false) or has finished
	StepCalendar = "calendar" // the game's calendar moves on a day
	StepNight    = "night"    // the night's maintenance runs
	StepGrant    = "grant"    // a rolling game's players' grants move
	StepSaved    = "saved"    // the new day is saved: it stands from here
)

// The steps after a player's call (turns.Service.CallEnd), in order;
// StepRivals and StepRival come between StepHelper and StepRivalsSaved
// when rivals play after the call.
const (
	StepSaveGame   = "save_game"   // the player's game is being saved
	StepSaveHelper = "save_helper" // their helper's files
	StepSaveRivals = "save_rivals" // the rivals' moves, once they played
	StepReplay     = "replay"      // the call's recording, for replays
)

// ForwardStep is a step of a fast forward.
type ForwardStep struct {
	Kind   string
	Rivals []RivalOwed // StepRivals
	// StepRival: the rival, the turns it is owed and, once Done, used,
	// with why it stopped or what went wrong. Before Done, a step with
	// Used is how far it has got.
	Rival   string
	Owed    int
	Used    int
	Done    bool
	Stopped string
	Err     string
}

// RivalOwed is a rival and the turns it is owed.
type RivalOwed struct {
	Name string
	Owed int
}

// Session is one caller connected to the game.
type Session interface {
	Read(p []byte) (int, error)  // screen bytes (raw ANSI/CP437) from the game; io.EOF when the game has ended
	Write(p []byte) (int, error) // keystrokes to the game
	Hangup()                     // drop carrier: the game saves and exits; Read then reaches EOF
}

// LocalScreener is a Session whose screen may be a PC's rendered local
// screen (a helper's: UTF-8 with 24-bit colour) instead of the door's
// CP437 output, so the terminal must decode it differently.
type LocalScreener interface {
	LocalScreen() bool
}

// Ending is how a session's game ended for the player, as far as the
// game's event stream showed it.
type Ending struct {
	// TurnsLeft is the player's turns left when they were last shown
	// them; HasTurns says whether they were.
	TurnsLeft int
	HasTurns  bool
	// Destroyed: the player's ship was destroyed and they didn't get
	// away in a pod, so the game threw them out.
	Destroyed bool
	// LockedOut is the days the game keeps the player out, their ship
	// destroyed earlier ("You must wait for 1 day(s) to get back
	// in."): it said so at login and exited. 0 otherwise.
	LockedOut int
}

// Ender is a Session that can say how its game ended, once Read has
// reached io.EOF.
type Ender interface {
	Ending() Ending
}

// Suspender is a Session that can end because the server is
// restarting with the call suspended, to be picked up again: the page
// should call back, and the next server carries on where it stopped.
type Suspender interface {
	Suspended() bool
}

// Hanger is Sessions that can end a player's own call that a server
// restart suspended, without picking it up: it is saved as left, and
// the game is free. False if they had no such call.
type Hanger interface {
	HangUpPaused(ctx context.Context, universeID, userID string) (bool, error)
}

// HelperMarker is a Session that records which helper the play page ran
// for the call ("kelvin"), for the call's log.
type HelperMarker interface {
	MarkHelper(name string)
}

// TurnsReporter is a Session that reports the player's turns left (the
// game's daily turns) each time the game shows a new count.
type TurnsReporter interface {
	TurnsLeft() <-chan int
}

var (
	ErrBusy      = errors.New("play: someone else is taking their turn")
	ErrNotMember = errors.New("play: not a member of this universe")
	ErrGameOver  = errors.New("play: the game is over")
	// ErrAwaitingChoice: the game has a result; its owner chooses
	// whether play goes on (victory.Choose).
	ErrAwaitingChoice = errors.New("play: the game's owner is choosing whether play goes on")
	ErrNotReady       = errors.New("play: the game isn't ready to play")
	ErrNotFound       = errors.New("play: no such game")
	ErrNoForward      = errors.New("play: someone hasn't played today")
	// ErrRestarting is a call refused while the server shuts down: a
	// deploy, which the player should simply retry.
	ErrRestarting = errors.New("play: the server is restarting")
)

// Streamer is a Session a helper can play through as a client: the
// game's event stream (docs/events.md, JSON lines, only what the player
// was shown) and its input channel. ok is false when the session has
// none to offer, as when it is played through a period helper's PC.
type Streamer interface {
	Stream() (events io.Reader, send func(line []byte), ok bool)
}
