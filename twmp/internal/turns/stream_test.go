package turns

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
	"github.com/mrdon/twvault/twmp/internal/notebooks"
)

// The built-in helper plays a real turn as a client of its stream:
// it explores through the game's own actions, and its notebook is kept
// for the player's next call.
func TestHelperPlaysThroughTheStream(t *testing.T) {
	svc, key := realService(t)
	ctx := context.Background()
	owner, _ := newPlayer(t, svc.Pool)
	id := newUniverse(t, svc.Pool, key, owner)

	turn, err := svc.OpenTurn(ctx, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	stream, send, ok := turn.Stream()
	if !ok {
		t.Fatal("a direct call offers no stream")
	}
	if _, _, again := turn.Stream(); again {
		t.Fatal("the stream was handed out twice")
	}
	nb := (&notebooks.Store{Pool: svc.Pool, Blobs: svc.Blobs}).For(id, owner)
	var mu sync.Mutex
	var last assist.View
	show := func(v assist.View) { mu.Lock(); last = v; mu.Unlock() }
	view := func() assist.View { mu.Lock(); defer mu.Unlock(); return last }
	inputs := make(chan assist.Input, 1)
	ran := make(chan error, 1)
	go func() {
		ran <- assist.Run(ctx, assist.Link{Events: stream, Send: send}, nb, show, inputs)
	}()

	scr := watchScreen(turn)
	playToCommand(t, scr, turn)
	until := func(what string, ok func(assist.View) bool) assist.View {
		t.Helper()
		deadline := time.Now().Add(2 * time.Minute)
		for time.Now().Before(deadline) {
			if v := view(); ok(v) {
				return v
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("no view %s; last:\n%s", what, textui.Menu(view()))
		return assist.View{}
	}
	ready := until("ready at the command prompt", func(v assist.View) bool { return v.Ready })
	it, ok := textui.Pick(ready, "X")
	if !ok {
		t.Fatalf("no explore command:\n%s", textui.Menu(ready))
	}
	// A new 1.03d ship has no scanner: Explore goes only when told to
	// go blind (F16).
	inputs <- assist.Input{Run: it.ID, Answers: []string{"3", "Yes"}}
	done := until("explored", func(v assist.View) bool { return v.Ready && v.Note != "" })
	if done.Note != "Explored 3 sectors." {
		t.Fatalf("explore ended: %s\n%s", done.Note, tail(scr.plain()))
	}
	// The way back to where it started is known: a report, no action.
	inputs <- assist.Input{Run: "path", Answers: []string{fmt.Sprint(ready.Sector)}}
	path := until("a path", func(v assist.View) bool { return v.Report != nil })
	if r := path.Report.Rows; len(r) != 1 || !strings.HasPrefix(r[0], fmt.Sprintf("%d > ", done.Sector)) || path.Report.Title != fmt.Sprintf("Path to %d", ready.Sector) {
		t.Fatalf("path report %q", r)
	}
	inputs <- assist.Input{Run: "ports"}
	until("the ports", func(v assist.View) bool {
		return v.Report != nil && v.Report.Title == "Ports" || v.Note == "No ports seen."
	})
	endTurn(t, scr, turn)
	if err := <-ran; err != nil {
		t.Fatal(err)
	}

	kept, err := nb.Load(ctx)
	if err != nil || !strings.Contains(string(kept), `"sectors"`) {
		t.Fatalf("notebook not kept: %v %.200s", err, kept)
	}
}
