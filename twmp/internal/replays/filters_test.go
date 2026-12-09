package replays

import (
	"errors"
	"testing"
)

// The picker's fields become filters; anything it doesn't offer is
// refused, so a hand-made form can't store a filter.
func TestFilterForm(t *testing.T) {
	for form, want := range map[FilterForm]string{
		{}:                 "",
		{Screen: "colour"}: "",
		{Speed: "9600", Timelapse: "2", Cut: "1", Screen: "green", CRT: "1"}: "cut_dead_time,baud=9600,timelapse=2,phosphor=green,crt",
		{Speed: "14400"}: "baud=14400",
	} {
		f, err := form.Filters()
		if err != nil || f.String() != want {
			t.Errorf("%+v: %q, %v; want %q", form, f, err, want)
		}
	}
	for _, bad := range []FilterForm{{Speed: "300"}, {Speed: "1200"}, {Speed: "x"}, {Timelapse: "1"},
		{Timelapse: "8"}, {Cut: "on"}, {CRT: "true"}, {Screen: "blue"}, {Screen: "Amber"}} {
		if _, err := bad.Filters(); !errors.Is(err, ErrFilters) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
}
