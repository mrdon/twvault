package web

import (
	"context"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/tw103d/census"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// addMoment stores a highlight of kind in game id, by userID, published
// or not, at at.
func (st *site) addMoment(t *testing.T, id, userID, kind, text string, published bool, at time.Time) {
	t.Helper()
	ctx := context.Background()
	var recID string
	if err := st.pool.QueryRow(ctx, `INSERT INTO turn_recordings (universe_id, user_id, snapshot_seq, recording_key,
		bytes, started_at, screen_key, duration_ms, tagged_at)
		VALUES ($1, $2, (SELECT coalesce(max(snapshot_seq), 0) + 1 FROM turn_recordings WHERE universe_id = $1), $4, 1000, $3, 'x.screen.gz', 60000, now()) RETURNING id::text`,
		id, userID, at, uniqueHandle()+".twrec").Scan(&recID); err != nil {
		t.Fatal(err)
	}
	var pub any
	if published {
		pub = at
	}
	if _, err := st.pool.Exec(ctx, `INSERT INTO highlights (recording_id, universe_id, user_id, kind, text, seq,
		start_ms, at_ms, end_ms, created_at, published_at) VALUES ($1, $2, $3, $4, $5, 1, 1000, 5000, 15000, $6, $7)`,
		recID, id, userID, kind, text, at, pub); err != nil {
		t.Fatal(err)
	}
}

// The game page after a result: the banner, the podium, the race and
// the best moments, to members and to a public game's onlookers; only
// published moments and the viewer's own; none of the census while a
// game its owner kept going is played.
func TestFinishPage(t *testing.T) {
	st, loc, owner, member, outsider, ownerName, memberName := endingGame(t)
	id := strings.TrimPrefix(loc, "/games/")
	ctx := context.Background()
	var ownerID, memberID string
	if err := st.pool.QueryRow(ctx, `SELECT owner_id::text FROM universes WHERE id = $1`, id).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	if err := st.pool.QueryRow(ctx, `SELECT user_id::text FROM universe_members WHERE universe_id = $1
		AND user_id <> $2`, id, ownerID).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	st.fakeCall(t, id, ownerID, 1)
	c := &census.Census{Day: 100, Players: []census.Player{{Index: 2, Name: ownerName, BBSName: ownerName,
		Credits: 1234}}, Planets: []census.Planet{{Number: 1, Sector: 9, Owner: census.Owner{Player: 2}, Citadel: 4}}}
	if err := (&victory.Referee{Pool: st.pool}).Counted(ctx, victory.Count{UniverseID: id, UserID: ownerID, Census: c,
		At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-time.Hour)
	st.addMoment(t, id, memberID, "kill", "Destroyed Lady Vex's ship", true, at)
	st.addMoment(t, id, ownerID, "clip", "Owner's secret clip", false, at)
	st.addMoment(t, id, memberID, "clip", "Member's secret clip", false, at)
	st.addMoment(t, id, ownerID, "mines", "Hit 3 mines", true, at) // never a best moment

	page := func(b *browser) string {
		t.Helper()
		_, _, body := b.get(loc)
		return body
	}
	body := page(owner)
	for _, want := range []string{`id="result"`, `<b>` + ownerName + `</b> wins by Planet bases.`, "Day 27 of 30.",
		`href="` + loc + `/stats">Stats</a>`, `href="` + loc + `/happened">Game log</a>`, `id="podium"`,
		`class="pod p1 tc0"`, `class="pod p2 `, "Won by <b>Planet bases</b>", "Citadels</dt><dd>4</dd>",
		`<script type="application/json" id="race-data">`, `"key":"best"`, "finish.js", "stats-chart.js",
		"Owner&#39;s secret clip", memberName + " destroyed Lady Vex&#39;s ship", `/thumb.png" alt="" width="720" height="400" loading="lazy"`,
		// The Score tab, exact with its parts now: a planet (50) at level 4 (100).
		`<th class="num" title="Citadel levels: 25 each">Citadels</th>`, `<td class="num">150</td>`, "Exact scores at the end, day 1."} {
		if !strings.Contains(body, want) {
			t.Errorf("owner's page lacks %s", want)
		}
	}
	for _, not := range []string{"Member&#39;s secret clip", "Hit 3 mines", "Your ending comes from",
		"the replay tagger found", "Daily Log warned"} {
		if strings.Contains(body, not) {
			t.Errorf("owner's page shows %s", not)
		}
	}
	// Another member: their own clip, never the owner's unpublished one;
	// the kill told as theirs.
	body = page(member)
	if !strings.Contains(body, "Member&#39;s secret clip") || strings.Contains(body, "Owner&#39;s secret clip") ||
		!strings.Contains(body, "Destroyed Lady Vex&#39;s ship") || strings.Contains(body, "You finished") {
		t.Error("a member's moments or finish")
	}
	// An onlooker of the public game: published moments only, no finish
	// of their own, and no offer to join a game that is over.
	body = page(outsider)
	if !strings.Contains(body, `id="podium"`) || strings.Contains(body, "secret clip") ||
		!strings.Contains(body, memberName+" destroyed") || strings.Contains(body, "You won") ||
		strings.Contains(body, "You finished") || strings.Contains(body, "/join") {
		t.Error("an onlooker's page")
	}
	// The ending's last prompt goes to the podium.
	if _, _, body := member.get(loc + "/ending"); !strings.Contains(body, `data-after="`+loc+`#podium"`) {
		t.Error("the ending doesn't lead to the podium")
	}

	// Kept going: only the result, until the game ends.
	if code, _, _ := owner.post(loc+"/choice", url.Values{"choice": {"keep"}}); code != 303 {
		t.Fatalf("keep: %d", code)
	}
	body = page(member)
	if strings.Contains(body, `id="podium"`) || strings.Contains(body, `id="race"`) || strings.Contains(body, `id="moments"`) ||
		strings.Contains(body, "race-data") || !strings.Contains(body, "The game plays on") {
		t.Error("a kept game shows the census")
	}
	if _, _, body := member.get(loc + "/ending"); strings.Contains(body, "#podium") {
		t.Error("the ending leads to a podium that isn't shown")
	}
	if code, _, _ := owner.post(loc+"/choice", url.Values{"choice": {"end"}}); code != 303 {
		t.Fatalf("end: %d", code)
	}
	if body = page(member); !strings.Contains(body, `id="podium"`) || !strings.Contains(body, "Game over") {
		t.Error("an ended game's podium")
	}
}

// The podium's trader colours are the stats' (victory.TraderColour).
func TestFinishColours(t *testing.T) {
	css, err := os.ReadFile("static/finish.css")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 8 {
		re := regexp.MustCompile(`\.tc` + string(rune('0'+i)) + ` \{ --c: (#[0-9a-f]{6}); \}`)
		m := re.FindSubmatch(css)
		if m == nil || string(m[1]) != victory.TraderColour(i) {
			t.Errorf("tc%d is %s, want %s", i, m, victory.TraderColour(i))
		}
	}
}
