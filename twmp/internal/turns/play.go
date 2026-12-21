package turns

import (
	"context"
	"errors"

	"github.com/mrdon/twvault/twmp/internal/play"
)

// Play adapts the service to the web app's play.Sessions: Go wants the
// exact return type, and the web app speaks play's errors.
func (s *Service) Play() play.Sessions { return playSessions{s} }

type playSessions struct{ s *Service }

var (
	_ play.Forwarder = playSessions{}
	_ play.Loader    = playSessions{}
	_ play.Hanger    = playSessions{}
)

func (p playSessions) HangUpPaused(ctx context.Context, universeID, userID string) (bool, error) {
	return p.s.HangUpPaused(ctx, universeID, userID)
}

func (p playSessions) LoadSave(ctx context.Context, universeID string, seq int, userID string) error {
	return playErr(p.s.LoadSave(ctx, universeID, seq, userID))
}

func (p playSessions) Open(ctx context.Context, universeID, userID string) (play.Session, error) {
	sess, err := p.s.Open(ctx, universeID, userID)
	if err != nil {
		return nil, playErr(err)
	}
	return sess, nil
}

func (p playSessions) FastForward(ctx context.Context, universeID, userID string, report func(play.ForwardStep)) error {
	return playErr(p.s.FastForward(ctx, universeID, userID, report))
}

func playErr(err error) error {
	switch {
	case errors.Is(err, ErrBusy):
		return play.ErrBusy
	case errors.Is(err, ErrNotMember):
		return play.ErrNotMember
	case errors.Is(err, ErrAwaitingChoice):
		return play.ErrAwaitingChoice
	case errors.Is(err, ErrGameOver):
		return play.ErrGameOver
	case errors.Is(err, ErrNotReady):
		return play.ErrNotReady
	case errors.Is(err, ErrNotFound):
		return play.ErrNotFound
	case errors.Is(err, ErrShuttingDown):
		return play.ErrRestarting
	case errors.Is(err, ErrNoForward):
		return play.ErrNoForward
	}
	return err
}
