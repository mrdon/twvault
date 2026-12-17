package game

import (
	"bytes"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/replay"
	"github.com/mrdon/twvault/internal/screen"
)

// A session played through a helper records and replays like any other:
// the helper's PC is outside the recording, and what it sends reaches
// the game through the game's gated input queue, which journals it as it
// does a player's keys. So the replay needs no helper.
func TestRecordReplayWithHelper(t *testing.T) {
	if testing.Short() {
		t.Skip("creates a universe and plays a session through a helper")
	}
	v, _ := Lookup("1.03d")
	h, err := LookupHelper("twhelp88")
	if err != nil {
		t.Fatal(err)
	}
	dirs := Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if err := dirs.InstallHelper(h, func(string) {}, nil); err != nil {
		t.Fatal(err)
	}
	s := &Session{Version: v, GameDir: dirs.GameDir(v), Caller: Caller{Name: "Tester", Node: 1},
		Helper: &h, HelperDir: dirs.HelperDir(h)}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatal(err)
	}
	rec := filepath.Join(t.TempDir(), "s.twrec")
	var evs1 bytes.Buffer
	screen := &syncBuf{}
	kbd := dos.NewInput()
	s.Out, s.In, s.Record = screen, kbd, rec
	s.Events = events.New(&evs1, events.Options{})
	done := make(chan error, 1)
	go func() { done <- s.Run() }()

	// At the helper's PC: pick its data file, give the universe's size,
	// and leave its menu, which takes the line and so calls the game.
	seen := 0
	waitScreen(t, screen, done, &seen, "Enter number (1-30)")
	kbd.Write([]byte("1\r"))
	waitScreen(t, screen, done, &seen, "How many sectors")
	kbd.Write([]byte("\r"))
	waitScreen(t, screen, done, &seen, "Press any key")
	kbd.Write([]byte(" "))
	// The game's intro and first question, answered through the helper;
	// then hang up.
	for range 2 {
		waitScreen(t, screen, done, &seen, "[Pause]")
		kbd.Write([]byte("\r"))
	}
	waitScreen(t, screen, done, &seen, "(B)BS Name")
	kbd.Write([]byte("n"))
	waitScreen(t, screen, done, &seen, "What Alias")
	kbd.Close()
	if err := <-done; err != nil {
		t.Fatalf("session: %v", err)
	}
	s.Events.Close()

	r, err := replay.Open(rec)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var evs2 bytes.Buffer
	rs := &Session{GameDir: t.TempDir()}
	rs.Events = events.New(&evs2, events.Options{})
	if err := Replay(rs, r, ReplayOptions{}); err != nil {
		t.Fatalf("replay: %v", err)
	}
	rs.Events.Close()
	a, b := comparable(t, evs1.Bytes()), comparable(t, evs2.Bytes())
	if !strings.Contains(strings.Join(a, "\n"), `"keys":"\r"`) {
		t.Fatalf("the game never got the helper's keys:\n%s", strings.Join(a, "\n"))
	}
	for i := range max(len(a), len(b)) {
		if i >= len(a) || i >= len(b) || a[i] != b[i] {
			t.Fatalf("event %d differs:\nrecorded %.400s\nreplayed %.400s", i, at(a, i), at(b, i))
		}
	}
	h1, _ := replay.TreeHash(s.GameDir)
	h2, _ := replay.TreeHash(rs.GameDir)
	if h1 != h2 {
		t.Errorf("game files differ after the replay")
	}
}

var pcANSI = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// pcPlain is the helper's screen output without its escape sequences:
// colour changes split the game's prompts, e.g. "(B)BS Name".
func pcPlain(screen *syncBuf) string { return pcANSI.ReplaceAllString(screen.String(), "") }

// waitScreen waits for the text to appear on the helper's screen after
// *seen, and moves *seen past it; it fails if the session ends first.
// The helper's starfield twinkles while the game writes, so its stars
// can land inside a prompt in the output stream ("[Pa··use]"); a
// prompt the game waits at is also found on the rendered screen, on
// the cursor's line, once new output has come since *seen.
func waitScreen(t *testing.T, out *syncBuf, done chan error, seen *int, text string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			t.Fatalf("session ended waiting for %q: %v\n%s", text, err, tail(out.String()))
		case <-time.After(100 * time.Millisecond):
		}
		plain := pcPlain(out)
		if i := strings.Index(plain[*seen:], text); i >= 0 {
			*seen += i + len(text)
			time.Sleep(300 * time.Millisecond) // let the screen finish
			return
		}
		if len(plain) > *seen && atPrompt(out, text) {
			*seen = len(plain)
			time.Sleep(300 * time.Millisecond)
			return
		}
	}
	t.Fatalf("no %q on the helper's screen:\n%s", text, tail(out.String()))
}

// atPrompt says whether the rendered screen's cursor line shows text.
func atPrompt(out *syncBuf, text string) bool {
	scr := screen.New(screen.Width, screen.Height)
	scr.Write([]byte(out.String()))
	return strings.Contains(scr.CursorLine(), text)
}
