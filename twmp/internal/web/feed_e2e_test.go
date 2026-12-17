package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/news"
	"github.com/mrdon/twvault/twmp/internal/replays"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
	"github.com/mrdon/twvault/twmp/internal/turns"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// Two players in one real game. B plays a turn, then A posts an
// announcement and has the Federation shoot down their fighters. The
// visit after each turn reads the Daily Journal and the rankings: B sees
// A's announcement and the standings, but none of A's highlights until A
// publishes one, and then only that one, as its own moment. Signed out,
// the published highlight shows on the public game, and nothing else.
func TestFeedEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("plays TradeWars on the emulator")
	}
	st := newSite(t)
	ctx := context.Background()
	pool := st.svc.Pool
	a, b := st.browser(t), st.browser(t)
	aEmail, bEmail := uniqueEmail(), uniqueEmail()
	aName, bName := "A"+uniqueHandle()[6:], "B"+uniqueHandle()[6:]
	st.signInByEmail(t, a, aEmail, aName)
	st.signInByEmail(t, b, bEmail, bName)
	f := newGameForm("Feed " + uniqueHandle())
	f.Set("visibility", "public")
	_, loc, _ := a.post("/games", f)
	id := strings.TrimPrefix(loc, "/games/")
	st.waitReady(t, id)
	if code, _, _ := b.post(loc+"/join", nil); code != http.StatusSeeOther {
		t.Fatalf("join: %d", code)
	}

	// A real universe in place of the site's fake Big Bang.
	dir := t.TempDir()
	bases := &snapshot.Bases{Dir: filepath.Join(dir, "bases"), Blobs: st.games.Blobs}
	data, err := universes.Bang(ctx, bases, filepath.Join(dir, "bang"), universes.Edits{}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	key := "universes/" + id + "/real-initial.zip"
	if err := st.games.Blobs.Put(ctx, key, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE universes SET initial_blob = $2, latest_blob = NULL WHERE id = $1`, id, key); err != nil {
		t.Fatal(err)
	}
	feed := &news.Service{Pool: pool, Blobs: st.games.Blobs, Bases: bases, WorkDir: filepath.Join(dir, "news")}
	ts := &turns.Service{Pool: pool, Blobs: st.games.Blobs, Bases: bases, WorkDir: filepath.Join(dir, "turns"),
		Recorder: turns.Recorders{st.replays, feed}}
	userID := func(email string) string {
		u, err := users.ByEmail(ctx, pool, email)
		if err != nil {
			t.Fatal(err)
		}
		return u.ID
	}
	play := func(email string, steps ...[2]string) {
		turn, err := ts.OpenTurn(ctx, id, userID(email))
		if err != nil {
			t.Fatal(err)
		}
		playTurn(t, turn, steps)
		if err := st.replays.Wait(ctx); err != nil {
			t.Fatal(err)
		}
		if err := feed.Wait(ctx); err != nil {
			t.Fatal(err)
		}
	}
	play(bEmail)
	const said = "The ore at 83 is mine, keep out."
	play(aEmail, [2]string{"Command [", "c"}, [2]string{"Computer command", "a"},
		[2]string{"general announcement", said + "\r"}, [2]string{"send universally", "y"},
		[2]string{"Computer command", "q"}, [2]string{"Command [", "f"}, [2]string{"defending this sector", "5\r"})

	// B: the news and the standings, none of A's highlights.
	code, _, body := b.get(loc + "/happened")
	if code != 200 || !strings.Contains(body, said) || !strings.Contains(body, aName+" posted this universal announcement") {
		t.Fatalf("B's Daily Log lacks A's announcement: %d\n%s", code, body)
	}
	if !strings.Contains(body, "Trader rankings") || !strings.Contains(body, aName+" joined at #") {
		t.Errorf("B's standings don't show A arriving since B's turn:\n%s", body)
	}
	if strings.Contains(body, "Federation shot down") {
		t.Fatal("B sees A's unpublished highlight")
	}
	hs, err := replays.Highlights(ctx, pool, id, userID(aEmail), 10)
	if err != nil || len(hs) == 0 {
		t.Fatalf("A has no highlights (%v)", err)
	}
	var fed *replays.Highlight
	for _, h := range hs {
		if h.Kind == replays.KindFed {
			fed = h
		}
	}
	if fed == nil {
		t.Fatal("no highlight of the Federation's attack")
	}
	hl := loc + "/highlights/" + fed.ID
	anon := st.browser(t)
	for _, who := range []*browser{b, anon} {
		for _, p := range []string{hl, hl + "/window", hl + "/clip.gif", loc + "/watch/" + fed.RecordingID + "/screen"} {
			if code, _, _ := who.get(p); code != http.StatusNotFound && code != http.StatusSeeOther {
				t.Errorf("unpublished %s: %d", p, code)
			}
		}
	}
	if code, _, _ := b.post(hl+"/publish", nil); code != http.StatusNotFound {
		t.Errorf("B published A's highlight: %d", code)
	}

	// A publishes it.
	if code, loc2, _ := a.post(hl+"/publish", nil); code != http.StatusSeeOther || !strings.Contains(loc2, "ok=published") {
		t.Fatalf("publish: %d %s", code, loc2)
	}
	// Others read it about A, not as A's own ("your fighters").
	toldA := aName + "&#39;s fighters were shot down by the Federation"
	if _, _, body := b.get(loc + "/happened"); !strings.Contains(body, toldA) ||
		strings.Contains(body, "shot down your") || !strings.Contains(body, `href="`+hl+`"`) {
		t.Errorf("B's feed lacks the published highlight:\n%s", body)
	}
	for _, who := range []*browser{b, anon} {
		code, _, body := who.get(hl + "/window")
		var w struct {
			Duration int64           `json:"duration"`
			Chunks   []replays.Chunk `json:"chunks"`
		}
		// Paced (replays/pace.go): not the raw window's length, but it
		// holds every chunk.
		if code != 200 || json.Unmarshal([]byte(body), &w) != nil || w.Duration <= 0 ||
			len(w.Chunks) < 2 || w.Chunks[0].At != 0 || w.Chunks[len(w.Chunks)-1].At > w.Duration {
			t.Fatalf("window: %d %.200s", code, body)
		}
		// It opens on the screen as it was (drawn afresh, as the clip's
		// first frame), then the moment's output, from at least
		// replays.MinLead before it (this test's turn is that short).
		var all []byte
		for _, c := range w.Chunks[1:] {
			all = append(all, c.Data...)
		}
		if !bytes.HasPrefix(w.Chunks[0].Data, []byte("\x1b[0m\x1b[2J")) || !bytes.Contains(all, []byte("Federation")) {
			t.Errorf("the window isn't just the moment: %q", all)
		}
		if code, _, body := who.get(hl + "/clip.gif"); code != 200 || !strings.HasPrefix(body, "GIF89a") {
			t.Errorf("published GIF: %d", code)
		}
		// The rest of the turn stays A's.
		if code, _, _ := who.get(loc + "/watch/" + fed.RecordingID + "/screen"); code == 200 {
			t.Error("the whole turn is watchable")
		}
	}
	if code, _, body := anon.get(hl); code != 200 || !strings.Contains(body, toldA) || strings.Contains(body, "shot down your") {
		t.Errorf("signed-out highlight page: %d\n%s", code, body)
	}
	if code, _, body := anon.get(loc + "/highlights"); code != 200 || !strings.Contains(body, toldA) ||
		strings.Contains(body, said) {
		t.Errorf("signed-out highlights page: %d\n%s", code, body)
	}
	if code, _, _ := anon.get(loc + "/happened"); code == 200 {
		t.Error("signed out, the game log shows")
	}
	// Signed out, the public game's page shows the published highlight
	// and nothing unpublished, Highlights shows its thumbnail, and Join
	// asks to sign in.
	if code, _, body := anon.get(loc); code != 200 || !strings.Contains(body, toldA) || strings.Contains(body, said) ||
		!strings.Contains(body, `href="/signin?next=`+loc+`"`) || !strings.Contains(body, loc+"/highlights") {
		t.Errorf("signed-out game page: %d", code)
	}
	if _, _, body := anon.get(loc + "/highlights"); !strings.Contains(body, hl+"/thumb.png") ||
		!strings.Contains(body, `href="/signin?next=`+loc+`"`) {
		t.Error("signed-out highlights lack the thumbnail or Join")
	}
	if code, _, _ := anon.get(hl + "/thumb.png"); code != 200 {
		t.Errorf("signed-out thumbnail: %d", code)
	}
	c := st.browser(t)
	st.signInByEmail(t, c, uniqueEmail(), uniqueHandle())
	if _, _, body := c.get("/browse"); !strings.Contains(body, loc+"/highlights") {
		t.Error("Browse games doesn't link the highlights")
	}
	if _, _, body := c.get(loc); !strings.Contains(body, toldA) || strings.Contains(body, said) {
		t.Error("the game page doesn't show the published highlight to a non-member")
	}

	// Private, the game shows nobody outside it anything.
	if code, _, _ := a.post(loc+"/visibility", map[string][]string{"visibility": {"invite"}}); code != http.StatusSeeOther {
		t.Fatalf("visibility: %d", code)
	}
	for _, p := range []string{loc + "/highlights", hl, hl + "/window", hl + "/clip.gif"} {
		if code, _, _ := anon.get(p); code != http.StatusNotFound {
			t.Errorf("private game, signed out %s: %d", p, code)
		}
	}
	if code, _, _ := a.post(hl+"/unpublish", nil); code != http.StatusSeeOther {
		t.Fatalf("unpublish: %d", code)
	}
	if code, _, _ := b.get(hl + "/window"); code != http.StatusNotFound {
		t.Errorf("unpublished, B still gets it: %d", code)
	}
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// playTurn answers a new or returning trader's login, then types each
// step's keys when the last line holds its trigger, and hangs up at the
// command prompt after the last.
func playTurn(t *testing.T, turn *turns.Turn, steps [][2]string) {
	t.Helper()
	var mu sync.Mutex
	var out strings.Builder
	eof := make(chan struct{})
	go func() {
		defer close(eof)
		buf := make([]byte, 4096)
		for {
			n, err := turn.Read(buf)
			mu.Lock()
			out.Write(buf[:n])
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	answer := map[string]string{"[Pause]": "\r", "(B)BS Name": "b", "name your ship": "Ship\r",
		"is what you want": "y"}
	seen, prev, still := 0, "", 0
	deadline := time.Now().Add(5 * time.Minute)
	for time.Now().Before(deadline) {
		select {
		case <-eof:
			t.Fatal("the game ended early")
		case <-time.After(100 * time.Millisecond):
		}
		mu.Lock()
		cur := ansi.ReplaceAllString(out.String(), "")
		mu.Unlock()
		if cur != prev {
			prev, still = cur, 0
			continue
		}
		if still++; still < 4 || len(cur) <= seen {
			continue
		}
		seen = len(cur)
		lines := strings.Split(strings.TrimRight(cur, " \r\n"), "\n")
		last := strings.TrimSpace(lines[len(lines)-1])
		keys := ""
		for k, v := range answer {
			if strings.Contains(last, k) {
				keys = v
			}
		}
		if len(steps) > 0 && strings.Contains(last, steps[0][0]) {
			keys, steps = steps[0][1], steps[1:]
		} else if len(steps) == 0 && strings.HasPrefix(last, "Command [") {
			turn.Hangup()
			if err := turn.Wait(); err != nil {
				t.Fatal(err)
			}
			return
		}
		if keys != "" {
			turn.Write([]byte(keys))
		}
	}
	t.Fatal("the turn didn't finish")
}
