package turns

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mrdon/twvault/internal/replay"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// Where steal-holds patched TW2002.OVR: before 12 December 2026 at the
// steal prompt's length (b80300 -> b80200), since then the fine's cwd
// (99 -> 90). See internal/tw103d/fixes.
const (
	oldStealAt = 0x5E3F + 0xCCA
	newStealAt = 0x5E3F + 0x1273
)

func ovrBytes(t *testing.T, dir string, off, n int) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "TW2002.OVR"))
	if err != nil {
		t.Fatal(err)
	}
	return b[off : off+n]
}

// recordingStart unpacks the files a recording starts from.
type recordingStart struct{ dir string }

func (r *recordingStart) Recorded(_ context.Context, rec Recording) error {
	rd, err := replay.Open(rec.Path)
	if err != nil {
		return err
	}
	defer rd.Close()
	return rd.Restore(r.dir)
}

// A game made with the old steal-holds patch gets the new one at its
// next call: the call's recording starts from it and its save keeps it.
// A game without the fix is left as it is.
func TestUpgradeFixesOnOpen(t *testing.T) {
	svc, key := realService(t)
	ctx := context.Background()
	owner, _ := newPlayer(t, svc.Pool)

	// The universe as the old build's Big Bang patched it.
	dir := restored(t, svc, key)
	p := filepath.Join(dir, "TW2002.OVR")
	ovr, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ovr[oldStealAt:oldStealAt+3], []byte{0xb8, 0x03, 0x00}) || ovr[newStealAt] != 0x99 {
		t.Fatal("the banged universe's OVR isn't stock at the steal patches")
	}
	ovr[oldStealAt+1] = 0x02
	if err := os.WriteFile(p, ovr, 0o644); err != nil {
		t.Fatal(err)
	}
	base, err := svc.Bases.Ensure(ctx, universes.Version)
	if err != nil {
		t.Fatal(err)
	}
	data, err := snapshot.Pack(dir, base)
	if err != nil {
		t.Fatal(err)
	}
	old := key + "-old-steal"
	if err := svc.Blobs.Put(ctx, old, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}

	// Without the fix listed, nothing changes.
	plain := newUniverse(t, svc.Pool, old, owner)
	d := restored(t, svc, old)
	svc.upgradeFixes(ctx, plain, d)
	if got := ovrBytes(t, d, oldStealAt, 3); !bytes.Equal(got, []byte{0xb8, 0x02, 0x00}) {
		t.Errorf("a game without steal-holds was changed: % x", got)
	}

	id := newUniverse(t, svc.Pool, old, owner)
	if _, err := svc.Pool.Exec(ctx, `UPDATE universes SET fixes = '{steal-holds}' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	start := &recordingStart{dir: filepath.Join(t.TempDir(), "start")}
	svc.Recorder = start
	turn, err := svc.OpenTurn(ctx, id, owner)
	if err != nil {
		t.Fatal(err)
	}
	scr := watchScreen(turn)
	playToCommand(t, scr, turn)
	endTurn(t, scr, turn)
	for name, d := range map[string]string{"recording's start": start.dir, "save": restored(t, svc, turn.SavedKey())} {
		if got := ovrBytes(t, d, oldStealAt, 3); !bytes.Equal(got, []byte{0xb8, 0x03, 0x00}) {
			t.Errorf("%s: the steal prompt's length is % x, want three digits", name, got)
		}
		if got := ovrBytes(t, d, newStealAt, 1); got[0] != 0x90 {
			t.Errorf("%s: the fine's cwd is % x, want nop", name, got)
		}
	}
}
