package victory

import (
	"encoding/json"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/census"
)

// 1.03d caps experience at 32,000: a target past it could never be
// met, so it is refused.
func TestExperienceCap(t *testing.T) {
	r := Rules{Days: 30, Targets: []Target{{Win: Experience, Amount: MaxExperience, Hold: 1}}}
	if err := r.Check(); err != nil {
		t.Errorf("the cap refused: %v", err)
	}
	r.Targets[0].Amount = MaxExperience + 1
	if err := r.Check(); err == nil || err.Error() != "Most experience needs a target from 1 to 32000" {
		t.Errorf("past the cap: %v", err)
	}
}

// A stored target from before the cap is read as the cap, so the game
// stays winnable; other wins and numbers are read as stored.
func TestStoredExperienceClamped(t *testing.T) {
	var r Rules
	err := json.Unmarshal([]byte(`{"days":30,"targets":[{"win":"money","amount":12000000},
		{"win":"experience","amount":50000,"hold":2},{"win":"nope","amount":5}]}`), &r)
	if err != nil {
		t.Fatal(err)
	}
	want := []Target{{Win: Money, Amount: 12_000_000}, {Win: Experience, Amount: MaxExperience, Hold: 2},
		{Win: "nope", Amount: 5}}
	if len(r.Targets) != 3 || r.Targets[0] != want[0] || r.Targets[1] != want[1] || r.Targets[2] != want[2] {
		t.Errorf("read %+v", r)
	}
	// Written back as read.
	b, _ := json.Marshal(r)
	var again Rules
	if err := json.Unmarshal(b, &again); err != nil || again.Targets[1].Amount != MaxExperience {
		t.Errorf("round trip %s: %+v %v", b, again, err)
	}
}

// The game reads its experience word as signed: 32,768 and up is
// negative, and reset to 0 at the next gain, so it counts as 0.
func TestCensusExperienceWord(t *testing.T) {
	c := &census.Census{}
	for _, k := range []struct{ word, want int64 }{{32_000, 32_000}, {32_767, 32_767}, {32_768, 0}, {65_535, 0}} {
		if got := StandingOf(c, census.Player{Experience: k.word}).Experience; got != k.want {
			t.Errorf("word %d = %d, want %d", k.word, got, k.want)
		}
	}
}

// Held a day: met at one census, kept to a census the next day, won.
// A kill between (10% off at the cap) breaks a target above 28,800.
func TestExperienceHeldADay(t *testing.T) {
	r := Rules{Days: 30, Targets: []Target{{Win: Experience, Amount: 30_000, Hold: 1}}}
	_, st, evs := Check(r, Standing{Experience: 31_900}, day(0), nil)
	if len(evs) != 1 || evs[0].Kind != Complete {
		t.Fatalf("met: %+v", evs)
	}
	if got := Bulletin(evs[0], "Zed"); got != "Federation records show Zed past 30,000 experience points. If it lasts 1 day, Zed wins." {
		t.Errorf("complete = %q", got)
	}
	killed, _, _ := Check(r, Standing{Experience: 31_900 * 9 / 10}, day(1), st)
	if killed[0].Met {
		t.Errorf("a kill at the cap kept the target: %+v", killed)
	}
	_, _, evs = Check(r, Standing{Experience: 31_900}, day(1), st)
	if len(evs) != 1 || evs[0].Kind != Won {
		t.Errorf("held a day: %+v", evs)
	}
}

// A surge is told once a day, from the last census before the day,
// when the rise passes a tenth of the target (at least expSurgeMin).
func TestExperienceSurge(t *testing.T) {
	r := Rules{Days: 30, Targets: []Target{{Win: Experience, Amount: 30_000, Hold: 1}}}
	surges := func(evs []Event) int {
		n := 0
		for _, ev := range evs {
			if ev.Kind == Surge {
				n++
			}
		}
		return n
	}
	// The first census only starts counting, however high.
	_, st, evs := Check(r, Standing{Experience: 12_000}, day(0), nil)
	if surges(evs) != 0 {
		t.Fatalf("first census: %+v", evs)
	}
	_, st, evs = Check(r, Standing{Experience: 14_000}, day(0), st)
	if surges(evs) != 0 {
		t.Fatalf("2,000 in a day: %+v", evs)
	}
	// The next day counts from the last census before it (14,000), so
	// the first turn of the day counts.
	_, st, evs = Check(r, Standing{Experience: 16_500}, day(1), st)
	if surges(evs) != 0 {
		t.Fatalf("2,500: %+v", evs)
	}
	_, st, evs = Check(r, Standing{Experience: 17_000}, day(1), st)
	if surges(evs) != 1 {
		t.Fatalf("3,000: %+v", evs)
	}
	if got := Bulletin(evs[0], "Zed"); got != "Federation records show Zed's experience soaring." {
		t.Errorf("surge = %q", got)
	}
	_, st, evs = Check(r, Standing{Experience: 21_000}, day(1), st)
	if surges(evs) != 0 {
		t.Fatalf("told twice in a day: %+v", evs)
	}
	_, _, evs = Check(r, Standing{Experience: 24_000}, day(2), st)
	if surges(evs) != 1 {
		t.Errorf("the next day: %+v", evs)
	}
	// A short game's small target still needs more than a day of
	// trading.
	small := experience{}.SurgeAt(Target{Amount: 2_700})
	if small != expSurgeMin {
		t.Errorf("surge at %d for 2,700", small)
	}
	// Only the experience win tells of one.
	m := Rules{Days: 30, Targets: []Target{{Win: Money, Amount: 1_000_000}}}
	_, mst, _ := Check(m, Standing{Credits: 1}, day(0), nil)
	if _, _, evs := Check(m, Standing{Credits: 700_000}, day(0), mst); len(evs) != 0 {
		t.Errorf("money: %+v", evs)
	}
}

// Two traders at the cap have the same share: the richer finishes
// ahead, money off or on.
func TestTieAtTheCap(t *testing.T) {
	r := Defaults(30, 250)
	tg, _ := r.Target(Experience)
	a := Score{UserID: "a", Best: Measure(tg, Standing{Experience: MaxExperience}), Wealth: 5_000_000}
	b := Score{UserID: "b", Best: Measure(tg, Standing{Experience: MaxExperience}), Wealth: 9_000_000}
	if w, ok := Leader([]Score{a, b}); !ok || w.UserID != "b" {
		t.Errorf("leader = %+v", w)
	}
}
