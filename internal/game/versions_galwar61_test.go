package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGalwar61Maint checks 6.1's maintenance guard: skipped on an empty
// game, run (and completed) once three distinct players exist.
func TestGalwar61Maint(t *testing.T) {
	v, err := Lookup("galwar-6.1")
	if err != nil {
		t.Fatal(err)
	}
	dirs := Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatalf("install: %v", err)
	}
	dir := dirs.GameDir(v)
	s := &Session{Version: v, GameDir: dir, Caller: Caller{Name: "Test Player", Node: 1}}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, lastMaintFile)); err == nil {
		t.Fatal("maintenance ran with no players")
	}
	runToText(t, s, "alias?") // creates the universe and USERS6.GW
	seedGalwarPlayers(t, dir, galwar6Users, 5000, 5000, 5000)
	if galwar6Users.maintSafe(dir) {
		t.Fatal("maintenance allowed with identical players")
	}
	seedGalwarPlayers(t, dir, galwar6Users, 1000, 20000, 300000)
	if !galwar6Users.maintSafe(dir) {
		t.Fatal("maintenance not allowed with three players")
	}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatalf("prepare with players: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, lastMaintFile))
	if err != nil || strings.TrimSpace(string(b)) == "" {
		t.Fatalf("maintenance did not complete: %v", err)
	}
}
