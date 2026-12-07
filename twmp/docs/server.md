# Server design

How twmp runs games so that a universe costs almost nothing unless
someone is playing, even with thousands of them. Sandboxing (worker
processes, the emulator's CPU limit) is in [sandbox.md](sandbox.md);
storage rules are in `twmp/CLAUDE.md`.

## A universe at rest

* Storage: the latest snapshot and each session's recording (inputs
  and clock ticks; small).
* A snapshot (`twmp/internal/snapshot`) holds only what differs from
  the pristine 1.03d install, plus a manifest naming that install by
  digest and listing any of its files the game deleted. Restoring copies
  the install and overlays the snapshot, giving the directory back byte
  for byte. The install is stored once per digest as `bases/<digest>.zip`
  (about 450 KB, shared by every universe and never expired) and
  unpacked once per server into a cache.
* Measured (December 2026): a whole banged game directory zips to
  496 KB; its snapshot is 23 KB. 93 install files (1.15 MB) are
  unchanged; 12 differ or are new, and TWDATA.DAT (214 KB raw, 20 KB
  packed) is nearly all of it. Five days of EXTERN add about 0.2 KB.
  zstd -19 would pack it to 18 KB and xz to 17 KB; not worth a new
  dependency and a non-standard zip method, so it's deflate at best
  compression (5% smaller than the default).
* Mods add their programs and docs to the game directory, and those
  count as changed: with Roaming StarDock, Bank, Crystalline Entity,
  Romulan and TW Events on, a snapshot is 150 KB, 126 KB of it the mods'
  own files (TW Events' EXE alone is 74 KB). When twmp runs mods, make
  the base the install plus the enabled mods' files.
* Universes banged before snapshots have a whole-directory zip as
  their initial blob (no manifest); restoring unpacks it as it is.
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
should take well under a minute. Bots must catch up in an order fixed by
the date (`rivals.Order`, rotated daily so no bot always plays first)
so the result is deterministic.

## Turns as built (December 2026)

`twmp/internal/turns` does waking up and catching up. Where it differs
from the plan above:

* The game's calendar is the host's plus the per-game offset, so the
  days a universe sat idle have already passed on it. Moving the offset
  on a day per missed night (Next day) would put the game ahead of real
  time. Catch-up instead runs each missed night on its own past date
  (`game.Session.CatchUp`, which twvault can use too), oldest first,
  using `.tw-maintenance` (the last night run, in the snapshot) to count
  them. It is capped at the retention period in days (30 when games are
  kept forever).
* Catch-up runs when the player presses Play, inside their turn, with a
  line per night on their screen; not in the background on page open.
  It takes a few seconds for a week.
* The lease (`universe_turns`) lasts 10 minutes and the live turn
  refreshes it every third of that, so a crash frees a universe within
  10 minutes. Separately a turn hangs up after 15 minutes without a key,
  after 2 hours in all (the time left the drop file gives the game), or
  when the game uses 5 minutes of CPU; programs run at `MaxBusy` 0.5.
  A holder whose lease was taken over saves nothing.
* Each turn saves a new snapshot, `universes/<id>/snap-<seq>.zip`;
  `universes.latest_blob` names the newest (NULL: still the initial
  blob). No recording yet.
* Turns run in the twmp process, not a worker process.

## When the day ends (December 2026)

A TradeWars day gives every trader fresh turns, all at once, and it is
the game's date that does it (the game compares it with the day they
were last on), not EXTERN. By default a universe's day turns at the
host's midnight, as on a BBS. Its creator can instead end the day **when
every player is done, or after N hours** (1 to 168, default 24),
whichever comes first, so a small group that plays quickly needn't wait
for midnight. It can change any time (Settings on the game page).

* A player is done when a call ends with no turns left or their ship
  destroyed, or when they press **Done for today** with turns to spare.
  Bots never hold a day up: they play inside the night.
* In this mode twmp keeps the game's date in Postgres
  (`universes.game_day`), not in the snapshot, because the day can end
  between turns. Each turn pins the restored game's calendar to it
  (`game.PinCalendar`) before catching up, so the first turn of a new
  day runs its night and refills everyone's turns. Without a pin the
  host's midnight would turn the game's days as well, and a player who
  didn't play between an early end and midnight would lose a day.
* The deadline runs from when the day began (`day_started_at`), not
  from midnight. Nothing runs on a timer: a deadline that passed is
  counted the next time the day is read (`universes.RollDay`), one day
  per deadline, like missed nights.
* The first turn after switching on reads the game's own date as day
  one. Switching back to midnight unpins without turning the date back
  (`game.UnpinCalendar`): a game ahead of the host stays ahead by an
  offset.
* Settings counted in game days (deleting idle traders, a game's
  length) run faster in real time in a quick game. The deadline bounds
  how fast: no day is shorter than it unless everyone has played.

Not built yet: telling players a new day has begun (email, as for
waiting players).

## Rolling turns (December 2026)

A game's creator picks its turns when making it: **classic** (the
default), 1.03d's own day of turns on the first call after midnight, or
**rolling**, where turns come through the day and bank up.

* A rolling game's Big Bang patches the game's refill out (the
  `rolling-turns` mode in `internal/tw103d/fixes`, listed in
  `universes.fixes`; docs/tw103d-edits.md). The mode is fixed when the
  game is made: adding or removing the patch later would change every
  trader's turns mid-game.
* Each call, after the calendar is set and the missed nights run and
  before the game starts, twmp adds to the caller's own record (through
  `internal/tw103d/rolling`):
  `turns = min(cap, turns + share × turns_per_day ÷ 24 × hours)`, where
  `share` is their ship's share of a day (Merchant Cruiser 1, Scout 2,
  Colonial Transport 0.583) and the cap is `bank_days × share ×
  turns_per_day`, at most 32,767. `bank_days` is 1 to 3 (default 2).
* Turns come in whole refresh intervals (`grant_hours`: 1, 4 or 24),
  counted from `universe_members.turns_granted_at`, which moves on by
  just the time the whole turns granted are worth, so neither the rest
  of an interval nor a fraction of a turn is lost. It is saved with the
  call's snapshot, in the same transaction: a call that isn't saved
  grants nothing.
* The first call that finds the trader only starts the clock (a new
  trader already has a day from the game). A trader not made yet is
  left alone. A destroyed trader gets nothing and their clock restarts:
  the game gives them a fresh day when they come back. A full bank also
  restarts the clock, so time spent full isn't paid out later.
* A trade-in still cuts turns to the new ship's day, as in 1.03d.
* The day still ends at midnight (EXTERN, idle deletion, the daily
  experience bonus): a rolling game can't end its day when everyone's
  done, and has no Done for today. The database refuses the mix.
* Bots (rivals) don't get grants yet.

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
