package census

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// Record is what a trader's record holds beyond Player, for twmp's
// end-of-game stats: kept apart from Player so the referee's judging
// reads no more than it needs.
type Record struct {
	Index     int // the player's record number, as Player.Index
	Alignment int
	// BlownUp is the times the trader's ship was destroyed, all game.
	BlownUp int
	// KilledBy is who destroyed the ship, from then until the trader
	// restarts the next day: a player's record number, a negative
	// number for the game's own (-1 the Ferrengi, -2 an accident), 0
	// while the ship is whole.
	KilledBy int
}

// ReadRecords reads every trader's Record from the game in dir.
func ReadRecords(dir string) ([]Record, error) {
	data, err := os.ReadFile(filepath.Join(dir, DataFile))
	if err != nil {
		return nil, err
	}
	return Records(data)
}

// Records reads every trader's Record from the data file's contents,
// in record order, skipping empty records as Parse does.
func Records(data []byte) ([]Record, error) {
	if int64(len(data)) < twdata.Planets.End() {
		return nil, fmt.Errorf("census: %s is %d bytes, too short for 1.03d", DataFile, len(data))
	}
	var out []Record
	for i, r := range twdata.Players.All(data) {
		if strings.TrimSpace(r.Name) == "" {
			continue
		}
		out = append(out, Record{Index: twdata.Players.First + i, Alignment: r.Alignment, BlownUp: r.BlownUp,
			KilledBy: int(int16(r.KilledBy))}) // twdata reads the word unsigned
	}
	return out, nil
}

// Warps is every sector's warps out from the data file's contents:
// warps[s] for sector s, warps[0] empty. BIGBANG sets them once, and
// the course plotter shows them all, so they are no secret.
func Warps(data []byte) ([][]int, error) {
	if int64(len(data)) < twdata.Planets.End() {
		return nil, fmt.Errorf("census: %s is %d bytes, too short for 1.03d", DataFile, len(data))
	}
	out := make([][]int, Sectors+1)
	for i, s := range twdata.Sectors.All(data) {
		out[twdata.Sectors.First+i] = s.Warps()
	}
	return out, nil
}
