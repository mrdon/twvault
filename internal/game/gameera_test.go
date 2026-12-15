package game

import (
	"github.com/mrdon/twvault/internal/dos"
	"regexp"
	"strings"
	"testing"
	"time"
)

// A game set in another year keeps its days in step with the host's,
// and its offset and pins count from that year, so moving it on and
// unpinning still only go forward.
func TestSetYear(t *testing.T) {
	dir := t.TempDir()
	if err := SetYear(dir, 2002); err != nil {
		t.Fatal(err)
	}
	host := time.Now()
	want := time.Date(2002, host.Month(), host.Day(), 0, 0, 0, 0, time.Local)
	if got := GameNow(dir).Format("2006-01-02"); got != want.Format("2006-01-02") {
		t.Errorf("game set in 2002: date %s, want %s", got, want.Format("2006-01-02"))
	}
	if n := HostOffset(dir); n != daysBetween(host, want) {
		t.Errorf("host offset %d, want %d", n, daysBetween(host, want))
	}
	if n := DayOffset(dir); n != 0 {
		t.Errorf("a new game in 2002 is %d days ahead of its year", n)
	}

	if err := setDayOffset(dir, 2); err != nil {
		t.Fatal(err)
	}
	if got := GameNow(dir).Format("2006-01-02"); got != day(want, 2) {
		t.Errorf("two days on: %s, want %s", got, day(want, 2))
	}
	if n := HostOffset(dir); n != daysBetween(host, want)+2 {
		t.Errorf("two days on: host offset %d", n)
	}

	// A pin in 2002 is the game's today, not 24 years in the past.
	if err := PinCalendar(dir, want.AddDate(0, 0, 3)); err != nil {
		t.Fatal(err)
	}
	if n := DayOffset(dir); n != 3 {
		t.Errorf("pinned 3 days into 2002: offset %d", n)
	}
	if err := UnpinCalendar(dir); err != nil {
		t.Fatal(err)
	}
	if got := GameNow(dir).Format("2006-01-02"); got != day(want, 3) {
		t.Errorf("unpinned: %s, want it kept at %s", got, day(want, 3))
	}
}

// A 1.03d universe made in 2002 shows 2002's stardates: the year less
// 1988, two digits ("14").
func TestSetYearGame(t *testing.T) {
	if testing.Short() {
		t.Skip("creates a 1.03d universe")
	}
	v, _ := Lookup("1.03d")
	d := Dirs{Data: t.TempDir()}
	if err := d.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	s := &Session{Version: v, GameDir: d.GameDir(v), Caller: Caller{Name: "Tester", Node: 1}}
	if err := SetYear(s.GameDir, 2002); err != nil {
		t.Fatal(err)
	}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatal(err)
	}
	out := &syncBuf{}
	s.Out, s.In = out, dos.NewInput()
	done := make(chan error, 1)
	go func() { done <- s.Run() }()
	for !strings.Contains(out.String(), "ew Name or") {
		text := quiet(out, done)
		if strings.Contains(text, "ew Name or") {
			break
		}
		if text == "" || !strings.Contains(text[max(len(text)-200, 0):], "[Pause]") {
			s.In.Close()
			t.Fatalf("no name prompt:\n%s", tail(out.String()))
		}
		s.In.Write([]byte("\r")) // a [Pause]
	}
	s.In.Close() // hang up
	<-done
	if !regexp.MustCompile(`Daily Journal S\.D\. \d\d/\d\d/14\b`).MatchString(ansiRE.ReplaceAllString(out.String(), "")) {
		t.Errorf("no 2002 stardate (../../14) on entering the game:\n%s", tail(out.String()))
	}
}
