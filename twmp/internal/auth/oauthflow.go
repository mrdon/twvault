package auth

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"golang.org/x/oauth2"
)

// oauthCookie carries state, PKCE verifier and the post-login path
// through the provider round trip. It's scoped to /auth/ and lives ten
// minutes. SameSite=Lax still sends it on the provider's top-level
// redirect back to us.
const oauthCookie = "twmp_oauth"

// ErrOAuthState means the callback didn't match a sign-in we started:
// a forged callback, or a sign-in left open too long.
var ErrOAuthState = errors.New("that sign-in attempt expired; please try again")

// StartOAuth redirects to the provider's consent page.
func (s *Service) StartOAuth(w http.ResponseWriter, r *http.Request, p *Provider, next string) {
	state, _ := newToken()
	verifier := oauth2.GenerateVerifier()
	http.SetCookie(w, &http.Cookie{
		Name: oauthCookie, Value: state + "." + verifier + "." + SafeNext(next),
		Path: "/auth/", MaxAge: 600, HttpOnly: true, Secure: s.SecureCookie, SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, p.Config.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier)), http.StatusFound)
}

// FinishOAuth checks the callback's state, exchanges the code and reads
// the profile. It returns the path to continue to after sign-in.
func (s *Service) FinishOAuth(w http.ResponseWriter, r *http.Request, p *Provider) (Profile, string, error) {
	c, err := r.Cookie(oauthCookie)
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Path: "/auth/", MaxAge: -1,
		HttpOnly: true, Secure: s.SecureCookie, SameSite: http.SameSiteLaxMode})
	if err != nil {
		return Profile{}, "", ErrOAuthState
	}
	parts := strings.SplitN(c.Value, ".", 3)
	q := r.URL.Query()
	if len(parts) != 3 || q.Get("state") == "" ||
		subtle.ConstantTimeCompare([]byte(parts[0]), []byte(q.Get("state"))) != 1 {
		return Profile{}, "", ErrOAuthState
	}
	if e := q.Get("error"); e != "" {
		return Profile{}, "", errors.New("the sign-in was cancelled (" + e + ")")
	}
	tok, err := p.Config.Exchange(r.Context(), q.Get("code"), oauth2.VerifierOption(parts[1]))
	if err != nil {
		return Profile{}, "", err
	}
	prof, err := p.Fetch(r.Context(), p.Config.Client(r.Context(), tok))
	return prof, parts[2], err
}
