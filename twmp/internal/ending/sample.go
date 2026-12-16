package ending

// sampleTargets are the prototype's targets, sized to a 30-day game's
// defaults (docs/victories.md).
var sampleTargets = map[string]Target{
	"bases":      {Win: "bases", Label: "Planet bases", Desc: "3 planets with level 4 citadels", Hold: "held 2 days", Amount: 3, Level: 4, HoldDays: 2},
	"experience": {Win: "experience", Label: "Most experience", Desc: "26,000 experience points", Hold: "held 1 day", Amount: 26000, HoldDays: 1},
	"area":       {Win: "area", Label: "Area of control", Desc: "fighters in 75% of sectors, at least 50 in each", Hold: "held 2 days", Amount: 75, Each: 50, HoldDays: 2},
	"capitals":   {Win: "capitals", Label: "Capitals", Desc: "every other trader's capital and their own", Hold: "at a census"},
	"money":      {Win: "money", Label: "Most money", Desc: "12,000,000 credits", Hold: "held 1 day", Amount: 12000000, HoldDays: 1},
	"time":       {Win: "time", Label: "Time", Desc: "the highest score after 30 days", Hold: "when time runs out", Amount: 30},
}

// split divides wealth as the prototype did: 18% aboard, 100,000 in the
// bank, the rest in treasuries.
func split(t *Trader, wealth int64) {
	t.Credits = int64(jsRound(float64(wealth) * 0.18))
	t.Bank = 100000
	t.Treasuries = wealth - t.Credits - t.Bank
}

func rank(exp int64, alignment int) string {
	if alignment < 0 {
		return evilRanks[rankLevel(exp)]
	}
	return goodRanks[rankLevel(exp)]
}

// Sample is the prototype's result, "Kessel Run" day 27 of 30, won by
// the player Zed (align "good" or "evil") by win ("area", "bases",
// "capitals", "money", "experience"; "exp" also), for tests and the dev
// harness. Its movies are the approved prototype's, byte for byte.
func Sample(win string, align string) Facts {
	if win == "exp" {
		win = "experience"
	}
	t, ok := sampleTargets[win]
	if !ok {
		t = Target{Win: win, Label: "Unknown", Desc: "something new", Hold: "at a census"}
	}
	alignment := 450
	if align == "evil" {
		alignment = -450
	}
	zed := Trader{Name: "Zed", Alignment: alignment, Ship: "BattleShip", Experience: 11240, Planets: 5,
		Bases: []string{"Bastion", "Ironhold", "Cinder"}, Win: win, WinLabel: t.Label, Pct: 100,
		Note: "3 planets at citadel level 4, held 2 days"}
	wealth := int64(4812350)
	switch win {
	case "money":
		wealth = 12406350
	case "experience":
		zed.Experience = 26140
	case "area":
		zed.Sectors = 751
	}
	split(&zed, wealth)
	zed.Rank = rank(zed.Experience, alignment)
	bob := Trader{Name: "Baron Bob", Rival: true, Alignment: -320, Ship: "Colonial Transport", Rank: "Enemy of the People",
		Experience: 7310, Planets: 4, Win: "bases", WinLabel: "Planet bases", Pct: 78,
		Note: "4 planets, one at citadel level 4: 78% of the way"}
	split(&bob, 2904100)
	vex := Trader{Name: "Lady Vex", Rival: true, Alignment: -610, Ship: "Merchant Freighter", Rank: "Enemy of Humankind",
		Experience: 16640, Planets: 1, Win: "experience", WinLabel: "Most experience", Pct: 64,
		Note: "16,640 of 26,000 experience: 64% of the way"}
	split(&vex, 3377800)
	f := Facts{V: 1, Game: "Kessel Run", Day: 27, Days: 30, How: "won", Winner: "Zed", Target: t,
		Traders: []Trader{zed, bob, vex}}
	if win == "time" {
		// Time is won on the last day, on score.
		f.Day = 30
		for i, sc := range []int64{1840, 1215, 960} {
			f.Traders[i].Score = sc
			f.Traders[i].Win, f.Traders[i].WinLabel = "time", "Score "+comma(sc)
			f.Traders[i].Pct = int(sc * 100 / 1840)
			f.Traders[i].Note = "score " + comma(sc)
		}
	}
	return f
}
