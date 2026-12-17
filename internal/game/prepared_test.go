package game

import (
	"os"
	"sync"
	"testing"
)

// preparedGames holds one installed, set-up and maintained game per
// version, made on first use and copied by each test that wants a new
// game: setting up a universe (BIGBANG) is most of such a test's time.
// TestMain removes them.
var preparedGames sync.Map // version ID -> *preparedGame

type preparedGame struct {
	once sync.Once
	data string // a Dirs.Data
	err  error
}

// preparedDirs returns new Dirs holding a copy of a new game of v, set
// up and maintained today. Calling Prepare on it again is cheap.
func preparedDirs(t *testing.T, v Version) Dirs {
	t.Helper()
	d := Dirs{Data: t.TempDir()}
	if err := copyPrepared(v, d.GameDir(v)); err != nil {
		t.Fatal(err)
	}
	return d
}

// copyPrepared copies a new, prepared game of v to dir.
func copyPrepared(v Version, dir string) error {
	p, _ := preparedGames.LoadOrStore(v.ID, &preparedGame{})
	g := p.(*preparedGame)
	g.once.Do(func() {
		if g.data, g.err = os.MkdirTemp("", "twprepared"); g.err != nil {
			return
		}
		d := Dirs{Data: g.data}
		if g.err = d.Install(v, func(string) {}); g.err != nil {
			return
		}
		s := &Session{Version: v, GameDir: d.GameDir(v), Caller: Caller{Name: "Tester", Node: 1}}
		g.err = s.Prepare(func(string) {})
	})
	if g.err != nil {
		return g.err
	}
	return os.CopyFS(dir, os.DirFS(Dirs{Data: g.data}.GameDir(v)))
}

func removePreparedGames() {
	preparedGames.Range(func(_, p any) bool {
		if g := p.(*preparedGame); g.data != "" {
			os.RemoveAll(g.data)
		}
		return true
	})
}
