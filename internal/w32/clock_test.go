package w32

import (
	"testing"
	"time"
)

// GetLocalTime and GetSystemTime read the game's calendar (SetClock), not
// the host's: NextDay moves a Win32 game on a day as it does a DOS one.
func TestDateAPIsReadGameClock(t *testing.T) {
	m := NewMachine(nil)
	want := time.Now().AddDate(0, 0, 3)
	m.SetClock(want)
	const p = 0x2000
	m.CPU.Map(p, 0x1000)
	readDate := func(api string) (y, mo, d int) {
		m.APIs["kernel32.dll!"+api].F(m, []uint32{p})
		return int(m.CPU.R16(p)), int(m.CPU.R16(p + 2)), int(m.CPU.R16(p + 6))
	}
	if y, mo, d := readDate("GetLocalTime"); y != want.Year() || mo != int(want.Month()) || d != want.Day() {
		t.Fatalf("GetLocalTime = %d-%d-%d, want %s", y, mo, d, want.Format("2006-1-2"))
	}
	u := want.UTC()
	if y, mo, d := readDate("GetSystemTime"); y != u.Year() || mo != int(u.Month()) || d != u.Day() {
		t.Fatalf("GetSystemTime = %d-%d-%d, want %s", y, mo, d, u.Format("2006-1-2"))
	}
}
