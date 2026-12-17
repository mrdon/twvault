package web

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/tw103d/ships"
	"github.com/mrdon/twvault/twmp/internal/presets"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/users"
)

// The new-game form's computer rivals (docs/server.md, "Rivals"). The
// creator adds them one at a time. app.js adds and removes rows in the
// page; without script, "Add a rival" and each "Remove" post the form
// back to itself.
// They are fixed once the game is made.

// rivalRow is one rival on the form, as typed, so a problem shows it
// back unchanged.
type rivalRow struct {
	Name, Preset                               string
	Boldness, Forgiveness, Loyalty, Chattiness string
}

// rivalDials are the dial fields, as the form names them.
var rivalDials = []struct{ Key, Label string }{
	{"boldness", "Boldness"}, {"forgiveness", "Forgiveness"}, {"loyalty", "Loyalty"}, {"chattiness", "Chattiness"},
}

// Dials pairs the row's typed dials with their fields, for the template.
func (r rivalRow) Dials() []rivalDial {
	vals := []string{r.Boldness, r.Forgiveness, r.Loyalty, r.Chattiness}
	out := make([]rivalDial, len(rivalDials))
	for i, d := range rivalDials {
		out[i] = rivalDial{Key: "rival_" + d.Key, Label: d.Label, Value: vals[i]}
	}
	return out
}

type rivalDial struct{ Key, Label, Value string }

// rivalsForm fills the form's Rivals section.
type rivalsForm struct {
	Rows    []rivalRow
	Presets []string
	Max     int
	NameMax int // rival names follow the handle rules
	// Names are made-up names, none of them a row's, for the rows
	// app.js adds; the creator can change them.
	Names []string
}

func rowNames(rows []rivalRow) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Name)
	}
	return out
}

// presetRivals are a preset's rivals as new rows: made-up names, each
// playing the persona the preset names, or one picked at random.
func presetRivals(p presets.Preset) []rivalRow {
	kinds := p.RivalKinds
	if kinds == nil {
		kinds = universes.RandomRivalPresets(p.Rivals)
	}
	names := universes.RivalNames(len(kinds), nil)
	rows := make([]rivalRow, len(names))
	for i := range rows {
		rows[i] = rivalRow{Name: names[i], Preset: kinds[i]}
	}
	return rows
}

// NewDials are an empty row's dials, for the row app.js copies.
func (f rivalsForm) NewDials() []rivalDial { return rivalRow{}.Dials() }

// CanAdd says whether another rival fits.
func (f rivalsForm) CanAdd() bool { return len(f.Rows) < f.Max }

func newRivalsForm(rows []rivalRow) rivalsForm {
	return rivalsForm{Rows: rows, Presets: universes.RivalPresets(), Max: universes.MaxRivals, NameMax: users.HandleMax,
		Names: universes.RivalNames(universes.MaxRivals, rowNames(rows))}
}

// rivalRowsFromForm reads the rows as typed, applying an "Add a rival"
// or a "Remove" press. edited says one was pressed: the form is shown
// again instead of making the game.
func rivalRowsFromForm(form url.Values) (rows []rivalRow, edited bool) {
	names := form["rival_name"]
	col := func(key string, i int) string {
		if v := form[key]; i < len(v) {
			return strings.TrimSpace(v[i])
		}
		return ""
	}
	for i := range names {
		rows = append(rows, rivalRow{Name: strings.TrimSpace(names[i]), Preset: col("rival_preset", i),
			Boldness: col("rival_boldness", i), Forgiveness: col("rival_forgiveness", i),
			Loyalty: col("rival_loyalty", i), Chattiness: col("rival_chattiness", i)})
	}
	if v := form.Get("remove_rival"); v != "" {
		if i, err := strconv.Atoi(v); err == nil && i >= 0 && i < len(rows) {
			rows = append(rows[:i], rows[i+1:]...)
		}
		return rows, true
	}
	if form.Get("add_rival") != "" {
		if len(rows) < universes.MaxRivals {
			rows = append(rows, rivalRow{Name: universes.RivalNames(1, rowNames(rows))[0], Preset: defaultRivalPreset})
		}
		return rows, true
	}
	return rows, false
}

// defaultRivalPreset is the preset a new row starts on: the plain
// trader, which every other preset is measured against.
const defaultRivalPreset = "merchant"

// rivalsFromRows turns the rows into the game's rivals, leaving out
// rows without a name (added and never filled in). Names, presets, the
// cap and duplicates are universes.CheckRivals's, with the rest of the
// game; here only what the form itself can get wrong.
func rivalsFromRows(rows []rivalRow) ([]universes.Rival, string) {
	var out []universes.Rival
	for _, r := range rows {
		if r.Name == "" {
			continue
		}
		rv := universes.Rival{Name: r.Name, Preset: r.Preset}
		for _, d := range []struct {
			typed string
			dst   **int
		}{{r.Boldness, &rv.Dials.Boldness}, {r.Forgiveness, &rv.Dials.Forgiveness},
			{r.Loyalty, &rv.Dials.Loyalty}, {r.Chattiness, &rv.Dials.Chattiness}} {
			if d.typed == "" {
				continue
			}
			n, err := strconv.Atoi(d.typed)
			if err != nil || n < 0 || n > 10 {
				return nil, "A rival's dials go from 0 to 10, or blank for the preset's."
			}
			*d.dst = &n
		}
		out = append(out, rv)
	}
	if len(out) > universes.MaxRivals {
		return nil, sentence(universes.ErrTooManyRivals.Error())
	}
	return out, ""
}

// rivalLine is a rival as the join and game pages show it.
type rivalLine struct{ Name, Preset string }

// rivalLines are the game's rivals for its pages; none if they can't be
// read (logged: the page still shows).
func (s *Server) rivalLines(ctx context.Context, universeID string) []rivalLine {
	rs, err := universes.Rivals(ctx, s.auth.Pool, universeID)
	if err != nil {
		log.Error("twmp: rivals", "universe", universeID, "err", err)
	}
	var out []rivalLine
	for _, r := range rs {
		out = append(out, rivalLine{Name: r.Name, Preset: r.Preset})
	}
	return out
}

// newGameAgain shows the new-game form again as posted: with a problem
// (the settings opened, in case it is one of theirs), or after a rival
// was added or removed.
func (s *Server) newGameAgain(w http.ResponseWriter, r *http.Request, spec universes.Spec, typed ships.Renames,
	rows []rivalRow, problem string) {
	d := s.newGameData(spec, r.PostFormValue("preset"), typed)
	d.RenameShips = r.PostFormValue("rename_ships") != ""
	d.Rivals = newRivalsForm(rows)
	status := http.StatusOK
	if problem != "" {
		d.Advanced, status = true, http.StatusBadRequest
	}
	s.render(w, r, status, "game_new", page{Title: "Start a new game", Nav: "games", Error: problem, Data: d})
}
