package web

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/clip"
	"github.com/mrdon/twvault/twmp/internal/replays"
)

// A highlight's thumbnail is its clip's first frame: the screen as it
// stood at the clip's start, not what came after. It is a 720x400 PNG,
// for whoever may watch the highlight, and renders once.
func TestHighlightThumb(t *testing.T) {
	st, loc, owner, member, outsider, _, _ := endingGame(t)
	id := strings.TrimPrefix(loc, "/games/")
	ctx := context.Background()
	var ownerID string
	if err := st.pool.QueryRow(ctx, `SELECT owner_id::text FROM universes WHERE id = $1`, id).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	before := replays.Chunk{At: 200, Data: []byte("\x1b[2J\x1b[1;33mCommand [TL=00:00:00]:[1] (?=Help)? ")}
	after := replays.Chunk{At: 3000, Data: []byte("\x1b[2J\x1b[1;31mYour ship is destroyed!")}
	screen, err := replays.EncodeScreen([]replays.Chunk{before, after})
	if err != nil {
		t.Fatal(err)
	}
	screenKey := "universes/" + id + "/rec-thumb-" + uniqueHandle() + ".screen.gz"
	if err := st.replays.Blobs.Put(ctx, screenKey, bytes.NewReader(screen)); err != nil {
		t.Fatal(err)
	}
	var recID, hlID string
	if err := st.pool.QueryRow(ctx, `INSERT INTO turn_recordings (universe_id, user_id, snapshot_seq, recording_key,
		bytes, started_at, screen_key, duration_ms, tagged_at)
		VALUES ($1, $2, (SELECT coalesce(max(snapshot_seq), 0) + 1 FROM turn_recordings WHERE universe_id = $1),
		$3, 1000, now(), $4, 60000, now()) RETURNING id::text`,
		id, ownerID, uniqueHandle()+".twrec", screenKey).Scan(&recID); err != nil {
		t.Fatal(err)
	}
	if err := st.pool.QueryRow(ctx, `INSERT INTO highlights (recording_id, universe_id, user_id, kind, text, seq,
		start_ms, at_ms, end_ms, created_at) VALUES ($1, $2, $3, 'death', 'Lost the ship', 1, 1000, 3000, 5000, $4)
		RETURNING id::text`, recID, id, ownerID, time.Now()).Scan(&hlID); err != nil {
		t.Fatal(err)
	}
	thumb := loc + "/highlights/" + hlID + "/thumb.png"

	// Unpublished: the owner's only.
	for _, who := range []*browser{member, outsider, st.browser(t)} {
		if code, _, _ := who.get(thumb); code != http.StatusNotFound {
			t.Errorf("unpublished thumbnail: %d", code)
		}
	}
	code, _, body := owner.get(thumb)
	if code != 200 {
		t.Fatalf("owner's thumbnail: %d", code)
	}
	img, err := png.Decode(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != replays.ThumbWidth || b.Dy() != replays.ThumbHeight {
		t.Fatalf("thumbnail is %v", b)
	}
	want := clip.New(clip.Options{From: time.Second})
	want.Write(200*time.Millisecond, before.Data)
	if !samePixels(img, want.Still()) {
		t.Error("the thumbnail isn't the screen at the clip's start")
	}

	// Kept: it serves without the screen it came from.
	if err := st.replays.Blobs.Delete(ctx, screenKey); err != nil {
		t.Fatal(err)
	}
	if code, _, again := owner.get(thumb); code != 200 || again != body {
		t.Errorf("cached thumbnail: %d", code)
	}

	// Published: anyone who may see the public game.
	if code, _, _ := owner.post(loc+"/highlights/"+hlID+"/publish", nil); code != http.StatusSeeOther {
		t.Fatalf("publish: %d", code)
	}
	for _, who := range []*browser{member, outsider, st.browser(t)} {
		if code, _, _ := who.get(thumb); code != 200 {
			t.Errorf("published thumbnail: %d", code)
		}
	}
	if _, _, page := outsider.get(loc + "/highlights"); !strings.Contains(page, `src="`+thumb+`"`) {
		t.Error("the highlights page doesn't show the thumbnail")
	}
}

func samePixels(a, b image.Image) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				return false
			}
		}
	}
	return true
}
