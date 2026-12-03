package game

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A seed made by running a version's setup, applied to a fresh install,
// leaves a game that needs no setup (and, as the seed included it, no
// maintenance) today.
func TestSeedRoundTrip(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the setup programs")
	}
	v, err := Lookup("yt-3.1")
	if err != nil {
		t.Fatal(err)
	}
	data, info, err := MakeSeed(v, t.TempDir(), func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if !info.Daily {
		t.Error("seed should include the first maintenance")
	}
	again, err := writeSeed(t.TempDir(), nil, info)
	if err != nil {
		t.Fatal(err)
	}
	if again2, _ := writeSeed(t.TempDir(), nil, info); !bytes.Equal(again, again2) {
		t.Error("seed zips are not deterministic")
	}

	dirs := Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	s := &Session{Version: v, GameDir: dirs.GameDir(v)}
	if s.SetUp() {
		t.Fatal("fresh install is already set up")
	}
	if _, err := s.ApplySeed(data); err != nil {
		t.Fatal(err)
	}
	if !s.SetUp() || !MaintainedToday(s.GameDir) {
		t.Fatalf("after the seed: set up %v, maintained %v", s.SetUp(), MaintainedToday(s.GameDir))
	}
	ran := false
	if err := s.Prepare(func(string) { ran = true }); err != nil || ran {
		t.Fatalf("Prepare after the seed ran something (err %v)", err)
	}
}

func TestApplySeedRejectsOtherVersion(t *testing.T) {
	v, _ := Lookup("1.03d")
	dir := t.TempDir()
	data, err := writeSeed(dir, nil, SeedInfo{Version: "2ba"})
	if err != nil {
		t.Fatal(err)
	}
	s := &Session{Version: v, GameDir: dir}
	if _, err := s.ApplySeed(data); err == nil {
		t.Fatal("applied a seed for another version")
	}
}

// A seed's maintenance counts for the day it was built: a game started
// later from an old seed still runs its maintenance on first play, or the
// game finds its maintenance days stale and refuses play.
func TestApplySeedMaintenanceDate(t *testing.T) {
	v, _ := Lookup("1.03d")
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, v.SetupCheck), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		built time.Time
		want  bool
	}{
		{time.Now().AddDate(0, 0, -30), false},
		{time.Now(), true},
	} {
		data, err := writeSeed(src, []string{v.SetupCheck}, SeedInfo{Version: v.SeedID(), Built: tc.built, Daily: true})
		if err != nil {
			t.Fatal(err)
		}
		s := &Session{Version: v, GameDir: t.TempDir()}
		if _, err := s.ApplySeed(data); err != nil {
			t.Fatal(err)
		}
		if got := MaintainedToday(s.GameDir); got != tc.want {
			t.Errorf("seed built %s: maintained today %v, want %v", tc.built.Format(time.DateOnly), got, tc.want)
		}
	}
}

// Versions whose setup ends with their daily maintenance must say so, or
// the first play runs the maintenance twice.
func TestSetupIsDailyConsistent(t *testing.T) {
	for _, v := range All() {
		if !v.HasSetup() || len(v.Daily) != 1 {
			continue
		}
		last, d := v.Setup[len(v.Setup)-1], v.Daily[0]
		if last.Exe == d.Exe && last.Tail == d.Tail && !v.SetupIsDaily {
			t.Errorf("%s: setup ends with %s but SetupIsDaily is not set", v.ID, d.Exe)
		}
	}
}

func TestSetupCheckNotInArchive(t *testing.T) {
	if testing.Short() {
		t.Skip("installs every version")
	}
	for _, v := range All() {
		if !v.HasSetup() {
			continue
		}
		dirs := Dirs{Data: t.TempDir()}
		if err := dirs.Install(v, func(string) {}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dirs.GameDir(v), filepath.FromSlash(v.SetupCheck))); err == nil {
			t.Errorf("%s: SetupCheck %s exists before setup", v.ID, v.SetupCheck)
		}
	}
}
