package web

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/saves"
)

// fakeCall saves the game as a call by userID would: a snapshot blob,
// made the game's latest with its save row.
func (st *site) fakeCall(t *testing.T, id, userID string, seq int) {
	t.Helper()
	ctx := context.Background()
	key := fmt.Sprintf("universes/%s/snap-%06d.zip", id, seq)
	if err := st.games.Blobs.Put(ctx, key, bytes.NewReader([]byte("game"))); err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `UPDATE universes SET latest_blob = $2, snapshot_seq = $3 WHERE id = $1`,
		id, key, seq); err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx, `UPDATE universe_members SET turns_left = $3 WHERE universe_id = $1 AND user_id = $2`,
		id, userID, 100-seq); err != nil {
		t.Fatal(err)
	}
	if err := saves.Record(ctx, st.pool, saves.Saved{UniverseID: id, Key: key, Kind: saves.Call, UserID: userID}); err != nil {
		t.Fatal(err)
	}
}

func TestSavesPage(t *testing.T) {
	st := newSite(t)
	ctx := context.Background()
	owner, loc := st.readyGame(t, "public")
	id := strings.TrimPrefix(loc, "/games/")
	player := st.browser(t)
	st.signInByEmail(t, player, uniqueEmail(), uniqueHandle())
	player.post(loc+"/join", nil)
	var ownerID string
	if err := st.pool.QueryRow(ctx, `SELECT owner_id::text FROM universes WHERE id = $1`, id).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	st.fakeCall(t, id, ownerID, 1)
	st.fakeCall(t, id, ownerID, 2)

	_, _, game := owner.get(loc)
	if !strings.Contains(game, `href="`+loc+`/saves"`) {
		t.Error("the owner's game page has no Saves link")
	}
	if _, _, theirs := player.get(loc); strings.Contains(theirs, loc+"/saves") {
		t.Error("a player sees the Saves link")
	}
	code, _, page := owner.get(loc + "/saves")
	if code != http.StatusOK {
		t.Fatalf("saves page: %d", code)
	}
	for _, want := range []string{`id="save-2"`, `id="save-1"`, `id="save-0"`, "Big Bang", "hang up and it's saved",
		`href="` + loc + `/saves/1"`} {
		if !strings.Contains(page, want) {
			t.Errorf("saves page lacks %q", want)
		}
	}
	if strings.Contains(page, `href="`+loc+`/saves/2"`) {
		t.Error("the current save offers Load")
	}

	// Only the owner, for every page and form.
	stranger := st.browser(t)
	st.signInByEmail(t, stranger, uniqueEmail(), uniqueHandle())
	for _, b := range []*browser{player, stranger} {
		for _, p := range []string{"/saves", "/saves/1"} {
			if code, _, _ := b.get(loc + p); code != http.StatusForbidden {
				t.Errorf("non-owner GET %s: %d", p, code)
			}
		}
		if code, _, _ := b.post(loc+"/saves/1/load", nil); code != http.StatusForbidden {
			t.Errorf("non-owner load: %d", code)
		}
		if code, _, _ := b.post(loc+"/saves/1/label", url.Values{"label": {"mine"}}); code != http.StatusForbidden {
			t.Errorf("non-owner label: %d", code)
		}
	}

	// Label.
	if code, l, _ := owner.post(loc+"/saves/1/label", url.Values{"label": {"Before attacking Bob"}}); code != http.StatusSeeOther ||
		!strings.HasPrefix(l, loc+"/saves") {
		t.Errorf("label: %d %s", code, l)
	}
	if _, _, page := owner.get(loc + "/saves"); !strings.Contains(page, `value="Before attacking Bob"`) {
		t.Error("the label isn't shown")
	}

	// The confirmation says what is undone.
	code, _, confirm := owner.get(loc + "/saves/1")
	if code != http.StatusOK || !strings.Contains(confirm, "Everything goes back to this save") ||
		!strings.Contains(confirm, `action="`+loc+`/saves/1/load"`) {
		t.Errorf("confirm page: %d", code)
	}

	// Refused while someone is on.
	if _, err := st.pool.Exec(ctx, `INSERT INTO universe_turns (universe_id, user_id, token, expires_at)
		VALUES ($1, $2, gen_random_uuid(), now() + interval '10 minutes')`, id, ownerID); err != nil {
		t.Fatal(err)
	}
	if code, _, body := owner.post(loc+"/saves/1/load", nil); code != http.StatusConflict || !strings.Contains(body, "playing") {
		t.Errorf("load while busy: %d", code)
	}
	if _, err := st.pool.Exec(ctx, `DELETE FROM universe_turns WHERE universe_id = $1`, id); err != nil {
		t.Fatal(err)
	}

	if code, l, _ := owner.post(loc+"/saves/1/load", nil); code != http.StatusSeeOther || l != loc+"/saves?ok=loaded" {
		t.Fatalf("load: %d %s", code, l)
	}
	var latest string
	var turns int
	if err := st.pool.QueryRow(ctx, `SELECT u.latest_blob, m.turns_left FROM universes u
		JOIN universe_members m ON m.universe_id = u.id AND m.user_id = u.owner_id WHERE u.id = $1`, id).Scan(&latest, &turns); err != nil {
		t.Fatal(err)
	}
	if saves.Seq(latest) != 1 || turns != 99 {
		t.Errorf("after load: %s, turns %d", latest, turns)
	}
	_, _, page = owner.get(loc + "/saves?ok=loaded")
	if !strings.Contains(page, "Loaded.") || !strings.Contains(page, `href="`+loc+`/saves/2"`) {
		t.Error("after the load, the newer save isn't offered")
	}
	if code, _, _ := owner.post(loc+"/saves/1/load", nil); code != http.StatusConflict {
		t.Errorf("loading the current save again: %d", code)
	}
	if code, _, _ := owner.get(loc + "/saves/99"); code != http.StatusNotFound {
		t.Errorf("no such save: %d", code)
	}
}
