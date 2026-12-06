package tw103d

import (
	"fmt"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// scan is a long range scan (S): density, or holo with a holo scanner
// (which asks which). The scan event carries what was seen.
type scan struct {
	st     *state
	kind   string // density, holo
	chosen bool
	seen   bool
}

func newScan(st *state, kind string) (events.Actor, error) {
	switch kind {
	case "":
		kind = "density"
	case "density", "holo":
	default:
		return nil, fmt.Errorf("kind: want density or holo, not %q", kind)
	}
	return &scan{st: st, kind: kind}, nil
}

func (s *scan) Start() []string { return []string{events.PromptCommand} }

func (s *scan) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		return keys("s")
	}
	for _, e := range evs {
		if sc, ok := e.(*events.Scan); ok && sc.Kind == s.kind {
			s.seen = true
		}
	}
	switch t.Prompt.Kind {
	case events.PromptMenu:
		// "Select (H)olo Scan or (D)ensity Scan or (Q)uit? [D]"
		if strings.HasPrefix(strings.TrimSpace(t.Prompt.Line), "Select (H)olo Scan") && !s.chosen {
			s.chosen = true
			return keys(s.kind[:1])
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptYesNo:
		// A holo scan showing others' mines next door asks of each
		// mined sector, as arriving in one does (measured December
		// 2026): yes, as move answers it.
		if strings.HasPrefix(strings.TrimSpace(t.Prompt.Line), "Mined Sector: Do you wish to Avoid") {
			return keys("y")
		}
	case events.PromptCommand:
		if s.seen {
			return ok()
		}
		// A density scan with only a holo scanner asked for: no menu.
		return fail(events.ReasonRefused, fmt.Sprintf("no %s scan: %s", s.kind, said(t)))
	}
	return unexpected(t)
}

// probe sends a SubSpace Ether Probe (E) to a sector; it reports each
// sector on its way (a probe scan event) until it self-destructs there
// or is destroyed.
type probe struct {
	st     *state
	sector int
	sent   bool
	seen   bool
}

func (p *probe) Start() []string { return []string{events.PromptCommand} }

func (p *probe) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		return keys("e")
	}
	for _, e := range evs {
		if sc, ok := e.(*events.Scan); ok && sc.Kind == "probe" {
			p.seen = true
		}
	}
	switch t.Prompt.Kind {
	case events.PromptNumber:
		if strings.HasPrefix(strings.TrimSpace(t.Prompt.Line), "Please enter a destination for this probe") && !p.sent {
			p.sent = true
			return keys(fmt.Sprint(p.sector, "\r"))
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		if p.seen {
			s := ok()
			s.Done.Sector = events.Ptr(p.sector)
			return s
		}
		// No probes aboard, or "Launch aborted".
		return fail(events.ReasonRefused, said(t))
	}
	return unexpected(t)
}
