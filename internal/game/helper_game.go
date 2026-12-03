package game

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

// A helper kept per game (a server keeping each player's helper files
// for each universe, say) can be readied for that game once, before its
// first call, instead of asking the player at every start: its data file
// is named after the game, the universe's size given, and its start-up
// screens turned off, so the helper goes straight to calling the game.
// Each helper's answers live with it (ForGame), as Setup's do.

// HelperGame is what a helper is told about the game it is readied for.
type HelperGame struct {
	// DataFile is the base name of the helper's data file for the game:
	// a DOS name of 1 to 8 letters and digits, e.g. "KELVIN".
	DataFile string
	// Sectors is the universe's size (1000 for a standard one).
	Sectors int
}

// ValidDataFile reports whether name can be a DOS data file's base name:
// 1 to 8 letters or digits, and not a device name.
func ValidDataFile(name string) bool {
	if len(name) < 1 || len(name) > 8 {
		return false
	}
	for _, c := range name {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return false
		}
	}
	switch strings.ToUpper(name) {
	case "CON", "PRN", "AUX", "NUL", "CLOCK":
		return false
	}
	u := strings.ToUpper(name)
	if len(u) == 4 && (u[:3] == "COM" || u[:3] == "LPT") && u[3] >= '0' && u[3] <= '9' {
		return false
	}
	return true
}

// CanReadyForGame reports whether the helper has answers for ReadyForGame.
func (h Helper) CanReadyForGame() bool { return len(h.ForGame) > 0 }

// ReadyForGame answers the helper's per-game questions in dir, a copy of
// its installed directory (see Dirs.HelperDir) kept for one game. Run
// the helper there as ReadiedForGame returns it. screen, if set, shows
// the helper's screen as it runs.
func (h Helper) ReadyForGame(dir string, g HelperGame, screen io.Writer) error {
	if !h.CanReadyForGame() {
		return fmt.Errorf("%s has no per-game setup", h.ID)
	}
	if !ValidDataFile(g.DataFile) {
		return fmt.Errorf("%q is not a DOS data file name", g.DataFile)
	}
	if g.Sectors <= 0 {
		g.Sectors = 1000
	}
	r := strings.NewReplacer("{datafile}", strings.ToUpper(g.DataFile), "{sectors}", strconv.Itoa(g.Sectors))
	s := &Session{Version: h.asVersion(), GameDir: dir, Screen: screen}
	for _, st := range h.ForGame {
		st.Tail = r.Replace(st.Tail)
		st.Keys = r.Replace(st.Keys)
		st.Until = r.Replace(st.Until)
		answers := make([]Answer, len(st.Answers))
		for i, a := range st.Answers {
			answers[i] = Answer{Prompt: r.Replace(a.Prompt), Keys: r.Replace(a.Keys)}
		}
		st.Answers = answers
		if err := s.local(st); err != nil {
			return fmt.Errorf("ready %s for the game: %w", h.Name, err)
		}
	}
	return nil
}

// ReadiedForGame is the helper as run in a directory ReadyForGame has
// readied: with GameTail, which starts it on the game's data file.
func (h Helper) ReadiedForGame() Helper {
	if h.GameTail != "" {
		h.Tail = h.GameTail
	}
	return h
}

// twhelp88 adds 8.8's per-game answers. Its configuration's data file 1
// is renamed after the game, the command menu it shows at start (whose
// keypress dials) is turned off, and the data file is created at the
// universe's size. "TWHELP 1" then starts on data file 1 without the
// title screen's picker, and dials at once.
func twhelp88(h Helper) Helper {
	h.ForGame = []Step{{
		Exe: "TWHELP.EXE",
		Answers: []Answer{
			{"Mouse not active", " "},
			{"of data filename to use for this game", "\r"},
			{"of configuration option to change", "3\r"},
			{"menu of commands displayed", "n"},
			{"of configuration option to change", "\r"},
			{"for the data file name", "1\r"},
			{"for number 1:", "{datafile}\r"},
			{"{datafile}.TWH", "\r"},
			{"Mouse not active", " "}, // it restarts
			{"of data filename to use for this game", "1\r"},
			{"How many sectors", "{sectors}\r"},
		},
		// Then it dials, and with no modem here gives up: the data file
		// was written before.
		Until: "Press any key to exit",
	}}
	h.GameTail = "1"
	return h
}
