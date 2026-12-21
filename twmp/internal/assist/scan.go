package assist

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/events"
)

// Looking before leaping (F16). With a long range scanner aboard, every
// errand density-scans from each sector it arrives in before its next
// warp (free: 1.03d deducts a turn only for a holo scan), and keeps out
// of a neighbour whose density what is known of it can't explain:
// someone's fighters, mines or ship, maybe. Such a sector is suspected
// for the day, a hazard to routes, kept in the notebook and listed by
// the Hazards report as suspected. A holo scan (one turn) is made only
// when a suspected sector is the one the errand can't do without (the
// only way on, or where it is going): it shows what is there.
//
// The masses are 1.03d's as measured (docs: helper-features.md F16):
// a port 100, a planet 500, a fighter 5. 1.03d's density table has no
// nav hazard or anomaly column; a version that shows them is heeded.
const (
	massPort    = 100
	massPlanet  = 500
	massFighter = 5
)

// suspect is a sector a scan made the helper keep out of.
type suspect struct {
	Density  int    `json:"density"`
	Expected int    `json:"expected"`
	Why      string `json:"why"` // nav hazard, anomaly or what a holo showed
	Holo     bool   `json:"holo,omitempty"`
	Date     string `json:"date"`
}

func (h *helper) today() string { return h.w.Date.Format(time.DateOnly) }

// suspected says whether a scan today made a sector one to keep out of.
func (h *helper) suspected(s int) bool {
	z, ok := h.nb.Suspects[s]
	return ok && z.Date == h.today()
}

// scanner is the ship's long range scanner, "" with none or while the
// gear is unknown (a status may come without it, as 1.03d's first
// after login does). Once a status has shown the gear it alone says:
// 1.03d's comes from the ship's record every turn, and the info display
// shows it too, so it follows a scanner bought by hand or a new ship.
// What this call's scans found out (noScanner, hasScanner) stands in
// only while the gear is unknown: a refused scan kept after the gear
// showed a scanner made the helper insist there was none, I or not.
func (h *helper) scanner() string {
	switch {
	case h.self.Status.Gear != nil:
		return h.self.Status.Gear.Scanner
	case h.noScanner:
		return ""
	case h.hasScanner:
		return "density"
	}
	return ""
}

// gearKnown: a status has shown the ship's gear, or a scan settled it.
func (h *helper) gearKnown() bool {
	return h.self.Status.Gear != nil || h.noScanner || h.hasScanner
}

// noScannerKnown: the ship is known to have no long range scanner. While
// the gear is unknown the helper claims nothing and finds out by
// scanning.
func (h *helper) noScannerKnown() bool { return h.gearKnown() && h.scanner() == "" }

const noScannerNote = "No scanner: answer Yes to go blind. A density scanner is 2,000 cr at the StarDock."

// view is what the player was last shown of a sector, up close or by
// holo scan; nil if nothing.
func (h *helper) sectorView(s int) *events.SectorView {
	if sec := h.w.Sectors[s]; sec != nil {
		return &sec.SectorView
	}
	return h.w.Scanned[s]
}

// fedSpace: no one may deploy fighters there, so its density is never
// a threat (ships parked in it are many).
func (h *helper) fedSpace(s int) bool {
	if s >= 1 && s <= 10 || s == h.w.StarDock() {
		return true
	}
	v := h.sectorView(s)
	return v != nil && (v.Cluster == "The Federation" || strings.Contains(v.Beacon, "FedSpace"))
}

// explains says whether what is known of a sector accounts for its
// density, and the most of it that could be accounted for. A sector
// may hold a port (one) and planets the helper hasn't seen, and a
// beacon (mass 1, under a fighter's). Unseen planets are capped at
// unseenPlanets, and at the game's planets per sector less those seen:
// a density only many unseen planets could explain is far likelier
// fighters or mines (QA: 8,601 = a port and 17 planets, or 1,500
// Ferrengi fighters and 25 mines), and being wrong costs the ship.
// Less than a fighter's mass left over is nothing that could hurt.
func (h *helper) explains(s, density int) (bool, int) {
	v := h.sectorView(s)
	exp, seen := 0, 0
	portKnown := h.w.Ports[s] != nil
	if v != nil {
		if v.Port != nil && !v.PortDestroyed {
			exp += massPort
		}
		seen = len(v.Planets)
		exp += massPlanet * seen
		if f := v.Fighters; f != nil && f.Owner == "yours" {
			exp += massFighter * f.Count
		}
		portKnown = true
	} else if portKnown {
		exp += massPort
	}
	r := density - exp
	if r < massFighter {
		return true, exp
	}
	// What unseen planets (and an unseen port) could weigh, the most of
	// it under the density: what it expected.
	n := min(r/massPlanet, unseenPlanets, max(h.maxPlanets()-seen, 0))
	best := exp + n*massPlanet
	if !portKnown && density-best >= massPort {
		best += massPort
	}
	return density-best < massFighter, best
}

// unseenPlanets is the most planets the helper credits a scan with
// that it hasn't seen: more than two in a sector never seen is rare.
const unseenPlanets = 2

// maxPlanets is the planets one sector may hold: the game's, once the
// player listed it, else 1.03d's default.
func (h *helper) maxPlanets() int {
	if h.nb.MaxPlanets > 0 {
		return h.nb.MaxPlanets
	}
	return 5
}

// scanned folds in a density or holo scan, the helper's or the
// player's own.
func (h *helper) scanned(sc *events.Scan) {
	h.readDensities(sc)
	switch sc.Kind {
	case "density":
		for _, ss := range sc.Sectors {
			h.density(ss)
		}
	case "holo":
		for _, ss := range sc.Sectors {
			h.holo(&ss.SectorView)
		}
	}
}

func (h *helper) density(ss events.ScanSector) {
	s := ss.Sector
	if ss.Density == nil || s == 0 {
		return
	}
	ok, exp := h.explains(s, *ss.Density)
	// A holo scan cleared it at this density: the next density scan
	// says nothing new (it would undo the holo's word).
	ok = ok || h.cleared[s] == *ss.Density && *ss.Density > 0
	// The ship just came from it and saw it up close: what it saw
	// there outweighs a density it can't account for (a ship parked
	// there weighs in, but isn't one to keep out of). Smart move had
	// stopped on a course back through it (QA).
	if v := h.w.Sectors[s]; s == h.left && v != nil && len(threats(&v.SectorView)) == 0 {
		ok = true
	}
	odd := ss.Anomaly != nil && *ss.Anomaly || ss.NavHaz != nil && *ss.NavHaz > 0
	if (ok || h.fedSpace(s)) && !odd {
		delete(h.nb.Suspects, s)
		return
	}
	if h.nb.Suspects == nil {
		h.nb.Suspects = map[int]suspect{}
	}
	z := suspect{Density: *ss.Density, Expected: exp, Date: h.today()}
	switch {
	case ss.Anomaly != nil && *ss.Anomaly:
		z.Why = "anomaly"
	case ss.NavHaz != nil && *ss.NavHaz > 0:
		z.Why = fmt.Sprintf("nav hazard %d%%", *ss.NavHaz)
	}
	// Only a new suspect stops a script: one already kept out of today
	// was known before this scan, unless it now shows something odd.
	if old, seen := h.nb.Suspects[s]; !seen || old.Date != z.Date || z.Why != "" && old.Why != z.Why {
		h.suspectStop(s, z)
	}
	h.nb.Suspects[s] = z
}

// holo settles a suspected sector by what the holo scan showed: others'
// fighters or mines, or a Ferrengi, keep it a hazard; anything else
// clears it.
func (h *helper) holo(v *events.SectorView) {
	z, ok := h.nb.Suspects[v.Sector]
	if !ok {
		return
	}
	why := threats(v)
	if len(why) == 0 {
		delete(h.nb.Suspects, v.Sector)
		if h.cleared == nil {
			h.cleared = map[int]int{}
		}
		h.cleared[v.Sector] = z.Density
		// It wasn't skipped after all: "Arrived at 693. Skipped 693…"
		// read as a contradiction (QA).
		h.told = slices.DeleteFunc(h.told, func(t string) bool {
			return strings.HasPrefix(t, fmt.Sprintf("Skipped %d:", v.Sector))
		})
		h.said(fmt.Sprintf("Holo %d (1 turn): clear (density %s, %s expected).", v.Sector, num(z.Density), num(z.Expected)))
		return
	}
	z.Why, z.Holo, z.Date = strings.Join(why, ", "), true, h.today()
	h.nb.Suspects[v.Sector] = z
	h.said(fmt.Sprintf("Holo %d (1 turn): %s.", v.Sector, z.Why))
}

// threats is what a sector view shows that the helper keeps out of:
// others' fighters or mines, or a Ferrengi.
func threats(v *events.SectorView) []string {
	var why []string
	if f := v.Fighters; f != nil && f.Count > 0 && f.Owner != "yours" {
		why = append(why, plural(f.Count, "fighter"))
	}
	if m := v.Mines; m != nil && m.Count > 0 && m.Owner != "yours" {
		why = append(why, plural(m.Count, "mine"))
	}
	for _, t := range v.Traders {
		if t.Kind == "ferrengi" {
			why = append(why, "a Ferrengi ship")
			break
		}
	}
	return why
}

// upClose settles a suspected sector, or one the ship was hurt in, by
// its display, the ship in it: nothing there to keep out of clears it.
// Otherwise a holo's word was kept all day, and a hurt for good, so a
// sector the player had cleared of fighters still blocked every course
// through it (QA). The display of the very arrival that hurt the ship
// is passed over: whatever did it (a trader, mines spent) may show no
// longer; the player's next look, or next visit, settles it.
func (h *helper) upClose(v *events.SectorView) {
	if v.Sector == h.fresh {
		h.fresh = 0
		return
	}
	if len(threats(v)) > 0 {
		return
	}
	delete(h.nb.Suspects, v.Sector)
	if z, ok := h.nb.Hazards[v.Sector]; ok && z.Why != avoided {
		delete(h.nb.Hazards, v.Sector)
	}
}

// said keeps something the scans told, for the errand's progress and
// its note.
func (h *helper) said(s string) {
	if h.errand != nil && !slices.Contains(h.told, s) {
		h.told = append(h.told, s)
	}
}

// skipped says why the helper keeps out of a suspected sector.
func (h *helper) skipped(s int) string {
	z := h.nb.Suspects[s]
	if z.Why != "" {
		return fmt.Sprintf("Skipped %d: %s.", s, z.Why)
	}
	return fmt.Sprintf("Skipped %d: density %s, %s expected.", s,
		num(z.Density), num(z.Expected))
}

// look comes before an errand's warp: a density scan from where the
// ship is when none was made since it got here. ok is false when the
// warp may go as it is.
func (h *helper) look(next step) (step, bool) {
	if next.action != "move" || h.scanner() == "" && h.gearKnown() || h.scannedAt == h.w.Here {
		return step{}, false
	}
	to, _ := next.args["sector"].(int)
	h.wanted = to
	return step{"scan", map[string]any{"kind": "density"}}, true
}

// scanDone takes the end of a scan the helper made: it notes what the
// scan made it skip and asks the errand again (d nil), or ends the
// errand when the scan was refused.
func (h *helper) scanDone(d *events.Done) (end, bool) {
	kind := h.scanning
	h.scanning = ""
	if !d.OK {
		if kind == "holo" {
			h.holoAt = h.w.Here // not again here
			return end{}, true
		}
		if strings.Contains(d.Error, "turns") {
			return fail("Stopped: out of turns." + h.errand.summary()), true
		}
		if !h.gearKnown() && d.Reason == events.ReasonRefused {
			// It was finding out: there is no scanner. Explore goes on
			// only if told to go blind; other errands keep to known
			// space and go on as before.
			h.noScanner = true
			if e, ok := inner(h.errand).(*explore); ok && !e.blind {
				return fail(noScannerNote + h.errand.summary()), true
			}
			return end{}, true
		}
		// The gear says there is a scanner, or the scan failed for
		// another reason (a timeout, a stray prompt): that says nothing
		// of the gear, so this errand stops and the next scans again.
		return fail("Stopped: scan refused (" + cmp.Or(d.Error, d.Reason) + ")." + h.errand.summary()), true
	}
	if kind == "holo" {
		h.holoAt = h.w.Here
		return end{}, true
	}
	h.scannedAt, h.hasScanner = h.w.Here, true
	if h.wanted != 0 && h.unsafe(h.wanted) && h.suspected(h.wanted) {
		h.said(h.skipped(h.wanted))
	}
	return end{}, true
}

// holoFirst is a holo scan to make instead of ending the errand: the
// sector it wanted to warp into is suspected by density alone, the
// errand found no other way, and the ship has a holo scanner and the
// turn to spare.
func (h *helper) holoFirst(e end) (step, bool) {
	s := h.wanted
	if e.kind != NoteFailed || s == 0 || h.scanner() != "holo" || h.holoAt == h.w.Here ||
		!h.suspected(s) {
		return step{}, false
	}
	holo := step{"scan", map[string]any{"kind": "holo"}}
	if h.short(h.cost(holo)) {
		return step{}, false
	}
	return holo, true
}

// suspectRows are the Hazards report's rows for sectors scans made the
// helper keep out of: suspected, not seen to hurt.
func (h *helper) suspectRows() []string {
	var out []string
	for _, s := range sortedSectors(h.nb.Suspects) {
		z := h.nb.Suspects[s]
		why := fmt.Sprintf("suspected: density %s, %s expected", num(z.Density), num(z.Expected))
		switch {
		case z.Holo:
			why = "holo scan: " + z.Why
		case z.Why != "":
			why = "suspected: " + z.Why
		}
		out = append(out, fmt.Sprintf("%d\t%s\t%s", s, why, z.Date))
	}
	return out
}

func sortedSectors[V any](m map[int]V) []int {
	var out []int
	for s := range m {
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

// scannerItem offers a density scanner at the StarDock, while the
// ship's gear is known and has no long range scanner. The class 0
// ports sell only holds, fighters and shields.
func (h *helper) scannerItem() (Item, bool) {
	w := h.w
	g := h.self.Status.Gear
	if g == nil || g.Scanner != "" || h.hasScanner || w.Here == 0 || w.Here != w.StarDock() || h.wrecked {
		return Item{}, false
	}
	return Item{ID: "buyscanner", Label: "Buy scanner", Detail: "density, 2,000 cr",
		More: "A density scanner from the Hardware Emporium, 2,000 credits: errands scan ahead with it before each warp, at no turns."}, true
}

// buyScanner buys a density scanner at the StarDock.
type buyScanner struct {
	running
	asked bool
}

func (*buyScanner) label() string    { return "Buying scanner" }
func (*buyScanner) progress() string { return "" }

func (e *buyScanner) next(h *helper, d *events.Done) (step, end) {
	switch {
	case d == nil && !e.asked:
		e.asked = true
		return step{"buy", map[string]any{"items": map[string]any{"density_scanner": 1}}}, end{}
	case d == nil:
		return step{}, end{}
	case !d.OK:
		return step{}, fail(failed(d))
	}
	h.noScanner = false
	return step{}, done("Bought a density scanner.")
}

// gearShop says whether sector s has a class 0 port (Sol, Alpha
// Centauri, Rylos): its port trades nothing, so the world's port list
// leaves it out and only the sector display (or a scan) knows it.
func gearShop(h *helper, s int) bool {
	v := h.sectorView(s)
	return v != nil && v.Port != nil && v.Port.Class == 0 && !v.PortDestroyed
}

// nearestGearShop is the nearest place that sells holds, fighters and
// shields: a class 0 port, or the StarDock's Shipyards. Here counts.
// ok false if none is known or none can be reached.
func (h *helper) nearestGearShop() (sector int, ok bool) {
	dock := h.w.StarDock()
	is := func(s int) bool { return gearShop(h, s) || (s == dock && dock != 0) }
	if is(h.w.Here) {
		return h.w.Here, true
	}
	p := h.w.Path(is)
	if len(p) == 0 {
		return 0, false
	}
	return p[len(p)-1], true
}
