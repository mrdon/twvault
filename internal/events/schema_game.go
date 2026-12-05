package events

// TypeGame is the game's configuration and status listing.
const TypeGame = "game"

// Game is the game's configuration and status, which any player can
// list (1.03d: V). Every field is optional: absent when the listing does
// not show it.
type Game struct {
	L2
	TurnsPerDay      *int `json:"turns_per_day,omitempty"`
	InitialFighters  *int `json:"initial_fighters,omitempty"`
	InitialCredits   *int `json:"initial_credits,omitempty"`
	InitialHolds     *int `json:"initial_holds,omitempty"`
	InactiveDays     *int `json:"inactive_days,omitempty"` // idle traders are deleted after this
	MaxPlayers       *int `json:"max_players,omitempty"`
	Sectors          *int `json:"sectors,omitempty"`
	Ports            *int `json:"ports,omitempty"`
	Planets          *int `json:"planets,omitempty"`
	MaxPlanetsSector *int `json:"max_planets_sector,omitempty"`
	MaxCorpMembers   *int `json:"max_corp_members,omitempty"`
	// Stardock is the StarDock's sector, only when the sysop lets the
	// game show it.
	Stardock    *int  `json:"stardock,omitempty"`
	Registered  *bool `json:"registered,omitempty"`
	DaysRunning *int  `json:"days_running,omitempty"`
	// PhotonWave is how long a photon missile's wave lasts, in seconds;
	// 0 when the sysop has photon missiles off.
	PhotonWave *int `json:"photon_wave,omitempty"`
}
