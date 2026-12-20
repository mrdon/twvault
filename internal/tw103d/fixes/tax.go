package fixes

import "github.com/mrdon/twvault/internal/tw103d/logintax"

// The login tax: the rate a good trader with over 50,000 credits pays
// on entering the game, patched into the program by package logintax
// (docs/tw103d-edits.md, "Login tax"). These keep fixes' own names for
// it, which the settings and twmp use.

// StockLoginTax is 1.03d as shipped: 10%.
const StockLoginTax = logintax.Stock

// MaxLoginTax is the most the patch takes.
const MaxLoginTax = logintax.Max

// CheckLoginTax reports a percent out of range.
func CheckLoginTax(percent int) error { return logintax.Check(percent) }

// ReadLoginTax returns the login tax percent the game in gameDir's
// program takes.
func ReadLoginTax(gameDir string) (int, error) { return logintax.Read(gameDir) }

// SetLoginTax patches the game in gameDir's program to take percent.
// Like Apply, run it only while no game program runs, and before the
// session that should see it is recorded.
func SetLoginTax(gameDir string, percent int) error { return logintax.Set(gameDir, percent) }
