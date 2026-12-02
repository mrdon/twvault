package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// signedIn makes a user and a session, returning the session cookie.
func signedIn(t *testing.T, s *auth.Service) (*users.User, *http.Cookie) {
	t.Helper()
	u, err := users.Create(context.Background(), s.Pool, testEmail(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	if err := s.SignIn(w, httptest.NewRequest("POST", "/", nil), u); err != nil {
		t.Fatal(err)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == auth.SessionCookie {
			if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
				t.Fatalf("session cookie flags: %+v", c)
			}
			return u, c
		}
	}
	t.Fatal("no session cookie set")
	return nil, nil
}

func whoami(s *auth.Service, mw func(http.Handler) http.Handler) http.Handler {
	return s.LoadSession(mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(auth.From(r.Context()).User.ID))
	})))
}

func get(h http.Handler, path string, c *http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	if c != nil {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestSessionsAndRequireUser(t *testing.T) {
	s := newService(t)
	u, cookie := signedIn(t, s)
	h := whoami(s, auth.RequireUser)

	if w := get(h, "/account", cookie); w.Code != 200 || w.Body.String() != u.ID {
		t.Fatalf("signed in: %d %q", w.Code, w.Body)
	}
	w := get(h, "/account", nil)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/signin?next="+url.QueryEscape("/account") {
		t.Fatalf("signed out: %d %s", w.Code, w.Header().Get("Location"))
	}
	if w := get(h, "/account", &http.Cookie{Name: auth.SessionCookie, Value: "forged"}); w.Code != http.StatusSeeOther {
		t.Fatalf("forged cookie: %d", w.Code)
	}

	sessions, err := s.Sessions(context.Background(), u.ID)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions = %v, %v", sessions, err)
	}
	if err := s.RevokeSession(context.Background(), u.ID, sessions[0].ID); err != nil {
		t.Fatal(err)
	}
	if w := get(h, "/account", cookie); w.Code != http.StatusSeeOther {
		t.Fatalf("revoked session still works: %d", w.Code)
	}
}

func TestDisablingEndsSessions(t *testing.T) {
	s := newService(t)
	u, cookie := signedIn(t, s)
	if err := users.SetDisabled(context.Background(), s.Pool, u.ID, true); err != nil {
		t.Fatal(err)
	}
	if w := get(whoami(s, auth.RequireUser), "/", cookie); w.Code != http.StatusSeeOther {
		t.Fatalf("disabled user's session still works: %d", w.Code)
	}
}

func TestRequireRole(t *testing.T) {
	s := newService(t)
	u, cookie := signedIn(t, s)
	h := whoami(s, auth.RequireRole(users.RoleAdmin))

	if w := get(h, "/admin", cookie); w.Code != http.StatusForbidden {
		t.Fatalf("non-admin: %d", w.Code)
	}
	if w := get(h, "/admin", nil); w.Code != http.StatusSeeOther {
		t.Fatalf("signed out: %d", w.Code)
	}
	if _, err := users.GrantRole(context.Background(), s.Pool, u.ID, users.RoleAdmin, nil); err != nil {
		t.Fatal(err)
	}
	if w := get(h, "/admin", cookie); w.Code != 200 {
		t.Fatalf("admin: %d", w.Code)
	}
	if w := get(whoami(s, auth.RequireRole(users.RoleUser)), "/", cookie); w.Code != 200 {
		t.Fatalf("implicit user role: %d", w.Code)
	}
}

func TestCSRF(t *testing.T) {
	s := newService(t)
	h := s.CSRF(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(auth.CSRFToken(r.Context())))
	}))
	// A GET hands out the token cookie.
	w := get(h, "/signin", nil)
	var tok *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == auth.CSRFCookie {
			tok = c
		}
	}
	if tok == nil || w.Body.String() != tok.Value {
		t.Fatalf("no CSRF cookie/token: %v %q", tok, w.Body)
	}

	post := func(form string, headers map[string]string) int {
		r := httptest.NewRequest("POST", "/signin/email", strings.NewReader(form))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(tok)
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if c := post("email=x", nil); c != http.StatusForbidden {
		t.Errorf("missing token: %d", c)
	}
	if c := post("csrf=wrong", nil); c != http.StatusForbidden {
		t.Errorf("wrong token: %d", c)
	}
	if c := post("csrf="+tok.Value, nil); c != 200 {
		t.Errorf("good token: %d", c)
	}
	if c := post("csrf="+tok.Value, map[string]string{"Sec-Fetch-Site": "cross-site"}); c != http.StatusForbidden {
		t.Errorf("cross-site request with token: %d", c)
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "172.17.0.1:5555"
	if got := auth.ClientIP(r); got != "172.17.0.1" {
		t.Errorf("no proxy: %q", got)
	}
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.9")
	if got := auth.ClientIP(r); got != "203.0.113.9" {
		t.Errorf("proxied: %q", got)
	}
}
