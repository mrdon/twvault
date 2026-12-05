package tw103d

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// The citadel's planetary TransWarp (P, level 4) and its "Remain here
// overnight" (R), measured on the emulator in December 2026 (registered
// 1.03d): the planet jumps to a sector holding the player's fighters for
// 400 fuel ore a hop, carrying every ship in its citadel; a trader who
// remains sleeps in the citadel, out of every sector display, and wakes
// at the planet prompt.

func newPlanetWarp(st *state, line []byte) (events.Actor, error) {
	var args struct {
		Sector int `json:"sector"`
	}
	if err := json.Unmarshal(line, &args); err != nil {
		return nil, fmt.Errorf("bad arguments: %v", err)
	}
	if args.Sector <= 0 {
		return nil, errors.New("planet_warp needs a sector")
	}
	return &planetWarp{st: st, to: args.Sector}, nil
}

// planetWarp moves the planet landed on with its TransWarp drive; it
// ends at the planet prompt.
type planetWarp struct {
	st     *state
	to     int
	asked  bool // P typed
	typed  bool // the sector typed
	warped *events.Notice
	why    string
}

func (w *planetWarp) Start() []string {
	return []string{events.PromptPlanet, events.PromptCitadel}
}

func (w *planetWarp) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		if w.st.prompt.Kind == events.PromptCitadel {
			w.asked = true
			return keys("p")
		}
		return keys("c")
	}
	if n := noticeOf(evs, "planet_warped"); n != nil {
		w.warped = n
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptCitadel:
		if !w.asked {
			w.asked = true
			return keys("p")
		}
		if w.warped == nil && w.why == "" {
			w.why = refusal(t.Text)
		}
		return keys("l")
	case events.PromptNumber:
		if strings.HasPrefix(line, "What sector do you want to warp this planet to?") && !w.typed {
			w.typed = true
			return keys(fmt.Sprintf("%d\r", w.to))
		}
	case events.PromptYesNo:
		switch {
		case strings.HasSuffix(line, "shall we engage?"):
			return keys("y")
		case strings.HasPrefix(line, "Do you wish to construct"):
			// C on a planet with no citadel offers to build one.
			w.why = "no citadel on this planet"
			return keys("n")
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptPlanet:
		switch {
		case w.warped != nil:
			s := ok()
			s.Done.Sector = w.warped.Sector
			return s
		case w.why != "":
			return fail(events.ReasonRefused, w.why)
		}
		return fail(events.ReasonRefused, said(t)) // "Be patient, ..."
	}
	return unexpected(t)
}

// "Sector 117 is 10 hops away from here."
var warpDistanceRe = regexp.MustCompile(`^Sector \d+ is \d+ hops away from here\.`)

// refusal is why the drive did not jump: the game's lines between the
// sector typed and the citadel prompt, the distance and the treasury
// left out ("You do not have enough Fuel Ore on this planet to make the
// jump.").
func refusal(text string) string {
	var out []string
	ls := strings.Split(text, "\n")
	for _, l := range ls[min(1, len(ls)):] {
		l = strings.TrimSpace(l)
		if l == "" || warpDistanceRe.MatchString(l) || strings.HasPrefix(l, "Citadel ") ||
			strings.HasPrefix(l, "Planetary TransWarp Drive shutting down") {
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, " ")
}

func newRemain(st *state, line []byte) (events.Actor, error) {
	var args struct {
		Trade bool `json:"trade"`
	}
	if err := json.Unmarshal(line, &args); err != nil {
		return nil, fmt.Errorf("bad arguments: %v", err)
	}
	return &remain{st: st, trade: args.Trade}, nil
}

// remain ends the day asleep in the citadel of the planet landed on;
// the game exits.
type remain struct {
	st       *state
	trade    bool
	asked    bool // R typed
	answered bool // the trade question answered
	stayed   bool // yes to remaining
	why      string
}

func (r *remain) Start() []string {
	return []string{events.PromptPlanet, events.PromptCitadel}
}

func (r *remain) Step(t *events.Turn, _ []events.Semantic) events.Step {
	if t == nil {
		if r.st.prompt.Kind == events.PromptCitadel {
			r.asked = true
			return keys("r")
		}
		return keys("c")
	}
	if r.answered || r.stayed && t.Prompt.Kind == events.PromptUnknown {
		// The game shows the trader retiring to the quarters and exits:
		// this turn is its last. An Imperial StarShip is never asked
		// about trading ships: the game exits straight after yes.
		s := ok()
		s.Done.Sector = events.Ptr(r.st.sector)
		return s
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptCitadel:
		if !r.asked {
			r.asked = true
			return keys("r")
		}
		// R said no to staying: the next key leaves the citadel.
		if r.why == "" {
			r.why = said(t)
		}
		return keys("l")
	case events.PromptYesNo:
		switch {
		case strings.HasPrefix(line, "Do you wish to end your turn now and remain here?"):
			r.stayed = true
			return keys("y")
		case strings.HasPrefix(line, "Do you want to allow teammates to trade ships"):
			r.answered = true
			if r.trade {
				return keys("y")
			}
			return keys("n")
		case strings.HasPrefix(line, "Do you wish to construct"):
			r.why = "no citadel on this planet"
			return keys("n")
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptPlanet:
		if r.why != "" {
			return fail(events.ReasonRefused, r.why)
		}
		return fail(events.ReasonRefused, said(t)) // "Be patient, ..."
	}
	return unexpected(t)
}
