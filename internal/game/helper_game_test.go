package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/dos"
)

func TestValidDataFile(t *testing.T) {
	for name, want := range map[string]bool{
		"KELVIN": true, "game1": true, "ABCDEFGH": true,
		"": false, "ABCDEFGHI": false, "MY GAME": false, "A.B": false,
		"CON": false, "nul": false, "COM1": false, "LPT2": false, "COMET": true,
	} {
		if got := ValidDataFile(name); got != want {
			t.Errorf("ValidDataFile(%q) = %v, want %v", name, got, want)
		}
	}
}

// A helper readied for a game starts on the game's data file and calls
// the game at once: no data file picker, universe size or menu to pass.
func TestHelperReadyForGame(t *testing.T) {
	if testing.Short() {
		t.Skip("sets up a helper and plays a session through it")
	}
	for _, id := range []string{"twhelp88", "twhelp90"} {
		t.Run(id, func(t *testing.T) { testHelperReadyForGame(t, id) })
	}
}

func testHelperReadyForGame(t *testing.T, id string) {
	v, _ := Lookup("1.03d")
	h, err := LookupHelper(id)
	if err != nil {
		t.Fatal(err)
	}
	dirs := Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if err := dirs.InstallHelper(h, func(string) {}, nil); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "helper")
	if err := os.CopyFS(dir, os.DirFS(dirs.HelperDir(h))); err != nil {
		t.Fatal(err)
	}
	setup := &syncBuf{}
	if err := h.ReadyForGame(dir, HelperGame{DataFile: "Kelvin", Sectors: 1000}, setup); err != nil {
		t.Fatalf("%v\n%s", err, tail(setup.String()))
	}
	fi, err := os.Stat(filepath.Join(dir, "KELVIN.TWH"))
	if err != nil {
		t.Fatalf("no data file named after the game: %v", err)
	}
	if fi.Size() < 30000 { // a 1000-sector database
		t.Errorf("data file is %d bytes", fi.Size())
	}
	run := h.ReadiedForGame()
	s := &Session{Version: v, GameDir: dirs.GameDir(v), Caller: Caller{Name: "Tester", Node: 1},
		Helper: &run, HelperDir: dir}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatal(err)
	}
	screen := &syncBuf{}
	kbd := dos.NewInput()
	s.Out, s.In = screen, kbd
	done := make(chan error, 1)
	go func() { done <- s.Run() }()
	seen := 0
	waitScreen(t, screen, done, &seen, "[Pause]") // the game's intro
	kbd.Close()
	if err := <-done; err != nil {
		t.Fatalf("session: %v", err)
	}
	for _, asked := range []string{"Enter number (1-30)", "How many sectors", "Press any key"} {
		if strings.Contains(pcPlain(screen), asked) {
			t.Errorf("the helper still asked %q", asked)
		}
	}
}
