package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/twmp/internal/db"
	"github.com/mrdon/twvault/twmp/internal/feedback"
)

const feedbackUsage = `usage: twmp feedback list [--open|--handled] [n]   newest n entries (default 20), one line each
       twmp feedback show <id>      one entry, state and all, as JSON
       twmp feedback handle <id>    mark it handled (fixed, or nothing to do)
       twmp feedback reopen <id>    mark it open again

Feedback is what a player typed into the box under the play page's
terminal, with the page's and helper's state (docs/helper.md, "Feedback
for agents"). Also at /admin/feedback. Needs DATABASE_URL.`

// feedbackCommand reads the feedback box's entries back, for an agent
// or a person to act on, and marks them handled.
func feedbackCommand(args []string) error {
	if len(args) < 1 {
		return errors.New(feedbackUsage)
	}
	verb, args := args[0], args[1:]
	which := feedback.All
	if verb == "list" && len(args) > 0 && strings.HasPrefix(args[0], "--") {
		switch args[0] {
		case "--open":
			which = feedback.Open
		case "--handled":
			which = feedback.Handled
		default:
			return errors.New(feedbackUsage)
		}
		args = args[1:]
	}
	n := 20
	var id int64
	var err error
	switch verb {
	case "list":
		if len(args) > 1 {
			return errors.New(feedbackUsage)
		}
		if len(args) == 1 {
			if n, err = strconv.Atoi(args[0]); err != nil || n < 1 {
				return errors.New(feedbackUsage)
			}
		}
	case "show", "handle", "reopen":
		if len(args) != 1 {
			return errors.New(feedbackUsage)
		}
		if id, err = strconv.ParseInt(strings.TrimPrefix(args[0], "#"), 10, 64); err != nil {
			return errors.New(feedbackUsage)
		}
	default:
		return errors.New(feedbackUsage)
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	store := &feedback.Store{Pool: pool}
	switch verb {
	case "show":
		e, err := store.Get(ctx, id)
		if err != nil {
			return err
		}
		out, err := json.MarshalIndent(e, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(out))
		return nil
	case "handle", "reopen":
		if err := store.SetHandled(ctx, id, verb == "handle"); err != nil {
			return err
		}
		fmt.Printf("#%d %s\n", id, map[string]string{"handle": "handled", "reopen": "open"}[verb])
		return nil
	}
	list, err := store.Page(ctx, which, n, 0)
	if err != nil {
		return err
	}
	for _, e := range list {
		body := strings.Join(strings.Fields(e.Body), " ")
		if r := []rune(body); len(r) > 100 {
			body = string(r[:100]) + "…"
		}
		game := e.UniverseID
		if game == "" {
			game = "-"
		}
		status := "open"
		if e.HandledAt != nil {
			status = "handled"
		}
		fmt.Printf("#%d  %s  %-7s  %s  %s/%s  game %s  %s\n", e.ID, e.CreatedAt.Local().Format("2006-01-02 15:04"),
			status, e.Player, e.Layout, e.Skin, game, body)
	}
	return nil
}
