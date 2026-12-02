// Package testdb gives integration tests a real Postgres, as kit's
// testdb does. Tests call Open(t); migrations run once per process. If
// no database answers, the test is skipped rather than failed, so
// `go test ./...` still works on a machine without Docker.
//
// Start one with `make -C twmp up`. Tests share the database and never
// truncate it: each test makes its own users with unique emails and
// handles (see Unique), so runs don't interfere.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/twmp/internal/db"
)

var (
	once    sync.Once
	pool    *pgxpool.Pool
	initErr error
)

// URL is the test database. It deliberately ignores DATABASE_URL so a
// shell set up for a real deployment can't point tests at it.
func URL() string {
	if u := os.Getenv("TWMP_TEST_DATABASE_URL"); u != "" {
		return u
	}
	return "postgres://twmp:twmp@localhost:5491/twmp?sslmode=disable"
}

// Open returns the shared pool, or skips the test if there's no database.
// Callers must not close it.
func Open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		pool, initErr = db.Connect(ctx, URL())
		if initErr == nil {
			initErr = db.Migrate(context.Background(), pool)
		}
	})
	if initErr != nil {
		if os.Getenv("TWMP_TEST_REQUIRE_DB") != "" {
			t.Fatalf("testdb: %v", initErr)
		}
		t.Skipf("no test Postgres (%v); run `make -C twmp up`", initErr)
	}
	return pool
}

// Unique returns a short random suffix for test emails and handles.
func Unique() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Fresh returns a pool on a brand-new, migrated database that is dropped
// when the test ends. Use it when a test needs to reason about global
// counts (e.g. "the last admin"), which the shared database can't give.
func Fresh(t *testing.T) *pgxpool.Pool {
	t.Helper()
	shared := Open(t)
	ctx := context.Background()
	name := "twmp_test_" + Unique()
	if _, err := shared.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("testdb: %v", err)
	}
	cfg, err := pgxpool.ParseConfig(URL())
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		p.Close()
		_, _ = shared.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})
	if err := db.Migrate(ctx, p); err != nil {
		t.Fatalf("testdb: %v", err)
	}
	return p
}
