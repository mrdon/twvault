package turns

import (
	"bytes"
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/play"
)

// A call's save needs more than the game's files: the turns the player
// was shown, how the game ended, the day the call was pinned to, a
// rolling grant. Those live in the Turn while it runs, so a crash would
// lose them with the process, and the game files it left (which a
// restart salvages, salvage.go) could not be saved as a call. So the
// turn keeps them in a small file beside its working directory
// (turn-<token>.call), rewritten whenever they change: as the game's
// events arrive and when the missed nights are done, never on a timer.

// callState is what a call's save records beyond the game's files.
type callState struct {
	UserID  string    `json:"user_id"`
	Version string    `json:"version"` // universes.Version of the snapshots
	Started time.Time `json:"started"`
	// Day is the game day the call is pinned to (day.go), nil when the
	// host's calendar turns the days.
	Day *time.Time `json:"day,omitempty"`
	// CaughtUp: the missed nights ran (or there were none), so the game
	// files are a state worth saving. Until then they may be half way
	// through maintenance.
	CaughtUp bool `json:"caught_up"`
	// Granted is a rolling grant's new time, applied to the files.
	Granted *time.Time `json:"granted,omitempty"`
	// Helper is the call log's helper ("" for none).
	Helper string `json:"helper,omitempty"`
	// The player's turns, as the game showed them (status.go).
	TurnsLeft  int         `json:"turns_left"`
	TurnsFirst int         `json:"turns_first"`
	TurnsKnown bool        `json:"turns_known"`
	Ending     play.Ending `json:"ending"`
}

// turnsLeft is the count to store, nil if the game never showed one.
func (c callState) turnsLeft() *int {
	if !c.TurnsKnown {
		return nil
	}
	n := c.TurnsLeft
	return &n
}

// doneDay is the game day the player finished in the call, if they did:
// out of turns, or thrown out of the game destroyed (1.03d keeps a
// destroyed trader out until the next day, and says so if they call
// again that day: LockedOut). nil if they may play more.
func (c callState) doneDay() *time.Time {
	if c.Day == nil {
		return nil
	}
	if e := c.Ending; e.Destroyed || e.LockedOut > 0 || e.HasTurns && e.TurnsLeft <= 0 {
		return c.Day
	}
	return nil
}

// callLog is what the call's universe_turn_log row records.
func (c callState) callLog() callLog {
	l := callLog{helper: c.Helper}
	// The count only falls during a call (a rolling grant comes before
	// the game starts), so a rise means it can't be told.
	if c.TurnsKnown && c.TurnsFirst >= c.TurnsLeft {
		n := c.TurnsFirst - c.TurnsLeft
		l.turnsUsed = &n
	}
	return l
}

// statePath is where a turn's working directory dir keeps its state.
func statePath(dir string) string { return dir + ".call" }

// readCallState reads the state a turn left beside dir.
func readCallState(dir string) (callState, error) {
	var c callState
	b, err := os.ReadFile(statePath(dir))
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}

// stateKeeper writes a turn's state file. Changes are noted from the
// game's goroutine, the turn's own and web handlers; one goroutine does
// the writing, so writes never interleave, and only when the state
// changed. It runs only as long as the call.
type stateKeeper struct {
	path  string
	get   func() callState
	poke  chan struct{}
	quit  chan struct{}
	done  chan struct{}
	once  sync.Once // halt
	wrote []byte
}

func newStateKeeper(path string, get func() callState) *stateKeeper {
	k := &stateKeeper{path: path, get: get, poke: make(chan struct{}, 1),
		quit: make(chan struct{}), done: make(chan struct{})}
	go k.run()
	return k
}

// changed asks for the state to be written again. It never blocks, and
// does nothing once the keeper has stopped.
func (k *stateKeeper) changed() {
	if k == nil {
		return
	}
	select {
	case k.poke <- struct{}{}:
	default:
	}
}

// Write takes the game's event stream: any event may change the state.
func (k *stateKeeper) Write(p []byte) (int, error) {
	k.changed()
	return len(p), nil
}

// stop stops the writer and removes the file: the call is over, saved
// or not.
func (k *stateKeeper) stop() {
	if k == nil {
		return
	}
	k.halt()
	os.Remove(k.path)
	os.Remove(k.path + ".tmp")
}

// stopKeeping stops the writer and leaves the file, up to date: the
// call is suspended, for the next server to resume or salvage.
func (k *stateKeeper) stopKeeping() {
	if k == nil {
		return
	}
	k.halt()
	k.write() // the writer has stopped: this goroutine has the file now
}

// halt stops the writer; a second call (a park that fell back to a
// save) does nothing.
func (k *stateKeeper) halt() {
	k.once.Do(func() { close(k.quit) })
	<-k.done
}

func (k *stateKeeper) run() {
	defer close(k.done)
	for {
		select {
		case <-k.quit:
			return
		case <-k.poke:
		}
		k.write()
	}
}

func (k *stateKeeper) write() {
	b, err := json.Marshal(k.get())
	if err != nil || bytes.Equal(b, k.wrote) {
		return
	}
	// Temp and rename: a crash mid-write leaves the old state, never
	// half of the new one.
	tmp := k.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		log.Error("twmp: writing the call's state", "path", k.path, "err", err)
		return
	}
	if err := os.Rename(tmp, k.path); err != nil {
		log.Error("twmp: writing the call's state", "path", k.path, "err", err)
		return
	}
	k.wrote = b
}
