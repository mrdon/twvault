package cpu

// Validates 386 mode against the SingleStepTests 80386 real-mode suite
// (https://github.com/SingleStepTests/80386, v1_ex_real_mode). Set
// SST386_DIR to a directory holding the *.MOO.gz files; SST_ONLY filters by
// file name prefix as for the 8088 suite.

import (
	"compress/gzip"
	"encoding/binary"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// moo register order (RG32 bitmask)
const (
	mooCR0 = iota
	mooCR3
	mooEAX
	mooEBX
	mooECX
	mooEDX
	mooESI
	mooEDI
	mooEBP
	mooESP
	mooCS
	mooDS
	mooES
	mooFS
	mooGS
	mooSS
	mooEIP
	mooEFLAGS
	mooNumRegs = 20
)

var mooGPR = map[int]int{mooEAX: AX, mooEBX: BX, mooECX: CX, mooEDX: DX, mooESI: SI, mooEDI: DI, mooEBP: BP, mooESP: SP}
var mooSeg = map[int]int{mooCS: CS, mooDS: DS, mooES: ES, mooFS: FS, mooGS: GS, mooSS: SS}

type mooRegs struct {
	present uint32
	v       [mooNumRegs]uint32
}

type mooState struct {
	regs mooRegs
	mask mooRegs
	ram  [][2]uint32
}

type mooTest struct {
	name    string
	bytes   []byte
	init    mooState
	final   mooState
	excp    int // -1 if none
	flagsAt uint32
	hash    string
}

type chunk struct {
	id   string
	data []byte
}

func readChunks(b []byte) []chunk {
	var out []chunk
	for len(b) >= 8 {
		n := binary.LittleEndian.Uint32(b[4:8])
		if int(n) > len(b)-8 {
			break
		}
		out = append(out, chunk{string(b[:4]), b[8 : 8+n]})
		b = b[8+n:]
	}
	return out
}

func parseRegs32(b []byte) mooRegs {
	var r mooRegs
	r.present = binary.LittleEndian.Uint32(b)
	p := 4
	for i := 0; i < mooNumRegs; i++ {
		if r.present&(1<<i) != 0 {
			r.v[i] = binary.LittleEndian.Uint32(b[p:])
			p += 4
		}
	}
	return r
}

func parseState(b []byte) mooState {
	var s mooState
	for _, ch := range readChunks(b) {
		switch ch.id {
		case "RG32":
			s.regs = parseRegs32(ch.data)
		case "RM32":
			s.mask = parseRegs32(ch.data)
		case "RAM ":
			n := binary.LittleEndian.Uint32(ch.data)
			for i := uint32(0); i < n; i++ {
				e := ch.data[4+5*i:]
				s.ram = append(s.ram, [2]uint32{binary.LittleEndian.Uint32(e), uint32(e[4])})
			}
		}
	}
	return s
}

func parseMOO(b []byte) (tests []mooTest, mask mooRegs) {
	for _, ch := range readChunks(b) {
		switch ch.id {
		case "RM32":
			mask = parseRegs32(ch.data)
		case "TEST":
			t := mooTest{excp: -1}
			for _, sc := range readChunks(ch.data[4:]) {
				switch sc.id {
				case "NAME":
					t.name = string(sc.data[4:])
				case "BYTS":
					t.bytes = sc.data[4:]
				case "INIT":
					t.init = parseState(sc.data)
				case "FINA":
					t.final = parseState(sc.data)
				case "HASH":
					t.hash = hex.EncodeToString(sc.data)
				case "EXCP":
					t.excp = int(sc.data[0])
					t.flagsAt = binary.LittleEndian.Uint32(sc.data[1:])
				}
			}
			tests = append(tests, t)
		}
	}
	return tests, mask
}

func TestSingleStep386(t *testing.T) {
	dir := os.Getenv("SST386_DIR")
	if dir == "" {
		t.Skip("SST386_DIR not set")
	}
	umask, revoked := load386Meta(t, dir)
	files, _ := filepath.Glob(filepath.Join(dir, "*.MOO.gz"))
	sort.Strings(files)
	only := os.Getenv("SST_ONLY")
	for _, f := range files {
		key := strings.TrimSuffix(filepath.Base(f), ".MOO.gz")
		if only != "" && !matchesAny(key, strings.Split(only, ",")) {
			continue
		}
		if skip386File(key) {
			continue
		}
		fm := uint16(0xFFFF)
		if m, ok := umask[baseOpKey(key)]; ok {
			fm = m
		}
		t.Run(key, func(t *testing.T) { run386File(t, f, fm, revoked) })
	}
}

// baseOpKey strips 66/67 prefixes from a file key ("6766C1.4" -> "C1.4").
func baseOpKey(key string) string {
	for strings.HasPrefix(key, "66") || strings.HasPrefix(key, "67") {
		key = key[2:]
	}
	return key
}

// load386Meta reads the undefined-flags masks from 80386.csv and the
// revocation list, both optional.
func load386Meta(t *testing.T, dir string) (map[string]uint16, map[string]bool) {
	umask := map[string]uint16{}
	revoked := map[string]bool{}
	if f, err := os.Open(filepath.Join(dir, "80386.csv")); err == nil {
		defer f.Close()
		rows, err := csv.NewReader(f).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		col := map[string]int{}
		for i, h := range rows[0] {
			col[h] = i
		}
		for _, r := range rows[1:] {
			key := r[col["op"]]
			if r[col["g"]] != "" {
				key += "." + r[col["ex"]]
			}
			if v, err := strconv.ParseUint(strings.TrimPrefix(r[col["f_umask"]], "0x"), 16, 16); err == nil {
				umask[key] = uint16(v)
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "revocation_list.txt")); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
				revoked[strings.ToLower(l)] = true
			}
		}
	}
	return umask, revoked
}

// skip386File excludes instructions outside the supported real-mode
// subset: HLT (the test terminator), protected-mode system instructions,
// 486+ opcodes, and FPU escapes (no 387 in the test rig).
func skip386File(key string) bool {
	op := key
	for strings.HasPrefix(op, "66") || strings.HasPrefix(op, "67") {
		op = op[2:]
	}
	base, _, _ := strings.Cut(op, ".")
	switch {
	case base == "F4", base == "F1", base == "0F06", base == "0F00", base == "0F01" && !strings.HasSuffix(op, ".4") && !strings.HasSuffix(op, ".6"):
		return true
	case strings.HasPrefix(base, "0F2"), strings.HasPrefix(base, "0F3"):
		return true
	case len(base) == 2 && base >= "D8" && base <= "DF":
		return true
	}
	return false
}

func run386File(t *testing.T, path string, flagsMask uint16, revoked map[string]bool) {
	fh, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer fh.Close()
	gz, err := gzip.NewReader(fh)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	tests, mask := parseMOO(b)
	failures, ran := 0, 0
	for _, tc := range tests {
		if revoked[tc.hash] {
			continue
		}
		msg, ok := run386Case(tc, mask, flagsMask)
		if !ok {
			continue
		}
		ran++
		if msg != "" {
			failures++
			if failures <= 3 {
				t.Errorf("%s (bytes % X): %s", tc.name, tc.bytes, msg)
			}
		}
	}
	if failures > 0 {
		t.Errorf("%d/%d failed", failures, ran)
	}
	if ran == 0 {
		t.Logf("no applicable tests in %d", len(tests))
	}
}

// undefined386 reports tests of architecturally undefined results we don't
// model: shifts of 8/16-bit operands by more than their width, AAM 0
// (divide error with odd flags), divide exceptions, port reads, and a few
// inconsistent captures.
func undefined386(tc mooTest) bool {
	b := tc.bytes
	op32 := false
	i := 0
	for i < len(b) {
		switch b[i] {
		case 0x26, 0x2E, 0x36, 0x3E, 0x64, 0x65, 0x67, 0xF0, 0xF2, 0xF3:
		case 0x66:
			op32 = true
		default:
			goto done
		}
		i++
	}
done:
	if i+2 >= len(b) {
		return false
	}
	cl := tc.init.regs.v[mooECX] & 31
	switch op := b[i]; {
	case op == 0xD2:
		return cl > 8
	case op == 0xD3:
		return !op32 && cl > 16
	case op == 0xD4:
		return b[i+1] == 0
	case op == 0xE4 || op == 0xE5 || op == 0xEC || op == 0xED || op == 0x6C || op == 0x6D:
		return true // port reads return whatever the test rig's bus held
	case op == 0x62 && tc.excp == 5, op == 0x9A && op32:
		// single inconsistent captures (identical initial state reused
		// across files)
		return true
	case op == 0xF6 && (b[i+1]>>3)&7 == 7 && tc.excp < 0 && tc.final.regs.v[mooEAX]&0xFF == 0x80:
		// undocumented: some overflowing byte IDIVs return AL=80h
		// instead of raising #DE
		return true
	case op == 0xF6 || op == 0xF7:
		// a few divide-overflow captures are inconsistent (CS changes with
		// no exception recorded); #DE is covered by the 8088 suite
		return tc.final.regs.present&(1<<mooCS) != 0
	}
	return false
}

func (c *CPU) moo(i int) uint32 {
	if g, ok := mooGPR[i]; ok {
		return c.Reg32(g)
	}
	if s, ok := mooSeg[i]; ok {
		return uint32(c.S[s])
	}
	switch i {
	case mooCR0:
		return c.CR0
	case mooEIP:
		return uint32(c.IP)
	case mooEFLAGS:
		return uint32(c.Flags)
	}
	return 0
}

// run386Case runs one test; ok is false when the test was skipped.
func run386Case(tc mooTest, fileMask mooRegs, flagsMask uint16) (msg string, ok bool) {
	// Skip exceptions we model as host faults (#UD, #GP, #SS, ...), and
	// tests touching memory above 1MB (A20 is disabled here).
	if tc.excp >= 0 && tc.excp != 0 && tc.excp != 3 && tc.excp != 4 && tc.excp != 5 {
		return "", false
	}
	for _, kv := range append(tc.init.ram, tc.final.ram...) {
		if kv[0] >= 0x100000 {
			return "", false
		}
	}
	// Every instruction changes EIP; a capture with no final registers is
	// broken.
	if undefined386(tc) || tc.final.regs.present == 0 {
		return "", false
	}
	c := New(nullBus{})
	c.Enable386(false)
	in := tc.init.regs
	for i := 0; i < mooNumRegs; i++ {
		v := in.v[i]
		if g, ok := mooGPR[i]; ok {
			c.SetReg32(g, v)
		} else if s, ok := mooSeg[i]; ok {
			c.S[s] = uint16(v)
		}
	}
	c.CR0 = in.v[mooCR0]
	c.IP = uint16(in.v[mooEIP])
	c.Flags = uint16(in.v[mooEFLAGS])
	for _, kv := range tc.init.ram {
		c.Mem[kv[0]] = byte(kv[1])
	}
	if err := c.Step(); err != nil {
		return err.Error(), true
	}
	c.IP++ // the HLT that terminates every test
	want := tc.init.regs
	for i := 0; i < mooNumRegs; i++ {
		if tc.final.regs.present&(1<<i) != 0 {
			want.v[i] = tc.final.regs.v[i]
		}
	}
	var diffs []string
	for i := 0; i < mooNumRegs; i++ {
		if i == mooCR3 || i >= 18 {
			continue
		}
		m := uint32(0xFFFFFFFF)
		if fileMask.present&(1<<i) != 0 {
			m &= fileMask.v[i]
		}
		if tc.final.mask.present&(1<<i) != 0 {
			m &= tc.final.mask.v[i]
		}
		if _, seg := mooSeg[i]; seg || i == mooEIP {
			m &= 0xFFFF
		}
		if i == mooEFLAGS {
			m &= uint32(flagsMask)
		}
		if got, exp := c.moo(i)&m, want.v[i]&m; got != exp {
			diffs = append(diffs, fmt.Sprintf("r%d=%08X want %08X", i, got, exp))
		}
	}
	for _, kv := range tc.final.ram {
		if tc.excp >= 0 && (kv[0] == tc.flagsAt || kv[0] == tc.flagsAt+1) {
			continue
		}
		if uint32(c.Mem[kv[0]]) != kv[1] {
			diffs = append(diffs, fmt.Sprintf("mem[%05X]=%02X want %02X", kv[0], c.Mem[kv[0]], kv[1]))
		}
	}
	sort.Strings(diffs)
	if len(diffs) > 0 {
		diffs = append(diffs, fmt.Sprintf("[excp=%d init eax=%08X ecx=%08X edx=%08X flags=%04X]", tc.excp,
			in.v[mooEAX], in.v[mooECX], in.v[mooEDX], in.v[mooEFLAGS]))
	}
	return strings.Join(diffs, " "), true
}
