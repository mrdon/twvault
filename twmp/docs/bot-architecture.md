# Rival architecture

How a computer rival is built: its layers, how a day runs, and how it
grows as the event stream does. What rivals are for and how they fit
the server is in [bots.md](bots.md); how well they play, in
[bot-playbook.md](bot-playbook.md).

## Shape

Civ V splits its AI into a strategic layer (a grand strategy, rechecked
now and then) and tactical layers that carry it out. Rivals do the
same, plus a reactive layer for surprises, because a TradeWars day is
full of them (fighters in the way, a Ferrengi, a busted theft):

```
                   persona (flavors, dials, skill, trait)
                                  |
 events ──> World ──> Strategist: the day's focus ──> Agenda of goals
 (L2)       (beliefs)        (once, at login)               |
              ^                                             v
              |            Reflexes (interrupts) ──>  Goal.Step()
              |                                             |
              └─────────────── Driver <──── actions ────────┘
                         (stream in, commands out)
```

Every box is plain Go with no knowledge of the emulator except the
Driver. Every decision is a function of the World, the persona and a
seeded random source, so the same inputs give the same commands.

Rejected: one big state machine (the pair trader's shape; it doesn't
grow past one job), behaviour trees for everything (verbose for
long-running goals, and our goals are few), GOAP and HTN planners (more
machinery than a dozen goals need), and search (MCTS; too slow when
each step runs the emulator, and hard to explain).

## Layers

### Driver: the event stream as calls

The pair trader reacts to events in callbacks, which makes every goal a
tangle of "what was I waiting for". The Driver turns the stream into
blocking calls, so a goal reads like a script:

```go
d.Do(ctx, "move", map[string]any{"sector": 83})  // returns the done event
d.Send(ctx, "y", events.PromptYesNo)             // returns the reply turn
d.Prompt()                                       // the prompt kind we're at
```

* A reader goroutine decodes each line and feeds it to the World as it
  arrives, in order. The brain runs on one goroutine and only waits on
  the Driver; it never looks at the wall clock, so timing can't change
  a decision.
* `Do` sends with an id and returns at its `done`; `Send` returns at
  the turn that answers it. The turn's L2 events are in the World by
  then (it waits for `turn_end`).
* `Can(action)` says whether the session offers an action, so goals
  that need a missing one switch themselves off (see "Growing").
* `ToCommand()` gets back to the command prompt from wherever the game
  is, by known escapes per prompt kind, until the engine has an action
  for it. A goal that ends anywhere odd calls it.

The Driver only consumes the stream through its documented schema, so
it lives with the rivals in twmp. If helpers or the pair trader want it
later, it can move to twvault as a general client.

### World: what the rival believes

A reducer: `World.Apply(event)` for every L2 event, nothing else. That
keeps fog of war by construction: the rival knows only what it was
shown.

* **Self:** the latest `status` (sector, turns, credits, holds, cargo,
  fighters, shields, alignment, experience, gear).
* **Map:** sectors seen, their warps, and the day each was last seen;
  the graph for paths (`Path(from, to)`, nearest unexplored) without
  spending turns on `plot`.
* **Ports:** class and products from `sector` and `port` events, and
  prices from `trade` events, each with the day seen.
* **Others:** traders met (where, when, ship, fighters), `rankings`,
  `news` entries.
* **Own assets:** fighters and mines deployed (`deploy`, less what
  notices say was destroyed), planets (`planet`), busted ports.
* **Today:** what happened this session, for the ledger and the log.

Everything is sorted when read (by sector, then name); Go maps never
decide an order.

### Memory: what survives the night

The World's long-lived parts, plus:

* **Ledger:** per trader, entries with a cause, a weight and a day
  ("attacked me in 412: -40, day 9"). Weights fade by the persona's
  Forgiveness. Opinion is the sum. Built from notices and news.
* **Commitments:** truces offered, warnings given (so a strike follows
  a warning, as the research asks), the current long goal.
* **Habits:** this universe's learnable quirks, drawn once from the
  seed (always trades at the same pair, deploys in dead ends, logs off
  at StarDock).

JSON at `.twmp/bots/<slot>.json` in the game directory, with a format
number, so it is saved and restored with the snapshot.

### Races and persona: who the rival is

Rivals come in **races**: factions players learn, each with a named
leader and members. A race is data, not code: it picks from the
archetypes' tested behaviour and tunes it, so no race can break
anything.

| Field | Preset example | At creation the owner can |
|---|---|---|
| Name | "Varn Combine" | rename |
| Leader | "Madame Oro" | rename |
| Member names | a pool or pattern ("Varn Hauler ___") | edit |
| Doctrine | a mix of archetypes and roles (mostly Merchants, a few enforcers) | choose the mix |
| Temperament | flavors (Trade, Raid, Build, Defend, Explore, Hoard; 0-10) and dials (Boldness, Forgiveness, Loyalty, Chattiness) | sliders, within fixed ranges |
| Voice | a voice pack (see Voice) | pick one |

A few preset races ship in code (a catalogue, like the ship presets).
The creator picks races, renames them or starts a new one from a copy,
and sets how many rivals each brings. The universe stores its own copy
of each race, so changing a preset later never changes a running game.

Names follow 1.03d's alias rules (length, CP437) and must not clash
with each other or with humans already in the universe. Difficulty is
the universe's, not the race's: sliders tune style, never skill.

A rival's **persona** is its race's data plus what its seed draws for
this universe: small jitter on each flavor (as Civ V did), its role in
the race, one hidden trait (bluffs, holds grudges forever, backstabs,
cautious), and its habits.

As built (`agent/persona.go`, `agent/traits.go`): presets merchant,
pirate and baron (Planet Baron), plus careful, reckless and raider;
each flavor and dial is jittered by one either way from the universe's
seed and the rival's name (never the date, so it is the same every
day). The hidden trait is one of opportunist, stubborn, spoiler and
turtle, drawn with odds from the persona's numbers (pirates are mostly
opportunists and spoilers, barons turtles). `Caution()` is derived,
(Defend + 10 - Boldness + 1) / 2, and gives the presets the values the
old Caution field had. Races and their storage aren't built yet. Grudges are kept per race as well as per
rival: hit one Varn hauler and the Varn remember.

### Strategist: the day's focus

Once per day, at login. For each focus (trade, explore, build, defend,
raid, revenge), a utility score:

```
score = flavor[focus] x Σ consideration(World, Memory)
```

Considerations are small curves over facts: "credits below what the
next upgrade costs", "no good pair known", "opinion of the weakest
nearby rival", "a planet under level 2", "turns left". The winner
becomes the day's focus and fills an **Agenda**: an ordered list of
goals with a turn budget each. A focus can't change mid-day (Civ V's
commitment), but the agenda can be re-filled when it runs dry.

Each decision is logged with its reasons ("focus raid: grudge vs Bob 40
x Boldness 7 = 280; trade 190"), for tests, tuning, and a sysop's
"why did it do that".

As built (`brain/strategist.go`): the foci are trade, explore, raid,
revenge, defend, build and steal (an Evil persona's only). Each scores its flavor (revenge: Boldness)
times the sum of a few considerations of 0-40 read from the World:
trade "living" 20, "upgrade" 15 while the next better ship is out of
reach, "pairs" 10 once enough good pairs are known; explore "no pairs"
20 and "unmapped" up to 15; raid "prey" (traders seen lately it
out-guns, or with no more fighters than a Freighter) and "armed";
revenge the grudges still held (Forgiveness sets how long); defend
"threat", "wronged" and credits aboard; build the funds for a first
planet, a planet short of colonists (20) or of a citadel's products (10);
steal (Villainy) a base 10, "evil" 15 once below -100 alignment, "next
stage" 15 when a planet bust or a jettison is due.
A turtle's defend gets +50%, the ambition's foci +25%. The focus is
picked by a weighted roll among the best three, none under half the
best (`agent.Pick`), on its own seeded source (`Rival.Plan`), so a
goal's draws never shift the focus.

```
focus explore: Explore 8 × 37 (base 5, no pairs 20, unmapped 12) = 296; all: explore 296; trade 40; raid 0 (no goals); ...
```

The focus picks the day's planner from `brain.Planners` (focus ->
planner). A focus with no planner yet (revenge) is scored and
logged but can't be chosen, so the day falls back to the best focus
that can. New work plugs a planner into the map and its focus starts
competing. Every planner is built on the same day of errands and
trading (`brain/merchant.go`: shipyard, bank, outfit, shop, scout, and
a cautious rival's parking), so safety and upkeep never depend on the
focus. Every errand that shops (the Shipyards, the Emporium, the bank,
the commission, Genesis and planet-bust gear, the drive, a class 0
port, beacon fighters) is `goShop` then `acquire` (goals/stardock.go):
one rule each for an unsafe or unreachable shop, refused moves,
drawing on the bank, buying what the credits cover, a declined buy,
the log and the refresh after; prices from goals/prices.go (paid last,
else the list, ships from the catalogue). The Strategist's "upgrade"
consideration (`UpgradeCost`) judges ships by the same `upgrade` test
as the Shipyards errand (`NextShip`), so it never saves for a ship the
errand won't buy:

* trade and explore run the Merchant planner; an explore day spends
  its first moves exploring before choosing a pair, wants more pairs
  known, and settles for less (goals/persona.go);
* raid runs the Raider planner: hunt first, then trade. Only a persona
  that `Hunts()` and carries `HuntFrom` fighters scores it at all;
* defend runs the Merchant planner, and its day ends parked with the
  fighters on guard even with no threat in sight (goals/park.go). Any
  threatened cautious rival parks whatever its focus.
  The night (December 2026, after a 7-day game where a player found
  all three rivals with a few ether probes, 0 fighters aboard, a hop
  or two off their pairs): it looks `ParkHops` away or more (a hop
  more per `ParkHopCredits` aboard, up to `ParkHopsMax`), prefers a
  dead end and shuns the sectors beside its pair's ports (a holo scan
  from either shows them); every fighter it has goes out on guard,
  however few, since any fighter kills a probe; and each morning it
  leaves `Pickets` behind in last night's spot as a decoy, so lone
  fighters dot the places it has hidden and a lost probe says nothing
  of tonight's. Nothing is dropped beside tonight's spot or on the way
  in: a picket there, or a trail, only shows where to look. At a
  crowded table with no deed seen it still carries `TableFighters` to
  leave on guard, and buys its defence on up to `GuardShops` extra shop
  trips (again after a new ship, whose trade-in takes the fighters)
  and on its way to park,
  even while saving for a ship once `GuardLate` turns are left.
* build runs the Builder planner (brain/builder.go): trips for
  colonists from Terra and hauls of the next citadel level's products
  first, then trade. A rival that keeps its money on a planet (a
  builder, Build 6+, from the start; anyone else once its wealth passes
  `VaultAt` leaned by Caution, Build and Hoard: goals/vault.go) runs
  the estate's errands on any day, a non-builder only to a level 2
  citadel and `VaultTurns` a day:
  Genesis once rich, in a base site from the warps it has seen
  (world/sites.go on the hiding places' map, world/bubbles.go: a
  bubble's deepest free sector or a two-entrance sector, picked by a
  Defend vs Explore and Boldness weighted roll, believed from half
  confidence and confirmed by the same back-door test as a parking
  spot, goals/hide.go: entrances avoided, no course from Sol), a citadel
  level when the planet holds what it takes, a Federal commission, and
  the treasury (untaxed, 4% a night) once its citadel is the level the
  rival trusts (1 while it knows of no hunter or raider, else 2:
  anyone can land on level 1 and empty it), with planet fighters left
  at level 2 (`VaultGuard`). Until that citadel stands, the planet's
  work comes before trading on every day (`goals.Exposed`).
  knobs.K.TreasuryCap limits what it keeps there (a stand-in, not a
  game rule).
* steal runs the Thief planner (brain/thief.go): one evil stage a day
  before trading, in the veterans' order: planet busts for experience
  (Genesis torpedo, land, Atomic Detonator; the same Genesis price and
  steps as building), colonists jettisoned for alignment, then
  sell-steal at ports that buy equipment, never at a port that busted
  it (World.Busted, permanent: 1.03d shows no other trader's bust).
  Stock 1.03d remembers no successful steal, so it works one port. With
  the last-steal backport (World.LastSteal, from fixes.Applied) a second
  steal running at one sector is a sure bust, so it works two adjacent
  ports, alternating, and never steals twice running where it last stole
  this session (Crime.StoleAt); with no such pair known it stops
  (goals/stealpair.go).

**Goals read the persona** through goals/persona.go: knobs stay the
shared defaults and a persona leans them (`agent.Scale`: the knob at 5,
half at 0, 1.5x at 10). Explore sets how far it looks before choosing
a pair, how many pairs it wants and its scouting turns; Trade how
picky it is about pairs (low Trade takes any pair near the best, which
also spreads rivals); Hoard the share of spare credits spent on gear;
Raid and Defend the split between fighters and shields; Defend (and
turtle) the shields carried while saving. The merchant preset gives
the knobs themselves.

### Ambition: the long game

Above the daily focus, each rival has an **ambition**: one of the win
conditions in [victories.md](victories.md) (area of control, planet
bases, capitals, most money, most experience) or `none`, "just a
trader": some rivals are the cast, not contenders.

* **Day one:** drawn with the persona (`Persona.Jitter`, seeded by
  universe and name), by a weighted roll among the best three, each
  scored from the flavors it needs: area = Defend + Raid, bases =
  Build + Defend, capitals = Raid + Explore, money = Trade + Hoard,
  experience = Trade + Raid, none = 9.
* **Reconsidered** every `AmbitionDays` (5) at login, from the flavors
  plus a little (+3) for being well on the way by the rival's own state
  (wealth, experience, fighters; fog of war: never the others'). The
  current ambition holds by `AmbitionHold` (5) or `AmbitionMargin`
  (30%), whichever is more (both together let a weak area of control,
  9, hold off a baron's bases, 18, all season); `none` holds by twice
  the hold and the margin together (seasons showed every "just a trader" turning to most
  money within a week of getting rich). A stubborn rival never changes. The rival's memory keeps the ambition and when
  it was last weighed.
* **Weighed by progress** when the rival knows the game's wins
  (`rivals.Day.Wins`, what the game page shows every player;
  `brain/progress.go`): each ambition's score is multiplied by its own
  progress toward that win (wealth with treasuries, experience with what its riches would buy,
  planets credited for each citadel level and half a level building,
  realm sectors with the target's fighters) over the share an
  unhindered rival of the matching persona has by the same day (pace
  curves from round-1 seasons), bounded to ×0.25-×2 and trusted fully
  from day 10. Since each target is set so its persona reaches it in
  about 30 days, these factors compare across wins: the rival pursues
  the win it is best placed to take, and the hold and margin still
  apply. A win the game doesn't have (Capitals, for now) scores 0, and
  a day-one draw of one is drawn again. "Just a trader" is left
  unweighed, and a contender never falls back to it. Without targets,
  flavors alone, as before.
* **It tilts, never overrides:** the foci an ambition leans toward
  (victories.md's table) get `AmbitionTilt` (+25%) on their scores.
  Beyond that, rivals don't check wins, but a trader races by the
  game's money and experience targets (`rivals.Day.Wins`, public
  rules): it buys the experience gap with planet busts once its money
  covers it, when that costs less than the money target
  (`goals/veteran.go`, bots.md "Buying experience").

```
ambition none kept (9, 18 held): money 16; experience 11; none 9; ...
ambition none -> money: Trade 10 + Hoard 6 + wealth 3 beats 18 (9 held); ...
ambition area -> bases: Build 10 + Defend 10; 8% of target, pace 8%: ×105% beats 14 (6 held); ...
```

### Goals: doing it

A goal is a small resumable state machine:

```go
type Goal interface {
    Name() string
    Needs() []string                     // actions it uses
    Step(ctx context.Context, b *Bot) Status // one action, then Running, Done or Failed
}
```

`Step` does one action through the Driver and updates its own state,
so the runner can check reflexes and budgets between steps. First
goals, from what the stream has now:

| Goal | Uses | Notes |
|---|---|---|
| Login | `send` | alias and ship name on day one; through the opening screens |
| Explore | `move` | toward unexplored sectors, nearest first, within budget |
| TradePair | `move`, `trade` | the pair trader, generalised: pick a pair by skill, stop at 30% |
| BuyGear | `buy` | holds, fighters, shields by the persona's ratios and the day's prices |
| Defend | `deploy` | fighters at home and in dead ends on its routes |
| Steal / Rob | `steal`, `rob` | within the playbook's safe limits; never at a busted port |
| Strike | `attack`, `attack_port` | only after a warning, with fighters by the formula |
| Retire | `send` | back to a safe sector, quit |

Later, as actions land: Genesis and planet work, Mail, Bank, Scan,
FedPolice.

### Reflexes: surprises

Checked between steps, highest priority first. A reflex can take over
for a step or end the goal:

* At an `encounter`: pay the toll, retreat or attack, by Boldness and
  the fighter formula.
* Busted: mark the port, end the goal.
* Attacked or blown up: note it in the ledger; regroup or retire.
* Turns low: switch to Retire.
* An action failed with `unexpected` or `timeout`: `ToCommand()`, then
  drop the goal.
* Three failures in a day: retire for the day (a rival must never
  loop).

### Skill and mistakes

Skill is the persona's switches plus a seeded chance of a mistake at
fixed decision points: take the first pair, not the best; skip
haggling; overbuy fighters; poke a Ferrengi. Mistakes are drawn from the
seeded source, so they are deterministic too, and a habit is just a
mistake made every time.

### Voice

Mail is code, not language generation: templates with slots, chosen
deterministically.

* A **voice pack** is a set of templates per occasion: first contact,
  warning, strike, taunt after a win, grudge named, truce offered,
  truce broken, thanks for a fair trade. Several templates per
  occasion, so mail doesn't repeat word for word.
* **Slots** are filled from the ledger and the World: `{them}`,
  `{sector}`, `{cause}` ("hit my fighters"), `{count}`, `{leader}`,
  `{race}`. A cause has a fixed phrase per voice pack.
* The seeded random source picks the template; Chattiness sets how
  often a rival writes at all.
* Every line is checked to fit the game's 160 characters with its
  longest slot values, at build time for preset packs.

So a warning reads "Your planet in 233 looks lonely. -- Krell,
Ashfang Raiders" from a menacing pack, and "We'd hate to see anything
happen to 233. Regards, Oro" from a formal one. Players learn a race's
voice the way they learn its doctrine.

Owners pick a pack; writing their own templates can come later, if at
all (free text other players receive needs limits). Until the engine
has a `mail` action, mail goes to the day's log only.

## A day

`rivals.PlayNight` for each rival, in the night's order
(`rivals.Order`: the slots rotated by the date, so no slot always
gets the restocked ports first) during catch-up:

1. Load Memory; seed the random source from (universe, slot, date).
2. Start the session with `Caller.Name` = the rival's name and an
   event log; wire it to a Driver.
3. Login goal; the World fills from the login screens (status, news,
   mail).
4. Strategist reconsiders the ambition, then picks the focus and so
   the day's planner.
5. Loop: reflexes, then the current goal's `Step`, until the agenda is
   done or turns run low. Caps: actions per day, failures per day, and
   a wall-clock and CPU backstop like a human turn's.
6. Retire, quit, wait for the game to exit. Save Memory and the day's
   decision log.

## Growing with the event stream

Nothing hard-codes what the stream lacks:

* Goals declare `Needs()`. The Strategist ignores goals whose actions
  the session doesn't offer (`Driver.Can`), and a focus with no
  runnable goals scores zero. A new action turns a goal on with no
  other change.
* World reducers ignore event types they don't know, and new ones are
  added as new reducers.
* Memory has a format number; a newer rival loads an older file and
  fills in defaults.

## Testing

* **World:** feed captured event streams (`testdata`, from real
  sessions per CLAUDE.md) and check the beliefs.
* **Strategist and goals:** against a fake Driver that replays a
  captured stream and checks the commands sent. Same inputs, same
  commands, every run.
* **A real day:** a rival plays a fresh universe on the emulator, like
  the pair trader's test: it logs in, trades at a profit, quits.
* **A season:** 30 game days, three rivals, through catch-up. Nothing
  crashes or loops; credits grow; time per rival day measured.

## Boundaries and packages

Rivals are one self-contained part of twmp, `twmp/internal/rivals`.
The rest of twmp sees a small API; everything else sits under Go's
`internal/` directory, so the compiler refuses imports from outside.
The exception is `world` (with the `knobs` it reads): what a player
in a seat can know is the same for a rival and for Kelvin Helper,
the built-in helper (`internal/assist`), so both learn through one
model.

```
twmp/internal/rivals/            public API
twmp/internal/rivals/world/      beliefs from L2 events; paths (shared
                                 with the built-in helper, docs/helper.md)
twmp/internal/rivals/knobs/      the judgement numbers world and goals use
twmp/internal/rivals/internal/
    driver/    the event stream as calls
    races/     preset catalogue, race validation, personas
    brain/     memory, ledger, strategist, agenda, reflexes
    goals/     one file per goal
    voice/     voice packs, templates, slots
    store/     universe_races, universe_rivals (Postgres)
```

**The public API** (`rivals`) is all the rest of twmp uses:

* `Presets()`, `Race`, `(Race).Check()`: for the new-game form.
* `Add`, `Retire`, `List` (rivals and races of a universe): for the game
  page and the Sysop console.
* `PlayNight(ctx, Night) error`: plays every rival's day for one night.
  `Night` carries what it needs from outside: the game directory, the
  game version, the date, the universe id and seed, and limits.

**Who calls what:**

* `turns` runs catch-up. It gets a night hook (an interface it
  defines), which twmp's `main` wires to `rivals.PlayNight`. `turns`
  never imports `rivals`.
* `web` calls the public API for forms and pages, through `admin` where
  an action must be audited.
* `rivals` imports twvault (`internal/events`, `internal/game`) and
  twmp's `db`; it never imports `turns`, `web`, `universes` or `news`.

`architecture_test.go` checks the last rule, the way it already checks
that twvault never imports twmp.

Inside `rivals`, layers only call down: goals use the driver and world,
the brain uses goals, races and voice; only the public package wires
them together and talks to `store`.

Build order: Driver and World first (testable on captured streams),
then the Login, Explore, TradePair and Retire goals and a one-focus
Strategist (a Merchant that matches the pair trader), then the runner
in catch-up, then the other focuses and archetypes.
