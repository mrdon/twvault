package victory

import (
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
	def := Defaults(14, 250)
	if err := def.Check(); err != nil {
		t.Fatal(err)
	}
	f := FormFor(&def, 250)
	form := url.Values{"length": {"14"}, "targets_for": {f.For}}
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
