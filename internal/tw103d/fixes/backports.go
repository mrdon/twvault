package fixes

import "slices"

// SingleStep is the backport of 2.0's single-step autopilot.
const SingleStep = "single-step"

// LastSteal is the backport of 2.0's memory of where a thief last
// stole.
const LastSteal = "last-steal"

// Backports are behaviours from later official TradeWars versions,
// patched into 1.03d. Like modes they are opt-in, never in IDs, and
// their IDs follow All's rules.
var Backports = []Fix{
	{
		ID:   SingleStep,
		Kind: Backport,
		Name: "Single-step autopilot",
		About: "From TradeWars 2002 2.0 beta 0.18 (August 1993), as later versions " +
			"do it: the autopilot's Single step asks \"Stop in this sector?\" at " +
			"every sector on the course, empty ones too, instead of making one hop " +
			"and dropping back to the Command prompt. N goes on, Y stops there; the " +
			"destination is reached without asking, as before.",
		patches: []patch{
			bytesAt("TW2002.EXE", exeAutoSingle,
				hexb("c606559901 c606419900 a1e034 a3883d e9cd02"),
				hexb("a04799 0a065299 0a064699 08065599 90909090")),
		},
	},
	{
		ID:   LastSteal,
		Kind: Backport,
		Name: "Guards remember the last steal",
		About: "From TradeWars 2002 2.0 wide beta 1 (December 1993), as 2.0 does it: " +
			"a trader who robs or steals at a port and then tries again there " +
			"before thieving anywhere else is busted, \"You realize the guards saw " +
			"you last time!\". Stock 1.03d remembers only a thief it caught, so a " +
			"trader could sell and steal at one port all day; now the cycle needs " +
			"two ports. As in 2.0 the game forgets on leaving it, and trading is " +
			"unaffected.",
		patches: []patch{
			// Free the second copies (see ovrStealCave, ovrStealCave2).
			bytesAt("TW2002.OVR", ovrSteal+0x12E7, hexb("bfc307"), hexb("bf7f01")),
			bytesAt("TW2002.OVR", ovrStealCave,
				append([]byte{71}, "~5(~dYou suddenly remember that you were caught stealing here before~5)"...),
				lastStealCave),
			bytesAt("TW2002.OVR", ovrStealCave2,
				append([]byte{48}, "~5You leave the port.  Maybe some other day, eh?"...),
				lastStealCave2),
			// Rob and steal: "if PlayerNum = Rec.Robber" becomes "call
			// check" with the sector loaded first; the jnz stays.
			bytesAt("TW2002.OVR", ovrSteal+0x1F9, hexb("a1743d 3b46da 7528"), hexb("a17e3d e8dc03 7528")),
			bytesAt("TW2002.OVR", ovrSteal+0x83D, hexb("a1743d 3b46da 7528"), hexb("a17e3d e898fd 7528")),
			// Their bust message's "mov di,msg" becomes "call pick".
			bytesAt("TW2002.OVR", ovrSteal+0x217, hexb("bf0000"), hexb("e8a905")),
			bytesAt("TW2002.OVR", ovrSteal+0x85B, hexb("bfa905"), hexb("e865ff")),
			// The thievery menu's loop exit, "or al,al; jnz exit",
			// becomes "call leave".
			bytesAt("TW2002.OVR", ovrSteal+0x16BA, hexb("08c07503"), hexb("e816f190")),
		},
	},
}

// The autopilot, TW2002.EXE's main segment +0x2E63, autopilot(single):
// each hop warps, then "if single: stop := true; engaged := false;
// exit" (+0x2F74). Otherwise it asks "Stop in this sector" when stop
// ([9955]) is set, which the sector display does for a port, planet or
// trader while an alert flag is on ([9947], [9952], [9946]: Y and S
// set all three, Express clears them). The destination never asks.
//
// The patch replaces the single-step exit, 19 bytes, with "stop |=
// any alert flag" and falls through to Alert mode's path: every sector
// asks, the destination doesn't, and Express chosen at a stop (which
// clears the flags) runs on to the destination as Express does. The
// replaced code is DS-relative moves and a near jump, with no EXE
// relocation, and nothing jumps into it.
const exeAutoSingle = exeImage + 0x2F74

// 2.0 keeps a global, the sector of the last thievery menu: set when
// the menu's loop ends (after one rob, steal or Q), zeroed when the
// game starts, never saved. Its rob and steal both open with "Robber =
// me or last = here", busting for 5,000 with the guards message when
// it is the sector. v3 moved it into the trader's record, so leaving
// the game no longer clears it; 1.03d's record has no free word, so
// this is 2.0's. Unlike 2.0 nothing zeroes it at start: the
// emulator's memory starts zeroed, and on DOS a leftover value matters
// only if it is the sector the first steal is in.
//
// 1.03d's TWO02 overlay segment (ovrSteal) has the menu at +0x142A,
// RobPort at +0x1B0 and StealFromPort at +0x7F4. DS:3DB8, a word no
// code in TW2002.EXE or TW2002.OVR reads or writes (tw1x's G_3DB8),
// holds the sector record (SectorRecNo, DS:3D7E). The caves go where
// StealFromPort's own copies of two of RobPort's messages were
// ("remember ... caught stealing", "Maybe some other day"): their
// readers now use RobPort's. Every cave is near-called from the same
// segment and touches no fixup.
const (
	ovrStealCave  = ovrSteal + 0x5A9 // 72 bytes: message and check
	ovrStealCave2 = ovrSteal + 0x7C3 // 49 bytes: pick and leave
)

// lastStealCave is 2.0's message, then check, which a site calls with
// ax = the sector and returns ZF set for a bust: last = here, or the
// old test, PlayerNum = Rec.Robber ([bp-26h]).
//
//	+0x00 db 49,"~5(~dYou realize the guards saw you last time!~5)"
//	+0x32 cmp ax,[3DB8]; je r; mov ax,[3D74]; cmp ax,[bp-26]; r: ret
var lastStealCave = slices.Concat(
	append([]byte{49}, "~5(~dYou realize the guards saw you last time!~5)"...),
	hexb("3b06b83d 7406 a1743d 3b46da c3"),
	make([]byte, 9))

// lastStealCave2 is pick, which loads the bust message for the call
// after it (RobPort's at +0, or 2.0's when the sector is last), then
// leave, which ends the thievery menu as its loop did, noting the
// sector. leave returns to the loop when al = 0 and otherwise exits
// the menu itself (mov sp,bp drops the near call's return).
//
//	pick:  mov di,0; mov ax,[3D7E]; cmp ax,[3DB8]; jne r; mov di,5A9; r: ret
//	leave: or al,al; je r; mov ax,[3D7E]; mov [3DB8],ax
//	       mov sp,bp; pop bp; retf; r: ret
var lastStealCave2 = slices.Concat(
	hexb("bf0000 a17e3d 3b06b83d 7503 bfa905 c3"),
	hexb("08c0 740a a17e3d a3b83d 89ec 5d cb c3"),
	make([]byte, 18))
