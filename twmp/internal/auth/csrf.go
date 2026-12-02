package auth

import (
	"context"
	"crypto/subtle"
	"net/http"
)

// CSRFCookie holds the double-submit token. Forms echo it in a hidden
// "csrf" field (see the csrfField template helper).
const (
	CSRFCookie = "twmp_csrf"
	CSRFField  = "csrf"
	CSRFHeader = "X-CSRF-Token"
)

type csrfKey struct{}

// CSRFToken returns the token for forms on this request.
func CSRFToken(ctx context.Context) string {
	t, _ := ctx.Value(csrfKey{}).(string)
	return t
}

// CSRF protects every state-changing request two ways: Go's
// CrossOriginProtection rejects cross-site requests by their
// Sec-Fetch-Site/Origin headers (every current browser), and a
// double-submit token covers older browsers that send neither. Signed-out
// forms (the email sign-in form) are covered too, since the token
// cookie doesn't depend on a session.
func (s *Service) CSRF(next http.Handler) http.Handler {
	cop := http.NewCrossOriginProtection()
	check := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := s.ensureCSRFCookie(w, r)
		if !safeMethod(r.Method) {
			got := r.Header.Get(CSRFHeader)
			if got == "" {
				got = r.PostFormValue(CSRFField)
			}
			if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
				http.Error(w, "This form expired. Go back, reload the page and try again.", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), csrfKey{}, token)))
	})
	return cop.Handler(check)
}

func (s *Service) ensureCSRFCookie(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(CSRFCookie); err == nil && len(c.Value) >= 32 {
		return c.Value
	}
	raw, _ := newToken()
	http.SetCookie(w, &http.Cookie{Name: CSRFCookie, Value: raw, Path: "/",
		HttpOnly: true, Secure: s.SecureCookie, SameSite: http.SameSiteLaxMode})
	return raw
}

func safeMethod(m string) bool {
	return m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions
}
