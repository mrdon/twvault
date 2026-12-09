package web

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/replays"
)

// Clips a player makes in the replay viewer, and share links. A clip is
// saved as a highlight (replays.NewClip), so What happened lists it with
// the same GIF, share and publish buttons. Each action redirects back to
// What happened with the highlight marked, so a reload shows the same
// page, share link included: the link's token is kept for its player.

func init() {
	notices["clipped"] = "Clip saved."
	notices["shared"] = "Share link made. Anyone with it can watch the clip."
}

// moment is where What happened shows highlight id.
func moment(gameID, id, ok string) string {
	return "/games/" + gameID + "/happened?ok=" + ok + "&new=" + id + "#hl-" + id
}

// saveClip saves the start..end range (ms) of one of the player's own
// turns as a clip, with the export filters the player picked, and makes
// its GIF so sharing it is quick.
func (s *Server) saveClip(w http.ResponseWriter, r *http.Request) {
	u, rec := s.recording(w, r) // the player's own turns only
	if rec == nil {
		return
	}
	start, err1 := strconv.ParseInt(r.PostFormValue("start"), 10, 64)
	end, err2 := strconv.ParseInt(r.PostFormValue("end"), 10, 64)
	if err1 != nil || err2 != nil {
		s.errorPage(w, r, http.StatusBadRequest, "Choose where the clip starts and ends.")
		return
	}
	f, err := formFilters(r)
	if err != nil {
		s.errorPage(w, r, http.StatusBadRequest, "Choose the clip's filters from the list.")
		return
	}
	if err := replays.CheckRange(rec, start, end); err == nil {
		var n time.Duration
		n, err = s.replays.ExportLength(r.Context(), rec, start, end, f)
		if errors.Is(err, replays.ErrTooLong) {
			s.errorPage(w, r, http.StatusBadRequest, "With those filters the clip would run "+runTime(n)+
				". The longest is "+runTime(replays.MaxExport)+": shorten it, or pick a faster speed or a time-lapse.")
			return
		}
	}
	var h *replays.Highlight
	if err == nil {
		h, err = replays.NewClip(r.Context(), s.auth.Pool, rec, rec.UserID, start, end, r.PostFormValue("title"), f)
	}
	switch {
	case errors.Is(err, replays.ErrRange):
		s.errorPage(w, r, http.StatusBadRequest, "A clip must be part of the call, from 1 to "+
			strconv.Itoa(int(replays.MaxClip.Seconds()))+" seconds long.")
		return
	case err != nil:
		log.Error("twmp: save clip", "recording", rec.ID, "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't save the clip. Please try again.")
		return
	}
	if _, err := s.replays.GIF(r.Context(), h); err != nil {
		log.Error("twmp: render clip", "highlight", h.ID, "err", err) // made again when asked for
	}
	http.Redirect(w, r, moment(u.ID, h.ID, "clipped"), http.StatusSeeOther)
}

// shareClip makes a share link for the highlight, replacing any it had.
func (s *Server) shareClip(w http.ResponseWriter, r *http.Request) {
	u, h := s.highlight(w, r)
	if h == nil {
		return
	}
	if err := replays.SetShare(r.Context(), s.auth.Pool, h.ID, h.UserID, replays.NewShareToken()); err != nil {
		s.notFound(w, r, err)
		return
	}
	http.Redirect(w, r, moment(u.ID, h.ID, "shared"), http.StatusSeeOther)
}

func (s *Server) unshareClip(w http.ResponseWriter, r *http.Request) {
	u, h := s.highlight(w, r)
	if h == nil {
		return
	}
	if err := replays.SetShare(r.Context(), s.auth.Pool, h.ID, h.UserID, ""); err != nil {
		s.notFound(w, r, err)
		return
	}
	http.Redirect(w, r, moment(u.ID, h.ID, "revoked"), http.StatusSeeOther)
}
