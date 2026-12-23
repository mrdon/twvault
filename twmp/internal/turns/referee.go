package turns

import (
	"context"
	"errors"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/saves"
)

// ErrGameOver: the game has been won, or its end date has passed.
var ErrGameOver = errors.New("this game is over")

// ErrAwaitingChoice: the game has a result and waits for its owner to
// keep playing or end it (victory.Choose).
var ErrAwaitingChoice = errors.New("this game's owner is choosing whether play goes on")

// Referee keeps score of the game's wins (package victory). A turn
// shows it the game's files at two moments: after the nightly
// maintenance the turn ran on waking, and once the turn's game is
// saved. turns knows nothing of how games are won.
type Referee interface {
	// Look reads what it needs from the game in dir now, as the files
	// change after. The judgement it returns runs only once the turn is
	// saved, so a state that was never kept decides nothing; nil means
	// nothing to judge.
	Look(dir, universeID, userID string, at time.Time) Judgement
	// SettleGame decides the game if its last day has ended by now. It
	// is asked once the turn that may have ended the day is released.
	SettleGame(ctx context.Context, universeID string, now time.Time) error
}

// Judgement is what a Referee makes of one look at the game's files.
type Judgement = func(context.Context) error

// settleGame has the referee decide the game if its last day has just
// ended. Failing loses nothing: the game's page asks again.
func (s *Service) settleGame(universeID string) {
	if s.Referee == nil {
		return
	}
	if err := s.Referee.SettleGame(context.Background(), universeID, time.Now()); err != nil {
		log.Error("twmp: settling the game", "universe", universeID, "err", err)
	}
}

// look shows the referee the game's files, if there is one.
func (t *Turn) look() Judgement {
	if t.svc.Referee == nil {
		return nil
	}
	return t.svc.Referee.Look(t.gs.GameDir, t.lease.universeID, t.userID, time.Now())
}

// judge runs the saved turn's judgements: the night's, if maintenance
// ran, then the turn's end. Its failing loses only the check, never the
// turn.
func (t *Turn) judge(night, end Judgement) {
	if t.SavedKey() == "" {
		return
	}
	judged := false
	for _, j := range []Judgement{night, end} {
		if j == nil {
			continue
		}
		if err := j(context.Background()); err != nil {
			log.Error("twmp: judging the game", "universe", t.lease.universeID, "err", err)
		}
		judged = true
	}
	if judged {
		t.svc.judged(context.Background(), t.lease.universeID, t.SavedKey())
	}
}

// judged keeps what the referee made of the save key with it
// (saves.Judged), so loading it brings back that progress.
func (s *Service) judged(ctx context.Context, universeID, key string) {
	if err := saves.Judged(ctx, s.Pool, universeID, key); err != nil {
		log.Error("twmp: keeping the judged state with the save", "universe", universeID, "key", key, "err", err)
	}
}
