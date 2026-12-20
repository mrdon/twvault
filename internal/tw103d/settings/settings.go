// Package settings reads and writes the game-wide settings of a
// TradeWars 2002 v1.03d game: the ones a sysop changes with TEDIT, kept
// in the general record at the start of TWDATA.DAT.
//
// TEDIT is an interactive full-screen program, so tools that set up a
// game unattended write the record directly instead, through package
// twdata, which knows where each field is. Only fields checked against
// TEDIT are listed (see Fields; twdata.Game says how). testdata holds
// the general records the checks used.
//
// A few settings TEDIT has no field for are constants in the game's
// program instead (Field.Program): writing one patches the game's copy
// of TW2002.OVR (package fixes), so the sysop sets them the same way.
package settings

import (
	"fmt"

	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// DataFile is the game data file holding the general record.
const DataFile = twdata.DataFile

// Field is one setting in the general record (twdata.Game).
type Field struct {
	Key  string // stable name, e.g. "turns_per_day"
	Name string // plain words for a form
	Help string // a short explanation, "" if the name says it all
	// Of is the field in the general record; nil for a Program field.
	Of func(*twdata.Game) *int
	// Program fields are constants in TW2002.OVR, patched by Write
	// (fixes.SetPortRegen) rather than kept in the general record.
	Program  bool
	Min, Max int
	// Bool fields are yes/no: 0 or 1.
	Bool bool
	// ZeroMeans, if non-zero, is the value TEDIT shows (and writes when
	// it saves) for a stored 0: BIGBANG leaves some fields at 0.
	ZeroMeans int
}

// Fields are the settings TEDIT shows, as checked against it (see
// twdata.Game for how).
var Fields = []Field{
	{Key: "turns_per_day", Name: "Turns per day", Of: func(g *twdata.Game) *int { return &g.TurnsPerDay }, Min: 1, Max: 9999,
		Help: "Base moves each trader gets a day (ships multiply it)."},
	{Key: "initial_credits", Name: "Starting credits", Of: func(g *twdata.Game) *int { return &g.InitialCredits }, Min: 0, Max: 32767},
	{Key: "initial_fighters", Name: "Starting fighters", Of: func(g *twdata.Game) *int { return &g.InitialFighters }, Min: 0, Max: 2500},
	{Key: "initial_holds", Name: "Starting cargo holds", Of: func(g *twdata.Game) *int { return &g.InitialHolds }, Min: 1, Max: 75},
	{Key: "inactive_days", Name: "Days before an idle trader is deleted", Of: func(g *twdata.Game) *int { return &g.InactiveDays }, Min: 1, Max: 999},
	{Key: "ferrengi_regen", Name: "Ferrengi regeneration (percent)", Of: func(g *twdata.Game) *int { return &g.FerrengiRegen }, Min: 0, Max: 100,
		Help: "How much of their strength the Ferrengi win back each night."},
	{Key: "ferrengi_move", Name: "Ferrengi move odds (1 in N)", Of: func(g *twdata.Game) *int { return &g.FerrengiMove }, Min: 1, Max: 1000, ZeroMeans: 30,
		Help: "Each time a trader moves, a Ferrengi moves with a chance of 1 in N. Smaller is busier."},
	{Key: "alien_move", Name: "Alien move odds (1 in N)", Of: func(g *twdata.Game) *int { return &g.AlienMove }, Min: 1, Max: 1000, ZeroMeans: 30},
	{Key: "lock_aliases", Name: "Make traders use their real names", Of: func(g *twdata.Game) *int { return &g.LockAliases }, Bool: true, Max: 1,
		Help: "TEDIT's \"Lock out aliases\"."},
	{Key: "show_stardock", Name: "Show where the StarDock is", Of: func(g *twdata.Game) *int { return &g.ShowStarDock }, Bool: true, Max: 1,
		Help: "Lists the StarDock's sector in the game status."},
	{Key: "max_corp_members", Name: "Traders allowed on a corp", Of: func(g *twdata.Game) *int { return &g.MaxCorpMembers }, Min: 0, Max: 150,
		Help: "0 means no limit."},
	{Key: "max_planets_sector", Name: "Planets allowed in one sector", Of: func(g *twdata.Game) *int { return &g.MaxPlanetsSector }, Min: 1, Max: 150},
	{Key: "colonist_regen", Name: "Colonists born on Terra each day", Of: func(g *twdata.Game) *int { return &g.ColonistRegen }, Min: 0, Max: 32767},
	{Key: "fedspace_ship_limit", Name: "Ships that may stay in FedSpace overnight", Of: func(g *twdata.Game) *int { return &g.FedSpaceShipLimit }, Min: 0, Max: 151,
		Help: "0 evicts everyone; 151 turns the limit off."},
	{Key: "photon_duration", Name: "Photon wave length (seconds)", Of: func(g *twdata.Game) *int { return &g.PhotonDuration }, Min: 0, Max: 60,
		Help: "0 turns Photon Missiles off."},
	{Key: "port_regen", Name: "Port regeneration (percent of capacity a day)", Program: true, Min: 0, Max: fixes.MaxPortRegenPercent,
		Help: "How fast a port's stock grows back once traded down. 0 means ports never regrow."},
	{Key: "port_regen_days", Name: "Days of regrowth a port catches up", Program: true, Min: 1, Max: fixes.MaxPortRegenDays,
		Help: "A port left alone longer than this grows no more."},
	{Key: "login_tax", Name: "Login tax (percent)", Program: true, Min: 0, Max: fixes.MaxLoginTax,
		Help: "Share of the credits aboard a good trader with over 50,000 pays on entering the game. 1.03d took 10%."},
}

// Program fields' keys: fixes.PortRegen's and the login tax.
const (
	keyPortRegen     = "port_regen"
	keyPortRegenDays = "port_regen_days"
	keyLoginTax      = "login_tax"
)

// PortRegen is the game's port regrowth, as the program fields hold it.
func (v Values) PortRegen() fixes.PortRegen {
	return fixes.PortRegen{Percent: v.Get(keyPortRegen), Days: v.Get(keyPortRegenDays)}
}

// Values maps Field.Key to a value (0 or 1 for Bool fields).
type Values map[string]int

// Field returns the field with the given key.
func Lookup(key string) (Field, bool) {
	for _, f := range Fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}

// Defaults are the values a fresh BIGBANG gives a game, as TEDIT shows
// them.
func Defaults() Values {
	return Values{
		"turns_per_day": 60, "initial_credits": 300, "initial_fighters": 30,
		"initial_holds": 20, "inactive_days": 21, "ferrengi_regen": 20,
		"ferrengi_move": 30, "alien_move": 30, "lock_aliases": 0, "show_stardock": 0,
		"max_corp_members": 5, "max_planets_sector": 5, "colonist_regen": 750,
		"fedspace_ship_limit": 0, "photon_duration": 0,
		keyPortRegen: fixes.StockPortRegen.Percent, keyPortRegenDays: fixes.StockPortRegen.Days,
		keyLoginTax: fixes.StockLoginTax,
	}
}

// Validate checks every value is a known field within its range.
// Get is the game's value for key: v's, or BIGBANG's default, which a
// game made without the setting has (Write changes only what v holds).
func (v Values) Get(key string) int {
	if n, ok := v[key]; ok {
		return n
	}
	return Defaults()[key]
}

func (v Values) Validate() error {
	for k, n := range v {
		f, ok := Lookup(k)
		if !ok {
			return fmt.Errorf("unknown setting %q", k)
		}
		if n < f.Min || n > f.Max {
			return fmt.Errorf("%s must be from %d to %d", f.Name, f.Min, f.Max)
		}
	}
	return nil
}

// Read returns every field's value from the game in gameDir.
func Read(gameDir string) (Values, error) {
	g, err := twdata.ReadGame(gameDir)
	if err != nil {
		return nil, err
	}
	r, err := fixes.ReadPortRegen(gameDir)
	if err != nil {
		return nil, err
	}
	tax, err := fixes.ReadLoginTax(gameDir)
	if err != nil {
		return nil, err
	}
	v := values(g)
	v[keyPortRegen], v[keyPortRegenDays] = r.Percent, r.Days
	v[keyLoginTax] = tax
	return v, nil
}

// Decode reads the fields from a general record (at least 248 bytes).
// Program fields aren't in it, so it leaves them out.
func Decode(rec []byte) Values { return values(twdata.DecodeGame(rec)) }

func values(g twdata.Game) Values {
	out := Values{}
	for _, f := range Fields {
		if f.Program {
			continue
		}
		n := *f.Of(&g)
		if n == 0 && f.ZeroMeans != 0 {
			n = f.ZeroMeans
		}
		out[f.Key] = n
	}
	return out
}

// set puts the given values in g; fields not in v are left alone.
func set(g *twdata.Game, v Values) error {
	if err := v.Validate(); err != nil {
		return err
	}
	for _, f := range Fields {
		if n, ok := v[f.Key]; ok && !f.Program {
			*f.Of(g) = n
		}
	}
	return nil
}

// Encode writes the given values into a general record in place; fields
// not in v, and Program fields, are left alone.
func Encode(rec []byte, v Values) error {
	if err := v.Validate(); err != nil {
		return err
	}
	if len(rec) < twdata.GameSize {
		return fmt.Errorf("general record is %d bytes, want %d", len(rec), twdata.GameSize)
	}
	g := twdata.DecodeGame(rec)
	if err := set(&g, v); err != nil {
		return err
	}
	b, err := g.Encode()
	if err != nil {
		return err
	}
	copy(rec, b)
	return nil
}

// Write sets the given values in the game in gameDir. Run it only while
// no game program has the files open, and, for a Program field, before
// the session that should see it is recorded: a recording holds the
// files it starts from, programs included.
func Write(gameDir string, v Values) error {
	g, err := twdata.ReadGame(gameDir)
	if err != nil {
		return err
	}
	if err := set(&g, v); err != nil {
		return err
	}
	if err := twdata.WriteGame(gameDir, g); err != nil {
		return err
	}
	if tax, ok := v[keyLoginTax]; ok {
		if err := fixes.SetLoginTax(gameDir, tax); err != nil {
			return err
		}
	}
	_, percent := v[keyPortRegen]
	_, days := v[keyPortRegenDays]
	if !percent && !days {
		return nil
	}
	// Only what v holds changes; the other comes from the program.
	r, err := fixes.ReadPortRegen(gameDir)
	if err != nil {
		return err
	}
	if percent {
		r.Percent = v[keyPortRegen]
	}
	if days {
		r.Days = v[keyPortRegenDays]
	}
	return fixes.SetPortRegen(gameDir, r)
}
