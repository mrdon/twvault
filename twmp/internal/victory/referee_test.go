package victory_test

import (
	"context"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/turns"
	"github.com/mrdon/twvault/twmp/internal/users"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

type game struct {
	t    *testing.T
	pool *pgxpool.Pool
	ref  *victory.Referee
	id   string
	h    map[string]string // handles by user ID
}

// newGame makes a game with rules and n players, each with a handle.
func newGame(t *testing.T, rules victory.Rules, n int) (*game, []string) {
	t.Helper()
	ctx := context.Background()
	pool := testdb.Open(t)
	var ids []string
	handles := map[string]string{}
	for range n {
		u, err := users.Create(ctx, pool, "ref-"+testdb.Unique()+"@example.com", "", "")
		if err != nil {
			t.Fatal(err)
		}
		h := "R" + testdb.Unique()
		if _, err := users.SetHandle(ctx, pool, u.ID, h); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, u.ID)
		handles[u.ID] = h
	}
	g := &game{t: t, pool: pool, ref: &victory.Referee{Pool: pool}, h: handles}
	if err := pool.QueryRow(ctx, `INSERT INTO universes (name, owner_id, created_by, status, victory)
		VALUES ('Referee test', $1, $1, 'ready', $2) RETURNING id::text`,
		ids[0], rules).Scan(&g.id); err != nil {
		t.Fatal(err)
	}
	for i, id := range ids {
		role := "player"
		if i == 0 {
			role = "owner"
		}
		// Joined a second apart: the order breaks a dead heat.
		if _, err := pool.Exec(ctx, `INSERT INTO universe_members (universe_id, user_id, role, joined_at)
			VALUES ($1, $2, $3, now() + make_interval(secs => $4))`, g.id, id, role, i); err != nil {
			t.Fatal(err)
		}
	}
	return g, ids
}

// count judges a census taken at at, in actor's turn. traders are the
// census's players: by handle, what they have.
func (g *game) count(actor string, at time.Time, traders map[string]trader) {
	g.t.Helper()
	c := &census.Census{}
	i := 2
	for _, h := range slices.Sorted(maps.Keys(traders)) {
		tr := traders[h]
		c.Players = append(c.Players, census.Player{Index: i, Name: h, BBSName: h, Credits: tr.credits,
			Bank: tr.bank, Experience: tr.exp})
		for n, lv := range tr.citadels {
			c.Planets = append(c.Planets, census.Planet{Number: n, Owner: census.Owner{Player: i}, Citadel: lv})
		}
		for s, n := range tr.fighters {
			c.Fighters = append(c.Fighters, census.Fighters{Sector: s, Count: n, Owner: census.Owner{Player: i}})
		}
		i++
	}
	if err := g.ref.Counted(context.Background(), victory.Count{UniverseID: g.id, UserID: actor, Census: c, At: at}); err != nil {
		g.t.Fatal(err)
	}
}

// trader is a trader's records in a census.
type trader struct {
	credits, bank, exp int64
	citadels           map[int]int // planet number: citadel level
	fighters           map[int]int // sector: fighters
}

func (g *game) bulletins() []victory.Told {
	g.t.Helper()
	bs, err := victory.Bulletins(context.Background(), g.pool, g.id, 50)
	if err != nil {
		g.t.Fatal(err)
	}
	return bs
}

// ended says the game has a result: won or settled, waiting for its
// owner's choice (or ended by it).
func (g *game) ended() bool {
	g.t.Helper()
	var ended bool
	if err := g.pool.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM game_results WHERE universe_id = $1)`,
		g.id).Scan(&ended); err != nil {
		g.t.Fatal(err)
	}
	return ended
}

// closed says the game is over for good: its owner ended it.
func (g *game) closed() bool {
	g.t.Helper()
	var ended bool
	if err := g.pool.QueryRow(context.Background(), `SELECT ended_at IS NOT NULL FROM universes WHERE id = $1`,
		g.id).Scan(&ended); err != nil {
		g.t.Fatal(err)
	}
	return ended
}

func (g *game) share(user string, w victory.Win) float64 {
	g.t.Helper()
	var s float64
	if err := g.pool.QueryRow(context.Background(), `SELECT share FROM victory_progress
		WHERE universe_id = $1 AND user_id = $2 AND win = $3`, g.id, user, string(w)).Scan(&s); err != nil {
		g.t.Fatal(err)
	}
	return s
}

var t0 = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func money(target int64) victory.Rules {
	return victory.Rules{Days: 30, Targets: []victory.Target{{Win: victory.Money, Amount: target}}}
}

// Money at each census (credits aboard, the bank and treasuries)
// reaches the target: the game ends with a result, the win is told
// once, and no new turn may start.
func TestOutrightWinEndsTheGame(t *testing.T) {
	g, p := newGame(t, money(1_000_000), 2)
	a := g.h[p[0]]
	g.count(p[0], t0, map[string]trader{a: {credits: 400_000}})
	if g.ended() || len(g.bulletins()) != 0 {
		t.Fatal("ended or told at 40%")
	}
	g.count(p[0], t0.AddDate(0, 0, 1), map[string]trader{a: {credits: 500_000, bank: 300_000}})
	bs := g.bulletins()
	if len(bs) != 1 || bs[0].Kind != victory.Warn || !strings.Contains(bs[0].Text, a) {
		t.Fatalf("at 80%%: %+v", bs)
	}
	// Another census above the line tells nobody again.
	g.count(p[1], t0.AddDate(0, 0, 1), map[string]trader{a: {credits: 550_000, bank: 300_000}})
	if len(g.bulletins()) != 1 {
		t.Fatalf("warned twice: %+v", g.bulletins())
	}
	// Taken in the other player's turn: a census judges everyone.
	g.count(p[1], t0.AddDate(0, 0, 2), map[string]trader{a: {credits: 500_000, bank: 300_000, citadels: map[int]int{3: 1}}})
	g.count(p[1], t0.AddDate(0, 0, 2), map[string]trader{a: {credits: 800_000, bank: 300_000}})
	if !g.ended() {
		t.Fatal("not ended at the target")
	}
	bs = g.bulletins()
	if bs[0].Kind != victory.Won || !strings.Contains(bs[0].Text, a+" wins by Most money") {
		t.Errorf("win bulletin = %+v", bs[0])
	}
	res, err := victory.GameResult(context.Background(), g.pool, g.id)
	if err != nil || res == nil || res.How != "won" || res.Win != string(victory.Money) || res.Winner != a {
		t.Fatalf("result = %+v %v", res, err)
	}
	// The result waits for the owner's choice: nobody may call, and the
	// game isn't closed yet.
	if g.closed() || !res.Awaiting() {
		t.Fatalf("closed %v, awaiting %v", g.closed(), res.Awaiting())
	}
	for _, who := range p {
		if _, err := (&turns.Service{Pool: g.pool}).OpenTurn(context.Background(), g.id, who); err != turns.ErrAwaitingChoice {
			t.Errorf("open while undecided: %v", err)
		}
	}
	// Ending it closes it to new turns.
	if err := victory.Choose(context.Background(), g.pool, g.id, p[0], victory.End); err != nil {
		t.Fatal(err)
	}
	if err := victory.Choose(context.Background(), g.pool, g.id, p[0], victory.Keep); err != victory.ErrNoChoice {
		t.Errorf("chose twice: %v", err)
	}
	if _, err := (&turns.Service{Pool: g.pool}).OpenTurn(context.Background(), g.id, p[1]); err != turns.ErrGameOver {
		t.Errorf("open after the end: %v", err)
	}
	bs = g.bulletins()
	if bs[0].Kind != "choice" || !g.closed() {
		t.Errorf("end not told: %+v", bs[0])
	}
	// A census after the end judges nothing.
	g.count(p[1], t0.AddDate(0, 0, 2), map[string]trader{g.h[p[1]]: {credits: 5_000_000}})
	if n := len(g.bulletins()); n != len(bs) {
		t.Errorf("told %d after the end, want %d", n, len(bs))
	}
}

// Keep playing: the result stands, calls go on, the referee measures
// on, and a later win is told once and awards nothing.
func TestKeepPlaying(t *testing.T) {
	g, p := newGame(t, money(1_000_000), 2)
	a, b := g.h[p[0]], g.h[p[1]]
	ctx := context.Background()
	g.count(p[0], t0, map[string]trader{a: {credits: 1_200_000}, b: {credits: 10_000}})
	if err := victory.Choose(ctx, g.pool, g.id, p[0], "maybe"); err != victory.ErrBadChoice {
		t.Errorf("bad choice: %v", err)
	}
	if err := victory.Choose(ctx, g.pool, g.id, p[0], victory.Keep); err != nil {
		t.Fatal(err)
	}
	res, _ := victory.GameResult(ctx, g.pool, g.id)
	if res == nil || !res.Kept() || res.Awaiting() || g.closed() {
		t.Fatalf("result after keep = %+v", res)
	}
	if _, err := (&turns.Service{Pool: g.pool}).OpenTurn(ctx, g.id, p[1]); err == turns.ErrGameOver || err == turns.ErrAwaitingChoice {
		t.Errorf("open after keep: %v", err)
	}
	n := len(g.bulletins())
	for i := range 2 {
		g.count(p[1], t0.AddDate(0, 0, 1+i), map[string]trader{a: {credits: 1_300_000}, b: {credits: 2_000_000}})
	}
	bs := g.bulletins()
	if len(bs) != n+1 || bs[0].Kind != victory.AlsoWonKind || !strings.Contains(bs[0].Text, b+" also meets") {
		t.Fatalf("after keep: %d bulletins, newest %+v", len(bs)-n, bs[0])
	}
	if res2, _ := victory.GameResult(ctx, g.pool, g.id); res2.Winner != a || res2.Choice != victory.Keep {
		t.Errorf("result changed: %+v", res2)
	}
	if g.share(p[1], victory.Money) != 2 {
		t.Errorf("not measured after keep")
	}
}

// The endings' facts are kept with the result: everyone, the winner
// first.
func TestResultKeepsEndingFacts(t *testing.T) {
	g, p := newGame(t, money(1_000_000), 2)
	g.addRival(0, "Krell")
	a, b := g.h[p[0]], g.h[p[1]]
	g.count(p[1], t0, map[string]trader{a: {credits: 1_100_000, exp: 300}, b: {credits: 400_000},
		"Krell": {credits: 700_000}})
	f, ok, err := victory.Facts(context.Background(), g.pool, g.id)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if f.Winner != a || f.How != "won" || f.Target.Win != "money" || f.Day != 1 || f.Days != 30 {
		t.Errorf("facts = %+v", f)
	}
	var names []string
	for _, tr := range f.Traders {
		names = append(names, tr.Name)
	}
	if !slices.Equal(names, []string{a, "Krell", b}) {
		t.Errorf("order = %v", names)
	}
	if w := f.Traders[0]; w.Pct != 100 || w.Experience != 300 || w.Credits != 1_100_000 || w.Rank == "" {
		t.Errorf("winner = %+v", w)
	}
	if k := f.Traders[1]; !k.Rival || k.Pct != 70 || k.WinLabel != "Most money" {
		t.Errorf("rival = %+v", k)
	}
}

// Alice holds two level 2 bases; Bob claims one in his turn. The census
// at the end of Bob's turn breaks Alice's run, so retaking it later
// starts the days again. A corporation's planet is no trader's.
func TestCapturedPlanetStopsCounting(t *testing.T) {
	rules := victory.Rules{Days: 30, Targets: []victory.Target{{Win: victory.Bases, Amount: 2, Level: 2, Hold: 2}}}
	g, p := newGame(t, rules, 2)
	alice, bob := g.h[p[0]], g.h[p[1]]
	both := map[string]trader{alice: {citadels: map[int]int{3: 2, 4: 2}}, bob: {}}
	g.count(p[0], t0, both)
	if s := g.share(p[0], victory.Bases); s != 1 {
		t.Fatalf("alice's share = %v", s)
	}
	if bs := g.bulletins(); len(bs) != 1 || bs[0].Kind != victory.Complete {
		t.Fatalf("bulletins = %+v", bs)
	}
	g.count(p[1], t0.AddDate(0, 0, 1), map[string]trader{alice: {citadels: map[int]int{3: 2}}, bob: {citadels: map[int]int{4: 2}}})
	if s := g.share(p[0], victory.Bases); s != 0.5 {
		t.Errorf("alice's share after the capture = %v", s)
	}
	g.count(p[0], t0.AddDate(0, 0, 2), both)
	if g.ended() {
		t.Fatal("won with a planet she didn't hold")
	}
	g.count(p[0], t0.AddDate(0, 0, 4), both)
	if !g.ended() {
		t.Error("held two days from the retake and not won")
	}
}

// Area of control on a census of a captured game (census testdata):
// Zed's personal fighters guard 21, 22 and 23, with 60, 61 and 62; his
// corporation's 65 in 26 don't count. Krell's personal 64 in 25 count,
// his corporation's 63 in 24 don't.
func TestAreaFromCapturedCensus(t *testing.T) {
	f, err := os.Open("../../../internal/tw103d/census/testdata/TWDATA.DAT.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	bank, _ := os.ReadFile("../../../internal/tw103d/census/testdata/GALABANK.DAT")
	c, err := census.ReadGzip(f, bank)
	if err != nil {
		t.Fatal(err)
	}
	zed, _ := c.Player("Zed Owner")
	krell, _ := c.Player("Krell Raider")
	for _, k := range []struct {
		p    census.Player
		each int
		want int64
	}{{zed, 50, 3}, {zed, 61, 2}, {zed, 63, 0}, {krell, 50, 1}, {krell, 65, 0}} {
		if got := victory.StandingOf(c, k.p).Guarded(k.each); got != k.want {
			t.Errorf("%s, %d each: %d sectors, want %d", k.p.Name, k.each, got, k.want)
		}
	}
	// Money: credits, the bank, and Zed Home's treasury; Krell's corp
	// planet and empty one add nothing.
	if w := victory.StandingOf(c, zed).Wealth(); w != 2_830_806+50_000+70_000 {
		t.Errorf("zed's wealth = %d", w)
	}
	if s := victory.StandingOf(c, zed); len(s.Citadels) != 1 || s.Citadels[0] != 2 || s.Experience != 25 {
		t.Errorf("zed = %+v", s)
	}
	if s := victory.StandingOf(c, krell); len(s.Citadels) != 1 || s.Wealth() != 4_438_889+11_111 {
		t.Errorf("krell = %+v", s)
	}
}

// Area of control held: 1% of the galaxy is 10 sectors. The warning
// past three quarters of them, met (held for two days), broken by a
// census that falls short, met again, held, won.
func TestAreaOfControl(t *testing.T) {
	rules := victory.Rules{Days: 30, Targets: []victory.Target{{Win: victory.Area, Amount: 1, Fighters: 50, Hold: 2}}}
	g, p := newGame(t, rules, 2)
	zed := g.h[p[0]]
	guard := func(n, each int) map[string]trader {
		f := map[int]int{}
		for s := range n {
			f[100+s] = each
		}
		f[999] = 10 // too few to count
		return map[string]trader{zed: {fighters: f}}
	}
	g.count(p[0], t0, guard(8, 50))
	bs := g.bulletins()
	if len(bs) != 1 || bs[0].Kind != victory.Warn || !strings.Contains(bs[0].Text, "spreading across much of the galaxy") {
		t.Fatalf("at 80%%: %+v", bs)
	}
	g.count(p[0], t0.AddDate(0, 0, 1), guard(10, 50))
	if bs := g.bulletins(); len(bs) != 2 || bs[0].Kind != victory.Complete || !strings.Contains(bs[0].Text, "If they hold 2 days") {
		t.Fatalf("met: %+v", bs)
	}
	g.count(p[1], t0.AddDate(0, 0, 2), guard(10, 49)) // shot down to 49 a sector
	g.count(p[0], t0.AddDate(0, 0, 3), guard(10, 50))
	if g.ended() {
		t.Fatal("won across a census that fell short")
	}
	g.count(p[0], t0.AddDate(0, 0, 5), guard(12, 60))
	if !g.ended() {
		t.Fatal("held two days and not won")
	}
	if res, _ := victory.GameResult(context.Background(), g.pool, g.id); res == nil || res.Win != string(victory.Area) ||
		!strings.Contains(res.Text, "fighters in 1% of sectors, at least 50 in each, held 2 days") {
		t.Errorf("result = %+v", res)
	}
	for _, b := range g.bulletins() {
		if strings.Contains(b.Text, "sector 1") || strings.Contains(b.Text, "999") {
			t.Errorf("a bulletin says where: %q", b.Text)
		}
	}
}

// On the end date the Time win goes to the highest score at the last
// census; a dead heat goes to the most money.
func TestSettleOnEndDate(t *testing.T) {
	rules := victory.Rules{Days: 30, Targets: []victory.Target{
		{Win: victory.Money, Amount: 1_000_000}, {Win: victory.Experience, Amount: 10_000}}}
	g, p := newGame(t, rules, 3)
	g.count(p[0], t0, map[string]trader{
		g.h[p[0]]: {credits: 600_000},            // score 60
		g.h[p[1]]: {credits: 100_000, exp: 5000}, // score 60 too, less money
		g.h[p[2]]: {credits: 50_000, exp: 900}})  // 9% of the way to experience: 14
	ctx := context.Background()
	if n, err := g.ref.Settle(ctx, t0); err != nil || n != 0 {
		t.Fatalf("settled before the end: %d %v", n, err)
	}
	// It has played its length; its last day ends 30 days on.
	if _, err := g.pool.Exec(ctx, `UPDATE universes SET days_played = (victory->>'days')::int,
			last_day = current_date, last_day_ends = $2 WHERE id = $1`, g.id, t0.AddDate(0, 0, 30)); err != nil {
		t.Fatal(err)
	}
	if _, err := g.ref.Settle(ctx, t0.AddDate(0, 0, 30)); err != nil {
		t.Fatal(err)
	}
	res, err := victory.GameResult(ctx, g.pool, g.id)
	if err != nil || res == nil || res.How != "won" || res.Win != string(victory.Time) {
		t.Fatalf("result = %+v %v", res, err)
	}
	var winner string
	g.pool.QueryRow(ctx, `SELECT winner_id::text FROM game_results WHERE universe_id = $1`, g.id).Scan(&winner)
	if winner != p[0] {
		t.Errorf("winner = %s, want the richer of the two at 60", winner)
	}
	if !g.ended() || g.closed() || !res.Awaiting() || res.Text != g.h[p[0]]+" wins by Time: the highest score, 60." {
		t.Errorf("ended %v, text %q", g.ended(), res.Text)
	}
	if n, _ := g.ref.Settle(ctx, t0.AddDate(0, 0, 31)); n != 0 {
		t.Errorf("settled twice")
	}
}

// One bulletin per crossing: up past 75%, down below half, up again.
func TestOneBulletinPerCrossing(t *testing.T) {
	g, p := newGame(t, money(1_000_000), 1)
	for i, c := range []int64{800_000, 900_000, 700_000, 400_000, 760_000, 770_000} {
		g.count(p[0], t0.AddDate(0, 0, i), map[string]trader{g.h[p[0]]: {credits: c}})
	}
	if bs := g.bulletins(); len(bs) != 2 {
		t.Errorf("bulletins = %+v, want 2", bs)
	}
}

// A game without rules has nothing to judge; a member with no trader in
// the census isn't judged.
func TestNoRulesNoJudging(t *testing.T) {
	g, p := newGame(t, money(1), 2)
	g.count(p[0], t0, map[string]trader{"Somebody Else": {credits: 5}})
	if g.ended() || len(g.bulletins()) != 0 {
		t.Error("judged a member with no trader")
	}
	if _, err := g.pool.Exec(context.Background(), `UPDATE universes SET victory = NULL WHERE id = $1`, g.id); err != nil {
		t.Fatal(err)
	}
	g.count(p[0], t0, map[string]trader{g.h[p[0]]: {credits: 5}})
	if g.ended() || len(g.bulletins()) != 0 {
		t.Error("judged a game without rules")
	}
}

// A trader buying experience is told of in What happened, once a day,
// and the bulletin says nothing of where.
func TestSurgeBulletin(t *testing.T) {
	g, p := newGame(t, victory.Defaults(30, 250), 2)
	zed, bob := g.h[p[0]], g.h[p[1]]
	g.count(p[0], t0, map[string]trader{zed: {exp: 2_000}, bob: {exp: 1_000}})
	g.count(p[0], t0.Add(time.Hour), map[string]trader{zed: {exp: 5_500}, bob: {exp: 1_100}})
	g.count(p[1], t0.Add(2*time.Hour), map[string]trader{zed: {exp: 9_000}, bob: {exp: 1_200}})
	bs := g.bulletins()
	if len(bs) != 1 || bs[0].Kind != victory.Surge || bs[0].Text != "Federation records show "+zed+"'s experience soaring." {
		t.Fatalf("bulletins = %+v", bs)
	}
	g.count(p[0], t0.AddDate(0, 0, 1), map[string]trader{zed: {exp: 12_500}, bob: {exp: 1_300}})
	if bs := g.bulletins(); len(bs) != 2 || bs[0].Kind != victory.Surge {
		t.Errorf("the next day: %+v", bs)
	}
}

// A hold counts the game's days: a fast forward moves the game's
// calendar (its day offset) a day on without a night passing on the
// host's, and that day counts toward the hold.
func TestHoldCountsFastForwards(t *testing.T) {
	rules := victory.Rules{Days: 30, Targets: []victory.Target{{Win: victory.Experience, Amount: 30_000, Hold: 1}}}
	g, ids := newGame(t, rules, 1)
	h := g.h[ids[0]]
	now := time.Date(2026, 12, 17, 4, 15, 0, 0, time.UTC)
	g.count(ids[0], now, map[string]trader{h: {exp: 31_000}})
	if g.ended() {
		t.Fatal("won before holding a day")
	}
	// Fast forward: the same host day, the game's next.
	if _, err := g.pool.Exec(context.Background(), `UPDATE universes SET day_offset = day_offset + 1 WHERE id = $1`, g.id); err != nil {
		t.Fatal(err)
	}
	g.count(ids[0], now.Add(10*time.Minute), map[string]trader{h: {exp: 32_000}})
	if !g.ended() {
		t.Error("a day held through a fast forward didn't win")
	}
}
