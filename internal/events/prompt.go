package events

import (
	"regexp"
	"strings"
)

// promptRules classify a prompt line, first match wins. They are meant
// to hold across TradeWars versions; patterns seen only in one version
// say so.
var promptRules = []struct {
	kind string
	re   *regexp.Regexp
}{
	{PromptCIM, regexp.MustCompile(`^:\s*$`)}, // 3.x computer interrogation mode
	{PromptPause, regexp.MustCompile(`(?i)\[pause\]|press any key|<pause>|\[any key\]`)},
	{PromptCommand, regexp.MustCompile(`^Command \[`)},
	{PromptComputer, regexp.MustCompile(`(?i)^Computer command`)},
	{PromptPlanet, regexp.MustCompile(`(?i)^Planet command`)},
	{PromptCitadel, regexp.MustCompile(`(?i)^Citadel command`)},
	{PromptCorp, regexp.MustCompile(`(?i)^Corporate command`)},
	{PromptStardock, regexp.MustCompile(`(?i)<stardock>|stardock.*\(\?`)},
	{PromptPortHaggle, regexp.MustCompile(`^Your offer \[|^How many holds of .* do you want to (buy|sell)`)},
	{PromptYesNo, regexp.MustCompile(`(?i)\(y/n\)|\(yes/no\)|^Display Menu\?`)},
	{PromptMenu, regexp.MustCompile(`(?i)^Enter your choice|\([A-Z0-9]\)\w.*(\[[A-Z0-9]\]|\([A-Z0-9]\)\w)`)},
	{PromptNumber, regexp.MustCompile(`(?i)\[\d+\]\s*\??$|^How many|^To which Sector`)},
	{PromptText, regexp.MustCompile(`(?i)\(\d+ (letters|characters|chars)\)|\[\d+ chars\]|^Enter .*(name|message)|alias|full or partial name`)},
	// Last resort: a question the game takes Y or N for.
	{PromptYesNo, regexp.MustCompile(`^(Is|Are|Do|Does|Did|Should|Will|Would|Shall|Can)\b.*\?$|is what you want\?$`)},
}

// ClassifyPrompt returns the prompt kind of the line a game is waiting
// on (see Prompt).
func ClassifyPrompt(line string) string {
	line = strings.TrimSpace(line)
	for _, r := range promptRules {
		if r.re.MatchString(line) {
			return r.kind
		}
	}
	return PromptUnknown
}
