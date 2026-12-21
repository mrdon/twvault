package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// bridgeTurn is one utterance Bridge heard and what followed it, up to
// the next utterance. A turn with an empty Head holds what came before
// the first utterance in the window.
type bridgeTurn struct {
	Start time.Time
	Head  string
	Lines []string
}

func (t bridgeTurn) text() string {
	return t.Head + "\n" + strings.Join(t.Lines, "\n")
}

// timelineOpts shapes how records become lines.
type timelineOpts struct {
	full    bool // don't truncate
	source  bool // include script source
	verbose bool // include every browser event
}

func (o timelineOpts) cut(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if o.full || len([]rune(s)) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// timeline folds records into turns.
type timeline struct {
	opts      timelineOpts
	turns     []bridgeTurn
	lastPlan  string
	lastPrefs string // the standing orders last shown
	lastView  string
}

func buildTurns(recs []logRecord, o timelineOpts) []bridgeTurn {
	tl := &timeline{opts: o}
	for _, r := range recs {
		tl.add(r)
	}
	return tl.turns
}

func (tl *timeline) line(r logRecord, s string) {
	if len(tl.turns) == 0 {
		tl.turns = append(tl.turns, bridgeTurn{Start: r.Time})
	}
	t := &tl.turns[len(tl.turns)-1]
	t.Lines = append(t.Lines, "          "+s)
}

func (tl *timeline) add(r logRecord) {
	o := tl.opts
	switch {
	case r.get("err") != "" || r.Level == "ERROR" || (r.Level == "WARN" && !strings.Contains(r.Msg, "dev login")):
		tl.line(r, "ERR: "+r.Msg+" "+o.cut(r.get("err"), 200))
	case r.Msg == "twmp: bridge hear":
		tl.hear(r)
	case r.Msg == "twmp: bridge answer":
		ans := o.cut(r.get("answer"), 200)
		if r.get("defer") == "true" {
			ans = "(deferred to the planner)"
		}
		tl.line(r, fmt.Sprintf("ANSWER: %q → %s", o.cut(r.get("question"), 80), ans))
	case r.Msg == "twmp: script written":
		tl.script(r)
	case r.Msg == "twmp: helper input":
		tl.line(r, "RAN: "+o.cut(helperInput(r.get("input")), 200))
	case r.Msg == "twmp: helper view":
		tl.view(r)
	case r.Msg == "twmp: bridge client":
		tl.client(r)
	case r.Msg == "twmp listening":
		tl.line(r, "SERVER: restarted")
	}
}

func (tl *timeline) hear(r logRecord) {
	o := tl.opts
	mode := r.get("mode")
	if r.get("addressed") == "true" {
		mode += ", addressed"
	}
	verdict := []string{strings.ToUpper(r.get("kind"))}
	for _, k := range []string{"run", "answers", "keys", "confirm", "say", "remember"} {
		v := r.get(k)
		if v == "" || v == "[]" {
			continue
		}
		if k == "say" || k == "confirm" || k == "remember" {
			v = fmt.Sprintf("%q", o.cut(v, 100))
		}
		verdict = append(verdict, k+"="+v)
	}
	head := fmt.Sprintf("%s  SAID %q (%s) → %s", r.Time.Format("15:04:05"),
		o.cut(r.get("text"), 120), mode, strings.Join(verdict, " "))
	if why := r.get("why"); why != "" {
		head += " · " + o.cut(why, 140)
	}
	tl.turns = append(tl.turns, bridgeTurn{Start: r.Time, Head: head})
	p := r.get("plan")
	if a := r.get("answer"); p == "" && a != "" {
		p = "Answer on screen: " + a
	}
	if p != "" && p != tl.lastPlan {
		tl.line(r, "PLAN: "+o.cut(p, 160))
	}
	tl.lastPlan = p
	if s := r.get("prefs"); s != "" && s != "[]" && s != tl.lastPrefs {
		tl.line(r, "STANDING: "+o.cut(s, 200))
		tl.lastPrefs = s
	}
}

func (tl *timeline) script(r logRecord) {
	o := tl.opts
	tl.line(r, "SCRIPT: "+o.cut(r.get("reply"), 200))
	if w := r.get("warnings"); w != "" && w != "[]" {
		tl.line(r, "  warnings: "+o.cut(w, 200))
	}
	tl.lastPlan = r.get("reply")
	if o.source {
		for _, l := range strings.Split(r.get("source"), "\n") {
			tl.line(r, "  | "+l)
		}
	}
}

// view reports finished or noted helper states, once each.
func (tl *timeline) view(r logRecord) {
	v := parseViewLine(r.get("view"))
	if v["note"] == "" && v["kind"] == "" {
		return
	}
	s := "RESULT: " + tl.opts.cut(v["note"], 200)
	if v["kind"] != "" {
		s += " (" + v["kind"] + ")"
	}
	if v["ready"] == "true" && v["kind"] == "" {
		s += " [ready]"
	}
	if s == tl.lastView {
		return
	}
	tl.lastView = s
	tl.line(r, s)
}

// parseViewLine reads the helper view summary ("ready=true note=\"…\" kind=done").
func parseViewLine(s string) map[string]string {
	rec, _ := parseSlogLine("time=2000-01-01T00:00:00Z msg=v " + s)
	return rec.Attrs
}

// helperInput summarises the page's input to the helper: the run id and answers.
func helperInput(raw string) string {
	var in struct {
		Run     string            `json:"run"`
		Answers []json.RawMessage `json:"answers"`
	}
	if json.Unmarshal([]byte(raw), &in) != nil || in.Run == "" {
		return raw
	}
	if len(in.Answers) == 0 {
		return in.Run
	}
	parts := make([]string, len(in.Answers))
	for i, a := range in.Answers {
		parts[i] = string(a)
	}
	return in.Run + " " + strings.Join(parts, ", ")
}

// quietClient are browser events the server lines already cover.
var quietClient = map[string]bool{
	"utterance": true, "hear request": true, "hear verdict": true, "ignored": true,
	"answer": true, "mode": true, "debug": true, "run": true,
}

func (tl *timeline) client(r logRecord) {
	kind := r.get("kind")
	if quietClient[kind] && !tl.opts.verbose {
		return
	}
	tl.line(r, strings.TrimSpace("CLIENT: "+kind+" "+tl.opts.cut(r.get("data"), 160)))
}
