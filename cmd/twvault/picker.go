package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/mrdon/twvault/internal/game"
)

// errQuit means the player backed out of the picker.
var errQuit = errors.New("quit")

const lastChoiceFile = "last-version"

// pickerRow is either a game heading or a selectable version.
type pickerRow struct {
	heading string
	version *game.Version
}

func pickerRows(vs []game.Version) []pickerRow {
	var rows []pickerRow
	last := ""
	for i := range vs {
		if g := vs[i].Game(); g != last {
			rows = append(rows, pickerRow{heading: g})
			last = g
		}
		rows = append(rows, pickerRow{version: &vs[i]})
	}
	return rows
}

// pick shows a full-screen version menu on the terminal and returns the
// chosen version. The last choice is remembered under dataDir.
func pick(dataDir string, dirs game.Dirs) (game.Version, error) {
	vs := game.All()
	rows := pickerRows(vs)
	sel := firstSelectable(rows, 0, 1)
	if b, err := os.ReadFile(filepath.Join(dataDir, lastChoiceFile)); err == nil {
		want := strings.TrimSpace(string(b))
		for i, r := range rows {
			if r.version != nil && r.version.ID == want {
				sel = i
			}
		}
	}

	fd := int(os.Stdin.Fd())
	old, err := term.MakeRaw(fd)
	if err != nil {
		return game.Version{}, err
	}
	defer term.Restore(fd, old)
	os.Stdout.WriteString("\x1b[?25l")       // hide cursor
	defer os.Stdout.WriteString("\x1b[?25h") // show cursor

	buf := make([]byte, 16)
	for {
		drawPicker(rows, sel, dirs)
		n, err := os.Stdin.Read(buf)
		if err != nil {
			return game.Version{}, err
		}
		switch key := string(buf[:n]); key {
		case "\x1b[A", "k":
			sel = firstSelectable(rows, sel-1, -1)
		case "\x1b[B", "j":
			sel = firstSelectable(rows, sel+1, 1)
		case "\r", "\n":
			v := *rows[sel].version
			os.MkdirAll(dataDir, 0o755)
			os.WriteFile(filepath.Join(dataDir, lastChoiceFile), []byte(v.ID+"\n"), 0o644)
			os.Stdout.WriteString("\x1b[2J\x1b[H")
			return v, nil
		case "q", "\x1b", "\x03":
			os.Stdout.WriteString("\x1b[2J\x1b[H")
			return game.Version{}, errQuit
		}
	}
}

// firstSelectable finds the nearest version row from i in direction dir,
// staying put at the ends.
func firstSelectable(rows []pickerRow, i, dir int) int {
	for j := i; j >= 0 && j < len(rows); j += dir {
		if rows[j].version != nil {
			return j
		}
	}
	for j := i - dir; j >= 0 && j < len(rows); j -= dir {
		if rows[j].version != nil {
			return j
		}
	}
	return 0
}

func drawPicker(rows []pickerRow, sel int, dirs game.Dirs) {
	var b strings.Builder
	b.WriteString("\x1b[2J\x1b[H")
	b.WriteString("\x1b[1;36m  Pick a game\x1b[0m   \x1b[90m↑/↓ move · Enter play · q quit · * installed\x1b[0m\r\n\r\n")
	width, height, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || height < 5 {
		width, height = 80, 25
	}
	labelW := 0
	for _, r := range rows {
		if r.version != nil {
			labelW = max(labelW, len([]rune(r.version.Label())))
		}
	}
	// Scroll so the selection stays visible.
	visible := height - 4
	start := 0
	if sel >= visible {
		start = sel - visible + 1
	}
	for i := start; i < len(rows) && i < start+visible; i++ {
		r := rows[i]
		if r.version == nil {
			fmt.Fprintf(&b, "\x1b[1;33m  %s\x1b[0m\r\n", truncate(r.heading, width-3))
			continue
		}
		v := r.version
		year := "    "
		if v.Year > 0 {
			year = fmt.Sprint(v.Year)
		}
		// A short marker rather than a trailing "(installed)", which long
		// author names would push past 80 columns.
		mark := " "
		if dirs.Installed(*v) {
			mark = "*"
		}
		line := fmt.Sprintf("%s%-*s  %s  %s", mark, labelW, v.Label(), year, v.Author)
		line = truncate(line, width-6)
		if i == sel {
			fmt.Fprintf(&b, "  \x1b[30;46m ▸ %s \x1b[0m\r\n", line)
		} else {
			fmt.Fprintf(&b, "     %s\r\n", line)
		}
	}
	os.Stdout.WriteString(b.String())
}

// truncate cuts s to at most n runes, marking the cut with "…".
func truncate(s string, n int) string {
	r := []rune(s)
	if n < 1 {
		return ""
	}
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
