package fixes

// SingleStep is the backport of 2.0's single-step autopilot.
const SingleStep = "single-step"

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
