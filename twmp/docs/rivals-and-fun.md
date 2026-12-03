# Rivals, a game master, and what makes it fun

Research notes from December 2026, kept so later work starts from the
same picture. `docs/vision.md` stays the product direction; this file is
the reasoning behind the bot and game master parts of it.

## The problem we're solving

TradeWars 2002 is a good toy and a mediocre game. It has:

* **No point.** There's no win condition beyond a ranking. A universe
  doesn't end; it goes flat once everyone is fortified.
* **A thin explore loop.** Exploring fills in a 1000-sector map, and
  then it's done.
* **A thin build loop.** Planets and citadels are the only thing you
  make, and they mostly sit there.

What it does have is a tight turn economy, trading that rewards
knowledge, and other people who can wreck your day. On a BBS, the other
people were the game.

Our aim isn't to rewrite TradeWars. The binary stays unmodified. But we
can fix the frame around it: who else is in the universe, what they want,
what the story is, and when it ends. Sysops did exactly that in 1993 (see
"Precedent" below).

## Who fills the universe

* **Rival traders (bots)** are the main cast. They log in through the
  door like anyone else, with the same turns and only what they've seen.
  They mail, trade, drop fighters, buy planets and attack. Their
  sessions are recorded and replayable like a human's.
* **A game master** sets the weather between sessions. It edits the
  Ferrengi (mode, destination, grudges), places hazards, and posts news,
  using the documented data file layouts. It never acts during a
  session.
* **The Ferrengi and aliens** already exist in 1.03d and move during
  play (1 in N chance each time a player moves or reaches the command
  prompt; the odds are in the general record). We steer them; we don't
  puppet them.

## What makes Civ-style rivals fun, and how it applies

Ranked by how much we expect each to matter.

1. **Visible grudges.** Civ IV listed every reason an AI liked or
   disliked you; Civ V hid them and players found the AI random. Each
   bot keeps a small ledger per player (attacked me, killed my fighters,
   took my planet, traded fairly) and its mail names the cause: "You hit
   my fighters in sector 412. I remember."
2. **Fair AI that plays to lose** (Soren Johnson). Bots never cheat:
   same door, same turns, only what they've seen (the event stream's fog
   of war guarantees it, and a replay proves it). Give each bot a few
   habits veterans can learn and exploit, and change them each universe
   so no bot can be farmed forever.
3. **A public personality plus a hidden trait** (Civ V leader flavours,
   Civ VI hidden agendas). The archetype is obvious from the name and
   first mail: the Merchant, the Pirate, the Planet Baron. One hidden
   trait per universe (holds grudges forever, bluffs, backstabs) is
   found out by playing.
4. **Warning before a strike** (Into the Breach). "Your planet in 233
   looks lonely." Fair, and in an async game it's a reason to log in
   tomorrow.
5. **A director that paces danger** (Left 4 Dead, RimWorld storytellers).
   The game master gives a player who was just beaten a quiet stretch
   and leans on the leader. Offer storytellers per universe: Quiet
   Sector, Classic, Random.
6. **Stories from characters with memories** (Crusader Kings, RimWorld).
   The "What happened" feed is where the story lives, written like a
   sysop's daily log, with Watch and Clip on each item.
7. **A hook at the end of each day** (Sid Meier's interesting decisions;
   overlapping short and long goals). The daily turn limit is a natural
   "one more day". End on a hook: a bot's warning, a planet nearly
   built, a rival close to passing you.
8. **Truces and betrayals** (Diplomacy, Subterfuge). Bots offer truces
   by mail and mostly keep them; only a backstabber breaks one. The game
   has no formal treaties, so this is all bot behaviour.
9. **A difficulty ladder with everything stated.** Universes rated
   Cadet, Trader, Pirate Haven, set by bot count, aggression, starting
   credits and Ferrengi strength, all shown on the universe card.
10. **Several ways to win.** 1.03d only has rankings, so add goals on
    top: richest trader, most planets, top bounty hunter, survive 30
    days, and the "can you do better?" challenges.

### Pitfalls

* **A bot that knows too much feels like cheating**, e.g. finding your
  planet without scouting. Bots get only L2 events.
* **Runaway leader.** Early credits and planets compound. Have the game
  master aim Ferrengi pressure at the leader rather than boosting
  trailing players' stats.
* **The late game goes flat.** Plan seasons with a known end, then a
  recap and highlight reel. A surprise ending to a long game is bad.
* **Punishing people for missing a day.** Pace bot aggression to how
  often each player logs in.
* **Bot betrayals sting more than human ones.** Keep them rare, hinted
  at first, and in character.

### Doesn't fit

* Tech trees, eras and unlocks: the binary is fixed.
* Danger that ramps up mid-session: the game master only acts between
  sessions.
* A diplomacy panel beside the terminal: grudges go in mail and the
  news feed.

## Precedent: 1990s sysop add-ons

Sysops ran small programs in nightly maintenance (after EXTERN) that
edited the game's data files and talked to players through the message
file (TWSMF.DAT, posing as the Federation, the Ferrengi, deployed
fighters or the ship's computer) and the daily log (TWOPENG.DAT). None
ran during play; none patched the game except ship editors.

* **TW Events 0.45** (Brandon Bannerman, 1993): 14 random events with
  per-event odds, run per session, daily or weekly. Turn leaks and
  boosts, anonymous donations and tips, free tech, Ferrengi sabotage,
  bank robbery, black holes, supernovas, citadel accidents, plague, Borg
  assimilation, and setting a Ferrengi grudge. The closest thing to our
  game master.
* **Romulan 2.0** (William Counts, 1993): takes over Ferrengi record #40,
  renames it "Sela" in the "Romulan WarBird", makes it strong, and each
  night sets its sector, destination, mode and grudges. The game's own
  Ferrengi code does the rest. A named villain built inside the rules.
* **The Crystalline Entity** (David Proper, 1993): each night kills a
  share of the colonists on one planet and mails the owner. Atmosphere,
  not a fight.
* **KalWorks** (J. van Drie, 1992-93): an NPC with a real player
  account. Players send it ordinary in-game mail ("Kal Durak") to pay
  for services, including hiring a Ferrengi to guard a sector or hold a
  grudge against a player; the nightly run carries the orders out. A
  game master players can talk to, inside the unmodified game.
* **HooMan!** (1993): each night randomises every Ferrengi's mode,
  grudges and location, and adds three "super" Ferrengi.
* **TW Missions** (Bannerman, 1993): Federation quests (kill an alien
  or Ferrengi, rescue a port, hunt a player) with rewards or penalties.
  It creates the targets, and detects success by reading the game log
  after each session.
* **Mad Hatter's Universe Expander**: links up to 20 games through
  "wormhole" sectors, moving player records between them. Among the
  most popular, judging by versions shipped.
* **NU-XTERN / AEXTERN**: bundles of nightly world changes: bank
  interest, cloak failure, port restock, Federation pay.
* Others in the same vein: Roaming Stardock, Federation Fighters, rogue
  mercenary fighters, random messages, a wandering black hole, meteors,
  the Borg (a player-slot NPC that assimilates; docs warn it can wipe a
  game within a week), TW Mall (a separate door for loans, towing and
  black-market items).

How they hooked in, most common first: a nightly program editing the
data files; a separate door sharing them; a wrapper door around
TW2002.EXE; a hook after each player's session; an NPC player account
taking orders by mail; patching the EXE. No TSRs.

Archives: <http://cd.textfiles.com/cavebbsfiles/tw2002/> (file names are
lowercase on the server; the index is `00INDEX.TXT`).

### Data file layouts

"TWFiles Version Two" (Jason M. Boyd, 1993, `twfiles2.arj` in the
archive above) documents every 1.03/1.03d data file: TWDATA.DAT (general
record, players, sectors, ports, planets; 126-byte records),
FERRENGI.DAT (40 × 70 bytes: sector, fighters, shields, destination,
three grudges, mode), ALIENS.DAT, SHIPFILE.DAT, SHIPSTAT.DAT, TWSMF.DAT,
TWCORP.DAT, GALABANK.DAT and more. Ferrengi modes, from TEDIT's strings:
0 scouting, 1 attacking, 2 blood hunt, 3 invading, 4 raiding,
5 retreating, 6 trapped, 7 defending.

Treat it as a lead, not gospel. It swaps experience and alignment
relative to `internal/events/tw103d/decoder.go`, which was checked
against a real record (weakly: the values were 1 and 0). Boyd also warns
that Ferrengi mode and destination are "not fully functional".

## What this needs from the engine

Engine work belongs in twvault (see `twmp/CLAUDE.md`):

* **Rich events, so bots never parse screens.** Trade steps (product,
  side, price, outcome), attacks, mine hits, traders entering the
  sector, scans, planets. Plus named commands ("move to 83", "trade
  here") that report success or failure, so bots don't hard-code keys.
* **A headless bot runner** that plays a bot's daily turns fast, recorded
  like any session.
* **A between-session hook** for the game master, recorded or
  snapshotted so replays stay exact (`docs/replay.md`).

## Open questions

* Does 1.03d honour Ferrengi modes, destinations and grudges? Test it:
  set a Blood Hunt in the emulator, play some sessions, watch.
* How many player slots does 1.03d have, and how many bots can a
  universe hold before humans are crowded out?
* Do the data layouts hold for 1.03d where they disagree with our
  decoder?
