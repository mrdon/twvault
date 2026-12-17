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
	"github.com/mrdon/twvault/twmp/internal/presets"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// fakeBang stands in for the emulator, which other tests run for real.
func fakeBang(context.Context, *snapshot.Bases, string, universes.Edits, func(string)) ([]byte, error) {
	return []byte("universe"), nil
}

func newGameForm(name string) url.Values {
	f := formFor(name, settings.Defaults())
	f.Set("turns_per_day", "250")
	f.Set("show_stardock", "1")
	f.Set("allow_forward", "1") // the form starts with it on
	return f
}

// formFor is what the browser posts: every number field, and the yes/no
// fields only when on.
func formFor(name string, vals settings.Values) url.Values {
	f := url.Values{"name": {name}, "visibility": {"invite"}, "mod": {"twbank", "romulan"}}
	for _, fd := range settings.Fields {
		if v := vals.Get(fd.Key); !fd.Bool || v != 0 {
			f.Set(fd.Key, strconv.Itoa(v))
		}
	}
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

	if code, _, body := owner.get("/games/new?preset=original"); code != 200 || !strings.Contains(body, `name="turns_per_day" value="250"`) ||
		!strings.Contains(body, "Galactic Bank") {
		t.Fatalf("new game form: %d", code)
	}
	bad := newGameForm("Broken")
	bad.Set("initial_holds", "500")
	if code, _, body := owner.post("/games", bad); code != 400 || !strings.Contains(body, "Starting cargo holds must be from") {
		t.Fatalf("bad settings: %d", code)
	}
	name := "Sector " + uniqueHandle()
	form := newGameForm(name)
	form.Set("port_regen", "20") // patched into the program at the Big Bang
	code, loc, _ := owner.post("/games", form)
	if code != http.StatusSeeOther || !strings.HasPrefix(loc, "/games/") {
		t.Fatalf("create: %d %s", code, loc)
	}
	id := strings.TrimPrefix(loc, "/games/")
	if _, _, body := owner.get(loc); !strings.Contains(body, name) {
		t.Fatal("game page lacks its name")
	}
	st.waitReady(t, id)
	_, _, body := owner.get(loc)
	for _, want := range []string{"Ready", "250", "Romulan", "<dt>Port regeneration (percent of capacity a day)</dt><dd>20</dd>"} {
		if !strings.Contains(body, want) {
			t.Errorf("game page lacks %q", want)
		}
	}
	if _, _, edit := owner.get(loc + "/edit"); !strings.Contains(edit, "Make an invite link") {
		t.Error("edit page lacks the invite button")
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

	owner.post(loc+"/invite", nil)
	_, _, body = owner.get(loc + "/edit")
	m := inviteRE.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("no invite link shown")
	}
	// The link stays on the owner's page, like a Discord invite, and
	// only the owner sees it.
	if _, _, again := owner.get(loc + "/edit"); !strings.Contains(again, m[0]) {
		t.Error("invite link not shown again")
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

// Picking a preset fills the form with the edit's settings; the creator
// may still change them, and the game gets what was posted.
func TestCreateGameFromPreset(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())

	p, ok := presets.Lookup("ww2")
	if !ok {
		t.Fatal("no ww2 preset")
	}
	code, _, body := owner.get("/games/new?preset=ww2")
	if code != 200 {
		t.Fatalf("form: %d", code)
	}
	for _, want := range []string{
		`name="turns_per_day" value="3000"`, `name="max_corp_members" value="5"`,
		`href="/games/new?preset=ww2" aria-current="true"`, `name="preset" value="ww2"`,
		"Promethius", p.URL(), "Left behind", "20,000 sectors",
		// The edit's ship names fill in the form, with renaming on.
		`name="ship_name_1" value="AT-6 Texan"`, `name="ship_name_11" value="StarMaster"`,
		`name="price_percent" value="100"`,
		// Made before the setting existed, so 1.03d's own rate.
		`name="port_regen" value="5"`, `name="port_regen_days" value="10"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("preset form lacks %q", want)
		}
	}
	if !strings.Contains(body, `name="rename_ships" value="1" checked`) {
		t.Error("a preset with ship names left renaming off")
	}
	// An unknown preset is just the classic form.
	if _, _, body := owner.get("/games/new?preset=nope"); !strings.Contains(body, `name="turns_per_day" value="250"`) {
		t.Error("unknown preset changed the form")
	}

	name := "WW2 " + uniqueHandle()
	f := formFor(name, p.Settings)
	f.Set("preset", "ww2")
	f.Set("initial_holds", "35") // changed after picking the preset
	code, loc, _ := owner.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	u, err := universes.Get(context.Background(), st.svc.Pool, strings.TrimPrefix(loc, "/games/"), "")
	if err != nil {
		t.Fatal(err)
	}
	if u.Settings["turns_per_day"] != 3000 || u.Settings["initial_holds"] != 35 || u.Settings["photon_duration"] != 2 ||
		u.Settings["port_regen"] != 5 {
		t.Errorf("settings = %v", u.Settings)
	}
	if u.Ships.Patched() || u.Ships.PricePercent != 0 {
		t.Errorf("ships changed without being asked: %+v", u.Ships)
	}

	// A bad value comes back with Advanced open and the preset still picked.
	f.Set("initial_holds", "500")
	code, _, body = owner.post("/games", f)
	if code != 400 || !strings.Contains(body, "<details class=\"advanced mt\" open>") ||
		!strings.Contains(body, `name="preset" value="ww2"`) {
		t.Errorf("bad preset game: %d", code)
	}
}

// Ship edits: prices scale without patching anything; names change only
// when renaming is switched on, and only the classes given new names.
func TestCreateGameWithShipEdits(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())

	f := newGameForm("Ships " + uniqueHandle())
	f.Set("price_percent", "50")
	f.Set("ship_name_1", "AT-6 Texan")
	f.Set("ship_name_2", "Scout Marauder") // unchanged
	code, loc, _ := owner.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	u, err := universes.Get(context.Background(), st.svc.Pool, strings.TrimPrefix(loc, "/games/"), "")
	if err != nil {
		t.Fatal(err)
	}
	if u.Ships.PricePercent != 50 || u.Ships.Patched() {
		t.Errorf("renaming off: ships = %+v", u.Ships)
	}

	f.Set("name", "Renamed "+uniqueHandle())
	f.Set("rename_ships", "1")
	f.Set("price_percent", "100")
	code, loc, _ = owner.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	id := strings.TrimPrefix(loc, "/games/")
	u, err = universes.Get(context.Background(), st.svc.Pool, id, "")
	if err != nil {
		t.Fatal(err)
	}
	if u.Ships.PricePercent != 0 || len(u.Ships.Names) != 1 || u.Ships.Names[1] != "AT-6 Texan" {
		t.Errorf("renaming on: ships = %+v", u.Ships)
	}
	st.waitReady(t, id)
	if _, _, body := owner.get(loc); !strings.Contains(body, "Merchant Cruiser: <b>AT-6 Texan</b>") {
		t.Error("game page doesn't show the renamed ships")
	}

	for field, bad := range map[string]string{"ship_name_3": "~4Red", "price_percent": "5"} {
		g := newGameForm("Bad " + uniqueHandle())
		g.Set("rename_ships", "1")
		g.Set(field, bad)
		code, _, body := owner.post("/games", g)
		if code != 400 || !strings.Contains(body, "<details class=\"advanced mt\" open>") {
			t.Errorf("%s=%s: %d", field, bad, code)
		}
		if field == "ship_name_3" && !strings.Contains(body, `name="ship_name_3" value="~4Red"`) {
			t.Error("the bad name wasn't kept on the form")
		}
	}
}

// Revoking the link turns it off; a new link replaces the old one.
func TestInviteRevokeAndReplace(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())
	code, loc, _ := owner.post("/games", newGameForm("Links "+uniqueHandle()))
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	st.waitReady(t, strings.TrimPrefix(loc, "/games/"))
	link := func() string {
		_, _, body := owner.get(loc + "/edit")
		if m := inviteRE.FindString(body); m != "" {
			return m
		}
		return ""
	}
	owner.post(loc+"/invite", nil)
	first := link()
	friend := st.browser(t)
	st.signInByEmail(t, friend, uniqueEmail(), uniqueHandle())
	if code, _, _ := friend.get(first); code != 200 {
		t.Fatalf("invite: %d", code)
	}
	if _, _, body := friend.get(loc); strings.Contains(body, first) {
		t.Error("a non-owner saw the invite link")
	}

	owner.post(loc+"/invite", nil)
	second := link()
	if second == "" || second == first {
		t.Fatalf("new link %q", second)
	}
	if code, _, _ := friend.get(first); code != http.StatusNotFound {
		t.Errorf("replaced link still works: %d", code)
	}

	if code, l, _ := owner.post(loc+"/invite/revoke", nil); code != http.StatusSeeOther || !strings.Contains(l, "ok=revoked") {
		t.Fatalf("revoke: %d %s", code, l)
	}
	if link() != "" {
		t.Error("revoked link still shown")
	}
	if code, _, _ := friend.get(second); code != http.StatusNotFound {
		t.Errorf("revoked link still works: %d", code)
	}
	if code, _, _ := friend.post(loc+"/invite/revoke", nil); code != 404 && code != 403 {
		t.Errorf("non-owner revoked: %d", code)
	}
}

// Picking a preset keeps what was filled in: app.js passes it along.
func TestPresetKeepsForm(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())
	_, _, body := owner.get("/games/new?preset=ww2&name=Old+Crowd&visibility=public&mod=twbank")
	for _, want := range []string{`value="Old Crowd"`, `value="public" selected`, `value="twbank" checked`,
		`name="turns_per_day" value="3000"`, "<details class=\"advanced mt\" open>\n\t\t<summary>Sysop add-ons"} {
		if !strings.Contains(body, want) {
			t.Errorf("form lacks %q", want)
		}
	}
}

func TestAddonsPage(t *testing.T) {
	st := newSite(t)
	b := st.browser(t)
	st.signInByEmail(t, b, uniqueEmail(), uniqueHandle())
	code, _, body := b.get("/addons")
	if code != 200 {
		t.Fatalf("addons: %d", code)
	}
	for _, want := range []string{`id="roamsd"`, "Roaming StarDock", "David Proper, 1993",
		`href="http://cd.textfiles.com/cavebbsfiles/tw2002/roamsd.zip"`,
		`href="http://cd.textfiles.com/cavebbsfiles/tw2002/hooman%212.zip"`,
		"Not with</dt><dd>HooMan! (all Ferrengi), HooMan! Lite"} {
		if !strings.Contains(body, want) {
			t.Errorf("addons page lacks %q", want)
		}
	}
	if _, _, body := b.get("/games/new"); !strings.Contains(body, `href="/addons"`) {
		t.Error("the new-game form doesn't link to the add-ons")
	}
}
