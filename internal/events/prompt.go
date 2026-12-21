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
	{PromptCIM, regexp.MustCompile(`^:\s*$`)}, // computer interrogation mode (1.03d, 3.x)
	// 1.03d prints CIM's first ":" on the computer prompt's own line:
	// "Computer command (?=Help) ? :".
	{PromptCIM, regexp.MustCompile(`(?i)^Computer command.*\?\s*:\s*$`)},
	{PromptPause, regexp.MustCompile(`(?i)\[pause\]|press any key|<pause>|\[any key\]`)},
	{PromptCommand, regexp.MustCompile(`^Command \[`)},
	{PromptComputer, regexp.MustCompile(`(?i)^Computer command`)},
	{PromptPlanet, regexp.MustCompile(`(?i)^Planet command`)},
	{PromptCitadel, regexp.MustCompile(`(?i)^Citadel command`)},
	{PromptCorp, regexp.MustCompile(`(?i)^Corporate command`)},
	// The StarDock's shops: "<Hardware Emporium> So what are you
	// looking for (?) ?", "<FedPolice> ...", "<Underground> So, what do
	// you want, scum? (?)" (1.03d).
	{PromptStardock, regexp.MustCompile(`(?i)<stardock>|stardock.*\(\?|^<(Hardware Emporium|FedPolice|Galactic Bank|Tavern|Shipyards|Underground)>`)},
	{PromptPortHaggle, regexp.MustCompile(`^Your offer \[|^How many holds of .* do you want to (buy|sell)`)},
	// "(Y/N/Single step/Express)" is the autopilot's: Y or N will do.
	{PromptYesNo, regexp.MustCompile(`(?i)\(y/n[/)]|\(yes/no\)|^Display (Menu|Planet)\?|are you sure .*\?$`)},
	// "(A,B,C,Q,?)", "(H/D/Quit)": a choice of keys.
	{PromptMenu, regexp.MustCompile(`(?i)^Enter your choice|\([A-Z0-9]\)\w.*(\[[A-Z0-9]\]|\([A-Z0-9]\)\w)|\((?:[A-Z?],)+[A-Z?]\)|\([A-Z](?:/[A-Z]\w*)+\)|^Planetary Attack Command|^Qcannon Control Type`)},
	{PromptNumber, regexp.MustCompile(`(?i)\[\d+\]\s*\??$|^How m(any|uch)|^To which Sector|destination for this probe|\(Enter Rank #\)|^What is the destination sector|^Land on which planet|^Which sector do you want to avoid\?|^Which ship are you interested in|^Launch a Photon Missile into which sector|^What sector do you want to warp this planet to\?|^What level do you want \(0-100\)`)},
	// "[-----]" is the field a planet's name is typed into.
	{PromptText, regexp.MustCompile(`(?i)\(\d+ (letters|characters|chars)\)|\[\d+ chars\]|^Enter .*(name|message)|alias|full or partial name|^\[-+\]$`)},
	// Last resort: a question the game takes Y or N for. "I can let you
	// have one for 30,000 credits, interested?" is the Emporium's;
	// "Sysop: Is this a message FROM Tester?" asks the sysop, sending
	// mail (1.03d). The Shipyards: "Still interested ?" after the
	// trade-in offer, "Want to buy it?" (1.03d registered). The course
	// plotter, finding no route around the avoided sectors: "Reload
	// Sector Transit Information and Clear Avoids?" (1.03d). In a
	// citadel: "All Systems Ready, shall we engage?" before a planetary
	// TransWarp, and "Trade with Krell Raider's Merchant Cruiser?" for
	// each ship parked there (registered 1.03d). The Tavern's grimy
	// trader and the Underground's doorman quote theirs: "\"Would ye pay
	// me 600 credits for it?\"", "\"The password will cost ya 0, will ye
	// pay?\"", "\"Can you give me a new password?\"" (1.03d).
	{PromptYesNo, regexp.MustCompile(`^"?(Is|Are|Do|Does|Did|Should|Will|Would|Shall|Can)\b.*\?"?$|will ye pay\?"$|is what you want\?$|, interested\?$|^Sysop: Is this .*\?$|^Still interested \?$|^Want to buy it\?$|^Reload Sector Transit Information and Clear Avoids\?$|shall we engage\?$|^Trade with .*\?$`)},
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

// PartAnswer is what the player has typed so far after a question on
// the prompt line ("How many holds of Fuel Ore do you want to buy
// [20]? 4" gives "4"): the line past its last '?', trimmed. "" when
// nothing is typed, or the line asks nothing.
func PartAnswer(line string) string {
	i := strings.LastIndexByte(line, '?')
	if i < 0 {
		return ""
	}
	return strings.TrimSpace(line[i+1:])
}
