package scriptai

import (
	"context"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// fakeChat is the model, faked: no API calls in tests.
type fakeChat struct {
	replies []string
	said    []string
}

func (f *fakeChat) say(_ context.Context, text string) (string, error) {
	f.said = append(f.said, text)
	r := f.replies[0]
	f.replies = f.replies[1:]
	return r, nil
}

const good = "meta = {\"name\": \"Hop\"}\n\ndef main(a):\n    move(2)\n"

func TestWriteRepairsOnce(t *testing.T) {
	f := &fakeChat{replies: []string{"```starlark\ndef main(a):\n    move(2)\n```", "Here:\n```starlark\n" + good + "```\n"}}
	w := &Writer{newChat: func() chat { return f }}
	src, err := w.Write(context.Background(), "go to 2")
	if err != nil || src != good {
		t.Fatalf("%q %v", src, err)
	}
	if len(f.said) != 2 || f.said[0] != "Goal: go to 2" || !strings.Contains(f.said[1], "meta") {
		t.Fatalf("said %q", f.said)
	}
	if _, err := assist.ParseScript(src); err != nil {
		t.Fatal(err)
	}
}

func TestWriteGivesUpAfterOneRepair(t *testing.T) {
	f := &fakeChat{replies: []string{"nope", "still nope"}}
	w := &Writer{newChat: func() chat { return f }}
	if _, err := w.Write(context.Background(), "x"); err == nil || !strings.Contains(err.Error(), "doesn't load") {
		t.Fatalf("err %v", err)
	}
}

// The system prompt carries the API and nothing of the game.
func TestSystemPromptHasTheAPI(t *testing.T) {
	if !strings.Contains(system+assist.ScriptAPI, "nearest_unexplored()") {
		t.Fatal("ScriptAPI missing")
	}
}
