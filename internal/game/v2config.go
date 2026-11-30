package game

import (
	"fmt"
	"os"
	"path/filepath"
)

// TW2002 v2 (the 1993-96 "wide beta" series) keeps its configuration in
// binary Turbo Pascal record files that the sysop normally fills in with
// BIGBANG's registration prompt and TEDIT's node editor. tw writes them
// directly instead.

const (
	v2CfigSize = 354 // TWCFIG.DAT record
	// TWNODE.DAT record sizes; record n describes node n. Wide beta 9/A
	// added the I/O type byte (FOSSIL/Digiboard support).
	v2NodeSize  = 172
	v2ANodeSize = 173
)

// v2Configure writes TWCFIG.DAT with the names BIGBANG stores when the
// sysop answers "N" to "Have you REGISTERED TW2002?", so BIGBANG skips that
// prompt. BIGBANG fills in the rest of the record itself.
func v2Configure(dir string) error {
	rec := make([]byte, v2CfigSize)
	putPString(rec[0x00:0x3D], "An unregistered BBS")   // string[60]
	putPString(rec[0x3F:0x7C], "An unregistered Sysop") // after a word at 3D
	return os.WriteFile(filepath.Join(dir, "TWCFIG.DAT"), rec, 0o644)
}

// v2NodeSetup returns a NodeSetup that writes TWNODE.DAT record n: an active node reading DOOR.SYS
// from C:\NODEn\ and doing its own serial I/O on COM1 (3F8h, IRQ 4).
// Only this node's record is touched, so concurrent nodes don't clash;
// missing records in between stay zero (inactive).
//
// Record layout (from TW2002.OVR's node loader, 2B2..2BA):
//
//	00 string[80] data path ("" = current directory)
//	51 string[73] drop file directory
//	9B string[4]  drop type: WWIV QBBS LOCL WILD RBBS RYBS DOOR
//	A0 bool       hardware handshaking
//	A1 bool       node active
//	A2 byte       COM / FOSSIL port number
//	A3 string[4]  port address in hex ("03F8"), "LOCL" for local nodes
//	A8 byte       IRQ
//	AC byte       I/O type: 0 standard UART, 1 FOSSIL, 2 Digiboard (2BA only)
func v2NodeSetup(size int) func(dir string, node int) error {
	return func(dir string, node int) error { return writeV2Node(dir, node, size) }
}

func writeV2Node(dir string, node, size int) error {
	if node < 1 || node > 254 {
		return fmt.Errorf("tw2002 v2: node %d out of range 1-254", node)
	}
	rec := make([]byte, size)
	putPString(rec[0x51:0x9B], fmt.Sprintf(`C:\NODE%d\`, node))
	putPString(rec[0x9B:0xA0], "DOOR")
	rec[0xA1] = 1
	rec[0xA2] = 1
	putPString(rec[0xA3:0xA8], "03F8")
	rec[0xA8] = 4
	f, err := os.OpenFile(filepath.Join(dir, "TWNODE.DAT"), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteAt(rec, int64(node*size)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// putPString stores s as a Turbo Pascal short string in field.
func putPString(field []byte, s string) {
	if len(s) > len(field)-1 {
		s = s[:len(field)-1]
	}
	field[0] = byte(len(s))
	copy(field[1:], s)
}
