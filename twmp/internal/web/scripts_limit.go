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

func (l *limitedWriter) Write(ctx context.Context, history []assist.Exchange, ask string, view assist.TraderView) (assist.Exchange, error) {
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
	return l.w.Write(ctx, history, ask, view)
}

// used records a call's tokens, even if the Ask was given up on.
func (l *limitedWriter) used(tokens int) { l.s.addTokens(l.userID, tokens) }

func (s *Server) addTokens(userID string, tokens int) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.scripts.AddAskTokens(ctx, userID, tokens); err != nil {
		log.Error("twmp: record ask tokens", "err", err)
	}
}

// limitedAnswerer is a player's "Ask about the game" within the daily
// limits: its own count of questions (sitecfg's QuestionsPerDay), and
// the tokens Ask's limit counts. A question counts once, however many
// tool rounds it takes; each call's tokens count.
type limitedAnswerer struct {
	s      *Server
	userID string
	a      assist.Answerer
}

func (l *limitedAnswerer) Answer(ctx context.Context, q string, view assist.TraderView) (assist.GameAnswer, error) {
	n, err := l.s.site.Int(ctx, sitecfg.QuestionsPerDay)
	var tokens int
	if err == nil {
		tokens, err = l.s.site.Int(ctx, sitecfg.AskTokensPerDay)
	}
	if err == nil {
		err = l.s.scripts.StartQuestion(ctx, l.userID, n, tokens)
	}
	switch {
	case errors.Is(err, scripts.ErrQuestionLimit):
		return assist.GameAnswer{}, err
	case err != nil:
		log.Error("twmp: start question", "err", err)
		return assist.GameAnswer{}, errors.New("couldn't check today's question limit; try again")
	}
	return l.a.Answer(ctx, q, view)
}

func (l *limitedAnswerer) used(tokens int) { l.s.addTokens(l.userID, tokens) }
