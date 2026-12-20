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
	ovrCIM    = 0x25853             // computer: interrogation mode
	// EXTERN.EXE's load image starts at 0x1490; segment 0x45E holds its
	// own copy of the path check.
	externPath = 0x1490 + 0x45E*16 + 0x9D1
)

// All is every bug fix, in the order the sysop sees them.
var All = []Fix{
	{
		ID:   "negatives",
		Kind: BugFix,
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
		Kind: BugFix,
		Name: "Free extra holds",
		About: "Trying to steal 365 equipment or 656 organics and getting busted " +
			"fined a negative number of holds, so the thief gained up to 32. The " +
			"fine is the haul's worth, a 16-bit product that wrapped. It is now " +
			"worked out in full, so a big haul costs more holds, not fewer; any " +
			"count up to 999 can still be typed.",
		patches: []patch{
			// Busted: the fine is Trunc(worth/1000) holds, worth being
			// the product's per-hold value (organics 50, equipment 90)
			// times the count tried. "mul word [bp-2]" leaves the full
			// product in DX:AX, but the "cwd" after it replaced DX with
			// AX's sign, so 365*90 = 32,850 became -32,686. Without it
			// DX:AX is the true LongInt (at most 999 times a word, far
			// under 2^31) that the Real conversion after it expects.
			// AEDIT cut the prompt to two digits instead, which left
			// Enter (every empty hold) wrapping on big ships.
			bytesAt("TW2002.OVR", ovrSteal+0x1273, hexb("99"), hexb("90")),
		},
		upgrades: []patch{
			// Games made before 12 December 2026 have AEDIT's fix
			// instead: the steal prompt's input length, 3, cut to 2.
			bytesAt("TW2002.OVR", ovrSteal+0xCCA, hexb("b80200"), hexb("b80300")),
		},
	},
	{
		ID:   "colonists",
		Kind: BugFix,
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
		Kind: BugFix,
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
		Kind: BugFix,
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
	{
		ID:   "cim-report",
		Kind: BugFix,
		Name: "Port report crash",
		About: "The computer's interrogation mode (what helper programs read) " +
			"crashed with Runtime error 207 on its port report (R) unless the " +
			"trader had traded, or asked the computer for a port report, " +
			"earlier in the call. The report no longer reads the cargo it " +
			"never used.",
		patches: []patch{
			// Interrogate's R, per port: "for j2 := 1 to 3 do begin
			// a[j2] := Trunc(Cargo[0][j2]); b[j2] := Trunc(Cargo[3][j2])
			// end". b is never read, and Cargo[3] (the trader's cargo)
			// is only set by trading (port or planet) or a port report,
			// so until then it is whatever memory held: Trunc of a Real
			// over 2^31 halts with error 207. The b store's start
			// ("mov di,[bp-132h]") becomes a jump past it, its Trunc
			// (whose fixup stays) and store, to the loop's
			// "cmp [bp-132h],3".
			bytesAt("TW2002.OVR", ovrCIM+0x5252, hexb("8bbe"), hexb("eb25")),
		},
	},
	{
		ID:   "hardware-max",
		Kind: BugFix,
		Name: "Negative hardware Max",
		About: "With millions of credits, the \"(Max N)\" when buying fighters, shields " +
			"and other hardware at Sol and the StarDock, and the commerce report's " +
			"\"You can buy\", showed a wrong or negative number: what the credits " +
			"buy was cut to 16 bits past 32,767. It now stops there, so the ship's " +
			"room sets the Max. Buying itself was never affected.",
		patches: maxBuyPatches(),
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
		Kind: Mode,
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
	{
		ID:   PortTrade,
		Kind: Mode,
		Name: "Port trades",
		About: "Sector displays show what a port buys (B) and sells (S) after its " +
			"class, as later versions do: \"Gitosy, Class 2 (BSB)\" for fuel ore, " +
			"organics and equipment. Sol and the StarDock are unchanged.",
		patches: []patch{
			// Free the second copies (see ovrLifeSupport).
			bytesAt("TW2002.OVR", ovrSector+0x36AD, hexb("bf2b32"), hexb("bf461f")),
			bytesAt("TW2002.OVR", ovrSector+0x3644, hexb("bfe631"), hexb("bffb1e")),
			bytesAt("TW2002.OVR", ovrLifeSupport,
				append([]byte{57}, "~6Life Support knocked out!  Energy generation shut down"...),
				portTradeCave),
			bytesAt("TW2002.OVR", ovrBattlePts, append([]byte{17}, "~5 batt"...), portTradeTable),
			// "call portTradeCave" in the "les di,[bp+6]"'s 3 bytes.
			bytesAt("TW2002.OVR", ovrPortWrite, hexb("c47e06"), hexb("e80e26")),
		},
	},
}

// PortTrade is the mode that shows what a port buys and sells.
const PortTrade = "port-trade-display"

// The sector display's overlay segment (stub 0x5A4). Its Ports line is
// built in a temp string at [bp-0x286]: "~3Ports   ~2: ~1", the name,
// "~2, ~3Class ~1", Str(class); then "les di,[bp+6]" starts the call
// that writes it. It is the only place 1.03d shows a port's class.
const (
	ovrSector    = 0xD1C6
	ovrPortWrite = ovrSector + 0xC1A
	// Two messages the segment holds twice, word for word ("Life
	// Support knocked out!", "battle points!"): each second copy's one
	// reader is pointed at the first, freeing the copy.
	ovrLifeSupport = ovrSector + 0x322B // read at +0x36AD; 58 bytes, now code
	ovrBattlePts   = ovrSector + 0x31E6 // read at +0x3644; 18 bytes, now a table
)

// portTradeCave appends " (BSB)" to the temp for classes 1-8, a B or S
// for fuel ore, organics and equipment from the top bits of the class's
// table byte (set: sells; the bit after them ends the loop), then does
// the "les di,[bp+6]" its call replaced. Classes 0 and 9 get nothing.
// The temp holds at most 124 characters (the name field is under 84),
// so cbw zero-extends its length and six more fit. It is near-called
// and calls nothing, so it needs no overlay fixup.
//
//	mov bx,[3556]; dec bx; cmp bx,7; ja done   ; class-1, 0..7
//	mov dl,cs:[bx+31E6]
//	mov al,[bp-286]; cbw; xchg di,ax; lea di,[bp+di-285]
//	add byte [bp-286],6; push ss; pop es; cld
//	mov ax,' ('; stosw
//	l: shl dl,1; jz e; mov al,'B'; jnc s; mov al,'S'; s: stosb; jmp l
//	e: mov al,')'; stosb
//	done: les di,[bp+6]; ret
var portTradeCave = hexb("8b1e5635 4b 83fb07 772b 2e8a97e631 8a867afd 98 97 8dbb7bfd 80867afd06" +
	"16 07 fc b82028 ab d0e2 7409 b042 7302 b053 aa ebf3 b029 aa c47e06 c3")

// portTradeTable is classes 1-8's trades, fuel ore in bit 7: BBS, BSB,
// SBB, SSB, SBS, BSS, SSS, BBB, each with the end bit (0x10).
var portTradeTable = hexb("30 50 90 d0 b0 70 f0 10")
