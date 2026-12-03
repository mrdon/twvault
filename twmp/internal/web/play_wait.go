package web

import (
	"net/http"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/waiting"
)

// One caller at a time: a player who calls while someone else is on gets
// a waiting page instead of the terminal, saying who is on and for how
// long, with a button to be emailed once the line is free.

const (
	msgSelfOn   = "You're already on this game in another window."
	msgBusyGone = "Someone was on a moment ago. Call again."
)

// waitData is the waiting page's part of the play page.
type waitData struct {
	Handle string // who is on
	For    string // for how long, in words
	Asked  bool   // the caller has asked for an email
}

// checkLine fills in the waiting page if someone is on the game. busy
// says the call was just refused as busy (the play socket sends the page
// back here), so a line found free since gets a word instead.
func (s *Server) checkLine(r *http.Request, u *universes.Universe, d *playData, busy bool) {
	ctx := r.Context()
	me := auth.From(ctx).User.ID
	on, err := waiting.Current(ctx, s.auth.Pool, u.ID)
	if err != nil {
		log.Error("twmp: who's on", "universe", u.ID, "err", err)
		return
	}
	switch {
	case on == nil:
		if busy {
			d.Problem = msgBusyGone
		}
	case on.UserID == me:
		d.Problem = msgSelfOn
	default:
		asked, err := waiting.Asked(ctx, s.auth.Pool, u.ID, me)
		if err != nil {
			log.Error("twmp: asked to wait", "universe", u.ID, "err", err)
		}
		d.Wait = &waitData{Handle: on.Handle, For: lasted(time.Since(on.Since)), Asked: asked}
	}
}

// askToWait has the caller emailed when the game is free.
func (s *Server) askToWait(w http.ResponseWriter, r *http.Request) {
	u := s.loadGame(w, r)
	if u == nil {
		return
	}
	if u.Role == "" {
		s.errorPage(w, r, http.StatusForbidden, msgNotMember)
		return
	}
	if err := waiting.Ask(r.Context(), s.auth.Pool, u.ID, auth.From(r.Context()).User.ID); err != nil {
		log.Error("twmp: ask to wait", "universe", u.ID, "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't save that. Please try again.")
		return
	}
	http.Redirect(w, r, "/games/"+u.ID+"/play", http.StatusSeeOther)
}

// lasted says how long something has gone on: "a minute", "12 minutes",
// "2 hours".
func lasted(d time.Duration) string {
	switch {
	case d < 2*time.Minute:
		return "a minute"
	case d < time.Hour:
		return plural(int(d.Minutes()), "minute")
	case d < 2*time.Hour:
		return "an hour"
	}
	return plural(int(d.Hours()), "hour")
}
