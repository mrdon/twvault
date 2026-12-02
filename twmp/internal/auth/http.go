package auth

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// SessionCookie holds the raw session token.
const SessionCookie = "twmp_session"

// Principal is the signed-in caller for one request.
type Principal struct {
	User    *users.User
	Session *Session
	Roles   []string
}

// HasRole reports whether the caller holds role. Everyone signed in holds
// the implicit "user" role.
func (p *Principal) HasRole(role string) bool {
	if p == nil {
		return false
	}
	return role == users.RoleUser || slices.Contains(p.Roles, role)
}

type principalKey struct{}

// From returns the caller, or nil when signed out.
func From(ctx context.Context) *Principal {
	p, _ := ctx.Value(principalKey{}).(*Principal)
	return p
}

// WithPrincipal attaches a caller to a context (tests use it directly).
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// LoadSession resolves the session cookie on every request. A stale or
// revoked cookie is cleared so the browser stops sending it.
func (s *Service) LoadSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(SessionCookie)
		if err != nil || c.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		sess, u, err := s.lookup(r.Context(), c.Value)
		if err != nil {
			if err != errNoSession {
				log.Error("twmp: session lookup", "err", err)
			}
			s.clearCookie(w, SessionCookie)
			next.ServeHTTP(w, r)
			return
		}
		roles, err := users.Roles(r.Context(), s.Pool, u.ID)
		if err != nil {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		p := &Principal{User: u, Session: sess, Roles: roles}
		next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
	})
}

// SignIn starts a session for u and sets its cookie.
func (s *Service) SignIn(w http.ResponseWriter, r *http.Request, u *users.User) error {
	raw, err := s.CreateSession(r.Context(), u.ID, r.UserAgent(), ClientIP(r))
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookie, Value: raw, Path: "/",
		Expires: time.Now().Add(s.SessionTTL), MaxAge: int(s.SessionTTL.Seconds()),
		HttpOnly: true, Secure: s.SecureCookie, SameSite: http.SameSiteLaxMode,
	})
	return nil
}

// SignOut revokes the current session and clears its cookie.
func (s *Service) SignOut(w http.ResponseWriter, r *http.Request) error {
	if p := From(r.Context()); p != nil {
		if err := s.RevokeSession(r.Context(), p.User.ID, p.Session.ID); err != nil {
			return err
		}
	}
	s.clearCookie(w, SessionCookie)
	return nil
}

func (s *Service) clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.SecureCookie, SameSite: http.SameSiteLaxMode})
}

// RequireUser lets only signed-in callers through. Page requests go to
// the sign-in page and come back afterwards; other requests get a 401.
func RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if From(r.Context()) == nil {
			denySignedOut(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireRole lets only callers holding role through. Roles are checked
// against the database on every request (LoadSession reads them), so a
// revoked role takes effect immediately.
func RequireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p := From(r.Context())
			switch {
			case p == nil:
				denySignedOut(w, r)
			case !p.HasRole(role):
				http.Error(w, "You don't have access to this page.", http.StatusForbidden)
			default:
				next.ServeHTTP(w, r)
			}
		})
	}
}

func denySignedOut(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Sign in first.", http.StatusUnauthorized)
		return
	}
	http.Redirect(w, r, "/signin?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
}

// ClientIP is the caller's address for rate limits and the session list.
// Dokku's nginx sets X-Forwarded-For; the last entry is the one the
// nearest proxy added, so a client can't spoof it by sending its own.
func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
