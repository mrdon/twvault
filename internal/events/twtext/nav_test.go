package twtext

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// The player's navigation records from 1.03d sessions: deployed
// fighters (G), a port report (its sector typed at the prompt), the
// explored sectors, the avoided sectors before and after avoiding one,
// and the computer's warps of a visited sector (and of one never
// visited: nothing).
func TestNav(t *testing.T) {
	var got string
	for _, f := range []string{"103d_nav_report.jsonl", "103d_nav_known.jsonl", "103d_nav_warps.jsonl"} {
		got += decodeSession(t, f, events.TypeExplored, events.TypeAvoids, events.TypeDeployed, events.TypePort)
		// The computer's warps: sector events with no cluster.
		for _, l := range strings.Split(decodeSession(t, f, events.TypeSector), "\n") {
			if l != "" && !strings.Contains(l, `"cluster"`) {
				got += l + "\n"
			}
		}
	}
	golden(t, "103d_nav.want", got)
}

// Deployed fighters in every mode (registered 1.03d): none deployed;
// one sector deployed defensive, then offensive, then toll, which G
// lists as "Charge Toll"; and seven sectors set up in TWDATA.DAT, the
// three modes among them.
func TestDeployedModes(t *testing.T) {
	got := decodeSession(t, "103d_deployed_toll.jsonl", events.TypeDeployed, events.TypeDeploy) +
		decodeSession(t, "103d_deployed_modes.jsonl", events.TypeDeployed)
	golden(t, "103d_deployed.want", got)
}
