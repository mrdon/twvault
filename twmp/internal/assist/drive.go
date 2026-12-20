package assist

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// Driving an errand: launching it, sending each of its actions to the
// game in turn, with the helper's own checks layered on every step
// (the scan before a warp, the turn reserve, stopping when hurt), and
// ending it with its note.

// launch starts errand e: its first action goes to the game.
func (h *helper) launch(e errand) {
	h.errand, h.steps, h.harm, h.destroyed = e, 0, "", ""
	h.scannedAt, h.holoAt, h.wanted, h.scanning, h.told = 0, 0, 0, "", nil
	h.course = course{} // each errand asks the game afresh
	h.step(nil)
}

// noBest falls back to the "auto" haggle when the game refused a pair
// trade's "exact" (a build without it), and trades again. It says
// whether it did.
func (h *helper) noBest(why string) bool {
	if !strings.Contains(why, "haggle") {
		return false
	}
	if s, ok := h.errand.(*scriptErrand); ok && s.pend != nil && s.sub == nil {
		// The script's own trade: again, haggling auto.
		if mode, _ := s.pend.s.args["haggle"].(string); !refusable(mode) {
			return false
		}
		h.bestRefused = true
		h.step(nil)
		return true
	}
	switch e := inner(h.errand).(type) {
	case *pairTrade:
		if !refusable(e.haggle) {
			return false
		}
		e.haggle = "auto"
	case *tradeHere:
		if !refusable(e.haggle) {
			return false
		}
		e.haggle = "auto"
	case *autoHaggle:
		if !refusable(e.mode) {
			return false
		}
	default:
		return false
	}
	h.bestRefused = true
	h.step(nil)
	return true
}

// ready says whether items can run: no errand is running, and the game
// waits at its command prompt, where every errand's first action
// starts, or at a port's question the player is answering, where only
// Auto-haggle (and reports and settings) run.
func (h *helper) ready() bool {
	return h.start && h.errand == nil && h.prompt == events.PromptCommand || h.atQuestion() || h.awayReady()
}

// step advances the errand with the done of its last action (nil to
// start it), and sends its next action or ends it.
func (h *helper) step(d *events.Done) {
	if d != nil && d.Action == "scan" && h.scanning != "" {
		if e, _ := h.scanDone(d); e.note != "" {
			h.finish(e)
			return
		}
		d = nil // the errand goes on as it was, with what the scan showed
	}
	if d != nil && d.Action == "move" {
		h.scannedAt, h.holoAt, h.wanted = 0, 0, 0 // somewhere new
	}
	next, end := h.errand.next(h, d)
	if end.note == "" && next.action != "" {
		if s, ok := h.look(next); ok {
			next, h.scanning = s, "density"
		}
		end = h.reserved(next)
	}
	if s, ok := h.holoFirst(end); ok {
		next, end.note, end.kind, h.scanning = s, "", "", "holo"
	}
	h.spentStop()
	if h.harm != "" && (end.note != "" && end.kind != NoteFailed || end.note == "" && atCommand(next.action)) {
		end = fail(h.harm + h.errand.summary())
	}
	if h.destroyed != "" {
		end = fail(h.destroyed + h.errand.summary())
	}
	if end.note != "" || next.action == "" { // a report ends with no note
		h.finish(end)
		return
	}
	h.nextID++
	id := fmt.Sprintf("a%d", h.nextID)
	cmd := map[string]any{}
	for k, v := range next.args {
		cmd[k] = v
	}
	// fail, not escape: the helper never types its way out of a prompt
	// the player is at. Its errands only ever start at the command
	// prompt, where each of their steps ends; a script started elsewhere
	// (runs_from) leaves only by asking, with to_command().
	cmd["type"], cmd["id"], cmd["action"], cmd["elsewhere"] = events.TypeDo, id, next.action, events.ElsewhereFail
	to, _ := next.args["sector"].(int)
	h.sent = sent{action: next.action, hops: h.hops(next), turns: h.w.Turns(), to: to}
	h.errand.sent(id)
	h.lastID = id
	h.steps++
	h.sendJSON(cmd)
	h.publish()
}

func (h *helper) setNote(e end) {
	if e.note == "" {
		e.kind = ""
	}
	h.note = e
}

func (h *helper) finish(note end) {
	if h.errand == nil {
		return
	}
	plain := note.note
	if len(h.told) > 0 && note.note != "" {
		note.note += " " + strings.Join(h.told, " ")
	}
	// A move that ends at a busted port warns; a script's output stays
	// its own.
	note.note = h.arrivalNote(note.note, note.kind == NoteDone && isMove(h.errand))
	note.routine = note.kind == NoteDone && note.note == plain && isMove(h.errand)
	if s, ok := h.errand.(*scriptErrand); ok && s.goes && note.kind == NoteFailed && !s.moved {
		h.again = nil // refused before a warp: Again would only refuse again (QA)
	}
	if c, ok := h.errand.(interface{ close() }); ok {
		c.close() // a script's goroutine ends with its errand
	}
	if s, ok := h.errand.(*scriptErrand); ok {
		h.keepRun(s, note)
		if d := h.draft; d != nil && s.sc.Hash == d.sc.Hash && !h.drafting {
			// A draft's run: back to its chat, with how it ended, so the
			// player can ask for a fix there.
			h.report = h.draftReport(d)
		}
	}
	h.errand, h.scanning, h.told = nil, "", nil
	h.setNote(note)
	h.publish()
}

func (h *helper) sendJSON(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	h.send(b)
}
