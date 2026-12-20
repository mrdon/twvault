package presets

import (
	"fmt"
	"github.com/mrdon/twvault/twmp/internal/textfmt"
	"sort"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/internal/tw103d/ships"
)

// How a TWGS setting carries over to 1.03d.
type Kind string

const (
	Exact   Kind = "exact"   // same meaning, same value
	Approx  Kind = "approx"  // same idea, value clamped or reinterpreted
	Dropped Kind = "dropped" // 1.03d has no such setting
)

// Field is one TWGS setting and what became of it.
type Field struct {
	From  string // "Section/Key" in GAMESTAT.LST
	Value string // as the archive has it
	Kind  Kind
	To    string // settings key, if mapped
	Set   int    // value written, if mapped
	Note  string // why it's approximate
	Group string // what kind of setting was dropped
}

// Result is an archive mapped to 1.03d.
type Result struct {
	Settings settings.Values // 1.03d defaults with the mapped values on top
	Fields   []Field
	Sectors  int
	Ships    []string // the edit's ship types, in record order
	// Renames are the edit's names for the 16 ship classes 1.03d shares
	// with TWGS (same numbers, same order); classes the edit left alone,
	// marked unused, or named too long for 1.03d aren't in it.
	Renames ships.Renames
	// NameNotes say which of the edit's names didn't fit.
	NameNotes []string
	// Stats are the 16 classes' stats: 1.03d's, with what the edit
	// changed from TW3's stock ships on top (StatsCarried if anything).
	// StatNotes say what had to change to fit.
	Stats        [ships.Classes]ships.ClassStats
	StatsCarried bool
	StatNotes    []string
	TurnsChanged bool // the edit changed turns per warp, which isn't carried
	// Extra are the edit's ship types past the 16 classes, which 1.03d
	// can't have.
	Extra   []string
	Planets bool // the edit has its own planet types
}

// Counts returns how many settings mapped exactly, approximately, or not
// at all.
func (r Result) Counts() (exact, approx, dropped int) {
	for _, f := range r.Fields {
		switch f.Kind {
		case Exact:
			exact++
		case Approx:
			approx++
		default:
			dropped++
		}
	}
	return
}

// mapper turns a TWGS value into a 1.03d one; note is set when the value
// had to change.
type mapper struct {
	to   string
	conv func(v string, f settings.Field) (n int, note string, ok bool)
}

// Mappings is every TWGS setting 1.03d has a home for. 1.03d settings
// with no TWGS counterpart (Ferrengi regeneration and move odds, alien
// move odds) keep their BIGBANG defaults. So does Terra's colonist rate:
// TWGS edits set it for universes 5 to 30 times larger (often 65,535,
// the largest value it holds), and copying that would flood 1.03d's
// 1,000 sectors with colonists. Port regeneration keeps 1.03d's 5% a day
// for up to 10 days: TWGS regrows ports by its own model (Production
// Rate, Max Production Regen), whose numbers don't mean the same thing.
var mappings = map[string]mapper{
	"General Info/Turn Base":           {"turns_per_day", turns},
	"Startup/Initial Fighters":         {"initial_fighters", clamped},
	"Startup/Initial Credits":          {"initial_credits", clamped},
	"Startup/Initial Holds":            {"initial_holds", clamped},
	"Settings/Days Til Deletion":       {"inactive_days", clamped},
	"General Info/Show Stardock":       {"show_stardock", boolean(false)},
	"Settings/Allow Aliases":           {"lock_aliases", boolean(true)},
	"Settings/Max Corp Members":        {"max_corp_members", clamped},
	"Settings/Max Planet Sector":       {"max_planets_sector", clamped},
	"Settings/FedSpace Ship Limit":     {"fedspace_ship_limit", fedspace},
	"Settings/Photon Missile Duration": {"photon_duration", clamped},
}

// Metadata isn't a rule of the game: versions, dates, seeds, reports.
func metadata(key string) bool {
	section, name, _ := strings.Cut(key, "/")
	switch section {
	case "Version", "Reports", "Access Schedule":
		return true
	}
	switch name {
	case "Start Day", "Defined Start Day", "Random Factor", "Last Bust Clear Day",
		"Last Extern Day", "Game Age", "Password Game", "Password Editor", "Closed Game":
		return true
	}
	return false
}

// groups sorts dropped settings into a few plain-words kinds.
var groups = map[string]string{
	"Costs":            "Hardware prices",
	"Timing":           "Connection timing and delays",
	"Emulation":        "Connection timing and delays",
	"Tournament":       "Tournament rules (deaths allowed, entry deadline)",
	"Universe":         "Universe layout",
	"Bigbang Settings": "Universe layout",
}

var groupByName = map[string]string{
	"Production Rate": "Port and trading rules", "Max Production Regen": "Port and trading rules",
	"Port Production Max": "Port and trading rules", "Trade Percent": "Port and trading rules",
	"Steal Factor": "Port and trading rules", "Rob Factor": "Port and trading rules",
	"Steal Buy": "Port and trading rules", "Rob Delay": "Port and trading rules",
	"Allow MBBS MegaRob Bug": "Port and trading rules", "Max Bank Credits": "Port and trading rules",
	"Clear Bust Days": "Port and trading rules",
	"Ship Delay Mode": "Connection timing and delays", "Ether Delay Mode": "Connection timing and delays",
	"Max Commands": "Connection timing and delays", "Time Online": "Connection timing and delays",
	"Inactive Time": "Connection timing and delays", "Minimum Login Time": "Connection timing and delays",
	"Turn Accumulation Days": "Turn bank",
	"Internal Aliens":        "Universe layout", "Internal Ferrengi": "Universe layout",
	"New Player Planets": "Universe layout", "Max Terra Colonists": "Universe layout",
	"Alien Sleep Mode": "Universe layout", "Colonist Regen Rate": "Universe layout",
}

func groupOf(key string) string {
	section, name, _ := strings.Cut(key, "/")
	if g, ok := groupByName[name]; ok {
		return g
	}
	if g, ok := groups[section]; ok {
		return g
	}
	if section == "Settings" {
		return "Combat and other rules"
	}
	return "Other settings"
}

// Map carries an archive's settings over to 1.03d. fit holds hand-picked
// shorter names for ship names too long for 1.03d (see fitName).
func Map(a *Archive, fit map[string]string) Result {
	r := Result{Settings: settings.Defaults(), Planets: a.PlanetBytes > 0}
	// These edits were made for later versions, which tax at 2.0's 5%.
	r.Settings["login_tax"] = 5
	r.Sectors, _ = number(a.GameStat["Universe/Sectors"])
	names := make([]string, len(a.Ships))
	for i, t := range a.Ships {
		names[i] = t.Name
	}
	r.Renames, r.NameNotes = renames(names, fit)
	ss := shipStats(a.Ships, r.Renames)
	r.Stats, r.StatsCarried, r.StatNotes, r.TurnsChanged = ss.Stats, ss.Carried, ss.Notes, ss.TurnsChanged
	for i, s := range names {
		if s != "" && !strings.HasPrefix(s, "Alien Derelict") {
			r.Ships = append(r.Ships, s)
			if i >= ships.Classes && !filler[strings.ToLower(s)] {
				r.Extra = append(r.Extra, s)
			}
		}
	}
	keys := make([]string, 0, len(a.GameStat))
	for k := range a.GameStat {
		if !metadata(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := a.GameStat[k]
		f := Field{From: k, Value: v, Kind: Dropped}
		if m, ok := mappings[k]; ok {
			sf, _ := settings.Lookup(m.to)
			if n, note, ok := m.conv(v, sf); ok {
				f.To, f.Set, f.Note = m.to, n, note
				f.Kind = Exact
				if note != "" {
					f.Kind = Approx
				}
				r.Settings[m.to] = n
			}
		}
		// 1.03d's universe is always 1,000 sectors: a match needs nothing set.
		if n, _ := number(v); k == "Universe/Sectors" && n == 1000 {
			f.Kind = Exact
		}
		if f.Kind == Dropped {
			f.Group = groupOf(k)
		}
		r.Fields = append(r.Fields, f)
	}
	return r
}

// filler names mark a TWGS ship record as unused.
var filler = map[string]bool{"": true, "n/a": true, "unused": true}

// renames reads an edit's names for 1.03d's classes. TWGS Gold's first 16
// ship records are 1.03d's 16 classes, so a themed edit renames them in
// place (the WWII edit's record 1, the Merchant Cruiser, is the
// "AT-6 Texan"). Names that don't fit 1.03d are shortened, not dropped.
func renames(names []string, fit map[string]string) (ships.Renames, []string) {
	out := ships.Renames{}
	var notes []string
	for c := 0; c < ships.Classes && c < len(names); c++ {
		n := strings.Join(strings.Fields(names[c]), " ")
		// TWGS fills the records an edit deleted with alien derelicts.
		if filler[strings.ToLower(n)] || strings.EqualFold(n, ships.StockNames[c]) || strings.HasPrefix(n, "Alien Derelict") {
			continue
		}
		if ships.CheckName(n) != nil {
			short, ok := fitName(n, fit)
			if !ok {
				notes = append(notes, fmt.Sprintf("Ship name %q doesn't fit 1.03d; the %s keeps its name", n, ships.StockNames[c]))
				continue
			}
			notes = append(notes, fmt.Sprintf("Ship name %q became %q to fit 1.03d's %d letters", n, short, ships.MaxName))
			n = short
		}
		out[c] = n
	}
	return out, notes
}

// number reads the leading number of values like "1,200 Turns",
// "5,000 cr", "3%" or "$100".
func number(v string) (int, bool) {
	v = strings.TrimPrefix(strings.ReplaceAll(v, ",", ""), "$")
	end := 0
	for end < len(v) && v[end] >= '0' && v[end] <= '9' {
		end++
	}
	n, err := strconv.Atoi(v[:end])
	return n, err == nil
}

func clamped(v string, f settings.Field) (int, string, bool) {
	n, ok := number(v)
	if !ok {
		return 0, "", false
	}
	switch {
	case n > f.Max:
		return f.Max, fmt.Sprintf("%s: %s became %s, the most 1.03d allows", f.Name, textfmt.Comma(n), textfmt.Comma(f.Max)), true
	case n < f.Min:
		return f.Min, fmt.Sprintf("%s: %s became %s, the least 1.03d allows", f.Name, textfmt.Comma(n), textfmt.Comma(f.Min)), true
	}
	return n, "", true
}

func turns(v string, f settings.Field) (int, string, bool) {
	if strings.EqualFold(v, "Unlimited") {
		return f.Max, fmt.Sprintf("%s: unlimited became %s, the most 1.03d allows", f.Name, textfmt.Comma(f.Max)), true
	}
	return clamped(v, f)
}

// fedspace: 1.03d evicts everyone at 0 and needs 151 to turn the limit
// off. TWGS's 0 is taken to mean no limit, the gentler reading.
func fedspace(v string, f settings.Field) (int, string, bool) {
	if n, ok := number(v); ok && n == 0 {
		return f.Max, f.Name + ": 0 was read as no limit", true
	}
	return clamped(v, f)
}

func boolean(invert bool) func(string, settings.Field) (int, string, bool) {
	return func(v string, _ settings.Field) (int, string, bool) {
		var b bool
		switch strings.ToLower(v) {
		case "true", "yes":
			b = true
		case "false", "no":
		default:
			return 0, "", false
		}
		if b != invert {
			return 1, "", true
		}
		return 0, "", true
	}
}

// DroppedSummary lists, in plain words, what of the edit 1.03d can't
// have: the universe size, the ship and planet types, then each group of
// dropped settings with a count.
func (r Result) DroppedSummary() []string {
	var out []string
	if r.Sectors != 0 && r.Sectors != 1000 {
		out = append(out, fmt.Sprintf("%s sectors (1.03d always has 1,000)", textfmt.Comma(r.Sectors)))
	}
	if r.TurnsChanged {
		out = append(out, "Its ships' turns per warp (1.03d counts moves its own way)")
	}
	if len(r.Extra) > 0 {
		eg := r.Extra[:min(len(r.Extra), 4)]
		out = append(out, fmt.Sprintf("%d extra TradeWars 3 ship types, e.g. %s (1.03d has no room for more classes)",
			len(r.Extra), strings.Join(eg, ", ")))
	}
	if r.Planets {
		out = append(out, "Its planet types (1.03d's are fixed)")
	}
	counts := map[string]int{}
	var order []string
	for _, f := range r.Fields {
		if f.Kind != Dropped || f.From == "Universe/Sectors" {
			continue
		}
		if counts[f.Group] == 0 {
			order = append(order, f.Group)
		}
		counts[f.Group]++
	}
	sort.Strings(order)
	for _, g := range order {
		out = append(out, fmt.Sprintf("%s (%d)", g, counts[g]))
	}
	return out
}

// Notes lists the settings whose values had to change, the ship names
// that didn't fit, and the ship stats that had to change.
func (r Result) Notes() []string {
	var out []string
	for _, f := range r.Fields {
		if f.Kind == Approx {
			out = append(out, f.Note)
		}
	}
	out = append(out, r.NameNotes...)
	return append(out, r.StatNotes...)
}
