package dos

import (
	"os"
	"path/filepath"
	"strings"
)

// FS maps the DOS C: drive onto a host directory with case-insensitive
// 8.3 name lookup. New files are created with upper-case names.
type FS struct {
	Root string
	cwd  string // DOS path relative to root, no leading backslash, upper case
}

func NewFS(root string) *FS { return &FS{Root: root} }

// Device names that never refer to files.
var deviceNames = map[string]bool{"CON": true, "NUL": true, "AUX": true, "PRN": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "LPT1": true, "LPT2": true, "CLOCK$": true}

// deviceName returns the device a DOS path refers to, or "".
func deviceName(dosPath string) string {
	base := dosPath
	if i := strings.LastIndexAny(base, `\/:`); i >= 0 {
		base = base[i+1:]
	}
	base = strings.ToUpper(base)
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	if deviceNames[base] {
		return base
	}
	return ""
}

// normalize converts a DOS path into components relative to the root.
func (f *FS) normalize(dosPath string) []string {
	p := strings.ReplaceAll(dosPath, "/", `\`)
	if len(p) >= 2 && p[1] == ':' {
		p = p[2:]
	}
	var parts []string
	if !strings.HasPrefix(p, `\`) && f.cwd != "" {
		parts = strings.Split(f.cwd, `\`)
	}
	for _, s := range strings.Split(p, `\`) {
		// Trim before matching "..": ".. " is ".." to DOS too, and
		// kept as a name it would climb out of the root on the host.
		switch s = trimName(s); s {
		case "", ".":
		case "..":
			if len(parts) > 0 {
				parts = parts[:len(parts)-1]
			}
		default:
			parts = append(parts, strings.ToUpper(s))
		}
	}
	return parts
}

// trimName drops the trailing spaces of a name and of its extension: DOS
// keeps 8.3 names space-padded, so "FILE.TWH " and "FILE    .TWH" are
// FILE.TWH (programs such as TWHELP pass names from fixed-width fields).
func trimName(s string) string {
	base, ext, dot := strings.Cut(s, ".")
	base = strings.TrimRight(base, " ")
	if !dot {
		return base
	}
	return base + "." + strings.TrimRight(ext, " ")
}

// Resolve maps a DOS path to a host path. Existing components are matched
// case-insensitively; missing ones keep their upper-case DOS spelling.
func (f *FS) Resolve(dosPath string) string {
	host := f.Root
	for _, part := range f.normalize(dosPath) {
		host = filepath.Join(host, matchName(host, part))
	}
	return host
}

func matchName(dir, name string) string {
	if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
		return name
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return name
	}
	for _, e := range entries {
		if strings.EqualFold(e.Name(), name) {
			return e.Name()
		}
	}
	return name
}

// Chdir changes the DOS current directory.
func (f *FS) Chdir(dosPath string) bool {
	parts := f.normalize(dosPath)
	st, err := os.Stat(f.Resolve(`\` + strings.Join(parts, `\`)))
	if err != nil || !st.IsDir() {
		return false
	}
	f.cwd = strings.Join(parts, `\`)
	return true
}

// Cwd returns the current directory without drive or leading backslash.
func (f *FS) Cwd() string { return f.cwd }

// dosName converts a host file name to an upper-case 8.3 name, or "" if
// it can't be represented.
func dosName(host string) string {
	n := strings.ToUpper(host)
	base, ext, _ := strings.Cut(n, ".")
	if len(base) == 0 || len(base) > 8 || len(ext) > 3 || strings.Contains(ext, ".") {
		if n == "." || n == ".." {
			return n
		}
		return ""
	}
	return n
}

// matchPattern reports whether an 8.3 name matches a DOS wildcard pattern.
func matchPattern(pattern, name string) bool {
	pb, pe, _ := strings.Cut(strings.ToUpper(pattern), ".")
	nb, ne, _ := strings.Cut(name, ".")
	if !strings.Contains(pattern, ".") {
		pe = ""
		if pb == "*" {
			pe = "*"
		}
	}
	return matchField(pb, nb, 8) && matchField(pe, ne, 3)
}

func matchField(p, n string, width int) bool {
	pad := func(s string) string {
		if i := strings.IndexByte(s, '*'); i >= 0 {
			s = s[:i] + strings.Repeat("?", width)
		}
		for len(s) < width {
			s += " "
		}
		return s[:width]
	}
	pp, np := pad(p), pad(n)
	for i := 0; i < width; i++ {
		if pp[i] != '?' && pp[i] != np[i] {
			return false
		}
	}
	return true
}
