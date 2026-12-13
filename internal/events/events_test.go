package events

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// fakeDecoder reports a status for each turn after a file write.
type fakeDecoder struct{ writes int }

func (d *fakeDecoder) File(op FileOp) {
	if op.Write {
		d.writes++
	}
}

func (d *fakeDecoder) Turn(t *Turn) []Semantic {
	if d.writes == 0 {
		return nil
	}
	d.writes = 0
	s := &Status{Turns: Ptr(5)}
	s.Source = SourceFile
	return []Semantic{s}
}

func run(t *testing.T, opts Options) []map[string]any {
	t.Helper()
	Register(func(Session) Decoder { return &fakeDecoder{} }, "test-version")
	var buf bytes.Buffer
	l := New(&buf, opts)
	l.Start(Session{Version: "test-version", Player: "Tester"}, 1)
	l.Output([]byte("\x1b[2J\x1b[1;1HSector  : 1\r\n"))
	l.File("write", "TWDATA.DAT", 252, []byte{1, 2})
	l.File("write", "TWDATA.DAT", 254, []byte{3})
	l.Output([]byte("Command [TL=00:00:01] (?=Help)? "))
	l.Waiting()
	l.Waiting() // nothing new: no turn
	l.Keys([]byte("q"))
	l.Output([]byte("Q\r\n"))
	l.Exit()
	l.Close()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var e map[string]any
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("bad line %q: %v", line, err)
		}
		if e["v"] != float64(Version) {
			t.Errorf("line without v: %s", line)
		}
		out = append(out, e)
	}
	return out
}

func types(evs []map[string]any) string {
	var ts []string
	for _, e := range evs {
		ts = append(ts, e["type"].(string))
	}
	return strings.Join(ts, ",")
}

func TestLog(t *testing.T) {
	evs := run(t, Options{})
	if got := types(evs); got != "start,turn,status,turn_end,turn,turn_end,exit" {
		t.Fatalf("types = %s", got)
	}
	turn := evs[1]
	if turn["seq"] != float64(1) || evs[4]["seq"] != float64(2) {
		t.Errorf("seqs = %v, %v", turn["seq"], evs[4]["seq"])
	}
	// Each turn ends with its turn_end, after its L2 events.
	if evs[3]["seq"] != float64(1) || evs[5]["seq"] != float64(2) {
		t.Errorf("turn_end seqs = %v, %v", evs[3]["seq"], evs[5]["seq"])
	}
	if evs[2]["seq"] != float64(1) || evs[2]["source"] != "file" {
		t.Errorf("status = %v", evs[2])
	}
	p := turn["prompt"].(map[string]any)
	if p["kind"] != PromptCommand {
		t.Errorf("prompt = %v", p)
	}
	scr := turn["screen"].([]any)
	if len(scr) != 2 || scr[0] != "Sector  : 1" {
		t.Errorf("screen = %q", scr)
	}
	if c := turn["cursor"].([]any); c[0] != float64(1) || c[1] != float64(32) {
		t.Errorf("cursor = %v", c)
	}
	if evs[4]["keys"] != "q" {
		t.Errorf("keys = %v", evs[4]["keys"])
	}
}

func TestLogRaw(t *testing.T) {
	evs := run(t, Options{Raw: true})
	if got := types(evs); got != "start,write,turn,status,turn_end,turn,turn_end,exit" {
		t.Fatalf("types = %s", got)
	}
	// The two writes run on, so are merged.
	if w := evs[1]; w["off"] != float64(252) || w["len"] != float64(3) || w["data"] != "010203" {
		t.Errorf("write = %v", w)
	}
}

// A registered copy ("1.03d-reg") plays the same program, so it gets
// its game's decoder and actions unless it has its own.
func TestRegisteredCopyUsesItsGamesDecoder(t *testing.T) {
	Register(func(Session) Decoder { return &fakeDecoder{} }, "reg-test")
	RegisterActions(func(Session) Actions { return nil }, "reg-test")
	if decoderFor(Session{Version: "reg-test-reg"}) == nil {
		t.Error("no decoder for the registered copy")
	}
	actMu.Lock()
	_, ok := actRegistry[registeredAs("reg-test-reg", actRegistry)]
	actMu.Unlock()
	if !ok {
		t.Error("no actions for the registered copy")
	}
	own := &fakeDecoder{}
	Register(func(Session) Decoder { return own }, "reg-test-reg")
	if decoderFor(Session{Version: "reg-test-reg"}) != own {
		t.Error("a registered copy's own decoder was not used")
	}
}
