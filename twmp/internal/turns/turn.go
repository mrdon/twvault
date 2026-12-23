package turns

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/mrdon/twvault/twmp/internal/play"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/replay"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
)

// Turn is one player's live turn. Read gives the game's screen as the
// door writes it (ANSI, CP437), Write types keys, and Hangup drops the
// carrier. Read returns io.EOF once the game has ended and been saved.
type Turn struct {
	svc    *Service
	lease  *lease
	userID string
	// version is the universe's game as stored (universes.Version): its
	// snapshots are of that install, whether or not it runs registered.
	version    string
	gs         *game.Session
	in         *dos.Input
	out        *outBuf
	maxCatchUp int
	// helper, if set, puts the player at a helper's PC, whose keyboard
	// takes keys as scan codes, through keys (see helper.go).
	helper *helperRun
	keys   *keyFeed
	end    ending      // how the game ended, from its events (ending.go)
	turns  *turnsWatch // the player's turns left, from the game's events
	tap    *eventTap   // the event stream for a client (stream.go)
	// night is the referee's look after the missed nights' maintenance,
	// judged once the turn is saved.
	night Judgement

	// hangUp ends ctx, which game.Run takes as the carrier dropping.
	ctx    context.Context
	hangUp context.CancelFunc
	// day is the game day the turn's calendar is pinned to (day.go); nil
	// when the host's calendar turns the days.
	day *time.Time
	// rolling, set in a rolling-turns game, grants the player's turns
	// before the game starts; granted is the grant time to save.
	rolling *rollingGrant
	// started is when the call opened.
	started time.Time
	// state keeps the call's state beside its working directory, for a
	// restart to salvage the call by (callstate.go, salvage.go).
	state *stateKeeper

	mu sync.Mutex
	// caughtUp: the missed nights ran, so the files are worth saving;
	// granted is the rolling grant's new time, once applied.
	caughtUp bool
	granted  *time.Time
	game     *dos.Machine // the game's machine once it plays live (not maintenance's)
	// machine is the game's machine once it starts, catching up or not.
	machine *dos.Machine
	// cpuBase is the CPU time a resumed game spent catching up, which
	// its CPU budget doesn't count.
	cpuBase time.Duration
	// resume, set for a call the last server suspended, is its
	// recording (resume.go); base is the call's state as suspended,
	// which stands until the rebuild is live.
	resume *replay.Reader
	base   *callState
	// suspending: Shutdown is suspending the call; suspended: it was,
	// and its page should call back (suspend.go).
	suspending, suspended bool
	// stopped: the game was stopped (Stop, Suspend), not exited.
	stopped  bool
	hungUp   bool
	ended    bool
	lost     bool // the lease was lost: nothing is saved
	lastKey  time.Time
	nights   int
	savedKey string
	// rivalsKey is the snapshot the rivals saved after the turn;
	// keptForRivals says the save kept the turn for them.
	rivalsKey     string
	keptForRivals bool
	// rivalsBefore records the rivals' slice before the call, saved
	// with the turn (rivals.go); nil if none played.
	rivalsBefore RivalSave
	// assist names a helper the play page ran for the call (MarkHelper).
	assist string

	done chan struct{}
	err  error
}

func newTurn(svc *Service, l *lease, gs *game.Session, maxCatchUp int) *Turn {
	t := &Turn{svc: svc, lease: l, gs: gs, in: dos.NewInput(), out: newOutBuf(), turns: newTurnsWatch(),
		maxCatchUp: maxCatchUp, lastKey: time.Now(), done: make(chan struct{}), tap: newEventTap(),
		started: time.Now()}
	t.ctx, t.hangUp = context.WithCancel(context.Background())
	gs.In, gs.Out = t.in, t.out
	// Started by OpenTurn's first change, once the turn is filled in.
	t.state = newStateKeeper(statePath(gs.GameDir), t.callState)
	// Not Raw: only what the player was shown, and their own record.
	// The state keeper comes last, so it sees what the others made of
	// each event.
	gs.Events = events.New(io.MultiWriter(t.turns, &t.end, t.tap, t.state), events.Options{})
	return t
}

// Read returns the game's screen output.
func (t *Turn) Read(p []byte) (int, error) { return t.out.Read(p) }

// Write types p at the game's keyboard. A terminal's Delete (0x7f) is
// sent as DOS backspace, as cmd/twvault does.
func (t *Turn) Write(p []byte) (int, error) {
	t.mu.Lock()
	if t.hungUp || t.ended {
		t.mu.Unlock()
		return 0, io.ErrClosedPipe
	}
	t.lastKey = time.Now()
	t.mu.Unlock()
	if t.keys != nil {
		t.keys.feed(p) // a PC keyboard: Backspace is its own key there
		return len(p), nil
	}
	t.in.Write(bytes.ReplaceAll(p, []byte{0x7f}, []byte{0x08}))
	return len(p), nil
}

// Hangup drops the carrier: the game sees the caller gone, as on a BBS,
// and exits with its files as they are. If it hasn't exited after the
// service's HangupGrace, game.Run stops it. Maintenance already running
// finishes first: stopping it part way could leave the game's files
// half-updated.
func (t *Turn) Hangup() {
	t.mu.Lock()
	if t.hungUp {
		t.mu.Unlock()
		return
	}
	t.hungUp = true
	t.mu.Unlock()
	t.in.Close()
	t.out.dropWrites() // nobody reads now; a blocked game would never exit
	t.hangUp()
}

// Wait blocks until the turn is over: the game has ended, been saved
// and the turn released. It returns why the turn failed, if it did.
func (t *Turn) Wait() error {
	<-t.done
	return t.err
}

// Nights is how many missed nights' maintenance ran on waking.
func (t *Turn) Nights() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.nights
}

// SavedKey is the blob key of the snapshot the turn saved ("" if none).
func (t *Turn) SavedKey() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.savedKey
}

func (t *Turn) run() {
	started := t.started
	ctx, cancel := context.WithCancel(context.Background())
	go t.watch(ctx)
	caughtUp, err := t.play()
	t.gs.Events.Close()
	t.tap.close()
	cancel()
	t.hangUp() // releases its context; the game has ended
	t.mu.Lock()
	t.ended = true
	// A game that exited by itself (the player quit as the server went
	// down) is saved as usual: there is nothing to resume.
	suspending := t.suspending && t.stopped
	t.mu.Unlock()
	if suspending && err == nil && t.park() {
		log.Info("twmp: call suspended for a restart", "universe", t.lease.universeID)
		close(t.done)
		return
	}
	// The player's session is over; what's left holds the game for the
	// save, the referee and the rivals. The game's pages say so.
	if serr := t.lease.saving(context.Background(), t.svc.Pool); serr != nil {
		log.Error("twmp: mark turn saving", "universe", t.lease.universeID, "err", serr)
	}
	if err != nil {
		log.Error("twmp: turn", "universe", t.lease.universeID, "err", err)
		fmt.Fprintf(t.out, "\r\n\x1b[0mSomething went wrong; the game was stopped.\r\n")
	}
	report, ended := func(play.ForwardStep) {}, func(error) {}
	if caughtUp && t.svc.CallEnd != nil {
		report, ended = t.svc.CallEnd(t.lease.universeID, t.userID)
	}
	if caughtUp {
		report(play.ForwardStep{Kind: play.StepSaveGame})
		serr := t.save()
		// The helper's files go with the game state they describe: only
		// when that was saved.
		if serr == nil && t.helper != nil {
			report(play.ForwardStep{Kind: play.StepSaveHelper})
			serr = t.saveHelper(context.Background())
		}
		err = errors.Join(err, serr)
	}
	// While the turn still holds the game, and before it counts as over
	// (Freed), so whoever is told the game is free finds it ended if
	// this turn won it.
	var end Judgement
	if caughtUp {
		end = t.look()
	}
	t.judge(t.night, end)
	t.removeHelperDir()
	// The player's call is over: their screen ends now, not after the
	// rivals have played.
	t.out.close()
	t.mu.Lock()
	due := t.savedKey != "" && t.keptForRivals
	t.mu.Unlock()
	if due {
		t.playRivals(report)
	}
	if rerr := t.lease.release(context.Background(), t.svc.Pool); rerr != nil {
		err = errors.Join(err, rerr)
	}
	// The call may have ended the last day (every player done).
	t.svc.settleGame(t.lease.universeID)
	if t.svc.Freed != nil {
		t.svc.Freed(t.lease.universeID, t.userID)
	}
	// Saved or not, there's nothing left to salvage.
	t.state.stop()
	if rerr := os.RemoveAll(t.gs.GameDir); rerr != nil {
		log.Error("twmp: remove turn dir", "dir", t.gs.GameDir, "err", rerr)
	}
	report(play.ForwardStep{Kind: play.StepReplay})
	t.keepRecording(started)
	ended(err)
	// The universe's folder holds only turn directories: drop it once
	// empty, so thousands of universes don't leave thousands of folders.
	// os.Remove fails harmlessly if another turn's directory is there.
	_ = os.Remove(filepath.Dir(t.gs.GameDir))
	t.err = err
	close(t.done)
}

// play runs the missed nights, then the game unless the player has hung
// up already. caughtUp reports whether the game's files are in a state
// worth saving (maintenance that failed part way is not).
func (t *Turn) play() (caughtUp bool, err error) {
	if t.resume != nil {
		return t.playResume()
	}
	gs := t.gs
	release, err := gs.Lock()
	if err != nil {
		return false, err
	}
	defer release()
	gs.Started = func(m *dos.Machine) { m.MaxBusy = t.svc.MaxBusy }
	status := func(msg string) { fmt.Fprintf(t.out, "\x1b[0m%s\r\n", msg) }
	n, err := gs.CatchUp(t.maxCatchUp, status)
	t.mu.Lock()
	t.nights = n
	hungUp := t.hungUp
	t.mu.Unlock()
	if err != nil {
		return false, fmt.Errorf("catching up: %w", err)
	}
	if n > 0 {
		t.night = t.look()
	}
	// After the nights, so the grant lands in the game as it now is.
	var granted *time.Time
	if t.rolling != nil {
		if granted, err = t.rolling.apply(gs.GameDir, gs.Caller.Name); err != nil {
			return false, fmt.Errorf("granting turns: %w", err)
		}
	}
	if n > 0 && !hungUp {
		// A new game day: the rivals take theirs first (rivals.go).
		t.rivalsFirst(status)
	}
	t.mu.Lock()
	t.caughtUp, t.granted = true, granted
	hungUp = hungUp || t.hungUp
	t.mu.Unlock()
	t.state.changed()
	if hungUp {
		return true, nil
	}
	if t.helper != nil {
		if err := t.setUpHelper(context.Background(), status); err != nil {
			return true, err
		}
	}
	gs.Started = func(m *dos.Machine) {
		t.mu.Lock()
		t.game, t.machine = m, m
		t.mu.Unlock()
	}
	gs.Record = t.recordPath()
	err = game.Run(t.ctx, gs, game.Limits{MaxBusy: t.svc.MaxBusy, Grace: t.svc.HangupGrace})
	return true, t.ranGame(err)
}

// ranGame is what a game's run came to, for the turn: a game stopped
// (by the hang-up's grace, the watchdog or a suspension) is saved as it
// stands.
func (t *Turn) ranGame(err error) error {
	if errors.Is(err, game.ErrGraceOver) {
		log.Info("twmp: game didn't exit after hang-up; stopped it", "universe", t.lease.universeID)
	}
	if t.helper != nil {
		// Undo the PC screen's scroll region and colours, and leave the
		// cursor below it for the terminal's own last words.
		io.WriteString(t.out, dos.LocalScreenReset+"\x1b[25;1H\r\n")
	}
	if errors.Is(err, dos.ErrStopped) {
		t.mu.Lock()
		t.stopped = true
		t.mu.Unlock()
		err = nil // stopped by the hang-up's grace or the watchdog: save what's there
	}
	return err
}

// watch keeps the lease alive while the turn runs, and hangs up a turn
// that has lost its lease, gone idle or run too long, or stops a game
// that spins past its CPU budget.
func (t *Turn) watch(ctx context.Context) {
	svc := t.svc
	tick := time.NewTicker(min(time.Second, svc.LeaseTTL/3))
	defer tick.Stop()
	start, refreshed := time.Now(), time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			if now.Sub(refreshed) >= svc.LeaseTTL/3 {
				err := t.lease.refresh(ctx, svc.Pool, svc.LeaseTTL)
				if errors.Is(err, errLostTurn) {
					log.Error("twmp: turn lost; hanging up without saving", "universe", t.lease.universeID)
					t.mu.Lock()
					t.lost = true
					t.mu.Unlock()
					t.Hangup()
				} else if err != nil && ctx.Err() == nil {
					log.Error("twmp: refresh turn", "universe", t.lease.universeID, "err", err)
				} else {
					refreshed = now
				}
			}
			t.mu.Lock()
			idle, m, cpuBase := now.Sub(t.lastKey), t.game, t.cpuBase
			t.mu.Unlock()
			switch {
			case idle > svc.IdleTimeout:
				log.Info("twmp: idle; hanging up", "universe", t.lease.universeID, "idle", idle)
				t.Hangup()
			case now.Sub(start) > svc.MaxTurn:
				log.Info("twmp: turn over time; hanging up", "universe", t.lease.universeID)
				t.Hangup()
			}
			if m != nil && m.CPUTime()-cpuBase > svc.CPUBudget {
				log.Error("twmp: game over its CPU budget; stopping it", "universe", t.lease.universeID,
					"cpu", m.CPUTime())
				t.Hangup()
				m.Stop()
			}
		}
	}
}

// save packs the game directory as a new snapshot blob and records it
// as the universe's latest state, releasing the turn with it.
func (t *Turn) save() error {
	t.mu.Lock()
	lost := t.lost
	t.mu.Unlock()
	if lost {
		return errLostTurn
	}
	ctx := context.Background()
	svc := t.svc
	key, size, err := t.putSnapshot(ctx)
	if err != nil {
		return err
	}
	// As a salvaged call is saved (salvage.go): from the same state.
	st := t.callState()
	// With rivals to play, the turn stays held until they have.
	keep := t.rivalsDue(ctx)
	t.mu.Lock()
	before := t.rivalsBefore
	t.mu.Unlock()
	if err := t.lease.finish(ctx, svc.Pool, key, st.turnsLeft(), st.doneDay(), st.Granted, keep, st.callLog(),
		dayRecordOf(t.gs.GameDir), before); err != nil {
		if errors.Is(err, errLostTurn) {
			// Someone took over; this state must not shadow theirs.
			svc.Blobs.Delete(ctx, key)
		}
		return err
	}
	log.Info("twmp: turn saved", "universe", t.lease.universeID, "key", key, "bytes", size)
	t.mu.Lock()
	t.savedKey, t.keptForRivals = key, keep
	t.mu.Unlock()
	return nil
}

// putSnapshot packs the game directory as a new snapshot blob under a
// fresh key, which only the lease's holder can get.
func (t *Turn) putSnapshot(ctx context.Context) (key string, size int, err error) {
	return t.svc.putSnapshot(ctx, t.lease, t.version, t.gs.GameDir)
}

// putSnapshot packs dir, a game of version, as a new snapshot blob
// under a fresh key, which only l's holder can get.
func (svc *Service) putSnapshot(ctx context.Context, l *lease, version, dir string) (key string, size int, err error) {
	base, err := svc.Bases.Ensure(ctx, version)
	if err != nil {
		return "", 0, err
	}
	data, err := snapshot.Pack(dir, base)
	if err != nil {
		return "", 0, err
	}
	key, err = l.nextSnapshotKey(ctx, svc.Pool)
	if err != nil {
		return "", 0, err
	}
	if err := svc.Blobs.Put(ctx, key, bytes.NewReader(data)); err != nil {
		return "", 0, err
	}
	return key, len(data), nil
}
