package game

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// TWNODE.DAT (TradeWars 2002 v3) holds one 172-byte record per node, indexed
// by node number. The layout below was mapped from TEDIT's node editor
// (Turbo Pascal strings: a length byte followed by the characters):
//
//	0x00  data path       string ("" = game directory)
//	0x51  drop file path  string ("" = current directory)
//	0x9B  drop file type  string[4]: LOCL WWIV QBBS WILD RBBS RYBS DOOR
//	0xA0  hardware (RTS/CTS) handshaking  boolean
//	0xA1  I/O type        1 = standard (direct UART), 2 = FOSSIL
//	0xA2  COM port        1-16 (FOSSIL: port 1-254)
//	0xA3  port address    string[4], hex ("03F8"; "FOSS" for FOSSIL)
//	0xA8  IRQ
const (
	twNodeFile    = "TWNODE.DAT"
	twNodeRecSize = 172
)

// twNodeRecord builds a node record. With door set it is a DOOR.SYS node
// on COM1 (direct UART at 3F8h, IRQ 4) reading its drop file from dropDir;
// otherwise it is a local node, like the record BIGBANG writes for node 0.
func twNodeRecord(door bool, dropDir string) []byte {
	r := make([]byte, twNodeRecSize)
	str := func(off int, s string) {
		r[off] = byte(len(s))
		copy(r[off+1:], s)
	}
	if !door {
		str(0x9B, "LOCL")
		r[0xA1] = 1
		str(0xA3, "LOCL")
		return r
	}
	str(0x51, dropDir)
	str(0x9B, "DOOR")
	r[0xA0] = 1
	r[0xA1] = 1
	r[0xA2] = 1
	str(0xA3, "03F8")
	r[0xA8] = 4
	return r
}

// writeTWNode makes node a DOOR.SYS node whose drop file is in its NODEn
// directory, adding local records for any missing lower nodes. Records that
// are already right are left alone, so running games are not disturbed.
func writeTWNode(gameDir string, node int) error {
	if node < 1 || node > 32000 {
		return fmt.Errorf("node %d out of range", node)
	}
	f, err := os.OpenFile(filepath.Join(gameDir, twNodeFile), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	have := int(st.Size() / twNodeRecSize)
	for n := have; n < node; n++ {
		if _, err := f.WriteAt(twNodeRecord(false, ""), int64(n)*twNodeRecSize); err != nil {
			return err
		}
	}
	want := twNodeRecord(true, `C:\`+nodeDirName(node)+`\`)
	off := int64(node) * twNodeRecSize
	cur := make([]byte, twNodeRecSize)
	if n, err := f.ReadAt(cur, off); err != nil && err != io.EOF {
		return err
	} else if n == twNodeRecSize && bytes.Equal(cur, want) {
		return nil
	}
	_, err = f.WriteAt(want, off)
	return err
}
