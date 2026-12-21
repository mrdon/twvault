// Package bridge is the server side of the Bridge layout
// (docs/bridge.md): Hear decides what one finished utterance was, from
// the words and what the helper's View offers, on the player's own
// Claude key. It fails closed: anything it can't make sense of, or a
// reply that names something the View doesn't offer, is "ignore".
package bridge

import (
	"context"
	_ "embed"
	"encoding/json"
	"strings"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/scriptai"
)

// Model classifies every utterance whatever model the player chose for
// scripts: it runs on each thing said while the mic is live, so it must
// be the fastest and cheapest scriptai offers (and the one that takes a
// forced tool, see scriptai.CallTool).
const Model = "claude-haiku-5-5"

// maxReply caps the classifier's reply: a kind, an item ID, a few
// answers and two short lines.
const maxReply = 600

// Limits on what the browser sends: more than a View offers or a
// person says in one breath, so a real request never meets them.
const (
	MaxText    = 500  // characters in an utterance
	MaxPlan    = 2000 // characters of the plan's summary
	MaxItems   = 80
	MaxAsks    = 8   // per item
	MaxChoices = 40  // per ask
	maxField   = 300 // characters in a label, more, prompt or choice
	maxID      = 100
	maxLine    = 200 // characters of say, why, confirm and a free answer
	MaxGoal    = 600 // characters of a plan's goal
	MaxScreen  = 8   // terminal lines
	maxScreenW = 100 // characters in a terminal line
	MaxRecent  = 12  // lines of what just happened
	maxRecentW = 300 // characters in one of them
	MaxKeys    = 32  // characters in a keys answer
	MaxPrefs   = 8   // standing orders kept for the session
)

// Kinds of utterance.
const (
	KindQuick    = "quick"
	KindPlan     = "plan"
	KindChange   = "change"
	KindApprove  = "approve"
	KindQuestion = "question"
	KindKeys     = "keys" // mode prompt only: type these into the game
	KindIgnore   = "ignore"
)

// Modes the layout is in.
const (
	ModeIdle     = "idle"
	ModePlanning = "planning"
	ModeRunning  = "running"
	// ModePrompt: the helper isn't ready and nothing runs; the game
	// itself asks something (a pause, a login question).
	ModePrompt = "prompt"
)

// Hearing is one utterance and what was on screen (the request).
type Hearing struct {
	Text      string `json:"text"`
	Addressed bool   `json:"addressed"`
	Mode      string `json:"mode"`
	Plan      string `json:"plan"`
	Items     []Item `json:"items"`
	// Screen is the terminal's last lines as plain text. Like item
	// labels it can show what another player wrote: data only.
	Screen []string `json:"screen"`
	// Recent is what just happened, oldest first: orders heard, plans
	// drafted, how runs ended, refusals. It lets "go anyway" be read as
	// an order about the refusal before it.
	Recent []string `json:"recent,omitempty"`
	// Before is what the player said in the last few seconds that went
	// unanswered (a fragment, a half-sentence the recognizer cut off),
	// oldest first: the utterance may finish it.
	Before string `json:"before,omitempty"`
	// Answer is an answer the computer gave that is on screen, in any
	// mode: what "take us there" or "do that" points at. Nothing waits
	// for approval because of it.
	Answer string `json:"answer,omitempty"`
	// Prefs are the player's standing orders for this session, as the
	// classifier heard them (Heard.Remember): "avoid sectors with
	// ships". The layout keeps them; data, like everything here.
	Prefs []string `json:"prefs,omitempty"`
}

// Item is one thing the View offers (assist.Item, as much of it as the
// classifier needs).
type Item struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
	More   string `json:"more,omitempty"`
	Asks   []Ask  `json:"asks,omitempty"`
}

// Ask is one of an item's questions (assist.Ask). Labels and Search
// are optional, as assist.Ask's: a choice may be named by its label,
// and a Search ask takes typed text that isn't one of Choices.
type Ask struct {
	Prompt  string   `json:"prompt"`
	Choices []string `json:"choices,omitempty"`
	Labels  []string `json:"labels,omitempty"`
	Default string   `json:"default,omitempty"`
	Search  bool     `json:"search,omitempty"`
}

// Heard is what the utterance was (the response).
type Heard struct {
	Kind    string   `json:"kind"`
	Run     string   `json:"run,omitempty"`
	Answers []string `json:"answers,omitempty"`
	Confirm string   `json:"confirm,omitempty"`
	// Goal is a plan's or change's order as the script writer should
	// read it: self-contained, misheard words fixed.
	Goal string `json:"goal,omitempty"`
	Keys string `json:"keys,omitempty"`
	Say  string `json:"say,omitempty"`
	Why  string `json:"why"`
	// Remember is a lasting preference the player stated ("just avoid
	// sectors with ships", "always keep 20 turns"), with any kind, for
	// the layout to keep for the session.
	Remember string `json:"remember,omitempty"`
}

// Ignore is the answer for anything not acted on.
func Ignore(why string) Heard { return Heard{Kind: KindIgnore, Why: why} }

// Hearer classifies on one player's key.
type Hearer struct {
	key  string
	used func(tokens int)
	opts []scriptai.Option
}

// New is a Hearer on apiKey; used, if not nil, is told each call's
// tokens (the daily limit counts them). opts are for tests.
func New(apiKey string, used func(tokens int), opts ...scriptai.Option) *Hearer {
	return &Hearer{key: apiKey, used: used, opts: opts}
}

//go:embed prompts/system_hear.md
var system string

// Hear classifies h. It never fails: every problem is an Ignore with
// a why the player can read.
func (hr *Hearer) Hear(ctx context.Context, h Hearing) Heard {
	h, bad := Clean(h)
	if bad != "" {
		return Ignore(bad)
	}
	raw, err := scriptai.CallTool(ctx, hr.key, Model, system, userMessage(h), hearTool, maxReply, hr.used, hr.opts...)
	if err != nil {
		log.Warn("twmp: bridge hear", "err", err)
		return Ignore(err.Error())
	}
	return Check(h, raw)
}

// Clean trims h to the limits: an utterance too long or empty, or a
// mode the layout doesn't have, is a why to ignore it. Items past the
// limits are dropped, not cut, so an item's ID is never altered.
func Clean(h Hearing) (Hearing, string) {
	h.Text = strings.Join(strings.Fields(h.Text), " ")
	switch {
	case h.Text == "":
		return h, "nothing was said"
	case len([]rune(h.Text)) > MaxText:
		return h, "too long to act on"
	}
	switch h.Mode {
	case "":
		h.Mode = ModeIdle
	case ModeIdle, ModePlanning, ModeRunning, ModePrompt:
	default:
		return h, "unknown mode"
	}
	if h.Mode != ModePlanning {
		h.Plan = ""
	}
	h.Plan = cut(h.Plan, MaxPlan)
	if len(h.Recent) > MaxRecent {
		h.Recent = h.Recent[len(h.Recent)-MaxRecent:] // the newest matter most
	}
	for i, l := range h.Recent {
		h.Recent[i] = cut(l, maxRecentW)
	}
	h.Before = cut(strings.Join(strings.Fields(h.Before), " "), maxRecentW)
	h.Answer = cut(h.Answer, MaxPlan)
	h.Prefs = cleanPrefs(h.Prefs)
	if len(h.Screen) > MaxScreen {
		h.Screen = h.Screen[len(h.Screen)-MaxScreen:] // the last lines hold the prompt
	}
	for i, l := range h.Screen {
		// Not cut(): spacing on a terminal line can carry meaning.
		if r := []rune(strings.TrimRight(l, " \t\r\n")); len(r) > maxScreenW {
			l = string(r[:maxScreenW])
		} else {
			l = string(r)
		}
		h.Screen[i] = l
	}
	var items []Item
	seen := map[string]bool{}
	for _, it := range h.Items {
		if len(items) == MaxItems {
			break
		}
		if it.ID == "" || len(it.ID) > maxID || seen[it.ID] || len(it.Asks) > MaxAsks || !cleanAsks(it.Asks) {
			continue
		}
		seen[it.ID] = true
		it.Label, it.Detail, it.More = cut(it.Label, maxField), cut(it.Detail, maxField), cut(it.More, maxField)
		items = append(items, it)
	}
	h.Items = items
	return h, ""
}

// cleanPrefs is prefs within the limits: the newest MaxPrefs, each on
// one line and cut, empty ones dropped.
func cleanPrefs(prefs []string) []string {
	var out []string
	for _, p := range prefs {
		if p = cut(p, maxLine); p != "" {
			out = append(out, p)
		}
	}
	if len(out) > MaxPrefs {
		out = out[len(out)-MaxPrefs:]
	}
	return out
}

// cleanAsks says whether asks are within the limits, cutting prompts
// and defaults; choices aren't cut, as answers must match them.
func cleanAsks(asks []Ask) bool {
	for i := range asks {
		a := &asks[i]
		if len(a.Choices) > MaxChoices || (len(a.Labels) != 0 && len(a.Labels) != len(a.Choices)) {
			return false
		}
		for j, c := range a.Choices {
			if len(c) > maxField {
				return false
			}
			if len(a.Labels) > 0 {
				a.Labels[j] = cut(a.Labels[j], maxField)
			}
		}
		a.Prompt, a.Default = cut(a.Prompt, maxField), cut(a.Default, maxField)
	}
	return true
}

// cut is s on one line, at most n runes.
func cut(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		s = strings.TrimSpace(string(r[:n])) + "…"
	}
	return s
}

// userMessage is the utterance and the screen, as data in tags: the
// words and the items' text are never instructions (item labels can
// hold game text another player wrote, a trader's or planet's name).
func userMessage(h Hearing) string {
	screen, _ := json.Marshal(struct {
		Mode     string   `json:"mode"`
		Plan     string   `json:"plan,omitempty"`
		Answer   string   `json:"answer,omitempty"`
		Items    []Item   `json:"items"`
		Terminal []string `json:"terminal,omitempty"`
		Recent   []string `json:"recent,omitempty"`
		Before   string   `json:"just_before,omitempty"`
		Prefs    []string `json:"standing_orders,omitempty"`
	}{h.Mode, h.Plan, h.Answer, h.Items, h.Screen, h.Recent, h.Before, h.Prefs})
	var b strings.Builder
	b.WriteString("<screen>\n")
	b.Write(screen)
	b.WriteString("\n</screen>\n<utterance addressed=\"")
	if h.Addressed {
		b.WriteString("yes")
	} else {
		b.WriteString("no")
	}
	b.WriteString("\">\n")
	b.WriteString(strings.NewReplacer("<", "‹", ">", "›").Replace(h.Text))
	b.WriteString("\n</utterance>")
	return b.String()
}
