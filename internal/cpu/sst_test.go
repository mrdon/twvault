package cpu

// Validates the interpreter against the SingleStepTests 8088 suite
// (https://github.com/SingleStepTests/8088). Set SST_DIR to a directory
// holding the v2 *.json.gz files and metadata.json to run it.

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

type sstRegs map[string]int

type sstState struct {
	Regs sstRegs  `json:"regs"`
	RAM  [][2]int `json:"ram"`
}

type sstCase struct {
	Name    string   `json:"name"`
	Bytes   []int    `json:"bytes"`
	Initial sstState `json:"initial"`
	Final   sstState `json:"final"`
}

type sstOpMeta struct {
	Status    string               `json:"status"`
	FlagsMask *int                 `json:"flags-mask"`
	Reg       map[string]sstOpMeta `json:"reg"`
}

type nullBus struct{}

func (nullBus) Trap(*CPU, byte)          {}
func (nullBus) In(uint16, bool) uint16   { return 0xFFFF }
func (nullBus) Out(uint16, uint16, bool) {}

var regNames = map[string]func(c *CPU) *uint16{
	"ax": func(c *CPU) *uint16 { return &c.R[AX] }, "bx": func(c *CPU) *uint16 { return &c.R[BX] },
	"cx": func(c *CPU) *uint16 { return &c.R[CX] }, "dx": func(c *CPU) *uint16 { return &c.R[DX] },
	"sp": func(c *CPU) *uint16 { return &c.R[SP] }, "bp": func(c *CPU) *uint16 { return &c.R[BP] },
	"si": func(c *CPU) *uint16 { return &c.R[SI] }, "di": func(c *CPU) *uint16 { return &c.R[DI] },
	"cs": func(c *CPU) *uint16 { return &c.S[CS] }, "ds": func(c *CPU) *uint16 { return &c.S[DS] },
	"es": func(c *CPU) *uint16 { return &c.S[ES] }, "ss": func(c *CPU) *uint16 { return &c.S[SS] },
	"ip": func(c *CPU) *uint16 { return &c.IP }, "flags": func(c *CPU) *uint16 { return &c.Flags },
}

func TestSingleStep8088(t *testing.T) {
	dir := os.Getenv("SST_DIR")
	if dir == "" {
		t.Skip("SST_DIR not set")
	}
	var meta struct {
		Opcodes map[string]sstOpMeta `json:"opcodes"`
	}
	mb, err := os.ReadFile(filepath.Join(dir, "metadata.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(mb, &meta); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json.gz"))
	sort.Strings(files)
	only := os.Getenv("SST_ONLY")
	for _, f := range files {
		key := strings.TrimSuffix(filepath.Base(f), ".json.gz")
		if only != "" && !matchesAny(key, strings.Split(only, ",")) {
			continue
		}
		opKey, regKey, _ := strings.Cut(key, ".")
		m := meta.Opcodes[opKey]
		if regKey != "" {
			m = m.Reg[regKey]
		}
		if m.Status != "normal" {
			continue
		}
		mask := 0xFFFF
		if m.FlagsMask != nil {
			mask = *m.FlagsMask
		}
		t.Run(key, func(t *testing.T) { runSSTFile(t, f, uint16(mask)) })
	}
}

func runSSTFile(t *testing.T, path string, flagsMask uint16) {
	fh, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	gz, err := gzip.NewReader(fh)
	if err != nil {
		t.Fatal(err)
	}
	var cases []sstCase
	if err := json.NewDecoder(gz).Decode(&cases); err != nil {
		t.Fatal(err)
	}
	failures := 0
	for _, tc := range cases {
		if msg := runSSTCase(tc, flagsMask); msg != "" {
			failures++
			if failures <= 3 {
				t.Errorf("%s (bytes % X): %s", tc.Name, tc.Bytes, msg)
			}
		}
	}
	if failures > 0 {
		t.Errorf("%d/%d failed", failures, len(cases))
	}
}

func runSSTCase(tc sstCase, flagsMask uint16) string {
	c := New(nullBus{})
	for name, v := range tc.Initial.Regs {
		*regNames[name](c) = uint16(v)
	}
	for _, kv := range tc.Initial.RAM {
		c.Mem[kv[0]] = byte(kv[1])
	}
	if skipSST(c, tc) {
		return ""
	}
	if err := c.Step(); err != nil {
		return err.Error()
	}
	want := map[string]int{}
	for k, v := range tc.Initial.Regs {
		want[k] = v
	}
	for k, v := range tc.Final.Regs {
		want[k] = v
	}
	var diffs []string
	for name, v := range want {
		got := *regNames[name](c)
		exp := uint16(v)
		if name == "flags" {
			got &= flagsMask
			exp &= flagsMask
		}
		if got != exp {
			diffs = append(diffs, fmt.Sprintf("%s=%04X want %04X", name, got, exp))
		}
	}
	for _, kv := range tc.Final.RAM {
		if c.Mem[kv[0]] != byte(kv[1]) {
			diffs = append(diffs, fmt.Sprintf("mem[%05X]=%02X want %02X", kv[0], c.Mem[kv[0]], kv[1]))
		}
	}
	sort.Strings(diffs)
	return strings.Join(diffs, " ")
}

// skipSST skips cases whose 8088 behaviour intentionally differs from the
// 80186 behaviour we emulate.
func skipSST(c *CPU, tc sstCase) bool {
	b := tc.Bytes
	i := 0
	for i < len(b) && (b[i] == 0x26 || b[i] == 0x2E || b[i] == 0x36 || b[i] == 0x3E || b[i] == 0xF0 || b[i] == 0xF2 || b[i] == 0xF3) {
		i++
	}
	if i >= len(b) {
		return true
	}
	op := b[i]
	// 8088 quirks we don't emulate: REP+IDIV negates the quotient, and
	// PUSH SP pushes the decremented SP.
	if op == 0xF6 || op == 0xF7 {
		for _, p := range b[:i] {
			if p == 0xF2 || p == 0xF3 {
				return true
			}
		}
	}
	if op == 0xFF && i+1 < len(b) && b[i+1] == 0xF4 {
		return true
	}
	// Shift counts >= 32 are masked on 186+.
	if (op == 0xD2 || op == 0xD3) && c.reg8(1) >= 32 {
		return true
	}
	// Divide errors: 186+ pushes the faulting IP; 8088 pushes the next IP.
	if op == 0xF6 || op == 0xF7 || op == 0xD4 {
		if v, ok := tc.Final.Regs["cs"]; ok && uint16(v) != c.S[CS] {
			return true
		}
		if v, ok := tc.Final.Regs["ip"]; ok && int(v) != tc.Initial.Regs["ip"]+len(b) {
			return true
		}
	}
	return false
}

func matchesAny(key string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}
