package news

import (
	"regexp"
	"strings"
)

// Entries stored before twtext joined an entry the game broke before
// its date ("... at 02:37:29 PM on", then "12/03/38" as an entry of its
// own) are mended as they are read: the date goes back on its entry, or
// the broken pair is dropped once a later visit stored it whole.
var (
	dangling = regexp.MustCompile(`\s(?:on|at)$`)
	dateOnly = regexp.MustCompile(`^\d\d/\d\d/\d\d$`)
)

func mend(items []Item) []Item {
	whole := map[string]bool{}
	for _, it := range items {
		whole[it.Day+"\x00"+it.Text] = true
	}
	out := items[:0]
	for _, it := range items {
		switch {
		case dateOnly.MatchString(it.Text):
			continue
		case dangling.MatchString(it.Text):
			it.Text += " " + it.Day
			if whole[it.Day+"\x00"+it.Text] {
				continue
			}
		}
		out = append(out, it)
	}
	return out
}

// Body is the entry's text for a list that shows its day beside it: the
// game's own "on 12/03/38" at the end of a line is left out, so the date
// shows once.
func (it Item) Body() string {
	if it.Day == "" {
		return it.Text
	}
	lines := strings.Split(it.Text, "\n")
	for i, l := range lines {
		for _, tail := range []string{", on " + it.Day, " on " + it.Day} {
			if t, ok := strings.CutSuffix(l, tail); ok {
				lines[i] = t
				break
			}
		}
	}
	return strings.Join(lines, "\n")
}
