package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

var (
	// "Commerce report for Nostromo: 12/02/38 11:52:12 AM"
	commerceRe = regexp.MustCompile(`^Commerce report for ([^:]+):`)
	// "Fuel Ore   Selling   2630    100%       0"
	productRe = regexp.MustCompile(`^\s*(Fuel Ore|Organics|Equipment)\s+(Buying|Selling)\s+([\d,]+)\s+(\d+)%\s*([\d,]+)?\s*$`)
)

// products maps a report's product names to the schema's.
var products = map[string]string{"Fuel Ore": "fuel_ore", "Organics": "organics",
	"Equipment": "equipment"}

// ParsePort returns the port report in text, or nil. Sector and class
// are not in the report; the caller fills them in from the sector the
// player is in.
func ParsePort(text string) *events.Port {
	var p *events.Port
	for _, l := range lines(text) {
		if m := commerceRe.FindStringSubmatch(l); m != nil {
			p = &events.Port{Name: m[1], Products: []events.Product{}}
			p.Source = events.SourceText
			continue
		}
		if p == nil {
			continue
		}
		m := productRe.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		amt, _ := atoi(m[3])
		pct, _ := atoi(m[4])
		pr := events.Product{Product: products[m[1]], Status: strings.ToLower(m[2]),
			Amount: amt, Percent: pct}
		if n, ok := atoi(m[5]); ok {
			pr.OnBoard = &n
		}
		p.Products = append(p.Products, pr)
	}
	if p == nil || len(p.Products) == 0 {
		return nil
	}
	return p
}
