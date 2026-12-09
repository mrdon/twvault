package web

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// The helper's layout and skin follow the account: a player who switches
// computers sees the look they chose (player feedback). The play page
// hands the saved choice to assist.js in data- attributes on the
// pickers; assist-prefs.js POSTs each change here as JSON, with the CSRF token
// in its header, and keeps localStorage as a copy for when this fails.

func (s *Server) helperPrefsRoutes(mux *http.ServeMux) {
	mux.Handle("POST /account/helper", auth.RequireUser(http.HandlerFunc(s.saveHelperPrefs)))
}

// saveHelperPrefs takes {"layout": "hud", "skin": "lcars"} (skin "" for
// a layout that wears none) and answers 204, or 400 for a name the play
// page doesn't offer.
func (s *Server) saveHelperPrefs(w http.ResponseWriter, r *http.Request) {
	var in struct{ Layout, Skin string }
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, "Bad request.", http.StatusBadRequest)
		return
	}
	p := auth.From(r.Context())
	err := users.SetHelperPrefs(r.Context(), s.auth.Pool, p.User.ID, in.Layout, in.Skin)
	switch {
	case errors.Is(err, users.ErrHelperPref):
		http.Error(w, "Unknown layout or skin.", http.StatusBadRequest)
		return
	case err != nil:
		log.Error("twmp: save helper prefs", "err", err)
		http.Error(w, "Couldn't save that.", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// helperPrefsAttrs is the player's saved layout and the skins as JSON,
// for the play page's data- attributes. A failure to read them leaves
// both empty: the browser's own copy then decides, as before.
func (s *Server) helperPrefsAttrs(r *http.Request) (layout, skins string) {
	p := auth.From(r.Context())
	prefs, err := users.GetHelperPrefs(r.Context(), s.auth.Pool, p.User.ID)
	if err != nil {
		log.Error("twmp: load helper prefs", "err", err)
		return "", "{}"
	}
	b, _ := json.Marshal(prefs.Skins)
	return prefs.Layout, string(b)
}
