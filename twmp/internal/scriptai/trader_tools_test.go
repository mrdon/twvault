package scriptai

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// fakeView is a game's TraderView, faked: what the helper's notebook
// would answer, and the calls made of it.
type fakeView struct {
	calls []string
	ports int // ports PortsNear lists
	ships int // ships Rivals lists
}

func (v *fakeView) Status(context.Context) (assist.TraderStatus, error) {
	v.calls = append(v.calls, "status")
	turns, credits := 96, int64(9600)
	return assist.TraderStatus{Sector: 2, Turns: &turns, Credits: &credits, Scanner: "density"}, nil
}

func (v *fakeView) PortsNear(_ context.Context, s, hops int) (assist.KnownPorts, error) {
	v.calls = append(v.calls, "ports")
	r := assist.KnownPorts{From: s}
	for i := range max(v.ports, 1) {
		r.Ports = append(r.Ports, assist.KnownPort{Sector: 3 + i, Class: 1, Trade: "BSS", Hops: 1, Seen: "today",
			Report: []events.Product{{Product: "fuel_ore", Status: "buying", Amount: 2000, Percent: 90}}})
	}
	return r, nil
}

func (v *fakeView) Pairs(_ context.Context, near, hops int) (assist.KnownPairs, error) {
	v.calls = append(v.calls, "pairs")
	return assist.KnownPairs{Near: near, Pairs: []assist.KnownPair{{Buy: 3, Sell: 2, Product: "fuel_ore", Back: "equipment", Hops: 0}}}, nil
}

func (v *fakeView) Path(_ context.Context, from, to int) (assist.KnownPath, error) {
	v.calls = append(v.calls, "path")
	return assist.KnownPath{From: from, To: to, Path: []int{2, 3, 4}, Hops: 2, Unexplored: []int{4}}, nil
}

func (v *fakeView) LastRuns(context.Context) (assist.KnownRuns, error) {
	v.calls = append(v.calls, "runs")
	return assist.KnownRuns{Runs: []assist.RunLog{{Script: "Pair", Version: "latest",
		Ended: assist.RunEnd{Kind: assist.NoteFailed, Reason: assist.ReasonLow, Note: "Not started: 3 Equipment at 18% (< 30%)"},
		Steps: []assist.RunStep{{Call: "pair(3, 2)", Kind: assist.NoteFailed, Reason: assist.ReasonLow}}}}}, nil
}

func (v *fakeView) KnownWarps(_ context.Context, s, hops int) (assist.KnownWarps, error) {
	v.calls = append(v.calls, "warps")
	return assist.KnownWarps{Near: s, Sectors: []assist.KnownMapSector{{Sector: 2, Hops: 0, Warps: []int{3, 9}, Seen: true},
		{Sector: 9, Hops: 1, Warps: []int{2, 410}}}}, nil
}

func (v *fakeView) Hazards(context.Context) (assist.KnownHazards, error) {
	v.calls = append(v.calls, "hazards")
	return assist.KnownHazards{Hazards: []assist.KnownHazard{{Sector: 7, Why: "mines", Since: "2026-12-01"}}}, nil
}

// toolNames are the tools a request declares.
func toolNames(body map[string]any) []string {
	var out []string
	ts, _ := body["tools"].([]any)
	for _, t := range ts {
		out = append(out, t.(map[string]any)["name"].(string))
	}
	return out
}

func systemText(body map[string]any) string {
	b, _ := json.Marshal(body["system"])
	return string(b)
}

// In a game the model reads the player's data with the trader tools;
// each result is the view's data as compact JSON in trader_data tags.
func TestAnswerReadsTheTradersData(t *testing.T) {
	calls := [][]map[string]any{
		append(toolUse("t1", toolStatus, map[string]any{}), toolUse("t2", toolPorts, map[string]any{"max_hops": 2})...),
		append(toolUse("t3", toolPairs, map[string]any{}), toolUse("t4", toolPath, map[string]any{"to": 4})...),
		append(toolUse("t5", toolHazard, nil), toolUse("t6", toolWarps, map[string]any{"max_hops": 1})...),
	}
	srv, got := scriptedAPI(t, func(body map[string]any, n int) []map[string]any {
		if n < len(calls) {
			return calls[n]
		}
		return text("Pair 3 and 2: fuel ore one way, equipment back.")
	})
	v := &fakeView{}
	var used int
	ans, err := answerer(t, srv, &used).Answer(context.Background(), "Which pairs do I know?", v)
	if err != nil || len(ans.Lines) != 1 {
		t.Fatalf("%+v %v", ans, err)
	}
	if strings.Join(v.calls, ",") != "status,ports,pairs,path,hazards,warps" {
		t.Fatalf("view calls %v", v.calls)
	}
	first := (*got)[0]
	names := strings.Join(toolNames(first), ",")
	if names != "search_guides,read_section,my_status,ports_near,known_pairs,path,known_warps,victory,rivals,estate,probe_plan,hazards" {
		t.Fatalf("tools %s", names)
	}
	if !strings.Contains(systemText(first), "A game is attached") {
		t.Fatal("system doesn't say a game is attached")
	}
	last := messages((*got)[len(*got)-1])
	for _, want := range []string{
		`\u003ctrader_data tool=my_status\u003e\n{\"sector\":2,\"turns\":96,\"credits\":9600,\"scanner\":\"density\"}`,
		`{\"sector\":3,\"class\":1,\"trade\":\"BSS\",\"hops\":1,\"report\":[{\"product\":\"fuel_ore\",\"status\":\"buying\",\"amount\":2000,\"percent\":90}],\"seen\":\"today\"}`,
		`\"path\":[2,3,4],\"hops\":2,\"unexplored\":[4]`,
		`{\"hazards\":[{\"sector\":7,\"why\":\"mines\",\"since\":\"2026-12-01\"}]}`,
		`{\"near\":0,\"sectors\":[{\"sector\":2,\"hops\":0,\"warps\":[3,9],\"seen\":true},{\"sector\":9,\"hops\":1,\"warps\":[2,410]}]}`,
	} {
		if !strings.Contains(last, want) {
			t.Errorf("results lack %s:\n%s", want, last)
		}
	}
}

// With no game (the scripts page) the trader tools aren't declared,
// the system says no game is attached, and a call to one is refused.
func TestNoGameNoTraderTools(t *testing.T) {
	srv, got := scriptedAPI(t, func(body map[string]any, n int) []map[string]any {
		if n == 0 {
			return toolUse("t1", toolStatus, map[string]any{})
		}
		return text("I can't see your game.")
	})
	var used int
	if _, err := answerer(t, srv, &used).Answer(context.Background(), "How many turns do I have?", nil); err != nil {
		t.Fatal(err)
	}
	b := (*got)[0]
	if names := strings.Join(toolNames(b), ","); names != "search_guides,read_section" {
		t.Fatalf("tools %s", names)
	}
	if !strings.Contains(systemText(b), "No game is attached") || strings.Contains(systemText(b), "my_status") {
		t.Fatal("system prompt")
	}
	if m := messages((*got)[1]); !strings.Contains(m, "No such tool.") || strings.Contains(m, "trader_data") {
		t.Fatalf("an undeclared trader tool ran: %s", m)
	}

	// Nor does the writer get them on the scripts page: only
	// write_script.
	wsrv, wgot := scriptedAPI(t, func(_ map[string]any, n int) []map[string]any {
		if n == 0 {
			return writeCall("w1", good)
		}
		return text("Moves to 2.")
	})
	if _, err := New("sk-ant-test", "", nil, WithBaseURL(wsrv.URL)).Write(context.Background(), nil, "hop", nil); err != nil {
		t.Fatal(err)
	}
	if b := (*wgot)[0]; strings.Join(toolNames(b), ",") != toolWrite || b["tool_choice"] != nil || !strings.Contains(systemText(b), "No game is attached") {
		t.Fatalf("writer request %v", b)
	}
}

// Tool rounds stay capped with the trader tools: after MaxToolRounds
// the call has tool_choice none, and a model still calling tools gets
// no answer.
func TestTraderToolRoundsCapped(t *testing.T) {
	srv, got := scriptedAPI(t, func(map[string]any, int) []map[string]any {
		return toolUse("t", toolStatus, map[string]any{})
	})
	var used int
	_, err := answerer(t, srv, &used).Answer(context.Background(), "status?", &fakeView{})
	if err == nil || err.Error() != "Claude didn't answer" {
		t.Fatalf("err %v", err)
	}
	if len(*got) != MaxToolRounds+1 || MaxToolRounds != 4 {
		t.Fatalf("%d calls", len(*got))
	}
	for i, b := range *got {
		tc, _ := b["tool_choice"].(map[string]any)
		if none := tc != nil && tc["type"] == "none"; none != (i == MaxToolRounds) {
			t.Fatalf("call %d tool_choice %v", i, b["tool_choice"])
		}
	}
	if used != 115*(MaxToolRounds+1) {
		t.Fatalf("tokens %d", used)
	}
}

// A big result is cut to the cap, with how many were left out.
func TestTraderResultCapped(t *testing.T) {
	out, isErr := runTrader(context.Background(), &fakeView{ports: 500},
		contentBlock{Name: toolPorts, Input: json.RawMessage(`{"max_hops":10}`)})
	if isErr || len(out) > maxTraderResult+100 || !strings.Contains(out, `"more":`) {
		t.Fatalf("%d bytes, err %v: %.200s", len(out), isErr, out)
	}
	if out, isErr := runTrader(context.Background(), &fakeView{}, contentBlock{Name: toolPath, Input: json.RawMessage(`{}`)}); !isErr {
		t.Fatalf("path with no destination: %s", out)
	}
	if _, isErr := runTrader(context.Background(), errView{}, contentBlock{Name: toolStatus}); !isErr {
		t.Fatal("a view error isn't an error")
	}
}

type errView struct{ assist.TraderView }

func (errView) Status(context.Context) (assist.TraderStatus, error) {
	return assist.TraderStatus{}, errors.New("the game has ended")
}

// writeCall is the model handing over src with write_script.
func writeCall(id, src string) []map[string]any {
	return toolUse(id, toolWrite, map[string]any{"source": src, "summary": "Trades the pair."})
}

// Drafting in a game: a tool phase (a known pair), then write_script;
// a script with problems goes back as the call's result, and the fixed
// one is the draft, its summary the reply, with no call after it.
func TestWriteWithToolPhase(t *testing.T) {
	typo := strings.Replace(good, "move(2)", "mvoe(2)", 1)
	srv, got := scriptedAPI(t, func(body map[string]any, n int) []map[string]any {
		switch n {
		case 0:
			return toolUse("t1", toolPairs, map[string]any{"max_hops": 3})
		case 1:
			return writeCall("w1", typo)
		case 2:
			return writeCall("w2", good)
		}
		return text("Done.")
	})
	v := &fakeView{}
	var used int
	var notes []string
	ctx := assist.WithProgress(context.Background(), func(n string) { notes = append(notes, n) })
	ex, err := New("sk-ant-test", "", func(n int) { used += n }, WithBaseURL(srv.URL)).
		Write(ctx, nil, "pair trade the nearest pair", v)
	if err != nil || ex.Source != good || len(ex.Warnings) != 0 || ex.Reply != "Trades the pair." {
		t.Fatalf("%+v %v", ex, err)
	}
	if len(*got) != 3 || strings.Join(v.calls, ",") != "pairs" || used != 3*115 {
		t.Fatalf("%d calls, view %v, tokens %d", len(*got), v.calls, used)
	}
	first := (*got)[0]
	if names := strings.Join(toolNames(first), ","); names != "my_status,ports_near,known_pairs,path,known_warps,victory,rivals,estate,probe_plan,hazards,last_runs,write_script" ||
		first["tool_choice"] != nil || !strings.Contains(systemText(first), "read live state") {
		t.Fatalf("first request: tools %s, choice %v", names, first["tool_choice"])
	}
	if !strings.Contains(messages((*got)[1]), `\"pairs\":[{\"buy\":3,\"sell\":2`) {
		t.Fatalf("no pair result: %s", messages((*got)[1]))
	}
	if !strings.Contains(messages((*got)[2]), "undefined: mvoe") {
		t.Fatalf("problems not sent back: %s", messages((*got)[2]))
	}
	want := "Thinking…,Looking at your known pairs…,Writing the script…,Fixing 1 problem…,Writing the script…"
	if strings.Join(notes, ",") != want {
		t.Fatalf("progress %q", notes)
	}
}

// Fixing a run that misbehaved, the writer reads how it ran with
// last_runs: the view's runs as data in trader_data tags.
func TestWriteReadsLastRuns(t *testing.T) {
	srv, got := scriptedAPI(t, func(body map[string]any, n int) []map[string]any {
		if n == 0 {
			return toolUse("t1", toolRuns, nil)
		}
		return writeCall("w1", good)
	})
	v := &fakeView{}
	var used int
	history := []assist.Exchange{{Ask: "pair trade", Source: good}}
	if _, err := New("sk-ant-test", "", func(n int) { used += n }, WithBaseURL(srv.URL)).
		Write(context.Background(), history, "it stopped, fix it", v); err != nil {
		t.Fatal(err)
	}
	if strings.Join(v.calls, ",") != "runs" {
		t.Fatalf("view calls %v", v.calls)
	}
	m := messages((*got)[1])
	if !strings.Contains(m, `\u003ctrader_data tool=last_runs\u003e`) || !strings.Contains(m, `\"reason\":\"low\"`) {
		t.Fatalf("runs not sent: %s", m)
	}
}
