# Game event stream

`twvault --events FILE` (or `TW_EVENTS=FILE`) writes a TradeWars session
as JSON lines, one event per line, so helpers (SWATH-style trackers,
bots, UIs) can follow the game without scraping a terminal. This document
is the contract. `internal/events/schema.go` holds the matching Go types;
when they disagree, fix the code. A session recorded with `--record`
replays to the same stream ([replay.md](replay.md)).

Schema version: **1**.

## Rules

- Every line is one JSON object with `v` (schema version), `t`
  (milliseconds since the stream started) and `type`.
- Consumers must ignore fields and event types they do not know. Adding
  an optional field or a new event type is not a breaking change; it is
  documented here first. Renaming, removing or changing the meaning of a
  field is breaking and bumps `v`.
- Optional fields are left out when unknown. Absent means "not known",
  never zero.
- Semantic (L2) events are **version-neutral**: the same fields mean the
  same thing for TW2002 1.03d and 3.x. Version-specific knowledge lives
  in decoders, not in the schema.
- **Fog of war**: L2 events hold only what the game showed the player,
  or the player's own state. A decoder reading data files may only
  decode the player's own records, and records of things the game is
  displaying to the player at that moment. One exception: the
  universe's warps (every sector's warps out) are player knowledge,
  since the course plotter finds routes over them for no turns, so any
  player can map them all (zero-turn mapping); `warp_map` carries them.
  Nothing else of a sector the game isn't displaying (ports, planets,
  fighters, mines, ships) may go out. Only a referee may read all
  records (`internal/tw103d/census`, twmp's win checks): it never feeds
  events, players or rivals.

## Layers

| Layer | Events | Default |
|-------|--------|---------|
| L0 raw | `open` `close` `read` `write` `lock` `unlock`; a turn's `keys`/`out` | file events only with `--events-raw` |
| L1 turns | `turn`, `turn_end` | on |
| L2 semantic | `status` `sector` `port` `trade` `msg` `notice` `confirm` `planet` `planet_scan` `deploy` `buy` `scan` `combat` `course` `encounter` `bank` `news` `rankings` `game` `explored` `deployed` `avoids` `warp_map` `treasury` | on |
| session | `start` `exit` | on |
| input channel | `error`, `done` | with `--events-in` |

L0 file events show everything the game reads, the whole universe
included, so they are opt-in: `--events-raw` (or `TW_EVENTS_RAW=1`).
`start.raw` says whether they are on.

Order: L0 file events come as the game makes them, before the turn whose
output they led to. A turn is written when the game waits for input (see
"Where a turn ends"). The L2 events for a turn follow its `turn` line and
carry its `seq`; a `turn_end` line with the same `seq` comes last.

## Session events

`start`: `game` ("tw2002"), `version` (twvault's version ID, e.g.
"1.03d", "3.34b"), `player` (the BBS user name the game was given; the
trader may use an alias), `node`, `raw`.

`exit`: the game exited.

## L0: file events (raw only)

| type | fields |
|------|--------|
| `open`, `close` | `file`, `handle` |
| `read`, `write` | `file`, `off`, `len`, `data` (hex, at most 4096 bytes), `truncated` (true if `data` is cut) |
| `lock`, `unlock` | `file`, `off`, `len` |

Back-to-back reads (or writes) continuing through a file are merged into
one event.

## L1: turn

One exchange: what the player sent since the previous turn and what the
game printed until it next waited for input with an answer to show.

| field | |
|-------|-|
| `seq` | 1, 2, 3...: increases by one per turn |
| `keys` | keys sent (CP437 decoded to UTF-8) |
| `out` | output, CP437 decoded, ANSI escapes kept |
| `text` | `out` with escapes stripped. Cursor positioning is lost, so drawn screens garble; use `screen` for those |
| `screen` | the rendered 80x25 screen at the wait: rows, trailing blanks trimmed, blank rows at the bottom left out |
| `cursor` | `[row, col]`, 0-based |
| `prompt` | `{"kind", "line"}`: what the game waits for, and the cursor's row up to the cursor (or the row above, when the prompt ended with a newline) |
| `in_reply_to` | the `id` of the `send` whose keys this turn holds (see "Input channel"); absent for the player's own keys |

### Where a turn ends

The game "waits" when it sits polling or blocked on the keyboard with
nothing to read. At each wait, everything printed and typed since the
previous turn becomes a turn, except when the output is only the echo of
the keys typed, which means the player is typing an answer at a line
prompt. Then nothing is written and the turn goes on. Output counts as
echo when, ANSI escapes aside, every character is one of the keys typed
(in either case), a `*` in place of one (passwords), or the backspace,
space and backspace that erase one, and there are at most three
characters per key. No output at all is echo too: the game has not read
the keys yet, or ignored them. Anything else, a newline included, is an
answer. Output with no keys typed is always a turn (a message arriving).

So `m`, `8`, `3`, Enter at "To which Sector [1] ?" gives two turns: keys
`m` with the move prompt, then keys `83\r` with the warp and the next
prompt. A key the game answers right away (a command key, Y/N, a menu
choice) is a turn of its own. A key the game ignores joins the next
turn's `keys`. A port trade is a turn per question: the quantity, each
offer.

A turn held back as echo is written anyway once nothing more has been
typed or printed for 5 seconds (a line left half typed), and when the
game exits.

Prompt kinds: `command`, `computer`, `cim`, `port_haggle` (any prompt in
port trading: quantity or offer), `planet`, `citadel`, `stardock` (the
StarDock and its shops: `<Hardware Emporium>`, `<FedPolice>`,
`<Underground>`...),
`corp`, `yes_no`, `number`, `text`, `pause`, `menu`, `unknown`.
Classification is heuristic (`internal/events/prompt.go`); `unknown` is
an honest answer.

### turn_end

`{"type":"turn_end","seq":N}`, written after turn N's L2 events: the
turn is complete, and the game still waits at its prompt. A helper that
answers prompts acts on `turn_end` instead of waiting for the stream to
go quiet. It has no other fields.

## L2: semantic events

All carry `seq` (the turn they came from) and `source`:

- `text`: parsed from what the game printed
- `file`: decoded from the game's own data file I/O
- `cim`: parsed from the computer interrogation mode (1.03d, 3.x)

A consumer that gets the same kind of event from two sources should
prefer the later one; `file` is exact, `text` is what the player saw.

### status

The player's own state. A `file` status is a full snapshot of what the
version's records hold, sent when it changes. A `text` status has only
what that screen showed (the `I` display, or "You have 263 credits and 15
empty cargo holds.").

Where a version has `file` statuses, the game reads the player's records
as they log in, so a full status comes before the first command prompt,
with every field the `I` display shows. A helper has the player's state
from the start without typing `I`.

| field | type | |
|-------|------|-|
| `trader` | string | trader name, rank title removed |
| `rank` | string | rank title ("Civilian") |
| `ship` | string | the ship's name, as christened |
| `ship_type` | string | as the `I` display shows it: in 1.03d the ship's maker, then its class ("Bofors Merchant Cruiser"), with the game's class names (a game may rename them) |
| `sector` | int | current sector (a ship left overnight in a citadel: the planet's sector; 1.03d's record holds it plus 1,000 until the next login) |
| `turns` | int | turns left |
| `credits` | int | |
| `holds` | int | total holds |
| `holds_empty` | int | |
| `cargo` | object | `fuel_ore`, `organics`, `equipment`: holds of each |
| `colonists` | int | holds of colonists |
| `fighters`, `shields` | int | |
| `alignment`, `experience` | int | |
| `corp` | int | corp number, 0 when on none |
| `times_blown_up` | int | |
| `gear` | object | the ship's other equipment, below |
| `ship_limits` | object | what the ship's class can carry, below |

`gear` has every field, zero or false when the ship has none: `mines`,
`beacons`, `genesis_torpedoes`, `ether_probes`, `atomic_detonators`,
`corbomite` (Corbomite transducers), `cloaks` (cloaking devices),
`mine_disruptors` (ints); `scanner` (the long range scanner: `density`
or `holo`, absent when the ship has none); `psychic_probe`,
`planet_scanner` (bools). The names are those of `buy`'s items. The
info display lists only what the ship has, so a `text` status's `gear`
comes from a whole info display.

`ship_limits` has every field: the most the class takes of `holds`,
`fighters`, `shields`, `mines`, `beacons` and `genesis_torpedoes`;
`fighters_per_attack` (the most one attack sends); and whether it can
carry a `holo_scanner`, a `planet_scanner` and a `transwarp` drive
(bools). These are the class's, not what is left to buy: compare them
with the fields above.

What the `I` display shows that no status carries: the ship's
build date, times ported and kills, and the alignment's word
("Neutral").

Later, the start could also give what the player has deployed in
space, so a helper knows its fighters and mines without `G`. That would
be a `deployed` event with source `file`, not more `status` fields. It
is not built. Fog of war limits it:

- It means scanning the sector records for the player's own
  deployments. Only the player's (or their corp's, where the game
  lists those to them) count and mode may be decoded. Never another
  trader's, nor anything else in a sector record: ports, planets, other
  ships, the sector's warps if unexplored.
- A sector holding someone else's fighters next to the player's: the
  game shows the player only theirs, so only theirs go out.
- Give no more than the game's own lists would show the player. 1.03d's
  `G` lists fighters; find how (and whether) it shows a player their
  own mines before decoding mines.
- The game reads the whole sector file at times the player sees none of
  it, so decode from those reads, never read the file directly: the
  decoder only sees what the game read, and replays stay exact.

### sector

A sector display the player was shown, or a sector's warps alone: the
computer's inter-sector warps (1.03d's `C`, `I`) give a `sector` event
with only `sector` and `warps`, for a sector the player has visited, as
does each explored sector of CIM's warp dump (source `cim`). A `sector`
event without `cluster` is warps only: no display, and the ship is not
there.

| field | type | |
|-------|------|-|
| `sector` | int | |
| `cluster` | string | "The Federation", "uncharted space"... |
| `unexplored` | bool | the display said it was unexplored |
| `beacon` | string | |
| `port` | object | `name`, `class` (0-9), `trade` ("BBS": buys or sells fuel ore, organics, equipment; absent for special classes) |
| `port_destroyed` | bool | the display warned of the debris of a destroyed port |
| `planets` | list | `{name, class, shielded}`: `shielded` when the display marks the planet "(Shielded)" (1.03d: `<<<< Dee Home (M) >>>> (Shielded)`, a level 5 citadel's planet with shields, or one whose shields were beaten down since) |
| `traders` | list | `{name, rank, kind, corp, fighters, ship, ship_type}`; `kind` absent for players, else "ferrengi", "alien", "federal" |
| `ships` | list | unmanned ships, same shape |
| `fighters`, `mines` | object | `{count, owner, mode}`: owner "yours" or as printed; fighters' mode "defensive", "offensive", "toll" |
| `nav_haz` | int | percent |
| `warps` | list of int | |
| `unparsed` | list of string | display lines not understood, for decoders to grow into |

### port

A port's trade report (docking, or the computer's port report).

| field | type | |
|-------|------|-|
| `sector` | int | when known |
| `name` | string | |
| `class` | int | when known |
| `products` | list | `{product, status, amount, percent, on_board}`: product `fuel_ore`/`organics`/`equipment`, status `buying`/`selling` |

### trade

A step of trading one product at a port, so a helper can trade and
haggle without reading the text. Each question the port asks is a
`port_haggle` prompt and a `trade` event of that turn; one turn can hold
several steps (the end of one product's trade and the next product's
quantity question).

| field | type | |
|-------|------|-|
| `step` | string | `quantity`, `offer`, `done` or `failed` (below) |
| `product` | string | `fuel_ore`, `organics`, `equipment` |
| `side` | string | the player's side: `buy` (the port sells) or `sell` |
| `sector`, `port` | int, string | where, when known (the port's name) |
| `available` | int | `quantity`: how many the port will trade ("We are selling up to 1760") |
| `on_board` | int | `quantity`: holds of the product the player has |
| `default` | int | `quantity`: the amount the game suggests, what Enter answers: the most the player can trade |
| `quantity` | int | `offer`, `done`, `failed`: the units agreed |
| `price` | int | `offer`: the port's price for all the units, what Enter answers. `done`: the credits paid or received. `failed`: the port's last price |
| `counter` | int | the player's offer this step answers; absent when the player took the port's price |
| `final` | bool | `offer`: the port called it its final offer |
| `experience` | int | `done`: experience points the trade earned, when the game said |
| `text` | string | what the port said beyond the numbers, lines joined with `\n`: a complaint about the amount, the haggling banter ("My patience grows short with you."), the words it accepted or refused with |

Steps:

- `quantity`: the port asks how many to buy or sell. Answer with a
  number and `\r` (`0\r` skips the product). An amount the port refuses
  asks again: another `quantity` with the complaint in `text`.
- `offer`: the port names its `price` for `quantity` units. Answer
  with `\r` to take it, or with a counter-offer and `\r`. The port may
  come back with another `offer` (`counter` holds what the player
  offered).
- `done`: the trade went through at `price`.
- `failed`: the port broke off the haggling ("We're not interested.",
  or a counter-offer it found insulting); nothing was traded.

### confirm

The game asks the player to commit to an action against someone else,
or one that cannot be undone, and waits for the answer: the turn's
prompt is the question. It says what is about to happen before it
does, so a rules layer can refuse (answer with `cancel`) or let the
player answer. One action can ask more than once (attacking asks Y/N,
then how many fighters); each question is a `confirm`.

| field | type | |
|-------|------|-|
| `action` | string | below |
| `answer` | string | `yes_no` or `number`: what the prompt takes |
| `cancel` | string | keys that back out: `n` for Y/N, `0\r` for a number |
| `sector` | int | where, when known (the last sector displayed) |
| `who` | string | the target's owner: the trader attacked, the planet's owner |
| `ship` | string | `attack_ship`: the target's ship type, as printed |
| `planet` | string | planet actions: the planet's name |
| `max` | int | `number`: the most the prompt allows, when it says |
| `text` | string | the prompt line |

Actions (1.03d, seen in captured sessions):

| action | prompt |
|--------|--------|
| `attack_ship` | "Attack Bob's Merchant Cruiser (1,606-1,700) (Y/N)", then "How many fighters do you wish to use (0 to 1000)" |
| `attack_fighters` | "How many fighters do you wish to use", after `A` at the "Option? (A,D,I,R,?)" prompt that fighters guarding a sector give; `who` owns them |
| `deploy_fighters` | "How many fighters do you want defending this sector?" (the total to leave there) |
| `deploy_mines` | "How many mines do you want defending this sector?" |
| `genesis` | "Do you wish to launch one (Y/N)": a Genesis torpedo makes a planet here |
| `kill_colonists` | "Do you wish to kill off some Colonists?" (landed on a planet) |
| `detonate_planet` | "<DANGER> Are you sure you want to do this?" (atomic detonators) |
| `attack_planet` | "How many fighters do you wish to use?", after `A` at the planet's "Option? (A,I,R,?)" (a planet's fighters stopping the landing); `planet` is its name, when known. No `max`: the prompt reads at most four digits (9,999) |
| `attack_port` | "Are you sure you want to really destroy this port?", then "How many fighters do you wish to use?" (asked again each round until the port falls or the player answers 0); `who` is the port's name |

Not every hostile action asks: claiming a planet (`O` on it) and
moving into a sector with mines or offensive fighters happen at once.
Those show up only afterwards, as notices.

### planet

A planet's display, shown on landing and with `D` at the planet prompt.

| field | type | |
|-------|------|-|
| `number` | int | the planet's registry number |
| `sector` | int | |
| `name` | string | |
| `class` | string | "M" |
| `class_name` | string | "Earth Type" |
| `created_by`, `owner` | string | as printed; `owner` is the "Claimed by" line (1.03d: the trader's name, or for a corporation's planet `Corp #1, Krell Corp`) |
| `owner_corp` | int | the owning corporation's number, when the planet was claimed for a corporation (the number `status` and `rankings` give in `corp`) |
| `products` | list | `{product, colonists, daily, amount, on_board}` for `fuel_ore`, `organics`, `equipment`: colonists working on it (the display's column, in thousands), daily production, the amount on the planet, holds on the player's ship |
| `fighters` | object | `{daily, amount, on_board}` |
| `citadel` | int | the citadel's level, once one is finished (registered 1.03d: "Planet has a level 1 Citadel, treasury contains 0 credits."); absent while there is none |
| `treasury` | int | credits in the citadel's treasury, with `citadel` |
| `building`, `build_days` | string, int | what is under construction, as printed (`Citadel`, `Combat Control Computer`), and the days till it is complete |
| `military_reaction` | int | percent of the planet's fighters that attack a trader landing (level 2 up: "Military reaction=0%"); the rest defend |
| `qcannon_power`, `qcannon_atmos`, `qcannon_sector` | int | the quasar cannon (level 3 up: "QCannon power=80%, AtmosLvl=0%, SectLvl=0%"): its power (1.03d: the planet's fuel ore / 100), and the percent of the planet's fuel ore it fires at a trader landing and at one in the sector |
| `warp_hops` | int | the planetary TransWarp drive's range (level 4 up: "TransWarp power = 19 hops"; 1.03d: the planet's fuel ore / 400) |
| `planet_shields` | int | the planetary defense shield (level 5: "Planetary Defense Shielding Power Level = 0") |

A planet shows a citadel only to whoever lands on it, so these carry
nothing the player was not shown. In 1.03d (measured December 2026)
level 1 (the citadel) takes 500,000 colonists on the planet and 300
fuel ore, 200 organics and 250 equipment, 4 days; level 2 (a combat
control computer: the planet's fighters then stop anyone landing) 1,000,000
colonists and 200/50/250, 4 days; level 3 (a quasar cannon) 2,000,000
colonists and 500/250/500, 5 days; level 4 (a planetary TransWarp
drive) 3,000,000 colonists and 1,000/1,200/1,000, 10 days; level 5 (a
planetary defense shield) 3,000,000 colonists and 300/400/1,000, 5
days. Level 5 is the last ("This Citadel cannot be upgraded
further."). A planet holds at most 10,000 of each product. Without
level 2 anyone can land, claim the planet and empty the treasury.

Measured December 2026 (registered 1.03d):

- **Overnight in the citadel** (`remain`): the ship is in no sector
  display and cannot be attacked ("no ship here"), and it costs
  nothing but the login tax every trader pays. At level 1 anyone may
  land; inside, the citadel's `D` lists the sleeping ship (with `L`:
  locked) and `V` ("Evict the other Traders"; `evict`) blasts it off into the
  sector, where it can be attacked (a ship with fighters warps away
  after the first attack, as a parked one does). From level 2 a
  lander must first destroy all the planet's fighters ("You have to
  destroy the fighters defending the planet to land.", then
  `Option? (A,I,R,?)`), and at level 3 the quasar cannon fires as it
  lands; once in, eviction is the same. While the owner's ship is
  parked in the sector (not in the citadel), nobody lands: "You have to
  defeat Wes Warp in order to land on this planet!". The sleeper wakes
  at the planet prompt (after the news, mail and tax, the planet's
  display); an evicted one wakes in space wherever it fled. A ship
  left with "allow teammates to trade ships" can be taken by anyone
  in the citadel, corporation or not (`E`: "Trade with Krell Raider's
  Merchant Cruiser?"), and the credits aboard go with the ship.
- **Invading** (testdata/103d_invade*.jsonl): below level 2 any
  lander may take the whole treasury (`treasury` withdraw) without
  claiming the planet, and `claim` it. From level 2 each `attack`
  round loses all the fighters sent while the planet has fighters
  left, killing about 3.1 / the ship's odds per fighter sent (Merchant
  Cruiser 300 sent killed 110, 9,999 killed 1,000 losing 3,048;
  BattleShip, odds 1.6: 1,000 killed 512). A level 5 planet's shields
  fall first, about 20 Merchant Cruiser fighters each (a shield is ten
  ship shields, moved from the ship in the citadel's `G`). At level 3
  the cannon hits as the ship enters the sector and again as it lands
  (spending the planet's fuel ore), and military reaction sends that
  share of the planet's fighters at it before the encounter. The last
  round lands the ship: the planet keeps its owner until the invader
  claims it; the treasury, products and eviction are open as at level
  1. The owner's mail tells of it (`planet_invaded`), the news
  (`invaded`), not of the claim or the treasury.
- **Defences** (`planet_defense`, `planet_shields`; scenarios of a
  lander against a planet set up in the game's files, a fresh universe
  each, registered 1.03d). The quasar cannon fires before the planet's
  fighters are met. On a ship landing it does the planet's fuel ore ×
  AtmosLvl / 100 damage and spends half that in fuel ore; on a ship
  entering the sector, fuel ore × SectLvl / 300, spending fuel ore ×
  SectLvl / 100 (10,000 fuel ore: 10,000 landing at 100%, 3,333 entering
  at 100%; 2,000 at 25%: 500 and 166). Damage takes the ship's shields,
  then its fighters; more than both destroys the ship (`ship_destroyed`,
  the trader in an escape pod; a BattleShip with 9,000 fighters fell to
  10,000). Military reaction then sends that share of the planet's
  fighters at the lander ("Fighter Attack!", an `attacked` notice):
  about 2 damage each (2,000 fighters: 4,274), the rest staying to
  defend, which cost a lander about 3 / its odds each; fighters sent
  and destroyed are gone, and at 100% a lander that survives them lands
  without a fight. Sent at a ship they can destroy, they stop once it
  is (3,000 at 100% against 2,000 fighters: 2,500 spent). A photon
  missile fired into the sector silences both the cannon (entering and
  landing) and the reaction for its wave; the planet's defending
  fighters and its shields still stop the landing. A planet's shields
  fall first in the fight, 16-19 fighters each (Missile Frigate,
  Merchant Cruiser), and stop nothing else: the cannon still fires. The
  shield system takes shields at any citadel level (G), but only level
  5 shows them or fights with them (a level 2 planet's 200 were never
  met). The cannon's shot entering the sector sets off a photon
  missile the ship carries ("Accidental Photon Missile Blast!", "The
  Mains are down! Your ship won't be able to move for a while!"):
  fire it first. A planet scanner shows the citadel, fighters, military
  reaction and the cannon's atmospheric level from inside the sector
  before landing (`planet_scan`), after the shot entering it; not the
  fuel ore, so not the landing shot's damage.
- **Planetary TransWarp** (level 4 up, `planet_warp`): the planet jumps
  to any sector where the player has fighters ("You cannot "Blind
  Jump" a planet."), within `warp_hops`, for 400 fuel ore a hop of the
  plotter's course, no turns. Its colonists, products, fighters,
  treasury and citadel settings go with it, and so does every ship in
  its citadel (the player's own included); ships parked in the old
  sector stay there. Nobody is told: no mail, no Daily Journal entry;
  the sectors' displays just show the planet in its new place.

### planet_scan

A planet scanner's list of the sector's planets, shown as a landing
begins and before the game asks which planet (1.03d registered: a ship
with a planet scanner, from the Hardware Emporium, sees it for a lone
planet too; without one the game lands on a lone planet at once). It
shows only the sector the player is in.

| field | type | |
|-------|------|-|
| `sector` | int | |
| `planets` | list | one object per planet, in the order shown |

Each entry: `number` and `name`; `owner` (the "Owned by" line, absent
when blank); `citadel` (the level, 0 for none); `fighters`;
`military_reaction` (percent, the RLvl column); `qcannon_atmos` (the
QCanRLvl column: the quasar cannon's atmospheric level in percent,
absent for "None"); `class`. The list shows neither the cannon's power
(the planet's fuel ore) nor its sector level. A planet whose level 5
citadel's shields are up shows `<<<< SHIELDED PLANET >>>>` instead:
`shielded` true, and only `number` and `name` mean anything.

### deploy

The player left fighters or mines in a sector.

| field | type | |
|-------|------|-|
| `item` | string | `fighters` or `mines` |
| `sector` | int | when known |
| `count` | int | how many are now deployed there (the number the player gave) |
| `mode` | string | fighters: `defensive`, `offensive` or `toll` |
| `on_board` | int | how many the ship has left |

### buy

The player bought ship equipment: at a class 0 port or the StarDock's
Hardware Emporium. Seen: holds, fighters and shields at Sol; every
Emporium item the unregistered game sells.

| field | type | |
|-------|------|-|
| `item` | string | `holds`, `fighters`, `shields`; `genesis_torpedoes`, `ether_probes`, `mines`, `beacons`, `atomic_detonators`, `corbomite`, `cloaks`, `mine_disruptors`, `density_scanner`, `holo_scanner`, `psychic_probe`, `planet_scanner`, `photon_missiles`, `transwarp` (the TransWarp drive, an Imperial StarShip's only); an item not seen yet is named from its prompt, lower case with `_` |
| `count` | int | |
| `price` | int | credits paid in all, when shown (the drop in the credits the game showed) |
| `credits` | int | the player's credits after, when shown |

### scan

Sectors the player saw without being there. These are not where the
player is: a helper tracking its position uses `sector` and `status`.

| field | type | |
|-------|------|-|
| `kind` | string | `density` (long range density scan), `holo` (holographic scan), `probe` (an ether probe's route) |
| `sectors` | list | one object per sector, in the order shown |

Each `density` entry is `{sector, density, warp_count}` (and `nav_haz`,
`anomaly` where a version shows them). Each `holo` and `probe` entry has
the fields of a `sector` event as far as the display showed them;
`warps` is left out, since these displays do not list them.

### combat

The result of the player's attack, from its report ("You lost 200
fighter(s), 1406 remain. You destroyed 117 enemy fighters, 1583
remain.").

| field | type | |
|-------|------|-|
| `who` | string | the target's owner, from the `confirm` that started the attack |
| `port` | string | attacking a port: the port's name (`who` is then absent) |
| `planet` | string | attacking a planet's fighters (or shields): the planet's name, when known (`who` is then absent: the game does not name the owner) |
| `sector` | int | when known |
| `sent` | int | fighters the player sent |
| `lost` | int | the player's fighters lost |
| `left` | int | the player's fighters left, when the report says (not against deployed fighters) |
| `killed` | int | the target's fighters destroyed, when the report says |
| `enemy_left` | int | the target's fighters left, when the report says (0 when it destroyed them all) |
| `shields_killed`, `enemy_shields` | int | a level 5 planet: its planetary shields destroyed this round ("You destroyed 25 Planetary Shields"), and left (0: "You destroyed all the Shields, now wipe out the fighters!") |
| `text` | string | the report's lines |

A destroyed ship is also a `destroyed_ship` notice, a destroyed port a
`port_destroyed` notice. A port fires back after each round; that is an
`attacked` notice with the port's name as `who`.

### course

A route the game plotted: the computer's course plotter, or the
autopilot's route when the player moves to a sector that is not next
door.

| field | type | |
|-------|------|-|
| `from`, `to` | int | |
| `path` | list of int | every sector on the way, `from` and `to` included |

### encounter

Fighters that are not the player's stop the ship as it enters a sector
("You have to destroy the fighters or pay their toll to remain in this
sector."), and the game waits for the player to attack, retreat or pay
(1.03d: "Option? (A,D,I,R,P,?)", a `menu` prompt). Named commands
`retreat` and `pay_toll` answer it; attacking is `A`, then a `confirm`
(`attack_fighters`). Met on an autopilot course, the game then asks
whether to stop in the sector ("Stop in this sector"); `retreat`,
`pay_toll` and `attack` say yes, so they end at the command prompt as
they do off a course, and the caller plots on from there.

Or a planet's fighters stop the player landing on it (`kind` `planet`;
1.03d from level 2 up, the citadel's Combat Control Computer): "You
have to destroy the fighters defending the planet to land.",
"Fighters: 30000 / 1000" (the player's, the planet's), then "Option?
(A,I,R,?)", a `menu` prompt. A level 5 planet's shields come first
("You have to destroy the Planetary Shields defending the planet to
land.", "Fighters: 17508 / Shields 200"). `attack` (no `who`) fights
them a round at a time; `retreat` gives up ("You were repelled!") and
leaves the ship in space in the sector. The owner is not named.

Or a ship hails the player's ship (`kind` `ship`): in 1.03d a Ferrengi,
as the ship arrives in its sector ("Lower your shields and prepare to
be boarded."), and the game waits for the player to flee, attack or
surrender ("Choose your action, Captain : (F)lee, (A)ttack,
(S)urrender, (I)nfo ?", a `menu` prompt). Named commands `retreat`
(flee), `attack` and `surrender` answer it. Attacking asks for fighters
("How many fighters do you wish to use (0 to 500) [0]?", a `confirm`
`attack_ship` naming the hailing ship), up to the ship's fighters per
attack. Measured December 2026 (Merchant Cruiser, Ferrengi Assault
Traders of 360 fighters): the game pays a bounty for the Ferrengi
fighters killed (`bounty_received`, about 150-175 credits each); an
attack that leaves the Ferrengi fighters loses every fighter sent, kills
about 0.85 a fighter, and the Ferrengi warps out after a parting shot
from what it has left (84 damage from 186, 248 from 262); one that kills
them all (500-1,000 sent against 360: 354-411 lost) destroys the ship
for 45 experience and 6-14 alignment, and its parting shot does 0-2
damage. Fleeing always got away when shields and fighters could take the
parting shot, 12-20% of the Ferrengi's fighters in damage (shields
first, then fighters; none left destroys the ship); the same Ferrengi
then follows and hails again. Surrendering gives up the cargo, and when
the holds are not full ("Hooman! This is NOT ENOUGH!") 10% of the holds
too (6 of 60, with 0 or 30 aboard; none with 60 of 60).

| field | type | |
|-------|------|-|
| `sector` | int | |
| `kind` | string | absent: fighters; `ship`: a ship hails the player; `planet`: a planet's fighters stop the landing |
| `planet` | string | `planet`: the planet's name, when the landing chose it (by its number in the game's list, or the sector's only planet) |
| `shields` | int | `planet`: its planetary shields left, which fall before its fighters (`fighters` is then absent) |
| `who` | string | the fighters' owner, as the sector display gave it; for a ship, its captain, as its hail gave it |
| `ship` | string | `ship`: the ship's name |
| `ship_type` | string | `ship`: its type, when the sector display showed the ship |
| `fighters` | int | how many there are |
| `mode` | string | `defensive`, `offensive`, `toll` |
| `own` | int | the player's fighters |
| `toll` | int | credits asked, once the player asked to pay (a second `encounter` event, at the Y/N question) |

### ship_spec

A ship class from the StarDock's Federation Shipyards catalogue (1.03d
registered; the unregistered game closes the Shipyards), one per ship
examined. The catalogue is public and the same for every player. The
`ship_specs` action reads all of it.

| field | type | |
|-------|------|-|
| `number` | int | its number in the Shipyards' lists, which `buy_ship` takes |
| `class` | string | "CargoTran"; absent when no list has named the number yet this session |
| `cost` | int | a new one's base cost, before any trade-in |
| `hold_cost`, `drive_cost`, `computer_cost`, `hull_cost` | int | the parts of the cost |
| `min_holds` | int | the holds a new one comes with |
| `max_holds`, `max_fighters`, `max_shields`, `max_mines`, `max_beacons`, `max_genesis` | int | what it can carry |
| `moves_per_day` | int | the catalogue's "Move rate/day" |
| `offensive_odds` | number | "1.6:1" is 1.6 |
| `fighters_per_attack` | int | |
| `long_range_scan`, `transwarp`, `planet_scanner`, `photon_missiles` | bool | |

### bank

The player's account at the StarDock's Galactic Bank.

| field | type | |
|-------|------|-|
| `action` | string | `deposit`, `withdraw` or `balance` (the balance shown) |
| `amount` | int | `deposit`, `withdraw`: credits moved |
| `balance` | int | credits in the account, when the game said |

The bank pays no interest in 1.03d (registered, measured December 2026:
50,000 stayed 50,000 over four nights) and holds at most 100,000
("Sorry, you may not have more than 100,000 credits in your account.").

### treasury

The treasury of the citadel the player is in (registered 1.03d): the
balance the citadel prompt shows ("Citadel treasury contains 608,326
credits."), and credits the player moved in or out. The treasury pays
interest nightly (4%, compounded; measured on balances from 10,000 to
50,000,000, no cap seen) and is not taxed at login.

| field | type | |
|-------|------|-|
| `action` | string | `deposit`, `withdraw` or `balance` |
| `amount` | int | `deposit`, `withdraw`: credits moved |
| `balance` | int | credits in the treasury |
| `credits` | int | `deposit`, `withdraw`: the player's credits after |

### explored

The sectors the player has explored, as the game lists them: in 1.03d,
the computer's known universe (`C`, `K`, `E`). With the warps of each
(the computer's `I`, a `sector` event with `warps`) it is the player's
map.

| field | type | |
|-------|------|-|
| `sectors` | list | sector numbers, in the game's order |

### warp_map

The whole universe's warps, once per session, with its first turn
(1.03d: read from the sector records as the session starts, source
`file`). Warps only, and for every sector, explored or not: the course
plotter (and CIM's `F`) searches them for any two sectors, so a player
can recover all of them without spending turns. It says nothing else
about a sector; a sector in it is not explored. A version whose warps
can change during play must not send it.

| field | type | |
|-------|------|-|
| `warps` | list of lists of int | `warps[i]` is sector i+1's warps, in the game's order; `[]` for none |

A client that started reading the stream late (it attached mid-session,
reconnected, or skipped the first turn) asks for it again with
`{"type":"do","id":"m1","action":"warp_map"}`: the stream answers with
a `warp_map` event and `{"type":"done","id":"m1","ok":true,...}`, at
whatever prompt the game waits, typing nothing. A version without the
map answers with an `error` event instead; ask once, not again.

Example (sector 1 warps to 2..7; sector 4 to 3, 365, 489, 5 and 1):

    {"v":1,"t":3,"type":"warp_map","seq":1,"source":"file","warps":[[2,3,4,5,6,7],[...],[...],[3,365,489,5,1],...]}

### deployed

The player's fighters (or mines) in space, as the game lists them: in
1.03d, `G` at the command prompt.

| field | type | |
|-------|------|-|
| `item` | string | `fighters` (`mines` later) |
| `sectors` | list | `{sector, count, owner, mode, tolls}`: `owner` `personal` or `corp`; `mode` `defensive`, `offensive` or `toll` (the list says "Charge Toll"); `tolls` the tolls they took, when shown |

### avoids

The sectors the player's course plotter avoids: in 1.03d, the
computer's `X`. Empty when none are.

| field | type | |
|-------|------|-|
| `sectors` | list | sector numbers |

### msg

A message: `channel` (`fedcomm`, `subspace`, `hail`, `private`,
`system`), `from`, `body` (lines joined with `\n`). 1.03d has no live
radio: its mail ("Received from X at ...") is `private`, or `system`
when from the game ("Deployed Fighters", "The Ferrengi", "Shipboard
Computer", "The Federation").

### notice

Something that happened to the player: `kind`, `text` (the line or
lines it came from) and, when known, `sector`, `who`, `count`, `planet`
(a planet's name), `number` (that planet's registry number, as its
display showed it) and `product` (`fuel_ore`, `organics`, `equipment`,
`colonists`, `fighters`, `mines`). Kinds are
open-ended; consumers ignore ones they do not know. Notices come from
what the game printed live and from the lines of the player's mail (a
`msg` event of the same turn), which is how 1.03d reports what happened
while the player was away. Defined so far:

| kind | |
|------|-|
| `busted` | caught stealing at a port |
| `lane_cleared` | the night's maintenance destroyed `count` of the player's `product` (`fighters`, or `mines`) left in `sector`, on one of the major space lanes (mail from The Federation: "DO NOT deploy fighters on the major Space Lanes!"). In 1.03d the lanes are the sectors of the game's shortest courses, both ways, between the StarDock and each class 0 port (Sol included) and between the class 0 ports other than Sol |
| `photon_fired` | the player launched a photon missile into `sector`: its fighters and mines are out of action for `count` seconds (the photon wave) |
| `fighters_destroyed` | `who` destroyed `count` fighters: the ship's, or (with `sector`) the player's fighters guarding that sector, or (with `planet`, mail) those on the player's planet |
| `shields_destroyed` | `who` destroyed `count` of the planetary shields on the player's `planet` (mail) |
| `planet_invaded` | `who` destroyed the last of the fighters on the player's `planet` and landed on it (mail: "invaded and captured"; the planet stays the player's until claimed) |
| `cannon_fired` | the quasar cannon on the player's `planet` hit `who` for `count` points, entering the sector or landing (mail) |
| `invaded_planet` | the player destroyed the last of `planet`'s fighters and landed on it ("the planet is cleared to invade!"); `sector` and `number` from its display |
| `quasar_blast` | a planet's quasar cannon fired on the player's ship entering `sector`, or landing: `count` of the ship's fighters were destroyed |
| `probe_destroyed` | your fighters in `sector` destroyed an ether probe |
| `attacked` | fighters attacked the player's ship in `sector` (warping in: the sector entered): `count` of the player's fighters were destroyed; `who` owns the attackers, when shown |
| `ship_destroyed` | the player's ship or escape pod was destroyed, by `who` when shown; `sector` where it was destroyed: the sector the game says it will avoid from now on, else the sector the ship was warping into (typed at "To which Sector" or alone at the command prompt, "Warping to Sector 786", the avoided sector warped into, or the autopilot's "Auto Warping to sector"), never the escape pod's, which is displayed next. 1.03d does not always mark that sector avoided (December 2026: mines destroying a Merchant Cruiser warping 450 to 936 printed no avoid line and asked nothing; the pod, back in 450, then warped into 936 with no warning and was destroyed), so a helper must remember it from this `sector`. An escape pod destroyed ("Your *** Escape Pod *** has been destroyed!", no sector or attacker named) kills the trader, who starts over the next day, and the game exits; an action under way ends `exited` |
| `locked_out` | at login: the trader's ship was destroyed and the game keeps them out for `count` more days ("You must wait for 2 day(s) to get back in."), then exits. 1.03d moves the trader's next day on by one for each death (two for a self-destruct), so this shows when they log in again the day they died. The death the game retells on the same screen ("You destroyed your own ship!") is no new `ship_destroyed` |
| `destroyed_ship` | the player destroyed `who`'s ship, and found `count` credits in it (an alien's spoils don't name it: `who` is then the ship attacked) |
| `entered_sector` | `who` entered `sector`, the player's or one the player's fighters guard |
| `left_sector` | `who` left the player's sector; the escape pod of a ship the player just destroyed is its owner's |
| `no_turns` | the player has no turns left for what they tried (a move, docking) |
| `mine_hit` | `count` mines went off against the player's ship in `sector`: the sector it was warping into (when they destroyed it, the sector `ship_destroyed` names, not the escape pod's). A ship that survives is asked "Mined Sector: Do you wish to Avoid this sector in the future?"; one destroyed is not |
| `mines_detonated` | the player's mines in `sector` hit `who` for `count` damage (mail) |
| `fighters_lost` | the player's fighters in `sector` (or, with `planet`, on that planet) lost `count` attacking `who` (mail) |
| `escape_pod` | the player fled in an escape pod to `sector` |
| `planet_created` | the player made `planet` in `sector` with a Genesis torpedo. 1.03d shows a new planet's number only once landed on: no `number` |
| `evicted` | the player blasted `who`'s ship off the planet `planet` (in `sector`, `number` from its display) from its citadel, where it was asleep: it is in the sector now, and can be attacked (1.03d: "Captain's ships Blasting off:", one captain a line) |
| `planet_claimed` | the player claimed ownership of the planet they are on: `planet`, `sector` and `number` from its display on landing (the display is not shown again by itself: the new owner shows on the next `D`). For a corporation's member the game asks whose it is first; the claim follows the answer |
| `planet_warped` | the player's planet (`planet`, `number` from its display) jumped with its TransWarp drive to `sector`, `count` hops ("Planet is now in sector 117"); the player's ship went with it |
| `citadel_building` | the player began building `planet`'s citadel or its next level, ready in `count` days; `text` says what ("your Combat Control Computer will be completed in 4 days!") |
| `planet_take`, `planet_leave` | the player took `count` of `product` from the planet they are on (one notice per product for "Take all"), or left it there; Terra's colonists included |
| `stole` | the player stole `count` holds of `product` from a port |
| `bounty_posted` | the player posted a Federal reward of `count` credits on `who` |
| `contract_posted` | the player placed an Underground contract (a hit) of `count` credits on `who` (as the Underground printed the name: 1.03d upper-cases it) |
| `alignment_changed` | the game moved the player's alignment by `count` points, down negative ("For this noble act your alignment went up by 30 point(s).", "For this malevolent act your alignment went down by 80 point(s).", the login's and the tax's) |
| `underground_password` | the Tavern's grimy trader told the StarDock Underground's password, in `password` (`The password today is "BEWARE THE JAWS THAT BITE!"`) |
| `underground_turned_away` | the Underground's door refused the password given. 1.03d's strings escalate on later wrong tries: threats, a beating that takes every credit aboard, then death |
| `underground_barred` | the Underground's guard turned the player away for being too good ("We don't want your kind in here!"; measured December 2026: alignment 200 and more turned away, 193 let in) |
| `bounty_received` | the player was paid `count` bounty credits (for destroying Ferrengi fighters) |
| `robbed` | the player robbed `count` credits from the port in `sector` |
| `rob_failed` | the port had fewer credits than the player tried to rob; nothing happened |
| `taxed` | the Federation took `count` credits in tax (at login) |
| `port_destroyed` | the player destroyed the port `who` in `sector` |
| `retreated` | the player retreated from fighters in `sector`; `count` is the player's fighters left |
| `fed_attacked` | the Federation fired on the player for deploying fighters in `sector`, in Federation space: the fighters are lost, and so are some of the ship's fighters and holds |
| `toll_paid` | the player paid `who`'s fighters in `sector` a toll of `count` credits |
| `toll_received` | `who` paid the player's fighters in `sector` a toll of `count` credits (mail) |
| `jettisoned` | the player jettisoned `count` holds of `product` (`colonists` included) into space. 1.03d prints the line only for the first jettison of the trader's first session of the day; later ones dump the cargo silently, and only that first one costs alignment for colonists (one point a hold) |
| `planet_destroyed` | the player blew up the planet they had landed on, in `sector`, with Atomic Detonators; `planet` and `number` from its display on landing |
| `reward_claimed` | the FedPolice paid the player a reward of `count` credits for destroying `who` (as the FedPolice printed the name: 1.03d upper-cases it) |

There is no notice of a claim: 1.03d does not tell the owner.
Measured December 2026 (registered): after another trader claimed the
owner's planets (level 0 and level 1 citadel) or blew one up, the
owner's next login had no mail and no message; a planet blown up is
only the day's Daily Journal entry (`news`, `planet_destroyed`, which
does not name the owner), shown at login only to who logs in that same
day, and in the computer's history. A claim leaves no trace at all.
The owner learns of it only by landing (the display's `owner`), or
being refused a landing by the planet's fighters ("You have to defeat
Krell Raider in order to land on this planet!"). Invading is
different: after a lander destroyed all of a level 2 planet's fighters,
the owner's next login had mail ("> Krell Raider destroyed 1000 of
your fighters on planet Bob Home", "> Krell Raider invaded and
captured Bob Home": `fighters_destroyed` with `planet`,
`planet_invaded`), one line per round, and for a level 3 planet the
cannon's shots and the military reaction's losses (`cannon_fired`,
`fighters_lost` with `planet`). Taking the treasury, claiming and
evicting are not mailed.

Reserved for decoders to come: `photon_hit` (a photon missile fired
into the player's sector; photon missiles are disabled in unregistered
1.03d and, by default, in registered games).

### news

An entry of the game's public news: what the game shows every player
alike, not just this one. In 1.03d that is the Daily Journal, printed
at login (the day's entries) and by the computer's `D` (its history,
day by day). It is fog-of-war safe to pass on to other players: any of
them is shown the same. One event per entry, in the order shown; an
entry cut by a page break comes with the page that finishes it.

| field | type | |
|-------|------|-|
| `text` | string | the entry as shown, its lines joined with `\n` |
| `date` | string | the day the entry is news for, as the game wrote it (1.03d: `MM/DD/YY` of its stardate) |
| `kind` | string | when recognised, below; kinds are open-ended |
| `who` | string | the trader the entry is about, when known: who posted, was attacked, destroyed something, or lost a ship |
| `planet` | string | the planet's name, for `planet_destroyed` |

| kind | |
|------|-|
| `announcement` | `who` posted an announcement to everyone; `text` holds it |
| `ferrengi` | the Ferrengi moved (nightly maintenance) |
| `attacked` | `who` was attacked (by fighters) |
| `invaded` | `who` invaded the planet `planet` (1.03d: `who invaded name`): destroyed its fighters and landed |
| `repelled` | `who` gave up invading `planet` (1.03d: `who was defeated invading name`, after a retreat) |
| `blasted` | `who` was hit by a planet's quasar cannon |
| `shields_destroyed` | `who` destroyed the shields of `planet` |
| `destroyed` | `who` destroyed a ship or port; a taunt the winner left follows on the next line |
| `planet_destroyed` | `who` blew up the planet `planet` (1.03d: `who DESTROYED the planet name`): not a kill |
| `lost` | `who`'s ship was destroyed (mines, radiation, a port...) |

### rankings

The game's trader rankings, which any player can list: in 1.03d the
computer's `L`, by titles (`T`) or by values (`V`). One event once the
whole list has been shown (it pages with `[Pause]`).

| field | type | |
|-------|------|-|
| `traders` | list | in the game's order: `{rank, name, title, experience, alignment, corp, ship}` |

`rank` is the place, 1 first. `title` is shown when listed by titles,
`experience` and `alignment` when listed by values. `corp` is the
corporation's number, absent for a trader without one. `ship` is the
ship's type (1.03d prints "Ship Destroyed" for a trader without one).

### game

The game's configuration and status, which any player can list: in
1.03d the command prompt's `V`. One event per listing. Every field is
optional: left out when the listing does not show it.

| field | type | |
|-------|------|-|
| `turns_per_day` | int | a trader's turns each day |
| `initial_fighters`, `initial_credits`, `initial_holds` | int | what a new trader starts with |
| `inactive_days` | int | traders who do not play for this many days are deleted |
| `max_players`, `sectors`, `ports`, `planets` | int | the universe's limits ("Maximum players 150, sectors 1000, ports 400, planets 150") |
| `max_planets_sector` | int | planets allowed in one sector |
| `max_corp_members` | int | traders allowed on a corporation |
| `stardock` | int | the StarDock's sector, when the sysop lets the game show it ("The StarDock is located in sector 123."; 1.03d's `show_stardock` setting) |
| `registered` | bool | the game is a registered copy |
| `days_running` | int | days since the universe was made |
| `photon_wave` | int | how long a photon missile's wave lasts, in seconds ("Photon Missile Wave duration is 10 seconds."); 0 when the sysop has photon missiles off ("Photon Missiles are disabled.", 1.03d's default) |

## Input channel

`twvault --events-in PATH` (or `TW_EVENTS_IN=PATH`, needs `--events`)
reads commands from PATH, one JSON object per line, and types keys into
the game for the player. Replies come back on the event stream.

PATH is a regular file or a FIFO. A regular file is followed like
`tail -f`: it is created if missing, lines already in it when twvault
starts are skipped (they were for an earlier session), and lines
appended later are read (a truncated file is read again from the top).
So, by hand:

```sh
echo '{"type":"send","id":"1","keys":"i"}' >> in.jsonl
```

A FIFO (`mkfifo`) works the same, without the history. The web build
will take the same commands from JavaScript (`Log.Command`, `Log.Send`
in `internal/events`).

### send

```json
{"type":"send","id":"a1","keys":"m83\r"}
```

| field | |
|-------|-|
| `keys` | what to type, as if by the player. A JSON string: write Enter as `\r`, backspace `\b`, Escape `\u001b`. `\n` is sent as a line feed, which games do not take for Enter. Every character must be in CP437 (`é` is fine, `☃` is not); at most 1024 bytes |
| `id` | optional; echoed as the reply turn's `in_reply_to`. Without one the reply is not marked |
| `wait_for` | optional: a prompt kind (`"command"`) or a list of them (`["command","computer"]`). The keys are typed only when the game waits at a prompt of one of these kinds |
| `timeout_ms` | optional: if the send is still queued this many milliseconds after it was accepted, it is dropped with an `error` event |

Unknown fields are ignored. Delivery:

- Sends are queued (at most 64) and typed one at a time, in order. A
  send is typed only when the game is waiting for input and nothing is
  pending since the last turn: never into output still printing, nor into
  a line the player is part way through typing (that line is finished
  first, or cut by the 5 second echo timeout).
- All of a send's keys go into the game's keyboard queue at once. Games
  often empty the queue before asking something, so keys meant for the
  next prompt can be lost: 1.03d drops the `83\r` of `m83\r`, and waits
  at "To which Sector". Send one prompt's answer at a time, and the next
  when its prompt comes (`wait_for` helps). Its turn is the next one cut after
  typing; the turn carries `in_reply_to` and holds the send's keys (and
  any keys the player typed in the meantime). The next send waits for
  that turn.
- Without `wait_for`, a send is typed at whatever prompt the game is
  waiting on: check the last turn's `prompt` before sending. A key the
  prompt ignores gives an empty reply turn after the 5 second echo
  timeout. End a line answer with `\r`, or its reply also waits for the
  timeout.
- With `wait_for`, the prompt is the last turn's `prompt.kind` (nothing
  is pending, so the game is still waiting there). At any other prompt
  the send stays queued and the player plays on; the sends behind it
  wait too, so order is kept. So a helper can queue
  `{"keys":"i","wait_for":"command"}` while the player sits at a Y/N
  question, and the `i` is typed once the player has answered and the
  game is back at the command prompt. Prompt kinds are heuristic: an
  `unknown` prompt only matches `wait_for` `"unknown"`.
- `timeout_ms` is checked each time the game waits for input, so a send
  times out at the first wait after its deadline. The error says why:
  "timed out waiting for a command prompt", or "timed out before the keys
  were typed" (no `wait_for`: the game never waited with nothing pending).
- The player keeps typing as usual; their keys and a helper's share one
  keyboard queue.

### abort

```json
{"type":"abort"}
```

Drops every queued send; each gets an `error` event, "aborted". A send
already typed is not undone (its reply turn still comes).

### error

A command was rejected, or never typed.

| field | |
|-------|-|
| `id` | the command's `id`, when it had one |
| `error` | why: not JSON, unknown type, no keys, a character not in CP437, too long, queue full, an unknown `wait_for` kind, a negative `timeout_ms`, timed out, "aborted", or "the game exited before the keys were typed" (sends still queued at exit, written before `exit`) |
| `line` | for a line that could not be taken as a command, the line as read (first 200 bytes) |

Commands that are accepted get no event of their own: the reply is the
turn. Commands after `exit` are ignored.

### Playing from events alone

`examples/pairtrader` is a bot that plays 1.03d from this stream and
the input channel alone, never reading `text`: the `status`, `sector`
and `trade` events, each turn's `prompt.kind`, and `done`. It explores
until it knows two adjacent ports where one sells what the other buys,
then trades between them. Its test (`go test ./examples/pairtrader`)
runs it on a new universe and checks it bought, sold and came back to
buy again at a profit. It moves and trades with named actions (`do`
`move`, `do` `trade`; see below), which type the keys and haggle, and
uses `send` only for logging in and quitting. Two things it relies on:
it acts at a turn's `turn_end`, once the turn's L2 events are all in
(or at `done`, when an action ended without a turn), and it sends one
prompt's answer at a time, each with `wait_for` the prompt kind it
expects.

A bot can rebuild its map from the game itself: `explored` for the
sectors, `warps` for each one's warps, `port_report` for each port seen.
Where the version sends `warp_map`, every sector's warps come at the
start without asking.

What else events cover for a bot, in 1.03d: buying holds, fighters and
shields at Sol and equipment at the StarDock (`buy`), the ship's gear
(`status.gear`), scanning
(`scan`), plotting courses (`course`), making, landing on, claiming
and stocking planets (`planet`, planet notices), deploying fighters and
mines (`deploy`), attacking ships and ports (`confirm`, `combat`),
meeting enemy fighters (`encounter`, `retreated`, `toll_paid`),
stealing and robbing (`stole`, `robbed`, `busted`), Federal rewards
(`bounty_posted`, `bounty_received`, `reward_claimed`) and the bank
(`bank`), citadels and their treasuries (`planet`, `treasury`). Not
decoded: the Tavern and the CinePlex (flavour; their credits show in
`status`). The
Shipyards (registered only) are `ship_specs` and `buy_ship`.

### do: named commands

A `do` command names an action instead of its keys. A version-specific
layer (next to the decoders, `internal/events/<version>`) types it one
prompt's answer at a time, reads the turns and L2 events it gets back,
and ends with a `done` event. The names and fields are the same for
every version; which actions a version has is listed below.

```json
{"type":"do","id":"m1","action":"move","sector":83}
{"type":"do","id":"t1","action":"trade","buy":{"organics":"max"},"sell":{"fuel_ore":"all"}}
```

| field | |
|-------|-|
| `action` | the action's name (below) |
| `id` | optional; echoed in the `done` event and as `in_reply_to` of each turn the action's keys led to |
| `timeout_ms` | optional: the whole action, from when it was accepted; default 120000. A queued action that times out never starts; a running one stops where it is (`done`, reason `timeout`) |
| `elsewhere` | optional: when the game waits, idle, at a prompt the action cannot start from: `wait` (default: stay queued, as below), `fail` (end now, reason `wrong_prompt`, the error naming the prompt) or `escape` (run `escape` to the command prompt first, then the action; `wrong_prompt` if the action does not start there either, and `escape`'s own failure, its error prefixed `escape:`, if it cannot get out) |
| others | the action's arguments |

Delivery follows `send`'s rules. Actions and sends share one queue and
run in order. An action starts once the game waits with nothing
pending at a prompt it can start from (its "starts at" below; at any
other prompt it waits, as `wait_for` does, unless `elsewhere` says
otherwise: waiting suits a helper beside a player, who will get the
game back there; a bot playing alone wants `fail` or `escape`). While it runs, sends and
actions queued behind it wait. The player can still type; the action
sees the turns that come of it, and may stop with an `unexpected`
prompt. `abort` stops a running action too (`done`, reason
`aborted`): the game is left at whatever prompt it was at.

A command the version cannot run (no named commands, an unknown
action, a missing or bad argument) is rejected with an `error` event
when read, as a bad `send` is. An accepted action always ends with a
`done` event, also when it never started (timed out, aborted, or the
game exited while it was queued).

### done

The end of an action: written after the L2 events of the turn it ended
on, before that turn's `turn_end` (or at a wait, if it ended without
typing anything).

| field | type | |
|-------|------|-|
| `id` | string | the `do`'s id, when it had one |
| `action` | string | |
| `ok` | bool | it did what was asked |
| `seq` | int | the last turn it saw |
| `reason` | string | when not ok, one of the reasons below |
| `error` | string | when not ok, what went wrong, for people |
| `sector` | int | `move`: where the ship is |
| `path` | list of int | `plot`, `move` by autopilot: the course |
| `planet` | int | `land`, and `login` when the trader woke in a citadel: the planet's number |
| `trades` | list | `trade`: `{product, side, quantity, price}` for each trade that went through |
| `bought` | list | `buy`: `{item, count, price}` for each item bought (`price` when shown) |
| `ship` | object | `buy_ship`: `{class, name, cost, trade_in}`: the new ship, its price, and what the old one was worth toward it |
| `password` | string | `underground_password`: the Underground's password the grimy trader told |
| `alignment` | int | `underground_bounty`, `police_bounty`: how far the bounty moved the trader's alignment (down is negative) |
| `moved` | list | `planet`: `{product, side, count, group}` for each move made; `side` is `take` (onto the ship) or `leave`; `group` is the production colonists left or taken work |

Reasons: `no_turns`, `blocked` (enemy fighters stopped the ship, or a ship hails it: the
game waits at the `encounter` prompt; in 1.03d a Ferrengi can warp in and
hail during any action, seen mid-haggle, at the computer and after a
toll, and the action ends `blocked` there), `no_port`, `no_planet`,
`no_route`, `avoided` (`move`: the sector is marked to be avoided; the
warning was declined), `no_target` (no ship of the trader to attack here),
`busted` (caught stealing or robbing: the port took holds and cargo),
`wrong_prompt` (`elsewhere` `fail` or `escape`: the game waits where the
action cannot start), `refused` (the port broke off, a product asked for was not traded, an
item is not sold here), `credits` (not enough credits), `stopped` (back at the
command prompt short of the goal), `unexpected` (a prompt the action
does not know; the game waits there), `timeout`, `aborted`, `exited`
(the game exited), `locked_out` (`login`: the trader's ship was destroyed and the
game keeps them out for days; a `locked_out` notice says how many).

Actions (1.03d):

| action | starts at | arguments | does |
|--------|-----------|-----------|------|
| `move` | `command` | `sector`; optional `avoided` | warps there: next door with `M`, farther by the autopilot in express mode. Answers "Mined Sector: Do you wish to Avoid this sector in the future?" and pauses with yes. A `sector` the player marked to avoid ("DANGER! You have marked sector 571 to be avoided! Do you really want to warp there?"; the game also marks one where the ship was destroyed or the trader retreated) is declined: `avoided`, still in the sector it started from. Only `avoided: true` warps on, for a player who chose to knowingly: an escape pod flown on into the sector where mines had destroyed the ship was destroyed too, killing the trader (December 2026). Ends at the command prompt in `sector`. Stops with `blocked` at enemy fighters or a ship's hail (an `encounter` event says which), `no_turns`, `exited` when an escape pod is destroyed on the way (`ship_destroyed`: the game exits); `no_route` when the course plotter finds no way around the avoided sectors (it offers to clear them all: no). 1.03d keeps the last course: asked for its destination again, it may engage that course without plotting one (no "Computed.", no `course`), even after the ship left it a sector at a time; the autopilot then cannot warp and asks "Stop in this sector" for ever (measured December 2026, after tolls paid on next-door moves). The move declines such a course, plots one with the computer (`C`, `F`) and moves again; a "Stop in this sector" asked three times with no warp between is answered yes (`stopped`). Optional `transwarp`: true jumps with a TransWarp drive when the game offers (an Imperial StarShip's, 50,000 at the Emporium; 3 fuel ore a hop; the drive locks on to the player's own fighters deployed in the sector: not a planet's fighters, and not in FedSpace, where none can be deployed, commission or not; measured December 2026); otherwise the drive is declined and the autopilot warps. A jump with no lock would be blind: declined, `refused` (a blind jump into FedSpace, 1-10 or the StarDock's sector, lands "IN A SOLID MASS" and destroys the ship, commissioned Imperial StarShip or not: 280 of 280 from 2 to 11 hops, December 2026; blind jumps elsewhere arrived, 60 of 60); too little fuel ore: `stopped` |
| `plot` | `command`, `computer` | `to`, optional `from` (default: here) | the computer's course plotter; `path` in `done` and a `course` event. Ends at the prompt it started from. `no_route` when there is none around the avoided sectors (declining to clear them) |
| `trade` | `command` | `buy`, `sell`: `{product: amount}`, amount a number, `"max"` (buy as many as the holds take, or the credits, once a price is known) or `"all"` (sell every hold); `haggle`: `"auto"` (default: counter once 5% the player's way, then take the port's price), `"hard"` (open 7% the player's way and, while the port counters, close a third of the gap each time; take the port's price at its final offer), `"good"` (below; `"best"`, its old name, is still taken), `"exact"` (below: the port's own formula, solved) or `"none"` (take the first price) | docks (`P`, `T`), answers every `trade` step (0 for products not asked for), ends at the command prompt. A product the port broke off is tried again once: it docks again and takes the port's price (a break-off costs that dock's turn, and the port trades the lot as if sold: one buying up to 1,149 equipment bought up to 899 after a 250-hold sale broke off, then 649, so the next price is a little worse; nothing else changed, December 2026). Not ok (`refused`) when a product asked for was offered and not traded. Prices per port and product are remembered for the session, so `"max"` buys no more than the credits cover; when the first price for a buy is more than the player has (1.03d would ask it again forever), it offers 0, which ends the haggling (an offer of the credits far below the price only gets insults), then docks again, up to 3 times, for fewer than that (`credits` if none goes through). `busted` when a port that caught the player stealing busts them again on docking (it may, until it forgets) |
| `haggle` | `port_haggle` (a `quantity` or `offer` question of the last turn) | optional `haggle`: as `trade`'s (`"auto"` default, `"hard"`, `"good"` or `"best"`, `"exact"`, `"none"`); optional `quantity`: the amount to answer at a quantity question (default: the game's suggestion, the most the player can trade, fitted to the credits as `trade`'s `"max"` is) | finishes the trade of the one product the port is asking about, for a player who docked and began trading by hand: answers the quantity, then haggles each offer as `trade` does. At an offer the player already countered, that counter counts as the opening bid (no further than 10% the player's way). Ends once that product's trade is `done` or `failed`, at whatever the port asks next (the next product's quantity question) or the command prompt: it types nothing for another product. `trades` in `done`. Not ok: `wrong_prompt` when the last turn asked no quantity or offer, or when the player has begun typing an answer (the prompt line runs on past the question's `?`: typing after "4" would make another number; the error says what is typed), `refused` when nothing was traded, `credits` when the price was more than the player has |
| `land` | `command` | optional `planet`: the number to pick when the sector has several, or `name`: the planet's name (one just made has no known number) | lands (the game may list a lone planet and ask for it: its number is given); ends at the planet prompt, or on Terra at its colonists `menu`. `planet` in `done` is the planet's number, from its display. `blocked` (with `sector`) when the planet's fighters stop the landing: it ends at their `encounter` prompt, for `attack` or `retreat` |
| `planet_scan` | `command` | | reads the sector's planets with the ship's planet scanner: `L`, a `planet_scan` event, then `Q` at "Land on which planet <Q to abort> ?"; ends at the command prompt without landing. Not ok: `refused` when the ship is not known to carry a planet scanner (nothing is typed: the game would land on a lone planet at once, into its quasar cannon); `no_planet` when the sector has none |
| `liftoff` | `planet`, `menu` (Terra's) | | leaves the planet; ends at the command prompt. Stops with `blocked` at enemy fighters or a ship's hail met on lifting off (an `encounter` event says which; seen: toll fighters another trader left in the sector while the player slept in its citadel), as `move` does |
| `planet` | `planet`, `menu` (Terra's) | `take`, `leave`: `{good: amount}`, goods `fuel_ore`, `organics`, `equipment`, `fighters`, `colonists`; amount a number or `"max"`/`"all"` (the most the game offers). On a planet, colonists are by production: `{"colonists": {"organics": 10}}`; on Terra a plain amount, alone | leaves first (to free holds), then takes, in the order of the goods above; takes no more than the planet's last display showed, nor on Terra more than the colonists its landing said are ready to leave (the game's default is the empty holds, and more than Terra has moves none: other traders drain it, and it refills overnight). Ends at the planet prompt, or (Terra, which lifts off) the command prompt; `moved` in `done`. Not ok (`refused`) when a move asked for did not happen (error "Terra has no colonists ready to leave" when it had none); `no_planet` when not landed |
| `claim` | `planet` | optional `corp`: true claims it for the player's corporation | takes ownership of the planet landed on (`O`); a corporation's member is asked "Should this be a (C)orporate or (P)ersonal planet?": personal unless `corp`. Ends at the planet prompt. Not ok (`refused`) when the game does not say `Done!` |
| `build_citadel` | `planet`, `citadel` | | builds the planet's citadel (`C`, yes), or from inside it the next level (`U`, yes), from what is on the planet; a `citadel_building` notice. Ends at the planet prompt. Not ok (`refused`, the game's words: "You need 250 units of Equipment.", "Be patient, your Citadel is not yet finished", "You may not upgrade while the Combat Control Computer is being built.", "This Citadel cannot be upgraded further.") when nothing was begun |
| `treasury` | `planet`, `citadel` | `deposit` or `withdraw`: credits or `"all"` (all aboard; the whole balance) | enters the citadel (`C`), moves the credits (`T`, then `T`o or `F`rom the treasury), leaves it; `treasury` events. Ends at the planet prompt. Not ok (`refused`): no citadel, one not finished, or the game's words ("There isn't that much in the Treasury.") |
| `planet_warp` | `planet`, `citadel` | `sector` | moves the planet with its TransWarp drive (level 4 citadel): enters the citadel (`C`), `P`, the sector, engage: yes; a `planet_warped` notice; `sector` in `done` is the new one (the ship goes with the planet). Leaves the citadel: ends at the planet prompt. Not ok (`refused`, the game's words): no citadel or drive ("This Citadel does not have a Planetary TransWarp Drive system."), no fighters of the player's there ("You do not have any fighters in Sector 486. Your own fighters must be in the destination to make a safe jump. You cannot "Blind Jump" a planet."), too little fuel ore for the hops ("You do not have enough Fuel Ore on this planet to make the jump.") |
| `planet_defense` | `planet`, `citadel` | `military`, `atmos`, `sector`: percents 0-100, at least one | enters the citadel (`C`) and sets the military reaction (`M`, level 2 up) and the quasar cannon's atmospheric and sector levels (`Q`, `A` or `S`, level 3 up), in that order; leaves the citadel and shows the planet (`D`, no turns): a `planet` event carries the levels. Ends at the planet prompt. Not ok (`refused`, the game's words: "This Citadel does not have a Combat Control Computer", "... a Quasar Cannon"): the levels before the refused one are set |
| `planet_shields` | `planet`, `citadel` | `leave` or `take`: planetary shields (ten ship shields each), or `"max"` (every ten aboard; the whole system) | moves ship shields to or from the planet's shield system (`C`, `G`, `T` or `F`, the count), leaves the citadel and shows the planet (`D`). Any citadel level takes them; only level 5's display shows `planet_shields`. Ends at the planet prompt. Not ok (`refused`, the game's words): "You don't have the shields, you only have 180 tens of shields", "Your ship is structurally limited to 400 shield points." |
| `remain` | `planet`, `citadel` | optional `trade`: true lets others in the citadel take the ship (and its credits) in exchange for theirs; default false | ends the day asleep in the citadel (`C`, `R`, yes, the trade answer; an Imperial StarShip is not asked, so `trade` does nothing for it, measured December 2026): the game exits. `ok` once the game shows the trader retiring; the next `login` ends at the planet prompt. Not ok (`refused`): no citadel, or one not finished |
| `evict` | `planet`, `citadel` | | enters the citadel (`C`) and blasts every ship asleep in it off into the sector (`V`, yes; anyone landed may, owner or not, with no claim); an `evicted` notice per ship. Ends at the planet prompt. Not ok: `no_target` when nobody is asleep there ("There are no other Traders in the Citadel"), `refused` with no citadel |
| `underground_password` | `command` (at the StarDock), `stardock` | | docks, asks the Tavern's grimy trader (`T`, `T`) about `UNDERGROUND` and pays for his answer (600 and 1,500 credits seen) and the password (0 seen), leaves; `password` in `done`, and an `underground_password` notice. Ends at the command prompt. Not ok: `no_port`, `credits` (the trader's "Tryin to cheat me eh?"), `refused` when no password was told |
| `underground_bounty` | `command` (at the StarDock), `stardock` | `who`: a trader's name; `credits`: the contract; `password`: the Underground's | docks, enters the Underground (`U`, not on the StarDock's menu; the password at "Your reply :"; the doorman's "Can you give me a new password?" is answered no, which keeps it for everyone), places a contract on `who` (`P`; the game offers each trader the name matches, "Do you mean BOB?": only `who` is taken), leaves. Alignment goes down a point for each 250 credits (measured December 2026: 20,000 is -80, 400,000 is -1,600); `alignment` in `done`. Ends at the command prompt. Not ok: `refused` for a wrong password (the door threatens; 1.03d's later wrong tries beat the trader and take every credit, then kill: never retry a password that failed) or a trader too good (alignment 200 or more is turned away at the door), `no_target` when no trader is named `who`, `credits`, `no_port` |
| `police_bounty` | `command` (at the StarDock), `stardock` | `who`: a trader's name; `credits`: the reward | docks, posts a Federal reward at the police (`P`, `P`) on `who`, by their rank on the Ten Most Wanted List (only evil traders the Federation already wants are listed), leaves. Alignment goes up a point for each 1,000 credits (30,000 is +30, 900,000 is +900); `alignment` in `done`. Ends at the command prompt. Not ok: `no_target` when `who` is not on the list (the error names who is), `credits`, `no_port` |
| `commission` | `command` (at the StarDock), `stardock` | | docks and applies for a Federal commission at the police (`P`, `A`): granted from alignment 500, it sets alignment to 1,000 and lets the Shipyards sell the Imperial StarShip ("Only those with Federal Commissions can buy a StarShip!"). ok when granted or already held; `refused` when "not worthy"; `no_port` away from the StarDock |
| `genesis` | `command` | `name`: the new planet's (one line, at most 39 characters); optional `corp`, as `claim`'s | launches a Genesis torpedo (`U`) and names the planet (a corporation's member is asked whose it is, as by `claim`); ends at the command prompt. Not ok (`refused`) when no planet was made, e.g. with no torpedoes aboard |
| `mail` | `command`, `computer` | `who`: the trader's whole name (any case); `body`: one line of at most 160 characters (line breaks become spaces) | sends it from the computer (`C`, `S`; as the player, when the sysop is asked whom from) for the trader's next login; ends at the command prompt. `no_target` when no trader has that name: a partial name the game offers to complete is declined |
| `announce` | `command`, `computer` | `body`: as `mail`'s | posts it to the daily log every trader reads (`C`, `A`); ends at the command prompt |
| `login` | any (the title screens' pauses) | optional `ship` (a new trader's ship name, default `Merchant`) and `alias` (a new trader's name instead of the BBS's); each one line, at most 30 characters | pages through the news and answers a new trader's questions; ends at the command prompt, or the planet prompt when the trader slept in a citadel (`remain`), or the encounter prompt when fighters stop the ship where it was left, or a ship hails it (`ok`: the encounter is the caller's). Keeps the sectors the game avoids since the ship was destroyed ("Do you wish to clear these avoids?": no). Not ok (`refused`) when the game asks for a name again (e.g. the alias is taken): the game still waits for one, so `login` again with another. Not ok (`locked_out`, the game's words) when the trader's ship was destroyed and the game keeps them out (a `locked_out` notice): the game exits |
| `rankings` | `command`, `computer` | optional `by`: `values` (default) or `titles` | lists the traders (`C`, `L`); a `rankings` event carries them; ends at the command prompt |
| `game_status` | `command` | | the game's configuration and status (`V`): a `game` event, with `stardock` when the game shows it. Ends at the command prompt |
| `scan` | `command` | optional `kind`: `density` (default) or `holo` (with a holo scanner) | a long range scan (`S`); a `scan` event carries it; ends at the command prompt. A holo scan that shows others' mines next door asks "Mined Sector: Do you wish to Avoid this sector in the future?" for each such sector: yes, as `move` answers it. Not ok (`refused`) when no scan of that kind was shown (no scanner, or no holo scanner) |
| `photon` | `command`, `computer` | `sector`: next door | fires a photon missile from the computer (`C`, `P`) into the sector; a `photon_fired` notice says how long its wave lasts; ends at the command prompt, `sector` in `done`. Move in before the wave ends: the sector's fighters and mines do not stop the ship. Only Missile Frigates and Imperial StarShips carry them (registered games, with the sysop's `photon_wave` above 0; 40,000 credits each at the Hardware Emporium). Not ok (`refused`, the game's words) when none was launched: none aboard, or a sector not next door |
| `probe` | `command` | `sector` | sends an ether probe (`E`); a `scan` event (`probe`) carries the sectors it saw; ends at the command prompt, `sector` in `done` the destination. Not ok (`refused`) when none was sent (none aboard, or a sector that does not exist: "Launch aborted") |
| `bank` | `command` (at the StarDock), `stardock` | `deposit` or `withdraw`: credits or `"all"` (a deposit of all aboard, up to the account's 100,000 limit; a withdrawal of the balance); neither shows the balance | docks, uses the Galactic Bank, leaves; `bank` events carry the amounts and balance; ends at the command prompt. Not ok: `no_port` away from the StarDock, `refused` (with the game's reason) when nothing moved |
| `ship_specs` | `command` (at the StarDock), `stardock` | | docks, examines every ship in the Shipyards' catalogue (`S`, `E`), leaves; a `ship_spec` event per ship; ends at the command prompt. Costs no turns beyond landing. Not ok: `no_port` away from the StarDock, `refused` when the Shipyards are closed (unregistered) |
| `buy_ship` | `command` (at the StarDock), `stardock` | `ship`: a class's number or name, as a string ("6", "Colonial Transport"); `name`: the new ship's (one line, at most 30 characters) | docks, takes the Shipyards' trade-in offer for the current ship, buys the class and names it (`S`, `B`), leaves; `ship` in `done`. The new ship comes with the class's `min_holds` and none of the old one's cargo or gear: the trade-in pays for them. Ends at the command prompt. Not ok: `no_port`, `credits` or `refused` (the game's words) when no ship was bought |
| `look` | `command` | | redisplays the sector (`D`): a `sector` event. Ends at the command prompt |
| `info` | `command` | | the ship's information (`I`): a `status` event from the text, with `gear`. Ends at the command prompt |
| `deployed` | `command` | | lists the player's deployed fighters (`G`): a `deployed` event; costs no turns. Ends at the command prompt |
| `port_report` | `command`, `computer` | `sector` | the computer's report on a port the player has seen (`C`, `R`): a `port` event with its `sector`. Ends at the command prompt. Not ok (`refused`, the game's words) for a sector never visited |
| `warps` | `command`, `computer` | `sector` | the computer's warps of a sector the player has visited (`C`, `I`): a `sector` event with only `sector` and `warps`. Ends at the command prompt; `refused` for a sector never visited |
| `explored` | `command`, `computer` | | the sectors the player has explored (`C`, `K`, `E`): an `explored` event. Ends at the command prompt |
| `warp_map` | any | | the whole universe's warps again: a `warp_map` event, then `done` ok. Types nothing, so costs no turns and the game never sees it; for a client that missed the one sent with the first turn. An `error` when the game's warps can't be read (or the version has no map) |
| `avoid` | `command`, `computer` | `sector` (add it to the avoided sectors) or `clear: true` (avoid none); neither only lists them | sets the course plotter's avoided sectors (`C`, `V`), then lists them (`X`): an `avoids` event. Ends at the command prompt |
| `escape` | any | | gets back to the command prompt: answers no, nothing, 0 or quit at each prompt (trying the next when the game asks again), never a key that spends turns, credits or cargo. At a fighter encounter, a planet's fighters or a ship's hail it types nothing and ends `blocked` with `sector`, as a move stopped there does (retreating, attacking, paying and surrendering cost something: the caller's choice); an action run with `elsewhere` `escape` then ends `blocked` too. Not ok (`unexpected`) when 20 keys did not get out |
| `deploy` | `command` | `item` (`fighters`, `mines`), `count` (the total to leave in the sector), `mode` (fighters: `defensive`, `offensive`, `toll`; default `defensive`) | ends at the command prompt, with a `deploy` event. Fighters in Federation space (Sol and the sectors around it) are shot down: not ok (`refused`), after a `fed_attacked` notice |
| `retreat` | `menu` (the `encounter` prompt) | | fighters: retreats back to the sector the ship came from. A planet's fighters: gives up the landing, staying in the sector. On a course the game then avoids the sector retreated from ("Sector 346 will now be avoided in future navigation calculations.") and plots the rest of the course again; when none goes around the avoided sectors it offers to clear them all: no. Each retreat costs some shields; with none left it can fail, and an escape pod is then destroyed (`ship_destroyed`): the trader is killed and the game exits (`exited`; measured December 2026). A ship's hail: flees (`F`), which can fail: the ship is attacked, and may be destroyed (`ship_destroyed`), leaving the player in an escape pod elsewhere. Ends at the command prompt |
| `surrender` | `menu` (a ship's hail) | | surrenders (`S`): the Ferrengi take the cargo ("The Ferrengi take all 75 hold(s) of Organics"), and with the holds not full a tenth of the holds ("The Ferrengi take 6 of your holds!"). Ends at the command prompt |
| `pay_toll` | `menu` (the `encounter` prompt) | | pays the toll; ends at the command prompt in the sector. `credits` if the player cannot pay. `blocked` (with `sector`) when, the toll paid, a ship in the sector hails (a Ferrengi; a second `encounter` event, `kind` `ship`; measured December 2026): the game waits at the hail |
| `buy` | `command` | `items`: `{item: count}`, count a number or `"max"` (the most the prompt allows); items as `buy` events name them | at a class 0 port (`holds`, `fighters`, `shields`; `T`), or at the StarDock: those three in its Shipyards (`S`, `P` Buy Class 0 Items), the rest at its Hardware Emporium, in a separate `buy` (mixed: `refused`; one long range scanner, one of each gadget: `planet_scanner`, `psychic_probe`, `transwarp`), in the shop menu's order. Docks, buys, and ends at the command prompt; `bought` in `done`. Not ok when an item was not bought: `credits` if the game said the credits fell short, `refused` otherwise (also when the port does not sell an item: nothing is typed) |
| `steal` | `command` | `product`, `count` (a number, or `"max"`: every empty hold the port has stock for) | P, R, then S at the port's thievery menu. Never more than the empty holds or the port's on-dock stock (the game refuses more). `"max"` presses Enter (the game's default, every empty hold) when the stock covers it, else types the stock. 1.03d's swipe prompt reads three digits; twvault's `steal-holds` fix as first written cut it to two, dropping the rest unechoed ("100" stole 10). The session learns the field's length from the echo: until it has, a count of three digits is typed without Enter, and if the echo is shorter it is erased and 99 typed. ok after a `stole` notice (its `count` is what the game read); `busted` when caught; `refused` when the port's menu has no Rob (a new trader's has none), or the port has too little |
| `rob` | `command` | `credits` (a number, or `"max"`: the trade journals' estimate of what the port has) | P, R, then R at the thievery menu. ok after a `robbed` notice; `refused` when the port has less (`rob_failed`); `busted` when caught |
| `jettison` | `command` | | jettisons all cargo and colonists (`J`, yes). ok once the game is back at the command prompt, with a `jettisoned` notice when it printed one; `refused` (the game's words) in Federation space, which forbids dumping |
| `destroy_planet` | `planet` | | blows up the planet landed on with Atomic Detonators (`Z`, `D`, yes); ends at the command prompt, with a `planet_destroyed` notice. Not ok (`refused`, the game's words) when the planet still stands |
| `attack` | `command`, `menu` (the `encounter` prompt) | `who` (at the command prompt: the trader whose ship to attack), `fighters` (a number, or `"max"`: the most one attack allows) | at the command prompt, A, then no to every other ship the game asks about (Ferrengi, aliens, Federal ships, then players; a Marker Beacon's "Destroy the Marker Beacon here?" is also no) and yes to `who`'s: a player's or a Ferrengi's or an alien's, of any alignment, `who` as the sector display names it (a title before the name is allowed: aliens are listed "Ensign Hutho Vuethosh" and asked about as "Hutho Vuethosh"). An alien asks again, "Are you sure? (Y/N)": yes. Federal ships ("Attack Captain Zyrain (4,875-75,000) (Y/N)") are never the target. `refused` when the target is good and new (under 1,000 experience) and the sector is FedSpace: Captain Zyrain warns the attacker off and the Intrepid comes to the sector (captured December 2026). `no_target` if none is theirs (a ship that lives through an attack warps out to a neighbouring sector, a `left_sector` notice, so a second attack there gets `no_target`). At the `encounter` prompt (no `who`), A against the fighters that stopped the ship, or against the ship hailing it (a Ferrengi; it ends at the command prompt, the Ferrengi destroyed or gone); at a planet's, `max` sends all the ship's fighters up to 9,999 (the prompt reads four digits), and the last round lands the ship: it ends at the planet prompt, `planet` in `done` its number. Ends at the command prompt, or back at the `encounter` prompt when fighters are left; `blocked` (with `sector`) when the fighters are destroyed and a ship in the sector hails (a Ferrengi whose guards they were; measured December 2026): the game waits at the hail. The `combat` event and notices say how it went |
| `attack_port` | `command` | `fighters` (per round: a number, or `"max"`), `rounds` (default 1) | P, A, Y, then `fighters` each round for `rounds` rounds, then 0 to break off (unless the port or the ship was destroyed first). Ends at the command prompt |

`"good"` haggling (called `"best"` until `"exact"` beat it; that name
is still taken), from 1.03d ports measured in December 2026 (about
5,000 haggles in scratch universes, 40 holds). A port takes any bid
within a hidden limit, on a sale about 4-8% over its first price and
on a buy 3-7% under, and each refused bid moves the limit toward the
bid. A refused bid never ended the haggling before the port called its
offer final (none of over 2,000); after a final offer a refused bid
always did. So `good` opens 10% the player's way (no port broke off a
10% opening in 640; at 11-12% a fifth of buys did; a small lot's
bid is rounded so it stays within 10.5%), then, while the
port counters, bids 80%, 60%, then 45% of the way from the port's
counter back to the bid it refused (45% was always taken), up to 9
offers; past a final offer it bids 20% of the way once (15-25% never
broke off in 550 final offers; 35% did 7% of the time), then takes the
price. Measured on the trade action, against the port's first price:
buys 4.9% cheaper (worst 2.2%), sales 5.7% dearer (worst 2.2%), none
of 389 broken off; `"hard"` on the same runs 4.0% and 4.5% (worst
0.3%), `"auto"` about 3%. 1.03d pays 1 experience ("good trading") or
2 ("great trading") for a close bid; in 2,600 deals it never paid
more than 2.

`"exact"` haggling solves the port's formula, read from 1.03d's port
trade procedure (TW2002.OVR) and checked against 1,129 real haggles
(December 2026), as Elder Prophet's "Perfect Haggle" does for 2002
v3. The port holds a hidden price X for the lot and its own number m
for the product, kept by the port (where it sells: fuel ore 40 to 90,
organics 30 to 75, equipment 20 to 65; where it buys, the same
negative). Each offer is round(X(1 + (m+r)/1000)), r a new random
-3 to 3. It takes a bid at or past X; it breaks off when refused bid
n (from 1) is past round(X(1 - m/(250n))), and otherwise moves X 30%
of the way to the bid. It allows 2 to 7 bids, calling the offer before
the last one final. A bid outside X/1.5 to 1.5X (or a buy over the
credits) is asked again and not counted; a bid back toward the port
from the player's last only angers it ("What do you take me for, a
fool?") and counts as any other. Experience: 5 for a bid of exactly
X, 2 within 1%, 1 within 2%. So `exact` keeps every m and X the offers
so far allow, bids each round at the break-off edge for all of them
(dragging X the most it can), and at the final offer bids the most X
can still be. The session remembers what each haggle showed of a
port's m (from the player's own haggles too), so the next one there
starts from it. When the offers fit no m and X (a haggle not seen from
its first offer, or not 1.03d's rules) it bids as `good`. Measured on
the trade action in scratch universes (500 haggles, 40 holds), against
the port's first price: buys 12.9% cheaper (worst 4.0%), sales 18.0%
dearer (worst 4.3%), none broken off, 2 experience nearly every time;
`good` on the same runs 4.9% and 5.1%.

1.03d keeps the break-off edge, round(X(1 - m/(250n))), in a 16-bit
Integer: from 32,768 it wraps negative. A sale whose edge wraps (250
holds of equipment, offers of 30,000 and more) then breaks off at any
bid the port refuses, and a buy whose edge wraps never breaks off.
`exact` allows for it, bidding such a sale only what the least X the
offers allow takes. On 250-hold equipment sales (lots of 25,000 to
40,000, by the decoded rules) `auto` broke off 14%, `hard` 61%, `good`
84%, `exact` and `none` never; six real ones (December 2026, prod)
broke off the old `exact`'s first bid, 9.9% over the offer. In the
real game (scratch universe, 12 sales a mode of 250 holds at offers of
about 29,500, alignment -1,740): `auto`, `hard` and `good` broke off
all 12, `exact` none (1.95% over the offer), and the trade action's
dock again at the port's price then sold 2-3% under the first offer.

## Versions

| version | decoder | L2 sources |
|---------|---------|------------|
| 1.03d | `internal/events/tw103d` | text; status from the player's records in TWDATA.DAT and SHIPFILE.DAT (ship, gear), with the class names from TW2002.EXE |
| others | `internal/events/twtext` | text only |

Adding a version: write a decoder (implementing `events.Decoder`) in
`internal/events/<version>`, register it for its version IDs, add it to
`internal/events/decoders`, and test it on captured real output. Named
actions are registered the same way (`events.RegisterActions`), in the
version's package. A registered copy (`1.03d-reg`) uses its game's
decoder and actions unless it registers its own: registering unlocks
features of the same program.

A decoder learns the game's data only from the reads and writes the
game makes (`File`). It may read the program's own constant tables
from the game's directory (`Session.Dir`), once, when the session
starts: they never change during play and hold nothing of the
universe. The one universe table read that way is the warps, for
`warp_map`: 1.03d's never change once BIGBANG made them. A replay
restores the game directory its recording started from before the
session starts, so it reads the same map.

1.03d has a computer interrogation mode (TWO08.PAS `KeyChain`,
`Interrogate`; README.103): at the computer prompt, the bytes 200..205
typed raw, without echo, give the `:` prompt (printed on the computer
prompt's line: "Computer command (?=Help) ? :"). `I` dumps sectors
1..1000 a line each, the sector then its warps
(`   7    8    2    1    6  190  818`), or `   5    0` for a sector the
player has not explored; the explored ones give `sector` events with
source `cim`. `F` plots a course between any two sectors; `Q` prints
ENDINTERROG and goes back to the computer prompt; another key gives
"Invalid interrogation mode". `R` (the port dump) crashes stock 1.03d with
runtime error 207 before any port report, dock or trade that session
(it truncates the uninitialized onboard cargo); the `cim-report` fix in
`internal/tw103d/fixes` (docs/tw103d-edits.md) makes it safe.

Notes for 3.x (TW2002 v3.34b, on the Win32 emulator): CIM (`^` gives
the `:` prompt; `I` prints warp lines like ` 260  399  659`, `R` port
lines like ` 320 -  890 100% - 1790 100%   2516  99%`, `F` routes, `Q`
prints ENDINTERROG) should produce `sector` (warps only) and `port`
events with source `cim`. Data: twsect.dat (150-byte records),
twuser.dat (500), twship.dat (153), twport.dat (126, by port id), the
current sector in TWINDEX.NDX, credits as Turbo Pascal Real48
(`Real48` in internal/tw103d/twdata, 1.03d's layout). The 3.x sector
display brackets unexplored warps, `(2)`, which `twtext` already
handles.
