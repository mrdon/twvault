# Computer rivals (bots): plan

Plan from December 2026 for letting a sysop add computer rivals to a
universe. The research behind it is in
[rivals-and-fun.md](rivals-and-fun.md) and the bot rules in
[player-research.md](player-research.md); how 1.03d is played, and how
well rivals should play it, is in [bot-playbook.md](bot-playbook.md).
This file is how to build it.

## Requirements

* A sysop adds one or more rivals to a universe and can retire them.
* No LLM. Rivals are ordinary Go code.
* Deterministic: the same snapshot, seed and day give the same keys
  typed and the same resulting files, byte for byte.
* Fair: rivals play through the door like a person, with the game's
  turns, and see only the event stream (fog of war, `docs/events.md`).
  They never read data files and never act during someone else's turn.

## What we borrow

**From Civ V**, whose AI fits this well because it is deterministic,
data-driven and gives each leader a personality:

* **Flavors.** Each leader has integer weights (0-10) such as Offense,
  Expansion, Gold and Defense, randomised a little each game. Every
  decision scores its options and multiplies by the matching flavor.
  We do the same with weights for Trade, Raid, Build (planets),
  Defend, Explore and Hoard, plus personality dials like Civ V's
  Boldness, Forgiveness and Loyalty.
* **Grand strategy, rechecked now and then.** Civ V picks a long-term
  goal (conquest, culture, ...) and only reconsiders it every few turns,
  so the AI doesn't flip-flop. Our rivals pick a focus for the day
  (trade, build, raid, defend, explore) at login and keep it all day.
* **Approaches from an opinion ledger.** Civ V works out an approach to
  each rival (war, hostile, guarded, friendly, ...) from weighted
  opinion. Civ IV showed players the reasons and players liked that
  better, so our ledger entries carry their cause, and the bot's mail
  names it.

**From game AI generally:**

* **Utility scoring** (Dave Mark's utility AI) to pick the day's focus
  and the next goal: score = sum of considerations x flavor. Easy to
  tune, easy to explain in a log line.
* **Small state machines** to carry goals out ("pair trade until the
  holds stop paying", "explore N sectors", "fortify sector X"). The
  pair trader in `examples/pairtrader` is already one of these.
* **Play to lose** (Soren Johnson): visible habits that veterans can
  learn, changed per universe through the seed.

Rejected: search and lookahead (MCTS, minimax). The game is hidden
information, slow to simulate (each step runs the emulator), and
search makes bots hard to predict and explain. GOAP/HTN planners are
more machinery than a handful of goals needs.

## How it fits the server

Bots run in **catch-up**, as `docs/server.md` already plans: for each
missed night, run EXTERN, then the mods, then each bot's day in slot
order. The universe already holds the turn lease, so bots never
overlap a human, and a bot plays at most once per game day, like a
person with a daily turn limit.

A bot's day:

1. Load its memory (below) and its seeded random source.
2. Start a `game.Session` with `Caller.Name` set to the bot's name and
   `Events` set, wired as `examples/pairtrader`'s test does (events in,
   `Log.Command` out). The game's output is thrown away.
3. The brain logs in (creating the trader on day one), plans the day,
   plays until its turns run low or its goals are done, and quits.
4. Save its memory. The snapshot saved at the end of the human's turn
   includes it.

A bot failing (error, timeout, CPU budget) hangs up and logs it; it
never fails the human's turn. Its trader just stops where it is,
which the game handles as a dropped carrier.

Catch-up now happens at the start of a human's turn, so bot days add
to the wait. Measure it. If several bots make waking slow, run the day
after the previous turn saves instead, still under the lease.

## Determinism

* The brain is a pure function of: the event stream it has seen, its
  memory, and a PCG random source seeded from (universe seed, bot slot,
  game date). No wall clock, no `time.Now`.
* Never range over a Go map when the order can change a decision. Sort
  by sector or name; break ties by the lowest sector number.
* The bot's keys go through the input channel into `dos.Input`, so the
  session records and replays like a human's once recordings exist.
* The game's own randomness comes from its clock, which runs at wall
  speed (see "Two engine questions" below). So the brain is tested on
  its own: the same recorded event stream, memory and seed must give
  the same commands. Whole bot days match byte for byte only if the
  engine gains an instruction-driven clock.

## The brain

Layers, a day's flow and packages are in
[bot-architecture.md](bot-architecture.md).

Archetypes to start with:

| Archetype | High flavors | Plays like |
|---|---|---|
| Merchant | Trade, Hoard | Pair trades, buys holds, avoids fights, offers truces |
| Pirate | Raid, Offense | Trades enough to buy fighters, steals and robs ports, hunts weak traders |
| Planet Baron | Build, Defend | Genesis torpedoes, colonists, fighters around its planets |

## Adding rivals

* **Data:** two tables, owned by `rivals/internal/store`.
  `universe_races`: universe, race key, name, leader, name pool,
  doctrine, temperament and voice (JSON), and its origin (a preset key
  or "custom"). `universe_rivals`: universe, slot, race, role, name,
  seed, added by, added at, retired at. No fake rows in `users`.
* **Who:** the universe's creator (they pick its sysop add-ons
  already) on the game page, and admins from the Sysop console through
  `internal/admin`, which audits it.
* **Where:** the new-game form gets a "Rivals" section next to the
  add-ons: pick preset races, rename them or start one from a copy, and
  set how many rivals each brings. The game page lists rivals with the
  players, marked as computer rivals, and lets the owner add more to a
  race, add a race, or retire a rival.
* **Limits:** a sitecfg setting for the most rivals per universe
  (default 4), within 1.03d's player slots.
* Retiring a rival stops its days. Its trader stays in the game until
  the game's own inactivity cleanup deletes it.

## Depends on the events API

Audited against `docs/events.md` in December 2026 (after commit
030fdb2). Other sessions are extending it, so the brain uses only what
exists and gains goals as actions land.

**Seeing (L2 events):** enough for every archetype.

| Need | Events | State |
|---|---|---|
| Own ship, credits, turns, gear | `status` | exists |
| Map, ports, who is here | `sector`, `port`, `course`, `scan` | exists |
| Trades and purchases | `trade`, `buy`, `done` | exists |
| Who hurt me (the grudge ledger) | `notice` (`attacked`, `fighters_destroyed`, `fighters_lost`, `mines_detonated`, `entered_sector`, `ship_destroyed`, `busted`), `combat`, `encounter` | exists |
| What happened to others | `news` (Daily Journal), `rankings` | exists |
| Mail received | `msg` (`private`, `system`) | exists |
| Planets | `planet`, planet notices | exists |

**Acting (named actions):** the gaps are here.

| Need | Action | State |
|---|---|---|
| Move, plot, trade, haggle | `move`, `plot`, `trade` | exists |
| Holds, fighters, shields, gadgets | `buy` | exists |
| Deploy fighters and mines | `deploy` | exists |
| Encounters | `retreat`, `pay_toll`, `attack` | exists |
| Raiding | `steal`, `rob`, `attack`, `attack_port` | exists |
| Land, leave a planet | `land`, `liftoff` | exists |
| **Log in and make a trader** | `send` per prompt, as the pair trader does | works; a `login` action would make it robust |
| **Back to the command prompt** from anything unexpected | none | **missing**: needed so one odd prompt can't strand a rival |
| **Send mail** (taunts, warnings, truces) | none | **missing**: the computer's Send Mail, 160 characters |
| **List traders** | `rankings` event, but no action | **missing**: `rankings` action (computer `L`) |
| **Read the Daily Journal on demand** | `news` at login | enough |
| **Scan, probe** | `scan` event, no action | **missing**: `scan` (density, holo), `probe` |
| **Genesis torpedo** | `confirm` `genesis`, no action | **missing**: `genesis` |
| **Planet work**: colonists from Terra, take or leave product and fighters, claim | `planet` event, no actions | **missing**: `colonists`, `planet_cargo`, `planet_fighters`, `claim` |
| **Bank** | `bank` event, no action | **missing**: `bank` (deposit, withdraw) |
| **FedPolice**: commission, post a reward | notices, no actions | **missing**, low priority |

So the Merchant can be built now. The Pirate needs only mail for its
character. The Planet Baron needs genesis and the planet actions.

Anything missing goes into twvault as a general named action, never
as key sequences inside twmp.

### Two engine questions

* **Registration.** twvault can run 1.03d registered (`1.03d-reg`,
  with `TW_1X_KEY` set), which opens the Shipyards, citadels and photon
  missiles. twmp creates and plays universes as plain `1.03d`
  (`universes.Version`), so they run unregistered today. Switch twmp to
  `1.03d-reg` (and give the twmp app the key) before rivals plan around
  ships or citadels.
* **The clock runs at wall speed.** Each machine has its own clock
  (`Machine.SetClock`, `Machine.Now`), on the game's calendar, and a
  recording journals every tick, so replays are exact. But a live run's
  ticks come from `time.Now()` (`timerTick` in `internal/dos/bios.go`):
  the game sees time pass as fast as the host runs it, and its dice
  depend on that. So the same bot day played twice from the same
  snapshot can come out differently. That is fine for fairness and
  replays. Byte-identical reruns would need a clock that advances with
  instructions executed rather than the wall (an engine option, useful
  for twvault's tests too), and action `timeout_ms` counted the same
  way. Decide whether rivals need that, or only deterministic choices.

## Phases

1. **Runner and Merchant.** The table, add and retire on the game page,
   bot days in catch-up, memory in the snapshot, a Merchant built from
   the pair trader plus exploring and buying holds. Determinism test.
2. **Planner and personalities.** Flavors, daily focus, Pirate and
   Planet Baron as far as the actions allow. A long run test: 30 game
   days, 3 bots, nothing crashes, credits grow, time per day measured.
3. **Memory and mail.** Opinion ledger with causes, warnings before a
   strike, truces, taunts. Needs the mail action.
4. **Habits and difficulty.** Hidden traits, learnable habits changed
   per universe, a difficulty preset (bot count and aggression) shown
   on the universe card, pacing aggression to how often each player
   logs in.

The game master (Ferrengi, news, pacing danger) is a separate piece of
work that comes after this.

## Open questions

* How many player slots does 1.03d have, and how many should bots take?
* Do bot days fit inside the human's wait, or do they move to after a
  turn saves?
* Should a retired bot's trader be deleted at once instead?

## Status (December 2026)

Built: the foundation in `twmp/internal/rivals` (driver, world, agent,
one goal, the day loop, `PlayDay`), as in
[bot-architecture.md](bot-architecture.md). A rival logs in, explores
to a port pair, trades it and quits. Not built yet: races and
personas, the strategist and other goals, memory, voice, storage, the
web pages, and the catch-up hook.

Measured on the dev machine (`TestBenchmarkRivals`, set
`TWMP_RIVALS_BENCH=1`), after the machine started telling the event
log the moment a game waits for input (it used to wait for the next
timer tick, about 55 ms at every prompt):

* A 30-turn day: 7.8 s before that change, 0.53 s after.
* 10 rivals x 50 turns, one after another in one universe: 12.8 s
  (1.3 s each, no CPU limit). About 0.3 s of each day is fixed
  (starting, login, the news, quitting); each turn adds about 12 ms.
* Nearly all of it is now the emulator running the game (25M
  instructions a 50-turn day); production's `MaxBusy` 0.5 would
  double it, so rival days should run at a full core.
* All ten rivals found the same pair and drained it (credits after
  50 turns fell from 12,889 for the first to 1,127 for the tenth):
  rivals must spread out.

Next: races and personas, the strategist and more goals, spreading
rivals across pairs, then long runs of many game days to tune them.
