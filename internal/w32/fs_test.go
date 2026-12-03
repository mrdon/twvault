package w32

import (
	"path/filepath"
	"testing"
)

// hostPath must keep every guest path inside the game directory.
func TestHostPathStaysInRoot(t *testing.T) {
	root := t.TempDir()
	m := &Machine{Root: root, cwd: winRoot}
	for _, tc := range []struct {
		in   string
		want string // "" means rejected
	}{
		{`C:\TWGS\GAME`, root},
		{`C:\TWGS\GAME\TWDATA.DAT`, filepath.Join(root, "TWDATA.DAT")},
		{`C:\TWGS\GAME\SUB\..\X`, filepath.Join(root, "X")},
		{`TWDATA.DAT`, filepath.Join(root, "TWDATA.DAT")},
		{`C:\TWGS\GAME\..\..\etc\passwd`, ""},
		{`..\x`, ""},
		{`C:\TWGS\GAMEX\x`, ""},
		{`C:\TWGS\GAME\a/../../x`, ""},
		{`D:\x`, ""},
	} {
		got, ok := m.hostPath(tc.in)
		if tc.want == "" {
			if ok {
				t.Errorf("hostPath(%q) = %q, want rejected", tc.in, got)
			}
			continue
		}
		if !ok || got != tc.want {
			t.Errorf("hostPath(%q) = %q, %v; want %q", tc.in, got, ok, tc.want)
		}
	}
}
