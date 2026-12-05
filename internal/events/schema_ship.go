package events

// TypeShipSpec is a ship class's specifications, from the Shipyards'
// catalogue.
const TypeShipSpec = "ship_spec"

// ShipSpec is one ship class as the Shipyards' catalogue shows it: what
// it costs and what it can carry. The catalogue is the same for every
// player; costs are a new ship's, before any trade-in.
type ShipSpec struct {
	L2
	Number            int     `json:"number"` // its number in the Shipyards' lists
	Class             string  `json:"class,omitempty"`
	Cost              int     `json:"cost"` // the ship's base cost
	HoldCost          int     `json:"hold_cost"`
	DriveCost         int     `json:"drive_cost"`
	ComputerCost      int     `json:"computer_cost"`
	HullCost          int     `json:"hull_cost"`
	MinHolds          int     `json:"min_holds"` // the holds a new one comes with
	MaxHolds          int     `json:"max_holds"`
	MaxFighters       int     `json:"max_fighters"`
	MaxShields        int     `json:"max_shields"`
	MovesPerDay       int     `json:"moves_per_day"` // the catalogue's "Move rate/day"
	OffensiveOdds     float64 `json:"offensive_odds"`
	MaxMines          int     `json:"max_mines"`
	MaxBeacons        int     `json:"max_beacons"`
	MaxGenesis        int     `json:"max_genesis"`
	FightersPerAttack int     `json:"fighters_per_attack"`
	LongRangeScan     bool    `json:"long_range_scan"`
	TransWarp         bool    `json:"transwarp"`
	PlanetScanner     bool    `json:"planet_scanner"`
	PhotonMissiles    bool    `json:"photon_missiles"`
}
