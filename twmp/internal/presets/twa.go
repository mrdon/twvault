package presets

import (
	"bufio"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// A .twa file is a TWGS (TradeWars 3.x) game archive: one zlib stream of
// files, each stored as a uint32 record length, a length-prefixed name
// (e.g. "[GAMEDIR]\GAMESTAT.LST"), a uint32 size and the bytes. All
// integers are little-endian. The archive holds the whole game: config
// (TWCFIG.DAT, mirrored as text in GAMESTAT.LST), the universe (sectors,
// ports, planets), players, and the Gold ship and planet types
// (GOLD\SHIPD.DAT, GOLD\PLAND.DAT).
//
// Archives come from the internet, so sizes are capped and only the few
// small files the mapping needs are kept; the rest are read and dropped.

// Limits on what an archive may claim.
const (
	maxName    = 255
	maxFile    = 64 << 20
	maxArchive = 256 << 20
)

// Archive is what the mapping needs from a .twa.
type Archive struct {
	// GameStat is GAMESTAT.LST: "Section/Key" to value, e.g.
	// "General Info/Turn Base" = "1200 Turns".
	GameStat map[string]string
	// Ships are the Gold ship types (GOLD\SHIPD.DAT), in record order.
	Ships []ShipType
	// PlanetBytes is the size of GOLD\PLAND.DAT (custom planet types).
	PlanetBytes int
}

// ReadArchive reads a .twa stream.
func ReadArchive(r io.Reader) (*Archive, error) {
	zr, err := zlib.NewReader(r)
	if err != nil {
		return nil, fmt.Errorf("not a TWGS archive: %w", err)
	}
	defer zr.Close()
	br := bufio.NewReader(io.LimitReader(zr, maxArchive))
	a := &Archive{}
	for {
		var n uint32
		if err := binary.Read(br, binary.LittleEndian, &n); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		if n == 0 || n > maxName+1 {
			return nil, fmt.Errorf("bad name length %d", n)
		}
		rec := make([]byte, n)
		if _, err := io.ReadFull(br, rec); err != nil {
			return nil, err
		}
		name := string(rec[1:min(int(rec[0])+1, len(rec))])
		var size uint32
		if err := binary.Read(br, binary.LittleEndian, &size); err != nil {
			return nil, err
		}
		if size > maxFile {
			return nil, fmt.Errorf("%s: %d bytes is too big", name, size)
		}
		base := strings.ToUpper(name[strings.LastIndex(name, `\`)+1:])
		want := base == "GAMESTAT.LST" || base == "SHIPD.DAT" || base == "PLAND.DAT"
		if !want {
			if _, err := io.CopyN(io.Discard, br, int64(size)); err != nil {
				return nil, err
			}
			continue
		}
		data := make([]byte, size)
		if _, err := io.ReadFull(br, data); err != nil {
			return nil, err
		}
		switch base {
		case "GAMESTAT.LST":
			a.GameStat = parseGameStat(string(data))
		case "SHIPD.DAT":
			a.Ships = shipTypes(data)
		case "PLAND.DAT":
			a.PlanetBytes = len(data)
		}
	}
	if a.GameStat == nil {
		return nil, errors.New("archive has no GAMESTAT.LST")
	}
	return a, nil
}

// parseGameStat reads GAMESTAT.LST, an INI-style text dump of the game's
// settings that TWGS writes beside its data.
func parseGameStat(text string) map[string]string {
	out := map[string]string{}
	section := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line[1 : len(line)-1]
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			out[section+"/"+strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}

// Gold ship records are 346 bytes, or 382 in archives from later TWGS
// releases, which add 36 bytes at the end; the fields below sit at the
// same offsets in both. Integers are little-endian.
//
//	 10  name: length byte, then up to 126 bytes with TWGS colour codes
//	     like "{N+r}" inside
//	282  hold, drive, computer and hull costs, uint32 each
//	298  maximum holds, uint8
//	299  starting holds, uint8
//	300  turns per warp, uint8
//	301  maximum fighters, uint32
//	305  maximum shields, uint16
//	309  offensive odds times 10, uint8
//	311  maximum mines, uint8
//	312  maximum beacons, uint8
//	314  maximum genesis torpedoes, uint8
//	323  fitments: bit 0 long range scanner, bit 2 TransWarp drive,
//	     bit 3 planet scanner
//	327  maximum photon missiles, uint8
//	328  fighters per attack, uint32
//
// No layout was published. These offsets come from comparing the first
// 16 records of the 68 archives on classictw.com with ship records:
// the most common value of each field is TW3's stock ship (the Merchant
// Cruiser costs 10,000 + 1,000 + 20,300 + 10,000 = 41,300 and has 75 holds,
// 20 to start, 2,500 fighters, 400 shields, 1.0 odds and 750 fighters
// per attack; the Imperial StarShip 50,000 fighters, 2,000 shields and
// 1.5 odds), and for 1.03d's 16 classes the mines,
// beacons, genesis, odds, photons, TransWarp and planet scanner fields
// match SHIPSTAT.DAT's stock values class for class. Edited archives
// keep them in range (holds up to 255, shields up to 16,000). The other
// bytes (byte 310 is likely defensive odds, which 1.03d lacks) aren't
// decoded.
const (
	shipRecord     = 346
	shipRecordLate = 382
	shipNameOff    = 10
	shipNameMax    = 126
)

// ShipType is a Gold ship record: its name and the stats 1.03d has a
// home for, as TWGS stores them (wider than 1.03d's).
type ShipType struct {
	Name         string // colour codes removed
	Costs        [4]int // hold, drive, computer, hull
	MaxHolds     int
	InitHolds    int
	TurnsPerWarp int
	MaxFighters  int
	MaxShields   int
	OffenseOdds  int // times 10
	MaxMines     int
	MaxBeacons   int
	MaxGenesis   int
	MaxPhotons   int
	MaxAttack    int
	LongRange    bool
	TransWarp    bool
	PlanetScan   bool
}

var colourCode = regexp.MustCompile(`\{[^}]*\}`)

func shipTypes(data []byte) []ShipType {
	size := shipRecord
	if len(data)%shipRecordLate == 0 && len(data)%shipRecord != 0 {
		size = shipRecordLate
	}
	var out []ShipType
	for off := 0; off+size <= len(data); off += size {
		out = append(out, shipType(data[off:off+size]))
	}
	return out
}

func shipType(rec []byte) ShipType {
	n := min(int(rec[shipNameOff]), shipNameMax)
	u32 := func(o int) int { return int(binary.LittleEndian.Uint32(rec[o:])) }
	fit := rec[323]
	t := ShipType{
		Name:     cleanName(rec[shipNameOff+1 : shipNameOff+1+n]),
		MaxHolds: int(rec[298]), InitHolds: int(rec[299]), TurnsPerWarp: int(rec[300]),
		MaxFighters: u32(301), MaxShields: int(binary.LittleEndian.Uint16(rec[305:])),
		OffenseOdds: int(rec[309]), MaxMines: int(rec[311]), MaxBeacons: int(rec[312]),
		MaxGenesis: int(rec[314]), MaxPhotons: int(rec[327]), MaxAttack: u32(328),
		LongRange: fit&1 != 0, TransWarp: fit&4 != 0, PlanetScan: fit&8 != 0,
	}
	for i := range t.Costs {
		t.Costs[i] = u32(282 + 4*i)
	}
	return t
}

// cleanName strips colour codes and anything that isn't printable ASCII.
func cleanName(b []byte) string {
	s := colourCode.ReplaceAllString(string(b), "")
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}
