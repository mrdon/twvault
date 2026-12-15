// Package game knows how to obtain, install and launch each supported
// TradeWars 2002 DOS version.
package game

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Archive is an original distribution file embedded in the binary
// (see the archives package).
type Archive struct {
	// File is the path within archives.FS, e.g. "tw2002/2002103D.ZIP", or
	// with Files a directory there.
	File   string
	SHA256 string
	// Nested lists self-extracting archives inside this one that must
	// also be unpacked (and are then removed), in order.
	Nested []string
	// Into maps a Nested archive name to the game-dir subdirectory
	// ('/'-separated) it is unpacked into; by default it unpacks where it
	// was found.
	Into map[string]string
	// Dir is the game-dir subdirectory to unpack into ("" = the root).
	Dir string
	// SFX lists DOS self-extracting programs (in Dir, with an optional
	// command tail after a space, e.g. "TW2001.EXE -r") that Go can't
	// unpack, such as PKARC/PKSFX ARC archives. Each is run inside the
	// emulator in Dir and then removed.
	SFX []string
	// Files, if set, installs loose files instead of unpacking an archive:
	// the files of directory File matching these patterns are copied into
	// Dir as they are (SHA256 is unused; they are kept in the repo).
	Files []string
	// Copy lists file patterns (DOS wildcards) in Dir to copy up to the
	// game root afterwards, as the original install batch file did.
	Copy []string
}

// IOMode is how a game talks to the player.
type IOMode int

const (
	// IOSerial attaches the player to an emulated 16550 UART on COM1, for
	// doors that drive the serial port themselves.
	IOSerial IOMode = iota
	// IOStdio attaches the player to DOS console I/O (what utilities like
	// DoorWay did for plain console programs).
	IOStdio
	// IOScreen is IOStdio for programs that also write straight to video
	// memory: the user is sent the text screen, diffed into ANSI (what
	// DoorWay's "/v:d" screen scraping did).
	IOScreen
	// IOFossil installs a FOSSIL driver (INT 14h) on COM1 for the player,
	// with the UART attached too, for doors that need BNU/X00.
	IOFossil
)

// DropFile is the BBS drop-file format a game reads.
type DropFile int

const (
	DropDoorSys  DropFile = iota // DOOR.SYS (52-line GAP/PCBoard)
	DropDorinfo                  // DORINFO1.DEF (RBBS/QuickBBS)
	DropChainTxt                 // CHAIN.TXT (WWIV)
)

// Step is one sysop program run with no player attached.
type Step struct {
	Exe  string
	Tail string
	// Keys, if set, are typed into the program (for interactive setup):
	// all at once before it starts, or with WhenIdle one at a time, each
	// once the program waits for input (for programs that flush the
	// keyboard before a prompt).
	Keys     string
	WhenIdle bool
	// Answers are typed, in order, when the program's screen shows each
	// Prompt: for setup programs that clear the keyboard before asking, so
	// typed-ahead Keys would be lost.
	Answers []Answer
	// Waits are pauses to skip: once Prompt shows, the program's clock
	// moves on by For, as if the pause had been sat through (e.g. a
	// shareware nag's, which no key cuts short).
	Waits []Wait
	// Batch runs the program without idle throttling, for utilities that
	// poll the keyboard during long computations.
	Batch bool
	// Until, if set, ends the program (successfully) once this text shows
	// on its screen: for an interactive program whose work is done before
	// it offers a way out that scripted keys can rely on.
	Until string
	// AnyExit accepts a non-zero exit code (e.g. an installer whose last
	// act, chaining to another program, needs DOS EXEC).
	AnyExit bool
	// MaxInstructions, if set, replaces the cap on a run's instructions
	// (unattendedMaxInstructions) for a program whose normal run is
	// known, so a stuck one is caught in seconds rather than minutes.
	MaxInstructions uint64
	// Retries runs the program again, up to this many more times, when it
	// hits that cap: for a program that seeds its randomness from the
	// clock and, on an unlucky seed, loops for ever. The clock has moved
	// on by the next run, so the seed differs.
	Retries int
	// After, if set, runs once the program has ended successfully: to
	// repair what a buggy setup program wrote before the next step reads
	// it.
	After func(gameDir string) error
}

// Wait is a pause of For that a program announces with Prompt.
type Wait struct {
	Prompt string
	For    time.Duration
}

// Answer is keystrokes to type once Prompt appears on the local screen.
type Answer struct {
	Prompt string
	Keys   string
}

// Version describes one playable release.
type Version struct {
	ID   string
	Name string // human-readable, e.g. "TradeWars 2002 v1.03d"
	// Year is when this version was released (from its own files' dates
	// and docs), and Author who it is credited to (creator / company).
	Year   int
	Author string
	// Archives are extracted in order, later ones overwriting earlier files.
	Archives []Archive
	// Exe is the main game program.
	Exe string
	// Tail is the game's command tail. Placeholders: {node} (number),
	// {nodedir} (DOS path of the node directory, e.g. C:\NODE1), {drop}
	// (DOS path of the drop file).
	Tail     string
	IO       IOMode
	DropFile DropFile
	// Setup runs once, when SetupCheck (a file in the game dir) is missing.
	Setup      []Step
	SetupCheck string
	// SetupIsDaily says the setup also does the daily maintenance (e.g. it
	// chains to the maintenance program), so a successful setup counts as
	// today's and Daily next runs tomorrow.
	SetupIsDaily bool
	// Daily runs once per calendar day before play (nightly maintenance).
	Daily []Step
	// DailyWhen, if set, gates Daily: maintenance is skipped (and retried
	// next session) while it returns false.
	DailyWhen func(gameDir string) bool
	// Win32 runs the version's programs on the 32-bit Windows machine
	// (internal/w32) instead of DOS: the TWGS-era TradeWars 2002, whose
	// programs talk to the player through TWGS's gate (see win32.go).
	Win32 bool
	// Site, for a Win32 version, is the SITE= TWGS gives the game: the
	// name TWGS is registered to, which the game shows as "Registered
	// to"; "" means an unregistered TWGS (it passes "Unknown").
	Site string
	// Multinode reports whether several players may run at once.
	Multinode bool
	// DropInGameDir writes the drop file to the game directory (C:\, the
	// program's current directory) instead of C:\NODEn, for single-node
	// doors that only look for it in the current directory.
	DropInGameDir bool
	// Configure, if set, runs after the archives are unpacked, e.g. to
	// write the game's configuration file.
	Configure func(gameDir string) error
	// BeforeRun, if set, runs before each game session (under the game
	// lock, after the drop file is written), e.g. to clear an in-use flag
	// left by a session that was cut off, or to register the node in the
	// game's own node table.
	BeforeRun func(gameDir string, node int) error
	// CPU386 emulates an 80386 with an 80387 instead of the default 80186
	// (TradeWars 2002 v3).
	CPU386 bool
	// StaleRAM, if non-zero, fills each program's uninitialized data with
	// this byte instead of zeros (see dos.Machine.StaleRAM), for programs
	// that read globals they never set and only worked because DOS left
	// RAM dirty.
	StaleRAM byte
	// Env adds environment variables (NAME=value) for the game program;
	// the Tail placeholders apply.
	Env []string
	// Tools are the sysop programs "twvault tool" can run (see tools.go).
	Tools []Tool
	// WWIVCodes translates WWIV colour codes (Ctrl-C + digit) and form
	// feeds in the game's output to ANSI, as the WWIV BBS did for chains.
	WWIVCodes bool
	// Seed, if set, is the version whose pre-made game (see MakeSeed) this
	// one starts from, for a variant that installs and sets up the same.
	Seed string
	// Baud is the connect rate reported in the drop file (0 = 38400).
	// Doors compiled with QuickBASIC 3/4 can't OPEN "COM1:" above 9600.
	Baud int
}

var versions = map[string]Version{
	"1.03d": {
		ID: "1.03d",
		Archives: []Archive{
			tw103Archive,
			{
				File:   "tw2002/2002103D.ZIP",
				SHA256: "1d4540db6fddd92a43714a6bdc43a332b68c9db5895a64c5c7800f1bb98f71e8",
			},
		},
		Name:       "TradeWars 2002 v1.03d",
		Year:       1992, // TW2002.EXE 08-19-92
		Author:     martech,
		Exe:        "TW2002.EXE",
		Tail:       " -DOOR",
		Setup:      []Step{{Exe: "BIGBANG.EXE", Tail: " -LOCL"}},
		SetupCheck: "TWDATA.DAT",
		Daily:      []Step{{Exe: "EXTERN.EXE", Tail: " -LOCL"}},
		Tools:      tw1Tools,
		StaleRAM:   tw1StaleRAM,
	},
}

// tw1StaleRAM is for the 1.0x sector warp table, a global the course
// plotter fills on first use (avoided sectors get no warps). Moving
// checks the target for avoidance in that table without asking whether
// it has been filled: in zeroed RAM every sector looks avoided until the
// first course plot, and each move warns "You have marked sector N to be
// avoided!". On the PCs it was written for, the unfilled table held
// whatever ran there before. 0xE5 is arbitrary: any non-zero byte gives
// every sector warps. The plotter's own "filled" flag is set by the game,
// so plotting is unaffected.
const tw1StaleRAM = 0xE5

const martech = "Gary Martin / Martech Software"

// tw1Tools are the sysop programs of TradeWars 2002 before v2.
var tw1Tools = []Tool{
	{Key: "edit", Name: "TEDIT game editor", Exe: "TEDIT.EXE", Tail: " -LOCL", Interactive: true},
	{Key: "maint", Name: "EXTERN daily maintenance", Exe: "EXTERN.EXE", Tail: " -LOCL"},
	{Key: "reset", Name: "BIGBANG new universe", Exe: "BIGBANG.EXE", Tail: " -LOCL", Destructive: true},
}

// Lookup returns the version with the given ID (case-insensitive).
func Lookup(id string) (Version, error) {
	if v, ok := versions[strings.ToLower(id)]; ok {
		return v, nil
	}
	return Version{}, fmt.Errorf("unknown version %q (available: %s)", id, strings.Join(IDs(), ", "))
}

// IDs lists the supported version IDs.
func IDs() []string {
	var ids []string
	for id := range versions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// SeedID is the ID of the version whose seed this one uses.
func (v Version) SeedID() string {
	if v.Seed != "" {
		return v.Seed
	}
	return v.ID
}

// Title is the version's display name, falling back to its ID.
func (v Version) Title() string {
	if v.Name != "" {
		return v.Name
	}
	return v.ID
}

// Game is the game's name without the version, used to group the picker,
// e.g. "TradeWars 2002" for "TradeWars 2002 v1.03d".
func (v Version) Game() string {
	t := v.Title()
	if i := strings.LastIndex(t, " v"); i > 0 {
		return t[:i]
	}
	return t
}

// Label is the version's title without the game name, e.g. "v1.03d", or
// its ID when the title is just the game.
func (v Version) Label() string {
	if l := strings.TrimSpace(strings.TrimPrefix(v.Title(), v.Game())); l != "" {
		return l
	}
	return v.ID
}

// All returns every supported version, grouped by game and ordered by
// title within each game.
func All() []Version {
	out := make([]Version, 0, len(versions))
	for _, v := range versions {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if gi, gj := out[i].Game(), out[j].Game(); gi != gj {
			return gi < gj
		}
		return naturalLess(out[i].Title(), out[j].Title())
	})
	return out
}

// naturalLess compares strings with digit runs compared as numbers, so
// "v6.10" sorts before "v10.0".
func naturalLess(a, b string) bool {
	for a != "" && b != "" {
		da, db := digitPrefix(a), digitPrefix(b)
		if da != "" && db != "" {
			na, nb := strings.TrimLeft(da, "0"), strings.TrimLeft(db, "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			a, b = a[len(da):], b[len(db):]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func digitPrefix(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}
