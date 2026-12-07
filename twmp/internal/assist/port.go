package assist

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Port is the port in the ship's sector as the player knows it, for a
// front end's port panel: the latest sector display there and the
// latest port report the player was shown (docking, or the computer's
// report), read from the notebook. Fog of war holds: nothing here comes
// from anywhere but the player's own session.
//
// Example (JSON):
//
//	{"sector":948,"name":"Amber","class":5,
//	 "trades":"Buys organics · Sells fuel ore, equipment",
//	 "products":[{"product":"Fuel Ore","status":"Selling","amount":2140,"percent":100}, ...],
//	 "seen":"Seen today, 2 hours ago"}
type Port struct {
	Sector int    `json:"sector"`
	Name   string `json:"name"`
	Class  int    `json:"class"`
	// Kind is a special port's type ("StarDock", "Special"): such a
	// port shows only its name and type. Empty for a trading port.
	Kind string `json:"kind,omitempty"`
	// Trades is the port's pattern in words: "Buys fuel ore · Sells
	// organics, equipment".
	Trades string `json:"trades,omitempty"`
	// Products is the latest report's lines; absent before the player
	// docked or read a report there.
	Products []PortProduct `json:"products,omitempty"`
	// Seen is how old Products is ("Seen just now", "Seen 3 days ago"),
	// or "Not docked yet" without them. Empty for a special port.
	Seen string `json:"seen,omitempty"`
}

// PortProduct is one line of a port report.
type PortProduct struct {
	Product string `json:"product"` // "Fuel Ore"
	Status  string `json:"status"`  // "Buying" or "Selling"
	Amount  int    `json:"amount"`
	Percent int    `json:"percent"`
}

// seenPort keeps when a port report was shown (wall clock), for its
// age within a day: the world dates reports by day only.
func (h *helper) seenPort(typ string, line []byte, now time.Time) {
	if typ != events.TypePort {
		return
	}
	var p events.Port
	if json.Unmarshal(line, &p) != nil || p.Sector == nil {
		return
	}
	if h.nb.PortSeen == nil {
		h.nb.PortSeen = map[int]int64{}
	}
	h.nb.PortSeen[*p.Sector] = now.Unix()
}

// portView is the port in w's current sector, or nil when there is
// none (or it was destroyed). seen is when each port's report was
// shown, Unix seconds; now the wall clock.
func portView(w *world.World, seen map[int]int64, now time.Time) *Port {
	s := w.Here
	if s == 0 {
		return nil
	}
	disp, pi := w.Sectors[s], w.Ports[s]
	var shown *events.PortSummary
	if disp != nil {
		shown = disp.Port
		// A full display without a port: none here now. A sector event
		// with warps alone (the computer's) says nothing either way.
		if shown == nil && (disp.Cluster != "" || disp.PortDestroyed) {
			return nil
		}
	}
	if shown == nil && pi == nil {
		return nil
	}
	p := &Port{Sector: s}
	trade := ""
	if shown != nil {
		p.Name, p.Class, trade = shown.Name, shown.Class, shown.Trade
	} else {
		p.Name, p.Class, trade = pi.Name, pi.Class, pi.Trade
	}
	if kind := specialKind(p.Class, trade); kind != "" {
		p.Kind = kind
		return p
	}
	var report []events.Product
	if pi != nil {
		report = pi.Report
	}
	if trade == "" {
		trade = tradeOf(report)
	}
	p.Trades = tradeWords(trade)
	for _, r := range report {
		status := "Buying"
		if r.Status == "selling" {
			status = "Selling"
		}
		p.Products = append(p.Products, PortProduct{Product: product(r.Product), Status: status, Amount: r.Amount, Percent: r.Percent})
	}
	if len(p.Products) == 0 {
		p.Seen = "Not docked yet"
		return p
	}
	p.Seen = seenText(pi.ReportDate, seen[s], w.Date, now)
	return p
}

// specialKind names a special port's type: 1.03d's class 0 ports (Sol
// and the like) and class 9, the StarDock. A display with no trade
// pattern is a special port too.
func specialKind(class int, trade string) string {
	switch {
	case class == 9:
		return "StarDock"
	case class == 0 || trade == "":
		return "Special"
	}
	return ""
}

// tradeOf is the pattern ("BSB") a report shows, for a port whose
// display the player hasn't seen.
func tradeOf(report []events.Product) string {
	out := []byte("???")
	n := 0
	for i, prod := range world.Products {
		for _, r := range report {
			if r.Product == prod {
				out[i] = 'B'
				if r.Status == "selling" {
					out[i] = 'S'
				}
				n++
			}
		}
	}
	if n == 0 {
		return ""
	}
	return string(out)
}

// tradeWords spells a pattern: "BSS" is "Buys fuel ore · Sells
// organics, equipment".
func tradeWords(trade string) string {
	var buys, sells []string
	for i, prod := range world.Products {
		if i >= len(trade) {
			break
		}
		name := strings.ToLower(product(prod))
		switch trade[i] {
		case 'B':
			buys = append(buys, name)
		case 'S':
			sells = append(sells, name)
		}
	}
	var parts []string
	if len(buys) > 0 {
		parts = append(parts, "Buys "+strings.Join(buys, ", "))
	}
	if len(sells) > 0 {
		parts = append(parts, "Sells "+strings.Join(sells, ", "))
	}
	return strings.Join(parts, " · ")
}

// justNow is how recent a report reads as "just now".
const justNow = 2 * time.Minute

// seenText says how old a report is: by days (reportDate, against
// today, the day being played), and within today by the wall clock
// when the time it was shown is known (at, Unix seconds; 0 if not).
func seenText(reportDate string, at int64, today, now time.Time) string {
	days, dated := -1, false
	if d, err := time.Parse(time.DateOnly, reportDate); err == nil && !today.IsZero() {
		days, dated = daysBetween(d, today), true
	}
	var t time.Time
	if at > 0 {
		t = time.Unix(at, 0)
		if !dated {
			days = daysBetween(t, now)
		}
	}
	switch {
	case days < 0:
		return "Seen earlier"
	case days == 0 && at > 0:
		ago := now.Sub(t)
		switch {
		case ago < justNow:
			return "Seen just now"
		case ago < time.Hour:
			return "Seen today, " + plural(int(ago/time.Minute), "minute") + " ago"
		}
		return "Seen today, " + plural(int(ago/time.Hour), "hour") + " ago"
	case days == 0:
		return "Seen today"
	case days == 1:
		return "Seen yesterday"
	}
	return fmt.Sprintf("Seen %s ago", plural(days, "day"))
}

// daysBetween is the calendar days from a's date to b's, each as its
// own clock reads it.
func daysBetween(a, b time.Time) int {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	da := time.Date(ay, am, ad, 0, 0, 0, 0, time.UTC)
	db := time.Date(by, bm, bd, 0, 0, 0, 0, time.UTC)
	return int(db.Sub(da).Hours() / 24)
}

// port is the View's Port now.
func (h *helper) port() *Port { return portView(h.w, h.nb.PortSeen, time.Now()) }
