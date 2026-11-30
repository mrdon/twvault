package game

import (
	"os"
	"path/filepath"
	"strings"
)

// Galactic Warzone 6.1 predates DoorDriver's INTERNAL comm option: it
// initialises a FOSSIL (INT 14h AH=04h) and falls back to BIOS INT 14h
// serial, so it runs on tw's FOSSIL driver.
//
// Like 7.5, "TWARS /M" on a game with no players (or only identical ones)
// stops with runtime error 200 (a Real division by zero after the
// maintenance work), so daily maintenance waits for galwar6Users.maintSafe.
func init() {
	versions["galwar-6.1"] = Version{
		ID:     "galwar-6.1",
		Name:   "Galactic Warzone v6.1",
		Year:   1990, // TWARS.EXE 01-15-90
		Author: "Scott M. Baker",
		Archives: []Archive{{
			File:   "galactic-warzone/GALWAR61.ZIP",
			SHA256: "afacf15319292b03760bd63b6793344bfdef0c52e9f9fca87ffa3455464b5bb8",
		}},
		Exe:           "TWARS.EXE",
		Tail:          " 1", // DORINFO1.DEF; single-node
		IO:            IOFossil,
		DropFile:      DropDorinfo,
		DropInGameDir: true,
		Daily:         []Step{{Exe: "TWARS.EXE", Tail: " /M"}},
		DailyWhen:     galwar6Users.maintSafe,
		Configure:     writeGalwar61Ctl,
		Tools: []Tool{
			{Key: "edit", Name: "GWEDIT game editor", Exe: "GWEDIT.EXE", Interactive: true},
			{Key: "maint", Name: "TWARS /M daily maintenance", Exe: "TWARS.EXE", Tail: " /M"},
		},
	}
}

// writeGalwar61Ctl replaces the sample GALWAR.CTL: RBBS-style
// DORINFO1.DEF, no local status line, ANSI when the drop file's graphics
// field is 1.
func writeGalwar61Ctl(gameDir string) error {
	lines := []string{
		"SYSOPFIRST " + strings.ToUpper(sysopName),
		"SYSOPLAST",
		"BBSNAME " + strings.ToUpper(bbsName),
		"BBSTYPE RBBS",
		"STATUS OFF",
		"STATFORE 0",
		"STATBACK 7",
		"FOREGROUND 7",
		"BACKGROUND 0",
		"COLOR1",
	}
	body := strings.Join(lines, "\r\n") + "\r\n"
	return os.WriteFile(filepath.Join(gameDir, "GALWAR.CTL"), []byte(body), 0o644)
}
