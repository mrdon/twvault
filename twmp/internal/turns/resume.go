package turns

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/replay"
	vt "github.com/mrdon/twvault/internal/screen"
)

// Resuming a suspended call (suspend.go): the game is rebuilt from the
// recording the last server left (docs/replay.md, "Resuming a run"),
// replayed headless onto a screen model, and goes live where the player
// left it; they get one repaint of that screen. No maintenance runs:
// the recording starts after the call's nights. While it catches up the
// player's helper hears nothing (the replayed events are old news) and
// the CPU budget doesn't count.

// openResumed opens the call the last server suspended for userID in
// universeID, if there is one.
func (s *Service) openResumed(ctx context.Context, u *universe, v game.Version, universeID, userID string) (*Turn, error) {
	l, err := resumeLease(ctx, s.Pool, universeID, userID, s.LeaseTTL, s.Presence.ID())
	if err != nil || l == nil {
		return nil, err
	}
	dir := filepath.Join(s.WorkDir, universeID, "turn-"+l.token)
	rec := dir + ".twrec"
	normalizeSuspended(dir)
	st, err := readCallState(dir)
	if err == nil && st.UserID != userID {
		err = fmt.Errorf("the call's state is for %s", st.UserID)
	}
	if err == nil {
		_, err = os.Stat(rec)
	}
	var r *replay.Reader
	if err == nil {
		// Keep the suspension aside until the rebuild is live.
		if err = os.Rename(dir, dir+suspendedDir); err == nil {
			if err = os.Rename(rec, rec+prevRecord); err == nil {
				r, err = replay.Open(rec + prevRecord)
			}
		}
	}
	if err != nil {
		// Nothing to rebuild from: save what the suspension left, as
		// a crash's leftover is.
		log.Error("twmp: can't resume a suspended call; saving it as left", "universe", universeID, "err", err)
		normalizeSuspended(dir)
		s.settleHeld(ctx, l, userID, dir)
		return nil, nil
	}
	sess := newTurn(s, l, &game.Session{
		Version: v,
		GameDir: dir,
		Caller:  game.Caller{Name: u.handle, Node: 1, Minutes: int(s.MaxTurn / time.Minute)},
	}, 0)
	sess.userID, sess.version, sess.day, sess.started = userID, u.version, st.Day, st.Started
	sess.caughtUp, sess.granted, sess.assist = true, st.Granted, st.Helper
	sess.base, sess.resume = &st, r
	sess.tap.mute()
	log.Info("twmp: resuming a suspended call", "universe", universeID)
	return s.launch(sess, func() {
		// Shutting down again: the suspension stands for the next one.
		r.Close()
		sess.state.stopKeeping()
		normalizeSuspended(dir)
		if err := l.suspend(context.Background(), s.Pool, s.ResumeWindow); err != nil {
			log.Error("twmp: re-suspending a call", "universe", universeID, "err", err)
		}
	})
}

// settleHeld saves the call in dir under l, which this server holds,
// and clears its files and lease, as for a crash's leftover.
func (s *Service) settleHeld(ctx context.Context, l *lease, userID, dir string) {
	if err := s.salvageCall(ctx, l, userID, dir); err != nil {
		log.Error("twmp: COULD NOT SAVE a suspended call; the game goes back to its last save",
			"universe", l.universeID, "err", err)
	}
	if err := l.release(context.Background(), s.Pool); err != nil {
		log.Error("twmp: releasing a turn", "universe", l.universeID, "err", err)
	}
	for _, lo := range leftovers(filepath.Dir(dir), l.universeID) {
		if lo.token == l.token {
			lo.remove()
		}
	}
}

// playResume runs a resumed call's game: the rebuild, then live play.
// A rebuild that fails (a replay that diverges, say because the new
// server's emulator runs the game differently) or is hung up before it
// goes live falls back to the suspension's own files, saved as they
// were: the player loses nothing they had, only the live call.
func (t *Turn) playResume() (caughtUp bool, err error) {
	gs := t.gs
	defer t.resume.Close()
	// The rebuild's directory, empty for the recording's snapshot (its
	// lock file included, which the restore writes over in place).
	if err := os.MkdirAll(gs.GameDir, 0o755); err != nil {
		return false, err
	}
	release, err := gs.Lock()
	if err != nil {
		return false, err
	}
	defer release()
	dir, rec := gs.GameDir, gs.GameDir+".twrec"
	scr := vt.New(vt.Width, vt.Height)
	gs.Started = func(m *dos.Machine) {
		t.mu.Lock()
		t.machine = m
		t.mu.Unlock()
	}
	gs.Resume = &game.Resume{From: t.resume, CatchUp: scr, Live: func(m *dos.Machine, took time.Duration) {
		// The one repaint: the screen as the player left it.
		t.out.Write(scr.Dump())
		t.mu.Lock()
		t.game, t.cpuBase, t.base = m, m.CPUTime(), nil
		t.mu.Unlock()
		t.tap.unmute()
		t.state.changed()
		os.RemoveAll(dir + suspendedDir)
		os.Remove(rec + prevRecord)
		log.Info("twmp: resumed a call", "universe", t.lease.universeID, "caught_up_in", took)
	}}
	gs.Record = t.recordPath()
	err = game.Run(t.ctx, gs, game.Limits{MaxBusy: t.svc.MaxBusy, Grace: t.svc.HangupGrace})
	t.mu.Lock()
	live, suspending := t.game != nil, t.suspending
	t.mu.Unlock()
	switch {
	case suspending && isStop(err):
		t.mu.Lock()
		t.stopped = true
		t.mu.Unlock()
		return true, nil // park (suspend.go) puts the files back
	case !live:
		var div *dos.DivergedError
		if errors.As(err, &div) {
			log.Error("twmp: a resumed call's replay diverged; saving the call as left", "universe", t.lease.universeID, "err", err)
		} else if err != nil && !isStop(err) {
			log.Error("twmp: rebuilding a resumed call", "universe", t.lease.universeID, "err", err)
		}
		normalizeSuspended(dir)
		os.Remove(rec)
		gs.Record = "" // the old recording ends at the suspension: not a whole call
		fmt.Fprintf(t.out, "\x1b[0m\r\nThe server was updated and couldn't pick up your call where it was.\r\n"+
			"Your game is saved as you left it: call again to carry on.\r\n")
		return true, nil
	}
	return true, t.ranGame(err)
}
