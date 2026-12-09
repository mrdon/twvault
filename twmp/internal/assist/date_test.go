package assist_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// The helper's date is the game's, which fast forward runs ahead of the
// host's: where the ship was hurt is dated the game's day.
func TestHelperDateIsTheGames(t *testing.T) {
	store := &memStore{}
	today := time.Date(2031, 3, 4, 12, 0, 0, 0, time.UTC)
	c := playStore(t, store, assist.Options{Today: today}, func(g *fakeGame) { g.deadly = map[int]bool{2: true} })
	c.run(t, "X", "1", "Yes")
	c.hangUp(t)
	if !strings.Contains(store.saved(), `"2031-03-04"`) {
		t.Fatalf("notebook %s", store.saved())
	}
}
