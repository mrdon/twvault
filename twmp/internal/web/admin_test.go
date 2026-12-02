package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/users"
)

func TestAdminPagesAndActions(t *testing.T) {
	st := newSite(t)
	adminB, userB := st.browser(t), st.browser(t)
	adminEmail, userEmail := uniqueEmail(), uniqueEmail()
	st.signInByEmail(t, adminB, adminEmail, uniqueHandle())
	userHandle := uniqueHandle()
	st.signInByEmail(t, userB, userEmail, userHandle)

	if code, _, _ := adminB.get("/admin"); code != http.StatusForbidden {
		t.Fatalf("/admin before grant: %d", code)
	}
	grantAdmin(t, st, adminEmail)
	for _, p := range []string{"/admin", "/admin/users", "/admin/users?q=" + userHandle, "/admin/audit"} {
		code, _, body := adminB.get(p)
		if code != 200 {
			t.Fatalf("GET %s: %d", p, code)
		}
		if strings.Contains(p, "?q=") && !strings.Contains(body, userHandle) {
			t.Fatalf("search didn't find %s", userHandle)
		}
	}
	target, _ := users.ByEmail(context.Background(), st.svc.Pool, userEmail)
	path := "/admin/users/" + target.ID

	if code, _, _ := userB.get("/admin/users"); code != http.StatusForbidden {
		t.Fatalf("non-admin saw users: %d", code)
	}
	if code, _, _ := userB.post(path+"/roles", url.Values{"role": {"admin"}, "action": {"grant"}}); code != http.StatusForbidden {
		t.Fatalf("non-admin granted a role: %d", code)
	}

	if code, loc, _ := adminB.post(path+"/roles", url.Values{"role": {"moderator"}, "action": {"grant"}}); code != http.StatusSeeOther {
		t.Fatalf("grant: %d %s", code, loc)
	}
	if roles, _ := users.Roles(context.Background(), st.svc.Pool, target.ID); len(roles) != 1 || roles[0] != "moderator" {
		t.Fatalf("roles = %v", roles)
	}
	if code, _, _ := adminB.post(path+"/disable", nil); code != http.StatusSeeOther {
		t.Fatalf("disable: %d", code)
	}
	if code, _, _ := userB.get("/account"); code != http.StatusSeeOther {
		t.Fatalf("disabled user still signed in: %d", code)
	}
	code, _, body := adminB.get(path)
	if code != 200 || !strings.Contains(body, "user.disable") || !strings.Contains(body, "role.grant") {
		t.Fatalf("user page audit: %d", code)
	}
	if code, _, _ := adminB.get("/admin/users/not-a-uuid"); code != http.StatusNotFound {
		t.Fatalf("bad id: %d", code)
	}
}

func TestOAuthCallbackOverHTTP(t *testing.T) {
	email := uniqueEmail()
	// A fresh GitHub id each run: the shared test database keeps identities.
	ghID := time.Now().UnixNano()
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "token_type": "bearer"})
		case "/user":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": ghID, "login": "nova", "name": "Nova"})
		case "/user/emails":
			_ = json.NewEncoder(w).Encode([]map[string]any{{"email": email, "primary": true, "verified": true}})
		}
	}))
	defer fake.Close()
	p := auth.GitHub("id", "secret", "")
	p.Config.Endpoint = oauth2.Endpoint{AuthURL: fake.URL + "/authorize", TokenURL: fake.URL + "/token"}
	p.Fetch = auth.FetchGitHubFrom(fake.URL)
	st := newSite(t, p)
	p.Config.RedirectURL = st.URL + "/auth/github/callback"

	// The account holder exists already (email sign-in); GitHub links by email.
	b := st.browser(t)
	handle := uniqueHandle()
	st.signInByEmail(t, b, email, handle)
	b.post("/signout", nil)

	_, _, body := b.get("/signin")
	if !strings.Contains(body, "Continue with GitHub") {
		t.Fatal("GitHub button missing")
	}
	_, loc, _ := b.get("/auth/github?next=/account")
	u, _ := url.Parse(loc)
	code, loc, _ := b.get("/auth/github/callback?code=x&state=" + u.Query().Get("state"))
	if code != http.StatusSeeOther || loc != "/account" {
		t.Fatalf("callback: %d %s", code, loc)
	}
	if _, _, body := b.get("/account"); !strings.Contains(body, handle) || !strings.Contains(body, "github") {
		t.Fatal("GitHub sign-in didn't land on the existing account")
	}
}
