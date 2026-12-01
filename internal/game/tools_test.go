//go:build unix || windows

package game

import (
	"os"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/dos"
)

func TestVersionTools(t *testing.T) {
	v, err := Lookup("1.03d")
	if err != nil {
		t.Fatal(err)
	}
	for key, exe := range map[string]string{"edit": "TEDIT.EXE", "MAINT": "EXTERN.EXE", "reset": "BIGBANG.EXE"} {
		tl, err := v.Tool(key)
		if err != nil || tl.Exe != exe {
			t.Errorf("Tool(%q) = %+v, %v", key, tl, err)
		}
	}
	if tl, _ := v.Tool("reset"); !tl.Destructive || tl.Interactive {
		t.Errorf("reset = %+v, want destructive", tl)
	}
	if _, err := v.Tool("nope"); err == nil || !strings.Contains(err.Error(), "edit, maint, reset") {
		t.Errorf("unknown tool error = %v", err)
	}
}

func TestToolAndPlayExcludeEachOther(t *testing.T) {
	v, _ := Lookup("1.03d")
	dir := t.TempDir()
	player := &Session{Version: v, GameDir: dir, Caller: Caller{Name: "alice"}}
	sysop := &Session{Version: v, GameDir: dir, Caller: Caller{Name: "bob"}}
	edit, _ := v.Tool("edit")

	release, err := player.Lock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sysop.LockTool(edit); err == nil || !strings.Contains(err.Error(), "alice is playing") {
		t.Fatalf("tool during play: %v", err)
	}
	release()

	release, err = sysop.LockTool(edit)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := player.Lock(); err == nil || err.Error() != `bob is running the sysop tool "edit" on this game right now` {
		t.Fatalf("play during tool: %v", err)
	}
}

func TestRunToolGalwarMaint(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the game's maintenance")
	}
	v, _ := Lookup("galwar-7.6")
	dirs := Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	out := &syncBuf{}
	s := &Session{Version: v, GameDir: dirs.GameDir(v), Caller: Caller{Name: "sysop"}, Out: out, In: dos.NewInput()}
	tl, _ := v.Tool("maint")
	var started *dos.Machine
	code, err := s.RunTool(tl, func(m *dos.Machine) { started = m })
	if err != nil || code != 0 {
		t.Fatalf("RunTool = %d, %v", code, err)
	}
	if started == nil {
		t.Fatal("started not called")
	}
	if !strings.HasPrefix(out.String(), "\x1b[1;25r") {
		t.Fatalf("output doesn't start with a local-screen frame: %.40q", out.String())
	}
	if _, err := os.Stat(dirs.GameDir(v) + "/MAINT.TXT"); err != nil {
		t.Fatalf("maintenance didn't run: %v", err)
	}
	b, _ := os.ReadFile(dirs.GameDir(v) + "/" + lastMaintFile)
	if len(b) == 0 {
		t.Fatal("maintenance tool didn't record today's run")
	}
}

func TestMultinodePlayersShareGame(t *testing.T) {
	if !dos.LocksSpanProcesses {
		t.Skip("multi-node play needs cross-process locks")
	}
	v, _ := Lookup("3.05")
	dir := t.TempDir()
	session := func(name string) *Session {
		return &Session{Version: v, GameDir: dir, Caller: Caller{Name: name}}
	}
	edit, _ := v.Tool("edit")

	alice := session("alice")
	releaseAlice, err := alice.Lock()
	if err != nil {
		t.Fatal(err)
	}
	if alice.Caller.Node != 1 || alice.othersOn() {
		t.Fatalf("alice: node %d, othersOn %v", alice.Caller.Node, alice.othersOn())
	}
	// Until alice's setup and maintenance are done, nobody joins.
	if _, err := session("bob").Lock(); err == nil || !strings.Contains(err.Error(), "alice is getting this game ready") {
		t.Fatalf("join during setup: %v", err)
	}
	if err := alice.nodes.share(); err != nil {
		t.Fatal(err)
	}

	bob := session("bob")
	releaseBob, err := bob.Lock()
	if err != nil {
		t.Fatal(err)
	}
	if bob.Caller.Node != 2 || !bob.othersOn() {
		t.Fatalf("bob: node %d, othersOn %v", bob.Caller.Node, bob.othersOn())
	}
	busy := session("carol")
	busy.Caller.Node = 1
	if _, err := busy.Lock(); err == nil || err.Error() != "node 1 is in use" {
		t.Fatalf("taken node: %v", err)
	}
	if _, err := session("sysop").LockTool(edit); err == nil || err.Error() != `can't run edit: alice and bob are playing this game right now` {
		t.Fatalf("tool during play: %v", err)
	}

	// A freed node is reused.
	releaseBob()
	carol := session("carol")
	releaseCarol, err := carol.Lock()
	if err != nil {
		t.Fatal(err)
	}
	if carol.Caller.Node != 2 {
		t.Fatalf("carol: node %d, want 2", carol.Caller.Node)
	}
	releaseCarol()
	releaseAlice()

	releaseTool, err := session("sysop").LockTool(edit)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseTool()
	if _, err := session("alice").Lock(); err == nil || err.Error() != `sysop is running the sysop tool "edit" on this game right now` {
		t.Fatalf("play during tool: %v", err)
	}
}

func TestPrepareSkippedWhenOthersOn(t *testing.T) {
	if !dos.LocksSpanProcesses {
		t.Skip("multi-node play needs cross-process locks")
	}
	v, _ := Lookup("3.05")
	dir := t.TempDir()
	first := &Session{Version: v, GameDir: dir, Caller: Caller{Name: "alice"}}
	release, err := first.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	first.nodes.share()
	second := &Session{Version: v, GameDir: dir, Caller: Caller{Name: "bob"}}
	release2, err := second.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer release2()
	// The game has no universe; a joining player must not create one.
	if err := second.Prepare(func(string) {}); err == nil || !strings.Contains(err.Error(), "not set up") {
		t.Fatalf("Prepare = %v", err)
	}
}

// Only versions that lock their data files may take players together.
func TestMultinodeVersions(t *testing.T) {
	for _, v := range All() {
		// TWGS-era v3.34b (Win32) is single-player until the Windows
		// machine shares locks, mappings and the gate across processes.
		want := strings.HasPrefix(v.ID, "3.") && !v.Win32
		if v.Multinode != want {
			t.Errorf("%s: Multinode = %v, want %v", v.ID, v.Multinode, want)
		}
	}
}
