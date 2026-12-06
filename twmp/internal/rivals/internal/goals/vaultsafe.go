package goals

import (
	"context"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Vault safety below level 2. A pirate lands on a level 1 planet and
// empties its treasury (round 2 seasons: 1.4M-2.1M a raid in 3 of 10
// mixed seasons, the same planet each time, the pirate having landed
// there on day 4, when it held nothing). The owner saw no killer in the
// news and no attack, so hunted said all was quiet. The signs it can
// see: an evil trader, or one in a warship, in the rankings (read once
// a day, no turns, while the money would go to a level 1 treasury),
// and another trader seen in the planet's sector lately. Armed
// strangers seen anywhere are left out: barons and careful merchants
// arm to defend, and every merchant would then wait for level 2.

// raiderSign is why the rival thinks a raider may land on planet pl,
// "" when it sees none.
func raiderSign(w *world.World, pl *world.Planet) string {
	if n := w.RaiderRanked(); n != "" {
		return n + " in the rankings"
	}
	if n := w.SeenAt(pl.Sector); n != "" {
		return n + " seen at the planet"
	}
	return ""
}

// rankFirst reads today's rankings before money goes to a level 1
// treasury, at most once a day (an evil or warship trader in them is
// a raiderSign). It says whether it did.
func rankFirst(ctx context.Context, r *agent.Rival, pl *world.Planet) (bool, error) {
	w := r.W
	if w.Ranks != nil || r.P.Caution() <= 0 || pl == nil || w.Now(pl).Citadel >= 2 {
		return false, nil
	}
	_, err := r.Do(ctx, "rankings", nil)
	if w.Ranks == nil {
		w.Ranks = map[string]events.Ranked{} // read or not, once a day
	}
	if s := raiderSign(w, pl); s != "" {
		r.Logf("vault: %s holds no money below level 2: %s", pl.Name, s)
	}
	return true, ignoreFailed(err)
}
