// Package play is the seam between twmp's web app and a running game: the
// web side connects a caller's terminal to a Session; the server side
// restores the universe, runs the game and holds the turn lease.
package play

import (
	"context"
	"errors"
)

// Sessions starts game sessions.
type Sessions interface {
	// Open starts userID's turn in the universe. It fails with
	// ErrBusy if someone else holds the turn, ErrNotMember if the
	// user hasn't joined.
	Open(ctx context.Context, universeID, userID string) (Session, error)
}

// Session is one caller connected to the game.
type Session interface {
	Read(p []byte) (int, error)  // screen bytes (raw ANSI/CP437) from the game; io.EOF when the game has ended
	Write(p []byte) (int, error) // keystrokes to the game
	Hangup()                     // drop carrier: the game saves and exits; Read then reaches EOF
}

var (
	ErrBusy      = errors.New("play: someone else is taking their turn")
	ErrNotMember = errors.New("play: not a member of this universe")
)
