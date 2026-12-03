package turns

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"time"

	"github.com/mrdon/twvault/internal/log"
)

// Recorder keeps the recordings of turns (twmp/internal/replays). Every
// game session is recorded (docs/replay.md) beside its working
// directory, so it never ends up in the snapshot.
type Recorder interface {
	// Recorded is given a turn's recording once the turn's snapshot is
	// saved. The file is removed when it returns, so it must keep its
	// own copy.
	Recorded(ctx context.Context, r Recording) error
}

// Recorders tells several Recorders of each turn, in order: replays keep
// the recording, the news reads the state it saved.
type Recorders []Recorder

// Recorded hands r to each; one failing doesn't stop the others.
func (rs Recorders) Recorded(ctx context.Context, r Recording) error {
	var errs []error
	for _, rec := range rs {
		errs = append(errs, rec.Recorded(ctx, r))
	}
	return errors.Join(errs...)
}

// Recording is a finished turn's recording.
type Recording struct {
	UniverseID, UserID string
	// SnapshotKey is the snapshot the turn saved: the state the recording
	// ends in. The recording holds the state it starts from (the
	// previous snapshot, after any missed nights' maintenance).
	SnapshotKey string
	Path        string
	Started     time.Time
}

// recordPath is where the turn's game is recorded, or "" if turns aren't
// kept. Next to the game directory (turn-<token>.twrec), so CleanWorkDir
// removes one left by a crash.
func (t *Turn) recordPath() string {
	if t.svc.Recorder == nil || t.gs.Version.Win32 {
		return ""
	}
	return t.gs.GameDir + ".twrec"
}

// keepRecording hands the saved turn's recording to the Recorder, then
// removes the file. A turn whose game never ran (the player hung up
// during maintenance) has none.
func (t *Turn) keepRecording(started time.Time) {
	path := t.gs.Record
	if path == "" {
		return
	}
	defer os.Remove(path)
	key := t.SavedKey()
	if key == "" {
		return // not saved: the session doesn't count
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return
	}
	err := t.svc.Recorder.Recorded(context.Background(), Recording{UniverseID: t.lease.universeID,
		UserID: t.userID, SnapshotKey: key, Path: path, Started: started})
	if err != nil {
		log.Error("twmp: keeping the turn's recording", "universe", t.lease.universeID, "err", err)
	}
}
