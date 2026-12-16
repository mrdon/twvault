package ending

// sampleRival is the prototype's other result: the rival Baron Bob
// (evil) wins Kessel Run by planet bases on day 29; Zed, the player,
// is second.
func sampleRival() Facts {
	bob := Trader{Name: "Baron Bob", Rival: true, Alignment: -320, Ship: "Colonial Transport", Rank: "Enemy of the People",
		Experience: 9020, Planets: 6, Bases: []string{"Bob's Rest", "Gravel", "Anvil"}, Win: "bases", WinLabel: "Planet bases", Pct: 100,
		Note: "3 planets at citadel level 4, held 2 days"}
	split(&bob, 3950200)
	zed := Trader{Name: "Zed", Alignment: 450, Ship: "BattleShip", Rank: "Admiral", Experience: 21060, Planets: 2,
		Win: "experience", WinLabel: "Most experience", Pct: 81, Note: "21,060 of 26,000 experience: 81% of the way"}
	split(&zed, 4120900)
	vex := Trader{Name: "Lady Vex", Rival: true, Alignment: -610, Ship: "Merchant Freighter", Rank: "Enemy of the People",
		Experience: 8800, Win: "area", WinLabel: "Area of control", Pct: 57, Sectors: 430,
		Note: "fighters in 43% of sectors: 57% of the way"}
	split(&vex, 2210400)
	return Facts{V: 1, Game: "Kessel Run", Day: 29, Days: 30, How: "won", Winner: "Baron Bob", Rival: true,
		Target: sampleTargets["bases"], Traders: []Trader{bob, zed, vex}}
}
