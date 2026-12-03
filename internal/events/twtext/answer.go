package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// Many results only make sense with the question they answer: "Done!"
// after "How many Fighters do you want to leave". These helpers read a
// turn's keys as the answer to the previous turn's prompt.

// bracketRe finds the default a prompt offers: "[2500]", "([20] on board)".
var bracketRe = regexp.MustCompile(`\[([\d,]+)\]`)

// answer returns the number the player answered prev's prompt with in
// keys: the digits typed, or the prompt's default when they only
// pressed Enter.
func answer(prev *events.Turn, keys string) (int, bool) {
	k := strings.TrimSpace(strings.TrimRight(keys, "\r\n"))
	if k != "" {
		return atoi(k)
	}
	if prev == nil {
		return 0, false
	}
	if m := bracketRe.FindStringSubmatch(prev.Prompt.Line); m != nil {
		return atoi(m[1])
	}
	return 0, false
}

// promptMatch matches re against the previous turn's prompt line.
func promptMatch(prev *events.Turn, re *regexp.Regexp) []string {
	if prev == nil {
		return nil
	}
	return re.FindStringSubmatch(strings.TrimSpace(prev.Prompt.Line))
}

// findLine returns re's match on the first line of text it matches.
func findLine(text string, re *regexp.Regexp) (string, []string) {
	for _, l := range lines(text) {
		l = strings.TrimSpace(l)
		if m := re.FindStringSubmatch(l); m != nil {
			return l, m
		}
	}
	return "", nil
}

// notice makes a text notice.
func notice(kind, text string) *events.Notice {
	n := &events.Notice{Kind: kind, Text: text}
	n.Source = events.SourceText
	return n
}

// sectorOf is the number of the sector last displayed, or nil.
func sectorOf(s *events.Sector) *int {
	if s == nil {
		return nil
	}
	return events.Ptr(s.Sector)
}
