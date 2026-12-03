package game

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The emulated serial link: drop files say the caller is on COM1.
const (
	bbsName   = "TW Server"
	sysopName = "Sysop"
	baud      = 38400
)

// writeDropFile writes the drop file a game expects into dir and returns
// its file name.
func writeDropFile(kind DropFile, dir string, c Caller) (string, error) {
	var name, body string
	switch kind {
	case DropDorinfo:
		name, body = "DORINFO1.DEF", Dorinfo(c)
	case DropChainTxt:
		name, body = "CHAIN.TXT", ChainTxt(c)
	default:
		name, body = "DOOR.SYS", DoorSys(c)
	}
	return name, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644)
}

func (c Caller) now() time.Time {
	if c.Now.IsZero() {
		return time.Now()
	}
	return c.Now
}

func (c Caller) baud() int {
	if c.Baud > 0 {
		return c.Baud
	}
	return baud
}

func splitName(full string) (first, last string) {
	full = strings.TrimSpace(full)
	if full == "" {
		full = "Player"
	}
	first, last, _ = strings.Cut(full, " ")
	if last == "" {
		last = "-"
	}
	return first, strings.TrimSpace(last)
}

// Dorinfo renders a 13-line RBBS/QuickBBS DORINFO1.DEF.
func Dorinfo(c Caller) string {
	first, last := splitName(c.Name)
	lines := []string{
		bbsName,
		sysopName, // sysop first name
		"",        // sysop last name
		"COM1",
		fmt.Sprintf("%d BAUD,N,8,1", c.baud()),
		"0",                    // networked
		strings.ToUpper(first), // user first name
		strings.ToUpper(last),  // user last name
		"Local",                // city
		"1",                    // graphics: 1 = ANSI
		"100",                  // security level
		fmt.Sprint(c.Minutes),  // minutes remaining
		"0",                    // FOSSIL in use (-1 = yes, 0 = no)
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}

// ChainTxt renders a WWIV CHAIN.TXT.
func ChainTxt(c Caller) string {
	name := strings.TrimSpace(c.Name)
	if name == "" {
		name = "Player"
	}
	now := c.now()
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	lines := []string{
		"1",                        // user number
		name,                       // alias
		name,                       // real name
		"",                         // callsign
		"30",                       // age
		"M",                        // sex
		"0",                        // gold
		now.Format("01/02/06"),     // last logon date
		"80",                       // screen columns
		"25",                       // screen lines
		"100",                      // security level
		"0",                        // co-sysop
		"0",                        // sysop
		"1",                        // ANSI
		"1",                        // remote
		fmt.Sprint(c.Minutes * 60), // seconds left
		`C:\`,                      // gfiles dir
		`C:\`,                      // data dir
		"SYSOP.LOG",                // sysop log file (in gfiles dir)
		fmt.Sprint(c.baud()),       // baud
		"1",                        // com port
		bbsName,                    // system name
		sysopName,                  // sysop name
		fmt.Sprint(int(now.Sub(midnight).Seconds())), // logon time (seconds since midnight)
		"0",                  // seconds on
		"0",                  // uploaded K
		"0",                  // uploads
		"0",                  // downloaded K
		"0",                  // downloads
		"8N1",                // parity
		fmt.Sprint(c.baud()), // com speed
		"0",                  // WWIVnet node
	}
	return strings.Join(lines, "\r\n") + "\r\n"
}
