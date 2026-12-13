package fixes

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// PortRegen is how fast a game's ports regrow: Percent of a port's
// capacity a day, for at most Days days since it was last docked at.
// 1.03d keeps neither in its data; both are constants in TW2002.OVR
// (docs/tw103d-edits.md, "Port regeneration"), so a game that changes
// them gets its own patched copy, as with the fixes.
type PortRegen struct{ Percent, Days int }

// StockPortRegen is 1.03d as shipped: 5% a day, up to 10 days.
var StockPortRegen = PortRegen{Percent: 5, Days: 10}

// The ranges the patch takes. 0% is a Real zero, which the multiply
// returns at once: ports never regrow. Days is compared as a Real, so
// any whole number works; past 20 it only matters below 5% a day.
const (
	MaxPortRegenPercent = 100
	MaxPortRegenDays    = 100
)

// Check reports a value out of range.
func (r PortRegen) Check() error {
	if r.Percent < 0 || r.Percent > MaxPortRegenPercent {
		return fmt.Errorf("port regeneration must be from 0 to %d percent", MaxPortRegenPercent)
	}
	if r.Days < 1 || r.Days > MaxPortRegenDays {
		return fmt.Errorf("port regeneration days must be from 1 to %d", MaxPortRegenDays)
	}
	return nil
}

// The regrowth routine (TW2002.OVR 0x4B752) works out d, the days since
// the port's stamp, stores it at [bp-16h] (and a copy at ds:3DD2), then
// at ovrRegrow: "if d < 0 skip; if d > 10.0 then d := 10.0". Its loop
// then adds productivity * d * 0.5 to each product. The 0.5 sits between
// two far calls in 7 bytes, too few to load an arbitrary Real (9), so
// the patch changes d instead: d := min(d, Days) * (Percent / 5), and
// the loop's 0.5 makes that Percent/10 of productivity a day.
//
// The stock block reloads d into DX:BX:AX twice though it is already
// there, which frees the room. The new block tests d's sign inline,
// which frees the first of its two Real compares (System unit
// 0DD8:3CB2) for the cap; the second becomes the Real multiply
// (0DD8:3CA2) by changing only its offset word. The overlay's fixups
// are the calls' segment words, which keep their places and values.
// Both far calls stay where they were, and the block is the same 84
// bytes, ending at the loop's start (0x4B9D8).
const ovrRegrow = 0x4B984

var regrowStock = hexb("8b46ea 8b5eec 8b56ee a3d23d 891ed43d 8916d63d 8b46ea 8b5eec 8b56ee" +
	"31c9 31f6 31ff 9ab23cd80d 7303 e94d01 8b46ea 8b5eec 8b56ee b98400 31f6 bf0020" +
	"9ab23cd80d 760f c746ea8400 c746ec0000 c746ee0020")

// regrowPatched is the new block, with the cap's Real (CX:SI:DI, then
// AX:BX:DX) and the factor's (CX:SI:DI) words zero; regrowWords says
// where they go.
//
//	mov [3DD2],ax; mov [3DD4],bx; mov [3DD6],dx ; the copy, as before
//	test dx,dx; jns +3; jmp 4BAFE                ; d < 0: no regrowth
//	mov cx,cap; mov si,cap; mov di,cap; nop x8
//	call far 0DD8:3CB2                           ; compare d, cap
//	jbe +9; mov ax,cap; mov bx,cap; mov dx,cap   ; d := min(d, cap)
//	mov cx,k; mov si,k; mov di,k; nop x2
//	call far 0DD8:3CA2                           ; d := d * k
//	mov [bp-16h],ax; mov [bp-14h],bx; mov [bp-12h],dx; nop x8
var regrowPatched = hexb("a3d23d 891ed43d 8916d63d 85d2 7903 e96801 b90000 be0000 bf0000 9090909090909090" +
	"9ab23cd80d 7609 b80000 bb0000 ba0000 b90000 be0000 bf0000 9090" +
	"9aa23cd80d 8946ea 895eec 8956ee 9090909090909090")

// regrowWords are the offsets in regrowPatched of the cap's words (CX,
// SI, DI), their second copy (AX, BX, DX), and the factor's words.
var regrowWords = struct{ cap, cap2, k [3]int }{
	cap: [3]int{19, 22, 25}, cap2: [3]int{43, 46, 49}, k: [3]int{52, 55, 58},
}

// regrowBlock is the block for r: the stock bytes for StockPortRegen,
// so such a game's program stays byte for byte the stock one.
func regrowBlock(r PortRegen) []byte {
	if r == StockPortRegen {
		return bytes.Clone(regrowStock)
	}
	b := bytes.Clone(regrowPatched)
	putWords(b, regrowWords.cap, real48(float64(r.Days)))
	putWords(b, regrowWords.cap2, real48(float64(r.Days)))
	putWords(b, regrowWords.k, real48(float64(r.Percent)/5))
	return b
}

// readRegrow decodes the block, failing with ErrNotStock for bytes it
// doesn't know.
func readRegrow(b []byte) (PortRegen, error) {
	if bytes.Equal(b, regrowStock) {
		return StockPortRegen, nil
	}
	tmpl := bytes.Clone(b)
	for _, ws := range [][3]int{regrowWords.cap, regrowWords.cap2, regrowWords.k} {
		for _, at := range ws {
			tmpl[at], tmpl[at+1] = 0, 0
		}
	}
	if !bytes.Equal(tmpl, regrowPatched) {
		return PortRegen{}, fmt.Errorf("TW2002.OVR at %#x: %w", ovrRegrow, ErrNotStock)
	}
	days := twdata.Real48(getWords(b, regrowWords.cap))
	k := twdata.Real48(getWords(b, regrowWords.k))
	return PortRegen{Percent: int(math.Round(k * 5)), Days: int(math.Round(days))}, nil
}

// ReadPortRegen returns the port regrowth the game in gameDir's program
// has.
func ReadPortRegen(gameDir string) (PortRegen, error) {
	fs := &files{dir: gameDir}
	b, err := fs.get("TW2002.OVR", false)
	if err != nil {
		return PortRegen{}, err
	}
	if len(b) < ovrRegrow+len(regrowStock) {
		return PortRegen{}, fmt.Errorf("TW2002.OVR: %w", ErrNotStock)
	}
	return readRegrow(b[ovrRegrow : ovrRegrow+len(regrowStock)])
}

// SetPortRegen patches the game in gameDir's program for r, from stock
// or any earlier value; StockPortRegen puts the stock bytes back. A
// program that already has r is not written. Like Apply, run it only
// while no game program runs, and before the session that should see it
// is recorded: a recording holds the files it starts from.
func SetPortRegen(gameDir string, r PortRegen) error {
	if err := r.Check(); err != nil {
		return err
	}
	fs := &files{dir: gameDir}
	b, err := fs.get("TW2002.OVR", false)
	if err != nil {
		return err
	}
	if len(b) < ovrRegrow+len(regrowStock) {
		return fmt.Errorf("TW2002.OVR: %w", ErrNotStock)
	}
	at := b[ovrRegrow : ovrRegrow+len(regrowStock)]
	old, err := readRegrow(at)
	if err != nil {
		return err
	}
	if old == r {
		return nil
	}
	fs.get("TW2002.OVR", true)
	copy(at, regrowBlock(r))
	return fs.write()
}

// real48 is v as a Turbo Pascal Real, rounded to nearest as the
// compiler rounds a constant.
func real48(v float64) []byte {
	b := make([]byte, twdata.Real48Size)
	twdata.PutReal48(b, v)
	return b
}

// putWords puts a Real's three words (the register pair order the
// System unit's Real routines take: exponent word first) at offs.
func putWords(b []byte, offs [3]int, r []byte) {
	for i, at := range offs {
		copy(b[at:at+2], r[2*i:2*i+2])
	}
}

func getWords(b []byte, offs [3]int) []byte {
	r := make([]byte, 6)
	for i, at := range offs {
		binary.LittleEndian.PutUint16(r[2*i:], binary.LittleEndian.Uint16(b[at:]))
	}
	return r
}
