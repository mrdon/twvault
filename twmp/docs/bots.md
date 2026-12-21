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
missed night, run EXTERN, then the mods, then each bot's day in the
night's order (`rivals.Order`: the slots rotated by the date). The
universe already holds the turn lease, so bots never overlap a human,
and a bot plays at most once per game day, like a person with a daily
turn limit.

The order matters: the night restocks the ports, and whoever plays
first finds them full. In fixed slot order, slot 1 of three merchants
ended 30-day seasons with 1.46-1.73× slot 3's money. Rotating by the
date gives every slot each place equally often, and stays
deterministic. Humans take the lease first come, so no player is
favoured over another; but catch-up plays every bot day before the
first human turn of the day, so bots always get the restocked ports
before any human. Open: play the bot days after the previous turn
saves instead (below), or one bot day after each human turn, so humans
and bots share first pick.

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

### No win condition: balance, not maximising

TradeWars has no win: people play until someone dominates and the rest
give up. So a rival is never tuned to maximise one score. A Merchant
pushed to the limit strips every port it can reach, and then nobody,
human or rival, has anything fun left to do. What keeps a universe
alive is strategies that answer each other:

* Everyone trading: raiding pays. Rob ports, steal, and hunt loaded
  traders.
* Everyone fighting: trading pays. Out-earn them and buy more fighters
  than they have.
* Turtling (planets, citadels, building up ports) outlasts both, and
  gives raiders something to take.

So the strategist, above the archetypes, reads the universe each day
(rankings, the news, whom it has met and what with) and leans its
rival toward the strategy that answers what the others are doing,
within its persona. Tuning works one level down: each strategy's goals
are tuned until they are competent (trading efficient and safe, raids
that pay, planets that grow), and judged in a shared universe, where
draining ports hurts the drainer too. Difficulty and "help the player
win a bit" are then dials on top: turns played, how noisy choices are,
and which habitual mistakes a rival keeps.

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

**Acting (named actions):** all there (rechecked December 2026, after
the Shipyards, the Ferrengi's hail and the StarDock's bounties were
added).

| Need | Action |
|---|---|
| Move, plot, trade, haggle | `move`, `plot`, `trade` |
| Holds, fighters, shields, gadgets | `buy` |
| Ships (registered only) | `ship_specs`, `buy_ship` |
| Deploy fighters and mines | `deploy` |
| Encounters: fighters, a Ferrengi's hail | `retreat`, `pay_toll`, `attack`, `surrender` |
| Raiding | `steal`, `rob`, `attack`, `attack_port` |
| Land, leave, work and claim planets; Genesis | `land`, `liftoff`, `planet`, `claim`, `genesis` |
| Log in, back to the command prompt | `login`, `escape` |
| Mail, the daily log, the rankings | `mail`, `announce`, `rankings` |
| Scan, probe, the computer's map | `scan`, `probe`, `warps`, `explored`, `port_report`, `avoid` |
| Bank | `bank` |
| FedPolice: commission, post a reward; the Underground | `commission`, `police_bounty`, `underground_password`, `underground_bounty` |

So every archetype can be built.

Anything missing goes into twvault as a general named action, never
as key sequences inside twmp.

### Two engine questions

* **Registration.** Settled: rivals are built for registered 1.03d
  only, which production plays (`universes.GameVersion` takes
  `1.03d-reg` when the server has `TW_1X_KEY`). Without the Shipyards a
  destroyed ship is never replaced.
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
   *Started (December 2026):* the persona (flavors, dials, hidden
   trait, ambition), the Strategist's daily focus and the ambition
   layer ([victories.md](victories.md)) are built; trade and explore
   are the foci with goals. Raid, revenge, defend and build are scored
   and logged, and wait for their goals to plug into `brain.Planners`.
3. **Memory and mail.** Opinion ledger with causes, warnings before a
   strike, truces, taunts. Needs the mail action.
4. **Habits and difficulty.** Hidden traits (drawn now; only stubborn
   and turtle act yet), learnable habits changed
   per universe, a difficulty preset (bot count and aggression) shown
   on the universe card, pacing aggression to how often each player
   logs in. The plainest dial is turns a day (`Day.MaxTurns`): a rival
   on half a day's turns plays by the same rules, just less, and
   players can see it.

The game master (Ferrengi, news, pacing danger) is a separate piece of
work that comes after this.

## Open questions

* How many player slots does 1.03d have, and how many should bots take?
* Do bot days fit inside the human's wait, or do they move to after a
  turn saves?
* Should a retired bot's trader be deleted at once instead?

## Status (December 2026)

Win conditions (Most money, Planet bases, Most experience) are built
for players ([victories.md](victories.md)); their default targets are
set so an unhindered merchant or baron rival reaches them in about 30
days, and are placeholders until 30-day seasons measure that
(`TestSeasonVictory`, `TWMP_RIVALS_VICTORY=1 TWMP_VICTORY_DEFAULTS=1`).
Rivals don't react to the bulletins yet.

**Built (December 2026): rivals in live games.** A creator adds up to
10 rivals on the new-game form (name, preset, optional dials); they play
a slice right after each player's turn is saved, in the held turn, with
no banked time and a time budget, and race for the game's wins like
any trader. How and when is in [server.md](server.md), "Rivals"
(`twmp/internal/rivalplay`). It replaced playing bot days in catch-up:
rivals never run for a game nobody plays. Races, retiring a rival, and
the sitecfg cap per universe planned under "Adding rivals" aren't
built: rivals are fixed at creation, at most 10.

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

### Merchant, later in December 2026

Built since:

* **Engine:** the Shipyards (`ship_specs`, `buy_ship`), a Ferrengi's
  hail (`surrender`, and `retreat` flees), and avoiding mined sectors.
* **Rival memory:** each rival keeps a file under
  `<game>/.twmp/bots/`.
* **Pairs:** rivals rank pairs by the credits a turn they are expected
  to pay, from dated port reports (refreshed by the computer's free
  port report before choosing), and pick by seed among those within
  10% of the best, so they spread out. They leave a pair whose ports
  ran low, sell every product aboard a port buys, leave each port's
  product at least 30% full (`PortFloor`), explore when no known pair
  pays well, take small loads once every known pair is down near the floor, and
  haggle `hard`.
* **Shopping:** holds first, a few shields always (mines kill an
  unshielded ship), and fighters only once the rival flies its best
  ship.
* **Ships:** ships are judged by holds × moves a day, counting at most
  60 holds: ports fill only 30-60 holds a dock, so moves earn more than
  holds, and a Merchant Freighter beats a Colonial Transport. Rivals buy ships
  at the Shipyards, and escape out of a pod. The holo scanner and ether
  probes help them explore.
* **Banking:** rivals bank at the StarDock before the day ends, because
  1.03d taxes 10% of the credits aboard at login from 50,000. They
  keep working capital aboard (60 credits a hold and 1,000 over, at
  least `KeepAboard`; shopping for holds spends down to the 60 a hold)
  through every purchase, and draw on the bank when short of it.
* **One way to shop** (`goals/stardock.go`): the Shipyards, the
  Emporium (gear, Genesis torpedoes, detonators, the TransWarp drive),
  the bank, the commission, a class 0 port's holds and fighters and
  Sol's beacon fighters are all the same errand. An unknown or unsafe
  shop, no route, or a refused move ends it for the day; at the
  StarDock it draws on the bank for the price and working capital,
  buys what the credits then cover, logs what it asked and got, treats
  a buy the game turns down as done, and refreshes the ship's state.
  Prices (`goals/prices.go`) are what the rival last paid, else 1.03d's
  list; a ship's are the catalogue's, so a game with other prices is
  read as it is. Ship classes are known by number (the pod 0, the
  Imperial StarShip 9), not name, so renamed classes don't fool them,
  and a ship's Genesis room is its class's limit.
* **Reflexes:** retreat from fighters. A Ferrengi's hail
  (`brain/ferrengi.go`, measured): surrender takes the cargo, and a
  tenth of the holds unless they are full; fleeing costs a parting shot
  of 12-20% of its fighters (shields, then fighters), and it follows
  and hails again; one attack with more fighters than it has (500-1,000
  against 360 lost 354-411) destroys it for 45 experience, some
  alignment and a 20,000-52,000 bounty (about 20,000 net of the
  fighters), while a short attack loses every fighter sent. So a rival
  attacks when one attack's fighters beat the Ferrengi's by
  `FerrengiFight` (1.6× at Boldness 5, a tenth less a point bolder,
  never under 1.3×), flees once a day when its shields take two shots
  and its holds aren't full, and otherwise surrenders. Have the game
  avoid sectors where mines or fighters were seen, and after losing
  the ship reread the game's avoids so the escape pod
  never warps back into the sector that destroyed it. A pod reads the
  Shipyards' catalogue at once to buy its way out.
* **Tuning:** every judgement number is in `rivals/knobs`. Seasons
  run with `TestSeason` (`TWMP_RIVALS_SEASON=1`, `TWMP_RIVALS_KNOBS`
  to try other values). They need registered 1.03d (`TW_1X_KEY`), and
  play with the StarDock shown in the game status (`show_stardock`).
  See "Season harness" below for what they write.

Seasons showed what matters most to a merchant's growth:

1. Finding the StarDock, for a better ship.
2. Not losing the ship: a pod is a 1-hold dead end until the rival can
   afford a ship again.
3. The login tax.

Trading itself was rarely the limit.

Seasons after the pair ranking, Freighters and safety work (net worth
on the last day; five seeds that share one universe):

| rivals × days | before | after | deaths before → after |
|---|---|---|---|
| 3 × 40 | 427k | 2.13M | 6 → 2 |
| 6 × 30 | 294k | 1.24M | 4 → 6 |

* Credits level off near 2M, where the login tax takes a day's profit:
  past that, more money is useless to a merchant.
* Traded products stay about 57% full (31–38% before), so ports aren't
  stripped.
* Play order sets the spread: with 6 rivals, the first earns about 2M
  and the last about 0.7M. Late in a season the last rivals find every
  port at `PortFloor` and stop early.
* The remaining deaths are a day-2 explore into the mined dead end at
  986 by an unshielded ship. Retest on universes that vary by seed
  before tuning against it.

### Traits, raiders and careful traders, later in December 2026

Built since, as [victories.md](victories.md)'s first slice: rivals of
different characters in one universe, some of which hunt the others.

**Personas and the daily focus.**

* **Persona** (`internal/agent`): flavors Trade, Raid, Build, Defend,
  Explore, Hoard and dials Boldness, Forgiveness, Loyalty, Chattiness,
  0-10, from a preset (merchant, careful, reckless, raider, pirate,
  baron) jittered by the universe's seed and the rival's name, so the
  same every day. A hidden trait (opportunist, stubborn, spoiler,
  turtle) and a day-one ambition are drawn the same way. `Caution()`
  is the mean of Defend and timidity (10 - Boldness): merchant 4,
  careful 9, reckless 0-1, raider 3, pirate 2. `Hunts()` is Raid 5 or
  more. No storage or pages yet.
* **Strategist** (`brain/strategist.go`): at login it scores each
  focus as flavor × considerations from the World, tilted by the
  ambition, and picks by a seeded weighted roll among the best three,
  logging why. The focus picks the day's planner (`brain.Planners`):
  trade and explore run the Merchant planner, raid the Raider, defend
  the Merchant ending parked; revenge and build are scored and logged
  and wait for their goals. Every planner runs the same errands
  (`brain/merchant.go`), so banking, shopping and a threatened rival's
  parking never depend on the focus.
* **Ambition** (`brain/ambition.go`): reconsidered every 5 days,
  changed only when another clearly wins; stubborn never changes, but
  only among the wins its persona can work (see "Ambition fit and
  spoilers"). Only
  a scoring input and a log line so far.
* **Goals read the persona** (`goals/persona.go`): how far to explore,
  pairs wanted, how picky about pairs, gear share and the fighter and
  shield split, the shield floor, scouting turns. The merchant preset
  gives the knobs themselves.

**Raiders** (`brain/raider.go`, `goals/hunt.go`, `goals/war.go`,
`goals/prowl.go`). A raid day is chosen only by a persona that Hunts
and carries `HuntFrom` fighters, scored by Raid × ("prey" seen lately
+ "armed"). Rules, in the order a season log shows them:

* **Ships:** each ship's earning (as merchants judge it) and war power
  (fighters one attack sends, up to `WarFighters`, times its odds and
  moves) are taken as a share of the catalogue's best and blended by
  Trade and Raid: raiders fly a StarMaster from day 2 or 3. Merchants
  judge by earning alone.
* **Arming:** once in its best ship, a share of spare credits (Raid/10)
  goes to fighters and shields; the rest is banked. The army is sized
  to its **quarry**, the best-scoring ship it saw in the last
  `ThreatDays` (grudge, experience, evil, holds; its own sightings
  only): what beating it needs (below) plus the guards last seen in its
  sector, unless the hunter's ship fires photons in this game, plus
  `HuntKeep`, within the ship's limit; `HuntArmy` × Raid/10 when it
  knows no quarry that needs more. A pirate facing a thief's StarMaster
  (2,000 fighters, 1,000 shields) carries about 4,120, not a flat 2,500.
  Ether probes come from the Emporium: `HuntProbes` × Raid/10 a day
  (twice that in a ship with no long range scanner), at most the 25 any
  ship holds and what `ProbeSpend` per mille of its wealth buys,
  topped up once armed whenever it is down to half.
* **A ship for the quarry:** a hunter marks down a ship that can't
  carry its quarry's army by Boldness fifths of the share it can't
  carry (never below a tenth): a pirate leaves its StarMaster for a
  BattleShip (10,000 fighters, odds 1.6) when the quarry sits behind
  2,000 guards, or for a Missile Frigate when photons are on (its
  photon puts the guards out of action, so it needs only the ship's
  own fighters). Photons are off in 1.03d unless the sysop sets a wave,
  and only the Missile Frigate and the Imperial StarShip carry them.
* **After an attack that killed fighters** the target's shields count
  as gone (they absorb first): counting a StarMaster's 1,000 again had
  a pirate break off a thief it was beating.
* **A ship that lives through an attack warps out** to a neighbouring
  sector ("Bob Def warps out of the sector!", measured 641 to 809), so
  a second attack where it was finds nothing. The hunter follows: it
  looks in the neighbours it may hunt in, nearest first, and attacks
  the thinned, unshielded ship where it finds it. One attack is at
  most the ship's per-attack limit (a StarMaster's 2,000), so a thief's
  StarMaster (2,000 fighters, 1,000 shields) never dies to the first.
  Seasons (thief, pirate and merchant, 20 days, December 2026): the
  pirate arms to 4,121 for the thief, attacks on a lapse night and
  follows it; one season killed it in the neighbour it warped to (loot
  3.6M).
* **Same-day arming** (`goals/arm.go`): a hunter that finds a ship
  worth hunting too strong only for the fighters it carries goes to
  buy them the same day, if the shop errand would buy enough with the
  credits aboard (the army above), its ship holds them, the ship was
  seen today, and the trip (to the nearest class 0 port and on to the
  ship) is at most `ArmTrip` × Boldness/10 turns and fits in the turns
  left after the attacks, the bank and parking. It first takes any ship
  it can beat now, then ends the hunt ("arming for"), shops, and hunts
  again for that ship only, with the hunt's unspent turns. Before, a
  pirate met the thief still carrying 2,500, armed after the hunt, and
  traded the day out; by the next morning the thief had cloaked again.
  With a quarry seen today, fighters may take the whole Raid share of
  spare credits, not three quarters: trips that would have come back a
  few hundred short (3,119-3,789 of 4,121) were the usual refusal. A
  bigger ship stays the next day's choice: a trade-in leaves the
  fighters with the old ship. Seasons (thief, pirate and merchant, 20
  days, seeds 7-19): the pirate killed the thief 1 time in 5 seasons
  at 10% lapse and 3 at 30% (none before); 2 of the 4 kills were
  same-day arming trips of 9-10 turns.
* **A hunter doesn't trade down** to a ship that carries fewer
  fighters than the one it flies while armed: the fighters go with
  the trade-in (a pirate filled a BattleShip for a guarded thief, then
  traded it back for a StarMaster the next day, losing about 800,000).
* **Hunting**, first thing on a raid day, for up to Raid ×
  `HuntPerRaid` percent of the turns: it lists the rankings
  (experience hints at wealth), then picks a ship seen today outside
  FedSpace (1-10 and any "The Federation" sector, the StarDock's
  included), not in a pod, not mined, and beatable: its fighters ×
  odds plus its class's most shields, over the hunter's odds, ×
  `HuntMargin`/10. Grudges first, then experience and holds, then
  distance. It attacks with all but `HuntKeep` fighters until the ship
  is destroyed, it is losing, or `HuntRounds`. A victim rests
  `HuntRest` days (7). With no target it prowls (`goals/prowl.go`,
  `goals/probe.go`): probes first, which cost no turns. Each goes to the
  sector whose course from here (over the warps it knows) shows the
  most it hasn't looked at today: where a trader was seen in the last
  `ThreatDays` and the sectors a move or two round it (traders park
  near where they work; evil ones count more), the ports of known
  pairs, bubbles and corridors (where ships hide overnight), any other
  sector a little; never through fighters seen, which destroy a probe.
  When no course would show much (about a lane of quiet sectors), it
  sends no more. Only then does it walk: trips first to where each trader was seen lately,
  then to the ports of known pairs, with a holo scan at each stop, for
  `ProwlTurns`, or `ProwlProbed` tenths of it once probes have looked.
  A ship that warps out after an attack is looked for next door by one
  holo scan, or a probe to each neighbour, before any move.

  Ether probes, measured in 1.03d (rival lab, December 2026): a ship
  holds 25, whatever its class ("Your ship can only carry 25 probes"),
  and loses them at a trade-in. A probe reports each sector it enters
  and self-destructs at its destination; fighters in a sector it enters
  destroy it, any number and mode ("Probe entering sector : 846" then
  "Probe Destroyed!"), and their owner gets `probe_destroyed`. The
  `scan` event doesn't say where it died, so the hunter reckons it from
  the course it expected (or, when the game's course left that one,
  notes the last sector reported) and for `GuardDays` sends no probe
  through there, nor to any sector at least as near by way of it: the
  game plots courses over warps the hunter may not know.
  Players take turns, so no ship moves while the hunter plays: a ship
  a probe shows is where the hunter will find it. Guards are fair game with
  `GuardMargin`/10 × their number to spare: it dares the sector
  (`World.Dare`) and fights them at the encounter.

**Careful traders** (`goals/park.go`, `world/threat.go`). Behaviour
scaled by Caution, triggered only by a threat, so caution costs
nothing while nobody hunts:

* **Threat** (`World.Menace`): anyone who attacked the rival within
  `GrudgeDays`, and anyone the news (the Daily Journal every trader
  reads at login) says destroyed something within `ThreatDays`, taken
  to bring `WrongedThreat` (1,000) fighters or what it was seen with.
  A rival of Caution `WaryFrom` (7) or more also fears strangers seen
  with more than `ArmedFrom` (400) fighters or in a warship: careful
  traders arm too, and if every merchant feared them, caution spread
  through the universe and merchants traded down into StarMasters.
* **Defence:** fighters aboard up to Caution tenths of the threat,
  within the ship's limit, bought before the shield floor and on the
  same trip as holds (parked, fighters are the guards; a hunter counts
  a class's most shields whatever the ship carries), even while saving
  (not when a new ship is in reach).
* **Ship:** under threat a ship's score is marked down by Caution
  tenths of the share of those fighters it can't carry: a careful
  rival leaves its Freighter for a StarMaster; a merchant keeps it
  unless a known killer was seen with thousands.
* **Parking:** at the day's end (or when trading runs dry early) it
  moves up to Caution/2 sectors to a quiet spot (no port, off its
  pair, nobody seen near, a dead end if there is one; never a sector
  with another ship in it, as guards stop ships coming in, not one
  already there) and leaves its fighters guarding the ship (at least
  50; fewer stop nobody and wall a lane for good if the ship is lost);
  next morning it recalls them. A defend-focus day parks even with no
  threat. Guards fight about 2:1, and a hunter needs `GuardMargin`/10
  of them: 900 careful guards turn away a pirate's 2,500.
* **Vanishing guards:** in some sectors guards left overnight are gone
  by morning with no fight reported (emulator probes: sectors 441 and
  159 of the seed universe each time, 14, 50 and 651 never; the cause
  is unknown). A rival that recalls less than half
  its guards with no fight reported never parks there again.
* **Danger from guards fades** after `GuardDays` (2), or parked ships'
  guards wall off lanes for good.

FedSpace is no hiding place overnight: every ship left in 1-10 or the
StarDock's sector, armed or not, is towed out at the night's
maintenance to a random sector (emulator probe, December 2026). That
hides it, but the rival starts far from its pair, so careful traders
park near their pair instead.

Seasons (rival lab, 20 days, seeds 7 11 13; mean net on the last day):

| rivals | raider / pirate | careful | merchant | reckless | kills |
|---|---|---|---|---|---|
| 3 merchants | | | 2.10M | | 0 |
| raider, careful, reckless | 2.43M | 1.65M | | 1.45M | 2 |
| careful, raider, reckless | 3.01M | 1.63M | | 1.09M | 4 |
| pirate, careful, merchant, reckless | 2.68M | 1.27M | 1.26M | 0.66M | 10 |

Four merchants alone earn about 1.68M each. Before raid days came from
the Strategist and careful traders parked, raiders reached 3.5-5.6M and
merchants fell to 0.55-0.77M. Careful traders were destroyed twice in
nine seasons' worth of rivals, reckless ones twelve times; the first
kill comes unwarned. Spreads are wide (±30% on a three-seed mean).



### Lanes, planets and the evil path, December 2026

Three lab branches merged (lanes, planets, evil), on top of the fix for
`World.Age` that made every evening season's hunters blind (dates
compared as calendar dates, not a UTC midnight against local time).

* **Lanes and hiding** (`world/lanes.go`, `world/bubbles.go`,
  `goals/hide.go`, `brain/breach.go`): lanes charted with one plot per
  course (never a sweep), bubbles and two-entrance spots believed from
  the warps seen, one back-door test with the course plotter for both a
  parking spot and a planet's site, cloaks for careful rivals with
  credits aboard, photon play when the sysop turns photons on, guards
  broken through or paid, density scans.
* **Planets** (`goals/estate.go`, `brain/builder.go`): Genesis in a
  base site (`world/sites.go`), colonists, citadels, the untaxed
  treasury (no cap by default: `TreasuryCap` 0),
  the commission, the Imperial StarShip, TransWarp.
* **Evil path** (`brain/thief.go`, `goals/evil.go`): the steal focus
  for an Evil persona (the `thief` preset): planet busts (the same
  Genesis price and steps as building; a busted planet leaves the
  estate), jettisoned colonists, an Underground contract (`goals/bounty.go`),
  then sell-steal. A port that busted it
  is never worked again: 1.03d shows no other trader's bust. Sell-steal
  works one port; with the last-steal backport on, two adjacent ports in
  turn (goals/stealpair.go).
* **Hunting**: a prowl looks first where each trader was seen in the
  last `ThreatDays` (evil traders first), then the pairs' ports. The
  evil top titles ("Galactic Scourge" and up) are decoded, so a thief
  can be attacked. Victims rest `HuntRest` 7 days.

Seasons (rival lab, 20 days, seeds 7 11 13 17 19; mean net on the last
day with treasuries, min-max in brackets):

| rivals | hunter | careful | merchant | reckless | other | kills |
|---|---|---|---|---|---|---|
| 3 merchants | | | 2.02M (1.59-2.48) | | | 0 |
| raider, careful, reckless | 2.39M (2.07-2.81) | 1.74M (1.11-2.08) | | 1.91M (1.70-2.19) | | 2 |
| pirate, careful, merchant, reckless | 2.73M (2.32-3.53) | 1.50M (1.09-1.79) | 1.12M (0.65-1.36) | 0.80M (0.07-1.13) | | 16 |
| thief, merchant, merchant | | | 1.98M | | thief 5.07M (4.74-5.42) | 0 |
| thief, pirate, merchant | 5.63M (2.82-7.80) | | 0.91M (0.46-1.69) | | thief 0.63M (0.08-1.73) | 11 |
| baron, merchant, merchant | | | 2.04M | | baron 2.09M (1.78-2.36) | 0 |
| same, 40 days | | | 2.23M | | baron 3.31M (3.19-3.53) | 0 |

A thief alone with merchants is the richest rival (no login tax below
0 alignment), and the richest prey: with a pirate in the universe it
was destroyed in every seed (6 times), each time with 3-5M aboard, and
the pirate's loot made it the richest. Reckless traders were killed 9
times in the four-rival seasons, careful ones twice, with no deaths.

### Rich rivals cloak and arm, December 2026

A rival carrying a lot sleeps cloaked (`goals/cloak.go`): a 1.03d
cloak is total, 25,000 a night, and a ship carries 5, so one Emporium
trip covers several nights (one per 250,000 aboard). The line is the
credits aboard (the bank and treasuries are out of a hunter's reach):
`CloakAboard` 400k when the rival knows it is hunted (an attack on it, a
killer in the news, armed strangers for the most careful; an evil
trader always, as it carries untaxed cash), `CloakQuiet` 2M otherwise,
leaned by (11 - Caution)² and Hoard: thief 488k, merchant 652k hunted
or 3.3M quiet, reckless 1.07M or 5.4M, careful 100k (the floor). A
rival with a cloak and the cash ends its day parked and cloaked, any
persona; a day that runs out first cloaks where it quits. Rich and
hunted, it also flies a StarMaster (ships that can't carry its army
are marked down in proportion) with `RichFighters` 2,500 x Caution/5
fighters and full shields, and stops buying fighters past that army.

**Only where the game allows it** (December 2026). A creator lets a
game's rivals cloak with *Let rivals use cloaks*, off by default: a
cloaked ship can't be found, and hunting rivals is part of the fun.
Off (`world.NoCloaks`), a rival buys no cloak and never quits cloaked;
past the same line it parks to hide whatever its temper (`Wary`), in a
bubble, dead end or corridor, or sleeps in its citadel. A rival the
Feds protect (`goals.FedSafe`: alignment 0+, under 1,000 experience,
50 fighters or fewer) parks in FedSpace instead, safe until the
night's tow; a stronger ship can be attacked there like anywhere.
With cloaks on, a rival that got rich since its day's outfit trip
makes up to two more trips for its cloak.

**A slice ends as a night does.** Rivals play a day in slices around
the human's turns, and the human plays as soon as a slice ends, so a
capped slice plans with the turns left in the slice (`world.Turns`,
`Cap`): it banks, parks and hides in time, not only at the day's end.
In production (1,000 turns a day, 100 a slice) rivals ended slices
mid-route with 0.8-0.9M aboard, and were killed for it in the next
session.

Seasons (rival lab, 20 days, seeds 7 11 13 17 19; mean, min-max):

| rivals | thief | pirate | careful | merchant | reckless | kills | cloak nights |
|---|---|---|---|---|---|---|---|
| thief, merchant x2 | 4.36M (3.80-4.64) | | | 1.89M | | 0 | thief 77 |
| thief, pirate, merchant | 4.56M (4.02-5.26) | 2.14M (1.98-2.41) | | 1.29M | | 4 (merchants) | thief 78, merchant 2 |
| pirate, careful, merchant, reckless | | 2.57M (1.94-3.06) | 1.65M | 1.10M | 0.71M (0.24-1.61) | 7 (5 reckless) | careful 81, merchant 18, reckless 6 |
| merchant x3 | | | | 2.01M (1.45-2.47) | | 0 | 0 |

The thief was never destroyed (it was in every seed before, at 0.63M);
alone with merchants it pays ~14% of its 5.07M for safety (cloaks, the
StarMaster's fewer moves, its army). Counting armed strangers for
every rival made merchants arm against each other's StarMasters (all
three in one seed), so only deeds count for them.

`CloakLapse` (10%) is the share of nights a rival forgets to cloak,
rolled once a day on its own seeded stream. A 1.03d cloak can't be
broken, so without lapses a rich rival is never caught asleep; it is
meant as a difficulty dial (higher is easier for hunters, human or
rival). The seasons above were measured before it.

### The baron's Imperial StarShip stage, December 2026

A veteran's builder arc: trade pairs until there are planets, a
citadel and a commission, then buy the Imperial StarShip (ISS) and a
TransWarp drive and live more off the planets: colonists from Terra
and the planets' goods to market at a turn a jump (`goals/transwarp.go`,
`goals/sell.go`, `world/transwarp.go`). Builders (`Build` 6+, not
hunters) take it; careful vault keepers and merchants don't.
`StarShipStage: 0` turns it off.

Measured on the emulator (1.03d):

* The drive is the Emporium's `W` (50,000; the `buy` item
  `transwarp`), ISS only. A jump costs 3 fuel ore a hop and one turn,
  and locks only on to the player's own fighters deployed in the
  sector: a planet's own fighters give no lock.
* **No TransWarp into FedSpace**, commission or not: a commissioned ISS
  got "No locating beam found" for sectors 1, 7 and 10, and fighters
  can't be deployed in FedSpace (1-10) or the StarDock's sector, which
  the Federation shoots down even for the commissioned. So every rival
  jumps to a gate: its own fighters in the sector outside FedSpace
  nearest Sol, off the lanes, then warps the last hops.
* **A blind jump into FedSpace always destroys the ship** ("YOUR SHIP
  MATERIALIZED IN A SOLID MASS!"): 280 of 280 into 1, 4, 7, 10 and the
  StarDock's sector, from 2 to 11 hops, for a commissioned ISS and for
  an uncommissioned ISS with the drive alike (the pod lands in the
  target sector). Blind jumps outside FedSpace arrived, 60 of 60. The
  rival never takes one; the `move` action declines it.
* Production per thousand colonists a day on class M: fuel ore 1/3,
  organics 1/7, equipment 1/13, flat up to about 1,000k colonists in a
  group, then falling (1/5, 1/12, 1/24 at 1,250k; equipment none at
  2,000k, where the game takes no more). So a planet holds about 3,000k
  useful colonists; a builder with the drive makes another planet when
  all are full (up to 4). Goods sold for about 49 (fuel ore), 72
  (organics) and 128 (equipment) a unit.
* Alignment for the commission (500) came from tax and Genesis by day
  12-23. Now a builder short of it posts police rewards instead
  (`goals/bounty.go`, below).

What the rival does: commission as soon as alignment allows; the ISS
once it has the planets it wants, a citadel it trusts, and the ship,
drive, holds and `StarShipSpare` counting its treasury (drawn from the
treasury when the price isn't at hand); the drive; beacons
(`BeaconFighters`) at each planet and the gate, charting the lanes
first and dropping a gate whose fighters vanish; then each day up to
`ColonizeTripsISS` colonist trips (fuel ore for the round trip taken
off the planet, which keeps `jumpStock`), sell trips with the planets'
surplus (most valuable first), and trading with the turns left. Gear
for the ISS is capped at `BuilderGear`: filling its 30,000 fighters and
2,000 shields cost 600,000 on the day it was bought.

### Sleeping in the citadel, December 2026

Rivals with a planet (any rival once rich, below) whose citadel
is level 2 or more end the day asleep in it (`remain`, ship trading
off; `goals/remain.go`) instead of parking or cloaking, when the trip
there fits in the turns left: they head there when the turns are down
to the trip plus `BankTurns`, put the surplus in the treasury and
sleep. The ship is in no sector display and costs nothing; a raider
must first destroy all the planet's fighters to land (and face the
quasar cannon at level 3), then evict it. At level 1 anyone may land
and evict the sleeper, so there the rival parks or cloaks as before,
and so it does on a night the citadel is out of reach or anything on
the way fails. A rival with such a citadel buys no cloaks. It wakes on
the planet and lifts off first. `CitadelSleep: 0` turns it off.

Seasons (rival lab, baron and two merchants, 40 days, seeds 7 11 13 17
19, net worth counting treasuries): the baron slept in its citadel on
120 of its 127 nights with one of level 2 or more (from day 14-19);
the other nights the citadel was out of reach and it parked or
cloaked. Its money was unchanged (3.19M with `CitadelSleep: 1`, 3.19M
with 0); it cloaked 20 nights instead of 94. An Imperial StarShip is
never asked whether to allow ship trading: the game exits straight
after yes.

### The warlord, December 2026

A rival whose ambition is Area of control and that doesn't hunt (the
`warlord` preset, and some careful traders and barons that pick the
ambition) builds a realm: its own fighters left in sector after
sector (`goals/realm.go`, `world/realm.go`, `brain/warlord.go`). It
trades as a merchant does; once its holds are full and its ship is
the one it wants, its shopping spends `ClaimShare`% of spare credits
on fighters (the shared buy trip, `realmShopping`), and it marks down
any ship that can't carry a trip's worth, so it flies an Orion (since
"A realm sized by money" below: a StarMaster, all its spare credits,
and trips bound by money and turns). After the day's errands it lists its
fighters once (`deployed`, free) and makes claim
trips while it has a trip's worth aboard: it drops `ClaimFighters`
(more for a defender) in the sector nearest the way from the ship to
its pair and then around the pair (bubble sectors count nearer),
refilling sectors that lost fighters first when they are nearest. It
never claims FedSpace, the StarDock, a lane, a class 0 port's sector,
a beacon or a sector others guard. Its fighters charge a toll (stop
ships, `defensive`, at Boldness 7+; never `offensive`, which would kill
pods and new traders). Its belief is corrected only from what its
sessions show: its own sector displays, the listing, mail about its
fighters.

Measured in 1.03d: fighters about 166 credits each at Sol whatever the
quantity, a turn to buy; deploying costs no turns; fighters off the
lanes and outside FedSpace stay; deployed fighters escape the 10%
login tax; a toll is 5 credits a fighter, named only once the player
asks to pay.

What it changed elsewhere: toll fighters are no longer danger
(`world/guards.go`), as a realm walled off would leave traders no
lanes; `breach` pays a toll it hasn't been told (5 a fighter) when it
is a twentieth of its wealth or less; and `retreat`, `pay_toll` and
`attack` met on an autopilot course answer the game's "Stop in this
sector" (they used to fail `unexpected`, and merchants quit the day).

Seasons (`TestSeasonVictory`, default targets, 30 days; area is
sectors held with 50+ of its fighters, of 1000; "area reached" counts
the 2 days held):

| Season | Seed | Area d10 | d20 | d30 | Area reached | Warlord net d30 | Merchants net d30 |
|---|---|---|---|---|---|---|---|
| warlord alone | 7 | 170 | 502 | 743 | day 14 | 0.45M | |
| | 11 | 203 | 498 | 752 | day 12 | 0.56M | |
| | 13 | 171 | 455 | 689 | day 13 | 0.45M | |
| warlord + 2 merchants | 7 | 130 | 360 | 522 | day 15 | 0.24M | 1.65M, 1.59M |
| | 11 | 133 | 358 | 516 | day 14 | 0.27M | 1.87M, 1.48M |
| | 13 | 134 | 319 | 466 | day 16 | 0.24M | 1.96M, 1.87M |

The warlord spends nearly all it earns on the realm (about 55
fighters a sector, 35,000 fighters by day 27). The default 20% is
reached on day 12-16; about 50% (with 2 merchants) or 70% (alone)
would land on day 30, so the default target is too low for 30 days
rather than the warlord too fast. The merchants beside it pay the
realm's tolls on their routes: 0.6-0.9M each over 30 days (2,200-3,500
tolls). The warlord never recalled fighters to collect them (it does
now: "Tolls" below).
Merchant x3, 20 days, seeds 7 11 13: 1.65-2.38M at day 20 (seed 7
stopped on day 19 at EXTERN.EXE exit 100, the known flake), as
before.

### Tolls, December 2026

Measured in 1.03d (emulator probe: another player's 50 toll fighters
written into a sector record, a trader paying twice, the owner
visiting): a toll is 5 credits a fighter and costs no turns, and an
autopilot course stops at each. The toll never reaches the owner's
credits: it piles up in the sector record (a Real48 after the
fighters' mode) and the owner's `deployed` listing shows it per sector
(`tolls`), with mail for each (`toll_received`). The owner collects
the pile into its credits aboard when it next drops or takes fighters
in that sector ("These fighters have collected 500 credits toll! You
transfer the credits to your ship."), whatever the count, the same
count included, for no turns. Passing through collects nothing.
(What happens to a pile when its fighters are destroyed is untested.)

What the rivals do with it (`world/tolls.go`, `agent/tolls.go`,
`goals/collect.go`):

* **Traders weigh tolls** they have seen (others' toll fighters in a
  sector display, a scan, or the encounter that stopped them, kept in
  `Guards` with their mode). A toll counts `TollWeight`% of itself,
  leaned by Hoard and Caution (merchant 105%, careful 130%, reckless
  65%); a move counts what the pair last chosen pays a turn
  (`TollTurn`, 400, before one is chosen). A pair's round trip pays the
  tolls at its two ports, and the trip there the tolls on its cheapest
  course, so a pair inside a realm is worth less, and one whose tolls
  eat the margin is dropped.
* **Detours:** the autopilot takes some shortest course, so when every
  shortest course the rival knows crosses more tolls than the cheapest
  way (moves at the turn's worth, tolls weighted) and that way is at
  most `TollDetour` moves longer (by Caution: merchant 3), `move` walks
  it a sector at a time. Otherwise it pays (`breach`, as before).
* **The warlord collects:** its daily listing gives each sector's pile.
  On its own errand (`Collect`, `CollectTrips` a day) it goes to the
  pile paying most a move, if at least `CollectMin` and more than
  trading the moves there and back would make, collecting every pile
  it passes; claim trips collect where they pass too.
* **Modes:** toll stays the warlord's choice. Defensive fighters earn
  nothing, and merchants (300 fighters, `GuardMargin` 30) fight 55
  guards and destroy them, which costs area; toll fighters are paid
  instead. Offensive ones kill pods and new traders.

A move that answered the autopilot's "Stop in this sector" with "no"
looped until the action's step limit (twice in 15 seasons), leaving
the game at that question; `unstick` answers it yes, which stops there
at the command prompt. The cause is now known and fixed in `move`
(Walled in, below): a stale course.

Seasons (`TestSeasonVictory` with defaults, warlord + 2 merchants, 30
days, seeds 7 11 13 17 19; main and this change on the same tree;
net is credits + bank + treasuries; tolls are per merchant; seasons
are not reproducible run to run, so single seeds vary a lot):

| seed | area d30 before → after | warlord net | tolls collected | merchants net before | after | tolls paid (each) before | after |
|---|---|---|---|---|---|---|---|
| 7 | 514 → 605 | 0.23M → 0.31M | 1.08M | 5.54M, 3.53M | 6.09M, 2.05M | 3,452, 2,364 | 2,974, 2,586 |
| 11 | 379 → 540 | 1.17M → 0.31M | 1.15M | 6.04M, 3.91M | 7.21M, 3.45M | 2,384, 3,065 | 2,211, 3,547 |
| 13 | 517 → 594 | 0.18M → 0.33M | 1.66M | 4.48M, 4.65M | 3.63M, 4.13M | 3,013, 3,196 | 3,564, 3,731 |
| 17 | 338 → 368 | 1.13M → 2.86M | 1.17M | 5.58M, 5.34M | 3.68M, 5.32M | 2,645, 2,150 | 1,940, 2,639 |
| 19 | 504 → 426 | 0.26M → 1.24M | 0.89M | 3.11M, 5.04M | 6.27M, 3.92M | 3,734, 2,648 | 2,062, 2,467 |
| mean | 450 → 507 | 0.59M → 1.01M | 1.19M | 4.72M | 4.58M | 2,865 (0.80M) | 2,772 (0.76M) |

The warlord collected 1.19M a season for about 420 turns of
collecting trips (2,800 credits a turn, where its trading makes
400-800) and put most of it into fighters: area +13%. Merchants took about 400
detours each (some 200 extra moves a season, under 1% of their
turns), but the realm covers half the universe, so few tolls have a
way round: they paid 3% fewer, and pairs inside the realm still pay
once their tolls (5-8% of a round trip) are counted. Merchant x3, 20
days, seeds 7 11 13: 2.52M (1.69-3.36M), main 2.59M (1.68-3.61M).

### Every rich rival keeps a planet, December 2026

Credits aboard cost a good trader 10% at each login and are a
hunter's loot; the bank holds 100,000. In 20-day seasons three
merchants paid 2.27M each in login tax, a pirate 2.07M, and a thief
lost 3.46M to one kill. So every rival makes a planet once rich, with
the estate's one path (`goals/vault.go` on top of `estate.go`,
`colonize.go`, `haul.go`, `remain.go`):

* **When:** a builder (Build 6+) from `GenesisAt` as before; anyone
  else once its wealth (aboard and banked) passes `VaultAt` (1M; 300k since
  "Money off the ship sooner", below),
  leaned by the persona: Caution counts twice, Build lowers it, Hoard
  raises it (careful 0.21×, merchant 1×, raider and pirate 1×, thief
  0.86×, reckless 1.36×). Its reasons are the tax and hunters: a rival
  below 0 alignment that sees no hunter (and isn't evil by persona,
  which always counts itself hunted) waits for twice that. This
  replaces `VaultMinded`.
* **How far:** a non-builder builds one planet to a level 2 citadel
  (`VaultLevel`: its fighters keep landers off the treasury, and it
  sleeps in it), carrying colonists a level at a time (550k for level
  1, then 1,100k) and hauling the product the planet is shortest of
  after a day of its own making. It spends at most `VaultTurns` (60 at
  Build 5: a merchant 42, a pirate 36) a day on the planet's
  colonists and products, never rests on a build day, and keeps
  trading, hunting or stealing. It banks in the treasury from its
  trusted level (1 below Caution 5; since, 1 unless it knows of a
  hunter) and sleeps in a level 2 citadel
  instead of parking or cloaking. The baron is unchanged.
* **Hunters' float:** a hunter keeps `HuntFloat` (600k at Raid 10)
  aboard beyond working capital, so same-day arming (`goals/arm.go`)
  still has credits to buy fighters with; a day's stash or night in
  the citadel draws it back out when it runs short.
* No `TreasuryCap` by default: a cap only left the rest aboard, taxed
  and loot, which no player would do.

**Alignment is a choice** (`goals/outlaw.go`). Pirates ended the
arming seasons at +850 to +1,700, paying 10% a day: the login tax
itself raises alignment, about 1 per 1,500 credits paid (176,000 paid
gave +118), plus 1 a day; trading does nothing more. Destroying a
ship moves it against the victim's: a pirate gained 186 for a thief
at -210 and lost 146 for a merchant at +258 (and 500 for one far
better). Being good buys the commission (500+), which only a builder
uses (the ISS and TransWarp); being evil frees a trader of the tax and
opens thievery at -100. So a hunter (`Outlaw`: Hunts, not on the
thief's path, no ISS stage) stays below 0 on purpose: above -10 it
jettisons Terra's colonists outside FedSpace (1 a hold, the day's
first jettison; the cheapest act, a dozen turns), and when one
jettison can't bring it back (a good kill) it busts planets as the
thief does (-40 for 40,000 each). Pirates jettisoned 7 times in five
seasons (88 turns) and ended at -96 on average, paying no tax.
FedSpace's protection (alignment 0+, under 1,000 experience, 50
fighters or fewer) never covered an armed hunter, and the evil thief
docks at the StarDock all season unharmed, so nothing was relied on
there. `Outlaw: 0` turns it off.

**Buying alignment at the StarDock** (`goals/bounty.go`, measured on
registered 1.03d, December 2026). The Underground (`U` at the
StarDock, off its menu; the password from the Tavern's grimy trader,
about 2,000 credits, remembered in the estate) takes a point off for
each 250 credits of hit contract, on anyone; its door turns away
alignment 200 and more. The police add a point for each 1,000 credits
of reward on a trader on the Ten Most Wanted List (evil traders
only). So a thief with the experience to steal, and an outlaw above
its line, put a hit on the best-aligned trader in the rankings to
20 below their line (-120, -30), as far as the money above
`BustReserve` goes: a quarter of a planet bust's price a point, so
busts for alignment now stop at the door's 199 and the contract does
the rest. A builder after the commission with the price of the points
on top of what the ISS needs posts a reward on the most evil trader in
the rankings, to 510, and applies the same day. A refused password is
forgotten (the doorman beats, then kills, a repeat) and bought again
next time; the doorman's offer to change it is declined. `Bounties: 0`
turns both off. Unverified: whether the password ever changes by
itself, and what a contract or reward does to its target.

Seasons (rival lab, seeds 7 11 13 17 19; net worth as the referee
counts it, credits + bank + treasuries, mean and min-max; tax is the
login tax paid over the season):

| rivals, days | persona | before | after | tax before → after | planet turns | citadel |
|---|---|---|---|---|---|---|
| thief, pirate, merchant, 20 | thief | 3.59M (1.99-4.24) | 4.06M (3.77-4.39) | 0.03M → 0.02M | 246 | 0.8 |
| | pirate | 1.38M (0.29-2.44) | 2.74M (1.33-4.48) | 2.07M → 0.00M | 154 | 0.2 |
| | merchant | 0.83M (0.49-1.22) | 1.43M (0.37-3.67) | 0.75M → 0.45M | 151 | 0.4 |
| merchant ×3, 20 | merchant | 1.86M (1.34-2.24) | 2.20M (1.45-2.81) | 2.27M → 1.94M | 357 | 1.3 |
| baron, merchant ×2, 40 | baron | 2.56M (2.27-2.77) | 2.70M (2.40-2.88) | 1.96M → 2.03M | 1,852 | 3.0 |
| | merchant | 2.34M (2.01-2.55) | 3.52M (3.34-3.76) | 6.53M → 5.94M | 344 | 2.0 |

Deaths and kills were unchanged (thief group 2 deaths, 5 kills;
merchants 2; baron group 1). A 20-day season barely sees the planet
pay: a merchant reaches 1M about day 6, and with Terra's colonists
scarce early its level 1 citadel takes a week, so in 20 days it saves
only part of the tax; by day 40 merchants were 50% richer. `VaultAt`
1.5M left them where they were at day 20 (1.85M). Without `TreasuryCap`
(`0`), merchants ended day 20 at 2.56M (1.09-3.97M), 16% more, with
2.17M in their treasuries, so the cap is now off by default.

### Raiding planets, December 2026

Rivals with Raid from `PlanetRaidFrom` (3: a pirate, a warlord; not a
baron or merchant) take other traders' planets they have seen
(`world/prizes.go`, `goals/plunder.go`, `brain/plunder.go`), an errand
of every day once armed (`HuntFrom`), at most `PlanetTrips` a day; on a
hunting day after the hunt's share of turns. Planets a probe or holo
scan showed count as seen, so a hunter's probes find them too. Fog of
war: a sector display names a planet (and marks it shielded), never its owner;
landing shows owner, citadel, treasury and fighters, and a planet's
fighters stopping the landing show how many (the new `encounter` kind
`planet`). Facts from the probe (docs/events.md, measured December
2026, registered 1.03d):

* Below a level 2 citadel anyone lands, empties the treasury without
  claiming, and can claim. From level 2 the planet's fighters stop the
  landing ("Option? (A,I,R,?)"); each round loses all the fighters sent
  while any are left, killing about 3.1 / the ship's odds per fighter
  sent; the last round lands the ship (`invaded_planet`), the owner
  unchanged until a claim. Level 5's shields fall first, about 20
  fighters each at odds 1; level 3's cannon fires at the sector and at
  landing. The owner's mail says `planet_invaded`, the news `invaded`.
* **Judging:** at the encounter, where it learns the defences, it
  fights only if the expected loss (`PlanetLoss` 3.1, `ShieldLoss` 20,
  over its odds) with `PlanetMargin` (1.3×) fits in its fighters less a
  quarter, and the loss at the fighters' price is less than it hopes to
  find: the treasury seen, or `PlanetHope` (400k at Boldness 5) for one
  not seen lately; otherwise it retreats and tries again in
  `PlanetRetry` days. A planet seen lately with nothing to take is
  left alone.
* **Keeping:** Build + Defend from `PlanetClaim` (6) claims what it
  takes (a warlord: groundwork for Capitals' hold); a pirate leaves the
  planet to its owner to fill again. A captured planet joins the
  estate. Breach no longer fights planet fighters as sector guards.
  `planet_invaded` mail is a grudge (3), the `invaded` news marks a
  killer.

Seasons (20 days, seeds 7 11 13 17 19; net = credits + bank +
treasuries at day 20, mean):

| rivals | persona | before | after | planets raided (seeds) | treasury taken |
|---|---|---|---|---|---|
| pirate, baron, merchant | pirate | 2.65M | 3.07M | 3 of 5 | 2.77M |
| | baron | 0.66M | 0.59M | | |
| | merchant | 1.01M | 0.88M | | |
| pirate, merchant ×2 | pirate | 3.06M | 3.75M | 1 of 5 | 2.69M |
| | merchant | 1.34M | 1.07M | | |

Every raid took a merchant's level 1 vault (a level 2 is the goal, not
reached by day 20); no planet in these seasons had fighters enough to
stop a landing, so invasion through fighters is so far tested only in
the probe. The baron's planets sat behind its own sector guards, which
blocked the pirate's way. Deaths, kills and errors unchanged (one more
pirate "agenda done" day, unrelated to raids).

### Money off the ship sooner, December 2026

The login tax took 10% of the credits aboard every night. A merchant
paid 1.7M of it in 30 days, which was a sixth of its net worth. A baron
paid 0.8M. Pirates found 1M+ aboard merchants that had no citadel yet.
The fix is to get a treasury early and to keep it.

* **Start sooner:** `VaultAt` is now 300k, down from 1M. Genesis comes on
  day 2-3 instead of day 5-7. A level takes about 5 days from the
  torpedo to the citadel, so starting at 1M left the money aboard for
  another week.
* **Colonise in steps:** colonists go only up to the next level the
  rival needs (`colonistGoal`, 1.1× that level's need). The
  `VaultTurns` cap waits until a trusted citadel exists
  (`goals.Exposed`). Until then a builder, or any rival that is
  exposed, spends up to 15 trips a day on colonists and products. It
  also uses the turns left after trading (`estate.spare`). Products are
  hauled while a level builds, because the game takes them when the
  next build starts. Cargo is dropped on the planet before fetching
  colonists.
* **Trusted level:** the treasury is used from level 1. The exception
  is a cautious rival that knows of a hunter, which waits for level 2.
  Level 2 comes around day 12, and with this change the level 1 vault
  holds money for only about 4 days. From level 2, a rival that doesn't
  hunt leaves `VaultGuard` (600) fighters on the planet when it stashes
  and keeps 150 aboard. A raider has to destroy those fighters at
  about 3.1 / odds per fighter before it can land.
* **Bases:** a builder whose ambition is bases races for the win as
  the game's page states it (`goals/race.go`, `Racing`): every planet
  the win asks for at once, each built straight to the win's level
  (`BasePlanets` at `VaultLevel` when the page gives no bases win).
  The next planets are stacked in the first one's sector, up to
  the game's default limit of 5, and their torpedoes are bought
  together, at `BaseTorpedoAt` (35,000) of wealth each. Colonists and
  products take up to `BaseTrips` (30) trips a day whatever the focus,
  first for a planet that can start a level the day they arrive, but
  only `BaseShare` (50%) of the day while short of the race's money
  (`raceNeed`). Hauls skip emptied ports and keep a load's float. Gear
  waits for the next torpedo; holds don't. Round 3 (bases 3 planets at level 3, held 2
  days): solo baron won 5/5 on day 21-23, against 2/5 on day 27.
  `RestTurns` is now 0: a builder with nothing to wait on trades the
  day instead of resting. At 4 planets at level 3, a stack of 3 sent
  the fourth planet looking for a site of its own for 1-5 days; now
  all 4 share the first's sector, made by day 4-5. A racing builder
  also sleeps in a level 1 citadel (`bedFrom`, remain.go): its
  planets spend days 5-15 at level 1, and those nights it ran out of
  turns or parked in space, where pirates destroyed its ship. Solo
  won day 22-23 (mean 22.6, was 23.4), beside two merchants 23-27
  (24.6, was 25.2), mixed 4/5 on day 23-28 (was 2/5).
* **Bases fast start (round 4):** 3 planets at level 4, held 2 days,
  is won the day the third planet's level 1 starts plus 25. Each piece
  below moved that start (`goals/race.go`):
  * Torpedoes: all the planets still to make on one trip, at
    `BaseTorpedoAt` (35,000) of wealth each, not 100,000. The ship
    comes first: no torpedo until the best ship (the Taurean Mule) is
    bought.
  * The race's money (`raceNeed`): the torpedoes still to buy plus
    each planet's next-level products. Holds past `BaseHolds` (60),
    gear and outfit wait for it. The first 60 holds don't.
  * `RaceShort` compares wealth with `raceNeed`, not a flat 100,000.
  * `RaceDraw`: products waiting on money in the bank or a treasury
    draw it first. Seasons went to a port 21 times in a day with
    100,000 banked and bought nothing.
  * `HaulFirst`: the planet earlier in `buildOrder` gets its products
    before a later one gets colonists. `buildOrder` puts the planet
    with the lowest citadel first.
  * Colonize counts a laden trade load as room (it is left on the
    planet). On pairs that carry both ways, trading never freed the
    holds and the planets got no trip all day.
  * `BaseShipFloat` (60,000) is kept aboard or banked once every
    first level is under way, so a lost Mule is bought back the same
    day.

  Seasons (30 days, seeds 7 11 13 17 19, referee defaults). Third
  planet's level 1 start day, then won or reached:

  | table | before (calib-4) | after |
  |---|---|---|
  | solo baron | L1 6-7; reached 29-30, 0/5 won | L1 5-6; won day 30 3/5, reached 29 2/5 |
  | baron + 2 merchants | L1 6-11; 3@L3 by day 21 2/5; 0/5 won | L1 6-8; 3@L3 by day 21 5/5 (14-18); 0/5 won |
  | mixed | L1 8-19 (4 racing); 0/5 won | L1 7-10 (4 racing; seed 17's baron chose experience); 0/5 won |

  A win by day 29 needs the third level 1 by day 4. Colonist trips
  bind from there. A day's ~210 turns carry about 1.2M colonists with
  60-80 holds, and a 3-planet stack needs 1.65M at level 1. The best
  single run of the variants tried, raising holds early, got 4/5 to
  day 30 (third L1 on day 5) but no seed to day 4.
* **Contested sites:** a rival doesn't pick a base site where another
  trader's fighters were seen in the sector or next to it.
* **Taking it back:** below level 2 anyone can claim a planet. When a
  rival lands on one of its own planets and finds it claimed, it
  claims it back on the spot (`landOn`). A planet whose fighters stop
  the rival landing has been claimed and fortified, so it is dropped as
  lost (`World.LosePlanet`). Before, one baron retried such a planet
  about 1,000 times a day for 10 days.
* **Ferrengi:** see the Reflexes bullet above (`brain/ferrengi.go`).
  Rivals now attack a Ferrengi when one attack's fighters beat its
  fighters by the `FerrengiFight` margin. They won every attack in
  these seasons.

Seasons: 30 days, seeds 7 11 13 17 19, the referee's default targets.
"Before" is round 1 (runs/calib-1) for solo and with2m, and main
(84e21c9) for mixed. Net worth counts credits, bank and treasuries at
day 30 (mean). Tax is the login tax paid (mean per rival).

| table | persona | net before | net after | tax before | tax after | L1 / L2 day (median) |
|---|---|---|---|---|---|---|
| solo | merchant | 9.48M | 12.10M | 1.69M | 0.39M | 15/21 → 8/12 |
| solo | baron | 3.72M | 7.73M | 0.79M | 0.12M | 10-13/15-18 → 8-9/12-13 |
| with2m-merchant | merchant | 6.02M | 8.85M | 1.71M | 0.34M | 16/22 → 9/13 |
| with2m-baron | baron | 2.23M | 5.18M | 0.54M | 0.15M | 10-13/15-19 → 9/13 |
| | merchant | 6.36M | 9.06M | 1.75M | 0.37M | 15/22 → 9/13 |
| mixed | merchant | 1.53M | 3.53M | 2.00M | 0.96M | 15/23 → 9/13 (24 when a planet was lost) |
| | baron | 0.47M | 1.20M | 0.47M | 0.19M | |
| | warlord | 1.85M | 3.98M | 0.40M | 0.10M | |
| | pirate | 2.43M | 3.37M | 0.02M | 0.00M | |
| | thief | 1.53M | 3.53M | 0.30M | 0.15M | |

In mixed tables, treasuries were robbed of 6.36M in 6 raids before and
1.61M in 1 raid after. Rivals claimed others' planets 18 times before
and 5 times after; rivals took a planet back 12 times, and 4 planets
were given up as lost once guarded. Mixed seasons vary a lot from run
to run: two earlier runs of this change gave the merchant 3.91M (no
taking back) and 5.59M (taking back, before the lost-planet fix).
Ferrengi: rivals attacked 1-6 times per table and won every time;
among the with2m merchants, fleeing with shields took the place of
many surrenders (240 → 155).

Days to the current targets (money 9M, bases 3 planets at level 2)
for each seed, in the order 11 13 17 19 7. "-" means the target was
not reached in 30 days.

| table | win | before | after |
|---|---|---|---|
| solo merchant | money | 27 30 - 30 30 | 26 25 26 27 25 |
| solo baron | bases | - - - - - | 16 - 18 - 21 |
| solo baron | money | - - - - - | 28 - 28 - 29 |
| with2m-merchant | money | 0 of 15 | 8 of 15, days 27-30 |
| with2m-baron merchants | money | 0 of 10 | 5 of 10, days 28-30 |
| with2m-baron | bases | - - - - - | 19 - 15 - 20 |

In the two seeds where the solo baron missed the bases target, it took
the area ambition on day 1 and kept it, even though bases scored 18
against area's 12. Spreading to three planets follows the bases
ambition only. Median progress curves (days 5/7/10/14/21/30):

* Solo merchant money: 0.86/1.26/2.26/3.62/6.65/12.13M (before
  1.10/1.45/1.88/2.30/4.72/9.36M). It starts slower because the planet
  is paid for in the first week, and it is ahead from day 10.
* Solo baron money: 0.32/0.36/1.10/2.53/4.93/9.67M (before
  0.54/0.63/1.13/1.38/1.75/4.11M). Bases: 0/0/0/1/3/3 (before
  0/0/0/0/1/2).
* with2m merchant money: 0.58/0.91/1.53/2.80/5.14/9.19M (before
  0.95/1.14/1.50/1.72/2.77/5.81M).


### A realm sized by money, December 2026

Calibration (round 1) found the warlord held back by its trips, not its
money: at most `ClaimTrips` (3) a day, an Orion's 750 fighters a trip
(about 13 sectors), 150,000-450,000 credits aboard each night (taxed
10% at login), and a ship it never changed. Now (`goals/realm.go`,
`goals/conquer.go`, `brain/warlord.go`):

* **Ship:** it marks down a ship that can't carry what it would buy on
  one trip (`claimLoad`: what its wealth buys at the fighters' price,
  at least a trip's worth, at most `ClaimLoad` 3,000), in proportion.
  With some 160,000 it trades its Orion (60 holds, 333 moves, 750
  fighters) for a StarMaster (70 holds, 333 moves, 5,000), on day 2;
  past `ClaimLoad` a BattleShip or FlagShip would only trade worse.
* **Money:** `ClaimShare` is 100: a warlord spends all its spare
  credits on fighters (a hoarder less). Its shop trips are no longer
  only the day's `ShopTrips` (3, shared with holds and shields, all
  spent by noon on day 3): the realm has its own (`WantStock`)
  whenever its credits buy a trip's worth (`ClaimTrip`, now 16
  sectors: 8 made 7-9 short trips a day, 50-65 turns of shopping). In
  the evening (`evening`: the claim trip's reserve, the way to the shop
  and `ClaimEvening` turns left; it stays evening for the day, as the
  reserve shrinks on the way) a sector's worth is worth a trip, and in
  its last turns (`WantNight`, within `ClaimNight` of the way to the
  shop) it buys fighters with any taxable credits and sleeps with them
  aboard; tomorrow's first trip drops them. It goes to bed with
  10,000-60,000.
* **Trips:** `ClaimTrips` (10) is a backstop: money and turns bound
  them. A claim trip is asked for only when its first sector is in
  reach of the turns left (it was asked for ten times an evening and
  ended at once).
* **Keep:** it never drops its last `ClaimKeep` (250, more for a
  defender, at most a third of the ship's), with which `breach` fights
  past a Ferrengi's guards. Claim trips used to leave it empty, and one
  season it was sealed in a bubble from day 7 to day 30 behind 30-90
  Ferrengi guards.
* **Exploring days check errands** (`goals/trade.go`): a day spent
  exploring used to check none, and the warlord traded all day with
  330,000 aboard (taxed, no trips; the next day that wealth bought it
  a planet).
* **Another realm** (`goals/conquer.go`): toll fighters are a realm's
  (a parked trader's guards are defensive). A warlord stopped by
  another's toll stack it can beat (`GuardMargin` tenths of the guards)
  and then hold takes it instead of paying, and drops its own; claim
  trips count such stacks of up to `ConquerMax` (200) among the sectors
  to claim. A sector won counts for it and against the other.

* **No raids with the realm's fighters** (`brain/plunder.go`,
  `RealmWants`): while it has sectors to claim, the fighters a
  warlord carries are the realm's. A StarMaster's 1,300 on the way to
  its claims made it "armed" (`HuntFrom`), and in three of five
  seasons it flew them at Ferrengal (seen as an unowned planet with no
  fighters) and lost the ship.

Seasons: 30 days, seeds 11 13 17 19 7, on main 64bb60b (which also
moved money into treasuries from 300,000: `VaultAt`). Area is sectors
of 1,000 held with 50+ fighters; the targets are 5/9/17/26/46/65% at
days 5/7/10/14/21/30. Mean area:

| table | build | d5 | d7 | d10 | d14 | d21 | d30 |
|---|---|---|---|---|---|---|---|
| solo | main | 34 | 79 | 131 | 171 | 234 | 318 |
| solo | this | 42 | 99 | 201 | 321 | 526 | 758 |
| warlord + 2 merchants | main | 24 | 51 | 92 | 155 | 244 | 310 |
| warlord + 2 merchants | this | 40 | 96 | 178 | 276 | 438 | 634 |

Days to 60% / 65% / the referee's win, per seed ("-": not in 30 days):

| table | build | 60% | 65% | won |
|---|---|---|---|---|
| solo | main | - - - - - | - - - - - | - - - - - |
| solo | this | 22 25 26 23 24 | 24 27 28 25 26 | 26 29 30 27 28 |
| warlord + 2 merchants | main | - - - - - | - - - - - | - - - - - |
| warlord + 2 merchants | this | 29 - - 27 25 | - - - 30 28 | - - - - 30 |

On main the warlord now parks its money in a treasury (net 5.2M solo)
and its realm stops growing; with this change it nets 0.5M and spends
the rest on fighters. On main before 64bb60b (0e93580) the solo
warlord reached 65% on days 22-24 and won on days 24-26, every seed:
the treasury's colonising (days 2-4, some 60 turns a day) now costs it
about two days. With two merchants, the merchants net 6.3M against
7.5M on main (they pay the bigger realm's tolls); all three merchants
alone (20 days) net 4.36M against 4.67M on main: two of them
flew into Ferrengal on day 2 and lost their ships (one on main); the
other thirteen net 4.75M.

Contested: with two merchants, the warlord took 3-13 Ferrengi toll
stacks a season (40 of 41 fights won) and paid 2-23 tolls (on round 1
main, 10-92). In mixed tables (merchant, baron, warlord, pirate,
thief; seeds 7 11 13, on 0e93580) a baron who rolled the area
ambition is a second realm: the warlord took 53 sectors (42 from that
baron) and the baron, with the same code, took 18 back. The warlord
held 35% by day 30 in the two seeds that finished (main: 25% in its
one), short of the target: its ship was lost 4 times in two of three
seasons, twice to a hunter and twice by Ferrengal, each time with its
fighters aboard (that run predates the plunder change above).
Deterring hunters (parking, guards) is `park.go`'s and is not changed
here.


### Trading loads and markets, December 2026

Seasons showed merchants changing pairs about 20 times a day and
spending about half their trading turns between pairs: with several
traders, ports sit near `PortFloor` and a pair gives one or two loads.
Port regrowth was measured flat at 5% of capacity a day however full,
so this churn is partly the market. (Since then the rate and its
10-day cap are game settings; rivals read them from the game's
program, `world.World.Regrowth`.) Built since (`goals/pairs.go`,
`goals/trade.go`, `world/market.go`):

* **Mixed loads:** a leg carries every product the port sells and the
  next buys, best first, until the holds are full, so a pair whose
  best product has run down still carries the rest. With credits
  short, each product is asked for only what the credits cover, best
  first (the port trades fuel ore first, whatever pays).
* **No empty trips:** after a dock, a rival with nothing worth carrying
  to the other port, and nothing worth bringing back from it, leaves
  the pair from where it is instead of docking there for nothing.
* **Others' draw:** each port's reports teach how much others trade
  away a day; a port's forecast regrows by that much less (not below
  the floor), so pairs others work rank lower before a fresh report.
* **Exploring:** a rival that knows 8 times the pairs it wants, and
  finds most ports drawn on by others (`world.Contested`, 50%), no
  longer explores because pay is low: ports further on are worked as
  well. Alone, it still looks (`ExploreBelow` 11).
* **Experience from trading:** each product traded is haggled, and a
  haggle won earns experience whatever the quantity. On a dock made
  anyway, a rival buys one unit of every other product the port
  sells, and sells it at the next port that buys it, haggled again.
* **Prices:** a unit bought costs `buyBase - buySwing×percent/100`
  (measured); the cost bounds what credits buy. Pairs are still ranked
  by a margin proportional to how full both ports are: measured sale
  prices (equipment 96 + 0.41p) said drained ports pay 40-80% of full
  ones, but ranking by them earned 4-7% less, as they send rivals to
  drained ports.

Tried and left out: picking a pair by what it pays together with the
best pair after it (a chain), and leaving ports 45% full; neither
changed money beyond season noise.

Seasons (30 days, seeds 7 11 13 17 19, money as the referee counts it,
means; targets 9M and 7,000):

| table | money | reached 9M | experience | reached 7,000 | credits a trade turn | turns earning | pairs a day | docks for nothing a day |
|---|---|---|---|---|---|---|---|---|
| solo merchant, before | 9.54M | 4/5, day 29.2 | 6,779 | 2/5, day 30 | 839 | 57% | 18.7 | 1.1 |
| solo merchant, after | 10.11M | 5/5, day 28.8 | 8,283 | 5/5, day 26.0 | 863 | 63% | 15.8 | 0 |
| merchant ×3, before | 5.79M | 0/15 | 5,549 | 0/15 | 610 | 47% | 21.3 | 3.1 |
| merchant ×3, after | 6.20M | 1/15, day 28 | 7,227 | 9/15, day 28.1 | 618 | 53% | 20.9 | 0 |

At day 20, merchant ×3 earned 2.59M before and 2.84M after, with
3,779 and 4,987 experience. The poorest merchant of the three ended
with 3.36M (1.21M before).

Rerun after money went off the ship sooner (same seeds):

| table | money | reached 9M | experience | reached 7,000 | credits a trade turn | turns earning |
|---|---|---|---|---|---|---|
| solo merchant, before | 12.17M | 5/5, day 25.4 | 6,672 | 1/5, day 30 | 828 | 57% |
| solo merchant, after | 12.61M | 5/5, day 25.2 | 7,764 | 4/5, day 27.2 | 879 | 64% |
| merchant ×3, before | 8.91M | 7/15, day 27.9 | 5,523 | 0/15 | 648 | 50% |
| merchant ×3, after | 8.58M | 5/15, day 27.8 | 6,897 | 5/15, day 28.0 | 603 | 54% |

Here merchant ×3 made 4% less money (its poorest merchant 6.14M,
4.43M before), within what seasons vary by, but worth watching.

### Walled in, December 2026

Calibration seasons (mixed table, 30 days) lost 46 of 750 rival-days
to rivals that could not get anywhere: a trader in a dead end behind
toll fighters it would not pay (55 guards, 217 aboard), one with 3,599
aboard behind a 300-credit toll in its parking bubble, one with 229
fighters behind 65 guards (breach keeps `HuntKeep` back), and an
escape pod with 25 credits between two guarded exits for 14 days.
breach (`brain/breach.go`) is right for an ordinary day: a toll is
paid from a twentieth of the rival's wealth, and guards are fought
with fighters to spare. Walled in, there is no ordinary day.

* **Walled in** (`brain/cornered.go` `Boxed`): the StarDock, known
  and not itself unsafe, is out of reach over the warps the rival
  takes (`Reach`, keeping out of `Unsafe`); with none known, fewer
  than 40 sectors are.
* **Breakout:** checked by the day's planner before each goal, at
  most twice a day. It dares the cheapest wall: of the unsafe
  sectors next to those in reach, never a mined one, the one that
  opens the way to the StarDock, then the fewest guards seen, then the
  most sectors opened. It walks there a sector at a time (the game's
  plotter avoids the wall too). At the wall's fighters it pays the toll
  from the credits aboard if they cover it, or fights with every
  fighter if they beat the guards 2.2 to 1 (guards fight about 2:1;
  breach's `GuardMargin` of 3 left a merchant with 136 fighters
  walled in by 60 guards for days); otherwise settle
  retreats. Retreats cost shields, and a ship out of them is destroyed
  retreating (a baron lost two ships in two days so in a trial), so a
  ship tries only a wall whose guards, as last seen, it can pay or
  fight (one look where none were seen), and gives up after 2 tries; an
  escape pod tries 12 times and heads on to the StarDock (`goShop`
  then buys the ship). A pod with nothing to pay keeps going until it
  is through or destroyed: a destroyed pod starts over the next day in
  a new ship, with its bank, which beats two weeks in a pod.

Engine (docs/events.md, captured on the emulator with fighters and
mines set up in the data files and another player's session):

* A retreat on a course: the game avoids the sector retreated from and
  plots the rest of the course again; from a dead end there is none,
  and it offers to clear every avoided sector. `retreat` says no (it
  had ended `unexpected` there).
* Waking in a citadel after another trader left toll fighters in the
  sector overnight: `liftoff` meets them as a move does (`blocked`,
  with an `encounter`); login settles it.
* A holo scan that shows others' mines next door asks whether to
  avoid the sector: `scan` says yes, as `move` does.
* **A stale course:** asked for the destination of its last course,
  1.03d engages that course without plotting one, even after the ship
  left it a sector at a time (a detour paying tolls on next-door
  moves). The autopilot then warps toward a sector not next door,
  fails silently and asks "Stop in this sector" for ever. `move` now
  declines a course the game did not plot, plots one with the computer,
  and moves again.
* The two "deaths at the BBS" were escape pods destroyed: retreating
  costs shields, and a pod at 0 shields retreating from fighters it
  can't pay is destroyed ("A fitting fate for you, coward"); the game
  then exits. A `ship_destroyed` notice now says so, and the action
  ends `exited` rather than at an unknown prompt.

Seasons (`TestSeasonVictory` with defaults; stuck rival-days are days
a rival used fewer than 50 turns; "unexpected" counts actions ending
at a prompt they did not know; seasons are not reproducible run to
run):

| table | runs | stuck rival-days before → after | unexpected before → after | of which the prompts above |
|---|---|---|---|---|
| mixed (5 personas), 30 days, main 84e21c9 | seeds 7 11 13 17 19 | 10 of 703 → 2 of 750 | 129 → 60 | 29 → 0 |
| warlord + 2 merchants, 30 days, main 8a4df46 | seeds 7 13 | 16 of 180 (one merchant 13 days running) → 0 | 66 → 19 | |
| mixed, 30 days, main 52479cd | seeds 7 11 13 17 19 | 14 of 750 → 11 of 750 | 219 → 62 | 93 → 0 |
| merchant ×3, 20 days, main 52479cd | seeds 7 11 13 | 0 → 0; net 4.28M → 4.87M | 16 → 17 | |

The calibration round these numbers started from had 46 of 750
mixed rival-days stuck. In the last mixed pair breakouts fired 32
times and got out 5 times; the rest were walls of guards (often
offensive, a warlord's realm) neither paid nor fought with what was
aboard, money now kept off the ship. Ships destroyed rose from 8 to
17, among them escape pods breaking out until destroyed (each bought a
ship the next morning). Rivals left with a few hundred credits aboard
and their money in the bank, walled in a toll realm, still lose days.

### Ferrengal, December 2026

Ships died on plain trade moves through the Ferrengi home world's
sector on day 2, merchants and warlord alike, though a display or scan
may show Ferrengal as an unowned planet with no fighters. Its sector is
now danger for good as soon as a display or scan shows the planet
(`world/guards.go` `Deadly`): never forgiven, never dared (not even by
a breakout), and on the game's avoid list (`avoidDanger`), so the
autopilot and the rival's own paths go around it.

### Parked beside a young planet, December 2026

A planet below citadel level 2 has no fighters to stop a lander, and
pirates and warlords empty or claim such planets overnight. In 1.03d
no one lands on a planet while its owner's ship is in the sector. So a
rival that parks for the night (Wary: threatened, or a defend day)
and has one parks in its sector (`goals/park.go`
`Watch`): the nearest such planet in reach of the day's turns, in a
sector it doesn't keep out of, over a way it doesn't keep out of, even
past its usual parking hops; it leaves guards there as it would
anywhere. Unthreatened rivals don't: in a first trial every rival with
such a planet parked beside it every night, and three merchants alone
made 15% less (4.62M to 3.96M in 20 days), starting each morning from
their planets. A citadel of level 2 or more is a bed
instead (`remain.go`), and a rival cloaking for the night (credits
aboard) still hides where it would.


### Buying experience, December 2026

A merchant reached both targets (12,000,000 and 8,000) on about day 30,
trading the whole way. A veteran knows experience can be bought: a
planet bust (`goals/evil.go`, measured) is a Genesis torpedo (25,000,
+25 experience) and an Atomic Detonator (15,000, +50), 75 experience
for 40,000, about 533 credits a point. At those targets the experience
gap costs far less than the money target from the first week, so the
experience win is always the nearer one (`goals/veteran.go`):

* **Targets:** rivals are now given the game's money and experience
  targets (`rivals.Day.Wins`, public rules; `TestSeasonVictory` passes
  the referee's). Without them nothing changes.
* **Picking the win:** a trader (Trade 8+, not a builder, hunter or
  thief, no area, bases or capitals ambition) races for experience
  when buying its gap costs less than the money target, else it only
  trades for money.
* **When:** it trades and vaults as before (a treasury pays 4% a
  night, so money spent sooner would only have earned less) until its
  riches (credits, bank, treasuries) cover the gap's price with
  `ExpSpare` (3%) to spare. Then it draws the price from its treasury
  in one landing (a hunted rival draws `ExpDraw`, 5, trips' worth at a
  time) and busts planets, trip after trip from the Emporium, up to
  `ExpTrips` (60) a day; a trip that gains nothing ends the day's
  buying.
* **Ship:** for that day it judges ships by busts a day (moves times
  torpedoes a trip over the trip's turns, `bustScore`): a StarMaster
  (5 torpedoes, 48,000) over a Freighter (2), and it buys one the day
  the purchase starts. Busts then take 2.6 turns each; a T'Khasi Orion
  (1 torpedo) took 10, a Freighter about 4.6.
* **Alignment:** -40 a bust: a merchant ends the race at about -2,000,
  evil, which also ends its login tax. Nothing else in its game needs
  good alignment.
* `BuyExperience` 0 turns it off.

Seasons: 30 days, seeds 7 11 13 17 19, the referee's default targets
(12,000,000 and 8,000); day of the first win per rival; net worth at
day 30 counts credits, bank and treasuries (mean).

| table | before: first win | after: first win | net before | net after |
|---|---|---|---|---|
| solo merchant | money, days 29-30 (5/5, mean 29.2) | experience, days 12-13 (5/5, mean 12.2) | 13.08M | 6.61M |
| merchant ×3 | none (0/15) | experience, 15/15, mean 14.9; each table won on day 13-15 | 9.03M | 3.78M |
| mixed, merchant | none (0/5) | experience, days 15-24 (5/5, mean 19.2) | 5.98M | 2.39M |

No mixed table had a winner before; after, the merchant wins every one
(no other rival reached a target first). Median curves, after (days
5/7/10/14/21/30): solo experience 1,203/1,910/2,741/8,547/10,045/12,011
and money 0.82/1.28/2.27/0.60/2.73/6.65M (before: experience
1,278/1,944/2,831/3,861/5,650/7,897, money
0.85/1.39/2.50/4.01/7.36/13.24M). Up to the purchase nothing else
changed: the curves agree to day 10.

What this means for the targets: experience now tracks money. A trader
reaches an experience target T on the day its experience plus its
riches / 549 reach T, less the day or two of busting (about 130 busts,
9,750 experience, a day): from the solo curves before, about 11,000 by
day 14, 19,000 by day 21 and 32,000 by day 30.

Ferrengi were left alone: a kill is 45 experience and a 21,000-52,000
bounty for some 400 fighters (about 67,000), so 400-700 credits a
point, but only when one hails, and only with a ship that carries
500+ fighters; busts buy experience at 533 on demand.

### Ambition by progress, and contested planets, December 2026

A baron that drew area of control on day one kept it all season,
spreading a realm it never finished while its flavors and its planets
both said bases; rivals that claimed each other's young planets took
them back and forth all month. Now:

* **Ambition by progress** (`brain/progress.go`, bot-architecture.md
  "Ambition"): with the game's wins known (`rivals.Day.Wins`, now also
  bases, area, the game's length, size and first day), each ambition's
  score is moved by the rival's own progress toward it against the
  pace of a rival made for it (the referee's default curves). Bought
  experience counts at its price (`goals.ExpWithin`). The hysteresis
  is the hold or the margin, whichever is more, not both; a contender
  never falls back to "just a trader"; a win the game lacks is drawn
  again on day one.
* **Holdable claims** (`goals/plunder.go`): a keeper claims only a
  planet it can hold: a level 2 citadel, or a level 1 finishing by
  tomorrow (BuildDays, shown on landing). A planet it took and can no
  longer hold it lets go; one taken from it it takes back once, with a
  grudge (`world.Offended`), and a retaken planet stays its own (the
  ping-pong came from the retake being recorded as a claim).
* **Safer sites** (`goals/site.go`): no Genesis within 2 hops of
  foreign fighters or next to a foreign planet; a site found claimed
  on arrival is dropped. A planet near a raider, or whose treasury was
  robbed lately (`Planet.Robbed`, inferred from its display), is built
  to level 2 before money is stored there (`safeLevel`).
* **Treasuries fund planets:** a builder's next Genesis counts its
  treasuries (`genesisFunds`), so the third base comes in time.
* Plunder never targets Ferrengal (`notPrize`).

Seasons: 30 days, seeds 7 11 13 17 19, referee defaults (money
12,000,000, experience 30,000, 3 bases at level 2, area 65%); net at
day 30 (credits, bank, treasuries), mean.

| table | persona | before: bases reached | after | net before | net after |
|---|---|---|---|---|---|
| solo baron | baron | 3/5 (days 15, 15, 20) | 5/5 (16, 17, 18, 21, 25) | 6.49M | 10.42M |
| baron, merchant ×2 | baron | 2/5 (16, 19) | 5/5 (19, 20, 20, 21, 22) | 4.51M | 6.93M |
| | merchant | | | 8.52M | 9.44M |
| mixed (5 personas) | baron | 1/5 (26) | 0/5 (median 67% of target, was 33%) | 0.59M | 1.10M |
| | merchant | | | 4.73M | 7.20M |
| | pirate | | | 3.95M | 3.25M |
| | warlord | | | 0.23M | 0.11M |

Barons that drew area switched to bases by day 6 (2 of 5 in each
baron table); before, none did. The pirate still raids (one raid in 5
mixed seasons before and after) but finds less in the treasuries
(1.10M to 0.31M); the warlord's realm is unchanged (median 63% of the
area target). Parking beside a young planet (above) was the remaining
counter to overnight claims.

### Tolls from the trader's side, December 2026

With money kept off the ship, merchants inside a warlord's realm carried
a few hundred credits between docks: they could neither pay its tolls
nor fight its stacks, and retreated, dropped pairs and got walled in. A
veteran in a toll realm routes around it (the detours above), pays,
fights through small stacks when it has the fighters, and trades
elsewhere when the tolls eat the margin (pairs already weigh tolls).
Built (`goals/bank.go`, `brain/breach.go`, `agent/tolls.go`):

* **Toll reserve:** `TollReserve` is the tolls of the loaded leg (the
  dearer way between the pair's ports) and of the way home (the dearer
  of the StarDock and its planets), as last seen, at most
  `TollReserve` (50) thousandths of everything it has, treasuries
  included. Working capital holds it above a load, so banking,
  stashing and drawing (also the veteran's experience draws) leave it
  aboard, and a dock buys only with what is above it.
* **Treasuries count:** breach pays a toll from the credits aboard when
  it is at most a twentieth of credits, bank and treasuries; it used to
  ignore treasuries, and merchants whose money was in planets retreated
  from one toll after another.
* **Detour loops:** the rival's map is not the game's. A detour into a
  toll, then the autopilot's course from there back through the sector
  the detour left, then the same detour again: one merchant paid the
  same two tolls 52 times each in a day (31,000 credits), left with 119
  aboard, and sat walled in for 12 days. A detour taken again from the
  same sector to the same goal sooner than a way there and back could
  have been made is now left to the autopilot.
* **Fighting stacks** (`TollFight`): a trader may fight a toll stack it
  could pay once the day's tolls there come to that percent of the
  fighters fighting it costs. Off (0): a merchant changes pairs many
  times a day, and a stack it had paid 16 times was passed only about 4
  times more. On at 50, merchants fought about 4 stacks a season each
  and netted 7.04M against 7.98M off.
* **Hails** (docs/events.md): a Ferrengi can hail after a toll is paid,
  after its guards are destroyed, or mid-haggle. `pay_toll`, `attack`
  and any action meeting a hail now end `blocked` (they ended
  `unexpected`, and breach then sent its guards' fighters at the
  Ferrengi); `escape` at an encounter, a planet's fighters or a hail
  ends `blocked` with the sector, so the reflexes answer it rather than
  count a hard failure. Captured: `103d_toll_hail`, `103d_attack_hail`,
  `103d_trade_hail`.

Seasons (`TestSeasonVictory` with defaults, seeds 7 11 13 17 19, main
c13a45e and this change on it; means; net is credits, bank and
treasuries at the last day; tolls and retreats per merchant; walled-in
and stuck are rival-days a season):

| table | build | merchant net | tolls paid | retreats | walled in | stuck | unexpected |
|---|---|---|---|---|---|---|---|
| warlord + 2 merchants, 30 days | main | 6.31M | 2,889 (0.82M) | 12.6 | 5.4 | 4.2 | 0.6 |
| | this | 7.98M | 2,443 (0.69M) | 1.4 | 0.6 | 0 | 0.2 |
| mixed, 30 days | main | 7.41M | 1,565 (0.50M) | 5.2 | 2.6 | 0 | 3.8 |
| | this | 5.73M | 1,042 (0.32M) | 3.2 | 1.8 | 0.2 | 0 |
| merchant ×3, 20 days | main | 4.65M | 0 | 3.8 | 0.6 | 0 | 3.8 |
| | this | 4.69M | 0 | 4.2 | 0.6 | 0 | 0 |

The mixed and merchant ×3 rows ran with `TollFight` 50 (no merchant fought a stack
there). The mixed merchant's two poorest seeds were pirates' doing: a
hunt with 1.76M aboard on day 11 (before its treasury) and a treasury
raid of 1.9M on day 15; the five rivals' mean net was 3.08M on main
and 3.10M here. Same-sector tolls paid 30 or more times in a day fell
from 86 to 18 (warlord + 2 merchants).

Contested: the warlord's realm feeds on these tolls. With merchants
paying 15% less, and no more toll loops, its area at day 30 fell from
681 to 627 sectors (it reached its target on day 30 in 3 of 5 seeds on
main, 1 of 5 here).

## Season harness

`TestSeason` and `TestSeasonVictory` share one harness
(`twmp/internal/rivals/harness_test.go`):

* Rivals play each day in `rivals.Order`, as catch-up does.
* A rival's day that fails never ends the season. A game that exits
  (a ship destroyed at login: 1.03d throws the trader out until
  tomorrow) ends that rival's day, `stopped` "the game exited ...".
  A day that returns an error, or a census that can't be read, is
  logged as `FAILED`, counted, and listed in the summary at the end
  (`season: N rival-days; ...`), and fails the test there. Only a night
  that fails (`NextDay`) ends the season.
* Both write `season.tsv` to `TWMP_RIVALS_OUT`: a row per rival per
  day, written after that rival's day. Columns are only added at the
  end, so older scripts keep working. The rival's own report:

| column | meaning |
|---|---|
| `day`, `rival`, `persona`, `trait` | the season day (1 first), the trader, its preset and hidden trait |
| `turns`, `trades`, `profit`, `sold` | turns used, trades, takings less costs at ports, units sold |
| `credits_before`, `credits_after`, `bank`, `treasury` | credits at login and quitting, the bank, its planets' treasuries as it reckons them |
| `holds`, `ship`, `fighters`, `shields`, `experience`, `rank`, `alignment` | its ship and standing at the day's end |
| `sectors`, `stardock`, `pair`, `ports` | sectors seen, the StarDock's sector, the pair worked last, ports traded at |
| `failures`, `stopped`, `error`, `wall_s` | failed steps, why the day ended, the day's error if it failed, wall seconds |
| `focus`, `ambition` | the day's focus and the ambition it reaches for |
| `kills`, `loot`, `killed_by`, `hunt_turns`, `attacks`, `fighters_lost`, `fighters_bought` | fighting |
| `planets`, `citadel`, `colonists`, `commissioned`, `drive`, `jumps`, `estate_turns`, `product_sales`, `interest`, `citadel_slept` | planets, best citadel level, the ISS stage |
| `steals`, `stolen`, `busts`, `planets_busted`, `cloaked` | the evil path |

Then the play order and the referee's census of the rival after its
day (empty if the census failed):

| column | meaning |
|---|---|
| `seat` | its slot, 1 first (the persona list's order) |
| `order` | its place in the day's play order, 1 first |
| `net` | credits + bank + its planets' treasuries, as the money win counts it |
| `census_credits`, `census_bank`, `treasuries`, `census_experience` | the parts, and experience as the experience win counts it |
| `area_pct` | percent of all sectors holding at least the area win's fighters each (50) |
| `planets_l0` .. `planets_l6` | its planets by citadel level (0: none) |
| `tolls_paid` | tolls it paid others' fighters today (`toll_paid` notices) |
| `login_tax` | the tax the game took at today's login (`taxed` notice) |


### Realm walls and tolls, round 2, December 2026

Calibration round 2 found merchants inside a warlord's realm paying
17-24k of tolls a merchant-day, and rivals walled in on about one day
a season. Built (`brain/breach.go`, `brain/cornered.go`,
`goals/pairs.go`, `goals/tollfund.go`, `world/tolls.go`,
`agent/tolls.go`):

* **Fight or pay, measured.** An emulator scenario (toll stacks of
  25-800 beside the StarDock, 1-3 times the guards sent an attack,
  about 1,200 fights) found a stack costs about guards / the ship's
  offensive odds fighters to destroy, whatever its size or the
  fighters sent (those beyond the losses come back): 1.25 a guard for
  a Merchant Freighter (odds 0.8), 0.9 for an Orion (1.1), 0.7 for a
  StarMaster (1.4); single fights ran 0.24-2.1. A toll is 5 credits a
  guard, so destroying a stack costs what 30-50 passes pay.
* **Stacks on a worked way** (`TollFight`, now days: 3): the rival
  keeps a log of the tolls it paid at each stack over the days
  (`World.Tolled`). It fights a stack it paid on 3 or more days when
  that costs less than 3 days of its tolls there, sending 2.2 times
  the guards. Merchants paid at about 200 stacks a season, about 3,000
  each, so this fires 2-5 times a season, in StarMasters.
* **The pirate** (`PirateStacks`, 2,000): a hunter with that many
  fighters destroys every toll stack in its way instead of paying it.
  In mixed tables it destroyed 100-450 a season and paid about 20k of
  tolls instead of 377k; the warlord's area there fell from 32% to
  10-15%.
* **A big realm** (`TollRealm` 30, `TollRealmPct` 300): once others'
  toll fighters hold 30% of the sectors a trader has seen (merchants
  see that from about day 14), it counts tolls at 3 times its
  persona's weight, in picking a pair and on detours: every toll paid
  feeds the realm's owner. A pair is still dropped only when its tolls
  at the persona's own weight eat the margin.
* **Walls** (`cornered.go`): a breakout draws a toll the credits
  aboard can't pay from a treasury in reach (`goals.TollFund`); a wall
  where no guards were ever seen (a stale danger mark) is dared, not
  broken out of; a sector the ship was destroyed in
  (`World.Deaths`, from `ship_destroyed`) is never a wall (a merchant
  lost two ships breaking out through one); and a walled-in ship
  fights with 1.5 / odds fighters a guard (at least 1.3, at most 2.2)
  rather than 2.2 (a Freighter with 106 fighters sat 12 days behind
  55 guards).

Seasons (`TestSeasonVictory` with defaults, 30 days, seeds 7 11 13 17
19; means; tolls a merchant-day; potential is a merchant's
experience + net worth / 549 at day 30; walled days are any breakout,
stuck ones a breakout that gave up; area at day 30 and the seeds
reaching 65%). v1 has the stacks, the pirate, the big realm and
the treasury draw; v2 adds stale walls; v3 adds deaths and the
walled-in margin. v1 and v2 ran on main 2a4a942, v3 on b7d8fe6, each
beside the main it ran on:

| table | build | tolls | potential | merchant net | walled / stuck | warlord area | 65% by day 30 | pirate's tolls |
|---|---|---|---|---|---|---|---|---|
| warlord + 2 merchants | 2a4a942 | 23.8k | 18.6k | 6.66M | 0.8 / 0 | 657 | 3 of 5 | |
| | v1 | 20.2k | 18.7k | 6.63M | 0.4 / 0 | 620 | 3 of 5 | |
| | v2 (+ stale walls) | 20.0k | 19.5k | 7.18M | 2.6 / 2.4 | 629 | 0 of 5 | |
| | b7d8fe6 | 24.3k | 21.6k | 8.02M | 1.2 / 0 | 644 | 1 of 5 | |
| | v3 | 18.9k | 18.3k | 6.46M | 0 / 0 | 622 | 2 of 5 | |
| mixed | 2a4a942 | 14.6k | 20.4k | 7.37M | 1.0 / 0 | 316 | | 377k |
| | v1 | 3.5k | 20.9k | 7.66M | 2.2 / 1.2 | 95 | | 13k |
| | v2 | 5.0k | 23.7k | 8.95M | 0.2 / 0.2 | 122 | | 25k |
| | b7d8fe6 | 18.1k | 12.3k | 3.67M | 1.6 / 0.4 | 363 | | 511k |
| | v3 | 6.3k | 14.0k | 4.58M | 1.4 / 1.2 | 153 | | 21k |

The warlord's own world is unchanged: alone, it held 777 sectors at
day 30 on main and 795 with this change, reaching 65% on day 25 both
(seeds 7 and 11). With `TollRealmPct` 600, merchants beside a warlord
paid 17.4k a day (area 626, 1 seed of 5 at 65%): weighting alone does
not bring tolls under 10k while toll fighters hold 50-65% of the map,
as most of the pairs are in the realm. Walls still left standing are
not tolls: 1,000-2,400 fighters of a baron's or a parked rival's.

### Hunting the experience leader, December 2026

Experience is public: anyone may list the rankings (experience,
alignment, ship; docs/events.md `rankings`), and a kill moves it. A
ship kill costs the victim about a tenth (seasons: 5-14%), its escape
pod about half more (48-55%) and a day; the killer gains a quarter to
a half of what the victim had. So a veteran watches the race and goes
after whoever is about to win it.

* **Reading the race** (`world/standing.go`): a hunter (any persona
  that hunts, and a planet raider whose trait is opportunist or
  spoiler) lists the rankings each day once an experience win is set,
  and keeps each trader's listing from day to day. A contender leads
  it (or matches the rival itself) and is near the target
  (`LeaderNear`, 60%), surging (`SurgeExp`, 1,500 overnight) or
  busting planets (alignment down `BustAlign`, 200, while experience
  rose). The server's warning and surge bulletins aren't fed to
  rivals; the day-to-day listing tells them the same, inside fog of
  war.
* **Going after it** (`goals/leader.go`): a contender is worth
  `LeaderHunt` (200) plus a point per 100 experience as prey, more
  than any cargo; the strategist adds a `leader` term to Raid (30, half
  again for spoilers and opportunists). Probes favour where it was
  last seen and its neighbours, the bust ring round the StarDock while
  it busts, and, while its planet is unknown, sectors never displayed;
  it spends three times `ProbeSpend` on them. A hunter that destroys a
  ship with `PodFrom` (3,000) experience or more follows the pod.
  Every ship's experience counts as loot up to the game's cap.
* **Digging it out** (`goals/digout.go`): a contender asleep in a
  citadel is in no display. The hunter guesses the planet: one it saw
  the trader own (best citadel first), one named after it ("Oro
  Prime"), or one where its ship was last seen. It raids the planet
  (plunder.go, worth what the kill would take from the leader), enters
  the citadel and evicts the sleepers (the new `evict` action), then
  hunts the evicted ship in the sector. Players take turns, so the
  ship stays where it was blasted off: when the planet's fighters
  leave too few for it, the hunter shops and comes back once, and a
  planet whose fighters the first raid thinned is raided again after
  shopping. Without a contender a pirate digs out the trader worth
  most whose planet it knows (rivals sleep in level 2 citadels from
  the second week, when hunts found nobody in space).
* **The defence** (`goals/remain.go`, `veteran.go`): a rival that knows
  of hunters sleeps in its best citadel; it, and a racer whose own
  listing is near the target, leaves `BedGuard` (100) percent of its
  fighters on the planet overnight and takes them back at waking. It draws no more of the price
  than today's turns can bust (`ExpDraw` trips' worth when hunted),
  and buys again after a kill while the money lasts.
* **Converting in time** (`veteran.go`): with money off, merchants
  waited for the whole price, started busting on days 29-30 and were
  limited by turns (about 2.5 turns a bust, 9,000 experience a day).
  Now a racer also buys once waiting a day would leave too few days
  (less the one-day hold) to bust the gap at its ship's rate, with
  `ExpLate` (25%) to spare: about day 27 for a 22,000 gap.

Not done: a quiet bust site (players take turns, so where a trader
busts matters only against fighters deployed there, which lane
upkeep clears) and camping the bust ring with offensive fighters
(they cost the victim 10% of its experience; the next step).

Scenarios (a mp season saved on day 18, edited with twdata and the
rivals' memories; the pirate plays, then the merchant):

* Dig-out, the merchant asleep at 26,000 experience on a level 1-3
  planet, 1,000 planet fighters and 2,500 aboard, or 3,500 on the
  planet and none aboard; the pirate with 5,000 or 10,000 fighters
  (12 runs, plus seed 11): the pirate destroyed the ship in every run
  that knew the planet (26,000 to about 21,000; it took the treasury,
  2.7M). With 5,000 it bought a BattleShip or shopped and came back.
  Planet fighters or ship fighters cost the digger about the same.
  Not knowing the planet, it found nothing (1 run). Level 3 cost no
  more: this build has no quasar cannon yet.
* Busting, the merchant converting 12M from 15,000 experience over
  three days with the pirate after it (8,000 fighters): it reached
  30,000 on day 2; the pirate found its planet by name on day 2,
  thinned its fighters, came back on day 3 and destroyed the ship
  (30,320 to 24,470). With `BedGuard` 0 it was killed on days 2 and 3
  (21,493); with `LeaderHunt` 0 it kept 30,339; seed 11 never found it.

Seasons (`TestSeasonVictory`, defaults, 30 days, seeds 7 11 13 17 19,
main 2a4a942 and this change on it; experience at day 30, mean and
range; deaths and experience lost summed over the five seeds):

| table | build | merchant exp | merchant deaths / lost | pirate exp | pirate kills | treasury raids | dig-outs |
|---|---|---|---|---|---|---|---|
| solo merchant | main | 19,637 (12,582-25,970) | 0 | | | | |
| | this | 26,017 (23,172-27,385) | 0 | | | | |
| merchant + pirate | main | 8,074 (6,039-12,966) | 3 / 767 | 7,160 | 3 | 2, 4.1M | 0 |
| | this | 12,088 (4,681-24,937) | 8 / 3,598 | 9,710 | 8 | 19, 23.7M | 22 |
| merchant ×2 + pirate | main | 6,781 (5,349-7,683) | 5 / 1,250 | 6,972 | 5 | 1, 1.4M | 0 |
| | this | 13,482 (4,366-26,290) | 18 / 5,866 | 12,913 | 18 | 26, 18.7M | 25 |
| mixed | main | 6,613 (6,031-7,203) | 3 / 567 | 6,574 | 12 | 1, 0.9M | 0 |
| | this | 14,786 (4,853-20,917) | 4 / 1,285 | 8,015 | 16 | 4, 6.5M | 6 |

Nobody reached 30,000 in any table, before or after: a solo merchant
spends everything and ends at 23,000-27,400, its riches being what
limits it now, not turns. No pod was killed: a pod warps far (one
measured 21 to 174) and nobody found one. Most dig-outs went after
merchants that were not contenders (the pirate's fallback), and the
treasuries those raids took kept merchants from converting: seven of
the twenty merchants ended at 4,300-6,700, and six of them lost 3.5-
10.4M from their treasuries to the pirate. A sleeper with millions in
its treasury is now the pirate's best prize; the planet's defence is
the fortress work's.

### Fortresses: the quasar cannon and planetary shields, December 2026

A level 3 citadel's quasar cannon, fed by the planet's fuel ore, and a
level 5 one's shields are the strongest planet defences. Built: two
engine actions, `planet_defense` (military reaction, the cannon's
atmospheric and sector levels) and `planet_shields` (ship shields to or
from the planet's shield system), in docs/events.md; the defender's and
raider's rules in `goals/fortress.go`; vault safety below level 2 in
`goals/vaultsafe.go`.

**Scenarios.** Rather than whole seasons, a harness set up a planet
and an attacker in the game's files (TEDIT-style edits of TWDATA.DAT:
citadel level, fuel ore, levels, fighters, shields; the attacker's
ship, fighters, shields, photons), had the owner sleep in the citadel
and the attacker come in from two sectors away and land, and ran each
setup several times (registered 1.03d, December 2026):

| defence | attacker | result |
|---|---|---|
| 10,000 fuel ore, atmos 100 | BattleShip, 9,000 fighters | destroyed landing (10,000 damage) |
| 10,000 fuel ore, atmos 100, sector 10, 3,000 fighters | 25,000 fighters | landed, lost about 18,350 |
| 6,000 fuel ore, atmos 100, sector 10, 2,000 fighters, military 0 | 15,000 fighters | landed with 3,130-3,440 (6 runs) |
| the same, military 100 | 15,000 fighters | landed with 5,270-5,410 (6 runs) |
| level 5, 300 planetary shields, no fighters | 15,000 fighters | landed with 8,900-9,130 (about 20 a shield) |
| 2,000 fighters, military 100 | 3,000 fighters | destroyed (2,500 sent) |
| any cannon, photon fired from next door first | | cannon and reaction silent; fighters and shields still fight |
| sector cannon, a photon carried in | | the missile blows up aboard; engines down |

The cannon's damage was the same in every run: landing, fuel ore ×
atmos / 100 (spending half that); entering the sector, fuel ore ×
sector / 300 (spending three times that); shields then fighters take
it. The military reaction sends that share of the planet's fighters at
about 2 damage each and they are gone; fighters left to defend cost
about 3 each. So:

* **Defender:** atmos 100 (`CannonAtmos`); sector 10 (`CannonSector`)
  only while the fuel ore is at `CannonFuel` (6,000), else 0; military
  reaction 0 (`Military`). Set on every landing that finds them
  otherwise (no turns). Fuel ore up to `CannonFuel` is never sold, nor
  drawn below half for the ship; a fortress's colonists lean to fuel
  ore (50/15/35). It is not hauled: hauling it cost a merchant about
  500 turns of trading a season (seasons below). A builder
  builds to level 3, and to level 5 from `ShieldAt` (10M treasuries),
  leaving ship shields above `ShieldFloor` there; anyone else from
  `FortressAt` (1.5M; a third of it when hunted). It sleeps in the
  strongest citadel in reach.
* **Raider:** the strike (cannon from the display, from blasts it took,
  or `CannonGuess` 5,000 for an unseen level 3; plus the reaction) must
  be outlasted by its fighters and shields with `PlanetMargin`, and
  what the shields don't take is added to the fight's cost; with a
  photon aboard it fires one from next door first. Since round 3 it
  looks before it lands ("Looking before landing" below).

**Vault safety below level 2** (round 2's third mistake: pirates took
1.4-2.1M from level 1 treasuries in 3 of 10 mixed seasons, from a
planet the pirate had landed on when it was empty). Money goes to a
level 1 treasury only while the rankings (read once a day before
stashing, no turns) show no evil trader and none in a warship, and no
other trader was seen in the planet's sector in `ThreatDays`.

**Against the dig-out hunter** (`goals/digout.go`): the same scenario
harness, a merchant leader asleep in its best planet (3,500 planet
fighters) and a pirate that knows it is there, three seeds each:

| planet | pirate | pirate's fighters lost | leader |
|---|---|---|---|
| level 2 | 10,000 | about 7,400 | evicted, destroyed, 2.68M taken |
| level 3, 6,000 fuel ore, cannon seen or not | 10,000 | 0: stays out | safe |
| level 3, 6,000 fuel ore | 20,000 | 4,691 to the cannon, then about 10,000 | evicted, destroyed, 2.68M taken |
| level 3, 10,000 fuel ore, unseen (guessed 5,000) | 10,000 | 8,425 to the cannon, then retreats | safe |
| level 5, 300 shields, 6,000 fuel ore | 20,000 | 0: stays out | safe |

The raider weighs the cannon and the planet's fighters together before
it goes in (`planetCost`; `digArmy` arms for them), so a 10,000-fighter
pirate no longer loses half its fighters to a cannon and then finds the
planet too strong; that check came after the seasons below. `BedGuard`
fits: the ship's fighters left on the planet for the night all defend,
the military reaction being 0.

Seasons (30 days, seeds 7 11 13 17 19, main 7980f73 and this change on
it; means a season):

| table | build | treasury raids (taken) | dig-outs evicting | cannon: pirate fighters lost, ships destroyed | merchant exp, day 30 | pirate exp | baron bases at day 30 |
|---|---|---|---|---|---|---|---|
| merchant ×2 + pirate | main | 4.4 (5.2M) | 4.8 | 0, 0 | 10.3k | 14.3k | |
| | this | 3.2 (3.9M) | 3.4 | 1,925, 0.6 | 10.2k | 10.6k | |
| mixed | main | 1.6 (2.7M) | 1.4 | 0, 0 | 8.5k | 7.9k | 0.2 |
| | this | 0 | 0.4 | 1,278, 0.2 | 10.1k | 7.6k | 0.2 |
| baron + merchant ×2 | main | 0 | 0 | | 20.6k | | 85% of target (2 won) |
| | this | 0 | 0 | | 20.0k | | 87% (1 won, 1 at 100% not yet held) |

Planets at level 3 or more (a season): 0-1.6 on main, 2.8-3.8 here. The
cost is colonists: merchants spent about 250 more turns a season
colonizing (level 3 takes 2,000,000), about 3% of their trading. An
earlier version hauled the cannon's fuel ore up to `CannonFuel` and
cost merchants about 500 turns more (0.5-1.2M); it was dropped.

### Ambition fit and spoilers, December 2026

In mixed seasons a baron and a thief drew area of control (the baron's
trait stubborn, so never reconsidered), built realms out of the
warlord's sectors (71 taken in one season) and came nowhere near the
win; the baron was under 50,000 net on 23 of 30 days. Now:

* **Fit** (`brain/ambition.go` `fits`): a rival reaches only for wins
  its persona can work with the goals it has. Area needs a realm
  builder (`goals.Warlord`): not a hunter, builder or thief. Bases
  need a builder (`goals.Builder`) that isn't a thief. Experience
  needs a trader (Trade 8+, not a builder), a hunter or a thief. Money
  isn't a builder's. An ambition it can't work scores 0, is drawn
  again on day one (a win before "just a trader"), and one remembered
  from before is replaced on the next login. Stubborn is stubborn among
  the wins it can work.
* **Spoilers** (`brain/spoiler.go`): from `SpoilFrom` (67%) of the
  game, a rival whose best share of a win it can work is under
  `SpoilShare` (33%) of the experience leader's share, while that
  leader is a contender (`world.Contender`), turns spoiler for the day:
  trait spoiler, Raid at least `PlanetRaidFrom`. The existing leader
  goals take it up (`goals/leader.go`, `goals/digout.go`: its ship, the
  bust ring, its citadel and treasury) through the Strategist's leader
  term; nothing new hunts. Only a rival that is neither a trader at
  heart, a builder nor already a hunter spoils (a warlord, a thief): a
  merchant never turns pirate, and a baron keeps building. The
  rankings are the only scoreboard a player is shown, so the experience
  leader is the only one it spoils for. It lists the rankings from the
  day before it may spoil (`brain/day.go`).

Seasons: 30 days, seeds 7 11 13 17 19, referee defaults (experience
26,000, 3 bases at level 3, area 65%), main 19c54d0 (calib-3) and this
change on it.

| mixed (5 personas) | before | after |
|---|---|---|
| baron / thief ambitions of area | 3 / 1 of 5 | 0 / 0 |
| warlord sectors taken by other rivals | 71 (57 thief, 14 baron) | 0 |
| baron bases share, day 30 (mean) | 49% | 65% |
| baron planets at level 3, day 30 | 0 0 0 1 0 | 1 2 0 0 0 |
| baron days under 50,000 net | 27 | 5 |
| warlord area share, day 30 (mean) | 23% | 19% |
| merchant / pirate experience share, day 30 (mean) | 42% / 30% | 47% / 37% |
| winners | 0 | 0 |
| spoiler days | | 2 (a warlord, days 28 and 30) |

| baron + merchant ×2 | before | after |
|---|---|---|
| baron reached 3 at level 3 | 3/5 (26, 27, 30) | 5/5 (28, 29, 30, 30, 30) |
| baron won (held) | 2/5 | 1/5 |
| merchant experience share, day 30 (mean) | 79% | 80% |

The two with2m barons that had drawn area (seeds 13, 19) kept it to
day 6 before and finished at 67%; with fit both reach the target. The
other three drew bases in both runs, so their later days are season
noise. Spoilers barely fire in mixed: no trader becomes a contender
before the last days, as nobody is near a target there.

### Looking before landing: the planet scanner, December 2026

Round 3's seasons found raiders landing blind. A planet the raider had
only seen in a sector display was taken for "citadel 0, 0 fighters",
so the cannon check passed. In five mixed seasons the cannon hit the
pirate 6 times, costing it 8,116 fighters. Twice a warlord digging out
a merchant on day 29 lost its ship to a 5,000-damage shot. A dig-out
whose raid failed then rearmed to 50 fighters and went back.

A veteran scans before landing: "Many a Trader have saved their hide
by scanning a planet before trying to land on it", as the Emporium
says. With a planet scanner (30,000), `L` lists the sector's planets
with their citadel, fighters, military reaction and the cannon's
atmospheric level. `Q` then lands nowhere. The list doesn't show the
fuel ore. Engine: the `planet_scan` event and action (docs/events.md,
captured December 2026).

* **Buying** (`goals/gear.go`): a rival that raids planets or hunts
  leaders buys one on its Emporium trip when its ship can carry it.
  Most warships can; the Missile Frigate can't. A late spoiler
  (brain/spoiler.go) hunts leaders too and buys one on its next trip;
  until then it stays out of planets it hasn't looked at.
* **Judging** (`goals/fortress.go`, `goals/plunder.go` `judge`): every
  raid weighs the cannon and the fight together, not only dig-outs.
  * A planet may have a cannon unless its citadel was shown below
    level 3 too recently for level 3 to be finished. Levels 0, 1 and
    2 need at least 13, 9 and 5 days.
  * The shot is the displayed fuel ore, else `CannonGuess`, times the
    scanned or displayed atmospheric level (100% if not known). At
    least the biggest shot seen is assumed.
  * With a scanner, the raider risks only the shot on entering the
    sector. It looks, then judges the landing shot and the fight. A
    dig-out that finds another trader's planet stops there.
  * Without a scanner, a planet it hasn't looked at counts as a cannon
    at its worst.
* **Dig-outs** (`goals/digout.go`): a dig-out ends if the ship is lost.
  After rearming, it goes back only if what it now carries outlasts
  the strike and is worth the cost. Only a raid that fought the
  planet's fighters is worth a refill. `digArmy` counts a cannon only
  once seen, so hunters don't buy a fleet against a guess.
* A photon aboard still silences the cannon first. Seasons have
  photons off (`TWMP_RIVALS_PHOTON`, 0).

**Scenarios** (registered 1.03d). The planet was level 3 with 6,000 fuel
ore, sector level 10% and military reaction 0. The attacker was a
BattleShip with no shields, landing with every fighter and attacking
until it landed (12 rounds at most). Each cell shows fighters lost, or
✗ when the landing failed (the ship was destroyed or ran out of
fighters):

| planet fighters, cannon atmospheric level | 1,000 aboard | 3,000 | 6,000 | 10,000 |
|---|---|---|---|---|
| 1,000, 20% | ✗ | ✗ | 3,240 | 3,171 |
| 1,000, 50% | ✗ | ✗ | 4,831 | 4,788 |
| 1,000, 100% | ✗ | ✗ | ✗ | 7,409 |
| 3,000, 20% | ✗ | ✗ | ✗ | 6,916 |
| 3,000, 50% | ✗ | ✗ | ✗ | 8,384 |
| 3,000, 100% | ✗ | ✗ | ✗ | ✗ |
| 5,000, any | ✗ | ✗ | ✗ | ✗ |

The landing shot was 1,080, 2,700 or 5,400 (the fuel ore left after
the shot entering the sector × the level). Each planet fighter then
cost about 2 (3.1 / odds 1.6). A fortress pays only for a big treasury:
1,000 fighters at 20% cost about 3,200 fighters (640,000 credits); at
100%, 7,400 (1.5M). The same 36 setups through the rival's own
`Plunder` with a scanner: it entered, looked and stayed out every time
(each look cost the 200 the sector shot took), apart from a dig-out
worth 3M at 1,000 fighters and 20%, which went in with 6,000. It lost
3,174 fighters (1,280 to the cannon, which it expected at 1,000 + 200)
and took the 2M treasury. Without a scanner it stayed out of every
planet it hadn't looked at.

**Seasons** (30 days, seeds 7 11 13 17 19, main 19c54d0 and this change
on it; means a season; main's mixed and warlord tables are round 3's
calib-3):

| table | build | fighters lost to cannons (hits) | ships destroyed by cannons | looks | treasuries taken (each) | dig-outs evicting |
|---|---|---|---|---|---|---|
| mixed | main | 1,623 (1.2) | 0 | | 0.2 (1.76M) | 0.8 |
| | this | 0 | 0 | 5.0 | 0 | 0.2 |
| merchant ×2 + pirate | main | 1,094 (2.2) | 0.4 | | 3.2 (930k) | 3.8 |
| | this | 0 | 0 | 4.2 | 1.4 (971k) | 1.4 |
| warlord + merchant ×2 | main | 0 (0.4) | 0.4 | | 0 | 0 |
| | this | 0 | 0 | 0.4 | 0 | 0 |

No raider lost a fighter or a ship to a cannon, entering or landing.
A treasury taken is worth as much as before, but the pirate takes
fewer: on main its 16 takes came with 11 cannon hits and 2 ships lost.
Two of the five seeds account for most of the drop. In seed 19 it found no
other planets until day 30. In seed 13 the merchants' level 2
planets held 2,200-3,700 fighters. The warlord kept its ship for its
realm: area at day 30 629 sectors (main 576).

### Converting on time, round 3, December 2026

At the 26,000 experience target (money off) no merchant won in round
3's review: solo merchants ended at 24,100-26,040 on day 30, too late
for the one-day hold, with their money spent. Changes
(`goals/veteran.go`, one check in `goals/holds.go`):

* **No gear from the race's money.** The day a racer drew its
  treasury for busts, the rest aboard bought 5,000 fighters and 1,000
  shields, about 1.1M (2,000 experience) in every solo season. A racer
  that knows of no hunter now buys only holds and the shield floor.
* **Starting soonest** (`expSoon`): it also starts once its riches,
  with the interest the rest of its treasury earns over the days it
  takes to bust the gap, cover the price. Interest is most of a
  merchant's late income (370,000 of 550,000 a day at 9M). A start
  made only because time presses (`expDue`) still busts only what
  tomorrow can't: busting whole days then left no turns to trade and
  missed the target by 100.
* **Which race** with money on: compare the days, not the prices
  (`richDays`). Money is won the day riches reach its target;
  experience the day they reach the gap's price, plus the days of
  busting it and the hold.
* **The kill buffer** (`expAim`): with a hunter known (`hunted`), past
  the target it buys up to target×10/9 (28,900 at 26,000), where one
  kill can't break the hold; otherwise exactly the target.
* **Converting under threat** (`expThreat`, `ExpThreat` 3,000,000,
  `ExpKeep` 200,000): a pirate that digs a trader out takes its whole
  treasury (4-7M at once in merchant + pirate seasons, then every
  other day), a kill a tenth of its experience. A racer that knows of
  a hunter converts from `ExpThreat` down to `ExpKeep`, and once one
  of its treasuries was emptied (`Planet.Robbed`) converts whatever
  comes in above it. `ExpKeep` is a ship and its holds: a merchant
  that kept nothing back was destroyed and flew an escape pod for the
  last 8 days.

Where to bust doesn't matter much: players take turns, so a hunter
never meets the buster at its site, only fighters it left there. What
a hunter meets is the sleeper, and a planet's treasury.

Seasons (`TestSeasonVictory`, defaults, 30 days, seeds 7 11 13 17 19;
the merchant's experience at day 30, mean and range; won is the day
the hold was met):

| table | build | won | experience, day 30 | left, day 30 |
|---|---|---|---|---|
| solo merchant | main 0c2bc3f | 0/5 | 25.6k (24.9-26.3k) | 92-236k |
| | this | 5/5: day 29 ×1, day 30 ×4 | 26.6k (26.5-26.6k) | 1.0-1.7M |
| | this on f068750 | 5/5: day 30 | 26.4k (26.3-26.5k) | 0.5-1.2M |
| merchant ×3 | main 19c54d0 | 0/15 | 18.8k (6.6-22.8k) | to 6.3M |
| | this | 0/15 | 21.0k (18.4-24.6k) | to 0.2M |
| merchant + pirate | main f068750 | 0/5 | 16.5k (5.7-22.6k), 4 deaths | |
| | this | 0/5 | 18.4k (6.6-25.0k), 4 deaths | |
| mixed | main 19c54d0 | 0/5 | 10.9k (3.1-14.3k) | |
| | this | 0/5 | 11.2k (5.9-14.1k) | |

No merchant was killed after it began to convert. With money on
(12,000,000, a lab switch): main won 1 of 5 (experience, day 30);
comparing the days, 3 of 5 by money (days 29, 30, 30), the other two
ending at 11.2M and 11.7M.

### Realm against the pirate, round 3, December 2026

Calibration round 3 found the pirate fighting every toll stack in its
way (155-326 a season, about 12,400 guards, 55% of what the warlord
bought, at about 8,800 of its own fighters), the mixed warlord at
12-20% area, 84-115 of its sectors standing empty, and every warlord
spending 55-75 fighters a sector where 50 count. Built
(`brain/breach.go`, `goals/realm.go`, `goals/conquer.go`,
`world/realm.go`, `world/tolls.go`):

* **Stack size, measured.** The round 2 scenario (a StarMaster against
  toll stacks beside the StarDock, about 450 fights) loses 0.71
  fighters a guard at every size: 25, 50, 100 and 200 guards cost
  0.71, 0.71, 0.72 and 0.71 a guard. A thicker stack is no better a
  trade per guard; it only makes each sector dearer to take. So
  against a hunter that fights whatever it meets the best stack is the
  thinnest that counts (50), and against one that weighs the area it
  takes against its losses, a stack above what it fights is passed and
  pays tolls.
* **The pirate** (`stackWorthFighting`, `leaderStack`): a hunter with
  `PirateStacks` (2,000) fighters fights the stacks a trader would
  (paid on `TollFight` days and cheaper to destroy than 3 days of
  tolls) and the area leader's: the owner of the most toll stacks it
  has seen, once they hold `PirateLead` (30) percent of the sectors it
  has seen, in stacks of at most `PirateMax` (100). At most `PirateDay`
  (2) a day (`Fights.Stacks`). The leader is judged only from stacks
  it was shown (`World.TollLeader`).
* **Thin realm** (`holdFighters`): every new sector gets
  `ClaimFighters` (50), no longer scaled up by Defend.
* **Refill first** (`ClaimRefill` 8): a sector of the realm that lost
  its fighters counts 8 moves nearer in `nextClaim`. Empty sectors at
  day 30 in mixed: 84-115 before, 0-3 now.
* **Thick where hit** (`holdIn`, `Realm.Hits`): a fall from a full
  stack is a hit; a sector hit `ClaimHits` (2) times is held with
  `ClaimThick` (110, Defend-scaled), above `PirateMax`. At 1 hit,
  merchants' own stack fights made about 30 sectors a season thick for
  nothing beside two merchants.
* **Retake** (`takeMode`): a warlord takes back a sector of its realm
  held by another's toll or defensive fighters (round 3: 71 lost to a
  baron and a thief, never retaken; the ambition fit has since stopped
  them drawing area).

Seasons: 30 days, seeds 7 11 13 17 19, referee defaults. Before is
calib-3 (main 19c54d0); after ran on 19c54d0 (v1, `ClaimHits` 1),
0c2bc3f (v3) and f068750 (v4, with the ambition fit, the planet
scanner and the baron race). Means; pirate stack losses are 0.71 a
guard fought.

| table | | before | v1 | v3 | v4 |
|---|---|---|---|---|---|
| mixed | warlord area, day 30 | 14.8% | 29.3% | 44.2% | 56.0% |
| | warlord reached 65% | 0/5 | 0/5 | 0/5 | 1/5 (day 30) |
| | pirate stacks fought | 209 | 9 | 17 | 27 |
| | pirate fighters lost on them | 8,800 | 330 | 600 | 970 |
| | tolls paid by others to the realm | 0.67M | 1.43M | 1.40M | 1.67M |
| warlord + 2 merchants | area, day 30 | 57.6% | 62.0% | 65.8% | 67.8% |
| | reached 65% (won) | 0 (0) | 1 (0) | 3 (3: 28 29 30) | 4 (1: 28) |
| warlord alone | won | 4/5, 27 27 27 28 | 5/5, 25-27 | 5/5, 25-28 | 5/5, 26 26 26 26 27 |

The pirate now pays 1,400-1,900 tolls a season (it paid 12-483) and
its stack fights are capped well below the old ~11,000 fighters; its
other losses are hunts and plunder. Merchants beside the warlord in
mixed pay more tolls, as the realm is three to four times the size. If
mixed area is to be harder, `PirateDay` and `PirateLead` are the
pirate's dials.

### Surviving hostile tables, round 3, December 2026

A mixed season's merchant (calib-3, seed 7) kept 1.76M in a level 2
treasury on 522 fighters while an evil pirate with 3,524 roamed. The
pirate took it, killed the merchant twice on that planet, and the
merchant then lost seven rebought freighters in ten days to offensive
fighters and mines: the game avoided each sector, but a new ship's
avoid list starts over, and the rival forgave guards after two days.
Now:

* **Scars** (`world/scars.go`): a sector where the ship died, mines hit
  it, or offensive fighters attacked it (not where it chose to fight)
  is danger for `ScarDays` (10), remembered across days and ships, and
  told to the game's plotter each day. Only rivals that don't hunt heed
  them.
* **Shaken** (`goals/pairs.go`, `goals/trade.go`): after `ShakenDeaths`
  (2) ships lost within `ShakenDays` (3), it trades the nearest usable
  pair and doesn't explore or move to better pairs further off.
* **Armour** (`goals/survive.go`): hit within `StruckDays` (3), it buys
  shields up to its floor before trading on, keeping a load's worth.
* **Known raiders** (`world.KnownRaider`): a trader evil in the
  rankings, a killer in the news, or one who attacked the rival, with
  the most fighters it was seen with (kept `ArmedDays`, 30) or
  `WrongedThreat`. A rival with a treasury of `VaultThreatAt` (1M) or
  more reads the rankings once a day before landing for the night.
* **Fortify** (`goals/vaultsafe.go`): with a known raider about and
  that much at stake (or `StashMin` once robbed), it guards the vault
  with `VaultGuardShare` (150%) of the raider's fighters, paid from at
  most `VaultGuardSpend` (40%) of all its money, `FortifyTurns` (150)
  turns a day. A guard sized to the 2,500 a pirate was seen with met
  4,642. It doesn't sleep on a vault whose guard is short, nor on one a
  raider hit within `ThreatDays`, and doesn't park in a sector holding a
  planet raided lately (`world.Raided`).
* **Cash aboard** (`goals/park.go` `menace`): with `CloakAboard` (400k)
  or more aboard, a known raider counts as a threat, so it parks and
  cloaks. Merchants below level 2 had kept 0.83M and 1.69M aboard
  uncloaked, and the pirate took both.
* **Raider flag** (`world.RaiderRanked`): a StarMaster pilot counts as a
  raider only if it is evil or was seen in the planet's sector lately.
  Before, every trader in a StarMaster did, and the merchant kept money
  aboard "below level 2" 22 times in one season.
* **Way home** (`world.WayIn`, `goals.openWayHome`): when the only way
  to one of its own planets crosses danger, the rival dares those
  sectors for the day and has the plotter stop avoiding them. In a
  with2m season a merchant lost a ship in the one sector before its
  planet, and for its last five days couldn't reach its 6.3M treasury.

Seasons: 30 days, seeds 7 11 13 17 19, referee defaults. A/B on main
cb75d17 (`nbase3`) and this change on it (`v6`); merchant+pirate on
f068750. "Robbed" counts treasury takings (`plunder: took`) from the
merchant.

| mixed (5 personas), merchant | before | after |
|---|---|---|
| ships lost a season (mean) | 1.6 (4 3 1 0 0) | 0.6 (3 0 0 0 0) |
| treasuries robbed (mean) | 1.4 (2.8M in all) | 0 |
| experience, day 30 (mean / median) | 9.7k / 12.1k | 12.0k / 12.4k |

| merchant + pirate | before | after |
|---|---|---|
| ships lost a season (mean) | 1.4 | 0.8 |
| treasuries robbed (mean) | 1.2 (2.95M in all) | 0 |
| experience, day 30 (mean / median) | 16.2k / 17.7k | 17.4k / 17.3k |

Merchant+pirate is an A/B on f068750. On cb75d17 the change alone
(no base run) lost 1.2 ships and 0.4 treasuries (0.63M, one seed): a
pirate of 5,216 fighters, never seen with more than a guess of 1,000,
took a vault guarded by 2,545. A guard can only be sized to what the
merchant has seen.

Unhindered merchants keep their experience potential (experience +
net/549, day 30): solo 28.5k before, 28.4k after; with2m 21.2k before,
21.1k after.

On calib-3's main (19c54d0), before the planet scanner, the same mixed
merchant lost 1.4 ships and 1 treasury a season, and the
merchant+pirate merchant 2.8 ships and 3.8 treasuries (3.6M).

Not yet: a merchant still loses ships to a hunter that finds it parked
(mixed seed 11: two to the pirate). The mixed merchant stays near 12k
experience by day 30, against about 18k beside a pirate alone; most of
the gap is tolls and contested pairs, not losses.

### Evil rivals convert, round 4, December 2026

Round 4's review found thieves and pirates hopeless at mixed tables:
`goals/veteran.go`'s `trader` left them out of buying experience, so a
thief ended the month with 3.3-6.5M in its treasuries at 4,900
experience and a pirate with 1.7-4.9M at 9,700, and nobody contended.
"Just a trader" also held all season in victory games. Now
(`goals/veteran.go`, `brain/ambition.go`, one check in
`goals/ships.go`):

* **Thieves and experience pirates bust** (`trader`): a thief, and a
  hunter whose ambition is experience, race for it as merchants do
  (expSoon, expDue, the kill buffer). A pirate's money still buys its
  fighters first (`arming`), and it keeps judging ships as warships on a
  bust day.
* **Alignment** (measured in seasons, not assumed): a bust is -40, and
  the StarDock went on selling torpedoes to a merchant at -14,737.
  Stealing only needs -100 or less, so busting costs the evil path
  nothing: thieves ended at -6,300 to -11,300 and stole as often as
  before.
* **No early conversion for a thief** (`expThreat`): it counts itself
  hunted always and is below 0 from stealing, not busting, so neither is
  a sign. A kill takes a tenth of its experience, while its treasury
  behind the citadel's fighters was never emptied (the pirate dug at it
  for days, evicting nobody), so it converts only as the end presses or
  once robbed. Converting above `ExpThreat` from day 14 left a solo
  thief at 24,700, and under a hunter a mixed one at 14,100, below what
  holding was worth. A pirate converts above `ExpThreat` when it knows of
  a hunter; its outlaw alignment is no sign of having begun.
* **"None" drawn again** (`brain/ambition.go` `idle`): in a game with a
  win the rival can work, "just a trader" is drawn again on day one, and
  at the next login when remembered. Without wins it stays a
  temperament.
* **Money or experience** (`ExpRace`): counting the experience race from
  expSoon's start (riches plus the interest the treasury earns while
  busting) was tried. Money-on solo merchants switched on day 27 and won
  1 of 5 (one ended at 24,650 with its money spent): busting days trade
  less, and the day's draw earns no interest. The whole price stays the
  measure, and a tie goes to money, which has no hold.

Seasons: 30 days, seeds 7 11 13 17 19, `TWMP_VICTORY_DEFAULTS=1`
(experience 26,000), main 1ef0d5c before and after; experience at day
30 from the referee's census.

| mixed (5 personas) | before | after |
|---|---|---|
| thief experience, day 30 | 4.8k 4.9k 3.9k 4.6k 6.2k (mean 4.9k) | 12.6k 17.5k 17.0k 14.3k 12.3k (14.8k) |
| pirate experience, day 30 | 10.2k 4.7k 8.3k 8.3k 7.4k (7.8k) | 16.0k 18.1k 13.4k 8.1k 15.3k (14.2k) |
| best of thief and pirate | 10.2k 4.9k 8.3k 8.3k 7.4k | 16.0k 18.1k 17.0k 14.3k 15.3k (4 of 5 at 15k) |
| merchant experience, day 30 (mean) | 8.2k | 10.9k |
| table leader, day 30 | pirate, merchant, merchant, pirate, merchant | pirate, pirate, thief, thief, pirate |
| sell-steal sessions / pirate kills | 110 / 11 | 136 / 8 |
| spoiler days (warlord) | 2 | 6 |
| rivals holding "none" past day 6 | 4 | 0 |

| solo thief | before | after |
|---|---|---|
| experience, day 30 | 5.6k 6.9k 7.6k 7.3k 7.3k | 21.3k 26.1k 23.7k 26.1k 25.8k |
| reached 26,000 | 0/5 | 2/5, day 30 (not held) |

| money-on solo merchant | before | after |
|---|---|---|
| won | 4/5: money, days 28 30 30 30 | 3/5: money, days 29 29 30 |
| net, day 30 (mean) | 12.37M | 12.43M |

Money-on merchants race exactly as before; the difference is season
noise (the two misses ended at 11.77M and 11.90M).

Nobody wins mixed yet: the leaders reach 55-70% of the target. The
pirate leads most tables, and only a spoiler hunts it (the thief and the
merchant never turn on leaders); a leading thief draws the pirate's
leader hunts, which fail against its citadel guard.

### Sleep where it's safest, round 4, December 2026

Round 4's mixed merchant died 2.2 times a season, 7 of 11 times parked
in space: `sleepsOn` refused any citadel whose guard was short of 150%
of the known raider's fighters, counted in planet fighters. A planet
fighter costs a raider PlanetLoss (3.1) tenths of its own over its
ship's odds, so that guard was about three times what it needed (mixed
seed 11: 6,714 wanted against a pirate seen with 4,476; the 3,248-3,619
it had would have cost that pirate 6,300-7,000 even in a BattleShip).

Now (`goals/vaultsafe.go`, `goals/remain.go`):

* **Guard counted as the raider counts it**: `digCost` is the planet's
  fighters × PlanetLoss / 10 over a BattleShip's odds (1.6, the best
  in 1.03d), plus the cannon's landing shot from level 3. Fortify's
  want (`vaultWant`) makes taking the planet cost `VaultGuardShare`
  (150%) of the raider's fighters.
* **Sleep unless it can be dug out** (`sleepsOn`, `digsOut`): the
  citadel is refused only when the known raider's most-seen fighters
  outnumber `digCost` of the planet's fighters and the ship's own left
  on guard, or a raider landed there within `ThreatDays`. A short guard
  sends the rival fortifying by day, not into space at night.
* **The ship's fighters guard the bed** (`bedGuard`): from level 2,
  with any raider known (not only when hunted or a contender), the
  ship leaves its fighters on the planet overnight. Round 4 seed 13: a
  merchant kept 1,299 aboard over a planet of 671, and a pirate with
  2,500 dug it out.

**Scenarios** (a merchant+pirate season saved after day 13; the
merchant's planet set to level 2, military reaction 0; the pirate set
to 4,500 fighters, knowing the planet and where the merchant was last
seen, playing 4-5 days with its real brain; each run a different
seed):

| merchant's night | runs | ships lost |
|---|---|---|
| citadel, 3,300 planet fighters | 10 × 5 days | 0 (pirate stayed out 19 times: "too strong") |
| parked one hop away, 130 fighters | 10 × 5 days | 10 (each run) |
| citadel, 2,500 | 6 × 4 days | 0 |
| citadel, 1,800 | 6 × 4 days | 5 |
| citadel, 1,200 | 6 × 4 days | 6 |
| citadel, 1,300, 1,200 kept aboard | 6 × 4 days | 5 |
| citadel, 1,300, 1,200 left on the planet | 6 × 4 days | 0 |

The pirate dug out 1,800 though its own rule (PlanetMargin) says no,
so `digsOut` gives the raider no margin: against 4,500 the rival sleeps
from about 2,320 fighters on planet and ship together.

Seasons (main 1ef0d5c and this change on it; 30 days unless said;
cut short by the session, so few seeds):

| table | build | merchant ships lost | citadel / L2+ nights | merchant experience |
|---|---|---|---|---|
| mixed, seeds 7 11 13 to day 21 | main | 1, 1, 1 | 23 / 26 | 3.3k, 3.5k, 2.0k |
| | this | 0, 0, 0 | 20 / 26 (none in space) | 3.6k, 3.9k, 0.7k |
| merchant + pirate, seeds 7 11, day 30 | main | 2, 0 | 20 / 38 | 9.2k, 21.2k |
| | this | 0, 0 | 37 / 38 | 20.5k, 22.2k |

Full main baselines (30 days, 5 seeds): mixed merchant 1.0 ships lost,
76% citadel nights, 7.6k experience; merchant + pirate 0.4, 80%, 18.0k.
Not yet measured: the full mixed and merchant + pirate matrices, and
solo and with2m merchants (no raider is known there, so `sleepsOn` and
`bedGuard` act as before; only Fortify's smaller want could differ).

### Parking from the second day, round 4, December 2026

Round 4's mixed seasons (calib-4): 10 of the pirate's 17 kills were
ships that ended the day out of turns in space, 1.65M of its 1.73M ship
loot, mostly days 5-7, before the victim had seen any deed (a merchant
with 0.7M aboard in a space lane, its level 1 still building). Now:

* **Hostile table** (`goals/park.go` `hostileTable`): a careful rival
  that doesn't hunt reads the rankings once a day for no turns
  (`goals/trade.go`), and parks every night (Wary) when an evil trader
  is listed, or from the second day at a table of `ParkTable` (4)
  traders or more (`world.Table`, `world.ListedEvil`). Before, only a
  deed or an armed stranger made a merchant Wary.
* **Reserve kept** (`goals.Strands`): a trade move is one action however
  far, so trading stops before a move that would leave fewer turns
  than the parking trip and `ParkSlack`. A planet-bust trip
  (`goals/evil.go`) stops for tonight's bed or parking spot too.
* **Where** (`Park`): with `CloakAboard` (400k) or more aboard it parks
  in a bubble rather than off-lane, and cloaks from `CloakAboard`
  (leaned) instead of `CloakQuiet` at a hostile table (`cloakAt`). With
  nothing off-lane in its hops it looks further rather than stay in a
  lane. Stopped on the way, it chooses once more near by: one merchant
  blocked on its way to its planet was followed in and lost 0.56M.
* **Beside a young planet** (`watching`) only with `minGuards` fighters
  to leave, less than `CloakAboard` aboard, and a real threat (not the
  table alone): unguarded beside the planet it visits every day, the
  ship was where the pirate looked first (5 of 9 kills in one trial).
* Tried and dropped: letting level 1 hold the money of a ship carrying
  `CloakAboard` (the tax beats the loot on paper). The pirate found the
  planets: 0.27M a season of treasury raids in merchant+pirate, 0.65M
  in one mixed season, and the merchant's experience fell.

Seasons: 30 days, seeds 7 11 13 17 19, referee defaults, on main
1ef0d5c. "before" mixed is a rerun on 1ef0d5c (calib-4 on b3926bb in
brackets).

| mixed (5 personas) | before | after |
|---|---|---|
| pirate kills a season | 2.2 (3.4) | 1.6 |
| kills of ships out of turns (all seasons) | 5 (10) | 1 (a baron) |
| pirate ship loot a season | 0.27M (0.35M) | 0.03M |
| treasury raids a season | 0.25M (0.20M) | 0 |
| merchant experience, day 30 | 8.6k (7.9k) | 10.0k |
| nights out of turns, merchant/thief/warlord | 32/30/24 | 0/3/1 |

| merchant + pirate | before | after |
|---|---|---|
| kills (all seasons) | 3, 0.92M loot | 1, 10k loot |
| merchant experience, day 30 | 18.7k | 18.8k |

Solo merchant (no hostile table, so only the rankings read changes):
experience potential 28.4k against calib-4's 28.9k (median 28.6k
against 28.4k); 4 of 5 won on day 29-30, seed 17 ended 70 short.

Not yet: parked ships are still found by the pirate's probes (7 of the
8 mixed kills), barons out of turns while racing (their own goals), and
a merchant whose stash or bank errand takes the last turns.

### The warlord at hostile tables, round 4, December 2026

Calibration round 4 found the mixed warlord destroyed by the pirate on
days 5-11 in four of five seeds: out of turns at its pair with 0-333
fighters aboard, or parked beside its young planet where the pirate
had seen it (416 guards against 4,172). Its Caution (6) is below the
one that fears armed strangers, so it slept wherever its turns ran out
until the first kill, and from then carried a careful trader's
`DefenceFighters` (600-1,750) that its claim trips couldn't use: the
realm stood still for about five days a kill. Built
(`goals/realmsafe.go`, `goals/realm.go`, `brain/warlord.go`, and three
hooks in `goals/park.go`):

* **Rankings daily** (`Survey`): among other traders a warlord reads
  the rankings (free), so an evil trader is a known raider
  (`world.KnownRaider`) from the first day. Its threat is that, an
  attacker or a killer in the news (`world.Menace` without strangers):
  merchants beside a warlord arm against its StarMaster (1,500 seen)
  and never attack, and a night's reserve against them cost area for
  nothing.
* **Reserve** (`RealmReserve`): threatened, it keeps `RealmGuard`
  (50)% of the threat aboard, at most `RealmReserve` (2,000) and half
  its ship's, and leaves them on guard at night (guards fight about
  2:1, and a hunter must beat them before the ship). This replaces
  `DefenceFighters` in `realmKeep`: everything else is the realm's.
* **A bed inside the realm** (`RealmBed`, `RealmWary`): threatened, it
  parks every night in a sector of its realm that holds a full stack,
  not a port's or its pair's (traders are seen there by day), with no
  one else seen there lately, at most `RealmBedOpen` (1) neighbour it
  doesn't hold and at most `RealmBedHops` (4) moves away; it prefers
  that to watching its young planet. Probes die at its stacks, and
  nobody passes through. A claim shares the sector with the guards: the
  park deploys guards and claim together, and the morning's recall
  leaves the claim in toll mode (`RealmStay`; before, a warlord that
  parked in a sector of its own took the claim back aboard).
* **The treasury's interest** (`WantRealmDraw`): a warlord that sleeps
  in its citadel puts what is aboard into the treasury (remain.go), out
  of the tax and earning 4% a night, and never took it out: solo
  warlords ended with about 0.4M there. In the morning, with
  `RealmDraw` (50,000) or more there, its vault within `RealmDrawTrip`
  (15) turns and sectors to claim, it draws it all for fighters.

Tried and dropped: holding a sector thick (as if hit) once its listed
tolls reached 2,000. Toll income rose (1.48M a season in mixed, from
1.0M), but busy sectors were most of the realm: 64-71 fighters a
sector against 50-52, and area at day 30 fell to 29-42% in mixed and
56-63% beside two merchants. Hoarding in the treasury (4% a night) and
claiming in a late blitz was modelled and not built: with the realm's
tolls forgone and a claim rate of 4,000-6,000 fighters a day it wins
at most a day or two, and only when income is the limit.

Seasons: 30 days, seeds 7 11 13 17 19, referee defaults (area 75%).
Before is main 1ef0d5c ("base") and calib-4 (b3926bb: the same code
but the target); after is this change on 1ef0d5c. Area is the
warlord's at day 30; reached is the first day at 75%.

| table | build | area d30, median (mean) | reached 75% | warlord deaths a season | fighters bought |
|---|---|---|---|---|---|
| solo | calib-4 | 84.3% (83.1%) | 5/5: days 27 27 27 28 29 | 0 | 44.5k |
| | base | 82.6% (81.5%) | 4/5: days 27 27 28 28 | 0 | 44.3k |
| | after | 85.6% (84.4%) | 5/5: days 26 26 27 27 29 | 0 | 45.7k |
| warlord + 2 merchants | calib-4 + base (6) | 65.7% (66.0%) | 0/6 | 0 | 37.3k |
| | after (8) | 66.1% (65.5%) | 0/8 | 0 | 37.0k |
| mixed | calib-4 + base (10) | 45.9% (44.6%) | 0/10 | 0.4, all out of a citadel | 27.5k |
| | after (12) | 47.0% (48.4%) | 0/12 | 0.33 (3 in its citadel, 1 before the reserve) | 31.1k |

"After" pools builds that differ only where named: mixed v4 (3; armed
strangers still counted), v5 (4) and v6 (5; the reserve bought before
the realm starts, `DefenceFighters`); beside two merchants v4 (2), v5
(5), v6 (1). With the thick busy stacks (v2/v3, dropped) mixed fell
to 37% and with two merchants to 59%. Tolls collected in mixed: 0.98M
a season (v6) against 0.80-1.02M before.

Not yet: in mixed seed 17 the pirate dug the warlord out of its level 2
citadel on day 21 (1,054 planet fighters against 1,517), and twice
more in v6's seed 17: a citadel in reach beats parking (`remain.go`
`Bed`), even where the realm would hide it. Mixed income is still half of solo's (contested pairs, and some
300 turns of colonizing and hauling on days 3-5 for a planet whose
treasury a warlord only passes money through).

### Leaving a found base, December 2026

In QA a player found a rival's planet, which it had built on a space
lane, and the rival kept building it. A caller whose base had been
found built again somewhere else. Now (`world/found.go`,
`goals/abandon.go`):

* **Found** means the rival was shown that someone else was at the
  planet's sector since it made or claimed the planet. That is one of:
  the planet showed another owner, or its fighters stopped the rival;
  the mail told of the planet attacked (`planet_invaded`,
  `fighters_destroyed`/`shields_destroyed`/`fighters_lost` with
  `planet`); the mail told of a trader in its sector (`fighters_destroyed`
  or `fighters_lost` with `sector`, `mines_detonated`,
  `entered_sector`); or its treasury was robbed (`Planet.Robbed`). The
  Ferrengi don't count. The signs are kept per sector in
  `Estate.Intruded`.
* At login, a rival with any Caution abandons each found planet
  (`AbandonFound`). A reckless trader keeps building. The planet
  leaves `Estate.Planets` for `Estate.Abandoned`, so nothing invests in
  it any more: no colonists, products, money, fighters or bed. It stays
  the rival's, and it counts for the rival in the wins as long as the
  rival owns it (the race for bases counts abandoned planets at the
  win's level, `abandonedBases`). It no longer stops a new Genesis.
* **Strip** (any citadel level, while it is still the rival's): the
  treasury comes out on the first trip. Colonists, then products in the
  room left, go to the rival's new planet once it has one. This takes
  1 + Build/3 colonist trips at most. If the planet shows another owner
  or its fighters stop the rival, it is someone else's (Lost), and
  plunder's rules apply to it.
* **A new site** stays more than 2 hops from any abandoned base and any
  sector with a found sign (`world.Burned`). New planets never reuse an
  abandoned planet's name, because the mail names planets only by name.
* **Hunters** (`RaidsPlanets`) go back to look at each abandoned base
  every 2 + (10 - Raid)/2 + sector mod 3 days, as one of the day's
  planet trips (`Revisit`, a `Plunder` of it). If the planet is still
  the rival's, the hunter lands and leaves. If someone claimed it and
  built it up, it is a prize like any other: the hunter fights the
  planet's fighters if they are worth fighting, takes the treasury, and
  claims the planet if it can hold it.
