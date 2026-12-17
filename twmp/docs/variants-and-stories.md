# Variants, quests and stories

Research notes from December 2026, for later. They cover how far 1.03d
can be bent, and how to use that to make universes more fun: house
rules that make players rethink their strategy, plus quests and story.
Nothing here is built. Pairs with [rivals-and-fun.md](rivals-and-fun.md)
(the game master), [player-research.md](player-research.md) (the season
antagonist, server-enforced rules), [victories.md](victories.md) and
[mods-and-scripts.md](mods-and-scripts.md). Sysop-level edits already
built are in twvault's `docs/tw103d-edits.md`.

## What we're after

Creativity is fun when a problem has more than one good answer and the
player picks one. A rule change that forces a new habit gives that for
a season, and a quest gives it for an evening. Both are better when:

* **They speak in the game's voice.** They show up as mail from the
  Federation, gossip in the bar, a bounty posted, a beacon in a sector,
  or a page in the library. They don't appear as a modern overlay on the
  terminal. The audience came for the ANSI.
* **They're optional and open.** "Get 500 equipment to sector 812 by
  Friday" can be met by trading, stealing, towing or paying someone. If
  a quest has only one way to solve it, that's a chore.
* **They make stories other players hear about.** Every quest and twist
  feeds "What happened", the news and clips. A betrayal that nobody hears
  about is wasted.
* **Universe creators can write them.** The 1993 sysops were the
  storytellers. A creator who sets up a scenario is being creative too.

## The levers

From cheapest to deepest. Later levers can do everything the earlier
ones can.

1. **Data files between sessions.** TEDIT, the 1993 add-ons and the game
   master all work this way: settings, ship stats, ports, warps, sector
   fighters and mines, Ferrengi and alien records, mail, news. Settings,
   ship stats and nightly mods are built.
2. **Same-length byte patches** to copies of TW2002.EXE/OVR, as the ship
   renames and bug fixes do (`internal/tw103d/ships`, `fixes`). A patch
   can change constants, flip branches, and rewrite text inside its
   slot, but code can't grow.
3. **Host hooks into Go.** The emulated CPU has a trap opcode
   (`cpu.TrapOpcode`, `F1 nn`) that calls `Machine.Trap` in Go. A 2-byte
   trap plus NOPs, patched over an instruction in the game, runs Go code
   that can read and write game memory and set registers and flags. A
   rule then lives in Go, with no size limit. Constraints:
   * Hooks see only emulated memory and `Machine.Now`, or replays
     diverge (`docs/replay.md`). A hook's own settings are part of the
     universe, like a patch set.
   * Each hook site has to be found by disassembly. Small checks take
     minutes (FedSpace, below); a routine such as Ferrengi movement
     takes days.
   * Needed first: a registry of trap numbers for game hooks, alongside
     the BIOS and FOSSIL stubs, as a twvault engine feature.
   * This departs from rivals-and-fun.md's "the binary stays
     unmodified". As with the bug fixes, it is opt-in per universe.
4. **Server rules in twmp.** Answer `N` at a prompt, or revert and
   replay ([player-research.md](player-research.md)). Cheap, but they
   only cover what players type, never Ferrengi or aliens.

## What the engine allows

### FedSpace: cheap to change

1.03d has no `IsFedSpace` function. The test `sector == StarDock or
sector <= 10` is inlined about 18 times. The current sector is the word
at `DS:3D8C` and the StarDock's sector is at `DS:3D56`. Examples:

| File | Offset | Code |
|---|---|---|
| TW2002.OVR | 0x25A4 | `cmp [3D8C],0Bh; jge` (no beacons) |
| TW2002.OVR | 0x32B7 | same (no mines) |
| TW2002.OVR | 0x11E52 | `cmp [34E0],0Ah; jg` (no cargo dumping) |
| TW2002.OVR | 0x503E2 | `cmp [3D8C],0Ah; jle` (no towing out) |
| TW2002.EXE | 0x25A0, 0x2EB5, 0x333A, 0x43AA, 0x66BE, 0x6F67 | same pattern |

About 30 other comparisons with 10 or 11 sit elsewhere, some probably
Ferrengi or alien movement keeping out of FedSpace. They haven't been
classified yet.

* **All sectors FedSpace (a truce):** flip each site's conditional, as a
  1–2 byte patch per site. Run the patched copy for the truce, then
  switch back to stock. A recording's `dir_sha256` covers the programs,
  so switching between sessions still replays. Today patches are applied
  once at creation, so this needs patch sets that change by phase.
* **Bigger FedSpace (1–N):** change the immediate. Sites using `83 /7
  ib` hold only one byte, so N tops out at 127 without hooks.
* **Shaped or changing FedSpace** (a corridor, shrinking each week): use
  hooks.

### Ships: repurpose, don't add

There are exactly 16 classes (the Escape Pod plus 15), and that bound is
in every program, so no new class can be added. Any slot can be fully
repurposed: name, stats, price. Some rules are tied to the class number
in code, though: the StarShip needs a Federal Commission, the Corporate
Flagship needs a corp chair, the Scout Marauder can carry only a Density
Scanner. Changing those takes patches or hooks. Per-player variant ships
might be done with a hook on the stats lookup, but that hasn't been
looked into.

### Ferrengi: rewrite the records now, rewrite behaviour with hooks

* **Now:** FERRENGI.DAT holds 40 records (sector, fighters, shields,
  destination, three grudges, mode), which the game master can rewrite
  nightly. Romulan and HooMan already do this.
* **Unknown:** whether 1.03d acts on mode and destination ("not fully
  functional", per TWFiles). A play test answers it and unblocks every
  Ferrengi idea that doesn't need hooks.
* **Cosmetic:** the class names (Assault Trader, Battle Cruiser,
  Dreadnought), the taunts and "The Ferrengi" are overlay strings. They
  can be renamed if the new text fits the old slot.
* **Behaviour:** hook the move and attack routines and drive them from
  Go. This is the biggest unlock and the most disassembly.

### New races: fake them

The engine has no concept of a race. Options, from cheapest:

* reskin the Ferrengi (strings, plus Go behaviour once hooks exist);
* use ALIENS.DAT records as named NPC traders, moved by the game master;
* use rival bots, which are real players with factions already;
* run a real second NPC faction by splitting the 40 Ferrengi records
  between two "races" and branching on record index in a hook.

### Out of reach

A universe of more than 1,000 sectors, and more than 16 ship classes.
See `docs/tw103d-edits.md`.

## Story surfaces 1.03d already has

The game shows text from data files, so a game master can tell a story
through screens players already know. File names come from strings in
TW2002.OVR. Record layouts are unverified unless noted.

| Surface | File | Use |
|---|---|---|
| Mail, signed by the Federation or the Ferrengi | TWSMF.DAT | Quest briefings, threats, rewards. The RMSG mod (1993) already does this |
| Bar talk at the StarDock ("listen to other Traders talking", and players can add to it) | CONVO.DAT | Rumours, hints, false leads; players' own lines become part of the story |
| Kal Durak's gossip | overlay strings | Fixed lines today; a hook could serve the season's current rumours |
| Federal bounties | fedbount.dat, newfedbo.dat | Bounty quests on a rival, an alien or a Ferrengi |
| Underground contracts and oath | contract.dat, oathtext.dat | Shady quests; maybe player-posted contracts |
| Announcements | announce.dat | Headlines for chapter changes |
| Library pages | library.ans, ferr1–3.ans, the "Alien Derelict" pages | Lore that grows over a season: a found derelict adds a page |
| Wall | walldat.dat | Graffiti clues (purpose unconfirmed) |
| Marker beacons, 41 characters | TWDATA.DAT sector records | Treasure-hunt clues left in sectors |
| ANSI scenes | twhello*.ans, tavern.ans, policeop.ans, shpblup.ans, … | New title and scene art per scenario |
| Daily log | TWOPENG.DAT | Logged events |

1.03d also has a cast with no story yet: Kal Durak, the Old Trader
("used to be a Fed himself"), Captain Zyrain, Fleet Admiral Clausewitz
and Admiral Nelson, with their FedShips. These are hooks for a season's
story.

## Quests

**Shapes**, each with more than one way to solve it:

* **Bounty:** kill or cripple a named target (Ferrengi, alien, rival
  bot, wanted player).
* **Delivery:** product or colonists to a port or planet by a date.
  Trade it, steal it, or tow it there.
* **Explore:** find the derelict, the hidden port, the sector a rumour
  points to. Beacons and bar talk give clues.
* **Hold:** keep fighters in a sector until a date, or clear the
  Ferrengi out of it.
* **Rescue / escort:** reach a planet the Ferrengi are besieging, or keep
  a convoy (an alien record moving each night) alive.
* **Mystery:** a chain of clues across the library, the bar and beacons,
  ending in a cache.
* **Faction:** Federation quests raise alignment, Underground quests
  lower it. Picking a side is a strategy choice ("Saint or Sinner"
  scoring in [victories.md](victories.md)).

**How they run:**

* Offered in the game's voice (mail, bar, bounty board, beacons) and
  listed on the universe card, so nobody needs to hunt for them.
* Checked from the player's own events and records only, respecting fog
  of war (`docs/events.md`). Some need events that don't exist yet,
  such as trades and kills by target.
* Rewarded between sessions by the game master editing the player's
  record (credits, fighters, a ship item, alignment), announced by mail.
* Chains and branches: what a player chooses changes the next quest. A
  quest seen to the end by one player goes in the news for everyone.
* Contested: one prize, everyone told. Several players racing for the
  same derelict is the story.
* Player-made: post a contract or bounty on someone, held in escrow by
  the game master. TW Missions (1993) shows the precedent, and the
  Underground already has a contract file.
* Rivals take quests too, and offer them ("Krell pays 20,000 for
  whoever breaks the blockade at 388").

## Story arcs

A season can be a campaign in chapters. Each chapter switches on a
phase: a set of settings, ship stats, patches or hooks, game-master
behaviour, quests and news. For example:

1. **Truce** (week 1): FedSpace everywhere. Build and explore. Bar talk
   hints at Ferrengi movement.
2. **Incursion** (weeks 2–4): the truce ends. Ferrengi push a front (the
   season antagonist in player-research.md), and Federation quests ask
   traders to hold it.
3. **Collapse**: the Federation falls back, FedSpace shrinks each week,
   and the Underground offers deals.
4. **Finale**: a supernova is announced for a region, or the capitals
   win from victories.md is decided.

Storytellers ([rivals-and-fun.md](rivals-and-fun.md)) pace it, easing
off a player who was just beaten and leaning on the leader. A scenario
(settings, ships, patch and hook sets, chapter scripts, quests, scene
art) is something a creator can write and share, like a map or a deck.
Creator-written logic would run as a sandboxed JavaScript mod
([mods-and-scripts.md](mods-and-scripts.md)).

## Rule variants (brainstorm)

| Variant | Rule | Habit it breaks | Lever |
|---|---|---|---|
| Truce Week | No hostilities for 7 days | Raiding early | Patches (FedSpace) or server rules |
| Fall of the Federation | FedSpace shrinks weekly | Hiding in FedSpace | Patches by phase, then hooks |
| Single Hull | One affordable class | The race to upgrade | Ship stats |
| Long Haul | More turns per warp, no TransWarp | Crossing the map in a day | Ship stats (pin down turns-per-warp first) |
| Glass Cannons | No shields, cheap fighters | Turtling | Ship stats |
| Late Genesis | Genesis out of reach until day 10 | Planting a planet on day 1 | Not a ship cost: shipyard price, or the max-Genesis stat |
| Gold Rush, then Winter | Turns per day fall each week | A steady pace | Nightly settings write |
| Boom & Bust | A commodity crashes weekly, with a hint a day early | Memorised routes | Game master edits ports |
| Finite Galaxy | Ports never restock | Trading forever | Game master edits ports |
| Wealth Tax | 10% of cash above a threshold each night | Hoarding | Game master edits players |
| Archipelago | Clusters joined by gate sectors | Trading anywhere | Warp edits at setup |
| One-Way Space | Most warps one-way | Pair trading | Warp edits at setup |
| Ironman | An escape pod ends you | Reckless aggression | twmp scoring |
| Signed Treaties | The server blocks attacks between signatories | Empty promises | Server rules |
| Blackout | No rankings or daily log | Knowing who leads | Server rules |
| King of the Hill | One sector scores for its holder | Scattered fights | twmp scoring |
| Ferrengi Toll Guild, Incursion, Hired Guns | Ferrengi guard pairs / push a front / take grudges for pay | PvP as the only conflict | Game master (needs the mode test) or hooks |

Check before relying on the game-master port, player and warp edits:
the offsets in TWDATA.DAT, and whether BIGBANG or the nightly
maintenance rewrites them.

## First steps, when this comes back

1. **Ferrengi play test:** set modes, destinations and grudges, play
   sessions, and see whether the game honours them. It's cheap, and it
   decides how much the game master can do without hooks.
2. **Classify the FedSpace sites** and build Truce as a phased patch
   set. It's the first rule that changes by phase.
3. **Trap hooks as a twvault feature**, with FedSpace as the first hook
   (already mapped).
4. **Pin down the story files** (TWSMF.DAT, CONVO.DAT, fedbount.dat,
   beacons) and post one quest end to end: offer by mail, check from
   events, reward by the game master, report in the news.
