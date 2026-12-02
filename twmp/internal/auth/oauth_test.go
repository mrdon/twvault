package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/db/testdb"
	"github.com/mrdon/twvault/twmp/internal/users"
)

func profile(email string, verified bool) auth.Profile {
	return auth.Profile{Subject: "sub-" + testdb.Unique(), Email: email, EmailVerified: verified, Name: "Kestrel"}
}

func TestOAuthCreatesThenFindsUser(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	p := profile(testEmail(), true)
	u, err := s.LoginOAuth(ctx, "github", p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if u.DisplayName != "Kestrel" || u.Email != p.Email {
		t.Fatalf("new user = %+v", u)
	}
	again, err := s.LoginOAuth(ctx, "github", p, nil)
	if err != nil || again.ID != u.ID {
		t.Fatalf("second login = %+v, %v", again, err)
	}
}

func TestOAuthLinksByVerifiedEmail(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	email := testEmail()
	existing, err := users.Create(ctx, s.Pool, email, "", "")
	if err != nil {
		t.Fatal(err)
	}
	u, err := s.LoginOAuth(ctx, "google", profile(email, true), nil)
	if err != nil || u.ID != existing.ID {
		t.Fatalf("google login = %+v, %v; want existing user", u, err)
	}
	u, err = s.LoginOAuth(ctx, "github", profile(email, true), nil)
	if err != nil || u.ID != existing.ID {
		t.Fatalf("github login = %+v, %v; want existing user", u, err)
	}
	ids, _ := users.Identities(ctx, s.Pool, existing.ID)
	if len(ids) != 2 {
		t.Fatalf("identities = %+v", ids)
	}
}

func TestOAuthRefusesUnverifiedEmail(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	email := testEmail()
	if _, err := users.Create(ctx, s.Pool, email, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoginOAuth(ctx, "github", profile(email, false), nil); !errors.Is(err, auth.ErrNoVerifiedEmail) {
		t.Fatalf("unverified email linked: %v", err)
	}
}

func TestOAuthLinksToSignedInUser(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	me, _ := users.Create(ctx, s.Pool, testEmail(), "", "")
	other, _ := users.Create(ctx, s.Pool, testEmail(), "", "")
	p := profile(testEmail(), true) // a different address than me's
	u, err := s.LoginOAuth(ctx, "github", p, me)
	if err != nil || u.ID != me.ID {
		t.Fatalf("link = %+v, %v", u, err)
	}
	emails, _ := users.Emails(ctx, s.Pool, me.ID)
	if len(emails) != 2 {
		t.Fatalf("linked provider's address not added: %+v", emails)
	}
	if _, err := s.LoginOAuth(ctx, "github", p, other); !errors.Is(err, auth.ErrIdentityTaken) {
		t.Fatalf("identity stolen by another account: %v", err)
	}
}

// fakeProvider is an OAuth server: /token swaps any code for a token and
// /user answers in GitHub's shape.
func fakeProvider(t *testing.T, email string, ghID int64) (*auth.Provider, *httptest.Server) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("code") != "good-code" || r.FormValue("code_verifier") == "" {
			http.Error(w, "bad code", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "token_type": "bearer"})
	})
	mux.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"id": ghID, "login": "kestrel"})
	})
	mux.HandleFunc("GET /user/emails", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]map[string]any{{"email": email, "primary": true, "verified": true}})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	p := auth.GitHub("id", "secret", "http://localhost/auth/github/callback")
	p.Config.Endpoint = oauth2.Endpoint{AuthURL: srv.URL + "/authorize", TokenURL: srv.URL + "/token"}
	p.Fetch = auth.FetchGitHubFrom(srv.URL)
	return p, srv
}

func TestOAuthRoundTrip(t *testing.T) {
	s := newService(t)
	email := testEmail()
	ghID := time.Now().UnixNano()
	p, _ := fakeProvider(t, email, ghID)

	start := httptest.NewRecorder()
	s.StartOAuth(start, httptest.NewRequest("GET", "/auth/github?next=/account", nil), p, "/account")
	loc, _ := url.Parse(start.Header().Get("Location"))
	state := loc.Query().Get("state")
	if state == "" || loc.Query().Get("code_challenge") == "" {
		t.Fatalf("authorize redirect missing state/PKCE: %s", loc)
	}
	cookie := start.Result().Cookies()[0]

	forged := httptest.NewRequest("GET", "/auth/github/callback?code=good-code&state=wrong", nil)
	forged.AddCookie(cookie)
	if _, _, err := s.FinishOAuth(httptest.NewRecorder(), forged, p); !errors.Is(err, auth.ErrOAuthState) {
		t.Fatalf("forged state accepted: %v", err)
	}

	cb := httptest.NewRequest("GET", "/auth/github/callback?code=good-code&state="+state, nil)
	cb.AddCookie(cookie)
	prof, next, err := s.FinishOAuth(httptest.NewRecorder(), cb, p)
	if err != nil {
		t.Fatal(err)
	}
	if prof.Subject != strconv.FormatInt(ghID, 10) || prof.Email != email || !prof.EmailVerified || next != "/account" {
		t.Fatalf("profile %+v next %q", prof, next)
	}
}
