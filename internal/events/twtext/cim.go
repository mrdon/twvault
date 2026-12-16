package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// cimWarpsRe is a line of the computer interrogation mode's warp dump
// (I): a sector, then its warps ("   7    8    2    1    6  190  818"),
// or "   5    0" for a sector the player has not explored (1.03d).
var cimWarpsRe = regexp.MustCompile(`^\s*(\d+)((?:\s+\d+)+)\s*$`)

// cimWarps returns a warps-only sector event, source cim, for each
// explored sector of a CIM warp dump: the turn that answers I at the
// ":" prompt. The dump's lines are only numbers, so they are read only
// in that turn, never elsewhere.
func cimWarps(t *events.Turn) []events.Semantic {
	if t.Prompt.Kind != events.PromptCIM || !strings.EqualFold(strings.TrimSpace(t.Keys), "i") {
		return nil
	}
	var out []events.Semantic
	for _, l := range lines(t.Text) {
		m := cimWarpsRe.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		n, _ := atoi(m[1])
		var ws []int
		for _, f := range strings.Fields(m[2]) {
			if v, ok := atoi(f); ok && v > 0 {
				ws = append(ws, v)
			}
		}
		if len(ws) == 0 {
			continue // not explored: the game shows no warps
		}
		s := &events.Sector{SectorView: events.SectorView{Sector: n}, Warps: ws}
		s.Source = events.SourceCIM
		out = append(out, s)
	}
	return out
}
