package fixes

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/big"
	"strconv"
)

// The login tax: on entering the game, a trader of alignment 0 or more
// with over 50,000 credits aboard pays a share of them (StartGame,
// TW2002.EXE 0000:14F7; docs/tw103d-edits.md, "Login tax"). 1.03d takes
// 10%; 2.0 beta 0.90 says "The rate was changed to 5 percent a while
// back". The rate is a constant, so a game that changes it gets its own
// patched copy, as with port regeneration.

// StockLoginTax is 1.03d as shipped: 10%.
const StockLoginTax = 10

// MaxLoginTax is the most the patch takes: the message's "(10%)" has
// room for two digits.
const MaxLoginTax = 99

// The program is built with 8087 emulation: StartGame loads the rate
// as an 80-bit Extended from its constants (an emulated FLD TBYTE
// CS:[1404h], the only reference) and multiplies the credits by it.
// Beside it is the message's tail, a Pascal string the code points at
// by offset; a shorter one fits its slot. Neither holds a fixup.
const (
	exeTaxRate = 0x3394 // CS:1404, 0.1 as an Extended
	exeTaxText = 0x33C3 // "~1 credits (10%)", length byte first
)

var (
	taxRateStock = hexb("cdcccccccccccccc fb3f")
	taxTextStock = taxText(StockLoginTax)
)

// taxText is the message's tail for percent, as a Pascal string.
func taxText(percent int) []byte {
	s := "~1 credits (" + strconv.Itoa(percent) + "%)"
	return append([]byte{byte(len(s))}, s...)
}

// extended is percent/100 as an 80-bit Extended, rounded to nearest
// (ties to even), as Turbo Pascal rounds a constant.
func extended(percent int) []byte {
	b := make([]byte, 10)
	if percent == 0 {
		return b
	}
	// m = percent * 2^k / 100 with 2^63 <= m < 2^64.
	k := 0
	for new(big.Int).Lsh(big.NewInt(int64(percent)), uint(k)).Cmp(new(big.Int).Lsh(big.NewInt(100), 63)) < 0 {
		k++
	}
	num := new(big.Int).Lsh(big.NewInt(int64(percent)), uint(k))
	q, r := new(big.Int).QuoRem(num, big.NewInt(100), new(big.Int))
	if c := new(big.Int).Lsh(r, 1).Cmp(big.NewInt(100)); c > 0 || c == 0 && q.Bit(0) == 1 {
		q.Add(q, big.NewInt(1))
	}
	if q.BitLen() > 64 {
		q.Rsh(q, 1)
		k--
	}
	binary.LittleEndian.PutUint64(b, q.Uint64())
	binary.LittleEndian.PutUint16(b[8:], uint16(16383+63-k))
	return b
}

// CheckLoginTax reports a percent out of range.
func CheckLoginTax(percent int) error {
	if percent < 0 || percent > MaxLoginTax {
		return fmt.Errorf("login tax must be from 0 to %d percent", MaxLoginTax)
	}
	return nil
}

// readTax decodes the rate, failing with ErrNotStock for bytes no
// percent gives.
func readTax(b []byte) (int, error) {
	rate := b[exeTaxRate : exeTaxRate+len(taxRateStock)]
	for p := 0; p <= MaxLoginTax; p++ {
		if bytes.Equal(rate, extended(p)) {
			t := taxText(p)
			if !bytes.Equal(b[exeTaxText:exeTaxText+len(t)], t) {
				break
			}
			return p, nil
		}
	}
	return 0, fmt.Errorf("TW2002.EXE at %#x: %w", exeTaxRate, ErrNotStock)
}

func taxFile(fs *files) ([]byte, error) {
	b, err := fs.get("TW2002.EXE", false)
	if err != nil {
		return nil, err
	}
	if len(b) < exeTaxText+len(taxTextStock) {
		return nil, fmt.Errorf("TW2002.EXE: %w", ErrNotStock)
	}
	return b, nil
}

// ReadLoginTax returns the login tax percent the game in gameDir's
// program takes.
func ReadLoginTax(gameDir string) (int, error) {
	b, err := taxFile(&files{dir: gameDir})
	if err != nil {
		return 0, err
	}
	return readTax(b)
}

// SetLoginTax patches the game in gameDir's program to take percent;
// StockLoginTax puts the stock bytes back. A program that already takes
// percent is not written. Like Apply, run it only while no game program
// runs, and before the session that should see it is recorded.
func SetLoginTax(gameDir string, percent int) error {
	if err := CheckLoginTax(percent); err != nil {
		return err
	}
	fs := &files{dir: gameDir}
	b, err := taxFile(fs)
	if err != nil {
		return err
	}
	old, err := readTax(b)
	if err != nil {
		return err
	}
	if old == percent {
		return nil
	}
	fs.get("TW2002.EXE", true)
	copy(b[exeTaxRate:], extended(percent))
	// A shorter string leaves the slot's last byte as it was; stock
	// puts back the stock string whole.
	copy(b[exeTaxText:], taxText(StockLoginTax))
	copy(b[exeTaxText:], taxText(percent))
	return fs.write()
}
