package web

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/apikeys"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/config"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/mail"
	"github.com/mrdon/twvault/twmp/internal/mods"
	"github.com/mrdon/twvault/twmp/internal/replays"
	"github.com/mrdon/twvault/twmp/internal/scripts"
	"github.com/mrdon/twvault/twmp/internal/sitecfg"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// mailbox captures sign-in emails instead of sending them.
type mailbox struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (m *mailbox) Send(_ context.Context, msg mail.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, msg)
	return nil
}

func (m *mailbox) last() mail.Message {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sent[len(m.sent)-1]
}

type site struct {
	*httptest.Server
	svc      *auth.Service
	mail     *mailbox
	games    *universes.Service
	sessions *fakeSessions
	replays  *replays.Service
	srv      *Server
	pool     *pgxpool.Pool
}

func newSite(t *testing.T, providers ...*auth.Provider) *site {
	t.Helper()
	return newSiteOn(t, testdb.Open(t), false, providers...)
}

// newSiteOn runs the site on pool. limits applies the admin settings'
// game caps, which count every game, so only use it with testdb.Fresh.
func newSiteOn(t *testing.T, pool *pgxpool.Pool, limits bool, providers ...*auth.Provider) *site {
	t.Helper()
	st := &site{svc: auth.New(pool), mail: &mailbox{}, sessions: &fakeSessions{pool: pool}}
	st.svc.LimitPerIP = 1 << 20 // every test request comes from 127.0.0.1
	st.Server = httptest.NewUnstartedServer(nil)
	base, _ := url.Parse("http://" + st.Listener.Addr().String())
	cfg := &config.Config{BaseURL: base, Settings: map[string]int{}}
	data := t.TempDir()
	st.games = &universes.Service{Pool: pool, Blobs: blob.FS{Dir: filepath.Join(data, "blobs")},
		WorkDir: filepath.Join(data, "work"), Bang: fakeBang, Mods: mods.Registry}
	if limits {
		st.games.Limits = universes.LimitsFrom(&sitecfg.Store{DB: pool, Env: cfg.Settings})
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := st.games.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); st.games.Wait() })
	srv, err := New(cfg, st.svc, st.mail, providers, st.games, st.sessions)
	if err != nil {
		t.Fatal(err)
	}
	st.replays = &replays.Service{Pool: pool, Blobs: st.games.Blobs, WorkDir: filepath.Join(data, "replays")}
	st.srv, st.pool = srv, pool
	keys, err := apikeys.New(pool, testSecret)
	if err != nil {
		t.Fatal(err)
	}
	srv.SetScripts(&scripts.Store{Pool: pool}, keys)
	srv.SetReplays(st.replays)
	st.Config.Handler = srv.Handler()
	st.Start()
	t.Cleanup(st.Close)
	return st
}

// browser is a cookie-keeping client that doesn't follow redirects, so
// tests can check where each step sends the caller.
type browser struct {
	t    *testing.T
	c    *http.Client
	base string
}

func (st *site) browser(t *testing.T) *browser {
	jar, _ := cookiejar.New(nil)
	return &browser{t: t, base: st.URL, c: &http.Client{Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (b *browser) get(path string) (int, string, string) {
	b.t.Helper()
	resp, err := b.c.Get(b.base + path)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Location"), string(body)
}

// post submits a form with the caller's CSRF token, as a page would.
func (b *browser) post(path string, form url.Values) (int, string, string) {
	b.t.Helper()
	if form == nil {
		form = url.Values{}
	}
	if form.Get("csrf") == "" {
		form.Set("csrf", b.csrf())
	}
	resp, err := b.c.PostForm(b.base+path, form)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Location"), string(body)
}

func (b *browser) csrf() string {
	u, _ := url.Parse(b.base)
	for _, c := range b.c.Jar.Cookies(u) {
		if c.Name == auth.CSRFCookie {
			return c.Value
		}
	}
	b.get("/signin") // first visit hands out the cookie
	return b.csrf()
}

var linkRE = regexp.MustCompile(`/signin/link\?t=([A-Za-z0-9_-]+)`)

// signInByEmail runs the whole magic link flow and picks a handle.
func (st *site) signInByEmail(t *testing.T, b *browser, email, handle string) {
	t.Helper()
	if code, loc, _ := b.post("/signin/email", url.Values{"email": {email}}); code != http.StatusSeeOther || loc != "/signin/sent" {
		t.Fatalf("request link: %d %s", code, loc)
	}
	m := linkRE.FindStringSubmatch(st.mail.last().Body)
	if st.mail.last().To != email || m == nil {
		t.Fatalf("mail = %+v", st.mail.last())
	}
	// Opening the link only shows a button; mail scanners can't burn it.
	if code, _, body := b.get("/signin/link?t=" + m[1]); code != 200 || !strings.Contains(body, email) {
		t.Fatalf("link page: %d", code)
	}
	code, loc, _ := b.post("/signin/link", url.Values{"t": {m[1]}})
	if code != http.StatusSeeOther {
		t.Fatalf("use link: %d %s", code, loc)
	}
	if code, _, _ := b.post("/signin/link", url.Values{"t": {m[1]}}); code != http.StatusForbidden {
		t.Fatalf("link reused: %d", code)
	}
	if handle == "" {
		return
	}
	if loc != "/welcome" {
		t.Fatalf("new caller sent to %s, want /welcome", loc)
	}
	if code, loc, _ := b.post("/welcome", url.Values{"handle": {handle}}); code != http.StatusSeeOther || loc != "/games" {
		t.Fatalf("pick handle: %d %s", code, loc)
	}
}

func uniqueHandle() string { return "Caller" + testdb.Unique() }
func uniqueEmail() string  { return "web-" + testdb.Unique() + "@example.com" }

func TestMagicLinkFlowOverHTTP(t *testing.T) {
	st := newSite(t)
	b := st.browser(t)
	if code, loc, _ := b.get("/account"); code != http.StatusSeeOther || !strings.HasPrefix(loc, "/signin?next=") {
		t.Fatalf("signed out /account: %d %s", code, loc)
	}
	handle := uniqueHandle()
	st.signInByEmail(t, b, uniqueEmail(), handle)
	code, _, body := b.get("/account")
	if code != 200 || !strings.Contains(body, handle) {
		t.Fatalf("account page: %d", code)
	}
	// Someone else can't take the same handle in another case.
	b2 := st.browser(t)
	st.signInByEmail(t, b2, uniqueEmail(), "")
	if code, _, body := b2.post("/welcome", url.Values{"handle": {strings.ToUpper(handle)}}); code != 400 || !strings.Contains(body, "already taken") {
		t.Fatalf("duplicate handle: %d", code)
	}
	if code, loc, _ := b.post("/signout", nil); code != http.StatusSeeOther || loc != "/" {
		t.Fatalf("sign out: %d %s", code, loc)
	}
	if code, _, _ := b.get("/account"); code != http.StatusSeeOther {
		t.Fatalf("still signed in after sign out: %d", code)
	}
}

func TestFormsNeedCSRFToken(t *testing.T) {
	st := newSite(t)
	b := st.browser(t)
	if code, _, _ := b.post("/signin/email", url.Values{"email": {uniqueEmail()}, "csrf": {"forged"}}); code != http.StatusForbidden {
		t.Fatalf("forged token: %d", code)
	}
	if len(st.mail.sent) != 0 {
		t.Fatal("mail sent despite bad token")
	}
}

func TestSecurityHeaders(t *testing.T) {
	st := newSite(t)
	resp, err := http.Get(st.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline") {
		t.Errorf("CSP = %q", csp)
	}
	if resp.Header.Get("X-Frame-Options") != "DENY" || resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("headers = %v", resp.Header)
	}
	for _, p := range []string{"/static/twmp.css", "/static/app.js", "/static/fonts/Web437_IBM_VGA_9x16.woff", "/health"} {
		if r, err := http.Get(st.URL + p); err != nil || r.StatusCode != 200 {
			t.Errorf("GET %s: %v %v", p, r.StatusCode, err)
		}
	}
}

// TestNoInlineStyles keeps templates within the CSP: a style attribute
// or inline script would be silently blocked by the browser.
func TestNoInlineStyles(t *testing.T) {
	entries, _ := templateFS.ReadDir("templates")
	for _, e := range entries {
		b, _ := templateFS.ReadFile("templates/" + e.Name())
		s := string(b)
		if strings.Contains(s, "style=") || strings.Contains(s, "<style") || strings.Contains(s, "<script>") || strings.Contains(s, " on") && regexp.MustCompile(`\son[a-z]+=`).MatchString(s) {
			t.Errorf("%s has inline style or script", e.Name())
		}
	}
}

func grantAdmin(t *testing.T, st *site, email string) {
	t.Helper()
	u, err := users.ByEmail(context.Background(), st.svc.Pool, email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := users.GrantRole(context.Background(), st.svc.Pool, u.ID, users.RoleAdmin, nil); err != nil {
		t.Fatal(err)
	}
}

// Static URLs carry their content's hash, so a deploy busts the cache.
func TestStaticURLsVersioned(t *testing.T) {
	st := newSite(t)
	_, _, body := st.browser(t).get("/")
	if !strings.Contains(body, staticURL("app.js")) || !strings.Contains(body, staticURL("twmp.css")) {
		t.Error("layout doesn't use versioned static URLs")
	}
	if strings.Contains(body, `"/static/app.js"`) {
		t.Error("an unversioned static URL is left")
	}
}
