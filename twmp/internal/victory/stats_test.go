package victory_test

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/saves"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// statsGame is a game with two players and a rival, saved as each test
// needs.
type statsGame struct {
	*game
	a, b, rival string // trader names
	ids         []string
}

func newStatsGame(t *testing.T) *statsGame {
	t.Helper()
	return newStatsGameWith(t, money(1_000_000_000))
}

// newStatsGameWith is a statsGame ruled by rules.
func newStatsGameWith(t *testing.T, rules victory.Rules) *statsGame {
	t.Helper()
	g, ids := newGame(t, rules, 2)
	sg := &statsGame{game: g, a: g.h[ids[0]], b: g.h[ids[1]], rival: "Rimmer" + ids[0][:4], ids: ids}
	for _, id := range ids {
		sg.exec(`UPDATE universe_members SET trader_name = $2 WHERE universe_id = $1 AND user_id = $3`, g.h[id], id)
	}
	sg.exec(`INSERT INTO universe_rivals (universe_id, slot, name, preset) VALUES ($1, 0, $2, 'trader')`, sg.rival)
	sg.exec(`UPDATE universes SET initial_blob = 'universes/' || id || '/initial.zip' WHERE id = $1`)
	if err := saves.Record(context.Background(), g.pool, saves.Saved{UniverseID: g.id,
		Key: "universes/" + g.id + "/initial.zip", Kind: saves.Bang}); err != nil {
		t.Fatal(err)
	}
	return sg
}

func (g *statsGame) exec(q string, args ...any) {
	g.t.Helper()
	if _, err := g.pool.Exec(context.Background(), q, append([]any{g.id}, args...)...); err != nil {
		g.t.Fatalf("%s: %v", q, err)
	}
}

func (g *statsGame) key(seq int) string { return fmt.Sprintf("universes/%s/snap-%06d.zip", g.id, seq) }

// save makes save seq the game's latest, as a call's save does.
func (g *statsGame) save(seq int) {
	g.t.Helper()
	g.exec(`UPDATE universes SET latest_blob = $2, snapshot_seq = $3 WHERE id = $1`, g.key(seq), seq)
	if err := saves.Record(context.Background(), g.pool, saves.Saved{UniverseID: g.id, Key: g.key(seq),
		Kind: saves.Call, UserID: g.ids[0]}); err != nil {
		g.t.Fatal(err)
	}
}

// census is a census on game date day: a has exp, planets (number:
// citadel) and fighters (sector: count); b and the rival trail.
func (g *statsGame) census(day int, exp int64, planets, fighters map[int]int) (*census.Census, []census.Record) {
	c := &census.Census{Day: day, Players: []census.Player{
		{Index: 2, Name: g.a, BBSName: g.a, Credits: 1000, Bank: 500, Experience: exp},
		{Index: 3, Name: g.b, BBSName: g.b, Credits: 10},
		{Index: 4, Name: g.rival, BBSName: g.rival, Experience: exp / 2},
	}}
	for n, lv := range planets {
		c.Planets = append(c.Planets, census.Planet{Number: n, Sector: n * 10, Owner: census.Owner{Player: 2},
			Citadel: lv, Treasury: 100})
	}
	for s, n := range fighters {
		c.Fighters = append(c.Fighters, census.Fighters{Sector: s, Count: n, Owner: census.Owner{Player: 2}})
	}
	// In sector order, as the files hold them.
	slices.SortFunc(c.Fighters, func(x, y census.Fighters) int { return x.Sector - y.Sector })
	c.Fighters = append(c.Fighters, census.Fighters{Sector: 999, Count: 5, Owner: census.Owner{Player: 4}},
		census.Fighters{Sector: 998, Count: 5, Owner: census.Owner{Corp: 1}})
	return c, []census.Record{{Index: 2, Alignment: 100}, {Index: 3, Alignment: -50}, {Index: 4}}
}

func (g *statsGame) counted(c *census.Census, recs []census.Record) {
	g.t.Helper()
	if err := g.ref.Counted(context.Background(), victory.Count{UniverseID: g.id, UserID: g.ids[0], Census: c,
		Records: recs, At: t0}); err != nil {
		g.t.Fatal(err)
	}
}

func (g *statsGame) stats() *victory.Stats {
	g.t.Helper()
	st, err := victory.StatsOf(context.Background(), g.pool, g.id, &victory.Rules{Days: 30}, nil)
	if err != nil {
		g.t.Fatal(err)
	}
	return st
}

func series(st *victory.Stats, key string) [][]int64 {
	for _, c := range st.Charts {
		if c.Key == key {
			return c.Values
		}
	}
	return nil
}

// Every census the referee takes is kept, every trader's numbers,
// players and rivals, at the save it was taken at.
func TestHistoryAtEveryCensus(t *testing.T) {
	g := newStatsGame(t)
	g.save(1)
	g.counted(g.census(100, 50, map[int]int{3: 2}, map[int]int{21: 60, 22: 1}))
	g.counted(g.census(100, 60, nil, nil)) // the night's and the call's: two in one save
	g.save(2)
	g.counted(g.census(101, 70, nil, nil))
	var seqs []int
	rows, err := g.pool.Query(context.Background(), `SELECT seq FROM census_history WHERE universe_id = $1 ORDER BY id`, g.id)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s int
		rows.Scan(&s)
		seqs = append(seqs, s)
	}
	if !reflect.DeepEqual(seqs, []int{1, 1, 2}) {
		t.Fatalf("history at saves %v", seqs)
	}
	var traders, terr string
	if err := g.pool.QueryRow(context.Background(), `SELECT traders::text, territory::text FROM census_history
		WHERE universe_id = $1 ORDER BY id LIMIT 1`, g.id).Scan(&traders, &terr); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"name": "` + g.rival + `"`, `"exp": 50`, `"align": 100`, `"worth": 1600`,
		`"figs": 61`, `"held": 2`, `"planets": [[3, 30, 2]]`, `"align": -50`} {
		if !strings.Contains(traders, want) {
			t.Errorf("traders lack %s: %s", want, traders)
		}
	}
	// Corporate fighters are nobody's.
	if terr != "[[21, 2], [22, 2], [999, 4]]" {
		t.Errorf("territory %s", terr)
	}
	// A game that is over still keeps its censuses, should play go on.
	g.exec(`UPDATE universes SET ended_at = now() WHERE id = $1`)
	g.counted(g.census(102, 80, nil, nil))
	var n int
	g.pool.QueryRow(context.Background(), `SELECT count(*) FROM census_history WHERE universe_id = $1`, g.id).Scan(&n)
	if n != 4 {
		t.Errorf("%d rows after the end", n)
	}
}

// The stats: a day a game date, its last census; counts carried from
// census to census; kills from who destroyed whom; the end day marked.
func TestStatsByDay(t *testing.T) {
	g := newStatsGame(t)
	g.save(1)
	g.counted(g.census(100, 50, map[int]int{3: 0}, map[int]int{21: 60}))
	g.counted(g.census(100, 60, map[int]int{3: 1}, map[int]int{21: 60}))
	g.save(2)
	c, recs := g.census(101, 90, map[int]int{3: 2, 4: 0}, map[int]int{21: 60, 22: 50})
	recs[1].BlownUp, recs[1].KilledBy = 1, 2 // a destroyed b
	g.counted(c, recs)
	g.exec(`INSERT INTO game_results (universe_id, winner_id, win, how, text) VALUES ($1, $2, 'money', 'won', 'won')`, g.ids[0])
	res, err := victory.GameResult(context.Background(), g.pool, g.id)
	if err != nil {
		t.Fatal(err)
	}
	g.save(3)
	c, recs = g.census(102, 95, map[int]int{4: 0}, nil) // after the win: play went on
	recs[1].BlownUp = 1
	g.counted(c, recs)
	rules := money(1_000_000_000)
	st, err := victory.StatsOf(context.Background(), g.pool, g.id, &rules, res)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, tr := range st.Traders {
		names = append(names, tr.Name)
	}
	// Players as they joined, then the rival, each its own colour.
	if !reflect.DeepEqual(names, []string{g.a, g.b, g.rival}) || !st.Traders[2].Rival ||
		st.Traders[0].Colour != victory.TraderColour(0) || st.Traders[1].Colour == st.Traders[0].Colour {
		t.Errorf("traders %+v", st.Traders)
	}
	if st.Days != 30 || st.Last != 3 || st.EndDay != 2 || st.EndLabel != g.a+" wins, day 2" {
		t.Errorf("days %d last %d end %d %q", st.Days, st.Last, st.EndDay, st.EndLabel)
	}
	for key, want := range map[string][][]int64{
		"experience": {{60, 90, 95}, {0, 0, 0}, {30, 45, 47}},
		"alignment":  {{100, 100, 100}, {-50, -50, -50}, {0, 0, 0}},
		"sectors":    {{1, 2, 0}, {0, 0, 0}, {1, 1, 1}},
		"planets":    {{1, 2, 1}, {0, 0, 0}, {0, 0, 0}},
		"citadels":   {{1, 1, 0}, {0, 0, 0}, {0, 0, 0}},
		"created":    {{1, 2, 2}, {0, 0, 0}, {0, 0, 0}},
		"kills":      {{0, 1, 1}, {0, 0, 0}, {0, 0, 0}},
		"deaths":     {{0, 0, 0}, {0, 1, 1}, {0, 0, 0}},
	} {
		if got := series(st, key); !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
	if !reflect.DeepEqual(st.Owners, [][]int{{21, 0, 999, 2}, {21, 0, 22, 0, 999, 2}, {999, 2}}) {
		t.Errorf("owners %v", st.Owners)
	}
	// The money chart tells of the money win; the citadels at the end.
	for _, c := range st.Charts {
		if c.Key == "worth" && !strings.Contains(c.Hint, "Most money: ") {
			t.Errorf("worth hint %q", c.Hint)
		}
	}
	// The page's JSON.
	j, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	var shape map[string]any
	json.Unmarshal(j, &shape)
	for _, k := range []string{"days", "last", "end_day", "end_label", "traders", "charts", "owners"} {
		if _, ok := shape[k]; !ok {
			t.Errorf("JSON lacks %s: %s", k, j)
		}
	}
	if !strings.Contains(string(j), `{"name":"`+g.rival+`","color":"#c49010","rival":true}`) ||
		!strings.Contains(string(j), `"key":"kills","title":"Ships destroyed"`) {
		t.Errorf("JSON %s", j)
	}
}

// Loading a save leaves out the censuses of the saves it undid; loading
// a later save back brings them back.
func TestStatsFollowLoads(t *testing.T) {
	g := newStatsGame(t)
	ctx := context.Background()
	for i, seq := range []int{1, 2, 3} {
		g.save(seq)
		g.counted(g.census(100+i, int64(10*(i+1)), nil, nil))
	}
	// As turns loads a save: a copy of it becomes the latest, naming it.
	st := &saves.Store{Pool: g.pool}
	if err := st.Load(ctx, saves.Loading{UniverseID: g.id, Seq: 1, ActorID: g.ids[0], Key: g.key(4)}); err != nil {
		t.Fatal(err)
	}
	g.exec(`UPDATE universes SET snapshot_seq = 4 WHERE id = $1`)
	if got := series(g.stats(), "experience")[0]; !reflect.DeepEqual(got, []int64{10}) {
		t.Fatalf("after loading save 1: %v", got)
	}
	// Play goes on from save 1, on a new date.
	g.save(5)
	g.counted(g.census(105, 99, nil, nil))
	if got := series(g.stats(), "experience")[0]; !reflect.DeepEqual(got, []int64{10, 99}) {
		t.Errorf("played on: %v", got)
	}
	// Loading save 3 back brings its days back.
	if err := st.Load(ctx, saves.Loading{UniverseID: g.id, Seq: 3, ActorID: g.ids[0], Key: g.key(6)}); err != nil {
		t.Fatal(err)
	}
	if got := series(g.stats(), "experience")[0]; !reflect.DeepEqual(got, []int64{10, 20, 30}) {
		t.Errorf("back to save 3: %v", got)
	}
}

// zipped is a save holding a data file of game date day.
func zipped(t *testing.T, data []byte, day int) []byte {
	t.Helper()
	d := bytes.Clone(data)
	binary.LittleEndian.PutUint16(d[230:], uint16(day)) // the game record's day (twdata.Game.Day)
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, _ := zw.Create(census.DataFile)
	w.Write(d)
	zw.Close()
	return b.Bytes()
}

// A game from before the history: its days are read from its saves, the
// last of each date, once; the map from the latest.
func TestStatsBackfill(t *testing.T) {
	g := newStatsGame(t)
	ctx := context.Background()
	f, err := os.Open(filepath.Join("..", "..", "..", "internal", "tw103d", "census", "testdata", census.DataFile+".gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, _ := gzip.NewReader(f)
	data, _ := io.ReadAll(z)
	blobs := blob.FS{Dir: t.TempDir()}
	// Saves 1-2 on date 200 (2 the day's last), 3 on 201: the first two
	// from before saves were recorded (blobs alone). Save 4 is on 202
	// and has its census already.
	for seq, day := range map[int]int{1: 200, 2: 200, 3: 201, 4: 202} {
		if err := blobs.Put(ctx, g.key(seq), bytes.NewReader(zipped(t, data, day))); err != nil {
			t.Fatal(err)
		}
	}
	g.save(3)
	g.save(4)
	g.counted(g.census(202, 5, nil, nil))
	if err := victory.ReadyStats(ctx, g.pool, blobs, g.id); err != nil {
		t.Fatal(err)
	}
	var rows []string
	r, _ := g.pool.Query(ctx, `SELECT seq || ':' || game_date || ':' || backfilled FROM census_history
		WHERE universe_id = $1 ORDER BY game_date`, g.id)
	for r.Next() {
		var s string
		r.Scan(&s)
		rows = append(rows, s)
	}
	if !reflect.DeepEqual(rows, []string{"2:200:true", "3:201:true", "4:202:false"}) {
		t.Errorf("history %v", rows)
	}
	st := g.stats()
	// testdata's traders aren't the game's members: listed after them.
	names := []string{}
	for _, tr := range st.Traders {
		names = append(names, tr.Name)
	}
	if st.Last != 3 || !reflect.DeepEqual(names, []string{g.a, g.b, g.rival, "Zed Owner", "Krell Raider"}) {
		t.Errorf("last %d traders %v", st.Last, names)
	}
	if exp := series(st, "experience")[3]; !reflect.DeepEqual(exp, []int64{25, 25, 25}) {
		t.Errorf("Zed's experience %v", exp)
	}
	if st.Map == nil || len(st.Map.XY) != census.Sectors || len(st.Map.Warps) < census.Sectors {
		t.Fatalf("map %+v", st.Map)
	}
	for _, p := range st.Map.XY {
		if p[0] < 0 || p[0] > st.Map.W || p[1] < 0 || p[1] > st.Map.H {
			t.Fatalf("sector off the map: %v", p)
		}
	}
	// Once: a second look reads nothing again.
	if err := victory.ReadyStats(ctx, g.pool, blobs, g.id); err != nil {
		t.Fatal(err)
	}
	var n int
	g.pool.QueryRow(ctx, `SELECT count(*) FROM census_history WHERE universe_id = $1`, g.id).Scan(&n)
	if n != 3 {
		t.Errorf("%d rows after a second look", n)
	}
}
