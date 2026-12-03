package ships

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Ship class names are a Turbo Pascal typed constant, array[0..15] of
// string[22], in a unit that TW2002.EXE, TEDIT.EXE and EXTERN.EXE all
// link: 16 slots of 23 bytes (a length byte, then up to 22 characters)
// in each program's initialized data, with no relocations, and no
// checksum (the MZ header's is 0 and DOS ignores it). Each stock name is
// wrapped in TradeWars colour codes, e.g. "~cMerchant Cruiser~5": a class
// colour, the name, then back to colour 5.
//
// The game keeps only class numbers in its data files (SHIPFILE.DAT,
// ALIENS.DAT), so a renamed class shows everywhere the table is used:
// christening, ship info, the catalog list, the sector display, mail.
// A few sentences in TW2002.OVR name classes in plain text and keep the
// stock name ("A Scout Marauder can only carry a Density Scanner"), as do
// the SHIPn.ANS catalog pages, which are data files.
//
// Patching a copy changes the program. It is opt-in: PatchNames refuses
// any file that isn't the stock 1992 release, so it can't stack on
// another patch, and an unpatched game is never touched.

// nameTable is where one program keeps the table.
type nameTable struct {
	File   string
	SHA256 string // the stock file; anything else is refused
	Offset int    // file offset of slot 0's length byte
}

var nameTables = []nameTable{
	{"TW2002.EXE", "d81e91e518b32c0d7286421eea5b8e106612d649fd417f961df94f14ec7b9513", 0x14D96},
	{"TEDIT.EXE", "4a59b79aae7c768c627b45f171f63dfd263a28cf6793c3213c0a8f7595888145", 0xF2A6},
	{"EXTERN.EXE", "a63e09602a2d1d55506709204361761bf8de70e522a36ba03f493c18b6087157", 0xC2D6},
}

const (
	slotSize = 23
	slotText = slotSize - 1
	// MaxName is the longest name that fits a slot with its colour codes
	// ("~c" before, "~5" after).
	MaxName = slotText - 4
)

// StockNames are 1.03d's class names, colour codes removed.
var StockNames = [Classes]string{
	"*** Escape Pod ***", "Merchant Cruiser", "Scout Marauder", "Missile Frigate",
	"BattleShip", "Corporate FlagShip", "Colonial Transport", "CargoTran",
	"Merchant Freighter", "Imperial StarShip", "Havoc GunStar", "StarMaster",
	"Constellation", "T'Khasi Orion", "Tholian Sentinel", "Taurean Mule",
}

// CheckName reports why a name can't be a class name, or nil. Names are
// printable ASCII without "~" (TradeWars' colour code), and without the
// brackets and commas that the sector display puts around ship types,
// which would make the event stream's ship lines ambiguous.
func CheckName(name string) error {
	if name == "" || len(name) > MaxName {
		return fmt.Errorf("ship class names are 1 to %d characters", MaxName)
	}
	if strings.TrimSpace(name) != name {
		return fmt.Errorf("%q: no spaces at the start or end", name)
	}
	for _, r := range name {
		if r < 0x20 || r > 0x7e || strings.ContainsRune("~(),", r) {
			return fmt.Errorf("%q: ship class names can't use %q", name, r)
		}
	}
	return nil
}

// Renames maps class numbers to new names; classes not in it keep theirs.
type Renames map[int]string

// Check validates every class number and name.
func (r Renames) Check() error {
	for c, n := range r {
		if c < 0 || c >= Classes {
			return fmt.Errorf("no ship class %d", c)
		}
		if err := CheckName(n); err != nil {
			return err
		}
	}
	return nil
}

// Changed drops renames to a class's stock name, so a game whose names
// all match stock stays unpatched.
func (r Renames) Changed() Renames {
	out := Renames{}
	for c, n := range r {
		if c >= 0 && c < Classes && n != StockNames[c] {
			out[c] = n
		}
	}
	return out
}

// PatchNames renames classes in the copies of the programs in gameDir.
// It does nothing for an empty (or all-stock) rename. Run it only while no
// game program is running, before the universe is first saved: the
// patched programs are then part of the game's files, so recordings
// (whose dir_sha256 covers every file) replay against exactly them.
func PatchNames(gameDir string, r Renames) error {
	if err := r.Check(); err != nil {
		return err
	}
	r = r.Changed()
	if len(r) == 0 {
		return nil
	}
	// Read and check every program before writing any, so a refusal
	// leaves the game as it was.
	bufs := make([][]byte, len(nameTables))
	for i, t := range nameTables {
		b, err := os.ReadFile(filepath.Join(gameDir, t.File))
		if err != nil {
			return err
		}
		if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != t.SHA256 {
			return fmt.Errorf("%s is not the stock 1.03d program; refusing to patch it", t.File)
		}
		for c, name := range r {
			slot := b[t.Offset+c*slotSize : t.Offset+(c+1)*slotSize]
			text := string(slot[1 : 1+int(slot[0])])
			if !strings.HasPrefix(text, "~") || !strings.HasSuffix(text, "~5") {
				return fmt.Errorf("%s: ship class %d is %q, not a coloured name", t.File, c, text)
			}
			// Keep the class's own colour.
			s := text[:2] + name + "~5"
			clear(slot)
			slot[0] = byte(len(s))
			copy(slot[1:], s)
		}
		bufs[i] = b
	}
	for i, t := range nameTables {
		p := filepath.Join(gameDir, t.File)
		st, err := os.Stat(p)
		if err != nil {
			return err
		}
		if err := os.WriteFile(p, bufs[i], st.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

// Names reads the class names TW2002.EXE in gameDir shows, colour codes
// removed.
func Names(gameDir string) ([Classes]string, error) {
	var out [Classes]string
	t := nameTables[0]
	b, err := os.ReadFile(filepath.Join(gameDir, t.File))
	if err != nil {
		return out, err
	}
	if len(b) < t.Offset+Classes*slotSize {
		return out, fmt.Errorf("%s is too short for a ship name table", t.File)
	}
	for c := range out {
		slot := b[t.Offset+c*slotSize:]
		n := min(int(slot[0]), slotText)
		out[c] = stripColour(string(slot[1 : 1+n]))
	}
	return out, nil
}

func stripColour(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '~' && i+1 < len(s) {
			i++
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
