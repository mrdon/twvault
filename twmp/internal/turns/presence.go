package turns

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/log"
)

// A turn's lease outlives a server that crashes holding it, and its
// player would be told they're "already on" until it expired. So each
// server holds a Postgres advisory lock for as long as it runs, and
// marks the leases it takes with the lock's key. Postgres drops the
// lock the moment the server's connection dies, and the sweep expires
// any lease whose server no longer holds it: the game is free again in
// seconds. A server still running (the old container during a deploy)
// keeps its lock, so nobody takes a game it is still saving.

const (
	// presenceClass is the advisory locks' first key, "twmp", so they
	// can't be mistaken for anyone else's.
	presenceClass = 0x74776d70
	// presenceEvery is how often the lock's connection is checked and
	// dead servers' leases are swept.
	presenceEvery = 5 * time.Second
	// presenceSettle is how long, after its own lock was lost and taken
	// again, a server waits before sweeping: after a database restart
	// every server has lost its lock, and the others need a moment to
	// take theirs back before their leases look abandoned.
	presenceSettle = 30 * time.Second
)

// Presence is this server's advisory lock. Its zero value, or nil, is
// a server without one: its leases wait out their expiry.
type Presence struct {
	pool *pgxpool.Pool
	id   int32
	conn *pgx.Conn
	// freed, if set, is told of each universe a sweep freed.
	freed func(universeID, userID string)
}

// StartPresence takes this server's lock, sweeps leases left by servers
// that have gone, and keeps doing both until ctx ends. freed, if set,
// is told of each universe a sweep frees.
func StartPresence(ctx context.Context, pool *pgxpool.Pool, freed func(universeID, userID string)) (*Presence, error) {
	var b [4]byte
	_, _ = rand.Read(b[:])
	// Positive and non-zero, so it reads back the same as an oid.
	p := &Presence{pool: pool, id: int32(binary.BigEndian.Uint32(b[:])&0x7fffffff | 1), freed: freed}
	if err := p.lock(ctx); err != nil {
		return nil, err
	}
	if err := p.sweep(ctx); err != nil {
		log.Error("twmp: sweep abandoned turns", "err", err)
	}
	go p.run(ctx)
	return p, nil
}

// ID is the lock's second key, recorded on the leases this server takes.
func (p *Presence) ID() int32 {
	if p == nil {
		return 0
	}
	return p.id
}

// lock opens a connection of its own, outside the pool, and takes the
// lock on it: the lock lives exactly as long as that connection.
func (p *Presence) lock(ctx context.Context) error {
	c, err := pgx.ConnectConfig(ctx, p.pool.Config().ConnConfig)
	if err != nil {
		return err
	}
	if _, err := c.Exec(ctx, `SELECT pg_advisory_lock($1, $2)`, int32(presenceClass), p.id); err != nil {
		_ = c.Close(ctx)
		return err
	}
	p.conn = c
	return nil
}

func (p *Presence) run(ctx context.Context) {
	tick := time.NewTicker(presenceEvery)
	defer tick.Stop()
	var settle time.Time // no sweeps before this
	for {
		select {
		case <-ctx.Done():
			if p.conn != nil {
				_ = p.conn.Close(context.Background())
			}
			return
		case <-tick.C:
		}
		if p.conn == nil || p.conn.Ping(ctx) != nil {
			if p.conn != nil {
				_ = p.conn.Close(ctx)
				p.conn = nil
				log.Error("twmp: lost the server's presence lock; taking it again")
			}
			if err := p.lock(ctx); err != nil {
				continue
			}
			settle = time.Now().Add(presenceSettle)
		}
		if time.Now().Before(settle) {
			continue
		}
		if err := p.sweep(ctx); err != nil && ctx.Err() == nil {
			log.Error("twmp: sweep abandoned turns", "err", err)
		}
	}
}

// sweep expires the leases of servers that no longer hold their lock.
// Their next taker restores the game from its last save, as after any
// expiry.
func (p *Presence) sweep(ctx context.Context) error {
	rows, err := p.pool.Query(ctx, `UPDATE universe_turns t SET expires_at = now()
		WHERE t.server_id IS NOT NULL AND t.expires_at > now()
		  AND NOT EXISTS (SELECT 1 FROM pg_locks l
			WHERE l.locktype = 'advisory' AND l.granted AND l.objsubid = 2
			  AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database())
			  AND l.classid = $1::oid AND l.objid = t.server_id::oid)
		RETURNING t.universe_id::text, t.user_id::text`, int32(presenceClass))
	if err != nil {
		return err
	}
	type freed struct{ universe, user string }
	var all []freed
	for rows.Next() {
		var f freed
		if err := rows.Scan(&f.universe, &f.user); err != nil {
			rows.Close()
			return err
		}
		all = append(all, f)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, f := range all {
		log.Info("twmp: freed a turn its server left behind", "universe", f.universe)
		if p.freed != nil {
			p.freed(f.universe, f.user)
		}
	}
	return nil
}
