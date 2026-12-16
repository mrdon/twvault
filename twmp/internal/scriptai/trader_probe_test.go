package scriptai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// ProbePlan answers with n targets, and a long launch list when asked
// for launches, so 25 probes with launches overflow the cut.
func (v *fakeView) ProbePlan(_ context.Context, n, launches int) (assist.KnownProbePlan, error) {
	v.calls = append(v.calls, fmt.Sprintf("probe_plan %d %d", n, launches))
	p := assist.KnownProbePlan{Near: 1, Value: float64(n), Sectors: n, Exact: true, Targets: []assist.ProbeTarget{}}
	for i := range n {
		path := []int{1}
		for j := range 20 {
			path = append(path, 100+i*20+j)
		}
		p.Targets = append(p.Targets, assist.ProbeTarget{Sector: path[len(path)-1], Path: path, Shows: path,
			New: path[1:], Gain: 20})
	}
	if launches >= 0 {
		p.Launches = []assist.ProbeLaunch{}
		for i := range 60 {
			p.Launches = append(p.Launches, assist.ProbeLaunch{Sector: 2 + i, Hops: launches, Value: 10, Sectors: 10})
		}
	}
	return p, nil
}

// probe_plan passes n and launches (omitted: none) to the view, frames
// the plan as data and cuts launches, then targets, to fit, counted.
func TestProbePlanTool(t *testing.T) {
	v := &fakeView{}
	run := func(in string) (string, bool) {
		return runTrader(context.Background(), v, contentBlock{Name: toolProbes, Input: json.RawMessage(in)})
	}
	out, isErr := run(`{"n":2}`)
	if isErr || !strings.HasPrefix(out, "<trader_data tool=probe_plan>\n") || !strings.Contains(out, `"exact":true`) ||
		strings.Contains(out, `"launches"`) {
		t.Fatalf("err %v: %s", isErr, out)
	}
	for _, bad := range []string{`{}`, `{"n":26}`, `{"n":3,"launches":-1}`} {
		if _, isErr := run(bad); !isErr {
			t.Errorf("%s accepted", bad)
		}
	}
	out, isErr = run(`{"n":25,"launches":0}`)
	if isErr || len(out) > maxTraderResult+100 {
		t.Fatalf("%d bytes, err %v", len(out), isErr)
	}
	var p assist.KnownProbePlan
	body := strings.TrimSuffix(strings.SplitN(out, "\n", 2)[1], "\n</trader_data>")
	if err := json.Unmarshal([]byte(body), &p); err != nil || len(p.Launches)+p.LaunchesMore != 60 ||
		len(p.Targets)+p.TargetsMore != 25 || len(p.Targets) == 0 {
		t.Fatalf("%v: %d launches (+%d), %d targets (+%d)", err, len(p.Launches), p.LaunchesMore,
			len(p.Targets), p.TargetsMore)
	}
	if got := strings.Join(v.calls, ","); got != "probe_plan 2 -1,probe_plan 25 0" {
		t.Errorf("calls %s", got)
	}
}
