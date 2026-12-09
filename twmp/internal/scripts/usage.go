package scripts

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ErrAskLimit is a player's Ask use for today at a daily limit.
var ErrAskLimit = errors.New("today's Ask limit is used up; it resets at midnight UTC")

// Days are UTC, so a limit resets at the same moment for everyone.
const today = `(now() AT TIME ZONE 'UTC')::date`

// StartAsk counts one Ask for the player today, unless they have
// already started maxAsks or used maxTokens today (0: no limit), when
// it is ErrAskLimit and nothing is counted. One statement, so two Asks
// at once can't both pass the last slot.
func (s *Store) StartAsk(ctx context.Context, userID string, maxAsks, maxTokens int) error {
	if maxAsks < 0 || maxTokens < 0 {
		return fmt.Errorf("scripts: bad limits %d, %d", maxAsks, maxTokens)
	}
	var n int
	err := s.Pool.QueryRow(ctx, `INSERT INTO script_ask_usage (user_id, day, asks)
		VALUES ($1, `+today+`, 1)
		ON CONFLICT (user_id, day) DO UPDATE SET asks = script_ask_usage.asks + 1
		WHERE ($2 = 0 OR script_ask_usage.asks < $2) AND ($3 = 0 OR script_ask_usage.tokens < $3)
		RETURNING asks`, userID, maxAsks, int64(maxTokens)).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAskLimit
	}
	return err
}

// ErrQuestionLimit is a player's game questions for today at a daily
// limit.
var ErrQuestionLimit = errors.New("today's question limit is used up; it resets at midnight UTC")

// StartQuestion counts one "Ask about the game" question for the player
// today, as StartAsk counts an Ask: refused (ErrQuestionLimit) once they
// have asked maxQuestions today or their asks and questions have used
// maxTokens (0: no limit). The tokens are the same day's as Ask's.
func (s *Store) StartQuestion(ctx context.Context, userID string, maxQuestions, maxTokens int) error {
	if maxQuestions < 0 || maxTokens < 0 {
		return fmt.Errorf("scripts: bad limits %d, %d", maxQuestions, maxTokens)
	}
	var n int
	err := s.Pool.QueryRow(ctx, `INSERT INTO script_ask_usage (user_id, day, questions)
		VALUES ($1, `+today+`, 1)
		ON CONFLICT (user_id, day) DO UPDATE SET questions = script_ask_usage.questions + 1
		WHERE ($2 = 0 OR script_ask_usage.questions < $2) AND ($3 = 0 OR script_ask_usage.tokens < $3)
		RETURNING questions`, userID, maxQuestions, int64(maxTokens)).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrQuestionLimit
	}
	return err
}

// QuestionUse is how many game questions the player asked today.
func (s *Store) QuestionUse(ctx context.Context, userID string) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT questions FROM script_ask_usage WHERE user_id = $1 AND day = `+today,
		userID).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return n, err
}

// AddAskTokens adds tokens the API reported to the player's use today.
func (s *Store) AddAskTokens(ctx context.Context, userID string, tokens int) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO script_ask_usage (user_id, day, tokens) VALUES ($1, `+today+`, $2)
		ON CONFLICT (user_id, day) DO UPDATE SET tokens = script_ask_usage.tokens + EXCLUDED.tokens`,
		userID, int64(tokens))
	return err
}

// AskUse is the player's Ask use today.
func (s *Store) AskUse(ctx context.Context, userID string) (asks, tokens int, err error) {
	var t int64
	err = s.Pool.QueryRow(ctx, `SELECT asks, tokens FROM script_ask_usage WHERE user_id = $1 AND day = `+today,
		userID).Scan(&asks, &t)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, nil
	}
	return asks, int(t), err
}
