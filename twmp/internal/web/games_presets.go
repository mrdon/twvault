package web

import (
	"slices"

	"github.com/mrdon/twvault/twmp/internal/presets"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// presetVictory is how a game from p is won: the preset's length and
// wins at their default targets for turnsPerDay, or the defaults when
// the preset has no say (an edit, or none).
func presetVictory(p presets.Preset, turnsPerDay int) *victory.Rules {
	if p.Wins == nil {
		r := victory.Defaults(victory.DefaultLength, turnsPerDay)
		return &r
	}
	r := victory.Rules{Days: p.Wins.Days, Endless: p.Wins.Endless}
	for _, t := range victory.Suggested(p.Wins.Days, turnsPerDay).Targets {
		if slices.Contains(p.Wins.On, string(t.Win)) {
			r.Targets = append(r.Targets, t)
		}
	}
	return &r
}
