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

// PlanetInfo is a planet's display.
type PlanetInfo struct {
	L2
	Number    int          `json:"number"`
	Sector    int          `json:"sector"`
	Name      string       `json:"name"`
	Class     string       `json:"class,omitempty"`
	ClassName string       `json:"class_name,omitempty"`
	CreatedBy string       `json:"created_by,omitempty"`
	Owner     string       `json:"owner,omitempty"`
	OwnerCorp *int         `json:"owner_corp,omitempty"` // a corporation's planet: its number
	Products  []PlanetItem `json:"products"`
	Fighters  *PlanetItem  `json:"fighters,omitempty"`
	// The citadel (registered games), when the display shows one:
	// its level, the credits in its treasury, and what is under
	// construction with the days left.
	Citadel   *int   `json:"citadel,omitempty"`
	Treasury  *int64 `json:"treasury,omitempty"`
	Building  string `json:"building,omitempty"`
	BuildDays *int   `json:"build_days,omitempty"`
	// What the citadel's levels arm, as its display's lines show them:
	// the fighters' reaction (level 2), the quasar cannon (3), the
	// planetary TransWarp drive's range (4) and the shield (5).
	MilitaryReaction *int `json:"military_reaction,omitempty"`
	QCannonPower     *int `json:"qcannon_power,omitempty"`
	QCannonAtmos     *int `json:"qcannon_atmos,omitempty"`
	QCannonSector    *int `json:"qcannon_sector,omitempty"`
	WarpHops         *int `json:"warp_hops,omitempty"`
	PlanetShields    *int `json:"planet_shields,omitempty"`
}

// PlanetItem is a line of a planet display.
type PlanetItem struct {
	Product   string `json:"product,omitempty"`   // absent for fighters
	Colonists *int   `json:"colonists,omitempty"` // absent for fighters
	Daily     int    `json:"daily"`
	Amount    int    `json:"amount"`
	OnBoard   int    `json:"on_board"`
}
