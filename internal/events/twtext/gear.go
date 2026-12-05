package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

var (
	// "You have 802,555 credits." (class 0 ports, the Emporium), or the
	// port trading line "You have 263 credits and 15 empty cargo holds."
	haveCreditsRe = regexp.MustCompile(`^You have ([\d,]+) credits\b`)
	// "How many Genesis Torpedoes do you want (Max 5) [0] ?", "How many
	// shield armor points do you want to buy (Max 400) [0] ?"
	buyPromptRe = regexp.MustCompile(`^How many (.+?) do you want (?:to buy )?\(Max`)
	// Class 0 ports price holds first: "The cost for 5 more holds is
	// 7,445 credits.", then ask "Are you still interested in buying them?"
	holdsCostRe = regexp.MustCompile(`^The cost for ([\d,]+) more holds is ([\d,]+) credits\.`)
	stillRe     = regexp.MustCompile(`^Are you still interested in buying them\?`)
	// The Emporium's scanners: "Which would you like? (H/D/Quit) D".
	scannerRe   = regexp.MustCompile(`^Which would you like\? \(H/D/Quit\)\s*([HhDd]?)$`)
	installedRe = regexp.MustCompile(`^Ok!  We'll get that sent over to your ship`)
	// The Emporium's one-off gadgets: "I can let you have one for 30,000
	// credits, interested?", then "Ok!  We'll get that installed in your
	// ship right away!". The key that chose it names it.
	gadgetRe    = regexp.MustCompile(`^I can let you have one for [\d,]+ credits, interested\?`)
	gadgetOKRe  = regexp.MustCompile(`^Ok!  We'll get that installed in your ship`)
	gadgetItems = map[string]string{"f": "planet_scanner", "y": "psychic_probe", "w": "transwarp"}
)

// buyItems names the Emporium's and class 0 ports' wares as their
// prompts call them.
var buyItems = map[string]string{
	"genesis torpedoes":     "genesis_torpedoes",
	"probes":                "ether_probes",
	"mines":                 "mines",
	"beacons":               "beacons",
	"shield armor points":   "shields",
	"fighters":              "fighters",
	"k-3a fighters":         "fighters",
	"atomic detonators":     "atomic_detonators",
	"corbomite transducers": "corbomite",
	"cloaking units":        "cloaks",
	"mine disruptors":       "mine_disruptors",
	"cargo holds":           "holds",
	"h":                     "holo_scanner",
	"d":                     "density_scanner",
}

// item names a ware for events.
func item(name string) string {
	k := strings.ToLower(strings.TrimSpace(name))
	if v, ok := buyItems[k]; ok {
		return v
	}
	return strings.ReplaceAll(k, " ", "_")
}

// buy returns what the player bought in t, answering prev's prompt.
// credits is what the game last said the player had, before t.
func (d *Decoder) buy(t *events.Turn, prev *events.Turn, credits *int64) *events.Buy {
	if m := scannerRe.FindStringSubmatch(strings.TrimSpace(t.Prompt.Line)); m != nil && m[1] != "" {
		d.scanner = item(m[1])
	} else if m := promptMatch(prev, scannerRe); m != nil && strings.TrimSpace(t.Keys) != "" {
		d.scanner = item(strings.TrimSpace(t.Keys)[:1])
	}
	if _, m := findLine(t.Text, holdsCostRe); m != nil {
		d.holds, _ = atoi(m[1])
	}
	var b *events.Buy
	switch {
	case promptMatch(prev, buyPromptRe) != nil:
		n, ok := answer(prev, t.Keys)
		if !ok || n <= 0 {
			return nil
		}
		b = &events.Buy{Item: item(promptMatch(prev, buyPromptRe)[1]), Count: n}
	case promptMatch(prev, stillRe) != nil && d.holds > 0 && strings.EqualFold(strings.TrimSpace(t.Keys), "y"):
		b = &events.Buy{Item: "holds", Count: d.holds}
	case promptMatch(prev, gadgetRe) != nil && gadgetItems[strings.ToLower(strings.TrimSpace(prev.Keys))] != "" &&
		gadgetOKRe.MatchString(firstLine(t.Text)):
		b = &events.Buy{Item: gadgetItems[strings.ToLower(strings.TrimSpace(prev.Keys))], Count: 1}
	case d.scanner != "" && hasLine(t.Text, installedRe):
		// The choice and Enter typed together echo the choice first.
		b = &events.Buy{Item: d.scanner, Count: 1}
		d.scanner = ""
	default:
		return nil
	}
	// It went through if the game says what the player has left.
	_, m := findLine(t.Text, haveCreditsRe)
	if m == nil {
		return nil
	}
	after, _ := atoi(m[1])
	b.Credits = events.Ptr(int64(after))
	if credits != nil && *credits > int64(after) {
		b.Price = events.Ptr(*credits - int64(after))
	}
	b.Source = events.SourceText
	return b
}

func hasLine(text string, re *regexp.Regexp) bool {
	_, m := findLine(text, re)
	return m != nil
}

// firstLine is text's first line that is not blank.
func firstLine(text string) string {
	for _, l := range lines(text) {
		if l = strings.TrimSpace(l); l != "" && l != "Yes" && l != "No" {
			return l
		}
	}
	return ""
}

// lastCredits returns the last "You have N credits" in text, or nil.
func lastCredits(text string) *int64 {
	var c *int64
	for _, l := range lines(text) {
		if m := haveCreditsRe.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			n, _ := atoi(m[1])
			c = events.Ptr(int64(n))
		}
	}
	return c
}

var (
	deployRe = regexp.MustCompile(`^How many (fighters|mines) do you want defending this sector\?`)
	// "Should they be (D)efensive, (O)ffensive or Charge a (T)oll ?"
	modeRe = regexp.MustCompile(`^Should they be \(D\)efensive`)
	// "Done. You have 1,700 fighter(s) in close support." and "Done. You
	// have 10 mine(s) on board."
	deployedRe = regexp.MustCompile(`^Done\. You have ([\d,]+) (?:fighter\(s\) in close support|mine\(s\) on board)`)
)

var modes = map[string]string{"d": "defensive", "o": "offensive", "t": "toll"}

// deploy returns the fighters or mines the player deployed in t.
func (d *Decoder) deploy(t *events.Turn, prev *events.Turn) *events.Deploy {
	if m := promptMatch(prev, deployRe); m != nil {
		n, ok := answer(prev, t.Keys)
		d.deploying = nil
		if ok {
			d.deploying = &events.Deploy{Item: m[1], Count: n, Sector: sectorOf(d.sector)}
		}
	} else if promptMatch(prev, modeRe) != nil && d.deploying != nil {
		d.deploying.Mode = modes[strings.ToLower(strings.TrimSpace(t.Keys))]
	}
	if d.deploying == nil {
		return nil
	}
	_, m := findLine(t.Text, deployedRe)
	if m == nil {
		return nil
	}
	dep := d.deploying
	d.deploying = nil
	n, _ := atoi(m[1])
	dep.OnBoard = &n
	dep.Source = events.SourceText
	return dep
}
