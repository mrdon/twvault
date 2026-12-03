package game

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Caller describes the player for the BBS drop file.
type Caller struct {
	Name    string
	Node    int
	Minutes int // time left this session
	Baud    int // connect rate for the drop file (0 = default)
	// Now is when the call is, on the game's calendar; zero for the
	// host's time.
	Now time.Time
}

// DoorSys renders a 52-line GAP/PCBoard DOOR.SYS drop file.
func DoorSys(c Caller) string {
	now := c.now()
	date := now.Format("01-02-06")
	name := strings.TrimSpace(c.Name)
	if name == "" {
		name = "Player"
	}
	lines := []string{
		"COM1:",                    // 1 comm port (emulated serial link to the player)
		"38400",                    // 2 baud
		"8",                        // 3 data bits
		fmt.Sprint(c.Node),         // 4 node
		"38400",                    // 5 DTE rate
		"Y",                        // 6 screen display
		"N",                        // 7 printer
		"Y",                        // 8 page bell
		"Y",                        // 9 caller alarm
		name,                       // 10 user full name
		"Local",                    // 11 location
		"000-000-0000",             // 12 home phone
		"000-000-0000",             // 13 work phone
		"",                         // 14 password
		"100",                      // 15 security level
		"1",                        // 16 times on
		date,                       // 17 last date called
		fmt.Sprint(c.Minutes * 60), // 18 seconds remaining
		fmt.Sprint(c.Minutes),      // 19 minutes remaining
		"GR",                       // 20 graphics mode (ANSI)
		"24",                       // 21 page length
		"N",                        // 22 expert mode
		"",                         // 23 conferences
		"",                         // 24 conference exited from
		"12-31-99",                 // 25 expiration date
		"1",                        // 26 user record number
		"Z",                        // 27 default protocol
		"0",                        // 28 uploads
		"0",                        // 29 downloads
		"0",                        // 30 daily download K
		"9999",                     // 31 max daily download K
		"01-01-70",                 // 32 birthdate
		`C:\`,                      // 33 main directory
		`C:\`,                      // 34 gen directory
		"Sysop",                    // 35 sysop name
		name,                       // 36 alias
		"00:00",                    // 37 event time
		"Y",                        // 38 error correcting
		"Y",                        // 39 ANSI supported
		"Y",                        // 40 record locking
		"7",                        // 41 default colour
		"0",                        // 42 time credits
		date,                       // 43 last new-files scan
		now.Format("15:04"),        // 44 time of this call
		now.Format("15:04"),        // 45 time of last call
		"9999",                     // 46 max daily files
		"0",                        // 47 files downloaded today
		"0",                        // 48 total K uploaded
		"0",                        // 49 total K downloaded
		"",                         // 50 comment
		"0",                        // 51 doors opened
		"0",                        // 52 messages left
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}

// WriteDoorSys writes DOOR.SYS into dir.
func WriteDoorSys(dir string, c Caller) error {
	return os.WriteFile(dir+string(os.PathSeparator)+"DOOR.SYS", []byte(DoorSys(c)), 0o644)
}
