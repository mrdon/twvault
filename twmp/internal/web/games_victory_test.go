package web

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

func TestNewGameFormHasWins(t *testing.T) {
	st := newSite(t)
	b := st.browser(t)
	st.signInByEmail(t, b, uniqueEmail(), uniqueHandle())
	_, _, body := b.get("/games/new?preset=original")
	// Money is off but filled in, ready to switch on; experience is
	// on, held a day.
	money, _ := victory.Suggested(victory.DefaultLength, 250).Target(victory.Money)
	for _, want := range []string{`name="length"`, `<option value="30" selected>`, `<option value="60">`,
		`name="targets_for" value="30:250"`, `name="win_money" value="1" aria-label`,
		`name="amount_money" value="` + itoa(money.Amount) + `"`,
		`name="win_experience" value="1" checked`, `name="amount_experience" value="26000"`,
		`name="hold_experience" value="1"`,
		`name="win_bases" value="1" checked`, `name="level_bases"`, `name="hold_bases" value="2"`,
		`name="win_area" value="1" checked`, `name="amount_area" value="75"`, `name="fighters_area" value="50"`,
		`name="hold_area" value="2"`, `name="win_time" value="1" checked aria-label="Time"`} {
		if !strings.Contains(body, want) {
			t.Errorf("form lacks %s", want)
		}
	}
	// 26,000 is under what a capped leader keeps through a kill, so
	// buying a buffer is a strategy, and the form says so.
	if !strings.Contains(body, "through a kill") {
		t.Error("no kill note on the defaults")
	}
}

// A held experience target a capped leader keeps through a kill is
// made, with a note on the form if it comes back; one past the cap
// is refused.
func TestExperienceTargetsOnTheForm(t *testing.T) {
	st := newSite(t)
	b := st.browser(t)
	st.signInByEmail(t, b, uniqueEmail(), uniqueHandle())
	f := newGameForm("Exp " + uniqueHandle())
	f.Set("length", "30")
	f.Set("win_time", "1")
	f.Set("targets_for", "30:250")
	f.Set("win_experience", "1")
	f.Set("amount_experience", "32001")
	f.Set("hold_experience", "1")
	code, _, body := b.post("/games", f)
	if code != http.StatusBadRequest || !strings.Contains(body, "Most experience needs a target from 1 to 32000") {
		t.Fatalf("past the cap: %d", code)
	}
	f.Set("amount_experience", "20000")
	name := f.Get("name")
	f.Set("name", "") // refused for its name: the form comes back
	if code, _, body = b.post("/games", f); code != http.StatusBadRequest ||
		!strings.Contains(body, "At 28,800 or less, a leader can keep this through a kill.") {
		t.Fatalf("no note: %d", code)
	}
	f.Set("name", name)
	code, loc, _ := b.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("20,000 held a day: %d", code)
	}
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	u, err := universes.Get(context.Background(), st.svc.Pool, id, "")
	if exp, _ := u.Victory.Target(victory.Experience); err != nil || exp != (victory.Target{Win: victory.Experience, Amount: 20_000, Hold: 1}) {
		t.Errorf("rules = %+v %v", u.Victory, err)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func area(r *victory.Rules) victory.Target {
	t, _ := r.Target(victory.Area)
	return t
}

// The creator shortens the game, turns one win off and tunes another: a
// number left as filled in follows the new length, one typed stays.
func TestCreateGameWithWins(t *testing.T) {
	st := newSite(t)
	b := st.browser(t)
	st.signInByEmail(t, b, uniqueEmail(), uniqueHandle())
	old := victory.Suggested(30, 250)
	oldMoney, _ := old.Target(victory.Money)
	f := newGameForm("Wins " + uniqueHandle())
	f.Set("length", "14")
	f.Set("win_time", "1")
	f.Set("targets_for", "30:250")
	f.Set("win_money", "1")
	f.Set("amount_money", itoa(oldMoney.Amount))
	f.Set("hold_money", "0")
	f.Set("win_bases", "1")
	f.Set("amount_bases", "5") // not the 30-day default, so kept
	f.Set("level_bases", "9")
	f.Set("hold_bases", "7")
	f.Set("amount_experience", "6000") // off: not checked
	f.Set("win_area", "1")
	f.Set("amount_area", "30")
	f.Set("fighters_area", "100")
	f.Set("hold_area", "3")
	if code, _, body := b.post("/games", f); code != http.StatusBadRequest || !strings.Contains(body, "citadel level") {
		t.Fatalf("bad level: %d", code)
	}
	f.Set("level_bases", "2")
	code, loc, _ := b.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	u, err := universes.Get(context.Background(), st.svc.Pool, id, "")
	if err != nil || u.Victory == nil {
		t.Fatalf("universe %+v %v", u, err)
	}
	want, _ := victory.Suggested(14, 250).Target(victory.Money)
	money, _ := u.Victory.Target(victory.Money)
	bases, _ := u.Victory.Target(victory.Bases)
	if _, on := u.Victory.Target(victory.Experience); on || u.Victory.Days != 14 || money.Amount != want.Amount ||
		bases != (victory.Target{Win: victory.Bases, Amount: 5, Level: 2, Hold: 7}) ||
		area(u.Victory) != (victory.Target{Win: victory.Area, Amount: 30, Fighters: 100, Hold: 3}) {
		t.Errorf("rules = %+v", u.Victory)
	}
	if u.Victory.Endless || u.DaysPlayed != 0 || u.Over() {
		t.Errorf("endless %v, played %d, over %v", u.Victory.Endless, u.DaysPlayed, u.Over())
	}
	_, _, body := b.get(loc)
	for _, w := range []string{"To win", "Day 1 of 14.", "Most money: " + victory.Comma(want.Amount) + " credits",
		"Planet bases: 5 planets with level 2 citadels, held 7 days",
		"Area of control: fighters in 30% of sectors, at least 100 in each, held 3 days", "/play"} {
		if !strings.Contains(body, w) {
			t.Errorf("game page lacks %q", w)
		}
	}
	if strings.Contains(body, "Most experience") {
		t.Error("game page shows a win that is off")
	}
}

// Once the game is over its page says how it ended and offers no Play;
// What happened carries the bulletins in the Daily Log.
func TestGameOverPages(t *testing.T) {
	st := newSite(t)
	b := st.browser(t)
	st.signInByEmail(t, b, uniqueEmail(), uniqueHandle())
	f := newGameForm("Over " + uniqueHandle())
	f.Set("length", "7")
	f.Set("win_time", "1")
	f.Set("targets_for", "7:250")
	f.Set("win_money", "1")
	f.Set("amount_money", "1000")
	f.Set("hold_money", "0")
	_, loc, _ := b.post("/games", f)
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	ctx := context.Background()
	pool := st.svc.Pool
	for _, q := range []string{
		`INSERT INTO game_bulletins (universe_id, kind, text) VALUES ($1, 'warn', 'Galactic Bank auditors report Zed''s fortune nearing 1,000 credits.')`,
		`INSERT INTO game_bulletins (universe_id, kind, text) VALUES ($1, 'won', 'Zed wins by Most money: 1,000 credits.')`,
		`INSERT INTO game_results (universe_id, win, how, text) VALUES ($1, 'money', 'won', 'Zed wins by Most money: 1,000 credits.')`,
		`UPDATE universes SET ended_at = now() WHERE id = $1`,
	} {
		if _, err := pool.Exec(ctx, q, id); err != nil {
			t.Fatal(err)
		}
	}
	_, _, body := b.get(loc)
	if !strings.Contains(body, "Zed wins by Most money") || strings.Contains(body, loc+"/play\"") {
		t.Error("game page doesn't show the end, or still offers Play")
	}
	_, _, body = b.get(loc + "/happened")
	if !strings.Contains(body, `class="bulletin"`) || !strings.Contains(body, "Zed&#39;s fortune nearing") {
		t.Error("What happened lacks the bulletins")
	}
	if strings.Contains(body, "sector") {
		t.Error("a bulletin says where")
	}
}

// A player sees how a game is won before joining: on the invite page,
// and in Browse games.
func TestWinsShownBeforeJoining(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())
	f := newGameForm("Shown " + uniqueHandle())
	f.Set("visibility", "public")
	f.Set("length", "30")
	f.Set("win_time", "1")
	f.Set("targets_for", "30:250")
	f.Set("win_bases", "1")
	f.Set("amount_bases", "3")
	f.Set("level_bases", "4")
	f.Set("hold_bases", "2")
	f.Set("win_area", "1")
	f.Set("amount_area", "75")
	f.Set("fighters_area", "50")
	f.Set("hold_area", "2")
	code, loc, _ := owner.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	st.waitReady(t, strings.TrimPrefix(loc, "/games/"))
	owner.post(loc+"/invite", nil)
	_, _, body := owner.get(loc + "/edit")
	link := inviteRE.FindString(body)

	friend := st.browser(t)
	st.signInByEmail(t, friend, uniqueEmail(), uniqueHandle())
	code, _, body = friend.get(link)
	if code != http.StatusOK {
		t.Fatalf("invite: %d", code)
	}
	for _, w := range []string{"To win", "Day 1 of 30.", "Planet bases: 3 planets with level 4 citadels, held 2 days",
		"Area of control: fighters in 75% of sectors, at least 50 in each, held 2 days"} {
		if !strings.Contains(body, w) {
			t.Errorf("invite lacks %q", w)
		}
	}
	if strings.Contains(body, "Most experience") {
		t.Error("the invite shows a win that is off")
	}
	_, _, body = friend.get("/browse")
	if !strings.Contains(body, "To win in 30 days played: Time · Planet bases · Area of control") {
		t.Error("Browse lacks the wins line")
	}
}
