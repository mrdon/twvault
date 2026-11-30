package game

import (
	"os"
	"path/filepath"
)

// Yankee Trader (Alan Davenport, 1990-1994; v1.0 is the renamed TradeWars
// 1000 of 1987) is a QuickBASIC 3.0 door: each program is a small module
// loaded on top of the shared BRUN30.EXE runtime. YT.EXE drives COM1
// itself (interrupt-driven, auto-detecting the locked port rate from the
// UART divisor) and takes the DORINFO path as its only argument. It runs
// unregistered (shareware) without YT.REG.
//
// YT-INIT.EXE builds a new universe; it has no batch mode, so setup
// answers its prompts: "Continue (Y/N)?", (1.0 only) the editor password,
// and the scoreboard bulletin name ([ENTER] keeps the default, YTSCORE.ASC
// in the game directory). From 3.2 on it also chains to YTMAINT.EXE (a
// QuickBASIC RUN, i.e. INT 21h AX=4B03h); earlier releases get their first
// maintenance from the daily step, which runs right after setup.
//
// Releases before 3.0 open the port at the DORINFO baud rate, which
// QuickBASIC 3.0 rejects above 9600, so their drop file reports 9600.
//
// The 2.8 beta and 3.0 archives are 2018 repacks with everything in a
// YT28/ or YT30/ folder (plus Mac resource-fork junk); their files are
// moved up to the game root after unpacking. (The 3.4 and 3.6 betas are
// not offered: YT.EXE refuses to run them without a registration key.)
func init() {
	for _, r := range []struct {
		ver, name, file, sum, keys string
		baud, year                 int    // year: YT.EXE's date (or the docs')
		sub                        string // folder the archive keeps its files in
	}{
		{"3.6", "3.6", "YT36.ZIP", "8c3414059c790f941a5581d45b3d8a977a4a0b1abd074bb8f69da9d843f9379a", "Y\r\r", 0, 1994, ""},
		{"3.2", "3.2", "yt32.zip", "6bddf2e18587c6e0e957c4ab33b9540d20f691e20bc05bb6fbe3600f226a3435", "Y\r\r", 0, 1992, ""},
		{"3.1", "3.1", "yt31.zip", "b03cfb409671f1c5f0d6c0e3b985bfc61951a1c7346a75e6a001218bfcbf05ad", "Y\r\r", 0, 1991, ""},
		{"3.0", "3.0", "yt30.zip", "8929813abb96365f518f4f86b04542897e3104bcfd35e54f8f12cd9619dfc1bb", "Y\r\r", 0, 1991, "YT30"},
		{"2.8b", "2.8 beta", "yt28beta.zip", "81e6fcb1d5fe5946a0847d579c20f270695295e5405b21265f1875e08a952eeb", "Y\r\r", 9600, 1990, "YT28"},
		{"2.0", "2.0", "yt20.zip", "35acccf389ce32737b92e04319250ec7042f4a29eca6293ae0bca5a04be60a12", "Y\r\r", 9600, 1990, ""},
		{"1.0", "1.0", "YT10.ZIP", "558aae09a907b47206a4c727f0f8e244acc14901a4db9b4420fa8270ef6165d3", "Y\r1234\r\r", 9600, 1990, ""},
	} {
		id := "yt-" + r.ver
		var configure func(string) error
		if r.sub != "" {
			configure = hoistDir(r.sub)
		}
		versions[id] = Version{
			ID:         id,
			Name:       "Yankee Trader v" + r.name,
			Year:       r.year,
			Author:     "Alan Davenport",
			Archives:   []Archive{{File: "yankee-trader/" + r.file, SHA256: r.sum}},
			Configure:  configure,
			Exe:        "YT.EXE",
			Tail:       " {drop}",
			IO:         IOSerial,
			DropFile:   DropDorinfo,
			Baud:       r.baud,
			Setup:      []Step{{Exe: "YT-INIT.EXE", Keys: r.keys}},
			SetupCheck: "YTDATA.DAT",
			Daily:      []Step{{Exe: "YTMAINT.EXE"}},
			// From 3.2 YT-INIT ends by running YTMAINT ("Running initial
			// maintenance...", and YTSYSOP.DOC: "YT-INIT automatically runs
			// YTMAINT"); 3.1 and earlier tell the sysop to run it.
			SetupIsDaily: r.ver >= "3.2",
			Tools:        yankeeTools(r.ver),
		}
	}
}

// yankeeTools are a release's sysop programs: YTEDIT (1.0) or YTCONFIG
// (game settings and player names), LOCAL (play without a BBS, 2.0 on),
// PORTNAME (new random port names, 3.6), YTMAINT and YT-INIT.
func yankeeTools(ver string) []Tool {
	edit := Tool{Key: "config", Name: "YTCONFIG game settings", Exe: "YTCONFIG.EXE", Interactive: true}
	if ver == "1.0" {
		edit = Tool{Key: "edit", Name: "YTEDIT game editor", Exe: "YTEDIT.EXE", Interactive: true}
	}
	tools := []Tool{edit}
	if ver != "1.0" {
		tools = append(tools, Tool{Key: "local", Name: "LOCAL play at the sysop console", Exe: "LOCAL.EXE", Interactive: true})
	}
	if ver == "3.6" {
		tools = append(tools, Tool{Key: "portname", Name: "PORTNAME new port names", Exe: "PORTNAME.EXE"})
	}
	return append(tools,
		Tool{Key: "maint", Name: "YTMAINT daily maintenance", Exe: "YTMAINT.EXE"},
		Tool{Key: "reset", Name: "YT-INIT new universe", Exe: "YT-INIT.EXE", Interactive: true, Destructive: true},
	)
}

// hoistDir returns a Configure step that moves the files of the game-dir
// folder sub up to the game root and removes it (and the __MACOSX folder a
// Mac zip tool added).
func hoistDir(sub string) func(string) error {
	return func(dir string) error {
		src := filepath.Join(dir, sub)
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			if err := os.Rename(filepath.Join(src, e.Name()), filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
		if err := os.RemoveAll(src); err != nil {
			return err
		}
		return os.RemoveAll(filepath.Join(dir, "__MACOSX"))
	}
}
