package turns

import (
	"context"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/tw103d/fixes"
)

// upgradeFixes moves a restored game made with an earlier build of its
// bug fixes to the current ones (fixes.Upgrade), so a game made before
// a fix changed gets the change without starting over. It runs before
// anything plays, so the session's recording starts from the upgraded
// files and earlier recordings keep the files they started from; the
// turn's snapshot then carries the upgrade. A failure is logged and the
// game plays on as it was: an old fix beats no call.
func (s *Service) upgradeFixes(ctx context.Context, universeID, dir string) {
	var ids []string
	if err := s.Pool.QueryRow(ctx, `SELECT fixes FROM universes WHERE id::text = $1`, universeID).
		Scan(&ids); err != nil {
		log.Error("twmp: read a game's bug fixes", "universe", universeID, "err", err)
		return
	}
	up, err := fixes.Upgrade(dir, ids)
	if err != nil {
		log.Error("twmp: upgrade a game's bug fixes", "universe", universeID, "err", err)
		return
	}
	if up {
		log.Info("twmp: upgraded a game's bug fixes", "universe", universeID)
	}
}
