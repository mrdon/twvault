package web

import "github.com/mrdon/twvault/twmp/internal/replays"

// The best moments' thumbnails: a small ANSI-style scene per kind, in
// the VGA palette, drawn as text (the approved prototype's art). The
// clip itself is a click away in the replay viewer; rendering five GIFs
// for a page view would cost far more than it shows.

// sceneLine is one line of a thumbnail: C is its colour class (y, c, r,
// g, w, d: yellow, cyan, red, green, white, dim).
type sceneLine struct{ C, T string }

var scenes = map[string][]sceneLine{
	replays.KindClaim: {{"d", "  ·    ·      ·"}, {"c", "       ▄███▄"}, {"c", "      ███████"},
		{"y", "       ▀███▀  ◄═══"}, {"w", "  Landing party ashore"}, {"y", "  Planet claimed!"}},
	replays.KindCapture: {{"r", "  ░▒▓ INVASION ▓▒░"}, {"c", "       ▄███▄"}, {"c", "      ███████"},
		{"r", "  ═══► ▀███▀  ◄═══"}, {"w", "  Defenses down"}, {"y", "  Planet captured!"}},
	replays.KindKill: {{"d", "   ·        ·"}, {"r", `     \  *  /`}, {"y", "   ── * * * ──"},
		{"r", `     /  *  \`}, {"w", "  Target destroyed."}, {"d", "  Fighters lost: 0"}},
	replays.KindDeath: {{"r", "  ▓▓ HULL BREACH ▓▓"}, {"d", ""}, {"y", `     \ | /`}, {"r", "   ── BOOM ──"},
		{"y", `     / | \`}, {"w", "  Your ship is lost."}},
	replays.KindPlanet: {{"d", " ·      ·     ·"}, {"g", "      ▄▄███▄▄"}, {"g", "     █████████"},
		{"g", "      ▀▀███▀▀"}, {"w", "  A new world forms"}, {"d", "  Genesis torpedo"}},
	replays.KindTrade: {{"w", "  We'll buy them for"}, {"y", "  a fair price."}, {"d", ""},
		{"w", "  Your offer?"}, {"g", "  Done. Pleasure doing"}, {"g", "  business."}},
	replays.KindAmbush: {{"r", "  ▓▓ INCOMING FIRE ▓▓"}, {"d", ""}, {"w", "  Enemy fighters!"},
		{"r", "  Shields failing"}, {"w", "  Fighters lost"}, {"y", "  Retreat? (Y/N)"}},
	replays.KindFed: {{"c", "  ═══ FEDSPACE ═══"}, {"d", ""}, {"w", "  The Federation"},
		{"w", "  does not tolerate"}, {"r", "  fighters here."}, {"d", "  Fighters lost"}},
	replays.KindRank: {{"d", ""}, {"y", "  * PROMOTION *"}, {"d", ""}, {"w", "  A new title"},
		{"c", "      » in the rankings"}, {"d", ""}},
	replays.KindPort: {{"d", "  ·     ·"}, {"r", "    ▄▀▄▀▄▀▄"}, {"y", "   ▓▒░ * ░▒▓"},
		{"r", "    ▀▄▀▄▀▄▀"}, {"w", "  The port is rubble."}, {"d", ""}},
	replays.KindReward: {{"y", "  $$ REWARD $$"}, {"d", ""}, {"w", "  The bounty is paid"},
		{"y", "  in full."}, {"d", ""}, {"d", "  Galactic Bank"}},
	replays.KindRobbery: {{"r", "  ░▒▓ ALARM ▓▒░"}, {"d", ""}, {"w", "  The port's vault"},
		{"y", "  is lighter now."}, {"d", ""}, {"d", "  Get out. Fast."}},
	replays.KindTheft: {{"r", "  ░▒▓ ALARM ▓▒░"}, {"d", ""}, {"w", "  Cargo slips aboard"},
		{"y", "  unpaid for."}, {"d", ""}, {"d", "  Get out. Fast."}},
}

// clipScene is a clip's thumbnail: a saved replay, by its player.
func clipScene(player string) []sceneLine {
	return []sceneLine{{"y", "  ╔════════════╗"}, {"y", "  ║  ► REPLAY  ║"}, {"y", "  ╚════════════╝"},
		{"d", ""}, {"w", "  Saved by"}, {"c", "  " + player}}
}
