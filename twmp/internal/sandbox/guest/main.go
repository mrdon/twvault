// Command guest is the sandbox spike's workload (docs/sandbox.md): it
// runs TW2002 1.03d headless and reports the instructions it executed, so
// the same code can be timed natively and as WebAssembly (GOOS=wasip1)
// under wazero. Not part of the product.
//
//	guest setup DIR          install 1.03d in DIR and create a universe
//	guest replay FILE DIR    replay a recording into DIR
//	guest spin DIR [SECS]    run JMP $ (a game stuck in a loop)
//	guest alloc              allocate memory until something stops it
//	guest escape             try to read files outside the sandbox
//
// -maxbusy F holds the emulator to that share of a core.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/replay"
)

type result struct {
	Mode    string  `json:"mode"`
	Cycles  uint64  `json:"cycles"`
	Seconds float64 `json:"seconds"`
	MIPS    float64 `json:"mips"`
	CPU     float64 `json:"cpu_seconds"`
	Err     string  `json:"err,omitempty"`
}

var maxBusy = flag.Float64("maxbusy", 0, "share of a core the emulator may use (0: no limit)")

func main() {
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: guest setup|replay|spin|alloc|escape ...")
		os.Exit(2)
	}
	var machines []*dos.Machine
	started := func(m *dos.Machine) {
		m.MaxBusy = *maxBusy
		machines = append(machines, m)
	}
	start := time.Now()
	var err error
	switch args[0] {
	case "setup":
		err = setup(args[1], started)
	case "replay":
		err = replayFile(args[1], args[2], started)
	case "spin":
		secs := 0.0
		if len(args) > 2 {
			secs, _ = strconv.ParseFloat(args[2], 64)
		}
		err = spin(args[1], secs, started)
	case "alloc":
		alloc()
	case "escape":
		escape()
		return
	}
	r := result{Mode: args[0], Seconds: time.Since(start).Seconds()}
	for _, m := range machines {
		r.Cycles += m.CPU.Cycles
		r.CPU += m.CPUTime().Seconds()
	}
	r.MIPS = float64(r.Cycles) / r.Seconds / 1e6
	if err != nil {
		r.Err = err.Error()
	}
	json.NewEncoder(os.Stdout).Encode(r)
}

func setup(dir string, started func(*dos.Machine)) error {
	v, _ := game.Lookup("1.03d")
	dirs := game.Dirs{Data: dir}
	if err := dirs.Install(v, func(string) {}); err != nil {
		return err
	}
	s := &game.Session{Version: v, GameDir: dirs.GameDir(v), Caller: game.Caller{Name: "Spike", Node: 1},
		Out: io.Discard, In: dos.NewInput(), Started: started}
	return s.Prepare(func(string) {})
}

func replayFile(file, dir string, started func(*dos.Machine)) error {
	r, err := replay.Open(file)
	if err != nil {
		return err
	}
	defer r.Close()
	s := &game.Session{GameDir: dir, Started: started}
	return game.Replay(s, r, game.ReplayOptions{})
}

// spin runs a program that never waits for anything; with secs > 0 it
// is stopped after that long, as a watchdog would.
func spin(dir string, secs float64, started func(*dos.Machine)) error {
	if err := os.WriteFile(filepath.Join(dir, "SPIN.COM"), []byte{0xEB, 0xFE}, 0o644); err != nil {
		return err
	}
	m := dos.New(dir, dos.Console{Out: io.Discard, In: dos.NewInput()})
	if err := m.Load(`C:\SPIN.COM`, "", nil); err != nil {
		return err
	}
	started(m)
	if secs > 0 {
		time.AfterFunc(time.Duration(secs*float64(time.Second)), m.Stop)
	}
	if err := m.Run(); !errors.Is(err, dos.ErrStopped) {
		return err
	}
	return nil
}

// alloc grows the heap 16 MB at a time, touching every page.
func alloc() {
	var keep [][]byte
	for i := 1; ; i++ {
		b := make([]byte, 16<<20)
		for j := range b {
			if j%4096 == 0 {
				b[j] = 1
			}
		}
		keep = append(keep, b)
		fmt.Fprintf(os.Stderr, "allocated %d MB\n", i*16)
	}
}

func escape() {
	for _, p := range []string{"/etc/passwd", "../../../../etc/passwd", "/proc/self/environ"} {
		_, err := os.ReadFile(p)
		fmt.Printf("read %s: err=%v\n", p, err)
	}
}
