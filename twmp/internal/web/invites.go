package web

import (
	"errors"
	"net/http"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// A private game is joined through its invite link: one link per game,
// shown to its owner until revoked or replaced, like a Discord invite.
// Public games can also be joined from Browse or the game's page.

func (s *Server) newInvite(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	if _, err := universes.NewInvite(r.Context(), s.auth.Pool, u.ID); err != nil {
		log.Error("twmp: new invite", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't make an invite link. Please try again.")
		return
	}
	http.Redirect(w, r, "/games/"+u.ID+"/edit", http.StatusSeeOther)
}

func (s *Server) revokeInvite(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	if err := universes.RevokeInvite(r.Context(), s.auth.Pool, u.ID); err != nil {
		log.Error("twmp: revoke invite", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't revoke the link. Please try again.")
		return
	}
	http.Redirect(w, r, editURL(u.ID, "revoked"), http.StatusSeeOther)
}

// inviteURL is the universe's invite link, "" if it has none.
func (s *Server) inviteURL(r *http.Request, id string) string {
	tok, err := universes.InviteToken(r.Context(), s.auth.Pool, id)
	if err != nil {
		log.Error("twmp: invite token", "err", err)
	}
	if tok == "" {
		return ""
	}
	return s.cfg.BaseURL.String() + "/join?t=" + tok
}

// joinPublic joins a listed game from Browse or its page.
func (s *Server) joinPublic(w http.ResponseWriter, r *http.Request) {
	u := s.loadGame(w, r)
	if u == nil {
		return
	}
	s.join(w, r, u)
}

func (s *Server) join(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	if u.Status != universes.StatusReady {
		s.errorPage(w, r, http.StatusConflict, "That game isn't ready yet. Try again in a minute.")
		return
	}
	err := universes.Join(r.Context(), s.auth.Pool, u.ID, auth.From(r.Context()).User.ID)
	if errors.Is(err, universes.ErrOver) {
		s.errorPage(w, r, http.StatusConflict, "That game is over.")
		return
	}
	if errors.Is(err, universes.ErrRivalNamed) {
		s.errorPage(w, r, http.StatusConflict, sentence(err.Error()))
		return
	}
	if err != nil {
		log.Error("twmp: join game", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't join the game. Please try again.")
		return
	}
	http.Redirect(w, r, "/games/"+u.ID+"?ok=joined", http.StatusSeeOther)
}

// joinInvitePage shows the game an invite link is for and one button.
// Joining is a POST, so link scanners can't join for you.
func (s *Server) joinInvitePage(w http.ResponseWriter, r *http.Request) {
	tok := r.URL.Query().Get("t")
	u, ok := s.inviteGame(w, r, tok)
	if !ok {
		return
	}
	if u.Role != "" {
		http.Redirect(w, r, "/games/"+u.ID, http.StatusSeeOther)
		return
	}
	s.render(w, r, http.StatusOK, "join", page{Title: "Join " + u.Name, Nav: "games",
		Data: map[string]any{"U": u, "Token": tok, "Rolling": rollingLine(u), "Rivals": s.rivalLines(r.Context(), u.ID),
			"Victory": victory.SummaryOf(r.Context(), s.auth.Pool, u.ID, u.Victory, u.GameDayNumber(time.Now()), u.Over())}})
}

func (s *Server) joinInvite(w http.ResponseWriter, r *http.Request) {
	if u, ok := s.inviteGame(w, r, r.PostFormValue("t")); ok {
		s.join(w, r, u)
	}
}

func (s *Server) inviteGame(w http.ResponseWriter, r *http.Request, tok string) (*universes.Universe, bool) {
	u, err := universes.ByInvite(r.Context(), s.auth.Pool, tok, auth.From(r.Context()).User.ID)
	if errors.Is(err, universes.ErrNotFound) {
		s.errorPage(w, r, http.StatusNotFound, "That invite link doesn't work any more. Ask for a new one.")
		return nil, false
	}
	if err != nil {
		log.Error("twmp: invite", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't open the invite. Please try again.")
		return nil, false
	}
	return u, true
}
