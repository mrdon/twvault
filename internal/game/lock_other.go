//go:build !unix

package game

// lockGame is a no-op where flock isn't available.
func lockGame(dir, who string) (release func(), err error) { return func() {}, nil }
