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

func (p playSessions) Open(ctx context.Context, universeID, userID string) (play.Session, error) {
	sess, err := p.s.Open(ctx, universeID, userID)
	switch {
	case errors.Is(err, ErrBusy):
		return nil, play.ErrBusy
	case errors.Is(err, ErrNotMember):
		return nil, play.ErrNotMember
	case errors.Is(err, ErrGameOver):
		return nil, play.ErrGameOver
	case errors.Is(err, ErrNotReady):
		return nil, play.ErrNotReady
	case errors.Is(err, ErrNotFound):
		return nil, play.ErrNotFound
	case errors.Is(err, ErrShuttingDown):
		return nil, play.ErrRestarting
	case err != nil:
		return nil, err
	}
	return sess, nil
}
