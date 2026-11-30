package game

// TradeWars II/QuixPlus: Lord Darkseid's 1986 Turbo Pascal conversion of
// Chris Sherrick's BASIC TradeWars, in its last (WWIV 4, 1988) revision
// (see archives/tw2/README.md). Like TradeWars 2001 it is a Turbo Pascal 3
// WWIV chain: TW2.COM (with overlays TW2.000-TW2.005) reads the CHAIN.TXT
// named by its first parameter, writes through DOS with WWIV colour codes
// and reads the keyboard through DOS. Its data files sit in the current
// directory and its screens in GFILES\, as the source names them. It runs
// its own daily maintenance (TWMAINT.PAS is part of TW2.COM) for the
// first player of the day, and the shipped TWDATA.DAT is a ready universe.
func init() {
	const src = "tw2/SOURCE"
	versions["tw2-pascal"] = Version{
		ID:     "tw2-pascal",
		Name:   "TradeWars II QuixPlus (1988)",
		Year:   1988, // the WWIV 4 revision of 4/22/88
		Author: "Chris Sherrick; Pascal by Lord Darkseid; QuixPlus mods",
		Archives: []Archive{
			{File: src, Files: []string{"TW2.COM", "TW2.00?", "*.DAT", "*.DOC", "TWEDIT.COM", "TEDIT.COM"}},
			{File: src, Dir: "GFILES", Files: []string{"*.MSG"}},
		},
		Exe:       "TW2.COM",
		Tail:      " {drop}",
		IO:        IOStdio,
		DropFile:  DropChainTxt,
		WWIVCodes: true,
		// TWEDIT.COM is a WWIV chain too (it needs a CHAIN.TXT); TEDIT.COM
		// runs on its own.
		Tools: []Tool{{Key: "edit", Name: "TEDIT game editor", Exe: "TEDIT.COM", Interactive: true}},
	}
}
