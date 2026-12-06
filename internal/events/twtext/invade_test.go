package twtext

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// Invading planets, from a rival lab probe on the emulator (December
// 2026, registered 1.03d): a raider lands on planets of each citadel
// level (0, 1, 2, a level 3 with its quasar cannon and military
// reaction, a level 5 with planetary shields), fights their fighters,
// claims them and empties their treasuries; a BattleShip invades a
// level 2; the owners' mail at their next login; the Daily Journal.
func TestInvade(t *testing.T) {
	var got string
	for _, f := range []string{"103d_invade.jsonl", "103d_invade_battleship.jsonl"} {
		got += decodeSession(t, f, events.TypeEncounter, events.TypeConfirm, events.TypeCombat,
			events.TypeNotice, events.TypeTreasury)
	}
	for _, f := range []string{"103d_invade_owner.jsonl", "103d_invade_shields_mail.jsonl", "103d_invade_evicted.jsonl"} {
		got += decodeSession(t, f, events.TypeNotice, events.TypePlanet)
	}
	got += decodeSession(t, "103d_invade_news.jsonl", events.TypeNews)
	golden(t, "103d_invade.want", got)
}
