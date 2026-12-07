package assist

import (
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// The contract with front ends: Run hands out a View after anything
// changes and takes Input back. Both travel as JSON (the web page gets
// each View as an "assist:" frame), so the json names below are the
// contract; twmp/docs/helper-features.md is the spec they follow.

// View is what the helper offers now, for a front end to draw however
// it likes: a TWX-style menu in the terminal's colours, a SWATH-style
// panel, or plain text over telnet.
//
// Example (JSON):
//
//	{"ready":true,"sector":2,
//	 "settings":{"keep":0,"haggle":"best"},
//	 "ship":{"sector":2,"turns":96,"credits":9600,"holds":20,"holds_empty":0,
//	         "cargo":{"fuel_ore":20,"organics":0,"equipment":0}},
//	 "report":{"title":"Path to 4","rows":["Path to 4: 2 > 3 > 4 (2 hops)"]},
//	 "sections":[
//	  {"id":"here","title":"From here","items":[
//	   {"id":"pair:3:2","key":"1","label":"Pair trade from here: 3 ⇄ 2","detail":"Equipment, Fuel Ore back",
//	    "asks":[{"prompt":"Rounds","default":"10"},{"prompt":"Keep turns","default":"0"}]}]},
//	  {"id":"settings","title":"Settings","items":[
//	   {"id":"haggle","key":"H","label":"Haggle: best",
//	    "asks":[{"prompt":"Haggle","default":"best","choices":["best","quick"]}]}]}]}
type View struct {
	// Ready: the items can run now (the game waits at its command prompt
	// and no errand is running). An Input's Run sent when not Ready is
	// ignored, so a front end offers items only then.
	Ready   bool     `json:"ready"`
	Sector  int      `json:"sector,omitempty"` // where the ship is, 0 if not yet known
	Running *Running `json:"running,omitempty"`
	// Note is how the last errand ended, or why a choice was refused.
	// Cleared when the next item runs.
	Note string `json:"note,omitempty"`
	// NoteKind says what Note means, so a front end needn't read its
	// words: NoteDone, NoteStopped or NoteFailed; omitted with no note.
	NoteKind string `json:"note_kind,omitempty"`
	// Report is a read-only result (a path, the ports known, dead ends)
	// for a report pane or the menu box. Cleared by the next Input of
	// any kind.
	Report *Report `json:"report,omitempty"`
	// Settings echoes the player's settings, for a status bar.
	Settings Settings `json:"settings"`
	// Ship is the player's own ship and trader as the game's status
	// displays last showed them (own state only: fog of war). Omitted
	// until a status is seen.
	Ship *Ship `json:"ship,omitempty"`
	// Port is the port in the ship's sector as the player knows it
	// (port.go), for a port panel. Omitted where there is none.
	Port *Port `json:"port,omitempty"`
	// Sections in a fixed order: here, pairs, planets, commands,
	// reports, settings. A section with no items is left out.
	Sections []Section `json:"sections"`
}

// Note kinds.
const (
	// NoteDone: the errand or choice finished as asked, including an
	// errand that ended at the player's turn reserve, a setting
	// changed, and a report with nothing to list.
	NoteDone = "done"
	// NoteStopped: the player asked it to stop.
	NoteStopped = "stopped"
	// NoteFailed: the game refused or an action was not ok, nothing
	// was reachable, the game exited, or an answer was not understood.
	NoteFailed = "failed"
)

// Running is the errand under way.
type Running struct {
	Label    string `json:"label"`              // "Pair trading 3 ⇄ 2"
	Progress string `json:"progress,omitempty"` // "round 2 of 10, +800 cr, keeping 10 turns"
	Stopping bool   `json:"stopping,omitempty"` // asked to stop: it ends after the action under way
}

// Report is a read-only result. Without Columns each row is a line of
// text. With Columns it is a table: each row holds one cell per column,
// the cells joined by a tab ("\t"), so a front end without tables can
// still print a row as a line.
type Report struct {
	Title   string   `json:"title"`
	Columns []string `json:"columns,omitempty"`
	Rows    []string `json:"rows"`
}

// Settings are the player's choices that outlast an errand, kept in
// the notebook.
type Settings struct {
	// Keep is the turn reserve: errands that spend turns stop before
	// dipping below it (0: no reserve). It is the default of every
	// "Keep turns" question, and the last answer given to one.
	Keep int `json:"keep"`
	// Haggle is how pair trading haggles: "best" or "quick".
	Haggle string `json:"haggle"`
}

// Ship is the player's own state from status events; each field is
// omitted while unknown.
type Ship struct {
	Sector     *int          `json:"sector,omitempty"`
	Turns      *int          `json:"turns,omitempty"`
	Credits    *int64        `json:"credits,omitempty"`
	Holds      *int          `json:"holds,omitempty"`
	HoldsEmpty *int          `json:"holds_empty,omitempty"`
	Cargo      *events.Cargo `json:"cargo,omitempty"` // {fuel_ore, organics, equipment}
	Colonists  *int          `json:"colonists,omitempty"`
	Fighters   *int          `json:"fighters,omitempty"`
	Shields    *int          `json:"shields,omitempty"`
	Alignment  *int          `json:"alignment,omitempty"`
	Experience *int          `json:"experience,omitempty"`
	ShipType   string        `json:"ship_type,omitempty"`
}

// Section IDs, in the order a View lists them. The minimal layout
// draws only SectionHere.
const (
	SectionHere     = "here"     // what follows from where the ship is; keys 1-9
	SectionPairs    = "pairs"    // the port pairs known, nearest first
	SectionPlanets  = "planets"  // the player's own planets, to colonize
	SectionCommands = "commands" // G go to, X explore
	SectionReports  = "reports"  // P path, R ports, D dead ends, Z hazards
	SectionSettings = "settings" // H haggle, U forget a hazard
)

// Section is a group of items under a heading.
type Section struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Items []Item `json:"items"`
}

// Item is one thing to run. Key picks it in a menu: keys are unique in
// a View, case ignored. The fixed keys (1-9 for "here", G X P R D H C Z U)
// are reserved first; list items take the other letters in order.
//
// ID names what it does and is what Input.Run sends back: "explore",
// "goto", "path", "ports", "deadends", "hazards", "forget", "haggle", "again",
// "pair:<a>:<b>" or "colonize:<sector>:<number>:<name>". An item's ID
// is the same in every View while what it names still exists, so a
// front end may keep it across Views; keys may change.
type Item struct {
	ID     string `json:"id"`
	Key    string `json:"key"`
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
	// Asks are the questions to put before it runs, in order; the
	// answers go back in Input.Answers, one each.
	Asks []Ask `json:"asks,omitempty"`
}

// Ask is one question before an item runs. An empty answer takes
// Default. With Choices, the answer must be one of them (case ignored):
// a front end offers a select, or cycles through them.
type Ask struct {
	Prompt  string   `json:"prompt"`
	Default string   `json:"default,omitempty"`
	Choices []string `json:"choices,omitempty"`
}

// Input is what the player chose in a front end.
type Input struct {
	// Run is an Item's ID; Answers its Asks' answers, in order (missing
	// or "" takes the default). Ignored unless the View is Ready.
	Run     string   `json:"run,omitempty"`
	Answers []string `json:"answers,omitempty"`
	// Stop ends the running errand once the action under way is done.
	Stop bool `json:"stop,omitempty"`
}

// fixedKeys are reserved before any list key is handed out, so a list
// growing never takes a command's key.
const fixedKeys = "123456789GXPRDHCZU"

// listKeys are the letters lists take, in order, skipping fixed ones.
func listKeys() []string {
	var out []string
	for c := 'A'; c <= 'Z'; c++ {
		if !strings.ContainsRune(fixedKeys, c) {
			out = append(out, string(c))
		}
	}
	return out
}
