package tw103d

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/events/twtext"
)

// Actions checked against sessions a person played (the twtext
// captures): started where the person was, each key an actor types must
// be the key the person typed next, and the turn that came of it is fed
// back, until the actor is done.

func capture(t *testing.T, name string) []*events.Turn {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "twtext", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []*events.Turn
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var tr events.Turn
		if err := json.Unmarshal(sc.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		// As today's rules classify it: some were captured before.
		tr.Prompt.Kind = events.ClassifyPrompt(tr.Prompt.Line)
		out = append(out, &tr)
	}
	return out
}

// replay plays the capture's turns up to and including seq start, then
// runs the action from there.
func replay(t *testing.T, name string, start int64, action string, args string) *events.Done {
	t.Helper()
	dec := &twtext.Decoder{}
	acts := newActions()
	turns := capture(t, name)
	i := 0
	for ; i < len(turns) && turns[i].Seq <= start; i++ {
		acts.Turn(turns[i], dec.Turn(turns[i]))
	}
	act, err := acts.New(action, []byte(args))
	if err != nil {
		t.Fatal(err)
	}
	if k := acts.st.prompt.Kind; len(act.Start()) > 0 && !contains(act.Start(), k) {
		t.Fatalf("%s cannot start at a %s prompt", action, k)
	}
	s := act.Step(nil, nil)
	for s.Done == nil {
		if i >= len(turns) {
			t.Fatalf("%s: the capture ended; it wanted to type %q", action, s.Keys)
		}
		tr := turns[i]
		if s.Keys != tr.Keys {
			t.Fatalf("%s typed %q at seq %d; the player typed %q", action, s.Keys, tr.Seq, tr.Keys)
		}
		evs := dec.Turn(tr)
		acts.Turn(tr, evs)
		s = act.Step(tr, evs)
		i++
	}
	return s.Done
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func TestReplayEncounter(t *testing.T) {
	// Leaving the StarDock, the move into toll fighters is stopped.
	d := replay(t, "103d_encounter.jsonl", 16, "move", `{"sector":501}`)
	if d.OK || d.Reason != events.ReasonBlocked || *d.Sector != 501 {
		t.Errorf("move into fighters: %+v", d)
	}
	d = replay(t, "103d_encounter.jsonl", 19, "retreat", `{}`)
	if !d.OK || *d.Sector != 95 {
		t.Errorf("retreat: %+v", d)
	}
	d = replay(t, "103d_encounter.jsonl", 23, "pay_toll", `{}`)
	if !d.OK || *d.Sector != 501 {
		t.Errorf("pay_toll: %+v", d)
	}
}

func TestReplayLand(t *testing.T) {
	d := replay(t, "103d_planet_cargo.jsonl", 11, "land", `{}`)
	if !d.OK || d.Planet == nil {
		t.Errorf("land: %+v", d)
	}
	d = replay(t, "103d_terra.jsonl", 6, "land", `{}`)
	if !d.OK {
		t.Errorf("land on Terra: %+v", d)
	}
}

// Fighters deployed at Sol: 1.03d skips the mode question, and the
// last line before the prompt is the end of the Intrepid's story.
func TestReplayDeployFedSpace(t *testing.T) {
	d := replay(t, "103d_fed_deploy.jsonl", 6, "deploy", `{"item":"fighters","count":5,"mode":"toll"}`)
	if d.OK || d.Reason != events.ReasonRefused || !strings.Contains(d.Error, "Federation space") {
		t.Errorf("deploy in Federation space: %+v", d)
	}
}

// A new trader's 300 credits do not cover the 18 holds the game
// suggests: the action offers 0, which ends the haggling, then docks
// again for what the credits buy. (Offering the 300 credits against a
// price of 507 got insults forever in a test run.)
func TestReplayTradeOverCredits(t *testing.T) {
	d := replay(t, "103d_trade_over_credits.jsonl", 5, "trade", `{"buy":{"fuel_ore":"max"}}`)
	if !d.OK || len(d.Trades) != 1 || d.Trades[0].Quantity != 12 {
		t.Errorf("trade: %+v", d)
	}
}

func TestReplayCourse(t *testing.T) {
	d := replay(t, "103d_course.jsonl", 6, "plot", `{"to":500}`)
	want := []int{1, 7, 450, 91, 442, 285, 865, 500}
	if !d.OK || len(d.Path) != len(want) {
		t.Errorf("plot: %+v", d)
	}
	d = replay(t, "103d_course.jsonl", 11, "move", `{"sector":500}`)
	if !d.OK || *d.Sector != 500 || len(d.Path) != len(want) {
		t.Errorf("move: %+v", d)
	}
}
