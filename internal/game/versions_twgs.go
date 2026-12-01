package game

import "os"

// TradeWars 2002 v3.34b (John Pritchett / EIS), the game inside the
// TradeWars Game Server 2.20b (TWGS, March 2012). From v3.10 (TWGS's first
// release, 1998) TradeWars 2002 is a set of 32-bit Windows (Delphi 4)
// programs that only TWGS can start, so it runs on the Windows machine
// (Win32) rather than DOS; see win32.go.
//
// The files are as TWGS 2.20b installs them into its Game directory, plus
// Vcl40.bpl (Borland's runtime package, installed beside TWGS). The
// installer (TWGS220B.EXE, an InstallShield Express setup inside a 7-Zip
// self-extractor) can't be unpacked in Go, so they are kept as loose files;
// see archives/README.md.
//
// As under TWGS, BIGBANG creates the universe in game slot A (GAMEA) and
// EXTERN is the daily maintenance. TWGSGate.dll, TWShell.exe and the alien
// manager NONPSERV.EXE are installed but not used.
func init() {
	const dir = "twgs220b"
	versions["3.34b"] = Version{
		ID:     "3.34b",
		Name:   "TradeWars 2002 v3.34b",
		Year:   2012,
		Author: "John Pritchett / Epic Interactive Strategy",
		Archives: []Archive{
			{File: dir, Files: []string{"*.*"}},
			{File: dir + "/ANSI", Dir: "ANSI", Files: []string{"*"}},
			{File: dir + "/Gold", Dir: "Gold", Files: []string{"*"}},
		},
		Exe:   "TW2002.EXE",
		Win32: true,
		// BIGBANG's setup editor: Z begins universe creation, then it
		// waits for Enter.
		Setup:      []Step{{Exe: "BIGBANG.EXE", Keys: "Z\r", WhenIdle: true}},
		SetupCheck: twgsDataDir + "/twsect.dat",
		Daily:      []Step{{Exe: "EXTERN.EXE"}},
		Tools: []Tool{
			// Named as TWGS installs them (tedit.exe is lower case).
			{Key: "edit", Name: "TEDIT game editor", Exe: "tedit.exe", Interactive: true},
			{Key: "maint", Name: "EXTERN daily maintenance", Exe: "EXTERN.EXE"},
			{Key: "reset", Name: "BIGBANG new universe", Exe: "BIGBANG.EXE", Interactive: true, Destructive: true},
		},
	}
	AddTWGSRegistered(os.Getenv(TWGSKeyEnv))
}

// TWGSKeyEnv names the environment variable holding the TWGS registration
// key: the site name TWGS is registered to. With it set, tw also offers
// 3.34b-reg, the game as a registered TWGS runs it. (The game never sees
// TWGS's registration code; it only shows the name, as "Registered to".
// The code itself only raises TWGS's limit on simultaneous players.)
const TWGSKeyEnv = "TWGS_KEY"

// AddTWGSRegistered offers 3.34b-reg, registered to key, if key is set. It
// must be called before the versions are listed.
func AddTWGSRegistered(key string) {
	if key == "" {
		return
	}
	v := versions["3.34b"]
	v.ID, v.Name, v.Site = "3.34b-reg", v.Name+" (registered)", key
	v.Seed = "3.34b" // the same universe; only SITE= differs
	versions[v.ID] = v
}
