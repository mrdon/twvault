package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/mail"
	"github.com/mrdon/twvault/twmp/internal/users"
)

func (s *Server) signinRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /signin", s.signinPage)
	mux.HandleFunc("POST /signin/email", s.signinEmail)
	mux.HandleFunc("GET /signin/sent", s.signinSent)
	mux.HandleFunc("GET /signin/link", s.magicConfirm)
	mux.HandleFunc("POST /signin/link", s.magicConsume)
	mux.HandleFunc("GET /auth/{provider}", s.oauthStart)
	mux.HandleFunc("GET /auth/{provider}/callback", s.oauthCallback)
	mux.HandleFunc("POST /signout", s.signout)
	if s.cfg.Dev {
		// Never registered in production: config refuses TWMP_DEV unless
		// the site's base URL is localhost.
		mux.HandleFunc("POST /signin/dev", s.devLogin)
		log.Warn("twmp: dev login is enabled (TWMP_DEV)")
	}
}

type signinData struct {
	Next      string
	Email     string
	Providers []*auth.Provider
}

func (s *Server) signinPage(w http.ResponseWriter, r *http.Request) {
	if auth.From(r.Context()) != nil {
		http.Redirect(w, r, "/account", http.StatusSeeOther)
		return
	}
	s.showSignin(w, r, http.StatusOK, "", "")
}

func (s *Server) showSignin(w http.ResponseWriter, r *http.Request, status int, email, problem string) {
	next := auth.SafeNext(r.FormValue("next"))
	s.render(w, r, status, "signin", page{Title: "Sign in", Nav: "signin", Error: problem,
		Data: signinData{Next: next, Email: email, Providers: s.providers}})
}

// signinEmail mails a one-time link. It answers the same way whether or
// not the address has an account, so the form can't be used to find out
// who plays here.
func (s *Server) signinEmail(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Dev && s.cfg.SMTP.Host == "" {
		s.devLogin(w, r) // no mail to send: sign straight in
		return
	}
	email := r.PostFormValue("email")
	next := r.PostFormValue("next")
	raw, err := s.auth.IssueMagicLink(r.Context(), email, auth.ClientIP(r), next)
	switch {
	case errors.Is(err, auth.ErrRateLimited):
		s.showSignin(w, r, http.StatusTooManyRequests, email, err.Error())
		return
	case err != nil:
		s.showSignin(w, r, http.StatusBadRequest, email, "That doesn't look like an email address. Check it and try again.")
		return
	}
	link := s.cfg.BaseURL.String() + "/signin/link?t=" + url.QueryEscape(raw)
	msg := mail.Message{To: email, Subject: "Your TW Kelvin sign-in link", Body: magicBody(link)}
	if err := s.mail.Send(r.Context(), msg); err != nil {
		log.Error("twmp: sending sign-in link", "err", err)
		s.showSignin(w, r, http.StatusBadGateway, email, "We couldn't send the email just now. Please try again in a minute.")
		return
	}
	http.Redirect(w, r, "/signin/sent", http.StatusSeeOther)
}

func magicBody(link string) string {
	return fmt.Sprintf(`Here is your link to sign in to TW Kelvin:

%s

It works once and expires in 15 minutes.

If you didn't ask for this, ignore this email; nobody can sign in without the link.

-- The Sysop
`, link)
}

func (s *Server) signinSent(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "signin_sent", page{Title: "Check your email"})
}

// magicConfirm shows a "Sign in" button for a link from an email. It
// doesn't sign in on GET, because mail scanners open links to check them.
func (s *Server) magicConfirm(w http.ResponseWriter, r *http.Request) {
	tok := r.URL.Query().Get("t")
	email, err := s.auth.PeekMagicLink(r.Context(), tok)
	if err != nil {
		s.errorPage(w, r, http.StatusGone, auth.ErrLinkInvalid.Error()+". You can ask for a new one on the sign-in page.")
		return
	}
	s.render(w, r, http.StatusOK, "magic", page{Title: "Sign in", Data: map[string]string{"Token": tok, "Email": email}})
}

func (s *Server) magicConsume(w http.ResponseWriter, r *http.Request) {
	u, next, err := s.auth.ConsumeMagicLink(r.Context(), r.PostFormValue("t"))
	if err != nil {
		s.signinFailed(w, r, err)
		return
	}
	s.finishSignin(w, r, u, next)
}

func (s *Server) oauthStart(w http.ResponseWriter, r *http.Request) {
	p := s.provider(r.PathValue("provider"))
	if p == nil {
		http.NotFound(w, r)
		return
	}
	s.auth.StartOAuth(w, r, p, r.URL.Query().Get("next"))
}

func (s *Server) oauthCallback(w http.ResponseWriter, r *http.Request) {
	p := s.provider(r.PathValue("provider"))
	if p == nil {
		http.NotFound(w, r)
		return
	}
	prof, next, err := s.auth.FinishOAuth(w, r, p)
	if err != nil {
		log.Warn("twmp: oauth callback", "provider", p.Name, "err", err)
		s.signinFailed(w, r, err)
		return
	}
	var current *users.User
	if pr := auth.From(r.Context()); pr != nil {
		current = pr.User
	}
	u, err := s.auth.LoginOAuth(r.Context(), p.Name, prof, current)
	if err != nil {
		s.signinFailed(w, r, err)
		return
	}
	if current != nil {
		// Linking from the account page: the session already exists.
		http.Redirect(w, r, "/account?ok=linked", http.StatusSeeOther)
		return
	}
	s.finishSignin(w, r, u, next)
}

func (s *Server) devLogin(w http.ResponseWriter, r *http.Request) {
	u, err := s.auth.DevLogin(r.Context(), r.PostFormValue("email"))
	if err != nil {
		s.signinFailed(w, r, err)
		return
	}
	s.finishSignin(w, r, u, r.PostFormValue("next"))
}

func (s *Server) finishSignin(w http.ResponseWriter, r *http.Request, u *users.User, next string) {
	if err := s.auth.SignIn(w, r, u); err != nil {
		log.Error("twmp: sign in", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Something went wrong signing you in. Please try again.")
		return
	}
	dest := auth.SafeNext(next)
	switch {
	case u.Handle == "" && dest != "":
		// Carry where they were going (e.g. an invite) past the handle.
		dest = "/welcome?next=" + url.QueryEscape(dest)
	case u.Handle == "":
		dest = "/welcome"
	case dest == "":
		dest = "/games"
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
}

// signinFailed explains known problems and hides unexpected ones.
func (s *Server) signinFailed(w http.ResponseWriter, r *http.Request, err error) {
	for _, known := range []error{auth.ErrDisabled, auth.ErrLinkInvalid, auth.ErrNoVerifiedEmail,
		auth.ErrIdentityTaken, auth.ErrOAuthState} {
		if errors.Is(err, known) {
			s.errorPage(w, r, http.StatusForbidden, known.Error()+".")
			return
		}
	}
	log.Error("twmp: sign in failed", "err", err)
	s.errorPage(w, r, http.StatusBadGateway, "Sign-in didn't work. Please try again, or use an email link instead.")
}

func (s *Server) signout(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.SignOut(w, r); err != nil {
		log.Error("twmp: sign out", "err", err)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
