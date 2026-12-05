package tw103d

import (
	"fmt"

	"github.com/mrdon/twvault/internal/events"
)

// The player's records, asked of the computer or the command prompt:
// the sector and ship displays, deployed fighters, port reports, warps,
// explored and avoided sectors. Each ends at the command prompt, ok
// once the event it was for came.

// display types one key at the command prompt (D, I, G) and waits for
// the event it shows.
type display struct {
	st   *state
	key  string
	want func(events.Semantic) bool
	seen bool
}

func (d *display) Start() []string { return []string{events.PromptCommand} }

func (d *display) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		return keys(d.key)
	}
	for _, e := range evs {
		if d.want(e) {
			d.seen = true
		}
	}
	switch t.Prompt.Kind {
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		if !d.seen {
			return fail(events.ReasonUnexpected, "nothing shown: "+said(t))
		}
		s := ok()
		s.Done.Sector = events.Ptr(d.st.sector)
		return s
	}
	return unexpected(t)
}

func isSector(e events.Semantic) bool {
	s, ok := e.(*events.Sector)
	return ok && s.Cluster != "" // a display, not the computer's warps
}

func isStatus(e events.Semantic) bool {
	s, ok := e.(*events.Status)
	return ok && s.Source == "text" && s.Gear != nil // the whole info display
}

func isDeployed(e events.Semantic) bool { _, ok := e.(*events.DeployedList); return ok }

func isGame(e events.Semantic) bool { _, ok := e.(*events.Game); return ok }

// computerCmd is one computer command: its key, and what to answer at
// the number or menu prompt it asks.
type computerCmd struct {
	key, number, menu string
	chose             bool // menu answered
}

// computer runs computer commands (from the command prompt, C first)
// and leaves it, ok if an event it wants came.
type computer struct {
	st   *state
	cmds []computerCmd
	cur  *computerCmd
	want func(events.Semantic) bool
	seen bool
	why  string // the game's answer to the last command
}

func (c *computer) Start() []string { return []string{events.PromptCommand, events.PromptComputer} }

func (c *computer) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if c.st.prompt.Kind == events.PromptComputer {
			return c.next()
		}
		return keys("c")
	}
	for _, e := range evs {
		if c.want(e) {
			c.seen = true
		}
	}
	switch t.Prompt.Kind {
	case events.PromptComputer:
		if c.cur != nil {
			c.why = said(t)
		}
		return c.next()
	case events.PromptNumber:
		if c.cur != nil && c.cur.number != "" {
			k := c.cur.number
			c.cur.number = "" // once
			return keys(k)
		}
	case events.PromptMenu:
		switch {
		case c.cur != nil && c.cur.menu != "":
			k := c.cur.menu
			c.cur.menu, c.cur.chose = "", true
			return keys(k)
		case c.cur != nil && c.cur.chose:
			// "(E/U) E": the choice echoed, waiting for Enter.
			c.cur.chose = false
			return keys("\r")
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		if !c.seen {
			return fail(events.ReasonRefused, c.why)
		}
		return ok()
	}
	return unexpected(t)
}

// next types the next command, or leaves the computer. Before leaving,
// the game's answer to the last one is kept for a refusal ("You have
// never visited sector 999.").
func (c *computer) next() events.Step {
	if len(c.cmds) == 0 {
		return keys("q")
	}
	c.cur, c.cmds = &c.cmds[0], c.cmds[1:]
	return keys(c.cur.key)
}

func newComputer(st *state, want func(events.Semantic) bool, cmds ...computerCmd) *computer {
	return &computer{st: st, cmds: cmds, want: want}
}

// portReport is the computer's report on a port (R).
func portReport(st *state, sector int) events.Actor {
	return newComputer(st, func(e events.Semantic) bool {
		p, ok := e.(*events.Port)
		return ok && p.Sector != nil && *p.Sector == sector
	}, computerCmd{key: "r", number: fmt.Sprint(sector, "\r")})
}

// warps is the computer's inter-sector warps of a visited sector (I).
func warps(st *state, sector int) events.Actor {
	return newComputer(st, func(e events.Semantic) bool {
		s, ok := e.(*events.Sector)
		return ok && s.Sector == sector && s.Cluster == ""
	}, computerCmd{key: "i", number: fmt.Sprint(sector, "\r")})
}

// explored lists the explored sectors (K, E).
func explored(st *state) events.Actor {
	return newComputer(st, func(e events.Semantic) bool { _, ok := e.(*events.Explored); return ok },
		computerCmd{key: "k", menu: "e"})
}

// avoid adds a sector to the avoided ones (V), or clears them (V, 0),
// then lists them (X); with neither, only lists them.
func avoid(st *state, sector *int, clear bool) (events.Actor, error) {
	isAvoids := func(e events.Semantic) bool { _, ok := e.(*events.Avoids); return ok }
	list := computerCmd{key: "x"}
	switch {
	case clear && sector != nil:
		return nil, fmt.Errorf("avoid takes sector or clear, not both")
	case clear:
		return newComputer(st, isAvoids, computerCmd{key: "v", number: "0\r"}, list), nil
	case sector != nil && *sector > 0:
		return newComputer(st, isAvoids, computerCmd{key: "v", number: fmt.Sprint(*sector, "\r")}, list), nil
	case sector != nil:
		return nil, fmt.Errorf("avoid: sector must be above 0 (clear: true clears them)")
	}
	return newComputer(st, isAvoids, list), nil
}
