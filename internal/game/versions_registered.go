package game

import (
	"fmt"
	"os"
	"path/filepath"
)

// RegKeyEnv names the environment variable holding a TradeWars 2002 v1.x
// registration code. With it set, tw also offers registered copies of
// the 1.0x releases (ships, citadels, photon missiles and full TEDIT
// editing). The code is never built into tw: it is read when tw starts
// (the browser build gets it from twweb's environment, through the page).
const RegKeyEnv = "TW_1X_KEY"

func init() { AddRegistered(os.Getenv(RegKeyEnv)) }

// registrable are the versions a 1.0x code registers. 0.98 is not one:
// Martech changed the codes' encryption with 1.00 (README.098), and 0.98
// rejects them.
var registrable = []string{"1.01", "1.03", "1.03d"}

// AddRegistered offers "<id>-reg", each registrable version registered
// with key, if key is set. It must be called before the versions are
// listed.
func AddRegistered(key string) {
	if key == "" {
		return
	}
	for _, id := range registrable {
		v := versions[id]
		v.ID, v.Name = id+"-reg", v.Name+" (registered)"
		v.Seed = id // the registration is added before each session
		v.BeforeRun = writeTW1RegCode(key)
		versions[v.ID] = v
	}
}

// TWDATA.DAT keeps the code TEDIT's "<Z> Registration Code" stores as a
// Pascal string[41] at this offset in every 1.0x release (the next field,
// the underground password, starts at 0xA8).
const (
	tw1RegOffset = 0x7E
	tw1RegMax    = 41
)

// writeTW1RegCode stores key as the game's registration code before each
// session, as a sysop would once in TEDIT; doing it every time also
// re-registers a universe that BIGBANG has just remade.
func writeTW1RegCode(key string) func(gameDir string, node int) error {
	return func(gameDir string, _ int) error {
		if len(key) > tw1RegMax {
			return fmt.Errorf("%s is longer than %d characters", RegKeyEnv, tw1RegMax)
		}
		f, err := os.OpenFile(filepath.Join(gameDir, "TWDATA.DAT"), os.O_RDWR, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		rec := make([]byte, 1+tw1RegMax)
		rec[0] = byte(len(key))
		copy(rec[1:], key)
		if _, err := f.WriteAt(rec, tw1RegOffset); err != nil {
			return err
		}
		return f.Close()
	}
}
