package web

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/encoding/charmap"

	"github.com/mrdon/twvault/twmp/internal/config"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/saves"
)

const greeting = "\x1b[2J\x1b[1;33mWelcome to TradeWars 2002\xb0\x1b[0m\r\n"

// fakeSessions stands in for the game server: each session greets the
// caller in ANSI and echoes their keys back.
type fakeSessions struct {
	mu   sync.Mutex
	busy bool
	pc   bool // sessions are played through a helper's PC
	// one: the turn is held while the last session is open, as the
	// real lease is (play_takeover_test.go).
	one        bool
	last       *fakeSession
	forwards   []string // "universe user" for each FastForward
	forwardErr error    // what FastForward refuses with, if set
	// forwardSteps, forwardGate and forwardLate shape a fast forward
	// that runs (FastForward).
	forwardSteps []play.ForwardStep
	forwardGate  chan struct{}
	forwardLate  error
	// pool, for LoadSave: the database's part of a load, without the
	// repacked game turns makes (turns' own tests cover that).
	pool *pgxpool.Pool
}

func (f *fakeSessions) LoadSave(ctx context.Context, universeID string, seq int, userID string) error {
	return (&saves.Store{Pool: f.pool}).Load(ctx, saves.Loading{UniverseID: universeID, Seq: seq, ActorID: userID})
}

// HangUpPaused drops the user's suspended lease, as turns does once it
// has saved the call (turns' own tests cover the save).
func (f *fakeSessions) HangUpPaused(ctx context.Context, universeID, userID string) (bool, error) {
	tag, err := f.pool.Exec(ctx, `DELETE FROM universe_turns WHERE universe_id::text = $1 AND user_id::text = $2
		AND suspended_at IS NOT NULL`, universeID, userID)
	return tag.RowsAffected() > 0, err
}

func (f *fakeSessions) Open(_ context.Context, _, _ string) (play.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.busy || f.one && f.last != nil && !f.last.isClosed() {
		return nil, play.ErrBusy
	}
	s := &fakeSession{out: make(chan []byte, 64), hungUp: make(chan struct{}), pc: f.pc, turns: make(chan int, 1)}
	s.out <- []byte(greeting)
	f.last = s
	return s, nil
}

// FastForward records who fast forwarded a game (games_forward_test.go).
// It refuses with forwardErr before any step, reports forwardSteps,
// waits for forwardGate (if set), then fails with forwardLate, if set.
func (f *fakeSessions) FastForward(_ context.Context, universeID, userID string, report func(play.ForwardStep)) error {
	f.mu.Lock()
	if f.busy {
		f.mu.Unlock()
		return play.ErrBusy
	}
	if f.forwardErr != nil {
		f.mu.Unlock()
		return f.forwardErr
	}
	steps, gate, late := f.forwardSteps, f.forwardGate, f.forwardLate
	f.mu.Unlock()
	for _, s := range steps {
		report(s)
	}
	if gate != nil {
		<-gate
	}
	if late != nil {
		return late
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forwards = append(f.forwards, universeID+" "+userID)
	return nil
}

func (f *fakeSessions) session() *fakeSession {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.last
}

type fakeSession struct {
	mu      sync.Mutex
	out     chan []byte
	closed  bool
	hangups int
	hungUp  chan struct{}
	pc      bool
	ending  play.Ending
	turns   chan int
}

func (s *fakeSession) LocalScreen() bool { return s.pc }

func (s *fakeSession) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *fakeSession) Ending() play.Ending {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ending
}

func (s *fakeSession) TurnsLeft() <-chan int { return s.turns }

func (s *fakeSession) Read(p []byte) (int, error) {
	b, ok := <-s.out
	if !ok {
		return 0, io.EOF
	}
	return copy(p, b), nil
}

func (s *fakeSession) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, io.ErrClosedPipe
	}
	s.out <- append([]byte(nil), p...)
	return len(p), nil
}

func (s *fakeSession) Hangup() {
	s.mu.Lock()
	s.hangups++
	s.mu.Unlock()
	s.end("\r\nSaving your game...\r\n")
	close(s.hungUp)
}

// end is the game exiting: a last word, then EOF.
func (s *fakeSession) end(last string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.out <- []byte(last)
		close(s.out)
		s.closed = true
	}
}

// readyGame makes a ready game owned by a new caller and returns its path.
func (st *site) readyGame(t *testing.T, visibility string) (*browser, string) {
	t.Helper()
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())
	f := newGameForm("Play " + uniqueHandle())
	f.Set("visibility", visibility)
	code, loc, _ := owner.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	st.waitReady(t, strings.TrimPrefix(loc, "/games/"))
	return owner, loc
}

// dial opens the game's socket as b, from a page at origin.
func (b *browser) dial(path, origin string) (*websocket.Conn, *http.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := &http.Client{Jar: b.c.Jar, CheckRedirect: b.c.CheckRedirect} // no Timeout: the library forbids it
	return websocket.Dial(ctx, "ws"+strings.TrimPrefix(b.base, "http")+path,
		&websocket.DialOptions{HTTPClient: c, HTTPHeader: http.Header{"Origin": {origin}}})
}

func readFrame(t *testing.T, c *websocket.Conn) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	typ, data, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if typ != websocket.MessageBinary {
		t.Fatalf("frame type %v", typ)
	}
	return string(data)
}

// closedWith reads until the server closes the socket and checks how.
func closedWith(t *testing.T, c *websocket.Conn, code websocket.StatusCode, reason string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		if _, _, err := c.Read(ctx); err != nil {
			var ce websocket.CloseError
			if !errors.As(err, &ce) || ce.Code != code || ce.Reason != reason {
				t.Fatalf("closed with %v, want %d %q", err, code, reason)
			}
			return
		}
	}
}

func TestPlayRoundTrip(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "invite")
	if _, _, body := owner.get(game); !strings.Contains(body, `href="`+game+`/play"`) {
		t.Fatal("no Play button for a member")
	}
	code, _, body := owner.get(game + "/play")
	if code != 200 || !strings.Contains(body, `data-ws="`+game+`/play/ws"`) || !strings.Contains(body, "/static/play.js") {
		t.Fatalf("play page: %d", code)
	}
	// The site bar folds away while playing; its tab brings it back.
	if !strings.Contains(body, `id="sitebar-tab"`) || !strings.Contains(body, `aria-controls="topbar"`) ||
		!strings.Contains(body, `id="topbar"`) || !strings.Contains(body, "/static/sitebar.js") {
		t.Error("play page: no site bar tab")
	}
	c, _, err := owner.dial(game+"/play/ws", st.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	// Raw bytes, CP437 included: the browser decodes them.
	if got := readFrame(t, c); got != greeting {
		t.Fatalf("greeting = %q", got)
	}
	ctx := context.Background()
	if err := c.Write(ctx, websocket.MessageBinary, []byte("T\r")); err != nil {
		t.Fatal(err)
	}
	if got := readFrame(t, c); got != "T\r" {
		t.Fatalf("echo = %q", got)
	}
	if err := c.Write(ctx, websocket.MessageText, []byte("hangup")); err != nil {
		t.Fatal(err)
	}
	// The game's last words still reach the screen before the close.
	if got := readFrame(t, c); !strings.Contains(got, "Saving") {
		t.Fatalf("after hangup = %q", got)
	}
	closedWith(t, c, websocket.StatusNormalClosure, msgHungUp)
	s := st.sessions.session()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hangups != 1 {
		t.Errorf("hangups = %d", s.hangups)
	}
}

// Through a helper, the screen is the PC's, rendered as UTF-8: the page
// is told so before any of it arrives.
func TestPlayHelperScreen(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "invite")
	st.sessions.mu.Lock()
	st.sessions.pc = true
	st.sessions.mu.Unlock()
	c, _, err := owner.dial(game+"/play/ws", st.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	typ, data, err := c.Read(ctx)
	if err != nil || typ != websocket.MessageText || string(data) != msgPCScreen {
		t.Fatalf("first frame = %v %q %v", typ, data, err)
	}
	if got := readFrame(t, c); got != greeting {
		t.Fatalf("screen = %q", got)
	}
}

func TestPlayClosingTheTabHangsUp(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "invite")
	c, _, err := owner.dial(game+"/play/ws", st.URL)
	if err != nil {
		t.Fatal(err)
	}
	readFrame(t, c)
	c.CloseNow() // no close handshake, as when a tab is killed
	select {
	case <-st.sessions.session().hungUp:
	case <-time.After(5 * time.Second):
		t.Fatal("no hangup after the socket closed")
	}
}

// A player who quits is told they logged off, with their turns left when
// the game showed them; "Game over" is only for a game that threw them
// out.
func TestPlayGameEnds(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "invite")
	for _, c := range []struct {
		end  play.Ending
		want string
	}{
		{play.Ending{}, "You logged off. Your progress is saved."},
		{play.Ending{TurnsLeft: 58, HasTurns: true}, "You logged off. Your progress is saved: 58 turns left today."},
		{play.Ending{TurnsLeft: 1, HasTurns: true}, "You logged off. Your progress is saved: 1 turn left today."},
		{play.Ending{HasTurns: true, Destroyed: true}, "Game over: your ship was destroyed. Your progress is saved."},
		// Called again the day the ship was destroyed: the game said how
		// long it keeps them out, and exited.
		{play.Ending{LockedOut: 1}, "Your ship was destroyed. You can play again tomorrow."},
		{play.Ending{LockedOut: 2}, "Your ship was destroyed. You can play again in 2 days."},
	} {
		ws, _, err := owner.dial(game+"/play/ws", st.URL)
		if err != nil {
			t.Fatal(err)
		}
		readFrame(t, ws)
		sess := st.sessions.session()
		sess.mu.Lock()
		sess.ending = c.end
		sess.mu.Unlock()
		sess.end("Thanks for playing\r\n")
		readFrame(t, ws)
		closedWith(t, ws, websocket.StatusNormalClosure, c.want)
		ws.CloseNow()
	}
}

func TestPlayRefusals(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "public")

	// Signed out: sent to sign in, and no socket.
	anon := st.browser(t)
	if code, loc, _ := anon.get(game + "/play"); code != http.StatusSeeOther || !strings.HasPrefix(loc, "/signin") {
		t.Fatalf("signed out page: %d %s", code, loc)
	}
	if _, resp, err := anon.dial(game+"/play/ws", st.URL); err == nil || resp == nil || resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("signed out socket: %v", err)
	}
	// Another site's page can't open a game with the caller's cookies.
	if _, resp, err := owner.dial(game+"/play/ws", "https://evil.example"); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin socket: %v", err)
	}

	// A caller who hasn't joined this public game gets the message.
	other := st.browser(t)
	st.signInByEmail(t, other, uniqueEmail(), uniqueHandle())
	if _, _, body := other.get(game); strings.Contains(body, game+"/play") {
		t.Error("Play button shown to a non-member")
	}
	if code, _, body := other.get(game + "/play"); code != http.StatusForbidden || !strings.Contains(body, "Join this game first") || strings.Contains(body, "data-ws") {
		t.Fatalf("non-member page: %d", code)
	}
	c, _, err := other.dial(game+"/play/ws", st.URL)
	if err != nil {
		t.Fatal(err)
	}
	closedWith(t, c, closeNotMember, msgNotMember)

	// Someone else's turn.
	st.sessions.mu.Lock()
	st.sessions.busy = true
	st.sessions.mu.Unlock()
	c, _, err = owner.dial(game+"/play/ws", st.URL)
	if err != nil {
		t.Fatal(err)
	}
	closedWith(t, c, closeBusy, msgBusy)
}

// TestPlayOff: with no game sessions the Play page doesn't exist.
func TestPlayOff(t *testing.T) {
	st := newSite(t)
	owner, game := st.readyGame(t, "invite")
	srv, err := New(&config.Config{BaseURL: mustURL(st.URL), Settings: map[string]int{}}, st.svc, st.mail, nil, st.games, nil)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) (int, string) {
		req := httptest.NewRequest(http.MethodGet, st.URL+path, nil)
		for _, ck := range owner.c.Jar.Cookies(mustURL(st.URL)) {
			req.AddCookie(ck)
		}
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	if code, body := get(game); code != 200 || strings.Contains(body, game+"/play") {
		t.Fatalf("game page: %d", code)
	}
	if code, _ := get(game + "/play"); code != http.StatusNotFound {
		t.Fatalf("play page: %d", code)
	}
}

func mustURL(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}

// TestDosTermCP437 keeps the browser's CP437 table (static/dosterm.js)
// the same as the one twvault's terminal filter uses.
func TestDosTermCP437(t *testing.T) {
	src, err := staticFS.ReadFile("static/dosterm.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)const HIGH = (.*?);`).FindSubmatch(src)
	if m == nil {
		t.Fatal("no HIGH table")
	}
	var js strings.Builder
	for _, lit := range regexp.MustCompile(`"([^"]*)"`).FindAllSubmatch(m[1], -1) {
		js.WriteString(strings.ReplaceAll(string(lit[1]), ` `, " "))
	}
	var want strings.Builder
	for i := 0x80; i < 0x100; i++ {
		want.WriteRune(charmap.CodePage437.DecodeByte(byte(i)))
	}
	if js.String() != want.String() {
		t.Errorf("dosterm.js CP437 table\n got %q\nwant %q", js.String(), want.String())
	}
}
