package twtext

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// A 1.03d session that entered the computer interrogation mode (the six
// bytes 200..205 at the computer prompt), dumped the warps (I), typed a
// key CIM doesn't know, and quit CIM and the computer. The trader had
// explored sectors 1 and 7: only those come out, with source cim.
func TestCIMWarps(t *testing.T) {
	d := &Decoder{}
	var got []*events.Sector
	kinds := map[int64]string{}
	for _, tr := range turns(t, "103d_cim.jsonl") {
		tr.Prompt.Kind = events.ClassifyPrompt(tr.Prompt.Line)
		kinds[tr.Seq] = tr.Prompt.Kind
		for _, e := range d.Turn(tr) {
			if s, ok := e.(*events.Sector); ok && s.Source == events.SourceCIM {
				got = append(got, s)
			}
		}
	}
	// 12: "Computer command (?=Help) ? :", CIM's ":" on the computer's
	// line; 13 the dump; 14 "Invalid interrogation mode"; 15 ENDINTERROG.
	for seq, want := range map[int64]string{11: events.PromptComputer, 12: events.PromptCIM,
		13: events.PromptCIM, 14: events.PromptCIM, 15: events.PromptComputer, 16: events.PromptCommand} {
		if kinds[seq] != want {
			t.Errorf("turn %d: prompt %q, want %q", seq, kinds[seq], want)
		}
	}
	if len(got) != 2 {
		t.Fatalf("got %d cim sectors, want 2: %+v", len(got), got)
	}
	jsonEq(t, "sector 1", got[0], `{"v":0,"t":0,"type":"","seq":0,"source":"cim","sector":1,"warps":[2,3,4,5,6,7]}`)
	jsonEq(t, "sector 7", got[1], `{"v":0,"t":0,"type":"","seq":0,"source":"cim","sector":7,"warps":[8,2,1,6,190,818]}`)
}
