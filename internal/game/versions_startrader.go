package game

import (
	"os"
	"path/filepath"
	"strings"
)

// Star Trader 1000 (EasySoft, 1994) is a Turbo BASIC console program: it
// draws straight into video memory and reads keys through BIOS INT 16h,
// so it was run under DoorWay with screen scraping ("/v:d"). It reads only
// the caller's real name from DOOR.SYS in the current directory, and keeps
// its own one-player-at-a-time lock in LOCK.DAT.
func init() {
	versions["st1000-0.9b"] = Version{
		ID:     "st1000-0.9b",
		Name:   "Star Trader 1000 v0.9b",
		Year:   1994, // ST.EXE 12-27-94
		Author: "EasySoft",
		Archives: []Archive{{
			File:   "star-trader-1000/ST09B.ZIP",
			SHA256: "95f846c9c6132bf081e53668fc5aa01192491046b30aa1e712ac99b4e21cc5ba",
		}},
		Exe:           "ST.EXE",
		IO:            IOScreen,
		DropFile:      DropDoorSys,
		DropInGameDir: true,
		BeforeRun:     unlockStarTrader,
		// SETUP.EXE menu: [S]etup/Restart, confirm, ENTER past "Setup
		// complete", [Q]uit. This writes ST.DAT (the 1000-sector map),
		// STPLAYER.DAT and LOCK.DAT.
		Setup:      []Step{{Exe: "SETUP.EXE", Keys: "S\rY\r\rQ\r"}},
		SetupCheck: "ST.DAT",
		// Adds daily turns and bank interest; drops idle players.
		Daily: []Step{{Exe: "MAINT.EXE"}},
		Tools: []Tool{
			{Key: "setup", Name: "SETUP sysop menu (settings, restart, unlock)", Exe: "SETUP.EXE", Interactive: true},
			{Key: "maint", Name: "MAINT daily maintenance", Exe: "MAINT.EXE"},
		},
	}
}

// unlockStarTrader clears the in-use flag (the first field of LOCK.DAT,
// e.g. "1,1"). Star Trader sets it while someone plays, and also leaves it
// set after an error until a sysop resets it in SETUP.EXE; a session that
// was cut off would otherwise lock everyone out. tw's own game lock
// already keeps players from overlapping.
func unlockStarTrader(gameDir string, _ int) error {
	p := filepath.Join(gameDir, "LOCK.DAT")
	b, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	_, rest, ok := strings.Cut(string(b), ",")
	if !ok || strings.HasPrefix(string(b), "0,") {
		return nil
	}
	return os.WriteFile(p, []byte("0,"+rest), 0o644)
}
