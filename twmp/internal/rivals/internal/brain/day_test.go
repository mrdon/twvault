package brain

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/driver"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// A game that exits at login (a ship destroyed where it was left:
// 1.03d throws the trader out until tomorrow) ends the day without
// failing it, so a season goes on.
func TestDayExitAtLogin(t *testing.T) {
	r := &agent.Rival{Name: "Krell Ashfang", W: world.New(), Logf: t.Logf}
	r.D = driver.New(strings.NewReader(""), func([]byte) {}, r.W.Apply)
	out, err := Day(context.Background(), r, func(*agent.Rival) agent.Goal { return nil }, Budget{})
	if err != nil {
		t.Fatalf("the day failed: %v", err)
	}
	if out.Stopped != "the game exited at login" {
		t.Errorf("stopped %q", out.Stopped)
	}
}

// refusing is a goal whose every step is refused.
type refusing struct{}

func (refusing) Name() string { return "colonize" }
func (refusing) Step(context.Context, *agent.Rival) (agent.Status, error) {
	return agent.Running, &agent.Failed{Done: &events.Done{Action: "planet", Reason: events.ReasonRefused,
		Error: "not moved: take colonists"}}
}

// A day that gives up says what failed last: prod's "too many
// failures" logged nothing else, and Terra's drained colonists took a
// replay to find.
func TestDayLastFailure(t *testing.T) {
	pr, pw := io.Pipe()
	defer pw.Close()
	r := &agent.Rival{Name: "Trader Joe", W: world.New(), Logf: t.Logf}
	r.D = driver.New(pr, func([]byte) {}, r.W.Apply)
	var out Outcome
	stopped := play(context.Background(), r, func(*agent.Rival) agent.Goal { return refusing{} }, Budget{Failures: 3}, &out)
	if stopped != "too many failures" || out.Failures != 3 {
		t.Fatalf("stopped %q after %d failures", stopped, out.Failures)
	}
	if want := "colonize: planet: refused (not moved: take colonists)"; out.LastFailure != want {
		t.Errorf("last failure %q, want %q", out.LastFailure, want)
	}
}

// Logging in again the day its ship was destroyed (the stream of a real
// session, December 2026: a self-destruct, then a login): the game
// keeps the trader out 2 days and exits. The day is sat out, not
// failed, and the retold death is no new wreck.
func TestDayLockedOut(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "locked_out_login.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r := &agent.Rival{Name: "Bob Tester", W: world.New(), Logf: t.Logf}
	r.D = driver.New(f, func([]byte) {}, r.W.Apply)
	out, err := Day(context.Background(), r, func(*agent.Rival) agent.Goal { return nil }, Budget{})
	if err != nil {
		t.Fatalf("the day failed: %v", err)
	}
	if out.Stopped != "destroyed, back in 2 days" {
		t.Errorf("stopped %q", out.Stopped)
	}
	if r.W.Wrecked || len(r.W.Wrecks) > 0 {
		t.Errorf("a retold death counted: wrecked %v, wrecks %v", r.W.Wrecked, r.W.Wrecks)
	}
}
