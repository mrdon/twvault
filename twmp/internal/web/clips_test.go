package web

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/clip"
	"github.com/mrdon/twvault/twmp/internal/replays"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// recordLongTurn stores a tagged two-minute turn, longer than a clip may be.
func (st *site) recordLongTurn(t *testing.T, id, userID string) string {
	t.Helper()
	ctx := context.Background()
	key := "universes/" + id + "/rec-000002"
	screen, err := replays.EncodeScreen([]replays.Chunk{
		{At: 0, Data: []byte("\x1b[2JSector  : 1 in The Federation.\r\n")},
		{At: 30000, Data: []byte("Warping to Sector 2\r\n")},
		{At: 90000, Data: []byte("Warping to Sector 3\r\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.games.Blobs.Put(ctx, key+".screen.gz", bytes.NewReader(screen)); err != nil {
		t.Fatal(err)
	}
	var recID string
	err = st.svc.Pool.QueryRow(ctx, `INSERT INTO turn_recordings (universe_id, user_id, snapshot_seq, recording_key,
		bytes, started_at, screen_key, duration_ms, tagged_at)
		VALUES ($1, $2, 2, $3, 1000, now(), $4, 120000, now()) RETURNING id::text`,
		id, userID, key+".twrec", key+".screen.gz").Scan(&recID)
	if err != nil {
		t.Fatal(err)
	}
	return recID
}

var newRE = regexp.MustCompile(`new=([0-9a-f-]+)#hl-`)

// getBytes fetches path's body as bytes.
func (b *browser) getBytes(path string) []byte {
	b.t.Helper()
	resp, err := b.c.Get(b.base + path)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b.t.Fatalf("%s: %d", path, resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	return body
}

// A player clips a range of their own turn: the server checks its
// bounds, the 60s cap and whose turn it is; the clip's GIF covers exactly
// the range; published, it shows the game only its range.
func TestSaveClip(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	email := uniqueEmail()
	st.signInByEmail(t, owner, email, uniqueHandle())
	f := newGameForm("Clips " + uniqueHandle())
	f.Set("visibility", "public")
	_, loc, _ := owner.post("/games", f)
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	u, err := users.ByEmail(context.Background(), st.svc.Pool, email)
	if err != nil {
		t.Fatal(err)
	}
	recID, hlID := st.recordTurn(t, id, u.ID)
	longID := st.recordLongTurn(t, id, u.ID)

	// Opening a highlight starts the viewer on its window, ticks and all.
	code, _, body := owner.get(loc + "/watch/" + recID + "?h=" + hlID)
	for _, want := range []string{`data-start="500"`, `data-end="4500"`, `data-max="60000"`, `id="scrub"`,
		`data-tick="2600"`, `id="scrub-all"`, `id="scrub-zoom"`, `action="/games/` + id + `/watch/` + recID + `/clip"`} {
		if code != 200 || !strings.Contains(body, want) {
			t.Fatalf("viewer lacks %s (%d)", want, code)
		}
	}
	if !strings.Contains(body, `data-stop="1"`) {
		t.Error("a highlight's replay doesn't stop at its end")
	}
	// A whole long turn starts with a short span, not the longest clip,
	// and plays on to the end.
	if _, _, body := owner.get(loc + "/watch/" + longID); !strings.Contains(body, `data-start="0" data-end="15000"`) ||
		!strings.Contains(body, `data-default="15000"`) || strings.Contains(body, `data-stop=`) {
		t.Error("a long turn's starting range isn't the 15s default")
	}

	clipAt := func(b *browser, rec string, start, end int) (int, string) {
		code, to, _ := b.post(loc+"/watch/"+rec+"/clip", url.Values{
			"start": {strconv.Itoa(start)}, "end": {strconv.Itoa(end)}, "title": {"  My   big\nescape  "}})
		return code, to
	}
	for _, bad := range [][3]int{{-1, 2000}, {1000, 4600}, {2000, 2500}, {3000, 2000}, {0, 60001}} {
		rec := recID
		if bad[1] > 5000 {
			rec = longID
		}
		if code, _ := clipAt(owner, rec, bad[0], bad[1]); code != http.StatusBadRequest {
			t.Errorf("clip %v: %d, want 400", bad, code)
		}
	}
	if code, _ := clipAt(owner, longID, 30000, 90000); code != http.StatusSeeOther {
		t.Errorf("a 60s clip: %d", code)
	}

	// Others can't clip the player's turn.
	other := st.browser(t)
	st.signInByEmail(t, other, uniqueEmail(), uniqueHandle())
	if code, _, _ := other.post(loc+"/join", nil); code != http.StatusSeeOther {
		t.Fatalf("join: %d", code)
	}
	if code, _ := clipAt(other, recID, 1000, 3000); code != http.StatusNotFound {
		t.Errorf("another player clipped the owner's turn: %d", code)
	}

	code, to := clipAt(owner, recID, 1000, 3000)
	m := newRE.FindStringSubmatch(to)
	if code != http.StatusSeeOther || !strings.Contains(to, "ok=clipped") || m == nil {
		t.Fatalf("save clip: %d %s", code, to)
	}
	clipID := m[1]
	h, err := replays.GetHighlight(context.Background(), st.svc.Pool, clipID)
	if err != nil || h.Kind != replays.KindClip || h.StartMS != 1000 || h.EndMS != 3000 || h.Text != "My big escape" {
		t.Fatalf("clip = %+v, %v", h, err)
	}
	_, _, body = owner.get(to)
	if !strings.Contains(body, `id="hl-`+clipID+`" class="new"`) || !strings.Contains(body, ">Clip<") ||
		!strings.Contains(body, "/highlights/"+clipID+"/clip.gif") || !strings.Contains(body, "/highlights/"+clipID+"/publish") {
		t.Fatalf("What happened doesn't list the clip like a highlight:\n%s", body)
	}

	// Its GIF is the turn rendered over exactly 1s to 3s.
	got := owner.getBytes(loc + "/highlights/" + clipID + "/clip.gif")
	rec, err := replays.GetRecording(context.Background(), st.svc.Pool, recID)
	if err != nil {
		t.Fatal(err)
	}
	chunks, err := st.replays.Screen(context.Background(), rec)
	if err != nil {
		t.Fatal(err)
	}
	c := clip.New(clip.Options{From: time.Second, To: 3 * time.Second})
	for _, ch := range chunks {
		c.Write(time.Duration(ch.At)*time.Millisecond, ch.Data)
	}
	var want bytes.Buffer
	if err := c.Encode(&want); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want.Bytes()) {
		t.Error("the clip's GIF isn't the turn rendered over its range")
	}
	if bytes.Equal(got, owner.getBytes(loc+"/highlights/"+hlID+"/clip.gif")) {
		t.Error("the clip's GIF is the highlight's")
	}

	// Published, the game sees its range only.
	if code, _, _ := owner.post(loc+"/highlights/"+clipID+"/publish", nil); code != http.StatusSeeOther {
		t.Fatalf("publish: %d", code)
	}
	var win struct {
		Duration int64           `json:"duration"`
		Chunks   []replays.Chunk `json:"chunks"`
	}
	_, _, body = other.get(loc + "/highlights/" + clipID + "/window")
	if json.Unmarshal([]byte(body), &win) != nil || win.Duration != 2000 || len(win.Chunks) != 3 || win.Chunks[1].At != 500 ||
		!bytes.Contains(win.Chunks[0].Data, []byte("Command")) || win.Chunks[2].At != 1600 {
		t.Errorf("published clip's window: %.300s", body)
	}
}

// A share link can be copied again from What happened, replaced by a
// new one, and revoked. Links made when only hashes were kept still work.
func TestShareLinkStaysCopyable(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	email := uniqueEmail()
	st.signInByEmail(t, owner, email, uniqueHandle())
	_, loc, _ := owner.post("/games", newGameForm("Share "+uniqueHandle()))
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	u, err := users.ByEmail(context.Background(), st.svc.Pool, email)
	if err != nil {
		t.Fatal(err)
	}
	_, hlID := st.recordTurn(t, id, u.ID)
	anon := st.browser(t)

	link := func() string {
		_, _, body := owner.get(loc + "/happened")
		if m := shareRE.FindStringSubmatch(body); m != nil {
			return m[2]
		}
		return ""
	}
	code, to, _ := owner.post(loc+"/highlights/"+hlID+"/share", nil)
	if code != http.StatusSeeOther || !strings.Contains(to, "#hl-"+hlID) {
		t.Fatalf("share: %d %s", code, to)
	}
	first := link()
	if first == "" || link() != first {
		t.Fatal("the share link isn't shown again on reload")
	}
	if code, _, _ := anon.get("/c/" + first); code != 200 {
		t.Fatalf("shared page: %d", code)
	}

	owner.post(loc+"/highlights/"+hlID+"/share", nil)
	second := link()
	if second == "" || second == first {
		t.Fatal("a new link didn't replace the old one")
	}
	if code, _, _ := anon.get("/c/" + first); code != http.StatusNotFound {
		t.Errorf("the replaced link still works: %d", code)
	}
	if code, _, _ := anon.get("/c/" + second); code != 200 {
		t.Errorf("the new link: %d", code)
	}

	owner.post(loc+"/highlights/"+hlID+"/unshare", nil)
	if link() != "" {
		t.Error("a revoked link is still listed")
	}
	if code, _, _ := anon.get("/c/" + second); code != http.StatusNotFound {
		t.Errorf("the revoked link still works: %d", code)
	}

	// A link from before tokens were kept: only its hash is stored.
	old := replays.NewShareToken()
	if _, err := st.svc.Pool.Exec(context.Background(), `UPDATE highlights SET share_hash = $2, shared_at = now()
		WHERE id::text = $1`, hlID, replays.HashShareToken(old)); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := anon.get("/c/" + old + "/clip.gif"); code != 200 {
		t.Errorf("a hash-only link: %d", code)
	}
	if _, _, body := owner.get(loc + "/happened"); !strings.Contains(body, "make a new link to copy it") {
		t.Error("a hash-only link isn't explained")
	}
}
