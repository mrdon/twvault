package victory

import (
	"encoding/json"
	"net/url"
	"reflect"
	"strconv"
	"testing"
)

// Every registered win fills the form and reads back from it, and its
// own parameters are checked: what adding a win must keep working.
func TestEveryWinRoundTripsTheForm(t *testing.T) {
	if len(Wins) < 4 {
		t.Fatalf("wins = %v", Wins)
	}
	def := Suggested(14, 250)
	if err := def.Check(); err != nil {
		t.Fatal(err)
	}
	f := FormFor(&def, 250)
	if !f.Time.On || f.Time.Name != "win_time" {
		t.Errorf("time row %+v", f.Time)
	}
	form := url.Values{"length": {"14"}, "targets_for": {f.For}, f.Time.Name: {"1"}}
	for i, row := range f.Rows {
		if row.Win != Wins[i] || !row.On || row.Label != row.Win.Label() {
			t.Errorf("row %d = %+v", i, row)
		}
		form.Set("win_"+string(row.Win), "1")
		for _, in := range append([]Input{row.Amount, row.Hold}, row.Params...) {
			form.Set(in.Name, strconv.FormatInt(in.Value, 10))
		}
	}
	got, bad := ParseForm(form, 250)
	if bad != "" || !reflect.DeepEqual(*got, def) {
		t.Errorf("read back %+v (%q), want %+v", got, bad, def)
	}
	// Time off (no end date) round trips too.
	def.Endless = true
	form.Del(f.Time.Name)
	if got, _ := ParseForm(form, 250); !reflect.DeepEqual(*got, def) || FormFor(got, 250).Time.On {
		t.Errorf("without an end: read back %+v", got)
	}
	for _, w := range Wins {
		c, _ := Lookup(w)
		if c.Describe(Target{Win: w, Amount: 1}) == "" || c.Warn(Target{Win: w}, "Zed") == "" {
			t.Errorf("%s says nothing", w)
		}
		for _, p := range c.Params() {
			tg, _ := def.Target(w)
			*p.Of(&tg) = p.Min - 1
			if c.Check(tg) == nil {
				t.Errorf("%s: %s %d accepted", w, p.Name, p.Min-1)
			}
		}
	}
	form.Set("level_bases", "")
	if _, bad := ParseForm(form, 250); bad != "Planet bases: citadel level needs a number." {
		t.Errorf("missing level: %q", bad)
	}
}

// A new game's form has money off with its target filled in, so a
// creator switches it on with a tick; experience is on, held a day.
func TestFormStartsWithMoneyOff(t *testing.T) {
	f := FormFor(nil, 250)
	rows := map[Win]FormRow{}
	for _, row := range f.Rows {
		rows[row.Win] = row
	}
	if m := rows[Money]; m.On || m.Amount.Value != 12_000_000 {
		t.Errorf("money row = %+v", m)
	}
	if e := rows[Experience]; !e.On || e.Amount.Value != 26_000 || e.Hold.Value != 1 || e.Note == "" {
		t.Errorf("experience row = %+v", e)
	}
	def := Defaults(DefaultLength, 250)
	if !reflect.DeepEqual(FormFor(&def, 250), f) {
		t.Error("the defaults fill the form differently from nil")
	}
	// Ticked and posted as filled in, money is on at its target.
	form := url.Values{"length": {"30"}, "targets_for": {f.For}, "win_money": {"1"},
		"amount_money": {"12000000"}, "hold_money": {"0"}}
	r, bad := ParseForm(form, 250)
	if m, on := r.Target(Money); bad != "" || !on || m.Amount != 12_000_000 {
		t.Errorf("money switched on: %+v %q", r, bad)
	}
	// A held experience target a capped leader keeps through a kill is
	// noted, not refused.
	low := Rules{Days: 30, Targets: []Target{{Win: Experience, Amount: killProof, Hold: 1}}}
	if err := low.Check(); err != nil {
		t.Errorf("28,800 held refused: %v", err)
	}
	if n := FormFor(&low, 250).Rows[2].Note; n != "At 28,800 or less, a leader can keep this through a kill." {
		t.Errorf("note = %q", n)
	}
	low.Targets[0].Hold = 0
	if n := FormFor(&low, 250).Rows[2].Note; n != "" {
		t.Errorf("note on a target won outright: %q", n)
	}
}

// Time is on unless the game has no end date: stored rules from when
// the form said "No end date" map as they are, and Time alone is a way
// to win.
func TestTimeMapsFromEndDate(t *testing.T) {
	var dated, endless Rules
	if err := json.Unmarshal([]byte(`{"days": 30, "targets": []}`), &dated); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"days": 30, "endless": true, "targets": []}`), &endless); err != nil {
		t.Fatal(err)
	}
	if !dated.Timed() || !FormFor(&dated, 250).Time.On {
		t.Error("a game with an end date has Time off")
	}
	if endless.Timed() || FormFor(&endless, 250).Time.On {
		t.Error("a game with no end date has Time on")
	}
	if err := dated.Check(); err != nil {
		t.Errorf("Time alone refused: %v", err)
	}
	if endless.Check() == nil {
		t.Error("no end date and no win accepted")
	}
	if Time.Label() != "Time" {
		t.Errorf("label %q", Time.Label())
	}
	// A new game starts with Time on.
	if !FormFor(nil, 250).Time.On {
		t.Error("new game: Time off")
	}
}
