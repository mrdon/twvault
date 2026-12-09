package scriptai

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// fakeChat is the model, faked: no API calls in tests.
type fakeChat struct {
	replies []string
	primed  []turn
	said    []string
}

func (f *fakeChat) prime(t []turn) { f.primed = t }

func (f *fakeChat) say(_ context.Context, text string) (string, error) {
	f.said = append(f.said, text)
	r := f.replies[0]
	f.replies = f.replies[1:]
	return r, nil
}

func writer(f *fakeChat) *Writer { return &Writer{newChat: func() chat { return f }} }

const good = "meta = {\"name\": \"Hop\"}\n\ndef main(a):\n    move(2)\n"

func block(src string) string { return "Here:\n```starlark\n" + src + "```\n" }

// A draft calling a builtin that doesn't exist goes back with the
// problem, and the repair is the draft.
func TestWriteRepairsAMisspelledBuiltin(t *testing.T) {
	typo := strings.Replace(good, "move(2)", "mvoe(2)", 1)
	f := &fakeChat{replies: []string{block(typo), block(good)}}
	ex, err := writer(f).Write(context.Background(), nil, "go to 2")
	if err != nil || ex.Source != good || ex.Ask != "go to 2" || len(ex.Warnings) != 0 {
		t.Fatalf("%+v %v", ex, err)
	}
	if len(f.said) != 2 || f.said[0] != "Goal: go to 2" || !strings.Contains(f.said[1], "undefined: mvoe") {
		t.Fatalf("said %q", f.said)
	}
}

// Problems left after two repairs are the draft's warnings, if it
// loads; a draft that still doesn't load is an error.
func TestWriteRepairsTwiceThenWarns(t *testing.T) {
	bad := strings.Replace(good, "move(2)", "trade(sel = \"organics\")", 1)
	f := &fakeChat{replies: []string{block(bad), block(bad), block(bad)}}
	ex, err := writer(f).Write(context.Background(), nil, "sell")
	if err != nil || len(f.said) != 3 || len(ex.Warnings) != 1 || !strings.Contains(ex.Warnings[0], "trade has no argument sel") {
		t.Fatalf("%+v %v (said %d)", ex, err, len(f.said))
	}
	f = &fakeChat{replies: []string{"nope", "still nope", "no"}}
	if _, err := writer(f).Write(context.Background(), nil, "x"); err == nil || !strings.Contains(err.Error(), "doesn't load") {
		t.Fatalf("err %v", err)
	}
}

// A follow-up is sent with the conversation so far, and asks for a
// change to the script, not a new one.
func TestWriteFollowUpCarriesTheConversation(t *testing.T) {
	two := strings.Replace(good, "move(2)", "move(3)", 1)
	f := &fakeChat{replies: []string{block(two)}}
	history := []assist.Exchange{{Ask: "go to 2", Source: good}, {Source: good + "# mine\n"}}
	ex, err := writer(f).Write(context.Background(), history, "go to 3")
	if err != nil || ex.Source != two {
		t.Fatalf("%+v %v", ex, err)
	}
	want := []turn{{"Goal: go to 2", "```starlark\n" + good + "```"},
		{"This is the script as it stands now (I may have edited it).", "```starlark\n" + good + "# mine\n```"}}
	if !slices.Equal(f.primed, want) || !strings.HasPrefix(f.said[0], "Change the script: go to 3") {
		t.Fatalf("primed %q said %q", f.primed, f.said)
	}
}

// The system prompt carries the API and nothing of the game.
func TestSystemPromptHasTheAPI(t *testing.T) {
	if !strings.Contains(system+assist.ScriptAPI, "nearest_unexplored()") {
		t.Fatal("ScriptAPI missing")
	}
}
