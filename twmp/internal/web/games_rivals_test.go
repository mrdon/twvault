package web

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/universes"
)

// rivalForm is a posted form with the rivals given as name/preset pairs.
func rivalForm(pairs ...string) url.Values {
	f := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		f.Add("rival_name", pairs[i])
		f.Add("rival_preset", pairs[i+1])
		for _, d := range rivalDials {
			f.Add("rival_"+d.Key, "")
		}
	}
	return f
}

func TestRivalRowsAddAndRemove(t *testing.T) {
	f := rivalForm("Krell", "pirate", "Oro", "baron")
	rows, edited := rivalRowsFromForm(f)
	if edited || len(rows) != 2 || rows[1].Name != "Oro" || rows[1].Preset != "baron" {
		t.Fatalf("rows %+v, edited %v", rows, edited)
	}
	f.Set("add_rival", "1")
	rows, edited = rivalRowsFromForm(f)
	if !edited || len(rows) != 3 || rows[2].Name == "" || rows[2].Name == "Krell" || rows[2].Name == "Oro" || rows[2].Preset != defaultRivalPreset {
		t.Fatalf("after add: %+v, edited %v", rows, edited)
	}
	f.Del("add_rival")
	f.Set("remove_rival", "0")
	rows, edited = rivalRowsFromForm(f)
	if !edited || len(rows) != 1 || rows[0].Name != "Oro" {
		t.Fatalf("after removing the first: %+v", rows)
	}

	// Adding stops at the cap.
	var pairs []string
	for i := range universes.MaxRivals {
		pairs = append(pairs, "Rival "+strconv.Itoa(i), "merchant")
	}
	full := rivalForm(pairs...)
	full.Set("add_rival", "1")
	rows, _ = rivalRowsFromForm(full)
	if len(rows) != universes.MaxRivals {
		t.Errorf("added past the cap: %d rows", len(rows))
	}
	if newRivalsForm(rows).CanAdd() {
		t.Error("the form offers an eleventh rival")
	}
}

func TestRivalsFromRows(t *testing.T) {
	rows, _ := rivalRowsFromForm(rivalForm("  Krell  ", "pirate", "", "merchant"))
	rows[0].Boldness, rows[0].Chattiness = "9", "0"
	rs, problem := rivalsFromRows(rows)
	if problem != "" || len(rs) != 1 {
		t.Fatalf("%v %q: a blank row is left out", rs, problem)
	}
	if rs[0].Dials.Boldness == nil || *rs[0].Dials.Boldness != 9 || *rs[0].Dials.Chattiness != 0 ||
		rs[0].Dials.Loyalty != nil {
		t.Errorf("dials %+v", rs[0].Dials)
	}
	if p := rs[0].Persona(); p.Boldness != 9 || p.Chattiness != 0 || p.Raid == 0 {
		t.Errorf("persona %+v: the dials over the pirate preset", p)
	}
	for _, bad := range []string{"11", "-1", "x"} {
		rows[0].Boldness = bad
		if _, problem := rivalsFromRows(rows); problem == "" {
			t.Errorf("dial %q taken", bad)
		}
	}

	var pairs []string
	for i := range universes.MaxRivals + 1 {
		pairs = append(pairs, "Rival "+strconv.Itoa(i), "merchant")
	}
	rows, _ = rivalRowsFromForm(rivalForm(pairs...))
	if _, problem := rivalsFromRows(rows); !strings.Contains(problem, "at most 10") {
		t.Errorf("eleven rivals: %q", problem)
	}
}

func TestCheckRivals(t *testing.T) {
	ok := []universes.Rival{{Name: "  Krell   the  Bold ", Preset: "pirate"}, {Name: "Oro", Preset: "baron"}}
	if err := universes.CheckRivals(ok); err != nil {
		t.Fatal(err)
	}
	if ok[0].Name != "Krell the Bold" || ok[1].Slot != 1 {
		t.Errorf("tidied %+v", ok)
	}
	for _, c := range []struct {
		name string
		rs   []universes.Rival
		want error
	}{
		{"duplicate ignoring case", []universes.Rival{{Name: "Oro", Preset: "baron"}, {Name: "ORO", Preset: "pirate"}}, universes.ErrRivalTwice},
		{"bad name", []universes.Rival{{Name: "9lives", Preset: "baron"}}, universes.ErrRivalName},
		{"too long", []universes.Rival{{Name: strings.Repeat("a", 21), Preset: "baron"}}, universes.ErrRivalName},
		{"not ASCII", []universes.Rival{{Name: "Zoë", Preset: "baron"}}, universes.ErrRivalName},
		{"no preset", []universes.Rival{{Name: "Oro", Preset: "wizard"}}, universes.ErrRivalPreset},
		{"too many", make([]universes.Rival, universes.MaxRivals+1), universes.ErrTooManyRivals},
	} {
		if err := universes.CheckRivals(c.rs); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	if err := universes.CheckRivals([]universes.Rival{{Name: "Sysop", Preset: "baron"}}); err == nil {
		t.Error("a reserved name was taken")
	}
	seven := 7
	if err := universes.CheckRivals([]universes.Rival{{Name: "Oro", Preset: "baron",
		Dials: universes.Dials{Loyalty: &seven}}}); err != nil {
		t.Error(err)
	}
	eleven := 11
	if err := universes.CheckRivals([]universes.Rival{{Name: "Oro", Preset: "baron",
		Dials: universes.Dials{Loyalty: &eleven}}}); !errors.Is(err, universes.ErrRivalDial) {
		t.Errorf("dial 11: %v", err)
	}
}
