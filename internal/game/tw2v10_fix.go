package game

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

// tw2v10MainSize is the size of TradeWars 2 v10.0's TWMAIN.DAT record,
// as TWRI, TWMAINT and TW2 all read and write it.
const tw2v10MainSize = 375

// fixTW2v10Main undoes TWRI's text-mode rewrite of TWMAIN.DAT. TWRI
// writes the record with fopen "wb", then reopens it with "r+" (Microsoft
// C's text mode) to fill in the Cabal's sectors and writes the whole
// record again, so every 0x0A byte in it goes out as 0x0D 0x0A. TWMAINT
// and TW2 read it as binary, so each extra byte shifts every field after
// it. One is always there (the idle minutes, 10), so the later settings
// read wrong. A Cabal sector of 10, 266, 522 or 778 (about one new game
// in 40) adds one before the Cabal's group count: TWMAINT then moves
// over a thousand groups, writing past its group table into its sector
// lists, and loops for ever walking a list that now has a cycle. A text
// write only ever adds a CR before each LF, so turning each CR LF back
// into LF restores the record exactly.
func fixTW2v10Main(gameDir string) error {
	path := filepath.Join(gameDir, "TWMAIN.DAT")
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(b) == tw2v10MainSize {
		return nil
	}
	fixed := bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	if len(fixed) != tw2v10MainSize {
		return fmt.Errorf("TWMAIN.DAT is %d bytes (%d without CRs), want %d", len(b), len(fixed), tw2v10MainSize)
	}
	return os.WriteFile(path, fixed, 0o644)
}
