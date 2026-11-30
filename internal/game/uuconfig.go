package game

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
)

// Ultimate Universe 2.04 keeps its settings in binary files that its
// CONFIG.EXE (a full-screen editor) writes. tw generates them directly:
// the values below are exactly what CONFIG.EXE 2.04 saves for a fresh
// install with every setting left at its default. Each file is 912 bytes
// of little-endian 32-bit fields, with five 30-byte names at the start of
// a dimension file.
const uuConfigSize = 912

type uuField struct {
	off int
	val int32
}

// CONFIG.U@: hardware/master controls shared by all dimensions.
var uuGlobalDefaults = []uuField{
	{0x138, 85}, {0x13C, 85}, {0x140, 85}, {0x144, 1}, {0x148, 1}, {0x150, 1},
	{0x15C, 300}, {0x168, 1}, {0x178, 50}, {0x17C, 85}, {0x180, 200},
	{0x184, 4}, {0x188, 560}, {0x18C, 3}, {0x198, 2369}, {0x19C, 85},
}

// CONFIG.UU: the settings of dimension U, the only dimension the
// unregistered game supports.
var uuDimensionDefaults = []uuField{
	{0x130, 516}, {0x134, 357}, {0x138, 2500}, {0x13C, 3000}, {0x140, 5},
	{0x144, 20}, {0x148, 43}, {0x14C, 37}, {0x150, 9}, {0x154, 50},
	{0x158, 500000}, {0x15C, 5}, {0x160, 4}, {0x164, 2000000},
	{0x168, 2000000}, {0x16C, 1}, {0x170, 85}, {0x174, -2}, {0x178, 6},
	{0x17C, 2}, {0x180, 6}, {0x184, 1}, {0x188, 100}, {0x18C, 2500},
	{0x190, 100000}, {0x194, 450}, {0x198, 25000}, {0x19C, 5000000},
	{0x1A0, 42}, {0x1A4, 35}, {0x1A8, 3}, {0x1AC, 3}, {0x1B0, 400},
	{0x1B4, 7500000}, {0x1B8, 1000}, {0x1BC, 1}, {0x1C0, 1}, {0x1C8, 300},
	{0x1D4, 5}, {0x1D8, 1}, {0x1DC, 1}, {0x1E0, 24}, {0x1E4, 500000},
	{0x1E8, 203}, {0x1EC, 37}, {0x1F0, 70}, {0x1F4, 125}, {0x1F8, 331},
	{0x1FC, 32}, {0x200, 60000}, {0x204, 500}, {0x208, 1000000000},
	{0x20C, 2000000000}, {0x210, 500000}, {0x214, 100000000},
	{0x218, 100000000}, {0x21C, 4000}, {0x220, 4000}, {0x224, 200},
	{0x228, 25}, {0x22C, 100}, {0x230, 30000}, {0x234, 30}, {0x238, 7510},
	{0x23C, 1300}, {0x240, 4700}, {0x244, 16197}, {0x248, 8983},
	{0x24C, 14020}, {0x250, 200000000}, {0x254, 200000000}, {0x258, 22000},
	{0x25C, 3500000}, {0x260, 3500000}, {0x264, 15000}, {0x268, 15000},
	{0x26C, 50}, {0x270, 2000}, {0x274, 500}, {0x278, 500000},
	{0x27C, 30000000}, {0x280, 3}, {0x288, 1}, {0x28C, 1}, {0x290, 1},
	{0x294, 1}, {0x298, 1}, {0x29C, 1}, {0x2A0, 1}, {0x2A4, 1}, {0x2A8, 1},
	{0x2AC, 1}, {0x2B0, 1}, {0x2B4, 5000}, {0x2E0, 60}, {0x2E4, 1},
	{0x2E8, 1}, {0x2EC, 1}, {0x2F0, 1}, {0x2F4, 1}, {0x2F8, 1}, {0x2FC, 1},
	{0x300, 1}, {0x304, 1}, {0x308, 1}, {0x30C, 1}, {0x310, 1}, {0x314, 1},
	{0x318, 1}, {0x31C, 15000}, {0x324, 30}, {0x33C, 5000000},
	{0x340, 60000000}, {0x344, 173000}, {0x348, 2120000}, {0x34C, 60000},
	{0x350, 100}, {0x354, 34000}, {0x358, 175000}, {0x35C, 34000},
	{0x360, 1000000}, {0x364, 12000}, {0x368, 2000}, {0x36C, 190000},
	{0x370, 281}, {0x374, 251}, {0x378, 96}, {0x37C, 98}, {0x384, 1},
	{0x388, 10}, {0x38C, 100000000},
}

var uuDimensionNames = []string{
	"The Unnamed Dimension", "Federation", "Cabal", "Anti-Establing", "unit",
}

func uuConfigFile(fields []uuField, names []string) []byte {
	b := make([]byte, uuConfigSize)
	for i, n := range names {
		copy(b[i*30:i*30+29], n)
	}
	for _, f := range fields {
		binary.LittleEndian.PutUint32(b[f.off:], uint32(f.val))
	}
	return b
}

// uuNodes is how many node files (BBS.U0 ... ) are written.
const uuNodes = 10

// uuNodeFile is a BBS.U<n> node file: the directory holding the drop
// file, then CONFIG.EXE's menu indexes for comm support (2 = Standard
// internal UART driver), drop file type (3 = GAP DOOR.SYS), baud
// (0 = locked), handshake (0 = none), parity (0 = none), word length
// (3 = 8 bits) and stop bits (0 = 1).
func uuNodeFile(node int) []byte {
	if node < 1 {
		node = 1 // node 0 is used when UUNODE is unset
	}
	s := fmt.Sprintf("C:\\%s\\\r\n", nodeDirName(node))
	for _, v := range []int{2, 3, 0, 0, 0, 3, 0} {
		s += fmt.Sprintf("%d\r\n", v)
	}
	return []byte(s)
}

// configureUU writes CONFIG.U@, CONFIG.UU and the node files, leaving any
// existing settings alone.
func configureUU(gameDir string) error {
	files := map[string][]byte{
		"CONFIG.U@": uuConfigFile(uuGlobalDefaults, nil),
		"CONFIG.UU": uuConfigFile(uuDimensionDefaults, uuDimensionNames),
	}
	for n := 0; n < uuNodes; n++ {
		files[fmt.Sprintf("BBS.U%d", n)] = uuNodeFile(n)
	}
	for name, data := range files {
		p := filepath.Join(gameDir, name)
		if _, err := os.Stat(p); err == nil {
			continue
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
