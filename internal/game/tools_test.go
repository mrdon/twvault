//go:build unix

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
