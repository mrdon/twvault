# Server design

How twmp runs games so that a universe costs almost nothing unless
someone is playing, even with thousands of them. Sandboxing (worker
processes, the emulator's CPU limit) is in [sandbox.md](sandbox.md);
storage rules are in `twmp/CLAUDE.md`.

## A universe at rest

* Storage: the latest snapshot (a zipped 1.03d universe is about
  500 KB) and each session's recording (inputs and clock ticks; small).
* Postgres: the universe row, members, settings, mods, the turn lease,
  and `last_active_at`.
* Nothing running: no process, no memory, no timers.

## Waking up

When a player presses Play:

1. Take the turn lease (one per universe; 1.03d is single-node anyway).
2. Restore the latest snapshot into a local working directory. That
   directory is a cache, evicted oldest-first to a disk budget.
3. Catch up (below).
4. Start a worker process for the session; play over a WebSocket.
5. On hang-up, write the new snapshot and recording as blobs, release
   the lease; the worker exits.

Catch-up can start in the background as soon as a player opens the
game's page, so it's usually done before they press Play.

## Catching up missed days

Nightly maintenance, mods and bot turns don't run on a timer. When a
universe wakes, it runs every missed day in order, one at a time:
advance the game's calendar a day (the per-game day offset from Next
day), run EXTERN, then the enabled mods, then the bots' turns for that
day. This makes on-demand play behave exactly like a server that ran
every night.

Decided (December 2026): always catch up faithfully, however long the
gap. If the host set "delete idle traders after 7 days" and nobody
played for 10, the universe comes back wiped: that's the configured
behaviour, as on a real BBS. Retention bounds the gap, since a game
untouched longer than `TWMP_GAME_RETENTION_DAYS` is deleted.

To measure: one EXTERN plus mods per day, so up to 14 days by default
should take well under a minute. Bots must catch up in a fixed order
so the result is deterministic.

## Retention

Idle games are deleted after the retention period (default 14 days, `0`
keeps games forever).
Activity is creating, Big Bang, joining, and (once it exists) playing.
An hourly sweep deletes idle games, their blobs and scratch directories,
and orphaned blobs a failed delete left behind. Games waiting for or
running their Big Bang are never deleted.

Caps: games per user (default 3) and games on the server (default 1000;
`0` means no limit for either). Retention and both caps are admin
settings (Sysop → Settings, `internal/sitecfg`), read on each use so a
change applies at once; their environment variables only set the
starting values. With retention they bound disk use
and Big Bang CPU: a full server frees up as idle games expire.

## Other costs

* Creating a universe is about 18 s of CPU (Big Bang): through the job
  queue, 1-2 at a time, with per-user quotas.
* Replays are about 0.3 s per session, on demand; rendered clips are
  cached.
* Highlights are tagged from events once, when a session ends.
* The twmp server itself is one small Go process plus the shared
  Postgres.

## Open questions

* Does 1.03d's EXTERN catch up on its own after missed days? It stores
  its last run date. Irrelevant if we always run one per day, but worth
  knowing.
* Mods that seed their random numbers from the clock (HooMan!, Q) need a
  clock that moves during unattended runs, or every catch-up day looks
  the same.
