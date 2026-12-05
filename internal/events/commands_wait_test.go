package events

import (
	"strings"
	"testing"
	"time"
)

// A send waiting for the command prompt is not typed at a Y/N question,
// and is typed once the player answers it.
func TestSendWaitFor(t *testing.T) {
	l, buf, _ := newTestLog()
	g := &game{l: l}
	l.SetInput(g.input)
	l.Output([]byte("Do you want to buy fuel ore (Y/N)? "))
	l.Command([]byte(`{"type":"send","id":"w","keys":"i","wait_for":"command"}`))
	l.Waiting()
	l.Waiting()
	if len(g.typed) != 0 {
		t.Fatalf("typed at a yes/no prompt: %q", g.typed)
	}
	typeAt(l, "n", "No\r\nCommand [TL=00:00:00]:[1] (?=Help)? : ")
	if len(g.typed) != 1 || g.typed[0] != "i" {
		t.Fatalf("typed = %q", g.typed)
	}
	l.Output([]byte("I\r\nTrader Name : Tester\r\nCommand [TL=00:00:00]:[1] (?=Help)? : "))
	l.Waiting()
	ts := turns(t, buf)
	if len(ts) != 3 || ts[1].InReplyTo != "" || ts[2].InReplyTo != "w" {
		t.Fatalf("turns = %+v", ts)
	}
	if ts[0].Prompt.Kind != PromptYesNo || ts[1].Prompt.Kind != PromptCommand {
		t.Errorf("prompts = %s, %s", ts[0].Prompt.Kind, ts[1].Prompt.Kind)
	}
}

// A list of kinds matches any of them; a queued send holds back those
// behind it, so sends are typed in order.
func TestSendWaitForOrder(t *testing.T) {
	l, _, _ := newTestLog()
	g := &game{l: l}
	l.SetInput(g.input)
	l.Output([]byte("Do you want to buy fuel ore (Y/N)? "))
	l.Command([]byte(`{"type":"send","id":"a","keys":"x","wait_for":["computer","command"]}`))
	l.Command([]byte(`{"type":"send","id":"b","keys":"y"}`))
	l.Waiting()
	if len(g.typed) != 0 {
		t.Fatalf("typed out of order: %q", g.typed)
	}
	typeAt(l, "n", "No\r\nComputer command [TL=00:00:00]:[1] (?=Help)? ")
	if len(g.typed) != 1 || g.typed[0] != "x" {
		t.Fatalf("typed = %q", g.typed)
	}
}

func TestSendTimeout(t *testing.T) {
	l, buf, c := newTestLog()
	g := &game{l: l}
	l.SetInput(g.input)
	l.Output([]byte("Do you want to buy fuel ore (Y/N)? "))
	l.Command([]byte(`{"type":"send","id":"t","keys":"i","wait_for":"command","timeout_ms":1000}`))
	l.Command([]byte(`{"type":"send","id":"n","keys":"n"}`))
	l.Waiting()
	c.t = c.t.Add(999 * time.Millisecond)
	l.Waiting()
	if strings.Contains(buf.String(), `"id":"t"`) {
		t.Fatal("timed out early")
	}
	c.t = c.t.Add(time.Millisecond)
	l.Waiting() // t fails, so n is next and fits any prompt
	if !strings.Contains(buf.String(), `"error":"timed out waiting for a command prompt"`) {
		t.Errorf("no timeout error: %s", buf.String())
	}
	if len(g.typed) != 1 || g.typed[0] != "n" {
		t.Errorf("typed = %q", g.typed)
	}
}

func TestAbort(t *testing.T) {
	l, buf, _ := newTestLog()
	g := &game{l: l}
	l.SetInput(g.input)
	l.Output([]byte("Do you want to buy fuel ore (Y/N)? "))
	l.Command([]byte(`{"type":"send","id":"a","keys":"i","wait_for":"command"}`))
	l.Command([]byte(`{"type":"send","id":"b","keys":"i"}`))
	l.Command([]byte(`{"type":"abort"}`))
	l.Waiting()
	if len(g.typed) != 0 {
		t.Fatalf("typed after abort: %q", g.typed)
	}
	var ids []string
	for _, e := range events(t, buf) {
		if e["type"] == TypeError && e["error"] == "aborted" {
			ids = append(ids, e["id"].(string))
		}
	}
	if strings.Join(ids, ",") != "a,b" {
		t.Errorf("aborted = %v", ids)
	}
}

func TestSendWaitForErrors(t *testing.T) {
	l, buf, _ := newTestLog()
	l.SetInput(func([]byte) {})
	l.Command([]byte(`{"type":"send","id":"k","keys":"i","wait_for":"lobby"}`))
	l.Command([]byte(`{"type":"send","id":"n","keys":"i","wait_for":7}`))
	l.Command([]byte(`{"type":"send","id":"m","keys":"i","timeout_ms":-1}`))
	var ids []string
	for _, e := range events(t, buf) {
		if e["type"] == TypeError {
			ids = append(ids, e["id"].(string))
		}
	}
	if strings.Join(ids, ",") != "k,n,m" {
		t.Errorf("error ids = %v (%s)", ids, buf.String())
	}
	if len(l.sends) != 0 {
		t.Errorf("queued = %+v", l.sends)
	}
}

// A send accepted before the machine's clock takes over keeps the time
// it had left, though the game's calendar is a day from the wall's.
func TestSendTimeoutAcrossSetClock(t *testing.T) {
	l, buf, c := newTestLog()
	g := &game{l: l}
	l.SetInput(g.input)
	l.Output([]byte("Do you want to buy fuel ore (Y/N)? "))
	l.Command([]byte(`{"type":"send","id":"t","keys":"i","wait_for":"command","timeout_ms":1000}`))
	tomorrow := c.t.AddDate(0, 0, 1)
	l.SetClock(func() time.Time { return tomorrow })
	l.Waiting()
	if strings.Contains(buf.String(), `"id":"t"`) {
		t.Fatalf("timed out at the clock change: %s", buf.String())
	}
	tomorrow = tomorrow.Add(time.Second)
	l.Waiting()
	if !strings.Contains(buf.String(), `"error":"timed out waiting for a command prompt"`) {
		t.Errorf("no timeout a second later: %s", buf.String())
	}
}
