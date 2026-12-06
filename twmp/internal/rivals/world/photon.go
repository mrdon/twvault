package world

import "github.com/mrdon/twvault/internal/events"

// Photon missiles: fired into the sector next door, they put its
// fighters and mines out of action for the game's photon wave, a few
// seconds, so a hunter moves straight in past any guards (probed:
// 2,500 guards, and the ship behind them destroyed). The ship's own
// fighters and shields still fight. The status does not show the
// missiles aboard, so the rival counts them.

// photonNotice counts a missile fired, and none left after the ship
// is lost.
func (w *World) photonNotice(n *events.Notice) {
	switch n.Kind {
	case "photon_fired":
		w.Photons = max(0, w.Photons-1)
	case "ship_destroyed":
		w.Photons = 0
	}
}

// PhotonsOn says whether the game has photon missiles on.
func (w *World) PhotonsOn() bool { return w.PhotonWave > 0 }

// Approach is a sector next door to s that warps into it, the rival
// can enter and has a known way to, nearest first, 0 if none: where a
// hunter fires a photon from. FedSpace counts (firing from it is fine);
// a lane does too.
func (w *World) Approach(s int) int {
	dist := w.Dist()
	best, bd := 0, 0
	for _, n := range w.SectorIDs() {
		sec := w.Sectors[n]
		if n == s || w.Unsafe(n) || sec == nil {
			continue
		}
		into := false
		for _, x := range sec.Warps {
			into = into || x == s
		}
		d, ok := dist[n]
		if n == w.Here {
			d, ok = 0, true
		}
		if into && ok && (best == 0 || d < bd) {
			best, bd = n, d
		}
	}
	return best
}
