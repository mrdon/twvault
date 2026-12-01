package game

import (
	"fmt"
	"os"
	"path/filepath"
)

// TradeWars 2002 before v2 can be registered with a code from Martech,
// which unlocks ships, citadels, photon missiles and full TEDIT editing.
// With a code set (see registrations), tw also offers registered copies
// of the versions it fits. Codes are never built into tw: they are read
// from the environment when tw starts (the browser build gets them from
// twweb's environment, through the page).

// registration is a kind of code and the versions it registers. Martech
// changed the codes' encryption with 1.00 (README.098), so 0.98 needs a
// code of its own.
type registration struct {
	Env string            // environment variable holding the code
	IDs map[string]string // version ID -> its TWDATA.DAT ('/'-separated)
}

var registrations = []registration{
	{Env: "TW_0X_KEY", IDs: map[string]string{"0.98": "TRADEWAR/TWDATA.DAT"}},
	{Env: "TW_1X_KEY", IDs: map[string]string{"1.01": "TWDATA.DAT", "1.03": "TWDATA.DAT", "1.03d": "TWDATA.DAT"}},
}

// RegKeyEnvs lists the environment variables registration codes are read
// from.
func RegKeyEnvs() []string {
	var out []string
	for _, r := range registrations {
		out = append(out, r.Env)
	}
	return out
}

func init() {
	keys := map[string]string{}
	for _, env := range RegKeyEnvs() {
		keys[env] = os.Getenv(env)
	}
	AddRegistered(keys)
}

// AddRegistered offers "<id>-reg" for each version a code in keys (by
// environment variable name) registers. It must be called before the
// versions are listed.
func AddRegistered(keys map[string]string) {
	for _, r := range registrations {
		key := keys[r.Env]
		if key == "" {
			continue
		}
		for id, file := range r.IDs {
			v := versions[id]
			v.ID, v.Name = id+"-reg", v.Name+" (registered)"
			v.Seed = id // the registration is added before each session
			v.BeforeRun = writeTW1RegCode(r.Env, key, file)
			versions[v.ID] = v
		}
	}
}

// TWDATA.DAT keeps the code TEDIT's "<Z> Registration Code" stores as a
// Pascal string[41] at this offset in every release before v2 (the next
// field, the underground password, starts at 0xA8).
const (
	tw1RegOffset = 0x7E
	tw1RegMax    = 41
)

// writeTW1RegCode stores key as the game's registration code before each
// session, as a sysop would once in TEDIT; doing it every time also
// re-registers a universe that BIGBANG has just remade.
func writeTW1RegCode(env, key, file string) func(gameDir string, node int) error {
	return func(gameDir string, _ int) error {
		if len(key) > tw1RegMax {
			return fmt.Errorf("%s is longer than %d characters", env, tw1RegMax)
		}
		f, err := os.OpenFile(filepath.Join(gameDir, filepath.FromSlash(file)), os.O_RDWR, 0)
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
