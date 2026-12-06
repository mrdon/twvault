package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

var (
	moveAskRe    = regexp.MustCompile(`^To which Sector`)
	avoidWarnRe  = regexp.MustCompile(`marked sector (\d+) to be avoided`)
	warpThereAsk = "Do you really want to warp there?"
	// warpingRe is a move next door typed at the command prompt (the
	// sector number alone): "Warping to Sector 786".
	warpingRe    = regexp.MustCompile(`^(?:Auto )?Warping to [Ss]ector (\d+)`)
	sectorKeysRe = regexp.MustCompile(`^\d+$`)
)

// entering is the sector the ship was warping into when the harm in n
// happened: the autopilot's last "Auto Warping to sector N" (or a
// move typed at the command prompt's "Warping to Sector N") before it,
// the sector typed at "To which Sector" or alone at the command
// prompt, or the avoided sector the player said yes to warping into. Mines, fighters and quasar cannons
// strike on arrival, and a ship they destroy leaves its escape pod in
// the sector it came from, which the screen displays next: without
// this the harm would be put where the pod is (helper QA, December
// 2026: a pod then flown back into the mines was destroyed).
func entering(t, prev *events.Turn, n *events.Notice) *int {
	before := t.Text
	first, _, _ := strings.Cut(n.Text, "\n")
	if i := strings.Index(t.Text, first); i >= 0 {
		before = t.Text[:i]
	}
	if _, m := lastLine(before, warpingRe); m != nil {
		if s, ok := atoi(m[1]); ok {
			return &s
		}
	}
	if prev == nil {
		return nil
	}
	typed := strings.TrimSpace(strings.TrimRight(t.Keys, "\r\n"))
	if promptMatch(prev, moveAskRe) != nil || prev.Prompt.Kind == events.PromptCommand && sectorKeysRe.MatchString(typed) {
		if s, ok := answer(prev, t.Keys); ok {
			return &s
		}
	}
	if strings.HasPrefix(strings.TrimSpace(prev.Prompt.Line), warpThereAsk) {
		if _, m := lastLine(prev.Text, avoidWarnRe); m != nil {
			if s, ok := atoi(m[1]); ok {
				return &s
			}
		}
	}
	return nil
}
