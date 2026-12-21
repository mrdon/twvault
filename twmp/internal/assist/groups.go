package assist

import (
	"cmp"
	"slices"
	"strings"
)

// Groups: a busy spot (a port with a pair, your planet, a ship to
// fight, scripts) offered a dozen actions at once and buried the one
// the player came for (player feedback). Each action item carries the
// kind of thing it does (Item.Group), and the ones that follow from
// where the ship is are marked Likely, so a front end can show those
// and fold the rest under a heading with a count. The rule is small
// and fixed, and only says what is shown first: it never runs or
// picks anything (design-direction.md: automations never choose).

// Group IDs, in the order a View lists them.
const (
	GroupTrade   = "trade"   // pair trading, trade here, Trade →, SSM, Auto-haggle
	GroupMove    = "move"    // explore, go to, smart move, probe
	GroupFight   = "fight"   // attack, planet bust
	GroupPlanet  = "planet"  // deposit, haul, colonize, move colonists
	GroupGear    = "gear"    // ship gear: holds, fighters, shields, scanners
	GroupScripts = "scripts" // the player's scripts, the draft, asking the model
	GroupOther   = "other"   // an action the helper doesn't sort yet
)

// Group is one kind of action in a View, for a front end's heading.
type Group struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Likely: an item in it is Likely, so a front end shows it open.
	Likely bool `json:"likely,omitempty"`
}

var groupOrder = []Group{
	{ID: GroupTrade, Title: "Trade"},
	{ID: GroupMove, Title: "Move"},
	{ID: GroupFight, Title: "Fight"},
	{ID: GroupPlanet, Title: "Planets"},
	{ID: GroupGear, Title: "Gear"},
	{ID: GroupScripts, Title: "Scripts"},
	{ID: GroupOther, Title: "Other"},
}

// likelyOrder is which kind follows from a place, first match wins:
// a ship here to fight is what matters most; then the port (trading is
// the game's loop); then your planet; then the StarDock; else moving on.
var likelyOrder = []string{GroupFight, GroupTrade, GroupPlanet, GroupGear, GroupMove}

// kindOf is an action's kind, by its ID (stable across Views).
func kindOf(section, id string) string {
	if section == SectionScripts {
		return GroupScripts
	}
	name, _, _ := strings.Cut(id, ":")
	switch name {
	case "pair", "trade", "tradeto", "ssm", "sellsteal", "autohaggle":
		return GroupTrade
	case "explore", "goto", "smartmove", "probe", "probesweep":
		return GroupMove
	case "attack", "bust":
		return GroupFight
	case "deposit", "haul", "colonize", "movecol":
		return GroupPlanet
	case "buyscanner", "buygear":
		return GroupGear
	case "script", "draft", "ask", "change", "question", moreScriptsID:
		return GroupScripts
	}
	return GroupOther
}

// markGroups sets each action item's Group and Likely, and the View's
// Groups. Likely are the "here" items of the first kind in likelyOrder
// found there, Again (what the player just did), and the model's draft
// (which waits on the player). Reports and settings are not actions.
func (h *helper) markGroups(v *View) {
	var again string
	if h.again != nil {
		again = h.again.id
	}
	likely := ""
	for _, s := range v.Sections {
		if s.ID != SectionHere {
			continue
		}
		for _, g := range likelyOrder {
			for _, it := range s.Items {
				if it.ID != "again" && kindOf(s.ID, it.ID) == g {
					likely = g
					break
				}
			}
			if likely != "" {
				break
			}
		}
	}
	used := map[string]bool{}
	hot := map[string]bool{}
	for _, s := range v.Sections {
		if unstarrable(s.ID) {
			continue
		}
		for i := range s.Items {
			it := &s.Items[i]
			if it.ID == "again" {
				it.Group = kindOf(s.ID, again)
				it.Likely = true
			} else {
				it.Group = kindOf(s.ID, it.ID)
				it.Likely = s.ID == SectionHere && it.Group == likely || strings.HasPrefix(it.ID, "draft:")
			}
			used[it.Group] = true
			hot[it.Group] = hot[it.Group] || it.Likely
		}
	}
	v.Groups = nil
	for _, g := range groupOrder {
		if used[g.ID] {
			g.Likely = hot[g.ID]
			v.Groups = append(v.Groups, g)
		}
	}
	// The likely kinds lead, so what follows from here is the first
	// thing under the helper's title, not below folded kinds.
	slices.SortStableFunc(v.Groups, func(a, b Group) int {
		return cmp.Compare(btoi(!a.Likely), btoi(!b.Likely))
	})
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
