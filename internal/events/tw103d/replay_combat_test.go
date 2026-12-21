package tw103d

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/events/twtext"
)

// Thievery, combat and equipment actions replayed on sessions a person
// played.

func TestReplaySteal(t *testing.T) {
	d := replay(t, "103d_capture_steal.jsonl", 25, "steal", `{"product":"equipment","count":10}`)
	if !d.OK {
		t.Errorf("steal: %+v", d)
	}
	// "max" takes the default, every empty hold; this time the port
	// caught the thief.
	d = replay(t, "103d_capture_steal.jsonl", 52, "steal", `{"product":"fuel_ore","count":"max"}`)
	if d.OK || d.Reason != events.ReasonBusted {
		t.Errorf("busted: %+v", d)
	}
}

func TestReplayRob(t *testing.T) {
	d := replay(t, "103d_port_crimes.jsonl", 9, "rob", `{"credits":200}`)
	if !d.OK {
		t.Errorf("rob: %+v", d)
	}
	// More than the port has: nothing happens.
	d = replay(t, "103d_port_crimes.jsonl", 14, "rob", `{"credits":5000}`)
	if d.OK || d.Reason != events.ReasonRefused {
		t.Errorf("rob too much: %+v", d)
	}
}

func TestReplayAttack(t *testing.T) {
	// Two ships here: no to Bob's, yes to Carol's, destroyed.
	d := replay(t, "103d_attack_ship.jsonl", 5, "attack", `{"who":"carol","fighters":600}`)
	if !d.OK || *d.Sector != 342 {
		t.Errorf("attack Carol: %+v", d)
	}
	// "max" is the most the game allows in one attack.
	d = replay(t, "103d_capture_steal.jsonl", 5, "attack", `{"who":"Alice","fighters":"max"}`)
	if !d.OK {
		t.Errorf("attack Alice: %+v", d)
	}
	// Fighters stopping the ship, all destroyed: back at the command
	// prompt.
	d = replay(t, "103d_attack_fighters.jsonl", 5, "attack", `{"fighters":100}`)
	if !d.OK {
		t.Errorf("attack fighters: %+v", d)
	}
	d = replay(t, "103d_fighters_attack.jsonl", 8, "attack", `{"fighters":300}`)
	if !d.OK {
		t.Errorf("attack Ferrengi fighters: %+v", d)
	}
}

func TestReplayBuySol(t *testing.T) {
	d := replay(t, "103d_hardware_planet.jsonl", 6, "buy", `{"items":{"shields":100,"holds":5}}`)
	if !d.OK || len(d.Bought) != 2 || d.Bought[0].Item != "holds" || d.Bought[1].Count != 100 {
		t.Errorf("buy at Sol: %+v", d)
	}
}

// Two rounds against a port, then 0 to stop: the action's own run.
func TestReplayAttackPort(t *testing.T) {
	d := replay(t, "103d_attack_port.jsonl", 5, "attack_port", `{"fighters":30,"rounds":2}`)
	if !d.OK || *d.Sector != 342 {
		t.Errorf("attack_port: %+v", d)
	}
}

// The Emporium, in its menu's order, "max" beacons, and a scanner
// (a choice, not a count): the action's own run.
func TestReplayBuyEmporium(t *testing.T) {
	d := replay(t, "103d_emporium_buy.jsonl", 8, "buy",
		`{"items":{"mines":2,"ether_probes":1,"beacons":"max","density_scanner":1}}`)
	if !d.OK || len(d.Bought) != 4 || d.Bought[0].Item != "beacons" || d.Bought[0].Count != 48 {
		t.Errorf("buy at the Emporium: %+v", d)
	}
	// Holds, fighters and shields are the StarDock's Shipyards', not the
	// Emporium's: mixed with Emporium gear, refused before docking.
	d = replay(t, "103d_emporium_buy.jsonl", 22, "buy", `{"items":{"shields":5,"mines":1}}`)
	if d.OK || d.Reason != events.ReasonRefused {
		t.Errorf("shields and mines at the StarDock: %+v", d)
	}
	act, err := newActions().New("buy", []byte(`{"items":{"holds":2}}`))
	if err != nil {
		t.Fatal(err)
	}
	b := act.(*buy)
	b.st.view = &events.Sector{SectorView: events.SectorView{Sector: 5, Port: &events.PortSummary{Class: 9}}}
	b.st.sector = 5
	if s := b.begin(); s.Done != nil || b.place != "yards" || s.Keys != "p" {
		t.Errorf("holds at the StarDock: place %q, %+v", b.place, s.Done)
	}
	// Dock, land, the Shipyards, Buy Class 0 Items, holds; then out.
	for _, c := range []struct{ kind, line, want string }{
		{events.PromptMenu, "Enter your choice [T] ?", "s"},
		{events.PromptStardock, "<StarDock> Where to? (?=Help) ?", "s"},
		{events.PromptStardock, "<Shipyards> Your option (?) ?", "p"},
		{events.PromptMenu, "Which item do you wish to buy? (A,B,C,L,?)", "a"},
		{events.PromptMenu, "Which item do you wish to buy? (A,B,C,L,?)", "l"},
		{events.PromptStardock, "<Shipyards> Your option (?) ?", "l"},
		{events.PromptStardock, "<StarDock> Where to? (?=Help) ?", "l"},
	} {
		tr := &events.Turn{Prompt: events.Prompt{Kind: c.kind, Line: c.line}}
		if s := b.Step(tr, nil); s.Keys != c.want {
			t.Errorf("at %q typed %q, want %q", c.line, s.Keys, c.want)
		}
	}
}

// Sol prints how many holds can be bought in its table, with the shop
// menu; the holds prompt itself says no Max.
func TestBuyHoldsMax(t *testing.T) {
	turns := capture(t, "103d_sol_fighters.jsonl")
	act, err := newActions().New("buy", []byte(`{"items":{"holds":"max"}}`))
	if err != nil {
		t.Fatal(err)
	}
	b := act.(*buy)
	for _, tr := range turns {
		if tr.Seq == 7 { // docked: the table and the menu
			b.Step(tr, nil)
		}
	}
	b.cur = "holds"
	if n := b.count("How many Cargo Holds do you want installed?"); n != 55 {
		t.Errorf("max holds = %d, want 55", n)
	}
}

// A new trader's port menu has no Rob: R would mean Trade there, so
// the actions back out with Q.
func TestReplayNoRob(t *testing.T) {
	for _, c := range []struct {
		start        int64
		action, args string
	}{{9, "steal", `{"product":"equipment","count":"max"}`}, {11, "rob", `{"credits":"max"}`}} {
		d := replay(t, "103d_no_rob.jsonl", c.start, c.action, c.args)
		if d.OK || d.Reason != events.ReasonRefused {
			t.Errorf("%s: %+v", c.action, d)
		}
	}
}

// A Ferrengi's hail answered with A: fighters against its ship, which
// is destroyed (a pause, then the command prompt), or which warps out
// with fighters left.
func TestReplayAttackHail(t *testing.T) {
	d := replay(t, "103d_ferrengi_attack.jsonl", 1803, "attack", `{"fighters":"max"}`)
	if !d.OK || *d.Sector != 324 {
		t.Errorf("attack the Ferrengi: %+v", d)
	}
	d = replay(t, "103d_ferrengi_attack_some.jsonl", 477, "attack", `{"fighters":200}`)
	if !d.OK {
		t.Errorf("attack the Ferrengi with some: %+v", d)
	}
	// Who is for a ship at the command prompt, not a hail.
	d = replay(t, "103d_ferrengi_attack.jsonl", 1803, "attack", `{"who":"Bob","fighters":100}`)
	if d.OK || d.Reason != events.ReasonUnexpected {
		t.Errorf("attack the hail with who: %+v", d)
	}
}

// With twvault's steal-holds fix as first written, the swipe prompt
// read two digits: SSM's "100" stole 10 (a captured session; 1.03d
// itself reads three). Once the session has seen that cut echo, a
// count above 99 types 99, with Enter.
func TestStealTypesTwoDigits(t *testing.T) {
	dec := &twtext.Decoder{}
	acts := newActions()
	turns := capture(t, "103d_steal_two_digits.jsonl")
	i := 0
	for ; turns[i].Seq <= 20; i++ { // past the first steal, at the command prompt
		acts.Turn(turns[i], dec.Turn(turns[i]))
	}
	if acts.st.swipeDigits != 2 {
		t.Fatalf("learned %d digits from \"100\" echoed as 10, want 2", acts.st.swipeDigits)
	}
	act, err := acts.New("steal", []byte(`{"product":"equipment","count":100}`))
	if err != nil {
		t.Fatal(err)
	}
	s := act.Step(nil, nil)
	for ; turns[i].Seq < 26; i++ {
		if s.Keys != turns[i].Keys {
			t.Fatalf("typed %q at seq %d; the player typed %q", s.Keys, turns[i].Seq, turns[i].Keys)
		}
		evs := dec.Turn(turns[i])
		acts.Turn(turns[i], evs)
		s = act.Step(turns[i], evs)
	}
	if s.Keys != "99\r" {
		t.Fatalf("at the swipe prompt typed %q, want 99", s.Keys)
	}
}
