package replays

import (
	"bytes"
	"context"
	"image/gif"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
	"github.com/mrdon/twvault/twmp/internal/turns"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// A real turn, recorded: a new trader drops fighters in Federation space
// and the Federation shoots them down. The recording is kept next to the
// turn's snapshot, replays without diverging, and gives a highlight, the
// screen to watch, and a GIF of the moment.
func TestTurnHighlights(t *testing.T) {
	if testing.Short() {
		t.Skip("runs TradeWars on the emulator")
	}
	pool := testdb.Open(t)
	ctx := context.Background()
	dir := t.TempDir()
	store := blob.FS{Dir: filepath.Join(dir, "blobs")}
	bases := &snapshot.Bases{Dir: filepath.Join(dir, "bases"), Blobs: store}
	data, err := universes.Bang(ctx, bases, filepath.Join(dir, "bang"), universes.Edits{}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	u, err := users.Create(ctx, pool, "rec-"+testdb.Unique()+"@example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := users.SetHandle(ctx, pool, u.ID, "R"+testdb.Unique()); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := pool.QueryRow(ctx, `INSERT INTO universes (name, owner_id, created_by, status, initial_blob)
		VALUES ('Replays test', $1, $1, 'ready', 'x') RETURNING id::text`, u.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	key := "universes/" + id + "/initial.zip"
	if err := store.Put(ctx, key, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE universes SET initial_blob = $2 WHERE id = $1`, id, key); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO universe_members (universe_id, user_id, role) VALUES ($1, $2, 'owner')`,
		id, u.ID); err != nil {
		t.Fatal(err)
	}
	rs := &Service{Pool: pool, Blobs: store, WorkDir: filepath.Join(dir, "replays")}
	ts := &turns.Service{Pool: pool, Blobs: store, Bases: bases, WorkDir: filepath.Join(dir, "turns"), Recorder: rs}

	turn, err := ts.OpenTurn(ctx, id, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	scr := watch(turn)
	answer := map[string]string{"[Pause]": "\r", "(B)BS Name": "n", "What Alias": "Zed\r",
		"name your ship": "Probe\r", "is what you want": "y", "Confirmed?": "y"}
	plan := []string{"f", "5\r"}
	for len(plan) > 0 {
		last := scr.next(t)
		keys := ""
		for k, v := range answer {
			if strings.Contains(last, k) {
				keys = v
			}
		}
		switch {
		case strings.HasPrefix(last, "Command [") || strings.Contains(last, "defending this sector"):
			keys, plan = plan[0], plan[1:]
		case keys == "":
			continue
		}
		turn.Write([]byte(keys))
	}
	scr.next(t)
	turn.Hangup()
	if err := turn.Wait(); err != nil {
		t.Fatal(err)
	}
	if err := rs.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "turns", id, "*")); len(m) != 0 {
		t.Errorf("left in the turn's working directory: %q", m)
	}

	recs, err := Recordings(ctx, pool, id, u.ID, 10)
	if err != nil || len(recs) != 1 {
		t.Fatalf("%d recordings (%v)", len(recs), err)
	}
	rec := recs[0]
	if rec.Key != "universes/"+id+"/rec-000001.twrec" || rec.TagError != "" || !rec.Tagged {
		t.Fatalf("recording %+v", rec)
	}
	t.Logf("recording %d bytes, %v on the game's clock", rec.Bytes, ms(rec.DurationMS))
	hs, err := Highlights(ctx, pool, id, u.ID, 10)
	if err != nil {
		t.Fatal(err)
	}
	var fed *Highlight
	for _, h := range hs {
		t.Logf("highlight %s at %v: %s", h.Kind, ms(h.AtMS), h.Text)
		if h.Kind == KindFed {
			fed = h
		}
	}
	if fed == nil {
		t.Fatal("no highlight for the Federation's attack")
	}
	if fed.StartMS > fed.AtMS || fed.AtMS > fed.EndMS || fed.EndMS > rec.DurationMS {
		t.Errorf("highlight plays %d-%d around %d, of %d", fed.StartMS, fed.EndMS, fed.AtMS, rec.DurationMS)
	}
	screen, err := rs.Screen(ctx, rec)
	if err != nil || len(screen) < 5 {
		t.Fatalf("screen: %d chunks (%v)", len(screen), err)
	}
	var all []byte
	for _, c := range screen {
		all = append(all, c.Data...)
	}
	if !bytes.Contains(all, []byte("about using arms in the Federation")) {
		t.Error("the screen output lacks the Federation's warning")
	}

	b, err := rs.GIF(ctx, fed)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("clip: %d frames, %d bytes", len(g.Image), len(b))
	if g.Config.Width != 720 || g.Config.Height != 400 || len(g.Image) < 2 || len(b) > 1<<20 {
		t.Errorf("clip %dx%d, %d frames, %d bytes", g.Config.Width, g.Config.Height, len(g.Image), len(b))
	}
	if p := os.Getenv("TWMP_CLIP_OUT"); p != "" {
		os.WriteFile(p, b, 0o644)
	}
	again, err := GetHighlight(ctx, pool, fed.ID)
	if err != nil || again.GIFKey == "" {
		t.Fatalf("the clip wasn't kept: %v", err)
	}
	if b2, err := rs.GIF(ctx, again); err != nil || !bytes.Equal(b, b2) {
		t.Errorf("the kept clip differs (%v)", err)
	}
}

// term collects a turn's output as plain text.
type term struct {
	mu   sync.Mutex
	text strings.Builder
	eof  chan struct{}
	seen int
}

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

func watch(turn *turns.Turn) *term {
	s := &term{eof: make(chan struct{})}
	go func() {
		defer close(s.eof)
		buf := make([]byte, 4096)
		for {
			n, err := turn.Read(buf)
			s.mu.Lock()
			s.text.Write(buf[:n])
			s.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return s
}

// next waits for new output to go quiet and returns the last line.
func (s *term) next(t *testing.T) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Minute)
	prev, still := "", 0
	for time.Now().Before(deadline) {
		select {
		case <-s.eof:
			t.Fatal("the game ended early")
		case <-time.After(100 * time.Millisecond):
		}
		s.mu.Lock()
		cur := ansiRE.ReplaceAllString(s.text.String(), "")
		s.mu.Unlock()
		if cur != prev {
			prev, still = cur, 0
			continue
		}
		if still++; still >= 4 && len(cur) > s.seen {
			s.seen = len(cur)
			lines := strings.Split(strings.TrimRight(cur, " \r\n"), "\n")
			return strings.TrimSpace(lines[len(lines)-1])
		}
	}
	t.Fatal("no new output")
	return ""
}
