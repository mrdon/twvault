package assist

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/internal/events"
)

// Run logs: what the player's last script runs did, for the script
// writer (TraderView.LastRuns), so Claude fixes what a run actually did
// instead of guessing at why it stopped. Kept in memory for the
// session, never saved: a run is only worth asking about soon after.
//
// Built from the helper's own results only: action names, reason codes,
// sectors, counts, the helper's notes and the script's own status
// lines. Never Done.Error or anything else the game printed (fog of
// war: another player could have written it).

const (
	keepRuns     = 6   // runs kept, of any script
	maxRunsAsked = 3   // runs LastRuns gives
	runHead      = 10  // steps kept from a run's start
	runTail      = 30  // and from its end
	maxRunNote   = 120 // a step's note, in bytes
	maxRunStatus = 10  // status lines kept, the latest
)

// RunLog is one run of a script.
type RunLog struct {
	Script string `json:"script"`
	// Version: "latest" (the script as it is now in the conversation)
	// or "earlier" (a version Claude has since changed).
	Version string    `json:"version,omitempty"`
	Ended   RunEnd    `json:"ended"`
	Actions int       `json:"actions"`
	Turns   *int      `json:"turns_used,omitempty"`
	Steps   []RunStep `json:"steps"`
	// Skipped is how many steps in the middle were left out.
	Skipped int      `json:"steps_skipped,omitempty"`
	Status  []string `json:"status_lines,omitempty"`

	hash string
}

// RunEnd is how a run ended: kind done, stopped or failed.
type RunEnd struct {
	Kind   string `json:"kind"`
	Reason string `json:"reason,omitempty"`
	Note   string `json:"note"`
}

// RunStep is one action or errand call the script made, and its result.
type RunStep struct {
	Call   string `json:"call"`
	OK     bool   `json:"ok"`
	Kind   string `json:"kind,omitempty"`
	Reason string `json:"reason,omitempty"`
	Note   string `json:"note,omitempty"`
	Sector int    `json:"sector,omitempty"`
	Trades string `json:"trades,omitempty"` // "sold 20 equipment, bought 20 fuel_ore"
	Error  string `json:"error,omitempty"`  // the error the call raised in the script
}

// KnownRuns is LastRuns' answer, newest first.
type KnownRuns struct {
	Runs []RunLog `json:"runs"`
	Note string   `json:"note,omitempty"`
}

// runLog is a run being recorded: the steps from the start, and a ring
// of the latest once past runHead.
type runLog struct {
	head, tail []RunStep
	skipped    int
	status     []string
	turns      int // turns left when it started, -1 unknown
}

func (l *runLog) step(s RunStep) {
	if len(s.Note) > maxRunNote {
		s.Note = s.Note[:maxRunNote] + "…"
	}
	if len(l.head) < runHead {
		l.head = append(l.head, s)
		return
	}
	if len(l.tail) == runTail {
		l.tail, l.skipped = l.tail[1:], l.skipped+1
	}
	l.tail = append(l.tail, s)
}

func (l *runLog) say(text string) {
	if len(l.status) == maxRunStatus {
		l.status = l.status[1:]
	}
	l.status = append(l.status, text)
}

// logDone records an action's done.
func (e *scriptErrand) logDone(call string, d *events.Done) {
	s := RunStep{Call: call, OK: d.OK, Reason: d.Reason}
	if d.Sector != nil {
		s.Sector = *d.Sector
	}
	if !d.OK {
		s.Note = failed(d)
	}
	var trades []string
	for _, t := range d.Trades {
		side := "bought"
		if t.Side == "sell" {
			side = "sold"
		}
		trades = append(trades, fmt.Sprintf("%s %d %s", side, t.Quantity, t.Product))
	}
	s.Trades = strings.Join(trades, ", ")
	e.log.step(s)
}

// logEnd records a library call's end.
func (e *scriptErrand) logEnd(call string, en end, here int) {
	e.log.step(RunStep{Call: call, OK: en.kind == NoteDone || en.kind == "", Kind: en.kind,
		Reason: en.reason, Note: en.note, Sector: here})
}

// logErr records a call that raised in the script.
func (e *scriptErrand) logErr(call string, err error) {
	e.log.step(RunStep{Call: call, Error: err.Error()})
}

// keepRun keeps how a player's script run ended (finish).
func (h *helper) keepRun(e *scriptErrand, en end) {
	if e.sc.Builtin {
		return // a menu item: not the player's to change
	}
	l := &e.log
	r := RunLog{Script: e.sc.Name, Ended: RunEnd{Kind: en.kind, Reason: en.reason, Note: en.note},
		Actions: e.acts, Steps: append(slices.Clip(l.head), l.tail...), Skipped: l.skipped,
		Status: l.status, hash: e.sc.Hash}
	if now := h.w.Turns(); l.turns >= 0 && now >= 0 {
		used := l.turns - now
		r.Turns = &used
	}
	if r.Steps == nil {
		r.Steps = []RunStep{}
	}
	h.runs = append(h.runs, r)
	if len(h.runs) > keepRuns {
		h.runs = h.runs[len(h.runs)-keepRuns:]
	}
}

// lastRuns are the latest runs of any of sources, the conversation's
// scripts (latest last), newest first.
func (h *helper) lastRuns(sources []string) KnownRuns {
	if len(sources) == 0 {
		return KnownRuns{Runs: []RunLog{}, Note: "No script yet in this conversation."}
	}
	hashes := make([]string, len(sources))
	for i, s := range sources {
		hashes[i] = hashOf(s)
	}
	latest := hashes[len(hashes)-1]
	out := []RunLog{}
	for i := len(h.runs) - 1; i >= 0 && len(out) < maxRunsAsked; i-- {
		r := h.runs[i]
		if !slices.Contains(hashes, r.hash) {
			continue
		}
		r.Version = "earlier"
		if r.hash == latest {
			r.Version = "latest"
		}
		out = append(out, r)
	}
	k := KnownRuns{Runs: out}
	if len(out) == 0 {
		k.Note = "This script hasn't run in this session."
	}
	return k
}

func hashOf(src string) string {
	sum := sha256.Sum256([]byte(src))
	return hex.EncodeToString(sum[:])
}

// callString is a library call as the script wrote it: pair(3, 2,
// rounds=10).
func callString(name string, a starlark.Tuple, kw []starlark.Tuple) string {
	var parts []string
	for _, v := range a {
		parts = append(parts, v.String())
	}
	for _, p := range kw {
		if len(p) == 2 {
			k, _ := starlark.AsString(p[0])
			parts = append(parts, k+"="+p[1].String())
		}
	}
	return name + "(" + strings.Join(parts, ", ") + ")"
}

// LastRuns is the latest runs of the conversation's scripts.
func (v traderView) LastRuns(ctx context.Context) (KnownRuns, error) {
	sources := v.sources
	return onHelper(ctx, v.h, func(h *helper) KnownRuns { return h.lastRuns(sources) })
}

// ranLines are a draft's runs as chat lines, oldest first: how each
// ended, so the player sees it where they asked for the script.
func (h *helper) ranLines(d *draft) []ChatLine {
	var out []ChatLine
	for _, r := range h.runs {
		if r.hash == d.sc.Hash {
			out = append(out, ChatLine{From: fromRun, Text: r.Ended.Note, Failed: r.Ended.Kind == NoteFailed})
		}
	}
	return out
}
