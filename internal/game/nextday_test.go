package game

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/replay"
)

// The next day refills the trader's turns and runs that night's
// maintenance with the add-ons, all on the game's moved-on calendar.
func TestNextDay(t *testing.T) {
	s := modGame(t) // a trader who has played today
	enable(t, s, "roamsd")
	spent := traderTurns(t, s, "Tester")
	visit(t, s)
	if again := traderTurns(t, s, "Tester"); again != spent {
		t.Fatalf("coming back the same day changed the turns %d -> %d", spent, again)
	}
	dock := readTW(t, s, "TWDATA.DAT").int(twStarDockOff)

	var msgs []string
	if err := s.NextDay(func(m string) { msgs = append(msgs, m) }); err != nil {
		t.Fatal(err)
	}
	t.Logf("status: %q", msgs)
	if DayOffset(s.GameDir) != 1 || !MaintainedToday(s.GameDir) {
		t.Fatalf("day offset %d, maintained %v", DayOffset(s.GameDir), MaintainedToday(s.GameDir))
	}
	if moved := readTW(t, s, "TWDATA.DAT").int(twStarDockOff); moved == dock {
		t.Errorf("the night's Roaming StarDock left the StarDock in sector %d", dock)
	} else {
		t.Logf("StarDock moved from sector %d to %d", dock, moved)
	}

	out := visit(t, s)
	fresh := traderTurns(t, s, "Tester")
	if fresh <= spent {
		t.Errorf("turns %d the next day, %d before", fresh, spent)
	}
	t.Logf("turns %d -> %d", spent, fresh)
	// The game's own date is the moved-on one: its daily journal
	// (written by EXTERN) and its greeting agree.
	day := GameNow(s.GameDir).Format("01/02/")
	if !strings.Contains(out, "Daily Journal S.D. "+day) {
		t.Errorf("the journal isn't for %s:\n%s", day, tail(out))
	}
}

// A recording of a game on a moved-on calendar starts on the game's
// date, so its replay sees the same day.
func TestRecordGameDate(t *testing.T) {
	v, _ := Lookup("1.03d")
	s := &Session{Version: v, GameDir: t.TempDir(), Record: filepath.Join(t.TempDir(), "r.twrec")}
	if err := setDayOffset(s.GameDir, 3); err != nil {
		t.Fatal(err)
	}
	w, start, err := s.record(launch{Exe: "TW2002.EXE"})
	if err != nil {
		t.Fatal(err)
	}
	w.Close()
	r, err := replay.Open(s.Record)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	want := time.Now().AddDate(0, 0, 3)
	if d := r.Header().Start.Sub(want); d < -time.Minute || d > time.Minute || !r.Header().Start.Equal(start) {
		t.Errorf("recording starts %v, want about %v", r.Header().Start, want)
	}
}

// traderTurns returns the turns left to the trader whose BBS name is name.
func traderTurns(t *testing.T, s *Session, name string) int {
	t.Helper()
	f := readTW(t, s, "TWDATA.DAT")
	for n := 1; n < 150; n++ {
		r := f.b[playerOff(n):]
		if int(r[42]) == len(name) && bytes.Equal(r[43:43+len(name)], []byte(name)) {
			return f.int(playerOff(n) + 88)
		}
	}
	t.Fatalf("no trader %s", name)
	return 0
}

// visit enters the game as the trader, and quits at the first command
// prompt. It returns what the game showed, without colours.
func visit(t *testing.T, s *Session) string {
	t.Helper()
	out := &syncBuf{}
	s.Out, s.In = out, dos.NewInput()
	done := make(chan error, 1)
	go func() { done <- s.Run() }()
	seen := 0
	deadline := time.Now().Add(5 * time.Minute)
	for time.Now().Before(deadline) {
		text := quiet(out, done)
		if text == "" {
			t.Fatalf("game ended early:\n%s", tail(out.String()))
		}
		fresh := ansiRE.ReplaceAllString(text[seen:], "")
		seen = len(text)
		lines := strings.Split(strings.TrimRight(fresh, " \r\n"), "\n")
		last := strings.TrimSpace(lines[len(lines)-1])
		var keys string
		switch {
		case strings.Contains(last, "Returning to"):
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			return ansiRE.ReplaceAllString(out.String(), "")
		case strings.Contains(last, "[Pause]"):
			keys = "\r"
		case strings.Contains(last, "Confirmed?"):
			keys = "y"
		case strings.HasPrefix(last, "Command ["):
			keys = "q"
		default:
			t.Fatalf("no answer for %q:\n%s", last, tail(text))
		}
		s.In.Write([]byte(keys))
	}
	t.Fatal("the visit took too long")
	return ""
}
