package brain

import (
	"context"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/driver"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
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
