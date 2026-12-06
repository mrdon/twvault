// Package notebooks keeps the built-in helper's notebooks: each
// player's own record of a universe, as a helper program kept files on
// the caller's PC. The notebook is the helper's, a client's data: the
// game session never sees it. It is stored like a period helper's files
// (helperdata), under the helper name "notebook".
package notebooks

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/helperdata"
)

const helper = "notebook"

// Store holds every player's notebooks.
type Store struct {
	Pool  *pgxpool.Pool
	Blobs blob.Store
}

// For is one player's notebook for one universe.
func (s *Store) For(universeID, userID string) assist.Store {
	return &Notebook{s: s, universe: universeID, user: userID}
}

// Notebook is one player's notebook in one universe.
type Notebook struct {
	s              *Store
	universe, user string
}

// Load returns the notebook, nil if there is none yet.
func (n *Notebook) Load(ctx context.Context) ([]byte, error) {
	key, err := helperdata.Key(ctx, n.s.Pool, n.universe, n.user, helper)
	if err != nil || key == "" {
		return nil, err
	}
	rc, err := n.s.Blobs.Get(ctx, key)
	if errors.Is(err, blob.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// Save stores the notebook as a new blob and records it as the latest.
func (n *Notebook) Save(ctx context.Context, b []byte) error {
	key := fmt.Sprintf("universes/%s/helpers/%s/%s-%s.json", n.universe, n.user, helper, rand.Text())
	if err := n.s.Blobs.Put(ctx, key, bytes.NewReader(b)); err != nil {
		return err
	}
	return helperdata.Keep(ctx, n.s.Pool, n.s.Blobs, n.universe, n.user, helper, key)
}
