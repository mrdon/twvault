package game

// Ultimate Universe (Garth Bigelow / TopherSoft Engineering), a strategic
// TradeWars-style space door. The 2.04 archive holds UUGAME.EXE, an ARJ
// self-extractor with the game files, which setup runs in the emulator.
func init() {
	versions["uu-2.04"] = Version{
		ID:     "uu-2.04",
		Name:   "Ultimate Universe v2.04",
		Year:   1995, // UUGAME.EXE 01-25-95
		Author: "Garth Bigelow / TopherSoft",
		Archives: []Archive{{
			File:   "ultimate-universe/UU204.ZIP",
			SHA256: "9ce14d8fd7f1c09640d1d76bdd6733598ad38642c310c682d5b8b17e32de9635",
		}},
		Exe:       "ULTIMATE.EXE",
		IO:        IOSerial,
		DropFile:  DropDoorSys,
		Env:       []string{"UUNODE={node}"},
		Configure: configureUU,
		Setup: []Step{
			{Exe: "UUGAME.EXE", Tail: " -y"}, // unpack the game files
			// Create the universe. On a rare seed (the clock's) it loops
			// for ever: it hung CI for minutes twice in December 2026. A
			// normal run takes about 65 million instructions.
			{Exe: "DAILY.EXE", Tail: " ALL RESET", MaxInstructions: 2_000_000_000, Retries: 3},
		},
		SetupCheck: "GALAXY.UU",
		Daily:      []Step{{Exe: "DAILY.EXE", Tail: " ALL"}},
		// The shareware game allows one player at a time (USER.UU).
		Multinode: false,
		Tools: []Tool{
			{Key: "config", Name: "CONFIG game settings", Exe: "CONFIG.EXE", Interactive: true},
			{Key: "maint", Name: "DAILY ALL daily maintenance", Exe: "DAILY.EXE", Tail: " ALL"},
			{Key: "reset", Name: "DAILY ALL RESET new universe", Exe: "DAILY.EXE", Tail: " ALL RESET", Destructive: true},
		},
	}
}
