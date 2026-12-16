package assist

import "testing"

// Every action the helper offers has a kind; an unknown one is Other.
func TestKindOf(t *testing.T) {
	for _, c := range []struct{ section, id, want string }{
		{SectionHere, "pair:2:3", GroupTrade}, {SectionPairs, "pair:2:3", GroupTrade},
		{SectionHere, "trade", GroupTrade}, {SectionHere, "tradeto:3", GroupTrade},
		{SectionHere, "ssm", GroupTrade}, {SectionHere, "autohaggle", GroupTrade},
		{SectionHere, "explore", GroupMove}, {SectionCommands, "goto", GroupMove},
		{SectionCommands, "smartmove", GroupMove}, {SectionCommands, "probe", GroupMove},
		{SectionHere, "attack", GroupFight}, {SectionCommands, "bust", GroupFight},
		{SectionHere, "deposit:4:1:Home", GroupPlanet}, {SectionHere, "haul:4:1:Home", GroupPlanet},
		{SectionPlanets, "colonize:4:1:Home", GroupPlanet}, {SectionPlanets, "movecol", GroupPlanet},
		{SectionHere, "buyscanner", GroupGear},
		{SectionScripts, "script:7", GroupScripts}, {SectionScripts, "ask", GroupScripts},
		{SectionScripts, "draft:save", GroupScripts}, {"", "script:7", GroupScripts},
		{SectionCommands, "teleport", GroupOther},
	} {
		if got := kindOf(c.section, c.id); got != c.want {
			t.Errorf("kindOf(%q, %q) = %q, want %q", c.section, c.id, got, c.want)
		}
	}
}
