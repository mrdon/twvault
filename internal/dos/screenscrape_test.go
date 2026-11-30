package dos

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/cpu"
)

func TestScreenScrapeSendsDirectVideoWrites(t *testing.T) {
	m, out := newConsoleMachine(t)
	m.EnableScreenScrape()
	m.scrapeFlush()
	if got := out.String(); !strings.HasPrefix(got, "\x1b[1;25r\x1b[0m\x1b[2J\x1b[H") {
		t.Fatalf("first flush = %q, want a scroll region and a clear screen", got)
	}
	out.Reset()

	// Program pokes "Hi" at row 2 col 10 in bright white, sets the cursor.
	m.setCell(2, 10, 'H', 0x0F)
	m.setCell(2, 11, 'i', 0x0F)
	m.setCursor(3, 0)
	m.scrapeFlush()
	if got, want := out.String(), "\x1b[3;11H"+sgr(0x0F)+"Hi\r\n"; got != want {
		t.Fatalf("diff = %q, want %q", got, want)
	}
	out.Reset()
	m.scrapeFlush()
	if out.Len() != 0 {
		t.Fatalf("unchanged screen sent %q", out.String())
	}
}

func TestScreenScrapeMirrorsScroll(t *testing.T) {
	m, out := newConsoleMachine(t)
	m.EnableScreenScrape()
	for r := 0; r < scrRows; r++ {
		m.setCell(r, 0, byte('A'+r), defAttr)
	}
	m.scrapeFlush()
	out.Reset()
	m.scrollRect(true, 1, 0, 0, scrRows-1, scrCols-1, defAttr)
	m.setCursor(24, 0)
	m.scrapeFlush()
	if got := out.String(); got != "\x1b[25;1H\n" {
		t.Fatalf("scroll = %q, want one line feed at the bottom", got)
	}
}

func TestScreenScrapeConsoleOutputNotDuplicated(t *testing.T) {
	m, out := newConsoleMachine(t)
	m.EnableScreenScrape()
	m.consoleWrite([]byte("ok"))
	if out.Len() != 0 {
		t.Fatalf("console output sent directly: %q", out.String())
	}
	m.scrapeFlush()
	if got := out.String(); !strings.Contains(got, "ok") {
		t.Fatalf("flush = %q, want the console text", got)
	}
}

func TestExecShellType(t *testing.T) {
	m, out := newConsoleMachine(t)
	root := m.FS.Root
	if err := os.WriteFile(filepath.Join(root, "ART.ANS"), []byte("hello\x1a junk"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := m.CPU
	const seg = 0x2000
	m.writeBytes(seg, 0, []byte("C:\\COMMAND.COM\x00"))
	tail := " /C type art.ans\r"
	m.writeBytes(seg, 0x100, append([]byte{byte(len(tail) - 1)}, tail...))
	c.Write16(seg, 0x200+2, 0x100) // param block: tail offset, segment
	c.Write16(seg, 0x200+4, seg)
	c.S[cpu.DS], c.R[cpu.DX] = seg, 0
	c.S[cpu.ES], c.R[cpu.BX] = seg, 0x200
	c.R[cpu.AX] = 0x4B00
	m.int21()
	if c.Flags&cpu.FlagCF != 0 {
		t.Fatalf("exec failed, AX=%04X", c.R[cpu.AX])
	}
	if out.String() != "hello" {
		t.Fatalf("output = %q", out.String())
	}
}
