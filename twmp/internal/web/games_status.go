package web

import (
	"encoding/json"
	"net/http"

	"github.com/mrdon/twvault/twmp/internal/universes"
)

// bangProgress is where a game's Big Bang is, for the progress bar on
// its page while it's made.
type bangProgress struct {
	Status string `json:"status"`
	Detail string `json:"detail"` // what it's doing now
	Step   int    `json:"step"`
	Steps  int    `json:"steps"`
	// OnNow: someone's call (perhaps the asker's own, still saving)
	// holds the game; the game page reloads once it's free.
	OnNow bool `json:"on_now"`
	// Saving: that call's session has ended and it is being saved. The
	// game page reloads when this changes, to say so.
	Saving bool `json:"saving"`
}

func progressOf(u *universes.Universe) bangProgress {
	p := bangProgress{Status: u.Status, Detail: u.StatusDetail,
		Step: universes.BangStep(u.Status, u.StatusDetail), Steps: universes.BangSteps,
		OnNow: u.OnNow != "", Saving: u.OnNow != "" && u.Saving}
	if u.Status == universes.StatusNew || p.Detail == "" {
		p.Detail = "Waiting for the games ahead of it..."
	}
	return p
}

// gameStatus is the game's Big Bang progress as JSON, which app.js
// polls while a game is made: it moves the bar and reloads the page
// once, when the game is ready (or the Big Bang failed).
func (s *Server) gameStatus(w http.ResponseWriter, r *http.Request) {
	u := s.viewGame(w, r)
	if u == nil {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(progressOf(u))
}
