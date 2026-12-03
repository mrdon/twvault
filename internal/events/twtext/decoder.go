package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

func init() {
	events.RegisterDefault(func(events.Session) events.Decoder { return &Decoder{} })
}

// Decoder makes L2 events from turn text alone. It is the decoder for
// versions without their own, and version decoders embed it.
type Decoder struct {
	sector *events.Sector // the last sector displayed
	port   *events.Port   // the last port report
	trades Trades
}

// File ignores file I/O.
func (d *Decoder) File(events.FileOp) {}

// Turn parses the turn's text.
func (d *Decoder) Turn(t *events.Turn) []events.Semantic {
	var out []events.Semantic
	sectors := ParseSectors(t.Text)
	for _, s := range sectors {
		d.sector = s
		out = append(out, s)
	}
	if p := ParsePort(t.Text); p != nil {
		d.portSector(p, t)
		d.port = p
		out = append(out, p)
	}
	for _, tr := range d.trades.Turn(t.Keys, t.Text) {
		if p := d.port; p != nil && p.Name == tr.Port {
			tr.Sector = p.Sector
		}
		out = append(out, tr)
	}
	if s := ParseStatus(t.Text); s != nil {
		out = append(out, s)
	}
	for _, m := range ParseMessages(t.Text) {
		out = append(out, m)
	}
	for _, n := range ParseNotices(t.Text) {
		if n.Kind == "attacked" {
			attacker(n, sectors)
		}
		out = append(out, n)
	}
	return out
}

// attacker fills in an attack's sector, and who owns the fighters that
// attacked, from the sector display shown with it: fighters there that
// are not the player's.
func attacker(n *events.Notice, sectors []*events.Sector) {
	for _, s := range sectors {
		if f := s.Fighters; f != nil && f.Owner != "" && f.Owner != "yours" {
			n.Sector = events.Ptr(s.Sector)
			if n.Who == "" {
				n.Who = f.Owner
			}
			return
		}
	}
	if len(sectors) > 0 && n.Sector == nil {
		n.Sector = events.Ptr(sectors[0].Sector)
	}
}

// "What sector is the port in? [83] 83": the default, then the answer.
var portSectorRe = regexp.MustCompile(`^What sector is the port in\? \[(\d+)\] ?(\d*)$`)

// portSector fills in where a port report's port is: the sector asked
// for at the computer's port report prompt, still on screen above the
// report, or else the sector last displayed (where the player docked),
// if its port has the same name.
func (d *Decoder) portSector(p *events.Port, t *events.Turn) {
	for i := len(t.Screen) - 1; i >= 0 && p.Sector == nil; i-- {
		l := strings.TrimSpace(t.Screen[i])
		if strings.HasPrefix(l, "Commerce report for "+p.Name+":") {
			// the prompt, if any, is just above the report
			if i > 0 {
				if m := portSectorRe.FindStringSubmatch(strings.TrimSpace(t.Screen[i-1])); m != nil {
					n, _ := atoi(m[1])
					if m[2] != "" {
						n, _ = atoi(m[2])
					}
					p.Sector = &n
				}
			}
			break
		}
	}
	s := d.sector
	if s == nil || s.Port == nil || s.Port.Name != p.Name {
		return
	}
	if p.Sector == nil || *p.Sector == s.Sector {
		p.Sector, p.Class = events.Ptr(s.Sector), events.Ptr(s.Port.Class)
	}
}

// Sector returns the last sector displayed, or nil.
func (d *Decoder) Sector() *events.Sector { return d.sector }
