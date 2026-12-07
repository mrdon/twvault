package fixes

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strings"
)

// Offsets. TW2002.EXE's load image starts at 0x1F90 (its header); the
// resident unit with the number parsers is segment 0x5E2. TW2002.OVR's
// overlay segments start where the EXE's overlay stubs say.
const (
	exeImage  = 0x1F90
	exeParse  = exeImage + 0x5E2*16 // number-input unit
	ovrSteal  = 0x5E3F              // port: trade, steal, rob
	ovrBusted = 0x4B752             // caught stealing
	ovrPath   = 0x509AD             // is the path to a sector clear?
	// EXTERN.EXE's load image starts at 0x1490; segment 0x45E holds its
	// own copy of the path check.
	externPath = 0x1490 + 0x45E*16 + 0x9D1
)

// All is every fix, in the order the sysop sees them.
var All = []Fix{
	{
		ID:   "negatives",
		Name: "Fighter/shield overload",
		About: "Giving a corp mate, or a planet's shield bank, a negative number of " +
			"fighters or shields took them instead, past the ship's limits: 32,767 " +
			"fighters on a Scout Marauder could take StarDock. The minus sign is " +
			"now ignored wherever a trader types a number.",
		patches: []patch{
			// IntVal(s): Val(s) as an integer, 0 when blank. The patch
			// returns its absolute value (0 for -32768, which has none).
			bytesAt("TW2002.EXE", exeParse+0x713,
				hexb("8b865aff 8946fe 80be5cff00 7505 31c0 8946fe 8b46fe 89ec 5d ca0400"),
				hexb("8b865aff 80be5cff00 7502 31c0 99 31d0 29d0 7902 31c0 89ec 5d ca0400")),
			// InputReal: reads a line and Val()s it as a Real, then
			// stores Int() of it. The store reloaded the value it had
			// just written; that room now clears the sign bit.
			bytesAt("TW2002.EXE", exeParse+0x57E0,
				hexb("c47e06 268b05 268b5d02 268b5504"),
				hexb("80e67f 9090909090909090909090")),
		},
	},
	{
		ID:   "steal-holds",
		Name: "Free extra holds",
		About: "Trying to steal 365 equipment or 660 organics and getting busted " +
			"fined a negative number of holds, so the thief gained 32. The fine is " +
			"a 16-bit product that wraps. Steals are now limited to two digits " +
			"(99); Enter still takes as many as the holds allow.",
		patches: []patch{
			// The steal prompt's input length.
			bytesAt("TW2002.OVR", ovrSteal+0xCCA, hexb("b80300"), hexb("b80200")),
		},
	},
	{
		ID:   "colonists",
		Name: "Colonist megaholds",
		About: "A busted thief lost their holds and cargo but kept their colonists, " +
			"leaving more cargo than holds: \"imaginary\" holds to trade with. " +
			"Colonists are now confiscated with the rest.",
		patches: []patch{
			// Ore, organics, equipment = 0; colonists (player +108) too.
			bytesAt("TW2002.OVR", ovrBusted+0x5724,
				hexb("31c0 a3e634 31c0 a3e834 31c0 a3ea34"),
				hexb("31c0 a3e634 a3e834 a3ea34 a3f034 90")),
		},
	},
	{
		ID:   "take-all",
		Name: "Corporate megaholds",
		About: "Corp mates swapping ships in a citadel and loading with the planet's " +
			"(A) Take all, which skips the ship's checks, got up to 32,767 holds " +
			"and made goods from nothing. (A) is gone; (T) still loads cargo. " +
			"The planet menu still lists it, as it did under AEDIT.",
		patches: []patch{
			// The planet menu's "cmp al,'A'; jnz next": now always jumps.
			bytesAt("TW2002.EXE", exeImage+0x4709, hexb("7511"), hexb("eb11")),
		},
	},
	{
		ID:   "path-walk",
		Name: "Escape pod and maintenance crash",
		About: "Checking whether the way to a random sector was clear of fighters " +
			"and mines (where an escape pod flees to, where the Feds tow ships out " +
			"of FedSpace) walked past the end of the path when the sector was next " +
			"door, into memory the plotter never set: the game or the nightly " +
			"maintenance crashed (Runtime error 100) or hung. The check now stops " +
			"at the end of the path.",
		patches: []patch{
			// The walk's loop ends on "cur = destination", tested after
			// stepping on, so a one-hop path steps past it into
			// next[0], which the plotter never sets. The path's end is
			// next = 0 (the plotter sets it so), and the loop body
			// already checks the destination when it reaches it: end on
			// "cur = 0" instead. TW2002's other path walkers do.
			bytesAt("TW2002.OVR", ovrPath+0xD0, hexb("3b4606"), hexb("3d0000")),
			bytesAt("EXTERN.EXE", externPath+0xD0, hexb("3b4606"), hexb("3d0000")),
		},
	},
}

// bytesAt is a patch that replaces old with new at off in file, the same
// length so nothing moves. It must touch no relocation (EXE) or fixup
// (overlay): those are rewritten when the program loads.
func bytesAt(file string, off int, old, new []byte) patch {
	if len(old) != len(new) {
		panic(fmt.Sprintf("fixes: %s at %#x changes length", file, off))
	}
	return bytePatch{file, off, old, new}
}

type bytePatch struct {
	file     string
	off      int // file offset
	old, new []byte
}

func (p bytePatch) apply(fs *files) error {
	b, err := fs.get(p.file, true)
	if err != nil {
		return err
	}
	if p.off+len(p.old) > len(b) {
		return fmt.Errorf("%s: %w", p.file, ErrNotStock)
	}
	at := b[p.off : p.off+len(p.old)]
	switch {
	case bytes.Equal(at, p.new):
	case bytes.Equal(at, p.old):
		copy(at, p.new)
	default:
		return fmt.Errorf("%s at %#x: %w", p.file, p.off, ErrNotStock)
	}
	return nil
}

func (p bytePatch) applied(fs *files) (bool, error) {
	b, err := fs.get(p.file, false)
	if err != nil {
		return false, err
	}
	return p.off+len(p.new) <= len(b) && bytes.Equal(b[p.off:p.off+len(p.new)], p.new), nil
}

func (p bytePatch) span() (string, int, int) { return p.file, p.off, p.off + len(p.new) }

// hexb decodes hex with spaces; the catalogue is constant, so a typo
// panics at start-up (and in the tests).
func hexb(s string) []byte {
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		panic("fixes: " + err.Error())
	}
	return b
}

// The login code that refills a trader's turns on a new day: "daily :=
// Trunc(SHIPSTAT[class] factor * turns_per_day); if turns <= daily and
// laston < today then turns := daily; laston := today".
const ovrLoginTurns = 0x470E0 // its "mov [turns],ax"

// RollingTurns is the mode a host who grants turns itself patches in.
const RollingTurns = "rolling-turns"

// Modes are patches a universe opts into for a different game, not bug
// fixes: never in IDs, so no game gets one by default. Their IDs follow
// All's rules.
var Modes = []Fix{
	{
		ID:   RollingTurns,
		Name: "Rolling turns",
		About: "The game no longer refills turns on a trader's first call of a day; " +
			"the host adds turns over time by editing the trader's record. The last-on " +
			"date is still kept, for idle-trader deletion and the destroyed lockout, and " +
			"new traders still start with a day's turns. A trade-in still cuts turns to " +
			"the new ship's day.",
		patches: []patch{
			// The refill's turns store goes; the last-on store after it
			// stays.
			bytesAt("TW2002.OVR", ovrLoginTurns, hexb("a3dc34"), hexb("909090")),
			// The test's "turns <= daily" ("and al,dl") goes too, so
			// last-on moves on every new day even for a trader holding
			// more than a day's turns: idle deletion and the daily
			// experience bonus read it.
			bytesAt("TW2002.OVR", ovrLoginTurns-0x34, hexb("22c2"), hexb("9090")),
		},
	},
}

// IsMode reports whether id is one of Modes, not a bug fix.
func IsMode(id string) bool {
	for _, m := range Modes {
		if m.ID == id {
			return true
		}
	}
	return false
}
