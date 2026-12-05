package world

import "testing"

// Today's crimes are counted from notices; the port that busted the
// rival is remembered.
func TestCrimeNotices(t *testing.T) {
	w := New()
	w.Here = 42
	for _, l := range []string{
		`{"kind":"stole","count":20,"product":"equipment"}`,
		`{"kind":"stole","count":18,"product":"equipment"}`,
		`{"kind":"busted"}`,
		`{"kind":"planet_destroyed","sector":7}`,
		`{"kind":"jettisoned","count":60,"product":"colonists"}`,
	} {
		w.Apply("notice", []byte(l))
	}
	want := Crime{Jettisoned: true, Steals: 2, Stolen: 38, Busts: 1, Planets: 1}
	if w.Crime != want {
		t.Errorf("crime %+v, want %+v", w.Crime, want)
	}
	if !w.Busted[42] {
		t.Error("the port that busted the rival is not remembered")
	}
}
