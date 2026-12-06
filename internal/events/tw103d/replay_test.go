package tw103d

import (
	"bufio"
	"encoding/json"
	"fmt"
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
	d := replay(t, "103d_encounter.jsonl", 16, "move", `{"sector":501,"avoided":true}`)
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

func TestReplayFerrengiHail(t *testing.T) {
	// A rival's session: on its way back from Sol a Ferrengi hails it in
	// 648. The move stops there; fleeing (F) fails, and the escape pod
	// carries the trader to 6.
	d := replay(t, "103d_ferrengi_flee.jsonl", 144, "move", `{"sector":40}`)
	if d.OK || d.Reason != events.ReasonBlocked || *d.Sector != 648 {
		t.Errorf("move into the hail: %+v", d)
	}
	d = replay(t, "103d_ferrengi_flee.jsonl", 147, "escape", `{}`)
	if d.OK || d.Reason != events.ReasonBlocked || *d.Sector != 648 {
		t.Errorf("escape at the hail: %+v", d)
	}
	// The pod's sector comes from the player file, which a text capture
	// lacks; only that the flee ended at the command prompt is checked.
	d = replay(t, "103d_ferrengi_flee.jsonl", 147, "retreat", `{}`)
	if !d.OK {
		t.Errorf("retreat (flee): %+v", d)
	}
	// Another: a Ferrengi warps in as the rival arrives, and it gives
	// up its cargo.
	d = replay(t, "103d_ferrengi_surrender.jsonl", 195, "surrender", `{}`)
	if !d.OK {
		t.Errorf("surrender: %+v", d)
	}
}

func TestReplayShipyards(t *testing.T) {
	// A rival at the StarDock in a registered game reads the catalogue,
	// then trades its Merchant Cruiser in for a Colonial Transport.
	d := replay(t, "103d_shipyard_actions.jsonl", 8, "ship_specs", `{}`)
	if !d.OK {
		t.Errorf("ship_specs: %+v", d)
	}
	d = replay(t, "103d_shipyard_actions.jsonl", 32, "buy_ship", `{"ship":"Colonial Transport","name":"Big Hauler"}`)
	if !d.OK || d.Ship == nil || *d.Ship != (events.ShipBought{Class: "Colonial Transport", Name: "Big Hauler", Cost: 54400, TradeIn: 160367}) {
		t.Errorf("buy_ship: %+v %+v", d, d.Ship)
	}
	// Away from the StarDock.
	d = replay(t, "103d_shipyard_actions.jsonl", 5, "buy_ship", `{"ship":"6","name":"X"}`)
	if d.OK || d.Reason != events.ReasonNoPort {
		t.Errorf("buy_ship away from the StarDock: %+v", d)
	}
	if _, err := newActions().New("buy_ship", []byte(`{"ship":"6"}`)); err == nil {
		t.Error("buy_ship with no name: no error")
	}
}

// A rival's session: it pays a toll in 394, where a Ferrengi waits, and
// the Ferrengi hails it at once. The toll is paid; the hail stops the
// ship again, as a move into it does.
func TestReplayTollThenHail(t *testing.T) {
	d := replay(t, "103d_toll_hail.jsonl", 65, "pay_toll", `{}`)
	if d.OK || d.Reason != events.ReasonBlocked || d.Sector == nil || *d.Sector != 394 {
		t.Errorf("pay_toll into a hail: %+v", d)
	}
}

// A rival's session: on a course, the Ferrengi's guards in 250 stop it;
// it destroys them, and the Ferrengi's ship there hails it.
func TestReplayAttackThenHail(t *testing.T) {
	d := replay(t, "103d_attack_hail.jsonl", 115, "attack", `{"fighters":30}`)
	if d.OK || d.Reason != events.ReasonBlocked || d.Sector == nil || *d.Sector != 250 {
		t.Errorf("attack into a hail: %+v", d)
	}
}

// A rival's session: haggling for fuel ore in 159, a Ferrengi warps in
// and hails. The trade is stopped there, as a move would be.
func TestReplayTradeThenHail(t *testing.T) {
	d := replay(t, "103d_trade_hail.jsonl", 77, "trade", `{"buy":{"fuel_ore":60},"haggle":"hard"}`)
	if d.OK || d.Reason != events.ReasonBlocked {
		t.Errorf("trade into a hail: %+v", d)
	}
}

// A sector the player marked to avoid: the game warns ("DANGER! You
// have marked sector 2 to be avoided!") and the move declines, next
// door or by autopilot, unless the caller said avoided. A scratch-universe
// session (December 2026); the warning once flew an escape pod into the
// mines that destroyed the ship, killing the trader.
func TestReplayMoveAvoided(t *testing.T) {
	for _, c := range []struct {
		start int64
		to    int
	}{{11, 2}, {19, 500}} {
		d := replay(t, "103d_move_avoided.jsonl", c.start, "move", fmt.Sprintf(`{"sector":%d}`, c.to))
		if d.OK || d.Reason != events.ReasonAvoided || *d.Sector != 1 {
			t.Errorf("move to avoided %d: %+v", c.to, d)
		}
	}
	d := replay(t, "103d_move_avoided.jsonl", 22, "move", `{"sector":2,"avoided":true}`)
	if !d.OK || *d.Sector != 2 {
		t.Errorf("move to avoided 2, asked to: %+v", d)
	}
}
