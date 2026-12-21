package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const bridgeFixture = `time=2026-12-21T01:08:00.000-07:00 level=INFO msg="twmp listening" addr=127.0.0.1:8090
time=2026-12-21T01:08:49.100-07:00 level=DEBUG msg="twmp: bridge hear" user=u1 text="go to the shipyard and buy cargo holds" addressed=false mode=planning items=15 plan="" screen=[] kind=plan run="" answers=[] keys="" confirm="" say="Plotting a run to StarDock." why="Order to go to the \"StarDock\"; a plan." ms=900 tokens=3000
time=2026-12-21T01:08:49.200-07:00 level=DEBUG msg="twmp: bridge client" user=u1 at=5 kind=mode data="{\"from\":\"idle\",\"to\":\"planning\"}"
time=2026-12-21T01:08:50.000-07:00 level=DEBUG msg="twmp: helper input" input="{\"run\":\"ask\",\"answers\":[\"Go to the StarDock and buy holds.\"]}"
time=2026-12-21T01:08:55.000-07:00 level=DEBUG msg="twmp: script written" ask="Go to the StarDock and buy holds." reply="Flies to the StarDock and buys holds." warnings=[] source="def main(answers):\n    goto(394)"
time=2026-12-21T01:08:56.000-07:00 level=DEBUG msg="twmp: helper view" view="ready=true running=false note=\"Draft ready.\" kind=done"
time=2026-12-21T01:08:56.100-07:00 level=DEBUG msg="twmp: helper view" view="ready=true running=false note=\"Draft ready.\" kind=done"
not a log line at all
time=2026-12-21T01:09:44.000-07:00 level=DEBUG msg="twmp: bridge hear" user=u2 text="are you buying holds" addressed=true mode=idle items=15 plan="" screen=[] kind=question run="" answers=[] keys="" confirm="" say="" why="A question." ms=800 tokens=2000
time=2026-12-21T01:09:45.000-07:00 level=DEBUG msg="twmp: bridge answer" user=u2 question="are you buying holds" log=21 defer=false answer="No, the port refused." ms=1083 tokens=2717
time=2026-12-21T01:09:46.000-07:00 level=WARN msg="twmp: bridge hear" err="couldn't reach Claude"
`

func TestParseSlogLine(t *testing.T) {
	rec, ok := parseSlogLine(`time=2026-12-21T01:09:44.000-07:00 level=DEBUG msg="twmp: x" a=1 b="two \"q\"\nline" c=[] d=""`)
	if !ok {
		t.Fatal("not parsed")
	}
	if rec.Msg != "twmp: x" || rec.Level != "DEBUG" || rec.Time.Minute() != 9 {
		t.Fatalf("header: %+v", rec)
	}
	want := map[string]string{"a": "1", "b": "two \"q\"\nline", "c": "[]", "d": ""}
	for k, v := range want {
		if rec.Attrs[k] != v {
			t.Errorf("%s = %q, want %q", k, rec.Attrs[k], v)
		}
	}
	if strings.Join(rec.Keys, ",") != "a,b,c,d" {
		t.Errorf("keys %v", rec.Keys)
	}
	for _, bad := range []string{"panic: oops", `time=x msg="y"`, `msg="unterminated`, ""} {
		if _, ok := parseSlogLine(bad); ok {
			t.Errorf("parsed %q", bad)
		}
	}
}

func TestBuildTurns(t *testing.T) {
	recs, err := readSlog(strings.NewReader(bridgeFixture))
	if err != nil || len(recs) != 10 {
		t.Fatalf("records %d, %v", len(recs), err)
	}
	turns := buildTurns(recs, timelineOpts{source: true})
	if len(turns) != 3 {
		t.Fatalf("turns %d: %+v", len(turns), turns)
	}
	if turns[0].Head != "" || !strings.Contains(turns[0].Lines[0], "SERVER: restarted") {
		t.Errorf("preamble %+v", turns[0])
	}
	h := turns[1].Head
	for _, want := range []string{`01:08:49  SAID "go to the shipyard and buy cargo holds" (planning) → PLAN`, `say="Plotting a run to StarDock."`, `· Order to go to the "StarDock"; a plan.`} {
		if !strings.Contains(h, want) {
			t.Errorf("head %q lacks %q", h, want)
		}
	}
	body := strings.Join(turns[1].Lines, "\n")
	for _, want := range []string{`RAN: ask "Go to the StarDock and buy holds."`, "SCRIPT: Flies to the StarDock and buys holds.", "  |     goto(394)", "RESULT: Draft ready. (done)"} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
	if strings.Count(body, "RESULT:") != 1 || strings.Contains(body, "CLIENT:") {
		t.Errorf("duplicate view or quiet client shown:\n%s", body)
	}
	body = strings.Join(turns[2].Lines, "\n")
	if !strings.Contains(turns[2].Head, "(idle, addressed) → QUESTION") || !strings.Contains(body, `ANSWER: "are you buying holds" → No, the port refused.`) || !strings.Contains(body, "ERR: twmp: bridge hear couldn't reach Claude") {
		t.Errorf("turn 3 %q\n%s", turns[2].Head, body)
	}
}

func TestFiltersAndCommand(t *testing.T) {
	recs, _ := readSlog(strings.NewReader(bridgeFixture))
	last := recs[len(recs)-1].Time
	got, err := filterRecords(recs, "01:09", "u2", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 { // u2's hear and answer, and the user-less warning
		t.Errorf("filtered %d", len(got))
	}
	got, _ = filterRecords(recs, "30s", "", last)
	if len(got) != 3 {
		t.Errorf("--since 30s kept %d", len(got))
	}
	turns := selectTurns(buildTurns(recs, timelineOpts{}), "shipyard", 0)
	if len(turns) != 1 {
		t.Errorf("grep kept %d", len(turns))
	}
	if n := len(selectTurns(buildTurns(recs, timelineOpts{}), "", 1)); n != 1 {
		t.Errorf("last kept %d", n)
	}
	if got := (timelineOpts{}).cut("abcdef", 4); got != "abc…" {
		t.Errorf("cut %q", got)
	}

	path := filepath.Join(t.TempDir(), "debug.log")
	if err := os.WriteFile(path, []byte(bridgeFixture), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := bridgeLogCommand([]string{"--file", path, "--last", "1"}, &out); err != nil {
		t.Fatal(err)
	}
	if lines := strings.Split(strings.TrimSpace(out.String()), "\n"); len(lines) != 3 || !strings.HasPrefix(lines[0], "01:09:44  SAID") {
		t.Errorf("output:\n%s", out.String())
	}
}
