package web

import (
	"context"
	"errors"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/scripts"
	"github.com/mrdon/twvault/twmp/internal/sitecfg"
)

// limitedWriter is a player's Ask within the daily limits (sitecfg's
// AsksPerDay and AskTokensPerDay, read on each Ask): each Write counts
// one ask before anything is sent, and each call's tokens after.
type limitedWriter struct {
	s      *Server
	userID string
	w      assist.Writer
}

func (l *limitedWriter) Write(ctx context.Context, history []assist.Exchange, ask string) (assist.Exchange, error) {
	asks, err := l.s.site.Int(ctx, sitecfg.AsksPerDay)
	var tokens int
	if err == nil {
		tokens, err = l.s.site.Int(ctx, sitecfg.AskTokensPerDay)
	}
	if err == nil {
		err = l.s.scripts.StartAsk(ctx, l.userID, asks, tokens)
	}
	switch {
	case errors.Is(err, scripts.ErrAskLimit):
		return assist.Exchange{}, err
	case err != nil:
		log.Error("twmp: start ask", "err", err)
		return assist.Exchange{}, errors.New("couldn't check today's Ask limit; try again")
	}
	return l.w.Write(ctx, history, ask)
}

// used records a call's tokens, even if the Ask was given up on.
func (l *limitedWriter) used(tokens int) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := l.s.scripts.AddAskTokens(ctx, l.userID, tokens); err != nil {
		log.Error("twmp: record ask tokens", "err", err)
	}
}
