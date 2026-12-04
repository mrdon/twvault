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
cautious), and its habits. Grudges are kept per race as well as per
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

`rivals.PlayNight` for each rival, in slot order during
catch-up:

1. Load Memory; seed the random source from (universe, slot, date).
2. Start the session with `Caller.Name` = the rival's name and an
   event log; wire it to a Driver.
3. Login goal; the World fills from the login screens (status, news,
   mail).
4. Strategist picks the focus and the agenda.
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

```
twmp/internal/rivals/            public API: the only importable package
twmp/internal/rivals/internal/
    driver/    the event stream as calls
    world/     beliefs from L2 events; paths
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
