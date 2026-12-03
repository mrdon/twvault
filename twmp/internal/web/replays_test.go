package web

import (
	"bytes"
	"context"
	"encoding/json"
	"image/gif"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/replays"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// recordTurn stores a tagged turn for userID in game id, as the turns
// service and tagging would leave it, with one highlight.
func (st *site) recordTurn(t *testing.T, id, userID string) (recID, hlID string) {
	t.Helper()
	ctx := context.Background()
	pool := st.svc.Pool
	key := "universes/" + id + "/rec-000001"
	screen, err := replays.EncodeScreen([]replays.Chunk{
		{At: 0, Data: []byte("\x1b[2J\x1b[1;33mCommand [TL=01:59:56] (?=Help)? ")},
		{At: 1500, Data: []byte("F\r\n\x1b[0;32mHow many fighters do you want defending this sector? ")},
		{At: 2600, Data: []byte("5\r\n\r\n\x1b[1;36m...as your fighters deploy within Federation space\r\n")},
		{At: 4000, Data: []byte("\x1b[1;33mCommand [TL=01:59:55] (?=Help)? ")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.games.Blobs.Put(ctx, key+".screen.gz", bytes.NewReader(screen)); err != nil {
		t.Fatal(err)
	}
	err = pool.QueryRow(ctx, `INSERT INTO turn_recordings (universe_id, user_id, snapshot_seq, recording_key,
		bytes, started_at, screen_key, duration_ms, tagged_at)
		VALUES ($1, $2, 1, $3, 1000, now(), $4, 4500, now()) RETURNING id::text`,
		id, userID, key+".twrec", key+".screen.gz").Scan(&recID)
	if err != nil {
		t.Fatal(err)
	}
	err = pool.QueryRow(ctx, `INSERT INTO highlights (recording_id, universe_id, user_id, kind, text, seq,
		start_ms, at_ms, end_ms) VALUES ($1, $2, $3, 'fed', 'The Federation shot down your fighters in sector 1',
		9, 500, 2600, 4500) RETURNING id::text`, recID, id, userID).Scan(&hlID)
	if err != nil {
		t.Fatal(err)
	}
	return recID, hlID
}

var shareRE = regexp.MustCompile(`value="(http[^"]+/c/([A-Za-z0-9_-]+))"`)

// What happened lists a player's own highlights and turns; the viewer
// gets the turn's timed screen; the GIF downloads; a share link shows
// the clip to anyone until it's revoked. Other players see none of it.
func TestWhatHappenedAndClips(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	email := uniqueEmail()
	st.signInByEmail(t, owner, email, uniqueHandle())
	f := newGameForm("Replays " + uniqueHandle())
	f.Set("visibility", "public")
	_, loc, _ := owner.post("/games", f)
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	u, err := users.ByEmail(context.Background(), st.svc.Pool, email)
	if err != nil {
		t.Fatal(err)
	}
	recID, hlID := st.recordTurn(t, id, u.ID)

	code, _, body := owner.get(loc + "/happened")
	if code != 200 || !strings.Contains(body, "The Federation shot down your fighters") ||
		!strings.Contains(body, "/watch/"+recID+"?h="+hlID) || !strings.Contains(body, "0:04") {
		t.Fatalf("what happened: %d\n%s", code, body)
	}
	if code, _, body := owner.get(loc + "/watch/" + recID + "?h=" + hlID); code != 200 ||
		!strings.Contains(body, `data-from="500"`) || !strings.Contains(body, "replay.js") {
		t.Fatalf("viewer: %d", code)
	}
	code, _, body = owner.get(loc + "/watch/" + recID + "/screen")
	var screen struct {
		Duration int64           `json:"duration"`
		Chunks   []replays.Chunk `json:"chunks"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &screen) != nil || screen.Duration != 4500 || len(screen.Chunks) != 4 ||
		!bytes.Contains(screen.Chunks[2].Data, []byte("Federation space")) {
		t.Fatalf("screen: %d %.200s", code, body)
	}
	resp, err := owner.c.Get(owner.base + loc + "/highlights/" + hlID + "/clip.gif")
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.Header.Get("Content-Type") != "image/gif" ||
		!strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment") || len(g.Image) < 2 {
		t.Fatalf("GIF download: %v %v", err, resp.Header)
	}

	// Another player in the same game sees none of it.
	other := st.browser(t)
	st.signInByEmail(t, other, uniqueEmail(), uniqueHandle())
	if code, _, _ := other.post(loc+"/join", nil); code != http.StatusSeeOther {
		t.Fatalf("join: %d", code)
	}
	if code, _, body := other.get(loc + "/happened"); code != 200 || strings.Contains(body, "Federation") {
		t.Errorf("another player's What happened shows the owner's highlight (%d)", code)
	}
	for _, p := range []string{"/watch/" + recID, "/watch/" + recID + "/screen", "/highlights/" + hlID + "/clip.gif"} {
		if code, _, _ := other.get(loc + p); code != http.StatusNotFound {
			t.Errorf("another player got %s: %d", p, code)
		}
	}
	if code, _, _ := other.post(loc+"/highlights/"+hlID+"/share", nil); code != http.StatusNotFound {
		t.Errorf("another player shared the owner's highlight: %d", code)
	}

	// Sharing: the link is listed with the highlight and works signed out.
	if code, _, _ := owner.post(loc+"/highlights/"+hlID+"/share", nil); code != http.StatusSeeOther {
		t.Fatalf("share: %d", code)
	}
	_, _, body = owner.get(loc + "/happened")
	m := shareRE.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no share link on What happened")
	}
	link, token := m[1], m[2]
	anon := st.browser(t)
	code, _, body = anon.get("/c/" + token)
	if code != 200 || !strings.Contains(body, `property="og:image" content="`+link+`/clip.gif"`) ||
		!strings.Contains(body, "twitter:card") || !strings.Contains(body, "Replays ") {
		t.Fatalf("shared page: %d\n%s", code, body)
	}
	// A share link is read by others: about the player, not "your", and
	// it offers a way in.
	if !strings.Contains(body, "fighters were shot down by the Federation") || strings.Contains(body, "shot down your") ||
		!strings.Contains(body, `href="/signin">Dial in`) {
		t.Errorf("shared page reads as the owner's own, or lacks Dial in:\n%s", body)
	}
	if strings.Contains(body, recID) || strings.Contains(body, "/watch/") {
		t.Error("the shared page links to the whole turn")
	}
	if code, _, body := anon.get("/c/" + token + "/clip.gif"); code != 200 || !strings.HasPrefix(body, "GIF89a") {
		t.Fatalf("shared GIF: %d", code)
	}
	if code, _, _ := anon.get("/c/nottherealtoken"); code != http.StatusNotFound {
		t.Errorf("a made-up link: %d", code)
	}
	if code, loc2, _ := owner.post(loc+"/highlights/"+hlID+"/unshare", nil); code != http.StatusSeeOther ||
		!strings.Contains(loc2, "ok=revoked") {
		t.Fatalf("unshare: %d %s", code, loc2)
	}
	if code, _, _ := anon.get("/c/" + token + "/clip.gif"); code != http.StatusNotFound {
		t.Errorf("revoked link still serves the GIF: %d", code)
	}
}
