package scripts_test

import (
	"context"
	"sync"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/scripts"
	"github.com/mrdon/twvault/twmp/internal/users"
)

func usageUser(t *testing.T) (*scripts.Store, string) {
	pool := testdb.Open(t)
	u, err := users.Create(context.Background(), pool, "asks-"+testdb.Unique()+"@example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return &scripts.Store{Pool: pool}, u.ID
}

// Asks stop at the daily count, even when they race for the last ones.
func TestAskLimitCount(t *testing.T) {
	s, uid := usageUser(t)
	ctx := context.Background()
	for range 3 {
		if err := s.StartAsk(ctx, uid, 5, 0); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	passed := 0
	for range 10 {
		wg.Go(func() {
			if s.StartAsk(ctx, uid, 5, 0) == nil {
				mu.Lock()
				passed++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if asks, _, _ := s.AskUse(ctx, uid); passed != 2 || asks != 5 {
		t.Fatalf("passed %d, asks %d", passed, asks)
	}
	if err := s.StartAsk(ctx, uid, 5, 0); err != scripts.ErrAskLimit {
		t.Fatalf("over the count: %v", err)
	}
	// Raising the limit (an admin's change) lets more through; 0 is none.
	if err := s.StartAsk(ctx, uid, 6, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.StartAsk(ctx, uid, 0, 0); err != nil {
		t.Fatal(err)
	}
}

// Questions have their own daily count, apart from Ask's, and stop at
// the tokens asks and questions used together.
func TestQuestionLimit(t *testing.T) {
	s, uid := usageUser(t)
	ctx := context.Background()
	for range 2 {
		if err := s.StartQuestion(ctx, uid, 2, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.StartQuestion(ctx, uid, 2, 0); err != scripts.ErrQuestionLimit {
		t.Fatalf("over the count: %v", err)
	}
	if err := s.StartAsk(ctx, uid, 1, 0); err != nil {
		t.Fatalf("questions used up an ask: %v", err)
	}
	if n, _ := s.QuestionUse(ctx, uid); n != 2 {
		t.Fatalf("%d questions", n)
	}
	if asks, _, _ := s.AskUse(ctx, uid); asks != 1 {
		t.Fatalf("%d asks", asks)
	}
	if err := s.AddAskTokens(ctx, uid, 500); err != nil {
		t.Fatal(err)
	}
	if err := s.StartQuestion(ctx, uid, 0, 500); err != scripts.ErrQuestionLimit {
		t.Fatalf("over the tokens: %v", err)
	}
	if err := s.StartQuestion(ctx, uid, 0, 501); err != nil {
		t.Fatal(err)
	}
}

// Once today's tokens reach the limit, no new Ask starts.
func TestAskLimitTokens(t *testing.T) {
	s, uid := usageUser(t)
	ctx := context.Background()
	if err := s.StartAsk(ctx, uid, 30, 1000); err != nil {
		t.Fatal(err)
	}
	if err := s.AddAskTokens(ctx, uid, 600); err != nil {
		t.Fatal(err)
	}
	if err := s.StartAsk(ctx, uid, 30, 1000); err != nil {
		t.Fatal(err)
	}
	if err := s.AddAskTokens(ctx, uid, 400); err != nil {
		t.Fatal(err)
	}
	if err := s.StartAsk(ctx, uid, 30, 1000); err != scripts.ErrAskLimit {
		t.Fatalf("over the tokens: %v", err)
	}
	if asks, tokens, _ := s.AskUse(ctx, uid); asks != 2 || tokens != 1000 {
		t.Fatalf("use %d %d", asks, tokens)
	}
}
