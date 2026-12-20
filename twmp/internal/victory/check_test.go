package victory

import (
	"reflect"
	"testing"
	"time"
)

func day(n int) time.Time { return time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC).AddDate(0, 0, n) }

func TestCheckMoney(t *testing.T) {
	r := Rules{Days: 30, Targets: []Target{{Win: Money, Amount: 1_000_000}}}
	prog, st, evs := Check(r, Standing{Credits: 500_000}, day(0), nil)
	if prog[0].Share != 0.5 || len(evs) != 0 || st[Money].Warned {
		t.Errorf("half: %+v %+v %+v", prog, st, evs)
	}
	_, st, evs = Check(r, Standing{Credits: 500_000, Bank: 300_000}, day(1), st)
	if len(evs) != 1 || evs[0].Kind != Warn || !st[Money].Warned {
		t.Fatalf("80%%: %+v %+v", st, evs)
	}
	// Reached with a treasury: an outright win.
	_, _, evs = Check(r, Standing{Credits: 500_000, Bank: 300_000, Treasuries: 200_000}, day(2), st)
	if len(evs) != 1 || evs[0].Kind != Won || evs[0].Value != 1_000_000 {
		t.Errorf("won: %+v", evs)
	}
}

func TestCheckExperience(t *testing.T) {
	r := Rules{Days: 30, Targets: []Target{{Win: Experience, Amount: 2000}}}
	// Straight past the warning to the target: only the win is told.
	_, st, evs := Check(r, Standing{Experience: 2100}, day(0), nil)
	if len(evs) != 1 || evs[0].Kind != Won || !st[Experience].Warned {
		t.Errorf("won: %+v %+v", st, evs)
	}
}

func TestCheckBases(t *testing.T) {
	tg := Target{Win: Bases, Amount: 2, Level: 2, Hold: 2}
	r := Rules{Days: 30, Targets: []Target{tg}}
	one := Standing{Citadels: []int{2, 1}}
	prog, st, evs := Check(r, one, day(0), nil)
	if prog[0].Share != 0.75 || prog[0].Met || len(evs) != 1 || evs[0].Kind != Warn {
		t.Fatalf("one and a half: %+v %+v", prog, evs)
	}
	two := Standing{Citadels: []int{2, 3, 0}}
	_, st, evs = Check(r, two, day(1), st)
	if len(evs) != 1 || evs[0].Kind != Complete || st[Bases].Since == nil {
		t.Fatalf("complete: %+v %+v", st, evs)
	}
	// A day later: held one day, not two.
	_, st, evs = Check(r, two, day(2), st)
	if len(evs) != 0 {
		t.Fatalf("one day held: %+v", evs)
	}
	_, _, evs = Check(r, two, day(3), st)
	if len(evs) != 1 || evs[0].Kind != Won {
		t.Errorf("held two days: %+v", evs)
	}
}

// Days the player doesn't play don't break a run; a check that fails
// does, and the clock starts again.
func TestStreakAcrossSkippedDays(t *testing.T) {
	tg := Target{Win: Bases, Amount: 1, Level: 1, Hold: 3}
	met := Progress{Win: Bases, Value: 1, Share: 1, Met: true}
	st, ev := Step(tg, met, State{}, day(0))
	if ev == nil || ev.Kind != Complete {
		t.Fatal("no complete")
	}
	// Next check four days on, nothing in between: won.
	if _, ev := Step(tg, met, st, day(4)); ev == nil || ev.Kind != Won {
		t.Errorf("after skipped days: %+v", ev)
	}
	// A failed check in between starts it again.
	lost := Progress{Win: Bases, Share: 0.5}
	st2, _ := Step(tg, lost, st, day(1))
	if st2.Since != nil {
		t.Fatal("still running after a failed check")
	}
	st2, ev = Step(tg, met, st2, day(2))
	if ev == nil || ev.Kind != Complete {
		t.Errorf("restart: %+v", ev)
	}
	if _, ev := Step(tg, met, st2, day(4)); ev != nil {
		t.Errorf("only two days since the restart: %+v", ev)
	}
}

// The warning is told once, and again only after falling below half.
func TestWarningHysteresis(t *testing.T) {
	tg := Target{Win: Money, Amount: 100}
	var st State
	var told int
	for i, v := range []int64{80, 90, 60, 76, 49, 75, 99} {
		var ev *Event
		st, ev = Step(tg, Progress{Win: Money, Value: v, Share: float64(v) / 100}, st, day(i))
		if ev != nil && ev.Kind == Warn {
			told++
		}
	}
	if told != 2 {
		t.Errorf("warned %d times, want 2 (80, then 75 after 49)", told)
	}
}

func TestDefaults(t *testing.T) {
	d := Defaults(DefaultLength, 250)
	if err := d.Check(); err != nil {
		t.Fatal(err)
	}
	// Money starts off, as if the creator switched it off; the form
	// still has its target (Suggested).
	if _, on := d.Target(Money); on {
		t.Errorf("money on by default: %+v", d)
	}
	all := Suggested(DefaultLength, 250)
	money, _ := all.Target(Money)
	exp, _ := d.Target(Experience)
	bases, _ := d.Target(Bases)
	if money.Amount != 12_000_000 || exp != (Target{Win: Experience, Amount: 26_000, Hold: 1}) ||
		bases.Amount != 3 || bases.Level != 4 || bases.Hold != DefaultHold {
		t.Errorf("30 days = %+v", all)
	}
	if want := all.Without(Money); !reflect.DeepEqual(d, want) {
		t.Errorf("defaults %+v, want every win but money %+v", d, want)
	}
	// Longer games keep the 30-day pace; shorter ones scale down, and so
	// do fewer turns.
	if l := Suggested(60, 250); l.Targets[0] != money {
		t.Errorf("60 days = %+v", l)
	}
	short := Suggested(5, 250)
	if m, _ := short.Target(Money); m.Amount >= money.Amount {
		t.Errorf("5 days money = %d", m.Amount)
	}
	if b, _ := short.Target(Bases); b.Amount != 1 || b.Level != 1 {
		t.Errorf("5 days bases = %+v", b)
	}
	if a, _ := d.Target(Area); a != (Target{Win: Area, Amount: 75, Fighters: 50, Hold: 2}) {
		t.Errorf("30 days area = %+v", a)
	}
	if a, _ := short.Target(Area); a.Amount != 5 { // the curve's day 5
		t.Errorf("5 days area = %+v", a)
	}
	if m, _ := Suggested(30, 125).Target(Money); m.Amount != 6_000_000 {
		t.Errorf("half the turns = %d", m.Amount)
	}
	// More turns ask more, but never past room under the cap.
	if e, _ := Defaults(30, 500).Target(Experience); e.Amount != 30_000 {
		t.Errorf("twice the turns = %d", e.Amount)
	}
	for _, turns := range []int{60, 250, 1000} {
		for _, n := range Lengths {
			if r := Suggested(n, turns); r.Check() != nil {
				t.Errorf("%d days at %d turns: %v", n, turns, r.Check())
			}
		}
	}
	bad := Rules{Days: 8, Targets: d.Targets}
	if bad.Check() == nil {
		t.Error("8 days accepted")
	}
	if (&Rules{Days: 30, Endless: true}).Check() == nil {
		t.Error("no wins accepted")
	}
}

// Area of control: sectors with at least F of the trader's fighters,
// of X% of the universe's sectors.
func TestCheckArea(t *testing.T) {
	tg := Target{Win: Area, Amount: 20, Fighters: 50, Hold: 2}
	st := Standing{Fighters: map[int]int{}, Sectors: 1000}
	for s := range 160 {
		st.Fighters[s+11] = 50
	}
	st.Fighters[900] = 49
	p := Measure(tg, st)
	if p.Value != 160 || p.Share != 0.8 || p.Met {
		t.Errorf("160 of 200: %+v", p)
	}
	for s := range 40 {
		st.Fighters[s+300] = 5000
	}
	if p := Measure(tg, st); p.Value != 200 || !p.Met {
		t.Errorf("200 of 200: %+v", p)
	}
	// A universe of unknown size is 1.03d's 1000; 1% of a tiny one is
	// still one sector.
	if n := areaNeed(1, 0); n != 10 {
		t.Errorf("1%% of 1000 = %d", n)
	}
	if n := areaNeed(1, 10); n != 1 {
		t.Errorf("1%% of 10 = %d", n)
	}
	if got := Bulletin(Event{Kind: Warn, Target: tg}, "Krell"); got != "Fleet observers report Krell's fighters spreading across much of the galaxy." {
		t.Errorf("area warning = %q", got)
	}
	if got := Describe(tg); got != "fighters in 20% of sectors, at least 50 in each, held 2 days" {
		t.Errorf("describe = %q", got)
	}
	bad := Rules{Days: 30, Targets: []Target{{Win: Area, Amount: 20, Hold: 2}}}
	if bad.Check() == nil {
		t.Error("area with no fighters a sector accepted")
	}
	bad.Targets[0] = Target{Win: Area, Amount: 101, Fighters: 50}
	if bad.Check() == nil {
		t.Error("101% accepted")
	}
}

// The Time win: the highest score, then the richer, then a player
// over a rival.
func TestTimeLeader(t *testing.T) {
	sc := func(n int64) *int64 { return &n }
	brief := []briefTrader{
		{Name: "a", UserID: "a", Score: sc(800), Credits: 100},
		{Name: "b", UserID: "b", Score: sc(800), Credits: 300},
		{Name: "c", UserID: "c", Score: sc(500), Credits: 900},
	}
	if w, s, ok := timeLeader(brief); !ok || w.Name != "b" || s != 800 {
		t.Errorf("leader = %+v %d", w, s)
	}
	tie := []briefTrader{{Name: "Oro", Rival: true, Score: sc(800), Credits: 300}, {Name: "a", Score: sc(800), Credits: 300}}
	if w, _, _ := timeLeader(tie); w.Name != "a" {
		t.Errorf("a dead heat went to %s, not the player", w.Name)
	}
	if _, _, ok := timeLeader([]briefTrader{{Name: "x", Score: sc(0)}}); ok {
		t.Error("a leader with nothing")
	}
	// A brief from before scores is scored from what it holds: a
	// planet alone scores nothing.
	old := []briefTrader{{Name: "a", Experience: 1000, Credits: 50_000}, {Name: "b", Experience: 100, Planets: 1}}
	if w, s, _ := timeLeader(old); w.Name != "a" || s != 15 {
		t.Errorf("old brief: %+v %d", w, s)
	}
}

func TestVoiceSaysNoWhere(t *testing.T) {
	for _, ev := range []Event{
		{Kind: Warn, Target: Target{Win: Money, Amount: 2_000_000}},
		{Kind: Warn, Target: Target{Win: Bases, Amount: 3, Level: 2, Hold: 2}},
		{Kind: Complete, Target: Target{Win: Bases, Amount: 3, Level: 2, Hold: 2}},
		{Kind: Won, Target: Target{Win: Experience, Amount: 6000}},
		{Kind: Warn, Target: Target{Win: Area, Amount: 20, Fighters: 50, Hold: 2}},
		{Kind: Complete, Target: Target{Win: Area, Amount: 20, Fighters: 50, Hold: 2}},
	} {
		s := Bulletin(ev, "Zed")
		if s == "" || !containsWord(s, "Zed") || containsWord(s, "sector") {
			t.Errorf("%+v: %q", ev, s)
		}
	}
	if got := Bulletin(Event{Kind: Warn, Target: Target{Win: Money, Amount: 2_000_000}}, "Zed"); got != "Galactic Bank auditors report Zed's fortune nearing 2,000,000 credits." {
		t.Errorf("money warning = %q", got)
	}
}

func containsWord(s, w string) bool {
	for i := 0; i+len(w) <= len(s); i++ {
		if s[i:i+len(w)] == w {
			return true
		}
	}
	return false
}
