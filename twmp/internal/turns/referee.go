package turns

import (
	"context"
	"errors"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/tw103d/census"
)

// ErrGameOver: the game has been won, or its end date has passed.
var ErrGameOver = errors.New("this game is over")

// Referee judges the game's win conditions (victory/referee) at each
// census of its files: once a turn's game is saved, and after the
// nightly maintenance a turn ran on waking.
type Referee interface {
	Counted(ctx context.Context, c Count) error
}

// Count is a census of a universe's files, for the referee. It sees
// every trader's records, so only the referee may read it.
type Count struct {
	UniverseID string
	// UserID is the member whose turn took it.
	UserID string
	Census *census.Census
	At     time.Time
}

// takeCensus reads the game's files for the referee, if there is one.
// Its failing loses only the check, never the turn.
func (t *Turn) takeCensus() *Count {
	if t.svc.Referee == nil {
		return nil
	}
	c, err := census.Read(t.gs.GameDir)
	if err != nil {
		log.Error("twmp: census", "universe", t.lease.universeID, "err", err)
		return nil
	}
	return &Count{UniverseID: t.lease.universeID, UserID: t.userID, Census: c, At: time.Now()}
}

// judge hands the saved turn's censuses to the referee: the night's, if
// maintenance ran, then the turn's end. Only a saved turn counts, so
// a census of a state that was never kept never decides anything.
func (t *Turn) judge(night, end *Count) {
	if t.svc.Referee == nil || t.SavedKey() == "" {
		return
	}
	for _, c := range []*Count{night, end} {
		if c == nil {
			continue
		}
		if err := t.svc.Referee.Counted(context.Background(), *c); err != nil {
			log.Error("twmp: judging the census", "universe", t.lease.universeID, "err", err)
		}
	}
}
