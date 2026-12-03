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
	// Ships are the names of the Gold ship types (GOLD\SHIPD.DAT), in
	// record order, colour codes removed.
	Ships []string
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
			a.Ships = shipNames(data)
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
// releases; either way the name is a length-prefixed string at byte 10,
// with TWGS colour codes like "{N+r}" inside.
const (
	shipRecord     = 346
	shipRecordLate = 382
	shipNameOff    = 10
	shipNameMax    = 126
)

var colourCode = regexp.MustCompile(`\{[^}]*\}`)

func shipNames(data []byte) []string {
	size := shipRecord
	if len(data)%shipRecordLate == 0 && len(data)%shipRecord != 0 {
		size = shipRecordLate
	}
	var out []string
	for off := 0; off+size <= len(data); off += size {
		rec := data[off : off+size]
		n := min(int(rec[shipNameOff]), shipNameMax)
		out = append(out, cleanName(rec[shipNameOff+1:shipNameOff+1+n]))
	}
	return out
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
