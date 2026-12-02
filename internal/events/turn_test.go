package events

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// clock is a fake time source for the echo timeout.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newTestLog() (*Log, *bytes.Buffer, *clock) {
	var buf bytes.Buffer
	l := New(&buf, Options{})
	c := &clock{t: time.Unix(1000, 0)}
	l.now = c.now
	return l, &buf, c
}

// turns parses the turn events written so far.
func turns(t *testing.T, buf *bytes.Buffer) []Turn {
	t.Helper()
	var ts []Turn
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if !strings.Contains(line, `"type":"turn"`) {
			continue
		}
		var tu Turn
		if err := json.Unmarshal([]byte(line), &tu); err != nil {
			t.Fatalf("bad line %q: %v", line, err)
		}
		ts = append(ts, tu)
	}
	return ts
}

// typeAt types k at a prompt and lets the game echo it and wait, as a
// line editor does.
func typeAt(l *Log, k, echo string) {
	l.Keys([]byte(k))
	l.Waiting() // the game has not read the key yet
	l.Output([]byte(echo))
	l.Waiting()
	l.Waiting()
}

// A line answer is one turn with the prompt that asked for it, not a turn
// per key echoed.
func TestTurnLineAnswer(t *testing.T) {
	l, buf, _ := newTestLog()
	l.Output([]byte("Command [TL=00:00:00]:[1] (?=Help)? "))
	l.Waiting()
	typeAt(l, "m", "M\r\n<Move>\r\nWarps lead to: 2, 3\r\n\r\nTo which Sector [1] ? ")
	typeAt(l, "8", "8")
	typeAt(l, "4", "4")
	typeAt(l, "\b", "\b \b") // erased
	typeAt(l, "3", "\x1b[1;33m3")
	typeAt(l, "\r", "\r\n\r\nWarping to Sector 83\r\nCommand [TL=00:00:00]:[83] (?=Help)? ")
	ts := turns(t, buf)
	if len(ts) != 3 {
		t.Fatalf("got %d turns: %+v", len(ts), ts)
	}
	if ts[1].Keys != "m" || ts[1].Prompt.Kind != PromptNumber {
		t.Errorf("move turn = keys %q prompt %+v", ts[1].Keys, ts[1].Prompt)
	}
	if ts[2].Keys != "84\b3\r" || !strings.HasPrefix(ts[2].Text, "83\n") {
		t.Errorf("answer turn = keys %q text %q", ts[2].Keys, ts[2].Text)
	}
	if ts[2].Prompt.Kind != PromptCommand || ts[2].Seq != 3 {
		t.Errorf("answer turn = seq %d prompt %+v", ts[2].Seq, ts[2].Prompt)
	}
}

// Single keys the game answers each give a turn.
func TestTurnSingleKeys(t *testing.T) {
	l, buf, _ := newTestLog()
	l.Output([]byte("Do you want to buy (Y/N)? "))
	l.Waiting()
	typeAt(l, "y", "Yes\r\nHow many holds [10]? ")
	typeAt(l, "\r", "\r\nAgreed, 10 units.\r\nCommand [TL=00:00:00]:[1] (?=Help)? ")
	typeAt(l, "q", "Q\r\nAre you sure? ")
	if ts := turns(t, buf); len(ts) != 4 || ts[1].Keys != "y" || ts[2].Keys != "\r" || ts[3].Keys != "q" {
		t.Fatalf("turns = %+v", ts)
	}
}

// Keys the game ignores (no output at all) join the next turn.
func TestTurnIgnoredKey(t *testing.T) {
	l, buf, _ := newTestLog()
	l.Output([]byte("Command [TL=00:00:00]:[1] (?=Help)? "))
	l.Waiting()
	typeAt(l, "%", "")
	typeAt(l, "d", "D\r\nSector  : 1\r\nCommand [TL=00:00:00]:[1] (?=Help)? ")
	if ts := turns(t, buf); len(ts) != 2 || ts[1].Keys != "%d" {
		t.Fatalf("turns = %+v", ts)
	}
}

// Output that comes without keys (a message arriving) is a turn.
func TestTurnUnsolicited(t *testing.T) {
	l, buf, _ := newTestLog()
	l.Output([]byte("Command? "))
	l.Waiting()
	l.Output([]byte("\r\nIncoming transmission\r\nCommand? "))
	l.Waiting()
	if ts := turns(t, buf); len(ts) != 2 || ts[1].Keys != "" {
		t.Fatalf("turns = %+v", ts)
	}
}

// A line left half typed is written once input has stopped for
// EchoTimeout, and Exit writes whatever is pending.
func TestTurnEchoTimeout(t *testing.T) {
	l, buf, c := newTestLog()
	l.Output([]byte("To which Sector [1] ? "))
	l.Waiting()
	typeAt(l, "8", "8")
	c.t = c.t.Add(EchoTimeout - time.Millisecond)
	l.Waiting()
	if n := len(turns(t, buf)); n != 1 {
		t.Fatalf("turn cut early: %d turns", n)
	}
	c.t = c.t.Add(time.Millisecond)
	l.Waiting()
	ts := turns(t, buf)
	if len(ts) != 2 || ts[1].Keys != "8" || ts[1].Out != "8" {
		t.Fatalf("turns = %+v", ts)
	}
	typeAt(l, "3", "3")
	l.Exit()
	if ts := turns(t, buf); len(ts) != 3 || ts[2].Keys != "3" {
		t.Fatalf("exit turns = %+v", ts)
	}
}

func TestIsEcho(t *testing.T) {
	for _, c := range []struct {
		out, keys string
		want      bool
	}{
		{"", "8", true},
		{"8", "8", true},
		{"Y", "y", true},
		{"***", "abc", true},
		{"\b \b", "\b", true},
		{"\x1b[32m12\x1b[0m", "12", true},
		{"8", "", false},
		{"", "", false},
		{"\r\n", "\r", false},
		{"Yes", "y", false},
		{"9", "8", false},
		{" ", "8", false},
		{"88888888", "8", false},
		{"\a", "x", false},
	} {
		if got := isEcho([]byte(c.out), []byte(c.keys)); got != c.want {
			t.Errorf("isEcho(%q, %q) = %v", c.out, c.keys, got)
		}
	}
}
