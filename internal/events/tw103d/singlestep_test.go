package tw103d

import (
	"slices"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/fixes"
)

// The move action answers the autopilot with Express, and moves next
// door without it, so the single-step backport (which changes only
// Single step) leaves it as it was: Kelvin Helper's Go to and Smart
// move are made of these moves.
func TestMoveWithSingleStep(t *testing.T) {
	p := newPlay(t, "Tester", fixes.SingleStep)
	d := p.do("plot", map[string]any{"to": 500})
	wantOK(t, "plot", d)
	course := path(d)
	d = p.do("move", map[string]any{"sector": course[1]})
	wantOK(t, "move next door", d)
	d = p.do("move", map[string]any{"sector": 500})
	wantOK(t, "move by autopilot", d)
	if num(d, "sector") != 500 || !slices.Equal(path(d), course[1:]) {
		t.Errorf("autopilot = %v, want path %v", d, course[1:])
	}
}
