package web

import (
	"errors"
	"maps"
	"net/http"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/internal/tw103d/ships"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/mods"
	"github.com/mrdon/twvault/twmp/internal/presets"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

func (s *Server) gameRoutes(mux *http.ServeMux) {
	user := func(h http.HandlerFunc) http.Handler { return auth.RequireUser(h) }
	mux.Handle("GET /games", user(s.myGames))
	mux.Handle("GET /games/new", user(s.newGameForm))
	mux.Handle("POST /games", user(s.createGame))
	mux.Handle("GET /browse", user(s.browseGames))
	mux.Handle("GET /games/{id}", user(s.gamePage))
	mux.Handle("POST /games/{id}/join", user(s.joinPublic))
	mux.Handle("POST /games/{id}/invite", user(s.ownerOnly(s.newInvite)))
	mux.Handle("POST /games/{id}/visibility", user(s.ownerOnly(s.setVisibility)))
	mux.Handle("POST /games/{id}/retry", user(s.ownerOnly(s.retryBang)))
	mux.Handle("GET /join", user(s.joinInvitePage))
	mux.Handle("POST /join", user(s.joinInvite))
}

func (s *Server) myGames(w http.ResponseWriter, r *http.Request) {
	p := auth.From(r.Context())
	list, err := universes.Mine(r.Context(), s.auth.Pool, p.User.ID)
	if err != nil {
		log.Error("twmp: my games", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load your games. Please try again.")
		return
	}
	s.render(w, r, http.StatusOK, "games", page{Title: "My games", Nav: "games", Data: list})
}

func (s *Server) browseGames(w http.ResponseWriter, r *http.Request) {
	p := auth.From(r.Context())
	list, err := universes.PublicList(r.Context(), s.auth.Pool, p.User.ID, 100)
	if err != nil {
		log.Error("twmp: browse games", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load the games. Please try again.")
		return
	}
	s.render(w, r, http.StatusOK, "browse", page{Title: "Browse games", Nav: "games", Data: list})
}

// settingRow and modRow fill the new-game form.
type settingRow struct {
	settings.Field
	Value int
}

type modRow struct {
	mods.Mod
	Checked bool
}

type newGameData struct {
	Name       string
	Visibility string
	Settings   []settingRow
	Mods       []modRow
	Presets    []presets.Preset
	Preset     *presets.Preset // the edit the settings started from, if any
	// Advanced opens the settings, e.g. to show a problem with one.
	Advanced bool
	ModsOpen bool // add-ons are chosen: show them
	// PricePercent scales ship prices (100 = as BIGBANG sets them).
	PricePercent int
	// RenameShips is the opt-in to patch the universe's copy of the game
	// with the names in Ships.
	RenameShips bool
	Ships       []shipRow
	MaxShipName int
}

// shipRow is one ship class on the form: its stock name and the name
// filled in (the stock one, a preset's, or what the creator typed).
type shipRow struct {
	Class int
	Stock string
	Name  string
}

// newGameData fills the form; presetKey marks the edit the settings
// came from (it only fills in the form, so it isn't stored). names are the
// ship names to show; nil shows the spec's renames over the stock names.
func (s *Server) newGameData(spec universes.Spec, presetKey string, names ships.Renames) newGameData {
	d := newGameData{Name: spec.Name, Visibility: spec.Visibility, Presets: presets.List(),
		PricePercent: spec.Ships.PricePercent, RenameShips: spec.Ships.Patched(), MaxShipName: ships.MaxName}
	if d.PricePercent == 0 {
		d.PricePercent = 100
	}
	if p, ok := presets.Lookup(presetKey); ok {
		d.Preset = &p
	}
	if names == nil {
		names = spec.Ships.Names
	}
	for c, stock := range ships.StockNames {
		n, ok := names[c]
		if !ok {
			n = stock
		}
		d.Ships = append(d.Ships, shipRow{Class: c, Stock: stock, Name: n})
	}
	for _, f := range settings.Fields {
		d.Settings = append(d.Settings, settingRow{Field: f, Value: spec.Settings[f.Key]})
	}
	for _, m := range s.games.Mods.List() {
		d.Mods = append(d.Mods, modRow{Mod: m, Checked: has(spec.Mods, m.Key)})
		d.ModsOpen = d.ModsOpen || has(spec.Mods, m.Key)
	}
	return d
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// newGameForm shows the form, filled from a preset when one is picked
// (?preset=key). Preset cards are plain links, so picking one reloads
// the form with that edit's settings, which the creator can still change.
func (s *Server) newGameForm(w http.ResponseWriter, r *http.Request) {
	spec := universes.Spec{Visibility: universes.Invite, Settings: settings.Defaults()}
	key := r.URL.Query().Get("preset")
	var names ships.Renames
	if p, ok := presets.Lookup(key); ok {
		spec.Settings = maps.Clone(p.Settings)
		// A preset's ship names fill in the form, but renaming patches
		// the game, so the creator still has to switch it on.
		names = p.ShipNames
	}
	s.render(w, r, http.StatusOK, "game_new", page{Title: "Start a new game", Nav: "games", Data: s.newGameData(spec, key, names)})
}

func (s *Server) createGame(w http.ResponseWriter, r *http.Request) {
	p := auth.From(r.Context())
	spec := universes.Spec{Name: r.PostFormValue("name"), Visibility: r.PostFormValue("visibility"),
		Settings: settings.Values{}}
	var problem string
	for _, f := range settings.Fields {
		if f.Bool {
			if r.PostFormValue(f.Key) != "" {
				spec.Settings[f.Key] = 1
			} else {
				spec.Settings[f.Key] = 0
			}
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(r.PostFormValue(f.Key)))
		if err != nil && problem == "" {
			problem = f.Name + " needs a number."
		}
		spec.Settings[f.Key] = n
	}
	spec.Mods = r.PostForm["mod"]
	// The typed names are kept for the form even when renaming is off.
	typed := ships.Renames{}
	for c := range ships.StockNames {
		if n := strings.TrimSpace(r.PostFormValue("ship_name_" + strconv.Itoa(c))); n != "" {
			typed[c] = n
		}
	}
	if r.PostFormValue("rename_ships") != "" {
		spec.Ships.Names = typed.Changed()
	}
	if v := strings.TrimSpace(r.PostFormValue("price_percent")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil && problem == "" {
			problem = "Ship prices needs a number."
		}
		if n != 100 {
			spec.Ships.PricePercent = n
		}
	}
	if problem == "" {
		if err := spec.Check(s.games.Mods); err != nil {
			problem = sentence(err.Error())
		}
	}
	var id string
	if problem == "" {
		var err error
		id, err = s.games.Create(r.Context(), p.User.ID, spec)
		switch {
		case errors.Is(err, universes.ErrTooMany), errors.Is(err, universes.ErrFull):
			problem = sentence(err.Error())
		case err != nil:
			log.Error("twmp: create game", "err", err)
			problem = "Couldn't create the game. Please try again."
		}
	}
	if problem != "" {
		d := s.newGameData(spec, r.PostFormValue("preset"), typed)
		d.RenameShips = r.PostFormValue("rename_ships") != ""
		d.Advanced = true
		s.render(w, r, http.StatusBadRequest, "game_new", page{Title: "Start a new game", Nav: "games",
			Error: problem, Data: d})
		return
	}
	http.Redirect(w, r, "/games/"+id, http.StatusSeeOther)
}

// sentence turns a validation message into one for the page.
func sentence(msg string) string {
	return strings.ToUpper(msg[:1]) + msg[1:] + "."
}

// gameData is the game page.
type gameData struct {
	U         *universes.Universe
	Owner     bool
	Settings  []settingRow
	Mods      []mods.Mod
	Renamed   []shipRow // ship classes renamed by patching the game
	InviteURL string    // set only right after making a new link
	CanPlay   bool      // the Play page is on
}

// loadGame finds the game in the path that the caller may see: members
// see their games, everyone signed in sees public ones. Others get a 404,
// so invite-only games can't be discovered by id.
func (s *Server) loadGame(w http.ResponseWriter, r *http.Request) *universes.Universe {
	id := r.PathValue("id")
	if !validID(id) {
		http.NotFound(w, r)
		return nil
	}
	u, err := universes.Get(r.Context(), s.auth.Pool, id, auth.From(r.Context()).User.ID)
	if errors.Is(err, universes.ErrNotFound) || err == nil && u.Role == "" && u.Visibility != universes.Public {
		s.errorPage(w, r, http.StatusNotFound, "There's no such game, or it's invite-only.")
		return nil
	}
	if err != nil {
		log.Error("twmp: load game", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load the game. Please try again.")
		return nil
	}
	return u
}

// ownerOnly lets only the universe's owner through. Ownership is a
// property of the universe, not a role, so it's checked here once.
func (s *Server) ownerOnly(h func(http.ResponseWriter, *http.Request, *universes.Universe)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := s.loadGame(w, r)
		if u == nil {
			return
		}
		if !u.OwnedBy(auth.From(r.Context()).User.ID) {
			s.errorPage(w, r, http.StatusForbidden, "Only the game's owner can do that.")
			return
		}
		h(w, r, u)
	}
}

func (s *Server) gamePage(w http.ResponseWriter, r *http.Request) {
	if u := s.loadGame(w, r); u != nil {
		s.showGame(w, r, u, "")
	}
}

func (s *Server) showGame(w http.ResponseWriter, r *http.Request, u *universes.Universe, inviteURL string) {
	d := gameData{U: u, Owner: u.OwnedBy(auth.From(r.Context()).User.ID), InviteURL: inviteURL, CanPlay: s.play != nil}
	for _, f := range settings.Fields {
		if v, ok := u.Settings[f.Key]; ok {
			d.Settings = append(d.Settings, settingRow{Field: f, Value: v})
		}
	}
	for _, k := range u.Mods {
		if m, ok := s.games.Mods.Lookup(k); ok {
			d.Mods = append(d.Mods, m)
		}
	}
	for c, stock := range ships.StockNames {
		if n, ok := u.Ships.Names[c]; ok {
			d.Renamed = append(d.Renamed, shipRow{Class: c, Stock: stock, Name: n})
		}
	}
	s.render(w, r, http.StatusOK, "game", page{Title: u.Name, Nav: "games", Data: d})
}

func (s *Server) newInvite(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	tok, err := universes.NewInvite(r.Context(), s.auth.Pool, u.ID)
	if err != nil {
		log.Error("twmp: new invite", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't make an invite link. Please try again.")
		return
	}
	// Shown on this response only: just the token's hash is kept.
	s.showGame(w, r, u, s.cfg.BaseURL.String()+"/join?t="+tok)
}

func (s *Server) setVisibility(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	if err := universes.SetVisibility(r.Context(), s.auth.Pool, u.ID, r.PostFormValue("visibility")); err != nil {
		s.errorPage(w, r, http.StatusBadRequest, "Choose public or invite-only.")
		return
	}
	http.Redirect(w, r, "/games/"+u.ID+"?ok=visibility", http.StatusSeeOther)
}

func (s *Server) retryBang(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	if err := s.games.Retry(r.Context(), u.ID); err != nil {
		log.Error("twmp: retry big bang", "err", err)
	}
	http.Redirect(w, r, "/games/"+u.ID, http.StatusSeeOther)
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
	if err := universes.Join(r.Context(), s.auth.Pool, u.ID, auth.From(r.Context()).User.ID); err != nil {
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
		Data: map[string]any{"U": u, "Token": tok}})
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
