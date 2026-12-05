package events

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// game is a fake game for the input channel: it echoes what is typed
// into the log the way the session's input tap does.
type game struct {
	l     *Log
	typed []string
}

func (g *game) input(p []byte) {
	g.typed = append(g.typed, string(p))
	g.l.Keys(p)
}

func events(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var evs []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var e map[string]any
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("bad line %q: %v", line, err)
		}
		evs = append(evs, e)
	}
	return evs
}

func TestSendRepliedTo(t *testing.T) {
	l, buf, _ := newTestLog()
	g := &game{l: l}
	l.SetInput(g.input)
	l.Output([]byte("Command? "))
	l.Command([]byte(`{"type":"send","id":"a1","keys":"m83\r"}`))
	l.Command([]byte(`{"type":"send","id":"a2","keys":"i"}`))
	if len(g.typed) != 0 {
		t.Fatalf("typed before the game waited: %q", g.typed)
	}
	l.Waiting() // cuts the prompt's turn, then types a1
	if len(g.typed) != 1 || g.typed[0] != "m83\r" {
		t.Fatalf("typed = %q", g.typed)
	}
	l.Waiting() // a1 not yet answered: a2 waits
	l.Output([]byte("M\r\nTo which Sector? 83\r\nCommand? "))
	l.Waiting() // a1's turn, then a2
	l.Output([]byte("I\r\nTrader Name : Tester\r\nCommand? "))
	l.Waiting()
	ts := turns(t, buf)
	if len(ts) != 3 || ts[0].InReplyTo != "" || ts[1].InReplyTo != "a1" || ts[2].InReplyTo != "a2" {
		t.Fatalf("turns = %+v", ts)
	}
	if ts[1].Keys != "m83\r" || ts[2].Keys != "i" {
		t.Errorf("keys = %q, %q", ts[1].Keys, ts[2].Keys)
	}
}

// A send waits while the player is part way through typing a line.
func TestSendWaitsForPlayer(t *testing.T) {
	l, buf, _ := newTestLog()
	g := &game{l: l}
	l.SetInput(g.input)
	l.Output([]byte("To which Sector [1] ? "))
	l.Waiting()
	typeAt(l, "8", "8")
	l.Command([]byte(`{"type":"send","id":"x","keys":"i"}`))
	l.Waiting()
	if len(g.typed) != 0 {
		t.Fatalf("typed into the player's line: %q", g.typed)
	}
	typeAt(l, "\r", "\r\nCommand? ")
	if len(g.typed) != 1 {
		t.Fatalf("typed = %q", g.typed)
	}
	if ts := turns(t, buf); ts[1].InReplyTo != "" || ts[1].Keys != "8\r" {
		t.Errorf("player's turn = %+v", ts[1])
	}
}

func TestCommandErrors(t *testing.T) {
	l, buf, _ := newTestLog()
	l.SetInput(func([]byte) {})
	for _, line := range []string{
		`not json`,
		`{"type":"jump","id":"j"}`,
		`{"id":"n","keys":"x"}`,
		`{"type":"send","id":"k"}`,
		`{"type":"send","id":"e","keys":""}`,
		`{"type":"send","id":"u","keys":"☃"}`,
		``,
	} {
		l.Command([]byte(line))
	}
	l.Command([]byte(`{"type":"send","id":"ok","keys":"é\r"}`)) // é is CP437 0x82
	l.Exit()
	var ids []string
	for _, e := range events(t, buf) {
		if e["type"] == TypeError {
			if e["error"] == "" {
				t.Errorf("error without a reason: %v", e)
			}
			id, _ := e["id"].(string)
			ids = append(ids, id)
		}
	}
	// "ok" is accepted, then dropped by Exit: the game never waited.
	if got := strings.Join(ids, ","); got != ",j,n,k,e,u,ok" {
		t.Errorf("error ids = %s", got)
	}
	l.Command([]byte(`not json`)) // after exit: ignored
	if evs := events(t, buf); evs[len(evs)-1]["type"] != TypeExit {
		t.Errorf("events after exit: %v", evs[len(evs)-1])
	}
}

func TestSendEncoding(t *testing.T) {
	l, _, _ := newTestLog()
	g := &game{l: l}
	l.SetInput(g.input)
	l.Command([]byte(`{"type":"send","keys":"é\b\u001b\r"}`))
	l.Waiting()
	if len(g.typed) != 1 || g.typed[0] != "\x82\b\x1b\r" {
		t.Errorf("typed = %q", g.typed)
	}
}

// Follow skips what a file already holds and takes lines appended to it.
func TestFollow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "in.jsonl")
	os.WriteFile(path, []byte(`{"type":"send","id":"old","keys":"x"}`+"\n"), 0o644)
	var buf bytes.Buffer
	l := New(&buf, Options{})
	if err := l.Follow(path); err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(`{"type":"send","id":"new","keys":"x"}` + "\n" + `{"type":"send",`)
	f.WriteString(`"id":"bad","keys":"☃"}` + "\n")
	f.Close()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		l.mu.Lock()
		done := len(l.sends) == 1 && strings.Contains(buf.String(), `"id":"bad"`)
		l.mu.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.sends) != 1 || l.sends[0].id != "new" {
		t.Errorf("sends = %+v", l.sends)
	}
	if !strings.Contains(buf.String(), `"id":"bad"`) {
		t.Errorf("no error for the bad line: %s", buf.String())
	}
}

// A queued send or action wakes the machine, so it types the keys at
// its next wait instead of sleeping out an idle poll first; a rejected
// one does not.
func TestQueueWakes(t *testing.T) {
	l, _, _ := newTestLog()
	g := &game{l: l}
	l.SetInput(g.input)
	wakes := 0
	l.SetWake(func() { wakes++ })
	l.Command([]byte(`{"type":"send","id":"a1","keys":"m83\r"}`))
	if wakes != 1 {
		t.Fatalf("wakes after a send = %d, want 1", wakes)
	}
	l.Command([]byte(`{"type":"send","id":"a2","keys":""}`))
	if wakes != 1 {
		t.Fatalf("wakes after a rejected send = %d, want 1", wakes)
	}
}
