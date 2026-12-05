package census

import "github.com/mrdon/twvault/internal/tw103d/twdata"

// The layout's numbers the tests patch records with.
const (
	recLen  = twdata.RecordSize
	plBuilt = twdata.PlanetBuilt
)

var planetsAt = int(twdata.Planets.Base)
