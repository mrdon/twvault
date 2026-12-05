package events

// TypeTreasury is a citadel's treasury: its balance, and credits the
// player moved in or out (1.03d registered: a planet's citadel holds
// credits, safe from the login tax, and pays interest on them nightly).
const TypeTreasury = "treasury"

// Treasury is the balance of the treasury of the citadel the player is
// in, or a transfer.
type Treasury struct {
	L2
	Action  string `json:"action"` // deposit, withdraw, balance
	Amount  *int64 `json:"amount,omitempty"`
	Balance *int64 `json:"balance,omitempty"`
	Credits *int64 `json:"credits,omitempty"` // the player's, after a transfer
}
