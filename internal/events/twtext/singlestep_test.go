package twtext

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// A game with the single-step backport (internal/tw103d/fixes) asks
// "Stop in this sector" at every sector a Single step course enters,
// empty ones too. The capture flies three courses on a patched 1.03d:
// scanning at the first stop and stopping (Y) one short of the end; on
// (N) at every stop back to Sol, which arrives without asking; and
// Express chosen at the first stop, which runs on to the end. Every
// sector entered decodes, as entered.
func TestSingleStepBackport(t *testing.T) {
	warpRE := regexp.MustCompile(`(?m)^Auto Warping to sector (\d+)`)
	d := &Decoder{}
	var warped, shown []int
	var course *events.Course
	var asked []string // per course: S stop asked, C Command, - neither
	for _, tr := range turns(t, "103d_single_step.jsonl") {
		ws := warpRE.FindAllStringSubmatch(tr.Text, -1)
		for _, m := range ws {
			n, _ := strconv.Atoi(m[1])
			warped = append(warped, n)
		}
		for _, ev := range d.Turn(tr) {
			switch e := ev.(type) {
			case *events.Sector:
				if len(e.Unparsed) != 0 {
					t.Errorf("sector %d: unparsed %q", e.Sector, e.Unparsed)
				}
				if len(warped) > 0 {
					shown = append(shown, e.Sector)
				}
			case *events.Course:
				course = e
				asked = append(asked, "")
			}
		}
		if len(ws) == 0 || course == nil {
			continue
		}
		// The prompt after each sector entered (Express enters many in
		// one turn).
		switch at := warped[len(warped)-1]; {
		case strings.HasPrefix(tr.Prompt.Line, "Stop in this sector") && at != course.To:
			asked[len(asked)-1] += strings.Repeat("-", len(ws)-1) + "S"
		case tr.Prompt.Kind == events.PromptCommand && at == course.To:
			asked[len(asked)-1] += strings.Repeat("-", len(ws)-1) + "C"
		default:
			t.Errorf("entered %d of course %v, then %q", at, course.Path, tr.Prompt.Line)
		}
	}
	want := []string{"SSSSSSSSSSS", "SSSSSSSSSSSC", "S----------C"}
	if !slices.Equal(asked, want) || !slices.Equal(shown, warped) {
		t.Errorf("asked %q, want %q; sectors entered %v, decoded %v", asked, want, warped, shown)
	}
}
