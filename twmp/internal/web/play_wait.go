package web

import (
	"net/http"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/forwards"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/waiting"
)

// One caller at a time: a player who calls while someone else is on gets
// a waiting page instead of the terminal, saying who is on and for how
// long, with a button to be emailed once the line is free.

const (
	msgSelfOn   = "This game is open in another window."
	msgBusyGone = "Someone was on a moment ago. Call again."
)

// waitData is the waiting page's part of the play page.
type waitData struct {
	Handle string // who is on
	For    string // for how long, in words
	Asked  bool   // the caller has asked for an email
	Saving bool   // their session has ended; their call is being saved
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
	case on.UserID == me && s.calls.live(u.ID, me):
		// A reload, or the page opened again: the new call takes the
		// old one over (play_takeover.go).
	case on.UserID == me:
		// Their last call hung up but is still saving: show that, not
		// "another window".
		if j, err := forwards.Get(ctx, s.auth.Pool, u.ID); err == nil && j != nil && !j.Over() &&
			j.Kind == forwards.KindCall && j.UserID == me {
			d.Saving = j
			return
		} else if err != nil {
			log.Error("twmp: call end job", "universe", u.ID, "err", err)
		}
		d.Problem, d.PlayHere = msgSelfOn, u.Paused
	default:
		asked, err := waiting.Asked(ctx, s.auth.Pool, u.ID, me)
		if err != nil {
			log.Error("twmp: asked to wait", "universe", u.ID, "err", err)
		}
		d.Wait = &waitData{Handle: on.Handle, For: lasted(time.Since(on.Since)), Asked: asked, Saving: on.Saving}
	}
}

// gameWait is the game page's email offer: for a member of a game that
// is ready and not over, while someone else is on. nil otherwise.
func (s *Server) gameWait(r *http.Request, u *universes.Universe) *waitData {
	if u.OnNow == "" || u.Role == "" || u.Over() || u.Status != universes.StatusReady {
		return nil
	}
	ctx := r.Context()
	me := auth.From(ctx).User.ID
	on, err := waiting.Current(ctx, s.auth.Pool, u.ID)
	if err != nil || on == nil || on.UserID == me {
		if err != nil {
			log.Error("twmp: who's on", "universe", u.ID, "err", err)
		}
		return nil
	}
	asked, err := waiting.Asked(ctx, s.auth.Pool, u.ID, me)
	if err != nil {
		log.Error("twmp: asked to wait", "universe", u.ID, "err", err)
	}
	return &waitData{Handle: on.Handle, For: lasted(time.Since(on.Since)), Asked: asked, Saving: on.Saving}
}

// askToWait has the caller emailed when the game is free, or with
// cancel set, not. Only members may ask (a private game's page is a 404
// to anyone else), and only while someone else is on: asking about a
// free game, or about one's own call, does nothing. back=game returns
// to the game's page rather than the play page.
func (s *Server) askToWait(w http.ResponseWriter, r *http.Request) {
	u := s.viewGame(w, r)
	if u == nil {
		return
	}
	if u.Role == "" {
		s.errorPage(w, r, http.StatusForbidden, msgNotMember)
		return
	}
	ctx := r.Context()
	me := auth.From(ctx).User.ID
	var err error
	if r.PostFormValue("cancel") != "" {
		err = waiting.Cancel(ctx, s.auth.Pool, u.ID, me)
	} else {
		var on *waiting.OnNow
		if on, err = waiting.Current(ctx, s.auth.Pool, u.ID); err == nil && on != nil && on.UserID != me {
			err = waiting.Ask(ctx, s.auth.Pool, u.ID, me)
		}
	}
	if err != nil {
		log.Error("twmp: ask to wait", "universe", u.ID, "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't save that. Please try again.")
		return
	}
	to := "/games/" + u.ID + "/play"
	if r.PostFormValue("back") == "game" {
		to = "/games/" + u.ID
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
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
