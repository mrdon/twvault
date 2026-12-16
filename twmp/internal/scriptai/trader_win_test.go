package scriptai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

func (v *fakeView) Victory(context.Context) (assist.KnownVictory, error) {
	v.calls = append(v.calls, "victory")
	left := 19
	return assist.KnownVictory{Day: 11, Days: 30, DaysLeft: &left, Wins: []assist.VictoryTarget{
		{Win: "experience", Target: "26,000 experience points", Amount: 26000, Hold: 1,
			You: &assist.Mine{Value: 5200, Share: 0.2, From: "your status"}}}}, nil
}

func (v *fakeView) Rivals(context.Context) (assist.KnownRivals, error) {
	v.calls = append(v.calls, "rivals")
	exp := 20000
	r := assist.KnownRivals{Rankings: []assist.RivalRank{{Who: "rank 1", Experience: &exp}, {Who: "you"}},
		Bulletins: []assist.RivalNote{{Kind: "warn", Win: "experience", Who: "rank 1", DaysAgo: 1}},
		News:      []assist.RivalNews{}, Guards: []assist.RivalGuard{}}
	for i := range v.ships {
		r.Seen = append(r.Seen, assist.RivalShip{Who: fmt.Sprintf("trader %d", i), Sector: 100 + i, Fighters: 5000,
			Ship: "Imperial StarShip"})
	}
	return r, nil
}

func (v *fakeView) Estate(context.Context) (assist.KnownEstate, error) {
	v.calls = append(v.calls, "estate")
	bank := int64(50000)
	return assist.KnownEstate{Bank: &bank, Planets: []assist.EstatePlanet{{Sector: 412, Number: 3, Class: "M", Citadel: 2}},
		Fighters: assist.EstateFighters{Total: 300, Sectors: 1, List: []assist.EstateGuard{{Sector: 412, Count: 300, Mode: "defensive"}}}}, nil
}

// Asked how to win, the model reads the game's rules and the player's
// progress, the rivals by handle and the player's estate, each framed
// as data; the system says how to weigh a plan and to say when the
// view is partial.
func TestAnswerReadsVictoryRivalsAndEstate(t *testing.T) {
	srv, got := scriptedAPI(t, func(body map[string]any, n int) []map[string]any {
		if n == 0 {
			return append(append(toolUse("t1", toolWin, nil), toolUse("t2", toolRivals, nil)...),
				toolUse("t3", toolEstate, nil)...)
		}
		return text("Experience: rank 1 is at 20,000, you at 5,200; bust planets.")
	})
	v := &fakeView{}
	var used int
	if _, err := answerer(t, srv, &used).Answer(context.Background(), "What's my cheapest path to victory?", v); err != nil {
		t.Fatal(err)
	}
	if strings.Join(v.calls, ",") != "victory,rivals,estate" {
		t.Fatalf("view calls %v", v.calls)
	}
	sys := systemText((*got)[0])
	for _, want := range []string{"victory, rivals and estate", "partial", "turns, credits and game days"} {
		if !strings.Contains(sys, want) {
			t.Errorf("system lacks %q", want)
		}
	}
	m := messages((*got)[1])
	for _, want := range []string{
		`\u003ctrader_data tool=victory\u003e\n{\"day\":11,\"days\":30,\"days_left\":19`,
		`\"you\":{\"value\":5200,\"share\":0.2,\"from\":\"your status\"}`,
		`\u003ctrader_data tool=rivals\u003e`, `{\"kind\":\"warn\",\"win\":\"experience\",\"who\":\"rank 1\",\"days_ago\":1}`,
		`\u003ctrader_data tool=estate\u003e`, `\"bank\":50000`, `{\"sector\":412,\"count\":300,\"mode\":\"defensive\"}`,
	} {
		if !strings.Contains(m, want) {
			t.Errorf("results lack %s:\n%s", want, m)
		}
	}
}

// A rivals list too big for the cut loses sightings first, counted.
func TestRivalsResultCapped(t *testing.T) {
	out, isErr := runTrader(context.Background(), &fakeView{ships: 200}, contentBlock{Name: toolRivals})
	if isErr || len(out) > maxTraderResult+100 || !strings.Contains(out, `"more":`) ||
		!strings.Contains(out, `"who":"rank 1"`) {
		t.Fatalf("%d bytes, err %v: %.300s", len(out), isErr, out)
	}
	var r assist.KnownRivals
	body := strings.TrimSuffix(strings.SplitN(out, "\n", 2)[1], "\n</trader_data>")
	if err := json.Unmarshal([]byte(body), &r); err != nil || r.More+len(r.Seen) != 200 {
		t.Fatalf("%v: more %d, seen %d", err, r.More, len(r.Seen))
	}
}
