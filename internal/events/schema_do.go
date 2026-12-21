package events

// The types of named actions (do commands); see "do: named commands"
// in docs/events.md.

// Do is an input channel command naming an action. Its arguments are
// the command's other fields, read by the version's action.
type Do struct {
	Type   string `json:"type"` // "do"
	ID     string `json:"id,omitempty"`
	Action string `json:"action"`
	// TimeoutMS bounds the whole action, from when it was accepted;
	// 0 means DefaultDoTimeout.
	TimeoutMS int `json:"timeout_ms,omitempty"`
	// Elsewhere says what to do when the game waits, idle, at a prompt
	// the action cannot start at: wait (the default), fail or escape.
	Elsewhere string `json:"elsewhere,omitempty"`
}

// Do's Elsewhere values.
const (
	ElsewhereWait   = "wait"
	ElsewhereFail   = "fail"
	ElsewhereEscape = "escape"
)

// Done ends a named action.
type Done struct {
	Header
	ID     string        `json:"id,omitempty"`
	Action string        `json:"action"`
	OK     bool          `json:"ok"`
	Seq    int64         `json:"seq"`
	Reason string        `json:"reason,omitempty"`
	Error  string        `json:"error,omitempty"`
	Sector *int          `json:"sector,omitempty"`
	Path   []int         `json:"path,omitempty"`
	Planet *int          `json:"planet,omitempty"`
	Trades []TradeResult `json:"trades,omitempty"`
	Bought []BuyResult   `json:"bought,omitempty"`
	Moved  []MoveResult  `json:"moved,omitempty"`
	Ship   *ShipBought   `json:"ship,omitempty"`
	// Password is the Underground's password the action learned
	// (underground_password).
	Password string `json:"password,omitempty"`
	// Alignment is how far the action moved the trader's alignment:
	// up positive, down negative (the StarDock's bounties).
	Alignment *int `json:"alignment,omitempty"`
}

// ShipBought is the ship a named action bought at the Shipyards.
type ShipBought struct {
	Class   string `json:"class"`
	Name    string `json:"name"`
	Cost    int    `json:"cost"`     // the new ship's price
	TradeIn int    `json:"trade_in"` // what the old ship was worth toward it
}

// MoveResult is cargo, colonists or fighters a named action moved
// between the ship and a planet.
type MoveResult struct {
	Product string `json:"product"` // fuel_ore, organics, equipment, colonists, fighters
	Side    string `json:"side"`    // the player's: take (onto the ship), leave
	Count   int    `json:"count"`
	Group   string `json:"group,omitempty"` // colonists on a planet: the production they work
}

// BuyResult is equipment a named action bought.
type BuyResult struct {
	Item  string `json:"item"`
	Count int    `json:"count"`
	Price *int64 `json:"price,omitempty"`
}

// TradeResult is a trade a named action made.
type TradeResult struct {
	Product  string `json:"product"`
	Side     string `json:"side"` // the player's: buy, sell
	Quantity int    `json:"quantity"`
	Price    int64  `json:"price"`
}

// Reasons a named action was not ok.
const (
	ReasonNoTurns     = "no_turns"
	ReasonBlocked     = "blocked"
	ReasonNoPort      = "no_port"
	ReasonNoPlanet    = "no_planet"
	ReasonNoRoute     = "no_route"
	ReasonAvoided     = "avoided"
	ReasonNoTarget    = "no_target"
	ReasonBusted      = "busted"
	ReasonRefused     = "refused"
	ReasonCredits     = "credits"
	ReasonStopped     = "stopped"
	ReasonUnexpected  = "unexpected"
	ReasonWrongPrompt = "wrong_prompt"
	ReasonTimeout     = "timeout"
	ReasonAborted     = "aborted"
	ReasonExited      = "exited"
	// ReasonLockedOut: the trader's ship was destroyed and the game
	// keeps them out for days (a `locked_out` notice says how many).
	ReasonLockedOut = "locked_out"
)
