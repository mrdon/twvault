// Command twprobe is a development tool: it runs one DOS program headless
// with scripted keystrokes and dumps what it wrote via DOS and to the
// emulated screen.
//
//	twprobe -dir ~/.local/share/tw/1.03d -exe BIGBANG.EXE -tail " -LOCL" -keys 'Y\r' -secs 5
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
)

type lockedBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func main() {
	dir := flag.String("dir", ".", "host directory mapped to C:")
	exe := flag.String("exe", "TW2002.EXE", "program to run")
	tail := flag.String("tail", ` -DOOR \NOCOM`, "command tail")
	path := flag.String("path", `C:\NODE1`, "PATH variable")
	keys := flag.String("keys", "", `keystrokes (Go escapes, e.g. 'Y\r'); "|" pauses 1s`)
	secs := flag.Float64("secs", 5, "seconds to run before dumping")
	logPath := flag.String("log", "", "debug log file")
	trace := flag.Bool("trace", false, "log every interrupt")
	video := flag.Bool("forward-video", false, "forward BIOS video output as ANSI")
	plain := flag.Bool("plain", false, "print output as text with ANSI escapes stripped")
	serial := flag.Bool("serial", false, "attach the console to an emulated COM1")
	script := flag.String("script", "", `keystrokes (Go escapes) typed one at a time as the program waits for input`)
	snap := flag.Bool("snap", false, "print the screen to stderr whenever it changes (checked each second)")
	batch := flag.Bool("batch", false, "no idle throttling (unattended sysop utility)")
	i386 := flag.Bool("386", false, "emulate an 80386 with an 80387 coprocessor")
	fossil := flag.Bool("fossil", false, "attach the console to a FOSSIL driver on COM1 (implies -serial)")
	doorsys := flag.String("doorsys", "", "write C:\\NODE1\\DOOR.SYS for this player name first")
	flag.Parse()
	if err := log.Init(*logPath, slog.LevelDebug); err != nil {
		fatal(err)
	}

	if *doorsys != "" {
		node := filepath.Join(*dir, "NODE1")
		if err := os.MkdirAll(node, 0o755); err != nil {
			fatal(err)
		}
		if err := game.WriteDoorSys(node, game.Caller{Name: *doorsys, Node: 1, Minutes: 120}); err != nil {
			fatal(err)
		}
	}
	out := &lockedBuf{}
	in := dos.NewInput()
	m := dos.New(*dir, dos.Console{Out: out, In: in})
	if *i386 {
		m.Enable386()
	}
	m.SetBatch(*batch)
	if *script != "" {
		k, err := strconv.Unquote(`"` + strings.ReplaceAll(*script, `"`, `\"`) + `"`)
		if err != nil {
			fatal(fmt.Errorf("bad -script: %w", err))
		}
		m.TypeWhenIdle(k)
	}
	m.TraceInts = *trace
	switch {
	case *fossil:
		m.AttachFossil()
	case *serial:
		m.AttachSerial()
	}
	if *video {
		m.SetVideoMode(dos.VideoForward)
	}
	env := []string{`COMSPEC=C:\COMMAND.COM`, "PATH=" + *path}
	if err := m.Load(`C:\`+*exe, *tail, env); err != nil {
		fatal(err)
	}
	if *snap {
		go snapshots(m, time.Now())
	}
	done := make(chan error, 1)
	go func() { done <- m.Run() }()
	go feed(in, *keys)

	var runErr error
	select {
	case runErr = <-done:
	case <-time.After(time.Duration(*secs * float64(time.Second))):
		runErr = errors.New("still running (timed out)")
	}
	out.mu.Lock()
	if *plain {
		fmt.Printf("=== output (%d bytes, escapes stripped) ===\n%s\n", out.b.Len(), stripANSI(out.b.Bytes()))
	} else {
		fmt.Printf("=== DOS output (%d bytes) ===\n%s\n", out.b.Len(), strconv.Quote(out.b.String()))
	}
	out.mu.Unlock()
	fmt.Println("=== screen ===")
	for _, row := range m.Screen() {
		fmt.Println("|" + row)
	}
	fmt.Printf("=== result: %v (instructions: %d)\n", runErr, m.CPU.Cycles)
}

// snapshots prints the emulated screen whenever it changes. It reads the
// screen while the program runs, so a snapshot may be mid-update.
func snapshots(m *dos.Machine, start time.Time) {
	last := ""
	for range time.Tick(time.Second) {
		rows := m.Screen()
		cur := strings.Join(rows, "\n")
		if cur == last {
			continue
		}
		last = cur
		fmt.Fprintf(os.Stderr, "--- screen at %.0fs ---\n", time.Since(start).Seconds())
		for _, r := range rows {
			if strings.TrimSpace(r) != "" {
				fmt.Fprintln(os.Stderr, "|"+r)
			}
		}
	}
}

func feed(in *dos.Input, keys string) {
	s, err := strconv.Unquote(`"` + strings.ReplaceAll(keys, `"`, `\"`) + `"`)
	if err != nil {
		fatal(fmt.Errorf("bad -keys: %w", err))
	}
	time.Sleep(500 * time.Millisecond)
	for _, part := range strings.Split(s, "|") {
		in.Write([]byte(part))
		time.Sleep(time.Second)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "twprobe:", err)
	os.Exit(1)
}

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// stripANSI removes escape sequences and maps CP437 high bytes to '#'.
func stripANSI(b []byte) string {
	s := ansiRE.ReplaceAll(b, nil)
	out := make([]byte, 0, len(s))
	for _, c := range s {
		switch {
		case c == '\r':
		case c >= 0x80:
			out = append(out, '#')
		default:
			out = append(out, c)
		}
	}
	return string(out)
}
