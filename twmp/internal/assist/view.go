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
//	 "report":{"title":"Path to 4","rows":["2 > 3 > 4 (2 hops)"]},
//	 "sections":[
//	  {"id":"here","title":"From here","items":[
//	   {"id":"pair:3:2","key":"1","label":"Pair ⇄ 3","detail":"Equipment / Fuel Ore",
//	    "more":"Buy Equipment at 3, sell it at 2; Fuel Ore back. 1 hop away. ...",
//	    "asks":[{"prompt":"Rounds","default":"10"},{"prompt":"Stop at %","default":"30"},
//	            {"prompt":"Keep turns","default":"0"}]}]},
//	  {"id":"settings","title":"Settings","items":[
//	   {"id":"haggle","key":"H","label":"Haggle: best",
//	    "asks":[{"prompt":"Haggle","default":"best","choices":["best","quick"]}]}]}]}
type View struct {
	// Ready: the items can run now: no errand is running, and the game
	// waits at its command prompt, or at a port's quantity or offer
	// question while the player trades by hand. There the View holds
	// only "here" (the one item Auto-haggle, key 1), reports and
	// settings, so a front end draws what it is given as always (the
	// command layout opens its menu there too). An Input's Run sent when
	// not Ready is ignored unless its Item is Anytime, so a front end
	// offers only those then.
	Ready   bool     `json:"ready"`
	Sector  int      `json:"sector,omitempty"` // where the ship is, 0 if not yet known
	Running *Running `json:"running,omitempty"`
	// Note is how the last errand ended, or why a choice was refused.
	// Cleared when the next item runs.
	Note string `json:"note,omitempty"`
	// NoteKind says what Note means, so a front end needn't read its
	// words: NoteDone, NoteStopped or NoteFailed; omitted with no note.
	NoteKind string `json:"note_kind,omitempty"`
	// NoteRoutine marks a Note a front end may leave out of a list of
	// what mattered: a move that arrived as asked, nothing more to say.
	NoteRoutine bool `json:"note_routine,omitempty"`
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
	// Nearby is the ship's sector, its warps and theirs, as the player
	// knows them (nearby.go), for a sector map. Omitted until the
	// sector and its warps are known.
	Nearby *Nearby `json:"nearby,omitempty"`
	// Sections in a fixed order: here, pairs, planets, commands,
	// scripts, reports, settings. A section with no items is left out.
	// On the player's own planet (an errand-free planet prompt), or at
	// another prompt a script's runs_from names: only scripts, reports
	// and settings, Ready only when a script can run.
	Sections []Section `json:"sections"`
	// Groups are the kinds of action in the View, in a fixed order
	// (groups.go), each item naming its own (Item.Group): a front end
	// may list actions under these instead of their sections, open
	// those with a Likely item and the rest folded with a count.
	Groups []Group `json:"groups,omitempty"`
	// Open is an item's ID whose questions a front end puts at once:
	// the script just picked from More scripts… (item "morescripts",
	// whose one ask's choices are the item IDs it offers here). Set in
	// the Views after the pick until the next Input.
	Open string `json:"open,omitempty"`
	// Scene is what Bridge's viewscreen animates (scene.go): a draft's
	// dry run, or the course of a Go to or Smart move under way.
	// Omitted when there is none; other layouts ignore it.
	Scene *Scene `json:"scene,omitempty"`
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
// still print a row as a line. Links follow the rows (an answer's
// sources), each opened in a new tab.
type Report struct {
	Title   string       `json:"title"`
	Columns []string     `json:"columns,omitempty"`
	Rows    []string     `json:"rows"`
	Links   []SourceLink `json:"links,omitempty"`
	// Code: Rows are a script's source, a long read: a front end shows
	// them whole and large (a dialog), in a fixed-width font.
	Code bool `json:"code,omitempty"`
	// Markdown: Rows are Markdown (a model's answer): headings, lists,
	// bold, italics and code, for a front end to render, or strip where
	// it shows plain text. Shown large, like Code.
	Markdown bool `json:"markdown,omitempty"`
	// Chat: a conversation with the model (a script's), drawn as a chat
	// log with each script folded; Rows still hold it as plain text for
	// a front end that draws none. Shown large, like Code.
	Chat []ChatLine `json:"chat,omitempty"`
	// Items are the IDs of the View's items that act on what the report
	// shows (a draft's Run, Save...), for buttons beside it.
	Items []string `json:"items,omitempty"`
}

// Settings are the player's choices that outlast an errand, kept in
// the notebook.
type Settings struct {
	// Keep is the turn reserve: errands that spend turns stop before
	// dipping below it (0: no reserve). It is the default of every
	// "Keep turns" question, and the last answer given to one.
	Keep int `json:"keep"`
	// Haggle is how the helper's trades haggle (pair trading, trade at
	// this port): "best" or "quick". Auto-haggle always bids best.
	Haggle string `json:"haggle"`
	// StopAt is the "Stop at port %" setting: repeated trades stop once
	// a port of the pair has less of the product than this percent of
	// its most (or less than a full load). The default of Pair trade's
	// "Stop at port %" question.
	StopAt int `json:"stop_at"`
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
	SectionHere     = "here"     // what follows from where the ship is; keys 1-9 (mid-trade: Auto-haggle alone)
	SectionPairs    = "pairs"    // the port pairs known, nearest first
	SectionPlanets  = "planets"  // the player's own planets, to colonize
	SectionCommands = "commands" // G go to, X explore
	SectionScripts  = "scripts"  // the player's scripts that can run here, the model's draft, Y ask for one
	SectionReports  = "reports"  // P path, R ports, D dead ends, Z hazards, S scripts
	SectionSettings = "settings" // H haggle, U forget a hazard
)

// Section is a group of items under a heading.
type Section struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Items []Item `json:"items"`
}

// Item is one thing to run. Key picks it in a menu: keys are unique in
// a View, case ignored. The fixed keys (1-9 for "here", G X P R D T H C Z U)
// are reserved first; list items take the other letters in order. Key
// may be empty: the item is then picked by click only.
//
// ID names what it does and is what Input.Run sends back: "explore",
// "goto", "path", "ports", "deadends", "ssmpairs", "tradepairs", "hazards", "forget", "haggle",
// "stopat" (the "Stop at %" setting, key C), "again",
// "pair:<a>:<b>" (asks Rounds, Stop at %, Keep turns; its detail is
// the products, "Equipment / Fuel Ore", then " · 308 low (12%)" for a
// drained port; the stop % is in its More), "colonize:<sector>:<number>:<name>", "trade" (trade at
// the port here: asks Buy, a product it sells or "Nothing", then Keep
// turns), "tradeto:<sector>" (trade here, sail to that pair partner next
// door and trade there), "autohaggle" (finish the trade the port is
// asking about, mid-trade by hand) or "buyscanner" (at the StarDock
// with no long range scanner: buy a density scanner). With no scanner
// known to be aboard (not merely gear unknown), "explore" asks one more question before Keep turns, "No
// scanner: explore blind?" (Yes or No, default No). An item's ID
// is the same in every View while what it names still exists, so a
// front end may keep it across Views; keys may change.
type Item struct {
	ID  string `json:"id"`
	Key string `json:"key"`
	// Label and Detail are terse, a BBS helper's: Label fits a bar
	// button ("Pair ⇄ 3"), Detail says what it does or what is wrong
	// ("Equipment / Fuel Ore", "3 low (18%)"), never the section or a
	// setting the player chose.
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
	// More is the long form, for a hover or tooltip: the route and hops,
	// the settings that apply ("stops when a port drops below 30%"), the
	// nearest buyer, why it can't run. Optional.
	More string `json:"more,omitempty"`
	// Note is one line a front end shows with the item's questions
	// while they are put. Optional.
	Note string `json:"note,omitempty"`
	// Submit is the word on the button that sends its answers ("Ask",
	// "Write"); empty: Run.
	Submit string `json:"submit,omitempty"`
	// Asks are the questions to put before it runs, in order; the
	// answers go back in Input.Answers, one each.
	Asks []Ask `json:"asks,omitempty"`
	// Anytime: it sends the game nothing (a report, a setting, writing
	// a script), so it runs even when the View is not Ready.
	Anytime bool `json:"anytime,omitempty"`
	// Starred: the player starred it (stars.go), by its ID, so every
	// item with that ID is starred. Pinned: shown whatever the stars
	// (the "here" section, the model's draft). A front end with little
	// room (the HUD's actions bar, the top of its Game menu) shows the
	// starred and pinned items and keeps the rest a step away, each with
	// a star to toggle. Neither is set in the reports and settings
	// sections, which aren't actions.
	Starred bool `json:"starred,omitempty"`
	Pinned  bool `json:"pinned,omitempty"`
	// Group is the kind of action (GroupTrade, GroupMove...), and
	// Likely says it follows from where the ship is (groups.go): what
	// a front end shows first. Neither is set in reports and settings.
	Group  string `json:"group,omitempty"`
	Likely bool   `json:"likely,omitempty"`
}

// Ask is one question before an item runs. An empty answer takes
// Default. With Choices, the answer must be one of them (case ignored):
// a front end offers a select, or cycles through them.
type Ask struct {
	Prompt  string   `json:"prompt"`
	Default string   `json:"default,omitempty"`
	Choices []string `json:"choices,omitempty"`
	// Labels, when set, are what a front end shows for each of Choices
	// (same length and order); the answer sent is still the choice. A
	// planet pick's choices are stable keys ("4:12"), its labels say
	// "Home #12 (sector 4, Citadel 2, 3 hops)". A front end that
	// ignores Labels shows the keys and still works.
	Labels []string `json:"labels,omitempty"`
	// Search: Choices are only the nearest few of many (a player's
	// planets); the answer may also be typed: a label, a name, "#12"
	// (a planet's number) or a sector number. A front end lets the
	// player type to filter Choices and sends the typed text when
	// nothing listed matches.
	Search bool `json:"search,omitempty"`
	// More explains the question, for a hover or tooltip. Optional.
	More string `json:"more,omitempty"`
	// Ends is answers that end the questions: a front end asks no more
	// and runs the item with the answers so far (the helper refuses it,
	// saying why). Optional.
	Ends []string `json:"ends,omitempty"`
	// Long: the answer is a sentence or more in the player's words
	// (what Claude should write): a front end gives it a large box.
	Long bool `json:"long,omitempty"`
}

// Input is what the player chose in a front end.
type Input struct {
	// Run is an Item's ID; Answers its Asks' answers, in order (missing
	// or "" takes the default). Ignored unless the View is Ready or the
	// Item is Anytime.
	Run     string   `json:"run,omitempty"`
	Answers []string `json:"answers,omitempty"`
	// Stop ends the running errand once the action under way is done.
	Stop bool `json:"stop,omitempty"`
	// Typed says the player typed into the game; Keys is what (as sent:
	// "\r" for Enter, "\b" or DEL to erase), "" if not known. The server
	// sends it with the keys, so the helper learns of an answer begun or
	// erased at once: the game's stream holds a turn of echo back until
	// the answer is done (events.EchoTimeout). Errands are withdrawn
	// while anything is typed and unsent, at the command prompt as at a
	// port's question.
	Typed bool   `json:"typed,omitempty"`
	Keys  string `json:"keys,omitempty"`
	// Star is an Item's ID to star (Starred true) or unstar; any time,
	// even while an errand runs. The next View says it is done.
	Star    string `json:"star,omitempty"`
	Starred bool   `json:"starred,omitempty"`
}

// fixedKeys are reserved before any list key is handed out, so a list
// growing never takes a command's key.
const fixedKeys = "123456789GXPRDHCZUMEYQSBTN"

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
