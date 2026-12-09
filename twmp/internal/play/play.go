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
type Forwarder interface {
	FastForward(ctx context.Context, universeID, userID string) error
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
}

// Ender is a Session that can say how its game ended, once Read has
// reached io.EOF.
type Ender interface {
	Ending() Ending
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
	ErrNotReady  = errors.New("play: the game isn't ready to play")
	ErrNotFound  = errors.New("play: no such game")
	ErrNoForward = errors.New("play: someone hasn't played today")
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
