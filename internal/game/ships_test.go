package game

import (
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/tw103d/ships"
)

// Ship class edits reach the game: stats written to SHIPSTAT.DAT show in
// the ship catalog, and a class renamed by patching TW2002.EXE shows when
// a new trader christens their ship and in their ship info.
func TestShipEditsReachTheGame(t *testing.T) {
	if testing.Short() {
		t.Skip("creates a universe and plays a session")
	}
	v, _ := Lookup("1.03d")
	dirs := Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	s := &Session{Version: v, GameDir: dirs.GameDir(v), Caller: Caller{Name: "Tester", Node: 1}}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatal(err)
	}
	all, err := ships.ReadStats(s.GameDir)
	if err != nil {
		t.Fatal(err)
	}
	mc := &all[1]
	mc.MaxHolds, mc.InitHolds, mc.MaxFighters, mc.MaxShields = 71, 17, 2468, 333
	if err := ships.WriteStats(s.GameDir, all); err != nil {
		t.Fatal(err)
	}
	if err := ships.PatchNames(s.GameDir, ships.Renames{1: "Zephyr Clipper"}); err != nil {
		t.Fatal(err)
	}

	out := &syncBuf{}
	s.Out, s.In = out, dos.NewInput()
	done := make(chan error, 1)
	go func() { done <- s.Run() }()
	plan := []string{"i", "c", "c", "q", "q"}
	catalog := []string{"1\r", "l", "l\r"} // L leaves the catalog
	seen := 0
	deadline := time.Now().Add(10 * time.Minute)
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
		case strings.Contains(last, "[Pause]"):
			keys = "\r"
		case strings.Contains(last, "(B)BS Name"):
			keys = "n"
		case strings.Contains(last, "What Alias"):
			keys = "Zed\r"
		case strings.Contains(last, "name your ship"):
			keys = "Probe\r"
		case strings.Contains(last, "is what you want"), strings.Contains(last, "Confirmed?"):
			keys = "y"
		case strings.Contains(last, "ship are you interested"):
			if len(catalog) == 0 {
				t.Fatalf("can't leave the ship catalog:\n%s", tail(text))
			}
			keys, catalog = catalog[0], catalog[1:]
		case strings.HasPrefix(last, "Command [") || strings.HasPrefix(last, "Computer command"):
			if len(plan) == 0 {
				t.Fatalf("plan done but the game is still on:\n%s", tail(text))
			}
			keys, plan = plan[0], plan[1:]
		case strings.Contains(last, "Returning to"):
		default:
			t.Fatalf("no answer for %q:\n%s", last, tail(text))
		}
		if strings.Contains(last, "Returning to") {
			break
		}
		for _, k := range []byte(keys) {
			s.In.Write([]byte{k})
			time.Sleep(20 * time.Millisecond)
		}
	}
	if err := <-done; err != nil {
		t.Fatalf("game: %v", err)
	}
	text := ansiRE.ReplaceAllString(out.String(), "")
	for _, want := range []string{
		"christen your new ", " Zephyr Clipper\r\n", // with the ship's maker before it
		"Ship Info      : ", " Zephyr Clipper Ported=0",
		"Min Holds:    17", "Maximum Holds:    71", "Max Fighters: 2,468", "Maximum Shields:   333",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("game never showed %q", want)
		}
	}
}
