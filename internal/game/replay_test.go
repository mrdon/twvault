package game

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
	_ "github.com/mrdon/twvault/internal/events/decoders"
	"github.com/mrdon/twvault/internal/replay"
)

// A recorded 1.03d session (a new trader, moving, port trading with
// haggling, the computer) replays to the same event stream and leaves
// the same game files, byte for byte.
func TestRecordReplay103d(t *testing.T) {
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

	rec := filepath.Join(t.TempDir(), "s.twrec")
	var evs1 bytes.Buffer
	out := &syncBuf{}
	s.Out, s.In, s.Record = out, dos.NewInput(), rec
	s.Events = events.New(&evs1, events.Options{})
	done := make(chan error, 1)
	go func() { done <- s.Run() }()
	play103d(t, out, s.In, done)
	s.Events.Close()
	if err := <-done; err != nil {
		t.Fatalf("game: %v", err)
	}

	r, err := replay.Open(rec)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var evs2 bytes.Buffer
	rs := &Session{GameDir: t.TempDir()}
	rs.Events = events.New(&evs2, events.Options{})
	start := time.Now()
	if err := Replay(rs, r, ReplayOptions{}); err != nil {
		t.Fatalf("replay: %v", err)
	}
	rs.Events.Close()
	t.Logf("replayed in %v", time.Since(start))

	a, b := comparable(t, evs1.Bytes()), comparable(t, evs2.Bytes())
	for _, e := range a {
		if strings.Contains(e, `"type":"turn"`) {
			var x events.Turn
			json.Unmarshal([]byte(e), &x)
			t.Logf("%d %q %s %q", x.Seq, x.Keys, x.Prompt.Kind, x.Prompt.Line)
		}
	}
	if len(a) < 20 {
		t.Fatalf("only %d events recorded", len(a))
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

func at(s []string, i int) string {
	if i < len(s) {
		return s[i]
	}
	return "(none)"
}

// comparable is an event stream without what a replay cannot repeat:
// times, and which helper command a turn answered.
func comparable(t *testing.T, stream []byte) []string {
	var out []string
	for _, line := range bytes.Split(bytes.TrimSpace(stream), []byte("\n")) {
		var e map[string]any
		if err := json.Unmarshal(line, &e); err != nil {
			t.Fatalf("bad event %q", line)
		}
		delete(e, "t")
		delete(e, "in_reply_to")
		b, _ := json.Marshal(e)
		out = append(out, string(b))
	}
	return out
}

var (
	ansiRE  = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
	warpsRE = regexp.MustCompile(`Warps to Sector\(s\) :\s+\(?(\d+)`)
	offerRE = regexp.MustCompile(`Your offer \[(\d+)\] \?\s*$`)
)

// play103d plays a new trader's session by answering what the game shows
// once it goes quiet, with random pauses so keys arrive at varied points.
// It moves first, before a course plot loads the game's warp table, and
// fails if the game warns of an avoided sector (see tw1StaleRAM).
func play103d(t *testing.T, out *syncBuf, in *dos.Input, done chan error) {
	t.Helper()
	playPlan(t, out, in, done, []string{"move", "d", "i", "c", "move", "trade", "move", "trade", "quit"})
}

// playPlan is play103d with the main-prompt steps given: "move", "trade",
// "quit", "stop" (return with the game at its main prompt) or keys to
// type.
func playPlan(t *testing.T, out *syncBuf, in *dos.Input, done chan error, plan []string) {
	t.Helper()
	computer := []string{"t", "f", "q"}
	seen, haggles := 0, 0
	// A move's sector, typed once the game asks for it: keys typed
	// before the prompt can be lost, and a lost digit moves the trader
	// somewhere the autopilot has to plot.
	moveTo := ""
	// About 20s on a desktop, but CI runs every package at once on a
	// small runner and has taken over 3 minutes; go test's own -timeout
	// still catches a real hang.
	deadline := time.Now().Add(10 * time.Minute)
	for time.Now().Before(deadline) {
		text := quiet(out, done)
		if text == "" {
			err := <-done
			done <- err
			t.Fatalf("game ended early (%v):\n%s", err, tail(out.String()))
		}
		fresh := ansiRE.ReplaceAllString(text[seen:], "")
		prev := seen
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
		case strings.Contains(fresh, "to be avoided"):
			// A new trader has no avoids.
			t.Fatalf("game warns of an avoided sector:\n%s", tail(text))
		case strings.Contains(last, "is what you want"), strings.Contains(last, "Confirmed?"):
			keys = "y"
		case strings.Contains(last, "Enter your choice [T]"):
			keys = "t"
		case strings.Contains(last, "How many holds"):
			keys, haggles = "\r", 0
			if strings.Contains(fresh, "We are selling") {
				// The suggested holds can cost more than the
				// player's credits; one hold never does.
				keys = "1\r"
			}
		case offerRE.MatchString(last):
			// Haggle once, then take the port's price.
			n, _ := strconv.Atoi(offerRE.FindStringSubmatch(last)[1])
			keys = "\r"
			if haggles == 0 {
				if strings.Contains(fresh, "We'll buy") {
					n = n * 106 / 100
				} else {
					n = n * 94 / 100
				}
				keys = fmt.Sprintf("%d\r", n)
			}
			haggles++
		case strings.Contains(last, "starting sector"):
			keys = "\r"
		case strings.Contains(last, "destination sector"):
			keys = "500\r"
		case strings.Contains(last, "Clear Avoids?"):
			// The plot found no route to 500: BIGBANG's random warps
			// can leave it out of reach (testdata/103d_no_route).
			keys = "n"
		case strings.HasPrefix(last, "Computer command"):
			keys, computer = computer[0], computer[1:]
		case strings.HasPrefix(last, "Command ["):
			if len(plan) == 0 {
				t.Fatal("plan done but the game is still on")
			}
			step := plan[0]
			plan = plan[1:]
			switch step {
			case "move":
				m := warpsRE.FindAllStringSubmatch(ansiRE.ReplaceAllString(text, ""), -1)
				keys, moveTo = "m", m[len(m)-1][1]
			case "trade":
				keys = "d"
				if strings.Contains(fresh, "Ports   :") && !strings.Contains(fresh, "Class 0") {
					keys = "p"
				}
			case "quit":
				keys = "q"
			case "stop":
				return
			default:
				keys = step
			}
		case strings.HasPrefix(last, "To which Sector") && strings.HasSuffix(last, "?") && moveTo != "":
			keys, moveTo = moveTo+"\r", ""
		case strings.HasPrefix(last, "To which Sector") && strings.HasSuffix(last, "?"):
			// A move's sector is still being typed: keys go one at a
			// time, and a slow CI runner can go quiet between them. Read
			// this output again with the rest.
			seen = prev
			continue
		case strings.Contains(last, "Returning to"):
			return
		default:
			t.Fatalf("no answer for %q:\n%s", last, tail(text))
		}
		time.Sleep(time.Duration(rand.IntN(60)) * time.Millisecond)
		for _, k := range []byte(keys) {
			in.Write([]byte{k})
			time.Sleep(time.Duration(rand.IntN(30)) * time.Millisecond)
		}
	}
	t.Fatalf("session took too long:\n%s", tail(out.String()))
}

// quiet waits until the game's output stops growing, and returns it; ""
// if the game exited first. No output yet is not quiet: a resumed game
// writes nothing until it has caught up, which can take longer than the
// quiet spell, and callers take "" to mean the game is gone.
func quiet(out *syncBuf, done chan error) string {
	last := out.String()
	for still := 0; still < 4 || last == ""; {
		select {
		case err := <-done:
			done <- err
			if s := out.String(); strings.Contains(s, "Returning to") {
				return s
			}
			return ""
		case <-time.After(100 * time.Millisecond):
		}
		if s := out.String(); s != last {
			last, still = s, 0
		} else {
			still++
		}
	}
	return last
}

func tail(s string) string {
	s = ansiRE.ReplaceAllString(s, "")
	return s[max(0, len(s)-1500):]
}

// A game that is silent at first, as a resumed one is while it catches
// up, is still running: quiet waits for its first output rather than
// report it gone (which left playPlan waiting on done forever).
func TestQuietWaitsForFirstOutput(t *testing.T) {
	out, done := &syncBuf{}, make(chan error, 1)
	go func() {
		time.Sleep(600 * time.Millisecond) // past quiet's 400ms spell
		out.Write([]byte("Command [TL=00:00:00]:[1] (?=Help)? :"))
	}()
	if got := quiet(out, done); got == "" {
		t.Fatal("quiet took a slow start for the game's exit")
	}
	done <- nil
	if got := quiet(&syncBuf{}, done); got != "" {
		t.Fatalf("quiet after the game exited: %q", got)
	}
}
