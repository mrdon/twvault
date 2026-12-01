package game

// TradeWars 2002 v3 (Martech, 1997-98). The real-mode build needs an 80386
// and an 80387: the Turbo Pascal runtime uses 386 instructions (including
// 16-bit SHLD/SHRD with counts above 16) and the programs refuse to start
// without a coprocessor. Like v2 it is configured per node through
// TWNODE.DAT (written directly, as TEDIT's node editor would; see
// twnode.go) and selects the node with a TWNODE= argument.
//
// 3.01-3.05 come from other archives (the 3.01 file was renamed
// 2002V301_19681.ZIP by a CD publisher) and lack the Gold add-on
// installer TWGOLD.EXE; 3.05's GOLD.COD/DEMO.EXE need nothing from us.
//
// The DPMI builds (2002D305, 2002D308, 2002V309-DPMI; kept in
// archives/artifacts) are not supported: their executables are 16-bit
// protected-mode (NE) programs run by Borland's RTM.EXE/DPMI16BI.OVL,
// which need a DPMI host and protected mode.
//
// v3 is multi-node: each player gets a node of their own, and the game
// opens its data files shared and locks records before changing them
// (tested with two players at once on 3.05: chat, seeing each other's
// ships, trading at one port together).
func init() {
	for _, v := range []struct {
		id, file, sum string
		gold          bool // has the TWGOLD.EXE Gold data installer
		year          int  // of TWPGM.EXE
	}{
		{"3.01", "2002V301.ZIP", "966b8569d9ad7bef4388c79a424e6c5b71791db7f7983b33c5b2326f4397bafa", false, 1997},
		{"3.02", "2002V302.ZIP", "9f11c4dbba6e14da45979d9227ad2e35f685d4cb9cf4f41a17e736e74938fa6b", false, 1997},
		{"3.04", "2002V304.ZIP", "0818381c0e082fbf1c11469f7def6ee2f0c5907da14693c3ba847d464b6f3af3", false, 1997},
		{"3.05", "2002V305.ZIP", "cf7838fbeae663fad6f3edd2be76af197b4ac139012085cc228600f327652270", false, 1997},
		{"3.08", "2002V308.ZIP", "166e26aedb0973f087a10398f3a2ca54173626e0e5823c885635c0a8eaeee215", true, 1998},
		{"3.09", "2002V309.ZIP", "d503514143fd911b1178b7819f4e190bc229e02e358bb90577588e4a8c9878c2", true, 1998},
	} {
		ver := v3Version(v.id, v.file, v.sum, v.gold)
		ver.Year = v.year
		versions[v.id] = ver
	}
}

func v3Version(id, file, sum string, gold bool) Version {
	// As INSTALL.BAT does: art into ANSI\, Gold data into GOLD\.
	nested := []string{"TWSUPP.EXE", "TWPGM.EXE"}
	if gold {
		nested = []string{"TWSUPP.EXE", "TWGOLD.EXE", "TWPGM.EXE"}
	}
	// MULTITASK=NO: don't yield the timeslice during long processing.
	// The utilities poll the keyboard and call INT 28h between steps of
	// long computations, so they run in batch mode (no idle sleeps).
	return Version{
		ID:     id,
		Name:   "TradeWars 2002 v" + id,
		Author: "Gary Martin & John Pritchett / Martech Software",
		Archives: []Archive{{
			File:   "tw2002/" + file,
			SHA256: sum,
			Nested: nested,
			Into:   map[string]string{"TWSUPP.EXE": "ANSI", "TWGOLD.EXE": "GOLD"},
		}},
		Exe:    "TW2002.EXE",
		Tail:   " TWNODE={node} MULTITASK=NO",
		CPU386: true,
		// BIGBANG asks "Have you REGISTERED TW2002? (Y/N)" and then shows
		// its setup editor; Z<Enter> creates the default universe. It
		// flushes the keyboard first, so the answers wait for it to idle.
		Setup: []Step{{Exe: "BIGBANG.EXE", Tail: " MULTITASK=NO", Keys: "NZ\r", WhenIdle: true, Batch: true}},
		// v3 keeps its universe in TWSECT.DAT (there is no TWDATA.DAT).
		SetupCheck: "TWSECT.DAT",
		Daily:      []Step{{Exe: "EXTERN.EXE", Tail: " MULTITASK=NO", Batch: true}},
		BeforeRun:  writeTWNode,
		Multinode:  true,
		Tools: []Tool{
			{Key: "edit", Name: "TEDIT game editor", Exe: "TEDIT.EXE", Interactive: true},
			{Key: "maint", Name: "EXTERN daily maintenance", Exe: "EXTERN.EXE", Tail: " MULTITASK=NO"},
			{Key: "reset", Name: "BIGBANG new universe", Exe: "BIGBANG.EXE", Interactive: true, Destructive: true},
		},
	}
}
