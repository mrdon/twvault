package web

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/play"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// dayInfo is what the game page says about the game's day when it ends
// once every player is done (universes.DayAllDone).
type dayInfo struct {
	On       bool      // the game's day ends when everyone's done
	Started  bool      // a turn has read the game's date (Date, Deadline, Waiting are set)
	Date     time.Time // the game's date
	Deadline time.Time // when the day ends if someone isn't done
	Waiting  []string  // players not done yet
	Done     bool      // the asking member is done
}

// DayValue is the day as the Done form posts it, so a press that
// arrives after the day ended doesn't end the next one.
func (d dayInfo) DayValue() string { return d.Date.Format("2006-01-02") }

// Ends says when the day ends if someone isn't done.
func (d dayInfo) Ends() string {
	left := time.Until(d.Deadline)
	switch {
	case left < time.Minute:
		return "any minute"
	case left < time.Hour:
		return "in " + plural(int(left.Minutes()), "minute")
	}
	return "in " + plural(int(left.Hours()), "hour")
}

func gameDay(u *universes.Universe, players []universes.Player) dayInfo {
	d := dayInfo{On: u.DayEnds == universes.DayAllDone}
	day, deadline, ok := u.Today(time.Now())
	if !ok {
		return d
	}
	d.Started, d.Date, d.Deadline, d.Done = true, day, deadline, u.DoneToday(time.Now())
	for _, p := range players {
		if !p.DoneOn(day) {
			d.Waiting = append(d.Waiting, p.Handle)
		}
	}
	return d
}

// setDayEnds is the game creator's choice of when the day ends. Like
// helpers, it can change any time: it decides how the next days turn.
func (s *Server) setDayEnds(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	hours, _ := strconv.Atoi(r.PostFormValue("day_hours"))
	err := universes.SetDayEnds(r.Context(), s.auth.Pool, u.ID, r.PostFormValue("day_ends"), hours)
	switch {
	case errors.Is(err, universes.ErrBadDay), errors.Is(err, universes.ErrRollingDay):
		s.errorPage(w, r, http.StatusBadRequest, err.Error())
		return
	case err != nil:
		log.Error("twmp: set day ends", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't save that. Please try again.")
		return
	}
	http.Redirect(w, r, editURL(u.ID, "dayends"), http.StatusSeeOther)
}

// doneForToday is a member saying they've played all they mean to
// today, with turns to spare. The day ends once everyone has.
func (s *Server) doneForToday(w http.ResponseWriter, r *http.Request) {
	u := s.viewGame(w, r)
	if u == nil {
		return
	}
	if u.Role == "" {
		s.errorPage(w, r, http.StatusForbidden, "Join this game first.")
		return
	}
	day, err := time.Parse("2006-01-02", r.PostFormValue("day"))
	if err != nil {
		s.errorPage(w, r, http.StatusBadRequest, "That form is out of date. Please reload the page.")
		return
	}
	// Done means off the line too: a call a restart paused is saved as
	// left instead of holding the game for its window.
	if _, err := s.hangUpPaused(r, u); err != nil {
		log.Error("twmp: hanging up a paused call", "universe", u.ID, "err", err)
	}
	var ended bool
	err = pgx.BeginFunc(r.Context(), s.auth.Pool, func(tx pgx.Tx) error {
		// Deadlines that passed since anyone looked end their days first.
		if _, _, err := universes.RollDay(r.Context(), tx, u.ID); err != nil {
			return err
		}
		ended, err = universes.MarkDone(r.Context(), tx, u.ID, auth.From(r.Context()).User.ID, day)
		return err
	})
	if err != nil {
		log.Error("twmp: done for today", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't save that. Please try again.")
		return
	}
	ok := "done"
	if ended {
		ok = "newday"
	}
	http.Redirect(w, r, "/games/"+u.ID+"?ok="+ok, http.StatusSeeOther)
}

// hangUpPaused ends the asker's own call that a restart suspended, if
// there is one (play.Hanger).
func (s *Server) hangUpPaused(r *http.Request, u *universes.Universe) (bool, error) {
	h, ok := s.play.(play.Hanger)
	if !ok || !u.Paused {
		return false, nil
	}
	return h.HangUpPaused(r.Context(), u.ID, auth.From(r.Context()).User.ID)
}

// playHere is a player taking their game back from another window:
// their call a restart paused is saved as left, and the play page
// opens a new one, which hangs up a live call of theirs on this server
// (play_takeover.go). Someone else's call isn't theirs to end.
func (s *Server) playHere(w http.ResponseWriter, r *http.Request) {
	u := s.viewGame(w, r)
	if u == nil {
		return
	}
	if u.Role == "" {
		s.errorPage(w, r, http.StatusForbidden, msgNotMember)
		return
	}
	if _, err := s.hangUpPaused(r, u); err != nil {
		log.Error("twmp: hanging up a paused call", "universe", u.ID, "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't do that. Please try again.")
		return
	}
	http.Redirect(w, r, "/games/"+u.ID+"/play", http.StatusSeeOther)
}
