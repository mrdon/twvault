package web

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/clip"
	"github.com/mrdon/twvault/twmp/internal/replays"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// recordWordyTurn stores a tagged turn whose first write is 40 KB: at
// 2400 baud that takes almost three minutes to arrive, past MaxExport.
func (st *site) recordWordyTurn(t *testing.T, id, userID string) string {
	t.Helper()
	ctx := context.Background()
	key := "universes/" + id + "/rec-000003"
	screen, err := replays.EncodeScreen([]replays.Chunk{
		{At: 0, Data: bytes.Repeat([]byte("Sector  : 1 in The Federation.\r\n"), 1250)},
		{At: 5000, Data: []byte("Command [TL=01:59:56] (?=Help)? ")},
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
		VALUES ($1, $2, 3, $3, 1000, now(), $4, 10000, now()) RETURNING id::text`,
		id, userID, key+".twrec", key+".screen.gz").Scan(&recID)
	if err != nil {
		t.Fatal(err)
	}
	return recID
}

// The clip's maker picks export filters when saving: they are checked,
// stored, and used for every GIF of the clip, which nobody else (nor a
// query string) can change. A filtered GIF too long to share is refused.
func TestClipFilters(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	email := uniqueEmail()
	st.signInByEmail(t, owner, email, uniqueHandle())
	f := newGameForm("Filters " + uniqueHandle())
	f.Set("visibility", "public")
	_, loc, _ := owner.post("/games", f)
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	u, err := users.ByEmail(context.Background(), st.svc.Pool, email)
	if err != nil {
		t.Fatal(err)
	}
	recID, _ := st.recordTurn(t, id, u.ID)
	wordyID := st.recordWordyTurn(t, id, u.ID)

	// The viewer offers the picker, with the clip's look and length.
	_, _, body := owner.get(loc + "/watch/" + recID)
	for _, want := range []string{`name="speed" value="2400"`, `> 14.4k<`, `name="timelapse" value="4"`,
		`name="cut" value="1"`, `name="screen" value="amber"`, `name="crt" value="1"`, `id="clip-length">`,
		`/clip/look.png?start=0&amp;end=4500"`, `clip-filters.js`} {
		if !strings.Contains(body, want) {
			t.Errorf("the viewer lacks %s", want)
		}
	}

	save := func(b *browser, rec string, start, end string, fields url.Values) (int, string) {
		fields.Set("start", start)
		fields.Set("end", end)
		code, to, _ := b.post(loc+"/watch/"+rec+"/clip", fields)
		return code, to
	}
	for _, bad := range []url.Values{{"speed": {"300"}}, {"speed": {"fast"}}, {"timelapse": {"3"}},
		{"screen": {"blue"}}, {"crt": {"yes"}}, {"cut": {"0"}}} {
		if code, _ := save(owner, recID, "500", "4000", bad); code != http.StatusBadRequest {
			t.Errorf("filters %v: %d, want 400", bad, code)
		}
	}
	// Too long at 2400 baud; fine at 14.4k.
	if code, _ := save(owner, wordyID, "0", "8000", url.Values{"speed": {"2400"}}); code != http.StatusBadRequest {
		t.Errorf("a GIF past %v: %d, want 400", replays.MaxExport, code)
	}
	if code, _ := save(owner, wordyID, "0", "8000", url.Values{"speed": {"14400"}}); code != http.StatusSeeOther {
		t.Errorf("a 14.4k clip: %d", code)
	}

	saved := func(fields url.Values) *replays.Highlight {
		t.Helper()
		code, to := save(owner, recID, "500", "4000", fields)
		m := newRE.FindStringSubmatch(to)
		if code != http.StatusSeeOther || m == nil {
			t.Fatalf("save %v: %d %s", fields, code, to)
		}
		h, err := replays.GetHighlight(context.Background(), st.svc.Pool, m[1])
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	plain := saved(url.Values{"screen": {"colour"}})
	styled := saved(url.Values{"speed": {"2400"}, "screen": {"amber"}, "crt": {"1"}, "cut": {"1"}})
	if plain.Filters != "" || styled.Filters != "cut_dead_time,baud=2400,phosphor=amber,crt" {
		t.Fatalf("stored filters %q and %q", plain.Filters, styled.Filters)
	}
	// Saving renders the GIF, under a key that names its filters.
	if styled.GIFKey == "" || plain.GIFKey == "" || styled.GIFKey == plain.GIFKey ||
		!strings.Contains(styled.GIFKey, clip.Options{From: 500 * time.Millisecond, To: 4 * time.Second,
			Filters: clip.Filters{CutDeadTime: true, Baud: 2400, Phosphor: "amber", CRT: true}}.GIFKey()) {
		t.Errorf("GIF keys %q and %q", plain.GIFKey, styled.GIFKey)
	}

	// The GIF is the range rendered with the stored filters.
	gifOf := func(b *browser, hl, query string) []byte {
		return b.getBytes(loc + "/highlights/" + hl + "/clip.gif" + query)
	}
	got := gifOf(owner, styled.ID, "")
	want := st.render(t, recID, clip.Options{From: 500 * time.Millisecond, To: 4 * time.Second,
		Filters: clip.Filters{CutDeadTime: true, Baud: 2400, Phosphor: "amber", CRT: true}})
	if !bytes.Equal(got, want) {
		t.Error("the clip's GIF isn't its range with its filters")
	}
	if bytes.Equal(got, gifOf(owner, plain.ID, "")) {
		t.Error("the filtered GIF is the plain one")
	}

	// Viewers can't change them: not by query, and not as another player.
	if !bytes.Equal(got, gifOf(owner, styled.ID, "?speed=9600&screen=green&filters=timelapse%3D4")) {
		t.Error("a query string changed the GIF")
	}
	if code, _, _ := owner.post(loc+"/highlights/"+styled.ID+"/publish", nil); code != http.StatusSeeOther {
		t.Fatalf("publish: %d", code)
	}
	other := st.browser(t)
	st.signInByEmail(t, other, uniqueEmail(), uniqueHandle())
	if code, _, _ := other.post(loc+"/join", nil); code != http.StatusSeeOther {
		t.Fatalf("join: %d", code)
	}
	if !bytes.Equal(got, gifOf(other, styled.ID, "?speed=14400")) {
		t.Error("another player sees a different GIF")
	}
	if code, _, _ := other.get(loc + "/watch/" + recID + "/clip/length?start=500&end=4000"); code != http.StatusNotFound {
		t.Errorf("another player previews the owner's turn: %d", code)
	}
	if code, _, _ := other.post(loc+"/watch/"+recID+"/clip", url.Values{"start": {"500"}, "end": {"4000"}}); code != http.StatusNotFound {
		t.Errorf("another player clipped the owner's turn: %d", code)
	}
	if code, _, _ := owner.post(loc+"/highlights/"+styled.ID+"/share", nil); code != http.StatusSeeOther {
		t.Fatalf("share: %d", code)
	}
	_, _, body = owner.get(loc + "/happened")
	m := shareRE.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no share link")
	}
	if !bytes.Equal(got, st.browser(t).getBytes("/c/"+m[2]+"/clip.gif?crt=")) {
		t.Error("the share link's GIF isn't the clip's")
	}

	// The preview: a still with the filters, and the GIF's length.
	length := func(rec, q string) (int, map[string]any) {
		code, _, body := owner.get(loc + "/watch/" + rec + "/clip/length?" + q)
		var r map[string]any
		json.Unmarshal([]byte(body), &r)
		return code, r
	}
	if code, r := length(wordyID, "start=0&end=8000&speed=2400"); code != 200 || r["too_long"] != true {
		t.Errorf("2400 baud length: %d %v", code, r)
	}
	if code, r := length(wordyID, "start=0&end=8000&speed=2400&timelapse=4"); code != 200 || r["too_long"] != false {
		t.Errorf("2400 baud at 4x: %d %v", code, r)
	}
	if code, _ := length(recID, "start=500&end=4000&screen=sepia"); code != http.StatusBadRequest {
		t.Errorf("a bad filter previews: %d", code)
	}
	img, err := png.Decode(bytes.NewReader(owner.getBytes(loc + "/watch/" + recID + "/clip/look.png?start=500&end=4000&screen=green&crt=1")))
	if err != nil || img.Bounds().Dx() != 720 {
		t.Fatalf("preview still: %v", err)
	}
	pal, ok := img.(*image.Paletted)
	if !ok || len(pal.Palette) != 32 {
		t.Fatalf("preview still is %T", img)
	}
	for _, c := range pal.Palette {
		if r, g, b, _ := c.RGBA(); r > g || b > g {
			t.Errorf("a green screen has %v", c)
		}
	}
}

// render is the turn rec's screen rendered with opt.
func (st *site) render(t *testing.T, recID string, opt clip.Options) []byte {
	t.Helper()
	rec, err := replays.GetRecording(context.Background(), st.svc.Pool, recID)
	if err != nil {
		t.Fatal(err)
	}
	chunks, err := st.replays.Screen(context.Background(), rec)
	if err != nil {
		t.Fatal(err)
	}
	c := clip.New(opt)
	for _, ch := range chunks {
		c.Write(time.Duration(ch.At)*time.Millisecond, ch.Data)
	}
	var b bytes.Buffer
	if err := c.Encode(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
