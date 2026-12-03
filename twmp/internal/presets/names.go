package presets

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/tw103d/ships"
)

// fitName shortens a ship name to fit 1.03d (ships.CheckName): a
// hand-picked name from fit if there is one, else the first of a few
// steps that makes it fit, each keeping more of the name than the next.
func fitName(n string, fit map[string]string) (string, bool) {
	if f, ok := fit[n]; ok && ships.CheckName(f) == nil {
		return f, true
	}
	steps := []func(string) string{
		// Characters 1.03d's names can't hold: brackets stand in for
		// parentheses, which the event stream reserves.
		strings.NewReplacer("(", "[", ")", "]", "~", "-", ",", "").Replace,
		// Spaces inside decorations: "-=[ SPACEBALL 1 ]=-".
		func(s string) string { return strings.TrimSpace(innerPad.ReplaceAllString(s, "$1$2$3")) },
		// Small words.
		func(s string) string { return strings.Join(strings.Fields(smallWords.Replace(" "+s+" ")), " ") },
		// The decorations themselves.
		func(s string) string { return strings.TrimSpace(edgeSymbols.ReplaceAllString(s, "")) },
		// Whole words off the end, then letters.
		truncWords,
	}
	for _, step := range steps {
		n = step(n)
		if ships.CheckName(n) == nil {
			return n, true
		}
	}
	return "", false
}

var (
	innerPad    = regexp.MustCompile(`^([^A-Za-z0-9 ]+) +(.*?) +([^A-Za-z0-9 ]+)$`)
	edgeSymbols = regexp.MustCompile(`^[^A-Za-z0-9]+|[^A-Za-z0-9.!?']+$`)
	smallWords  = strings.NewReplacer(" With ", " w/ ", " with ", " w/ ", " And ", " & ", " and ", " & ",
		" The ", " ", " the ", " ", " Of ", " ", " of ", " ")
)

func truncWords(s string) string {
	words := strings.Fields(s)
	for len(words) > 1 && len(strings.Join(words, " ")) > ships.MaxName {
		words = words[:len(words)-1]
	}
	out := strings.Join(words, " ")
	if len(out) > ships.MaxName {
		out = strings.TrimSpace(out[:ships.MaxName])
	}
	return out
}
