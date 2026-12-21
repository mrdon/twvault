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
* New games are set in 1992, the year 1.03d came out (`universes.CalendarYear`, `game.SetYear`
  before the Big Bang): a fixed era of days behind the host's calendar,
  so each host midnight is still a game midnight and 1.03d's stardates
  read "MM/DD/04". `universes.day_offset` then holds the game's whole
  distance from the host's date (`game.HostOffset`), negative. Games
  made before that stay on the host's year: moving a game already
  played into the past would put its own dates (traders' last days on,
  the last night run) in the future.
* Catch-up runs when the player presses Play, inside their turn, with a
  line per night on their screen; not in the background on page open.
  It takes a few seconds for a week.
* The lease (`universe_turns`) lasts 10 minutes and the live turn
  refreshes it every third of that, so a crash frees a universe within
  10 minutes. Separately a turn hangs up after 15 minutes without a key,
  after 2 hours in all (the time left the drop file gives the game), or
  when the game uses 5 minutes of CPU; programs run at `MaxBusy` 0.5.
  A holder whose lease was taken over saves nothing.
* A crash doesn't lose the call (`turns/salvage.go`). The game writes
  its files to the turn's working directory as the player plays, and
  the turn keeps what its save needs beyond them (turns left, how the
  game ended, the pinned day, a rolling grant, whether the missed
  nights are done) in `turn-<token>.call` beside it, rewritten
  atomically as the game's events change it, never on a timer. At
  startup (`CleanWorkDir`), when the presence sweep frees a dead
  server's lease, and before any call takes a game's lease, leftovers
  are settled: a lease another server still holds (the old container
  during a deploy) is left alone with its files; an abandoned one
  (expired, or its server's presence lock gone) is claimed with its
  own token and its call saved as a clean end would (no rivals: they
  play after the next clean end); a lease taken over, or a deleted
  game, has its files removed. A call caught during the missed
  nights, with no state file, or whose data files are missing or
  shorter than at its start is not saved and the game goes back to
  its last save, logged as an error. Leftover fast forwards are
  dropped: they are all or nothing. The crashed call's recording and
  helper files are dropped.
* A restart doesn't drop a call either (`turns/suspend.go`,
  `turns/resume.go`). Every call is recorded (docs/replay.md). On
  shutdown each live call is suspended at its next prompt
  (`dos.Machine.Suspend`, stopped where it is after 5 s): the game sees
  nothing, its files, recording and state file stay, and its lease is
  marked suspended (`universe_turns.suspended_at`, migration 00038), with
  no server and an expiry `ResumeWindow` (10 minutes) away. The page is
  closed with 4013 and calls back by itself, retrying for 90 s while the
  old server finishes or the new one comes up. The player's next call
  takes the suspended lease and rebuilds the game by replaying the
  recording headless onto a screen model, then goes live where it was,
  recording on into one recording of the whole call, and sends the
  screen as one repaint. No maintenance runs; the CPU budget and the
  helper's event stream start once live. A rebuild that fails (a replay
  that diverges because the emulator changed, or a hang-up while it
  catches up) saves the call as suspended and says so. Calls through a
  period helper's PC (not recorded) and calls still in their missed
  nights are hung up as before. A suspended call nobody comes back to
  is salvaged, as left at its prompt, by the next look at its folder
  after the window: a startup, or anyone opening that game. Nothing
  runs to expire it.
* A player who calls again while their own call is live on this server
  (a reload, or a second window) takes it over: the old socket closes
  with 4012 "Opened in another window.", its game hangs up and saves
  as for a browser leaving, and the new call opens as soon as the
  lease is free (`web/play_takeover.go`, up to 90 s). The play page
  shows the terminal, not "This game is open in another window",
  which stays for a lease held by no live call here. The game page's
  Play here (`POST /games/<id>/here`) does the same from outside the
  call, and first saves a call of theirs a restart paused as left.
* Each turn saves a new snapshot, `universes/<id>/snap-<seq>.zip`;
  `universes.latest_blob` names the game's current one (NULL: still the
  initial blob). It is usually the newest, but not after the owner
  loads a save ("Saves", below). Numbers come from
  `universes.snapshot_seq`, which only counts up.
* Turns run in the twmp process, not a worker process.
* Each call's end writes one `universe_turn_log` row, in the same
  transaction as the save (`turns.lease.finish`): `universe_id`,
  `user_id`, `ended_at`, and since migration 00024 `started_at` (when
  the call took the lease, `universe_turns.taken_at`), `turns_used`
  (the game's turns left at the first status it showed minus at the
  last; NULL if it showed none, or the count rose) and `helper`
  (`none`, `kelvin` when the play page ran Kelvin Helper, or a period
  helper's key such as `twhelp`). Older rows have NULLs there. Rivals'
  turns are not calls and are not logged. Sysop → Activity
  (`/admin/activity`, `internal/activity`) reads it, with sign-ups and
  the live leases; nothing is collected on a timer.

## Email me when it's free (December 2026)

A member who finds someone else on a game (on the game page or the play
page) can press "Email me when it's free", and cancel it again. Each ask
is a row in `universe_waiters` (one per player and game) and gets one
email. Only members can ask. A private game's page is a 404 to anyone
else. Asking about a free game, or about your own call, does nothing.

* **Free** means nobody holds the turn lease. Rivals play while the
  lease is still held after a call, so the game counts as busy until
  they finish. It means the same in classic and rolling games. The
  email doesn't check whether the player has turns left: they asked.
* **When:** the email goes out when a call ends (`turns.Service.Freed`,
  then `waiting.Notifier`), with no delay, timer or sweep, so nothing
  runs while nobody plays. The caller's own ask is dropped first: nobody
  is emailed about their own call. Every other ask is then deleted and
  emailed in one statement, and only if the game is still free, so two
  servers can't both send the same email. Asks from people who are no
  longer members or are disabled, and asks on a game that's over, are
  deleted without an email.
* **Fairness:** everyone who asked is emailed at once and the first to
  call in gets on. The rest find it busy and can ask again. There's no
  queue.
* **Gaps:** a lease left to expire (the server died mid-call) emails
  nobody until the next call on that game ends. A restart between the
  hang-up and the send can drop that round of emails, though the asks
  stay. A failed send isn't retried.
* With no SMTP set (dev), the email is logged and printed to stderr like
  the sign-in link.

## When the day ends (December 2026)

A TradeWars day gives every trader fresh turns, all at once, and it is
the game's date that does it (the game compares it with the day they
were last on), not EXTERN. By default a new classic game's day ends
**when every player is done, or after N hours** (1 to 168, default 24),
whichever comes first, so a small group that plays quickly needn't wait
for midnight. Its creator can pick the host's midnight instead, as on a
BBS (a rolling game always has midnight). It can change any time
(Settings on the game page).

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

## Fast forward (December 2026)

Nobody need wait for the next day once everyone has had this one. The
game page shows members **Fast forward 24 hours**; any member may press
it once every member has played at least one call since the game's day
began, whatever turns they have left (`universes.ForwardState`;
`turns.Service.FastForward`, behind the lease, so never while someone
is on). Until then the button is grayed out and names who it waits for.

* "Played today" is `universe_members.out_day`: the game date of the
  member's last saved call, written by every call's save (migration
  00027 only records the column's new meaning). The page compares it
  with the game's date: the host's plus `universes.day_offset`, or a
  hot seat game's `game_day`.
* The same rule in every mode: classic, rolling and hot seat. A hot
  seat game's `game_day` moves on with its calendar.
* A day begins with any rollover, the host's midnight, a hot seat day
  ending, or a fast forward, so after one everyone must play again
  before the next: no run of days with nobody playing, which would only
  feed the rivals.
* The game's creator, its sysop in the BBS sense, can turn it off when
  making the game or on its Edit page (`universes.allow_forward`, on by
  default, migration 00029), say to keep the game on real time. Then
  nobody gets the button and the form is refused.

Pressing the button starts a background job (`internal/forwards`), one
per game at a time (its `forward_jobs` row; a second press is
refused). It runs on its own context, so a closed tab or a proxy's
timeout doesn't stop it, and the server waits for it as it shuts down.
The request waits only for the first step, so a refusal (someone on,
someone yet to play) is still an error page. The game page then shows
its progress instead of the button, reload or not: a log of the steps,
each with its own bar (each rival playing, its bar filling with turns
used of owed, then why it stopped or what went wrong; moving the
calendar; the night; granting turns; done), polled by `app.js`, then
how it ended, with Play. A step with nothing to measure sweeps until
it's done. A job left running that the server stopped touching for a minute
was cut off by a restart; the page says so. The work is all or nothing
(one transaction saves it), so a failed or cut-off fast forward leaves
the game as it was, but for a failed rival's record; the page says
which.

The work after a player's call is a job of the same table
(`kind = 'call'`, migration 00042; `turns.Service.CallEnd`): saving the
game and the helper, each rival's day, saving their moves, saving the
replay. The play page shows its log under NO CARRIER, with Call again
once it's done; the game page shows it while it runs. While the rivals
play, the turn's lease is renewed (`holdLease`), as for a fast
forward: several whole days can outlast one lease.

What it does is what a server would have done in the day, in order:

1. The rivals play the day they are owed in one go (`RivalSlice.Rest`,
   no per-play turn limit and no shared time: each rival plays its
   whole day, one after another, up to 5 minutes each, past which it
   hangs up, keeps what it did and the next plays): in a classic game the rest of
   today, before the night throws their unused turns away; in a rolling
   game a day's grant (`RivalSlice.Ahead`), replacing what they hold, as
   rivals bank nothing.
2. The game's calendar moves on a day (`game.Session.NextDay`: the day
   offset every program, the game's own clock and replays included,
   reads the date through) and that night's maintenance runs: EXTERN,
   then the add-ons.
3. A rolling game's members' grant clocks (`turns_granted_at`) move back
   a day, so their next call grants it, up to their bank.

It is saved as a snapshot with an audit row (`game.forward`), and the
referee looks, as after a call. The game then runs a day ahead of the
host's calendar for good; `universes.day_offset`, saved with every
snapshot, lets the game page tell the game's date without unpacking it.
Only whole days: a partial day would only let the rivals play part of
theirs.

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
* Rivals get their own grant, without a bank ("Rivals", below).

## Port trades (December 2026)

The new-game form's "Show port trades" (on by default) patches the
`port-trade-display` mode into the game at its Big Bang, so sector
displays read "Class 2 (BSB)", as later versions do. It is kept in
`universes.fixes` like `rolling-turns`, fixed once the game is made,
and shown on the game page. The event decoder reads the line either
way, so rivals and Kelvin Helper see the same events.

## Backports (December 2026)

Backports are behaviours from later official versions, patched into
1.03d (`fixes.Backports`; docs/tw103d-edits.md). The new-game form's
Backports section offers each, off by default (`backport=` fields,
`universes.Spec.Backports`); the chosen ones are patched in at the Big
Bang, kept in `universes.fixes` like the modes, and listed on the game
page and in Browse games. The first is `single-step`: the autopilot's
Single step asks "Stop in this sector" at every sector, as 2.0 does.
Kelvin Helper's moves answer Express, so they are unchanged.

## Rivals (December 2026)

A game's creator can add up to 10 computer rivals on the new-game form,
one at a time: a trader name (the handle rules, unique in the game
ignoring case, and not the creator's), a preset (`rivals.Presets`) and,
optionally, the persona's dials (Boldness, Forgiveness, Loyalty,
Chattiness, 0-10) over the preset's. They are stored in
`universe_rivals` (the slot 0-9 is the cap), with a seed per game
(`universes.rival_seed`), and can't be added or removed after. The join
page and the game page list them. A player whose trader name is a
rival's can't join: the game knows traders only by name.

This replaces the plan above of playing bot days in catch-up.

* **Rivals run only because a human played.** No timer, no scheduler,
  no work for a game nobody plays. Right after a player's turn is saved
  (`turns`, `lease.finish` keeps the lease instead of releasing it, but
  only when the hook's `Due` says the game has rivals and *Rival turns
  before a call* is above 0; any other game releases it with the save, as
  before), the
  player's screen ends, and the `turns.Rivals` hook (wired in `main` to
  `rivalplay.Hook`) plays one slice in the same working directory,
  under the game's lock: the rest of each rival's day, its own time
  (`restWall`) each. The turn stays held until they're done, so a
  player pressing Play meanwhile finds the game busy, as with any held
  turn. Tuned for the solo player: they don't wait on it.
* **A short slice first.** A player's first call of a game day (the
  missed nights caught up) starts with a slice before the game runs
  (`Turn.rivalsFirst`, `RivalSlice.Before`), so the day has begun for
  everyone when they arrive: at most *Rival turns before a call* each
  (default 100) in *Time for rivals before a call* (default 10 s) for
  all of them, while the player's screen says the other traders are
  moving. Its records are saved with the player's turn (`lease.finish`),
  its moves are in the snapshot, and the call's recording starts after
  it. A rival that fails is benched; the files stand, as the game
  saved them.
* **Each slice ends safe; a day carries on.** A capped slice plans its
  last turns as a night (`world.Turns`), and the rival keeps its day so
  far in its memory (`brain/today.go`: the focus, the errands and hunt
  done), so a later slice of the day carries on instead of starting it
  over. Days nobody plays are lost to rivals as to the players: a
  player who skips days doesn't come back behind.
* After the slice, a new snapshot is saved with the rivals' changes and
  memories (`.twmp/bots/` in the game directory), with the slice's own
  records in the same transaction; the referee takes a census as after
  a player's turn; then the turn is released. If a rival fails, only
  that rival's day does: it is logged, its game hung up and saved as on
  a dropped carrier (as one out of time), and the others play on in the
  same slice and are saved (`rivalplay/isolate.go`). Only the server
  shutting down drops a slice; the player's saved turn never depends
  on the rivals. The failure itself is kept
  (`universe_rivals.last_error`, `last_error_at`): the failing rival
  sits out the next 6 hours of slices, then is tried again after the
  others.
* **A destroyed rival sits out.** 1.03d keeps a trader whose ship was
  destroyed out until its next day ("You must wait for 1 day(s) to get
  back in."; a day per death, two for a self-destruct). A rival the
  game keeps out (`rolling.Trader.WaitDays`) is owed nothing, is not
  started, and its line says "destroyed, back in N days"; no turns are
  granted or banked meanwhile (a destroyed trader gets a fresh day when
  it restarts). Should one be started anyway, its login ends
  `locked_out` and the day is sat out, not failed.
* **Turns as a player's.** *Rival turns before a call* (Sysop →
  Settings, `sitecfg`) at 0 stops rivals altogether.
  * Classic: the game refills a rival on its first login of a game day,
    as anyone's. Each slice plays up to the limit from what is left, so
    over a game day a rival spends at most its day's turns, however many
    slices that takes.
  * Rolling: the game never refills (the patch), so before a rival
    plays twmp grants its turns (`internal/tw103d/rolling.Update`, its
    own record) by the players' own rule (`turns.RollingGrant`): its
    ship's share of a day for each whole refresh interval since its
    last run (`universe_rivals.last_run_at`), added to what it holds, up
    to the game's bank of days. A player who stays away a few days comes
    back to rivals who got no more of those days than they did; the
    short slice before a call plays from that bank and the rest after.
    A rival without a trader yet is left to the game, which gives a new
    trader a day (its clock starts then); a destroyed one is left alone
    to come back as the game allows.
* **A time budget.** In the short slice all of a game's rivals share
  *Time for rivals before a call* (default 10 s). Each starts with what's left (its `Day.Wall`);
  one with less than 2 s left is skipped, with everyone after it. The
  order is `rivals.Order` turned by a cursor kept with the game
  (`universes.rival_cursor`) instead of the date: it moves on by the
  rivals that had their go, so the first skipped goes first next time,
  and by one when all played, so nobody always finds the ports full.
  A rival stopped by the budget drops carrier, which the game saves.
* Programs run at the turns' `MaxBusy`.
* Rivals race for the game's wins: they get its targets (`Day.Wins`),
  and the referee judges them with the members (progress in
  `rival_victory_progress`; a rival winner in `game_results.winner_rival`).
* Measured on the dev machine: two rivals of 20 turns each took 0.9 s
  (0.44 s each); two of 100 turns (they ran out at 58, the game's 60 a
  day less the reserve) 1.6 s.

## Saves (December 2026)

A solo player can save and reload like a single-player game; only the
game's owner (its creator) can load. On screen these are **saves**; in
the code, snapshots. A load puts **everything** back as it was at the
save, the helper's notebook and the game's date included.

* **Saving** is what already happens: every call's end (or its
  salvage after a crash or restart), the rivals' moves after a call,
  and a fast forward write a snapshot blob. Each also writes a row in
  `universe_snapshots` (migrations 00043, 00044; `internal/saves`) in
  the transaction that makes it the game's latest: its seq and key,
  what saved it (`call`, `salvage`, `rivals`, `forward`), who, the
  game's date, and `state`. The Big Bang's initial blob is save 0
  (`bang`), so loading it starts the game over. There is no Save
  button: the saves page says that hanging up saves.
* **Nothing prunes saves.** Blobs are only removed when the game is
  deleted, so every save stays until then. The owner can give one a
  label (up to 60 characters) to find it again.
* `state` is what the database knows of the game at that save
  (`saves/state.go`): the universe's calendar and day fields
  (`day_offset`, a hot seat game's `game_day` and `day_started_at`,
  `days_played`, `last_day`, `last_day_ends`, `rival_cursor`,
  `ended_at`), each member's `turns_left`, `out_day`, `done_day` and
  `turns_granted_at`, each rival's `last_run_at`, `victory_progress`,
  `rival_victory_progress`, `game_results` (with the owner's choice
  and the endings' facts: victories.md, "When a game is won"), the
  referee's last brief (`victory_briefs`), and every member's helper
  files (`universe_helper_data`: the built-in helper's notebook, period
  helpers' PCs). The referee judges a save after its transaction, so
  once it has, the state is taken again (`saves.Judged`), but only
  while that save is still the latest. Anything new that moves with
  play must be added there.
* **Helper files are kept per save.** `helperdata.Keep` no longer
  drops the blob a new one replaces: older saves name it. A notebook
  kept while nobody holds the game goes with the current save
  (`saves.HelpersKept`); one kept while a call or its rivals still
  hold it is left to that call's own saves, so an earlier save never
  gets notes from after it. Saves made before this (00044) have no
  helper files: loading one leaves notebooks as they are, and its
  confirm page says so.
* **Loading** (`turns.Service.LoadSave`, from the owner's Saves page,
  linked from the game and its Edit page, after a confirm page) takes
  the turn lease, unpacks the save, moves its calendar back by the host
  days since it was saved (`game.SetEraBack`), and packs it as a new
  save, a copy (`loaded_from`) that becomes the game's latest. Then, in
  one transaction with a `game.load` audit row (`saves.Store.Load`), it
  puts the save's `state` back and **freezes time**: the clocks that
  count real time (a hot seat day's `day_started_at`, members'
  `turns_granted_at`, rivals' `last_run_at`) move on by the time since
  the save and `last_day_ends` by the days, so the game picks up on the
  save's date: no missed nights run, nobody is owed turns the save
  didn't owe them, rivals are paced from where they were (their turns
  and memories are in the game's files), and Fast forward waits on the
  same players. The Daily Log (`game_news`), standings and bulletins
  from the next save on are deleted (what the save's own referee and
  news visit wrote is kept), and finished job logs cleared. Members
  who joined after the save keep their membership and start as new.
* **The census history follows the timeline.** The end-of-game
  stats' census rows (`census_history`, migration 00046;
  docs/victories.md, "Stats") are keyed by the save each census was
  taken at, and are read along the timeline: back from the latest save,
  jumping at each load's copy to the save it copies (`loaded_from`).
  So a load leaves out the censuses of what it undid without deleting
  them, and loading a later save back brings them back.
* **Kept on a load:** the newer saves (so a load can be undone by
  loading one; numbers only count up, from `snapshot_seq`), the call
  log, replays and clips of undone calls (what happened stays
  watchable), players' scripts and the helper's look (their own work,
  not the game's), a rival's last failure (operational: it sits out by
  real time), and the game's settings.
* **Races.** A load takes the turn lease only if nobody holds it at
  all (after settling what a crashed call left here, as a call does):
  it is refused while a call is live or suspended for its player, the
  rivals play after a call, a fast forward runs, or a crashed call's
  expired lease waits for salvage, so salvage never saves a call on
  top of a load. It is also refused while a call's job
  (`forward_jobs`, running and touched in the last minute) still does
  the work after the lease is let go: judging, the replay, the Daily
  Log. A player pressing Play during a load finds the game busy, and
  `OpenTurn` reads the latest blob again once it holds the lease. The
  load's working directory is named as a fast forward's, so a restart
  part way drops it and frees the game. Saves made before migration
  00043 are listed (who from their recording) but can't be loaded:
  they kept no state.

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
