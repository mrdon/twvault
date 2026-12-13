package game

// Pre-TW2002 TradeWars releases and close relatives.
//
// Several of these have sysop programs that can only be configured
// interactively; their Setup steps type the answers ahead (Step.Keys).
// Only setup is scripted, never gameplay.
func init() {
	for _, v := range earlyVersions {
		versions[v.ID] = v
	}
}

var earlyVersions = []Version{
	{
		// Gary Martin's TradeWars 2001 v1.2 (1988), a Turbo Pascal 3 WWIV
		// chain: it reads CHAIN.TXT, writes through DOS with WWIV colour
		// codes and reads the keyboard through DOS, so the WWIV BBS did the
		// remote I/O. The distribution is a PKARC self-extractor holding
		// another (INITGAME.EXE, the fresh game data); its install batch
		// file unpacks both in TRADEWAR\ and copies the programs up to the
		// BBS directory, which is where the game must be run from.
		ID:     "tw2001-1.2",
		Name:   "TradeWars 2001 v1.2",
		Year:   1988, // TW2001.EXE 09-05-88
		Author: "Gary Martin",
		Archives: []Archive{{
			File:   "tw2001/TW2001.ZIP",
			SHA256: "6fa3e6bc3f630153797dbf3ce53a52216d15bae5657bdb369330ea4d4e0c7830",
			Dir:    "TRADEWAR",
			SFX:    []string{"TW2001.EXE -r", "INITGAME.EXE -r"},
			Copy:   []string{"TW2001.*", "TWEDIT.*", "EXTERN.*"},
		}},
		Exe:       "TW2001.COM",
		Tail:      " {drop}",
		IO:        IOStdio,
		DropFile:  DropChainTxt,
		WWIVCodes: true,
		Daily:     []Step{{Exe: "EXTERN.COM", Tail: " {drop}"}},
		Tools:     []Tool{{Key: "edit", Name: "TWEDIT game editor", Exe: "TWEDIT.COM", Interactive: true}},
	},
	{
		// Chris Sherrick and John Morris's TradeWars 2 release 6.10 (1988),
		// compiled QuickBASIC. It reads DORINFO1.DEF from its own directory
		// (QBBS mode, chosen during setup) and drives COM1 itself. TWFINIT
		// builds the 500-sector galaxy and asks for TW2.DAT's settings;
		// TW2 runs its own maintenance on the first call of each day.
		ID:     "tw2-6.10",
		Name:   "TradeWars 2 v6.10",
		Year:   1988, // TW2.EXE 10-21-88
		Author: "Chris Sherrick & John Morris",
		Archives: []Archive{{
			File:   "tw2-sherrick/TW2V601A.ZIP",
			SHA256: "6d45148a2434ede089134adc3eaf3af2a313fb74fd8f71425557d43407e44f68",
		}},
		Exe:           "TW2.EXE",
		DropFile:      DropDorinfo,
		DropInGameDir: true,
		Baud:          9600,
		Setup: []Step{{
			Exe:  "TWFINIT.EXE",
			Tail: " MAP500.TW2",
			// Continue, editor password, max players, rankings file,
			// idle minutes, aliases, minutes per day, BBS info file, BBS
			// type 3 (QBBS: DORINFO1.DEF only).
			Keys: "Y\rSYSOP\r70\rTWRANK.DAT\r10\rY\r60\rMESSAGES\r3\r",
		}},
		SetupCheck: "TWTEAM.DAT",
		Tools: []Tool{{Key: "reset", Name: "TWFINIT new 500-sector galaxy", Exe: "TWFINIT.EXE", Tail: " MAP500.TW2",
			Interactive: true, Destructive: true}},
	},
	{
		// TradeWars 2 release 10.0 (1989), the first Sherrick/Morris
		// release in C. Drives COM1 (or a FOSSIL) itself; reads DOOR.SYS
		// given with /P:. TWRI asks for the BBS settings and builds a random
		// galaxy; it exits non-zero after failing to EXEC TWMAINT.
		ID:     "tw2-10.0",
		Name:   "TradeWars 2 v10.0",
		Year:   1989, // TW2.EXE 12-17-89
		Author: "Chris Sherrick & John Morris",
		Archives: []Archive{{
			File:   "tw2-sherrick/TW2_100.ZIP",
			SHA256: "ebe9229d5039072a6e2f349cc652eefd021410fc6f392425697a8f31b0239a11",
		}},
		Exe:  "TW2.EXE",
		Tail: " /P:{drop}",
		Setup: []Step{
			{
				Exe: "TWRI.EXE",
				// Editor password, max players, rankings file, idle
				// minutes, aliases, minutes per day, sysop, BBS name, locked
				// port speed (none), BBS type 7 (DOOR.SYS), maintenance at
				// event time, no network mode.
				Keys:    "SYSOP\r100\rC:\\TOPTEN.TXT\r10\r1\r60\r" + sysopName + "\r" + bbsName + "\r0\r7\r1\r0\r",
				AnyExit: true,
				After:   fixTW2v10Main,
			},
			{Exe: "TWMAINT.EXE", Tail: " /L /B"},
		},
		SetupCheck: "TWPORT.DAT",
		// Setup's last step is the maintenance itself.
		SetupIsDaily: true,
		Daily:        []Step{{Exe: "TWMAINT.EXE", Tail: " /L /B"}},
		Tools:        tw2CTools,
	},
	{
		// TradeWars 2 release 11.20 (1993), the Sherrick/Morris line in C.
		// Drives COM1 itself; reads DOOR.SYS given with /P:. I.EXE asks
		// for the BBS settings, then builds the universe (/B picks the warp
		// density); its attempt to EXEC TWMAINT fails, so that runs next.
		ID:     "tw2-11.20",
		Name:   "TradeWars 2 v11.20",
		Year:   1993, // TW2.EXE 05-29-93
		Author: "Chris Sherrick & John Morris",
		Archives: []Archive{{
			File:   "tw2-sherrick/TW2-1120.ZIP",
			SHA256: "14e8c71eb2565264477f738b5660d4ade6b1f53c11688bab8581443f3e134a60",
			Nested: []string{"I.ZIP", "ENGLISH.ZIP"},
		}},
		Exe:  "TW2.EXE",
		Tail: " /P:{drop}",
		Setup: []Step{
			{
				Exe:  "I.EXE",
				Tail: " /B",
				Keys: tw2C11Keys,
			},
			{Exe: "TWMAINT.EXE", Tail: " /L /B"},
		},
		SetupCheck: "TWPORT.DAT",
		// Setup's last step is the maintenance itself.
		SetupIsDaily: true,
		Daily:        []Step{{Exe: "TWMAINT.EXE", Tail: " /L /B"}},
		Tools:        tw2CTools,
	},
	{
		// TradeWars 2 release 10.20 (the file dates say 04-11-93, but its
		// I.EXE is dated 08-26-90). Like 11.20, but I.EXE has no /B
		// switch: it asks for the share of warps to fill, and exits
		// non-zero after failing to EXEC TWMAINT.
		ID:     "tw2-10.20",
		Name:   "TradeWars 2 v10.20",
		Year:   1990, // I.EXE 08-26-90; the other files are re-dated 04-11-93
		Author: "Chris Sherrick & John Morris",
		Archives: []Archive{{
			File:   "tw2-sherrick/TW2_1020.ZIP",
			SHA256: "f80555f7a6a7b5ab490c079c3d62e740ea40c4ae3e13c063dea59e77cc5d3586",
			Nested: []string{"I.ZIP", "EDTEXT.ZIP"},
		}},
		Exe:  "TW2.EXE",
		Tail: " /P:{drop}",
		Setup: []Step{
			{
				Exe: "I.EXE",
				// Editor password, rankings file, idle minutes, aliases,
				// minutes per day, sysop, BBS name, locked port speed (none),
				// BBS type 7 (DOOR.SYS), any key, maintenance at event time,
				// no network mode, warps filled (percent).
				Keys:    "SYSOP\rC:\\TOPTEN.TXT\r10\r1\r60\r" + sysopName + "\r" + bbsName + "\r0\r7\r 1\r0\r90\r",
				AnyExit: true,
			},
			{Exe: "TWMAINT.EXE", Tail: " /L /B"},
		},
		SetupCheck: "TWPORT.DAT",
		// Setup's last step is the maintenance itself.
		SetupIsDaily: true,
		Daily:        []Step{{Exe: "TWMAINT.EXE", Tail: " /L /B"}},
		Tools:        tw2CTools,
	},
	{
		// TradeWars 2 release 11.14 (06-1992), set up like 11.20.
		ID:     "tw2-11.14",
		Name:   "TradeWars 2 v11.14",
		Year:   1992, // TW2.EXE 06-01-92
		Author: "Chris Sherrick & John Morris",
		Archives: []Archive{{
			File:   "tw2-sherrick/TW2_1114.ZIP",
			SHA256: "3228f5ca26858314363517120823c73e5e543dfcebffc1c0dc45e0ebada30bdf",
			Nested: []string{"I.ZIP", "EDTEXT.ZIP"},
		}},
		Exe:  "TW2.EXE",
		Tail: " /P:{drop}",
		Setup: []Step{
			{Exe: "I.EXE", Tail: " /B", Keys: tw2C11Keys},
			{Exe: "TWMAINT.EXE", Tail: " /L /B"},
		},
		SetupCheck: "TWPORT.DAT",
		// Setup's last step is the maintenance itself.
		SetupIsDaily: true,
		Daily:        []Step{{Exe: "TWMAINT.EXE", Tail: " /L /B"}},
		Tools:        tw2CTools,
	},
}

// tw2C11Keys answers I.EXE for 11.x: editor password, aliases, rankings
// file, idle minutes, minutes per day, sysop, BBS name, locked port speed
// (none), BBS type 7 (DOOR.SYS), any key, maintenance at event time, no
// network mode, message directory.
const tw2C11Keys = "SYSOP\r1\rC:\\TOPTEN.TXT\r10\r60\r" + sysopName + "\r" + bbsName + "\r0\r7\r 1\r0\rC:\\\r"

// tw2CTools are the sysop programs of the Sherrick/Morris C releases.
var tw2CTools = []Tool{
	{Key: "edit", Name: "TWEDIT game editor", Exe: "TWEDIT.EXE", Interactive: true},
	{Key: "maint", Name: "TWMAINT daily maintenance", Exe: "TWMAINT.EXE", Tail: " /L /B"},
}
