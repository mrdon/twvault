package presets

import "github.com/mrdon/twvault/internal/tw103d/settings"

// Default is the preset the new-game form starts on.
const Default = "casual"

// kelvinWith is BIGBANG's defaults with TW Kelvin's quality-of-life
// settings (StarDock shown, a 3,000-credit start, photons on, idle
// traders kept a month, 2.0's 5% login tax) and the given changes.
func kelvinWith(v settings.Values) settings.Values {
	out := classicWith(settings.Values{"show_stardock": 1, "initial_credits": 3000,
		"photon_duration": 10, "inactive_days": 30, "login_tax": 5})
	for k, n := range v {
		out[k] = n
	}
	return out
}

// funMods are the add-ons most presets start with: news and events
// that keep the universe moving, missions, and a port restocker that
// blunts the sell-steal cycle.
var funMods = []string{"rmsg", "restock", "events", "missions"}

// house are TW Kelvin's own presets. Turns stay in the hundreds where
// rivals play: a faster ship multiplies them, and every rival plays
// its whole day, so a big day makes for long waits between calls.
var house = []Preset{{
	Key: "casual", Name: "Casual with Bots",
	Blurb:      "400 turns a day, 5 bots, StarDock shown, fun add-ons.",
	Settings:   kelvinWith(settings.Values{"turns_per_day": 400}),
	RivalKinds: []string{"merchant", "pirate", "raider", "baron", "careful"},
	Mods:       funMods,
}, {
	Key: "crowded", Name: "Crowded Galaxy",
	Blurb:      "10 bots of every kind keep the universe busy.",
	Settings:   kelvinWith(settings.Values{"turns_per_day": 300}),
	RivalKinds: []string{"merchant", "careful", "reckless", "raider", "pirate", "baron", "warlord", "thief", "merchant", "baron"},
	Mods:       []string{"rmsg", "restock", "events"},
}, {
	Key: "sprint", Name: "Score Sprint",
	Blurb:      "7 days, high score wins. 500 turns a day, 3 bots.",
	Settings:   kelvinWith(settings.Values{"turns_per_day": 500}),
	RivalKinds: []string{"merchant", "raider", "baron"},
	Mods:       []string{"restock"},
	Wins:       &Wins{Days: 7},
}, {
	Key: "turf", Name: "Turf War",
	Blurb:      "Hold the most sectors with fighters. 14 days, warlords push back.",
	Settings:   kelvinWith(settings.Values{"turns_per_day": 400, "initial_fighters": 200}),
	RivalKinds: []string{"warlord", "raider", "pirate", "merchant"},
	Mods:       []string{"rmsg", "restock", "events"},
	Wins:       &Wins{Days: 14, On: []string{"area"}},
}, {
	Key: "sandbox", Name: "Sandbox",
	Blurb:      "No end date. Bank interest, 2 easygoing bots.",
	Settings:   kelvinWith(settings.Values{"turns_per_day": 300, "inactive_days": 999}),
	RivalKinds: []string{"merchant", "careful"},
	Mods:       []string{"twbank", "rmsg", "restock", "events", "missions"},
	Wins:       &Wins{Days: 30, Endless: true, On: []string{"bases", "experience", "area"}},
}, {
	Key: "bigturns", Name: "Big Turns",
	Blurb:      "2,500 turns a day for long sessions. 10,000 credits, 2 bots.",
	Settings:   kelvinWith(settings.Values{"turns_per_day": 2500, "initial_credits": 10000, "initial_holds": 40, "photon_duration": 20}),
	RivalKinds: []string{"merchant", "raider"},
	Mods:       funMods,
}, {
	Key: "original", Name: "Original 1.03d",
	Blurb:    "As BBSes ran it: 250 turns a day, StarDock hidden, 10% tax, no add-ons.",
	Settings: classicWith(settings.Values{"turns_per_day": 250}),
	Mods:     []string{},
}}

// retired presets are no longer offered; games made from them still
// look them up by key.
var retired = []Preset{{
	Key: "fast", Name: "Fast Start",
	Blurb:    "1,000 turns a day, 3,000 credits, StarDock shown, photons on, 5 bots.",
	Settings: classicWith(settings.Values{"turns_per_day": 1000, "initial_credits": 3000, "show_stardock": 1, "photon_duration": 20}),
	Rivals:   5,
}}
