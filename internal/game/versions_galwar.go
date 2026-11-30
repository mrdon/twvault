package game

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
)

// Galactic Warzone (Scott M. Baker, 1989-1990) is a Turbo Pascal 5.5
// TradeWars-style door built on Baker's DoorDriver kit. It is single-node,
// reads DORINFO<node>.DEF from its current directory, builds its universe
// the first time it runs (door or "TWARS /M"), and wants "TWARS /M" once a
// day for maintenance.
//
// 6.1 (versions_galwar61.go) predates DoorDriver's INTERNAL comm option
// and runs on tw's FOSSIL driver instead.
func init() {
	galwar("7.5", "galactic-warzone/galwar75.zip", "cbd1345a25dc780c08187ad6be748d298182c8687282d6196b46f4bc41d9866a") // TWARS.EXE 07-16-90
	galwar("7.6", "galactic-warzone/GALWAR76.ZIP", "2be9a1f4fcca363e4bb534d5b0a9801181c32046d09df58314b6ebd0378b0177") // TWARS.EXE 08-25-90
}

func galwar(ver, file, sum string) {
	id := "galwar-" + ver
	versions[id] = Version{
		ID:       id,
		Name:     "Galactic Warzone v" + ver,
		Year:     1990,
		Author:   "Scott M. Baker",
		Archives: []Archive{{File: file, SHA256: sum}},
		Exe:      "TWARS.EXE",
		// The node number picks DORINFO1.DEF; the game is single-node, so
		// every session is node 1 as far as it knows.
		Tail:          " 1",
		IO:            IOSerial,
		DropFile:      DropDorinfo,
		DropInGameDir: true,
		Daily:         []Step{{Exe: "TWARS.EXE", Tail: " /M"}},
		DailyWhen:     galwarMaintSafe,
		Configure:     writeGalwarCtl,
		// GWEDIT is the full-screen external editor (users, sectors,
		// planets, ports...; its Utilities menu can also restart the game).
		Tools: []Tool{
			{Key: "edit", Name: "GWEDIT game editor", Exe: "GWEDIT.EXE", Interactive: true},
			{Key: "maint", Name: "TWARS /M daily maintenance", Exe: "TWARS.EXE", Tail: " /M"},
		},
	}
}

// writeGalwarCtl replaces the sample GALWAR.CTL with one for tw: RBBS-style
// DORINFO1.DEF, DoorDriver's own buffered UART routines (no FOSSIL), and
// ANSI when the drop file's graphics field is 1.
func writeGalwarCtl(gameDir string) error {
	lines := []string{
		"SYSOPFIRST " + strings.ToUpper(sysopName),
		"SYSOPLAST",
		"BBSNAME " + strings.ToUpper(bbsName),
		"BBSTYPE RBBS",
		"INTERNAL",
		"STATUS OFF",
		"STATFORE 0",
		"STATBACK 7",
		"FOREGROUND 7",
		"BACKGROUND 0",
		"COLOR1",
		// Universe parameters, used only when the game is first created.
		"NUMSECTORS 2000",
		"CABALBASE 1137",
		"DEADEND 20",
	}
	body := strings.Join(lines, "\r\n") + "\r\n"
	return os.WriteFile(filepath.Join(gameDir, "GALWAR.CTL"), []byte(body), 0o644)
}

// The player file is a Turbo Pascal "file of user_rec" (layout in
// GALVAR.DOC) whose first byte is the "active" flag. Records 97-99 are
// the Renegades, Cabal and Federation in both 6.1 and 7.x.
const (
	galwarFirstNPC  = 97
	galwarMinPlayer = 3
)

// galwarUsers describes one release's player file.
type galwarUsers struct {
	file string
	rec  int // record size
	// value are the user_rec byte ranges that feed the "player value"
	// maintenance uses to share out donations.
	value [][2]int
}

// galwar7Users is USERS7.GW, identical in 7.5 and 7.6: 341-byte records.
// The value fields (found by varying one field at a time) are
// holds..credit_account, mines..lottery, genesis..plasma, transport,
// feds/cabal destroyed and devices.
var galwar7Users = galwarUsers{"USERS7.GW", 341, [][2]int{{75, 95}, {205, 211}, {213, 217}, {219, 221}, {223, 261}}}

// galwar6Users is 6.1's USERS6.GW: 293-byte records with the same layout
// as 7.x up to the destroyed-ship counters (offsets checked against a
// freshly created file: names at 4 and 35, NPCs at 97-99).
var galwar6Users = galwarUsers{"USERS6.GW", 293, [][2]int{{75, 95}, {205, 211}, {213, 217}, {219, 221}, {223, 231}}}

// galwarMaintSafe reports whether 7.x "TWARS /M" can run without crashing.
func galwarMaintSafe(gameDir string) bool { return galwar7Users.maintSafe(gameDir) }

// maintSafe reports whether "TWARS /M" can run without crashing.
// Maintenance stops with runtime error 200 (division by zero) when there
// are no players (6.1, 7.5) and when every player has exactly the same
// value (e.g. three new players who have not traded yet). 7.6 itself
// skips maintenance below three players, so tw waits for three players
// whose value fields are not all identical.
func (u galwarUsers) maintSafe(gameDir string) bool {
	data, err := os.ReadFile(filepath.Join(gameDir, u.file))
	if err != nil {
		return false
	}
	var players [][]byte
	for i := 0; i < galwarFirstNPC && (i+1)*u.rec <= len(data); i++ {
		if rec := data[i*u.rec : (i+1)*u.rec]; rec[0] != 0 {
			players = append(players, rec)
		}
	}
	if len(players) < galwarMinPlayer {
		return false
	}
	for _, p := range players[1:] {
		for _, f := range u.value {
			if !bytes.Equal(p[f[0]:f[1]], players[0][f[0]:f[1]]) {
				return true
			}
		}
	}
	return false
}
