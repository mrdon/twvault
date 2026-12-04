package universes

import "github.com/mrdon/twvault/internal/game"

// GameVersion is the version to run a universe's game as. A universe
// stores the game it is (Version), and the server plays it registered
// whenever it has the registration code (TW_1X_KEY, see twvault's
// internal/game/versions_registered.go): ships, citadels and photon
// missiles are only open in a registered copy. Registration is the
// host's, as a BBS sysop registered their copy, so games made before
// the code was set are registered from their next session on.
//
// Without the code (tests, local development) the game runs
// unregistered; Registered says which.
func GameVersion(id string) (game.Version, error) {
	if v, err := game.Lookup(id + "-reg"); err == nil {
		return v, nil
	}
	return game.Lookup(id)
}

// Registered reports whether the server plays Version registered.
func Registered() bool {
	_, err := game.Lookup(Version + "-reg")
	return err == nil
}
