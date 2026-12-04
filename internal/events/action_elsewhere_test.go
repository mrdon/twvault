package events

import "testing"

// elsewhere "fail": idle at a prompt the action cannot start at, it
// ends at once, saying where the game waits; the send behind it is not
// held up.
func TestDoElsewhereFail(t *testing.T) {
	l, g, evs := actionLog(t)
	l.Output([]byte("Computer command (?=Help) ? "))
	l.Command([]byte(`{"type":"do","id":"d1","action":"go","sector":"83","elsewhere":"fail"}`))
	l.Command([]byte(`{"type":"send","id":"s1","keys":"q"}`))
	l.Waiting()
	ds := dones(evs())
	if len(ds) != 1 || ds[0]["reason"] != ReasonWrongPrompt || ds[0]["ok"] != false {
		t.Fatalf("dones = %v", ds)
	}
	if len(g.typed) != 1 || g.typed[0] != "q" {
		t.Errorf("typed = %q", g.typed)
	}
}

// elsewhere "escape": escape gets to the command prompt, then the
// action runs.
func TestDoElsewhereEscape(t *testing.T) {
	l, g, evs := actionLog(t)
	l.Output([]byte("Computer command (?=Help) ? "))
	l.Command([]byte(`{"type":"do","id":"d1","action":"go","sector":"83","elsewhere":"escape"}`))
	l.Waiting()
	l.Output([]byte("Q\r\nCommand [TL=00:00:00] (?=Help)? "))
	l.Waiting()
	l.Output([]byte("M\r\nTo which Sector [1] ? "))
	l.Waiting()
	l.Output([]byte("83\r\nCommand [TL=00:00:00] (?=Help)? "))
	l.Waiting()
	want := []string{"q", "m", "83\r"}
	if len(g.typed) != len(want) {
		t.Fatalf("typed = %q, want %q", g.typed, want)
	}
	for i := range want {
		if g.typed[i] != want[i] {
			t.Fatalf("typed = %q, want %q", g.typed, want)
		}
	}
	if ds := dones(evs()); len(ds) != 1 || ds[0]["ok"] != true || ds[0]["action"] != "go" {
		t.Errorf("dones = %v", ds)
	}
}

// At a prompt the action starts at, elsewhere changes nothing; a bad
// value is rejected.
func TestDoElsewhereChecks(t *testing.T) {
	l, g, _ := actionLog(t)
	if err := l.Do(Do{Type: TypeDo, Action: "go", Elsewhere: "later"}, []byte(`{}`)); err == nil {
		t.Error("elsewhere later taken")
	}
	l.Output([]byte("Command [TL=00:00:00] (?=Help)? "))
	l.Command([]byte(`{"type":"do","id":"d1","action":"go","sector":"83","elsewhere":"fail"}`))
	l.Waiting()
	if len(g.typed) != 1 || g.typed[0] != "m" {
		t.Errorf("typed = %q", g.typed)
	}
}
