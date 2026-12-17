package web

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/internal/tw103d/ships"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/helpers"
	"github.com/mrdon/twvault/twmp/internal/mods"
	"github.com/mrdon/twvault/twmp/internal/presets"
	"github.com/mrdon/twvault/twmp/internal/replays"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

func (s *Server) gameRoutes(mux *http.ServeMux) {
	user := func(h http.HandlerFunc) http.Handler { return auth.RequireUser(h) }
	mux.Handle("GET /games", user(s.myGames))
	mux.Handle("GET /games/new", user(s.newGameForm))
	mux.Handle("POST /games", user(s.createGame))
	// Browse works signed out: public games only, as the home page promises.
	mux.HandleFunc("GET /browse", s.browseGames)
	mux.Handle("GET /addons", user(s.addons))
	mux.Handle("GET /games/{id}", user(s.gamePage))
	mux.Handle("GET /games/{id}/status", user(s.gameStatus))
	mux.Handle("POST /games/{id}/join", user(s.joinPublic))
	mux.Handle("POST /games/{id}/invite", user(s.ownerOnly(s.newInvite)))
	mux.Handle("POST /games/{id}/invite/revoke", user(s.ownerOnly(s.revokeInvite)))
	mux.Handle("POST /games/{id}/visibility", user(s.ownerOnly(s.setVisibility)))
	mux.Handle("POST /games/{id}/listing", user(s.ownerOnly(s.setListing)))
	mux.Handle("POST /games/{id}/art", user(s.ownerOnly(s.nextArt)))
	mux.Handle("POST /games/{id}/retry", user(s.ownerOnly(s.retryBang)))
	mux.Handle("POST /games/{id}/helpers", user(s.ownerOnly(s.setAllowHelpers)))
	mux.Handle("POST /games/{id}/helper", user(s.chooseHelper))
	mux.Handle("POST /games/{id}/dayends", user(s.ownerOnly(s.setDayEnds)))
	mux.Handle("POST /games/{id}/forwarding", user(s.ownerOnly(s.setForward)))
	mux.Handle("POST /games/{id}/done", user(s.doneForToday))
	mux.Handle("POST /games/{id}/forward", user(s.fastForward))
	mux.Handle("GET /games/{id}/forward", user(s.forwardStatus))
	mux.Handle("GET /games/{id}/edit", user(s.ownerOnly(s.editGame)))
	mux.Handle("POST /games/{id}/delete", user(s.ownerOnly(s.deleteGame)))
	mux.Handle("GET /join", user(s.joinInvitePage))
	mux.Handle("POST /join", user(s.joinInvite))
}

type myGamesData struct {
	Games   []*universes.Universe
	CanPlay bool // the Play page is on
}

func (s *Server) myGames(w http.ResponseWriter, r *http.Request) {
	p := auth.From(r.Context())
	list, err := universes.Mine(r.Context(), s.auth.Pool, p.User.ID)
	if err != nil {
		log.Error("twmp: my games", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load your games. Please try again.")
		return
	}
	s.render(w, r, http.StatusOK, "games", page{Title: "My games", Nav: "games",
		Data: myGamesData{Games: list, CanPlay: s.play != nil}})
}

func (s *Server) browseGames(w http.ResponseWriter, r *http.Request) {
	list, err := universes.PublicList(r.Context(), s.auth.Pool, viewer(r), 100)
	if err != nil {
		log.Error("twmp: browse games", "err", err)
		s.errorPage(w, r, http.StatusInternalServerError, "Couldn't load the games. Please try again.")
		return
	}
	ids := make([]string, len(list))
	rules, wins := map[string]string{}, map[string]string{}
	for i, u := range list {
		ids[i] = u.ID
		rules[u.ID] = gameRules(u)
		wins[u.ID] = gameWins(u)
	}
	// Published highlights let people watch a game before joining it.
	counts, err := replays.PublishedCounts(r.Context(), s.auth.Pool, ids)
	if err != nil {
		log.Error("twmp: highlight counts", "err", err)
	}
	rivals, err := universes.RivalCounts(r.Context(), s.auth.Pool, ids)
	if err != nil {
		log.Error("twmp: rival counts", "err", err)
	}
	edits := map[string]string{}
	for _, u := range list {
		edits[u.ID] = gameEdits(u, rivals[u.ID])
	}
	s.render(w, r, http.StatusOK, "browse", page{Title: "Browse games", Nav: "browse",
		Data: browseData{Games: list, Highlights: counts, Rules: rules, Edits: edits, Wins: wins}})
}

type browseData struct {
	Games      []*universes.Universe
	Highlights map[string]int    // published highlights per game
	Rules      map[string]string // per game: turns a day, preset, add-ons, helpers
	Edits      map[string]string // per game: what the creator changed (gameEdits)
	Wins       map[string]string // per game: how it is won, empty for none
}

func (s *Server) addons(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "addons", page{Title: "Sysop add-ons", Nav: "games", Data: s.games.Mods.List()})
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

type fixRow struct {
	fixes.Fix
	Checked bool
}

type newGameData struct {
	Name        string
	Description string
	Visibility  string
	Settings    []settingRow
	Mods        []modRow
	Fixes       []fixRow
	Backports   []fixRow // later versions' behaviours, off unless chosen
	Presets     []presets.Preset
	House       []presets.Preset // TW Kelvin's own presets, before the edits
	Preset      *presets.Preset  // the edit the settings started from, if any
	// Advanced opens the settings, e.g. to show a problem with one.
	Advanced bool
	ModsOpen bool // add-ons are chosen: show them
	// PricePercent scales ship prices (100 = as BIGBANG sets them).
	PricePercent int
	// RenameShips is the opt-in to patch the universe's copy of the game
	// with the names in Ships.
	RenameShips bool
	Ships       []shipRow
	StatHeads   []statHead
	MaxShipName int
	// AllowHelpers lets players play through a helper; Helpers are the
	// ones on offer. AllowAssist lets Kelvin Helper run.
	AllowHelpers bool
	AllowAssist  bool
	Helpers      []helpers.Helper
	Victory      victory.Form // how the game is won
	Turns        turnsForm    // classic or rolling (games_turns.go)
	PortTrades   bool         // show ports' trades (universes.Spec)
	AllowForward bool         // members may fast forward (universes.Spec.NoForward)
	Rivals       rivalsForm   // computer rivals (games_rivals.go)
	RivalCloaks  bool         // rivals may sleep cloaked (universes.Spec)
}

// shipRow is one ship class on the form: its stock name, the name
// filled in (the stock one, a preset's, or what the creator typed), and
// its stats.
type shipRow struct {
	Class int
	Stock string
	Name  string
	Stats []statCell
}

// newGameData fills the form; presetKey marks the edit the settings
// came from (Browse games names it; the settings are the form's). names are the
// ship names to show; nil shows the spec's renames over the stock names.
func (s *Server) newGameData(spec universes.Spec, presetKey string, names ships.Renames) newGameData {
	d := newGameData{Name: spec.Name, Description: spec.Description, Visibility: spec.Visibility, Presets: presets.List(), House: presets.HouseList(),
		PricePercent: spec.Ships.PricePercent, RenameShips: spec.Ships.Patched(), MaxShipName: ships.MaxName,
		StatHeads: shipStatHeads(), AllowHelpers: spec.AllowHelpers, AllowAssist: spec.AllowAssist, Helpers: helpers.List(),
		PortTrades: spec.PortTrades, AllowForward: !spec.NoForward, RivalCloaks: spec.RivalCloaks}
	if d.PricePercent == 0 {
		d.PricePercent = 100
	}
	if p, ok := presets.Lookup(presetKey); ok {
		d.Preset = &p
	}
	if names == nil {
		names = spec.Ships.Names
	}
	stats := ships.StockClasses()
	if spec.Ships.Stats != nil {
		stats = *spec.Ships.Stats
	}
	for c, stock := range ships.StockNames {
		n, ok := names[c]
		if !ok {
			n = stock
		}
		d.Ships = append(d.Ships, shipRow{Class: c, Stock: stock, Name: n, Stats: statCells(c, stats[c])})
	}
	for _, f := range settings.Fields {
		// Get: a preset made before a setting existed gives its default.
		d.Settings = append(d.Settings, settingRow{Field: f, Value: spec.Settings.Get(f.Key)})
	}
	for _, m := range s.games.Mods.List() {
		d.Mods = append(d.Mods, modRow{Mod: m, Checked: has(spec.Mods, m.Key)})
		d.ModsOpen = d.ModsOpen || has(spec.Mods, m.Key)
	}
	for _, f := range fixes.All {
		d.Fixes = append(d.Fixes, fixRow{Fix: f, Checked: has(spec.Fixes, f.ID)})
	}
	for _, f := range fixes.Backports {
		d.Backports = append(d.Backports, fixRow{Fix: f, Checked: has(spec.Backports, f.ID)})
	}
	d.Victory = victory.FormFor(spec.Victory, turnsPerDay(spec.Settings))
	d.Turns = newTurnsForm(spec.Turns)
	if spec.DayEnds != "" {
		d.Turns.DayEnds = spec.DayEnds
	}
	d.Rivals = newRivalsForm(nil)
	return d
}

// turnsPerDay is the game's turns a day, which the wins' defaults
// scale with: BIGBANG's default when the game doesn't set it.
func turnsPerDay(v settings.Values) int { return v.Get("turns_per_day") }

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// classicSettings start a game that isn't from a preset: BIGBANG's
// defaults, except turns. BIGBANG's 60 a day ends a call just as it
// gets going; 250 is what many BBSes ran.
func classicSettings() settings.Values {
	v := settings.Defaults()
	v["turns_per_day"] = 250
	return v
}

// newGameForm shows the form, filled from a preset when one is picked
// (?preset=key). Preset cards are plain links, so picking one reloads
// the form with that edit's settings, which the creator can still change.
// app.js adds what was already filled in (name, visibility, add-ons) to
// the link, so picking a preset doesn't lose it.
func (s *Server) newGameForm(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	spec := universes.Spec{Name: q.Get("name"), Description: q.Get("description"), Visibility: universes.Invite, Settings: classicSettings(), Mods: q["mod"],
		// Both helpers, and port trades, are on unless switched off.
		AllowHelpers: q.Get("allow_helpers") != "0", AllowAssist: q.Get("allow_assist") != "0", PortTrades: q.Get("port_trades") != "0",
		NoForward: q.Get("allow_forward") == "0", RivalCloaks: q.Get("rival_cloaks") == "1"}
	if q.Get("visibility") == universes.Public {
		spec.Visibility = universes.Public
	}
	spec.Turns, _ = turnsFromForm(q) // app.js carries it across presets
	spec.DayEnds = dayEndsFromForm(q, spec.Turns)
	// Every bug fix starts on; app.js carries the creator's choice
	// (fixes=1 and a fix= per one left on) across presets.
	spec.Fixes = fixes.IDs()
	if q.Has("fixes") {
		spec.Fixes = q["fix"]
	}
	spec.Backports = q["backport"]
	key := q.Get("preset")
	if !q.Has("preset") {
		key = presets.Default
	}
	if p, ok := presets.Lookup(key); ok {
		spec.Settings = maps.Clone(p.Settings)
		if p.Mods != nil { // a house preset picks its own add-ons
			spec.Mods = slices.Clone(p.Mods)
		}
		// Picking an edit means wanting its ship names, so renaming
		// starts on; the creator can still switch it off.
		spec.Ships.Names = p.ShipNames.Changed()
		// Its ship stats too; they only change the data file.
		if p.ShipStats != nil {
			stats := *p.ShipStats
			spec.Ships.Stats = &stats
		}
	}
	p, _ := presets.Lookup(key)
	spec.Victory = presetVictory(p, turnsPerDay(spec.Settings))
	d := s.newGameData(spec, key, nil)
	if rows := presetRivals(p); len(rows) > 0 {
		d.Rivals = newRivalsForm(rows)
	}
	s.render(w, r, http.StatusOK, "game_new", page{Title: "Start a new game", Nav: "games", Data: d})
}

func (s *Server) createGame(w http.ResponseWriter, r *http.Request) {
	p := auth.From(r.Context())
	spec := universes.Spec{Name: r.PostFormValue("name"), Description: r.PostFormValue("description"),
		Visibility: r.PostFormValue("visibility"), Settings: settings.Values{},
		AllowHelpers: r.PostFormValue("allow_helpers") != "", AllowAssist: r.PostFormValue("allow_assist") != "",
		PortTrades: r.PostFormValue("port_trades") != "", NoForward: r.PostFormValue("allow_forward") == "",
		RivalCloaks: r.PostFormValue("rival_cloaks") != ""}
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
	spec.Fixes = append([]string{}, r.PostForm["fix"]...)
	spec.Backports = r.PostForm["backport"]
	if p, ok := presets.Lookup(r.PostFormValue("preset")); ok {
		spec.Preset = p.Key
	}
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
	stats, bad := shipStatsFromForm(r.PostForm)
	spec.Ships.Stats = stats
	if problem == "" {
		problem = bad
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
	rules, bad := victory.ParseForm(r.PostForm, turnsPerDay(spec.Settings))
	spec.Victory = rules
	if problem == "" {
		problem = bad
	}
	spec.Turns, bad = turnsFromForm(r.PostForm)
	if problem == "" {
		problem = bad
	}
	spec.DayEnds = dayEndsFromForm(r.PostForm, spec.Turns)
	rivalRows, edited := rivalRowsFromForm(r.PostForm)
	spec.Rivals, bad = rivalsFromRows(rivalRows)
	if problem == "" {
		problem = bad
	}
	if edited { // adding or removing a rival only shows the form again
		s.newGameAgain(w, r, spec, typed, rivalRows, "")
		return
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
		case errors.Is(err, universes.ErrTooMany), errors.Is(err, universes.ErrFull), errors.Is(err, universes.ErrRivalIsYou):
			problem = sentence(err.Error())
		case err != nil:
			log.Error("twmp: create game", "err", err)
			problem = "Couldn't create the game. Please try again."
		}
	}
	if problem != "" {
		s.newGameAgain(w, r, spec, typed, rivalRows, problem)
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
	Bang      bangProgress // the Big Bang's progress, while it runs
	Owner     bool
	Settings  []settingRow
	Mods      []mods.Mod
	Fixes     []fixes.Fix // bug fixes patched into the game
	Renamed   []shipRow   // ship classes renamed by patching the game
	ShipStats []changedStat
	Players   []universes.Player
	InviteURL string // the owner's: the current invite link, if any
	CanPlay   bool   // the Play page is on
	Helpers   []helpers.Helper
	Published []*replays.Highlight // highlights its players chose to show (feed.go)
	Latest    []feedItem           // the Daily Log's newest few (feed.go)
	Victory   *victory.Summary     // how the game is won; nil for games without wins
	Mine      *victory.Mine        // a member's own standing toward each win, while the game is on
	Stats     bool                 // the end-of-game stats are open to the caller (games_stats.go)
	Day       dayInfo              // when the day ends once everyone's done (games_day.go)
	Rolling   string               // a rolling game's turns, "" for classic (games_turns.go)
	Rivals    []rivalLine          // its computer rivals (games_rivals.go)
	Feedback  bool                 // the feedback box, for anyone signed in (feedback.go)
	Wait      *waitData            // a member finds someone else on: the email offer (play_wait.go)
	Forward   forwardInfo          // the fast forward button (games_forward.go)
	Ending    endingInfo           // the game's ending, for members (games_ending.go)
	Finish    *finishView          // the podium, race and moments, once the stats show (games_end.go)
	Scores    *victory.ScoreTable  // the Score tab: published while live, exact once the stats show
}

// loadGame finds the game in the path that the caller may see: members
// see their games, everyone signed in sees public ones. Others get a 404,
// so private games can't be discovered by id.
func (s *Server) loadGame(w http.ResponseWriter, r *http.Request) *universes.Universe {
	id := r.PathValue("id")
	if !validID(id) {
		http.NotFound(w, r)
		return nil
	}
	u, err := universes.Get(r.Context(), s.auth.Pool, id, auth.From(r.Context()).User.ID)
	if errors.Is(err, universes.ErrNotFound) || err == nil && u.Role == "" && u.Visibility != universes.Public {
		s.errorPage(w, r, http.StatusNotFound, "There's no such game, or it's private.")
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
		s.showGame(w, r, u)
	}
}

func (s *Server) showGame(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	d := gameData{U: u, Owner: u.OwnedBy(auth.From(r.Context()).User.ID), CanPlay: s.play != nil, Feedback: signedIn(r),
		Helpers: helpers.List()}
	players, err := universes.Players(r.Context(), s.auth.Pool, u.ID)
	if err != nil {
		log.Error("twmp: players", "err", err)
	}
	d.Players = players
	d.Rivals = s.rivalLines(r.Context(), u.ID)
	d.Day = gameDay(u, players)
	d.Published, err = replays.Published(r.Context(), s.auth.Pool, u.ID, 1)
	if err != nil {
		log.Error("twmp: published highlights", "err", err)
	}
	if u.Status == "ready" {
		d.Latest = s.latest(r.Context(), u)
	}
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
	d.Rolling = rollingLine(u)
	for _, id := range u.Fixes {
		if f, ok := fixes.Lookup(id); ok && f.Kind == fixes.BugFix { // the others show on their own
			d.Fixes = append(d.Fixes, f)
		}
	}
	for c, stock := range ships.StockNames {
		if n, ok := u.Ships.Names[c]; ok {
			d.Renamed = append(d.Renamed, shipRow{Class: c, Stock: stock, Name: n})
		}
	}
	d.ShipStats = changedStats(u.Ships)
	d.Victory = victory.SummaryOf(r.Context(), s.auth.Pool, u.ID, u.Victory, u.GameDayNumber(time.Now()), u.Over())
	d.Stats = d.Victory != nil && statsVisible(u, d.Victory.Result)
	if d.Victory != nil && u.Role != "" && !u.Over() && d.Victory.Result == nil {
		// Only the member's own progress and what the game made public
		// (victory.Mine says so): never another trader's numbers.
		d.Mine, err = victory.MineOf(r.Context(), s.auth.Pool, u.ID, auth.From(r.Context()).User.ID, u.Victory,
			u.GameDayNumber(time.Now()))
		if err != nil {
			log.Error("twmp: my standing", "universe", u.ID, "err", err)
		}
	}
	d.Wait = s.gameWait(r, u)
	d.Bang = progressOf(u)
	d.Forward = s.gameForward(r, u)
	d.Ending = s.gameEnding(r, u)
	if d.Stats {
		d.Finish = s.gameFinish(r, u, d.Victory.Result)
	}
	d.Scores = s.gameScores(r, u, d.Finish, d.Stats)
	s.render(w, r, http.StatusOK, "game", page{Title: u.Name, Nav: "games", Data: d})
}

func (s *Server) retryBang(w http.ResponseWriter, r *http.Request, u *universes.Universe) {
	if err := s.games.Retry(r.Context(), u.ID); err != nil {
		log.Error("twmp: retry big bang", "err", err)
	}
	http.Redirect(w, r, "/games/"+u.ID, http.StatusSeeOther)
}
