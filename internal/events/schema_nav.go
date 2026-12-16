package events

// The player's own navigation records, from the computer and the
// command prompt: what they have explored, where their fighters are,
// the sectors their autopilot avoids.

// L2 event types of this file.
const (
	TypeExplored = "explored"
	TypeDeployed = "deployed"
	TypeAvoids   = "avoids"
	TypeWarpMap  = "warp_map"
)

// WarpMap is every sector's warps: the whole universe's map, known to
// any player since the course plotter finds routes over it (docs/events.md).
// Warps[i] is sector i+1's warps, in the game's order; empty for none.
type WarpMap struct {
	L2
	Warps [][]int `json:"warps"`
}

// Explored is the sectors the player has explored, as the computer
// lists them (in 1.03d, C, K, E).
type Explored struct {
	L2
	Sectors []int `json:"sectors"`
}

// DeployedList is the player's fighters (or mines) deployed in space, as
// the game lists them (in 1.03d, G).
type DeployedList struct {
	L2
	Item    string           `json:"item"` // fighters, mines
	Sectors []DeployedSector `json:"sectors"`
}

// DeployedSector is one sector of a DeployedList.
type DeployedSector struct {
	Sector int    `json:"sector"`
	Count  int    `json:"count"`
	Owner  string `json:"owner"`          // personal, corp
	Mode   string `json:"mode,omitempty"` // fighters: defensive, offensive, toll
	Tolls  *int   `json:"tolls,omitempty"`
}

// Avoids is the sectors the player's course plotter avoids (in 1.03d,
// the computer's X).
type Avoids struct {
	L2
	Sectors []int `json:"sectors"`
}
