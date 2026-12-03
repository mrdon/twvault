package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// fakeBang stands in for the emulator, which other tests run for real.
func fakeBang(string, settings.Values, func(string)) ([]byte, error) {
	return []byte("universe"), nil
}

func newGameForm(name string) url.Values {
	f := url.Values{"name": {name}, "visibility": {"invite"}, "mod": {"twbank", "romulan"}}
	for k, v := range settings.Defaults() {
		if v != 0 {
			f.Set(k, strconv.Itoa(v))
		}
	}
	f.Set("turns_per_day", "250")
	f.Set("show_stardock", "1")
	return f
}

func (st *site) waitReady(t *testing.T, id string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; {
		u, err := universes.Get(context.Background(), st.svc.Pool, id, "")
		if err != nil {
			t.Fatal(err)
		}
		if u.Status == universes.StatusReady {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("game still %s", u.Status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

var inviteRE = regexp.MustCompile(`/join\?t=([A-Za-z0-9_-]+)`)

func TestCreateShareAndJoinGame(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())

	if code, _, body := owner.get("/games/new"); code != 200 || !strings.Contains(body, `name="turns_per_day" value="60"`) ||
		!strings.Contains(body, "Galactic Bank") {
		t.Fatalf("new game form: %d", code)
	}
	bad := newGameForm("Broken")
	bad.Set("initial_holds", "500")
	if code, _, body := owner.post("/games", bad); code != 400 || !strings.Contains(body, "Starting cargo holds must be from") {
		t.Fatalf("bad settings: %d", code)
	}
	name := "Sector " + uniqueHandle()
	code, loc, _ := owner.post("/games", newGameForm(name))
	if code != http.StatusSeeOther || !strings.HasPrefix(loc, "/games/") {
		t.Fatalf("create: %d %s", code, loc)
	}
	id := strings.TrimPrefix(loc, "/games/")
	if _, _, body := owner.get(loc); !strings.Contains(body, name) {
		t.Fatal("game page lacks its name")
	}
	st.waitReady(t, id)
	_, _, body := owner.get(loc)
	for _, want := range []string{"Ready", "250", "Romulan", "Make an invite link"} {
		if !strings.Contains(body, want) {
			t.Errorf("game page lacks %q", want)
		}
	}
	if _, _, body := owner.get("/games"); !strings.Contains(body, name) {
		t.Error("My games lacks the new game")
	}

	// Invite-only: strangers can't see it, list it or manage it.
	friend := st.browser(t)
	st.signInByEmail(t, friend, uniqueEmail(), uniqueHandle())
	if code, _, _ := friend.get(loc); code != 404 {
		t.Errorf("stranger saw invite-only game: %d", code)
	}
	if code, _, _ := friend.post(loc+"/invite", nil); code != 404 {
		t.Errorf("stranger made an invite: %d", code)
	}
	if code, _, _ := friend.post(loc+"/join", nil); code != 404 {
		t.Errorf("stranger joined invite-only game: %d", code)
	}
	if _, _, body := friend.get("/browse"); strings.Contains(body, name) {
		t.Error("invite-only game listed")
	}

	_, _, body = owner.post(loc+"/invite", nil)
	m := inviteRE.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no invite link shown")
	}
	// Following the invite while signed out goes to sign-in and back.
	if code, loc, _ := st.browser(t).get(m[0]); code != http.StatusSeeOther || !strings.Contains(loc, url.QueryEscape(m[0])) {
		t.Errorf("signed-out invite: %d %s", code, loc)
	}
	if code, _, body := friend.get(m[0]); code != 200 || !strings.Contains(body, "Join the game") {
		t.Fatalf("invite page: %d", code)
	}
	if code, l, _ := friend.post("/join", url.Values{"t": {m[1]}}); code != http.StatusSeeOther || l != loc+"?ok=joined" {
		t.Fatalf("join: %d %s", code, l)
	}
	if code, _, body := friend.get(loc); code != 200 || strings.Contains(body, "Share the game") {
		t.Errorf("member view: %d", code)
	}
	if code, _, _ := friend.post(loc+"/visibility", url.Values{"visibility": {"public"}}); code != 403 {
		t.Errorf("player changed visibility: %d", code)
	}

	// Public: listed, and anyone signed in can join from the list.
	if code, l, _ := owner.post(loc+"/visibility", url.Values{"visibility": {"public"}}); code != http.StatusSeeOther || !strings.Contains(l, "ok=visibility") {
		t.Fatalf("set public: %d %s", code, l)
	}
	third := st.browser(t)
	st.signInByEmail(t, third, uniqueEmail(), uniqueHandle())
	if _, _, body := third.get("/browse"); !strings.Contains(body, name) {
		t.Fatal("public game not listed")
	}
	if code, l, _ := third.post(loc+"/join", nil); code != http.StatusSeeOther || l != loc+"?ok=joined" {
		t.Fatalf("join public: %d %s", code, l)
	}
	if u, _ := universes.Get(context.Background(), st.svc.Pool, id, ""); u.Members != 3 {
		t.Errorf("members = %d", u.Members)
	}
}

// A new caller who follows an invite picks a handle and lands back on it.
func TestInviteSurvivesFirstSignIn(t *testing.T) {
	st := newSite(t)
	b := st.browser(t)
	st.signInByEmail(t, b, uniqueEmail(), "")
	if code, loc, _ := b.get("/welcome?next=" + url.QueryEscape("/join?t=abc")); code != 200 || loc != "" {
		t.Fatalf("welcome: %d %s", code, loc)
	}
	code, loc, _ := b.post("/welcome", url.Values{"handle": {uniqueHandle()}, "next": {"/join?t=abc"}})
	if code != http.StatusSeeOther || loc != "/join?t=abc" {
		t.Fatalf("after handle: %d %s", code, loc)
	}
	if _, loc, _ := b.post("/welcome", url.Values{"handle": {uniqueHandle()}, "next": {"//evil.example"}}); loc == "//evil.example" {
		t.Fatal("open redirect")
	}
}
