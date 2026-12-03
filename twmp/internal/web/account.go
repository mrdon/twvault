package web

import (
	"errors"
	"net/http"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/users"
)

func (s *Server) accountRoutes(mux *http.ServeMux) {
	mux.Handle("GET /welcome", auth.RequireUser(http.HandlerFunc(s.welcomePage)))
	mux.Handle("POST /welcome", auth.RequireUser(http.HandlerFunc(s.welcomeSave)))
	mux.Handle("GET /account", auth.RequireUser(http.HandlerFunc(s.accountPage)))
	mux.Handle("POST /account/profile", auth.RequireUser(http.HandlerFunc(s.accountSave)))
	mux.Handle("POST /account/sessions/{id}/revoke", auth.RequireUser(http.HandlerFunc(s.sessionRevoke)))
	mux.Handle("POST /account/identities/{id}/unlink", auth.RequireUser(http.HandlerFunc(s.identityUnlink)))
}

func (s *Server) welcomePage(w http.ResponseWriter, r *http.Request) {
	p := auth.From(r.Context())
	if p.User.Handle != "" {
		http.Redirect(w, r, "/account", http.StatusSeeOther)
		return
	}
	s.render(w, r, http.StatusOK, "welcome", page{Title: "Pick your handle",
		Data: map[string]string{"Handle": "", "Next": auth.SafeNext(r.URL.Query().Get("next"))}})
}

// welcomeSave claims the caller's handle on first sign-in. Handles can be
// changed later from the account page.
func (s *Server) welcomeSave(w http.ResponseWriter, r *http.Request) {
	p := auth.From(r.Context())
	h := r.PostFormValue("handle")
	if _, err := users.SetHandle(r.Context(), s.auth.Pool, p.User.ID, h); err != nil {
		s.render(w, r, http.StatusBadRequest, "welcome", page{Title: "Pick your handle",
			Error: handleProblem(err), Data: map[string]string{"Handle": h, "Next": auth.SafeNext(r.PostFormValue("next"))}})
		return
	}
	dest := auth.SafeNext(r.PostFormValue("next"))
	if dest == "" {
		dest = "/games"
	}
	http.Redirect(w, r, dest, http.StatusSeeOther)
}

func handleProblem(err error) string {
	for _, known := range []error{users.ErrHandleTaken, users.ErrHandleInvalid, users.ErrHandleReserved} {
		if errors.Is(err, known) {
			return known.Error() + "."
		}
	}
	log.Error("twmp: set handle", "err", err)
	return "Couldn't save that handle. Please try again."
}

type accountData struct {
	Emails     []users.Email
	Identities []users.Identity
	Sessions   []auth.Session
	Providers  []*auth.Provider
	Handle     string
	Display    string
}

func (s *Server) accountPage(w http.ResponseWriter, r *http.Request) {
	s.showAccount(w, r, http.StatusOK, "", "", "")
}

func (s *Server) showAccount(w http.ResponseWriter, r *http.Request, status int, handle, display, problem string) {
	p := auth.From(r.Context())
	ctx := r.Context()
	d := accountData{Providers: s.providers, Handle: p.User.Handle, Display: p.User.DisplayName}
	if handle != "" {
		d.Handle, d.Display = handle, display
	}
	var err error
	if d.Emails, err = users.Emails(ctx, s.auth.Pool, p.User.ID); err == nil {
		if d.Identities, err = users.Identities(ctx, s.auth.Pool, p.User.ID); err == nil {
			d.Sessions, err = s.auth.Sessions(ctx, p.User.ID)
		}
	}
	if err != nil {
		log.Error("twmp: account page", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load your account. Please try again.")
		return
	}
	s.render(w, r, status, "account", page{Title: "Your account", Nav: "account", Error: problem, Data: d})
}

func (s *Server) accountSave(w http.ResponseWriter, r *http.Request) {
	p := auth.From(r.Context())
	handle, display := r.PostFormValue("handle"), r.PostFormValue("display_name")
	if handle != p.User.Handle {
		if _, err := users.SetHandle(r.Context(), s.auth.Pool, p.User.ID, handle); err != nil {
			s.showAccount(w, r, http.StatusBadRequest, handle, display, handleProblem(err))
			return
		}
	}
	if err := users.SetDisplayName(r.Context(), s.auth.Pool, p.User.ID, display); err != nil {
		s.showAccount(w, r, http.StatusBadRequest, handle, display, err.Error()+".")
		return
	}
	http.Redirect(w, r, "/account?ok=profile", http.StatusSeeOther)
}

func (s *Server) sessionRevoke(w http.ResponseWriter, r *http.Request) {
	p := auth.From(r.Context())
	id := r.PathValue("id")
	if !validID(id) {
		http.NotFound(w, r)
		return
	}
	if id == p.Session.ID {
		s.signout(w, r)
		return
	}
	if err := s.auth.RevokeSession(r.Context(), p.User.ID, id); err != nil {
		log.Error("twmp: revoke session", "err", err)
	}
	http.Redirect(w, r, "/account?ok=session", http.StatusSeeOther)
}

// identityUnlink removes a social login. The caller can always still sign
// in by email link, since every account has a verified address.
func (s *Server) identityUnlink(w http.ResponseWriter, r *http.Request) {
	p := auth.From(r.Context())
	if !validID(r.PathValue("id")) {
		http.NotFound(w, r)
		return
	}
	if err := users.Unlink(r.Context(), s.auth.Pool, p.User.ID, r.PathValue("id")); err != nil {
		log.Error("twmp: unlink identity", "err", err)
	}
	http.Redirect(w, r, "/account?ok=unlinked", http.StatusSeeOther)
}
