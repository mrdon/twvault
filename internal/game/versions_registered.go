package game

import (
	"fmt"
	"os"
	"path/filepath"
)

// TradeWars 2002 before v3 can be registered with a code from Martech,
// which unlocks ships, citadels, photon missiles and full editing. With
// a code set (see registrations), tw also offers registered copies of the
// versions it fits. Codes are never built into tw: they are read from the
// environment when tw starts (the browser build gets them from twweb's
// environment, through the page).

// registration is a kind of code and the versions it registers.
type registration struct {
	// Envs are the environment variables it needs, all set.
	Envs []string
	// IDs maps each version it registers to the data file that holds the
	// registration ('/'-separated).
	IDs map[string]string
	// write stores the registration (vals in Envs order) in file.
	write func(path string, vals []string) error
}

// Martech changed the 0.9x codes' encryption with 1.00 (README.098), so
// 0.98 needs a code of its own. v2 codes are issued for a BBS name.
var registrations = []registration{
	{
		Envs:  []string{"TW_0X_KEY"},
		IDs:   map[string]string{"0.98": "TRADEWAR/TWDATA.DAT"},
		write: writeTW1RegCode,
	},
	{
		Envs:  []string{"TW_1X_KEY"},
		IDs:   map[string]string{"1.01": "TWDATA.DAT", "1.03": "TWDATA.DAT", "1.03d": "TWDATA.DAT"},
		write: writeTW1RegCode,
	},
	{
		Envs: []string{"TW_2X_NAME", "TW_2X_KEY"},
		IDs: map[string]string{
			"2b1": "TWCFIG.DAT", "2b2": "TWCFIG.DAT", "2b3": "TWCFIG.DAT", "2b4": "TWCFIG.DAT",
			"2b5": "TWCFIG.DAT", "2b6": "TWCFIG.DAT", "2b7": "TWCFIG.DAT", "2b8": "TWCFIG.DAT",
			"2ba": "TWCFIG.DAT", "2ba-p1": "TWCFIG.DAT",
		},
		write: writeTW2RegCode,
	},
}

// RegKeyEnvs lists the environment variables registrations are read from.
func RegKeyEnvs() []string {
	var out []string
	for _, r := range registrations {
		out = append(out, r.Envs...)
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

// AddRegistered offers "<id>-reg" for each version a registration in keys
// (by environment variable name) fits. It must be called before the
// versions are listed.
func AddRegistered(keys map[string]string) {
	for _, r := range registrations {
		var vals []string
		for _, env := range r.Envs {
			if keys[env] != "" {
				vals = append(vals, keys[env])
			}
		}
		if len(vals) != len(r.Envs) {
			continue
		}
		for id, file := range r.IDs {
			v := versions[id]
			v.ID, v.Name = id+"-reg", v.Name+" (registered)"
			v.Seed = id // the registration is added before each session
			v.BeforeRun = registerBeforeRun(v.BeforeRun, r, file, vals)
			versions[v.ID] = v
		}
	}
}

// registerBeforeRun stores the registration before each session, as a
// sysop would once (in TEDIT or BIGBANG), after the version's own
// BeforeRun. Doing it every time also re-registers a universe that
// BIGBANG has just remade.
func registerBeforeRun(next func(string, int) error, r registration, file string, vals []string) func(string, int) error {
	return func(gameDir string, node int) error {
		if next != nil {
			if err := next(gameDir, node); err != nil {
				return err
			}
		}
		if err := r.write(filepath.Join(gameDir, filepath.FromSlash(file)), vals); err != nil {
			return fmt.Errorf("registering with %v: %w", r.Envs, err)
		}
		return nil
	}
}

// putRegString writes s as a Turbo Pascal string[max] at off in f.
func putRegString(f *os.File, off int64, max int, s string) error {
	if len(s) > max { // never quote s: it may be a registration code
		return fmt.Errorf("longer than %d characters", max)
	}
	rec := make([]byte, 1+max)
	rec[0] = byte(len(s))
	copy(rec[1:], s)
	_, err := f.WriteAt(rec, off)
	return err
}

// Releases before v2 keep the code TEDIT's "<Z> Registration Code" stores
// in TWDATA.DAT as a string[41] at this offset (the next field, the
// underground password, starts at 0xA8).
const (
	tw1RegOffset = 0x7E
	tw1RegMax    = 41
)

func writeTW1RegCode(path string, vals []string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := putRegString(f, tw1RegOffset, tw1RegMax, vals[0]); err != nil {
		return fmt.Errorf("registration code: %w", err)
	}
	return f.Close()
}

// The v2 betas keep what BIGBANG asks for after "Have you REGISTERED
// TW2002?" in TWCFIG.DAT (see v2Configure): the BBS name the code was
// issued for, the sysop's name (not checked) and the code. The rest of
// the record holds BIGBANG's universe settings and is left alone.
const (
	tw2NameOffset  = 0x00
	tw2NameMax     = 60
	tw2SysopOffset = 0x3F
	tw2SysopMax    = 60
	tw2CodeOffset  = 0xDE
	tw2CodeMax     = 16 // the next setting starts at 0xEF
)

func writeTW2RegCode(path string, vals []string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := putRegString(f, tw2NameOffset, tw2NameMax, vals[0]); err != nil {
		return fmt.Errorf("BBS name: %w", err)
	}
	if err := putRegString(f, tw2SysopOffset, tw2SysopMax, sysopName); err != nil {
		return err
	}
	if err := putRegString(f, tw2CodeOffset, tw2CodeMax, vals[1]); err != nil {
		return fmt.Errorf("registration code: %w", err)
	}
	return f.Close()
}
