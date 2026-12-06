package game

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/log"
)

// A Helper is a player's DOS terminal program from the BBS era, such as
// Trade Wars Helper, that ran on the caller's own PC between them and the
// modem: it watched the game's output to build its databases and could
// type commands for the player. Playing with one, the player sits at an
// emulated PC running it, and its modem port is wired to the game's COM1 as by
// a null-modem cable (which is how TWHELP's author tested it).
type Helper struct {
	ID     string
	Name   string
	Year   int
	Author string
	// Archives are unpacked into the helper's own directory, its C:.
	Archives []Archive
	Exe      string
	Tail     string
	// COM is the port (1 or 2) the PC's modem is on: the one the helper
	// uses unless the player configures another.
	COM int
	// Setup runs once, at install, in the helper's directory: e.g. the
	// helper's own first-run configuration, answered as a new player
	// would, so play can start straight away.
	Setup []Step
	// ForGame, if set, readies a copy of the installed helper for one
	// game (see ReadyForGame); {datafile} and {sectors} in its steps are
	// replaced. GameTail is the command tail to run it with after that.
	ForGame  []Step
	GameTail string
	// Games lists the IDs of the game versions it works with.
	Games []string
}

// TW 1.03, 1.03d and 1.01, which every TWHELP knows, and the 2.0 betas:
// 7.2 was updated for the 1993 ones (warning that later changes could
// break it), and 8.3 onward read them in full.
var (
	tw103Games   = []string{"1.03", "1.03d", "1.01"}
	tw2betaGames = []string{"2b1", "2b2", "2b3", "2b4", "2b5", "2b6", "2b7", "2b8", "2ba", "2ba-p1"}
)

var helpers = []Helper{
	twhelp90(),
	twhelp88(twhelp("88", 1995, "d678eeaf9c084d55f977ea760bb5dd3abd55a6db3673ade27d19e5132e0617ed", twhelp88Setup, tw2betaGames)),
	twhelp("83", 1994, "f55c197f305e2bfde5769702fe736c37a4da760021adfe4440b274c40b7aa6ad", twhelp83Setup, tw2betaGames),
	twhelp("72", 1993, "6270ace825e3e6dbdf71bd560462a78b9694d262d154d89d9776e68ec137bd61", twhelp72Setup, tw2betaGames[:3]),
	twhelp("60", 1993, "ce3c4ef10cff3baa0438de6fd985826e260b578e527e411c509c53057c70ea51", twhelp60Setup, nil),
	twhelp("56", 1993, "7e461deba578514a35f6635a4859944cf0b70d9a1cb1bc14c987ae1effe2f1a6", twhelp56Setup, nil),
	twhelp("40", 1993, "d89de6849aa3eb91b99b1051fd78d7f8abe25cef4856fa95fd31e9655821c1c6", twhelp40Setup, nil),
}

// twhelp is a release of Trade Wars Helper, from helpers/TWHELP<rel>.ZIP,
// for TW 1.03 and the 2.0 betas tw2.
// TWHELP's first run asks its configuration questions and then for the
// data file of each BBS; setup answers them as a new player would, so
// play can start straight away (see the answer lists).
func twhelp(rel string, year int, sha string, setup []Answer, tw2 []string) Helper {
	h := Helper{
		ID:     "twhelp" + rel,
		Name:   "Trade Wars Helper " + rel[:1] + "." + rel[1:],
		Year:   year,
		Author: "Just FUN Software",
		Archives: []Archive{{
			File:   "helpers/TWHELP" + rel + ".ZIP",
			SHA256: sha,
		}},
		Exe:   "TWHELP.EXE",
		COM:   2, // TWHELP's default
		Games: append(append([]string(nil), tw103Games...), tw2...),
	}
	if setup != nil {
		h.Setup = []Step{{
			Exe:     "TWHELP.EXE",
			Answers: setup,
			Until:   "to use for this game",
		}}
	}
	return h
}

// twhelp90 is Trade Wars Helper 9.0, whose archive wraps the shareware
// release in TWHSW90.ZIP (beside the GUI build, which needs registering).
func twhelp90() Helper {
	// 9.0 asks 8.8's questions, at install and per game.
	h := twhelp88(twhelp("90", 1995, "23d0310c08c470ce6c701757e45b41d3a96bb35daab35554275bdfaaa67eb16d", twhelp88Setup, tw2betaGames))
	h.Archives[0].Nested = []string{"TWHSW90.ZIP"}
	return h
}

// LookupHelper finds a helper by ID.
func LookupHelper(id string) (Helper, error) {
	for _, h := range helpers {
		if strings.EqualFold(h.ID, id) {
			return h, nil
		}
	}
	return Helper{}, fmt.Errorf("unknown helper %q", id)
}

// AllHelpers lists every helper.
func AllHelpers() []Helper { return helpers }

// WorksWith reports whether the helper supports version v.
func (h Helper) WorksWith(v Version) bool {
	for _, g := range h.Games {
		if g == v.ID {
			return true
		}
	}
	return false
}

// asVersion lets a helper be installed like a game version.
func (h Helper) asVersion() Version {
	return Version{ID: filepath.Join("helpers", h.ID), Name: h.Name, Archives: h.Archives}
}

// HelperDir is where a helper's files live, its emulated C: drive. One
// copy serves every game, as on a player's PC.
func (d Dirs) HelperDir(h Helper) string { return d.GameDir(h.asVersion()) }

// InstallHelper unpacks and sets up the helper if it isn't already.
// screen, if set, shows the setup program's local screen as it runs.
func (d Dirs) InstallHelper(h Helper, status func(string), screen io.Writer) error {
	v := h.asVersion()
	if d.Installed(v) {
		return nil
	}
	dir := d.GameDir(v)
	// Start clean: setup answers the helper's first-run questions, which
	// a configuration left by a failed attempt would change.
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := d.Install(v, status); err != nil {
		return err
	}
	if len(h.Setup) == 0 {
		return nil
	}
	status("Setting up " + h.Name + "...")
	s := &Session{Version: v, GameDir: dir, Screen: screen}
	for _, st := range h.Setup {
		if err := s.local(st); err != nil {
			os.RemoveAll(dir) // unpack and set up again next time
			return fmt.Errorf("set up %s: %w", h.Name, err)
		}
	}
	return nil
}

// runWithHelper runs the game with the player at the helper's PC: what
// the game transmits arrives on the helper's modem port and what the
// helper transmits is the game's input. s.Out shows the helper's screen
// and s.In is its keyboard (queue keys with dos.Input.WriteKeys).
//
// The game starts when the helper takes the line (raises DTR), as a BBS
// answered once the caller's modem connected; until then the player is
// just at their PC. Either side ending drops the line: the game exiting
// drops carrier on the helper, which stays up (as it did after a BBS hung
// up) until the player quits it; the helper exiting, or the player
// closing s.In, hangs up on the game.
func (s *Session) runWithHelper(game func() error) error {
	h := s.Helper
	screen, kbd := s.Out, s.In
	line := dos.NewInput() // game -> helper
	gameIn := dos.NewInput()
	s.In, s.Out = gameIn, line
	defer func() { s.In, s.Out = kbd, screen }()

	connected := make(chan struct{})
	m := dos.New(s.HelperDir, dos.Console{Out: gameIn, In: line})
	m.AttachTerminal(screen, kbd, h.COM, func() { close(connected) })
	// The player's PC keeps the game's calendar too: a helper dates what
	// it learns, and those dates should match the game's (see NextDay).
	// Not recorded: a replay needs no helper (docs/replay.md).
	m.SetClock(s.now())
	m.TraceInts = s.TraceInts
	env := dosEnv(`C:\`)
	if err := m.Load(`C:\`+h.Exe, h.Tail, env); err != nil {
		return fmt.Errorf("load %s: %w", h.Exe, err)
	}
	if s.HelperStarted != nil {
		s.HelperStarted(m)
	}
	helperDone := make(chan error, 1)
	go func() {
		log.Info("starting helper", "helper", h.ID, "exe", h.Exe)
		err := m.Run()
		log.Info("helper exited", "helper", h.ID, "err", err)
		gameIn.Close()
		helperDone <- err
	}()
	// The player walking away (closing the keyboard) hangs up the line.
	stopWatch := make(chan struct{})
	defer close(stopWatch)
	go func() {
		t := time.NewTicker(100 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stopWatch:
				return
			case <-t.C:
				if kbd.Closed() {
					gameIn.Close()
					m.Stop()
					return
				}
			}
		}
	}()

	var gameErr error
	select {
	case <-connected:
		log.Info("helper connected; starting the game")
		// What the helper sent before the call was answered (its modem
		// commands) went to the modem, never to the BBS's door.
		gameIn.TakeBytes()
		gameErr = game()
		line.Close()
	case herr := <-helperDone:
		// Quit before calling: there was no game.
		helperDone <- herr
	}
	herr := <-helperDone
	if gameErr != nil {
		return gameErr
	}
	if _, ok := herr.(*dos.ErrExit); ok || errors.Is(herr, dos.ErrStopped) {
		return nil
	}
	return herr
}

// helperReady reports whether the helper's directory exists.
func (s *Session) helperReady() error {
	if _, err := os.Stat(filepath.Join(s.HelperDir, s.Helper.Exe)); err != nil {
		return fmt.Errorf("helper %s is not installed: %w", s.Helper.ID, err)
	}
	return nil
}

// The setup answers for each release: the questions came and went
// between releases, and their wording changed. Each answers as a new
// player would: the defaults (modem on COM2), no bugle calls (the PC
// speaker isn't emulated) and one data file, TWVAULT.TWH. The program
// then shows its data file menu, which ends setup (see twhelp).
func answers(parts ...[]Answer) []Answer {
	var all []Answer
	for _, p := range parts {
		all = append(all, p...)
	}
	return all
}

var (
	twhWelcome = []Answer{
		{"Welcome to Trade Wars Helper", " "},
		{"Can you utilize ANSI color", "\r"},
	}
	twhBugle = []Answer{{"bugle calls sounded", "n"}}
	// The command menu questions, as 7.2 onward ask them.
	twhMenus = []Answer{
		{"menu of commands displayed", "\r"},
		{"advanced commands displayed in the menu", "\r"},
	}
	// ... and as 5.6 and 6.0 ask them.
	twhScreens = []Answer{
		{"command and information screens displayed", "\r"},
		{"advanced command and information", "\r"},
	}
	twhTrading = []Answer{
		{"cross trading sectors displayed for all", "\r"},
		{"data file save periodically", "\r"},
	}
	twhAnnounce = []Answer{{"before the announcement is reissued", "\r"}}
	twhFiles    = []Answer{
		{"TWVIEW files created", "\r"},
		{"TWASSIST data file created", "\r"},
		{"capture file", "\r"},
		{"in the scroll back buffer", "\r"},
	}
	twhCommBuffer = []Answer{{"in the communications buffer", "\r"}}
	twhFighters   = []Answer{{"to save fighter, percentages and quantities", "\r"}}
	twhModem      = []Answer{
		{"is your modem connected to", "\r"},
		{"What IRQ line", "\r"},
	}
	twhBaud        = []Answer{{"enter the baud rate for each BBS", "\r"}}
	twhCommandChar = []Answer{{"the beginning of TWHelper commands", "\r"}}
	// The configuration menu, then the data files.
	twhDataFile = []Answer{
		{"of configuration option to change", "\r"},
		{"you will be entering filenames", " "},
		{"for the data filename", "1\r"},
		{"for number 1:", "TWVAULT\r"},
		{"TWVAULT.TWH", "\r"},
	}
)

// 8.8 shows the data file menu first, since the mouse question. 9.0
// asks the same questions.
var twhelp88Setup = answers(
	[]Answer{
		{"Mouse not active", " "},
		{"Press Enter to change the configuration", "\r"},
	},
	twhWelcome, twhBugle, twhMenus, twhTrading, twhAnnounce, twhFiles,
	twhCommBuffer, twhFighters, twhModem,
	[]Answer{
		{"enter the baud rate for some BBS", "\r"},
		{"enter the phone number some BBS", "\r"},
	},
	twhCommandChar,
	[]Answer{
		{"of configuration option to change", "\r"},
		{"you will be entering filenames", " "},
		{"for the data file name", "1\r"},
		{"for number 1:", "TWVAULT\r"},
		{"TWVAULT.TWH", "\r"},
		{"Mouse not active", " "}, // it restarts
	},
)

var twhelp83Setup = answers(twhWelcome, twhBugle, twhMenus, twhTrading, twhAnnounce,
	twhFiles, twhCommBuffer, twhFighters, twhModem, twhBaud, twhCommandChar, twhDataFile)

var twhelp72Setup = answers(twhWelcome, twhBugle, twhMenus, twhTrading, twhAnnounce,
	twhFiles, twhCommBuffer, twhFighters, twhModem, twhBaud, twhDataFile)

var twhelp60Setup = answers(twhWelcome, twhBugle, twhScreens, twhTrading, twhAnnounce,
	twhFiles, twhCommBuffer, twhFighters, twhModem, twhBaud, twhDataFile)

// 5.6 asks about the announcement last, after the modem, and the size
// of the universe as soon as a data file is named.
var twhelp56Setup = answers(twhWelcome, twhBugle, twhScreens, twhTrading,
	twhFiles, twhFighters, twhModem, twhAnnounce,
	[]Answer{
		{"of configuration option to change", "\r"},
		{"you will be entering filenames", " "},
		{"for the data filename", "1\r"},
		{"for number 1:", "TWVAULT\r"},
		{"How many sectors", "\r"},
		{"TWVAULT.TWH", "\r"},
	})

// 4.0 asks the fewest questions, takes single-key menu choices with 0 to
// finish, and wants the data file's extension typed.
var twhelp40Setup = answers(
	twhWelcome,
	[]Answer{{"command and information screens displayed", "\r"}},
	twhTrading,
	[]Answer{
		{"is your modem connected to", "\r"},
		{"What IRQ line", "\r"},
	},
	twhAnnounce,
	[]Answer{
		{"of configuration option to change", "0"},
		{"DOS erase command", " "},
		{"for the data file name", "1\r"},
		{"for number 1:", "TWVAULT.TWH\r"},
		{"TWVAULT.TWH", "0\r"},
	},
)
