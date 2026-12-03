# Players, loops and purpose

Research notes from December 2026 on what made TradeWars and its peers
fun, and what that means for twmp. It pairs with
[rivals-and-fun.md](rivals-and-fun.md) (bots, the game master, 1990s
add-ons). `vision.md` stays the product direction.

Sources, in short: Bartle's player types, Koster's laws of online world
design, the Habitat lessons, Nick Yee's motivation research, Legend of
the Red Dragon and Solar Realms Elite retrospectives, Gary Martin
interviews, the classictw.com forums (mostly 2002-2012, competitive TWGS
players; quotes came through a summarising fetch, so check one before
quoting it publicly), and Space Rangers 2 reviews and guides. Gaps: little
first-hand 1.03d-era BBS material, nothing on whether the Ferrengi were
fun, and no hard retention numbers for door games.

## The anchor

Inside the terminal it's 1993: only what a sysop could have done
(settings, period mods, mail, bulletins, the daily log). Around it, quiet
modern conveniences: replays, clips, email, the challenge board. Test any
idea with "could a 1993 sysop have run this?"

What we offer that's hard to get elsewhere: the real 1991 game, and a
universe anyone can start and share in one click, with its own settings
and mods, the way each BBS had its own flavour. Running a door game today
takes technical knowledge most people don't have.

## Who plays

Bartle's four types (achievers, explorers, socialisers, killers) feed on
each other: killers prey on achievers, socialisers leave when killers
arrive, explorers dampen killers. The most common end state is an empty
world. Small, well-connected worlds with good communication favour
players over the world, which suits a small universe.

Older players (Yee) care much less about advancement, competition and
mechanics; socialising and immersion don't fade with age. For a 40-60
audience, lead with story and social glue; route optimisation is a side
dish. Most players are a mix, so design for mixes.

| Persona | Keeps them | Risk |
|---|---|---|
| Trade optimiser | A visible climb, efficient routes, a ranking to beat | Bored once routes are solved |
| Corp politician | Corps, shared assets, someone to betray | Needs people to scheme with; bots can stand in |
| Raider | Prey and notoriety in the log | Drives off socialisers and newcomers |
| Explorer / mapper | Hidden places, undocumented mechanics | Runs out of map in a small universe |
| Scripter | Something worth automating | Widens the skill gap |
| Log reader | Stories in the news, low-stakes rituals | Leaves silently when nothing happens |

## What players loved (their words)

1. **Anticipation between sessions.** "I would be thinking all day how to
   score better." "Run your turns and come back to see if they found you."
   "The key is fewer turns, not faster moves" (Pritchett). The strongest
   theme by far.
2. **Betrayal and corp politics.** Gary Martin built corps "to stir the
   pot and cause more conflict amongst players… not to create safety in
   numbers."
3. **Exploration and secrecy.** Hidden planets; notebooks full of port
   prices.
4. **The people.** "Met my best friend in that game." "It's not the game
   that matters, it's the ppl."
5. **Big combat moments**, and waking up in an escape pod.
6. **Agreed house rules**, like a tabletop campaign.

## What drove them away

* The time commitment; losing a base while at work.
* Scripts making the game too fast for newcomers and returners. "TW was
  more fun for more people when it was 'one at a time'" (Pritchett).
* Newcomers wiped out just after leaving FedSpace; being "toasted by a
  CPU". Away-from-keyboard attack scripts were the most hated thing.
* Games too far along to join.
* Distrust of sysops: "if I see a sysop in their own game, I won't play
  that server."
* Too many servers for too few players; games that vanished.

Elsewhere: Ultima Online's designer called unchecked player-killing
"our biggest mistake"; when players could avoid it, the population
roughly doubled. Economies without money sinks run away.

## Core loops

* **Session:** call in → read mail and news → spend turns → leave a mark
  (fighters, an attack, a bounty) → log off. 10-15 minutes.
* **Day:** turns refill. The daily limit was the original "come back
  tomorrow", decades before Wordle.
* **Away:** the world moves while you're gone (bots, the Ferrengi, other
  players), and "What happened" tells you.
* **Season:** weeks of building and fighting toward a known end, then a
  recap, a Hall of Fame and a fresh start. Sysops reset universes back
  then too.
* **Social:** news → talk → revenge; corps, truces and betrayals.

## Paths to success

Space Rangers 2 let you fight, trade, hunt or turn pirate. 1.03d already
has most of those paths; it just only scores one ranking.

| Path | In 1.03d |
|---|---|
| Trader | Pair-port and buy-low/sell-high runs |
| Thief | Stealing and robbing at ports; the risk is getting busted |
| Builder | Genesis torpedoes, colonists, citadels, a fortified base |
| Raider | Attacking players, taking planets, toll fighters |
| Bounty hunter | Federal bounties; the Federation's reward for Ferrengi kills |
| Good or evil | Alignment: a Federal commission or the Underground |
| Explorer | Mapping; finding class 0 ports and the StarDock |
| Corp leader | Corps, politics, alliances |
| Mercenary (new) | Contracts by mail from bots or the Federation, paid between sessions |

Around the game: a standing per path each season (richest trader, master
builder, most feared raider, top bounty hunter...), bots that each
embody a path, path-themed daily challenges, and news that tells each
path's story. Crediting a path needs the events to see it happen (trades,
robberies and busts, attacks and kills, planets, bounties).

## Purpose: the season antagonist

TW games turn into area control anyway. Space Rangers adds a common
enemy pushing a front line, so the area control has a point even with
few humans.

* Each season an invader (the Ferrengi, or named warlords in the style
  of the 1993 Romulan mod) advances between sessions: the game master
  places Ferrengi-owned fighters (owner −1), sets Ferrengi ships to
  Invading toward the front, and can seize ports and planets.
* Players fight back under the game's own rules; clearing the fighters
  retakes the sector. We measure control ourselves, since the game has
  no idea of territory.
* The news reports the front: "Ferrengi forces have overrun sectors 400
  to 430. The Federation asks all traders to hold the line at 388."
* The season ends when the invader is pushed back to its home, or on a
  date, scored by territory held.
* Every path has a role: traders fund the war, citadels become forts,
  raiders clear fighters, bounty hunters hunt Ferrengi, explorers scout
  the front, corps compete to liberate the most or ally against it.
* The main conflict is against the computer, which suits older players
  and gives raiders fights without making newcomers the prey. Player
  versus player stays available.

To check first: whether placed Ferrengi fighters behave properly and
whether Invading mode heads for its destination (the 1993 layout doc
warns modes are "not fully functional").

## Server-enforced rules

1.03d runs one player at a time, and a session replays exactly from its
recording, so the server can enforce rules no sysop could:

* **Block before it happens.** Most hostile actions have a confirmation
  prompt ("Attack this ship? (Y/N)"). When the rule says no, the input
  layer answers `N` and the player gets an in-story line ("The
  Federation forbids hostilities during the ceasefire").
* **Revert and replay** for actions with no prompt (warping into
  offensive fighters, mines): stop on the event, re-run the session to
  the turn before it, carry on live.

Rules this enables: protection for new and returning players for their
first N days; no attacks on a trader who hasn't logged in for a day;
ceasefire hours and sanctuary sectors; per-universe house rules; season
rules. Refusals speak in the game's voice. This isn't undo: the server
decides, not the player. Undo and practice belong in private forks and
challenges.

## Casual players, tinkerers, or both

Open question. The classictw evidence has survivorship bias: the people
still posting are the competitive scripters who stayed, after casual
players were chased off (or found the game not sticky enough). We don't
know yet whether casual nostalgic players would stay.

Two arguments pull different ways:

* **Casual is the bigger market** (mobile timer games, Minecraft,
  Stardew Valley). TW's core loop is already casual-shaped: spend daily
  turns in ten minutes, wait for tomorrow, hope nobody finds your
  planet, join a corp. What drove casual players off was the frame: no
  protection, scripts deciding outcomes, losing everything while at
  work, games you couldn't join late. We can fix the frame. We skip
  paid speed-ups and paid protection.
* **Tinkerers are the proven group.** TWX, SWATH and twenty years of bot
  scripting, and people (us included) who come back for the coding
  around the game. They want a clean API, a real game to aim bots at,
  and a way to compare bots.

They can feed each other: tinkerers build the bots that make universes
feel alive for casual players. Bots play in their own turns and never
act for an absent player. A cheap test before investing in polish: put
a few old BBS friends in a universe with two or three bots and see who
comes back after the first week.

## Risk tiers by sector (from Albion)

Albion lets players choose their risk: safe zones, zones where only
players who opted in can attack you, and full-loot zones with the best
rewards. Like TW, your power is what you carry, not character stats.
Translated, using server-enforced rules:

* **Sanctuary:** FedSpace plus house-rule sectors. The server blocks
  every hostile action at its confirmation prompt.
* **Frontier:** danger from the Ferrengi, mines and fighters only;
  attacks on players are blocked.
* **Open:** full TW rules. The game master makes these worth the risk:
  better port pairs, caches, planets worth fighting for.
* **Opt-in hunters:** to attack players anywhere, a player declares
  themselves a hunter, and can't use the StarDock for N days (Albion
  bars flagged players from cities).
* **Visible risk:** every sector's tier is shown before you enter, and
  the news reports counts ("3 hunters active in the Frontier"), never
  locations.
* **Safe sectors need goals of their own** (daily challenges, trade
  runs), or casual players have nothing to do there.

Other Albion lessons: loss creates demand, so keep game-master caches
modest and let trading stay the main source of money; rotate a
high-margin port pair each season whose route crosses risky sectors;
score seasons with daily caps and several objectives at once, so one big
corp can't take everything (Albion retuned this every season and big
groups still dominated). Doesn't transfer: permanent mastery progress,
cheap gear tiers to downgrade to, and non-lethal defeat.

## The warp map

1.03d's course plotter answers path questions about the whole universe
for no turns, and with avoided sectors it can map every warp ("zero turn
mapping"). By hand that's thousands of plots, so in practice only
scripters did it. Decision so far:

* **Charted universes (default):** give every player the full warp map,
  read from the sector records in TWDATA.DAT. It's exactly what the
  plotter would reveal, minus the tedium and the scripter's edge. Check
  once that a real zero turn mapping run matches the data file.
* **Sector contents stay hidden** (ports, planets, fighters, traders),
  so exploring moves from mapping to finding what's in sectors.
* **Uncharted universes (option):** map it yourself, with a helper
  available to everyone; an optional plot limit per day.
* The map is a twmp feature, not an event: the stream only carries what
  the player was shown. It belongs in the helper themes (SWATH and ATTAC
  had map windows) or an ANSI map.

## Rules for bots and the game master

* **Bots play fair.** Same door, same turns, only what they've seen
  (enforced by the event stream's fog of war; replays prove it).
* **Bots aren't reactive killers.** They act in their own turns, warn
  before striking, leave newcomers alone for a while, and keep a few
  learnable habits that change per universe.
* **Grudges are visible.** A bot's mail says why it's angry.
* **Helpers remove tedium, never play your turns.** Pair trading is
  welcome; attacking while you're away is not.
* **The game master acts in the story** (Habitat's staff-run Grim Reaper
  worked far better than out-of-game fixes), follows published rules,
  logs every intervention in the news, and never has a player in the
  game.
* **Pace danger to the player**: a quiet stretch after a beating,
  pressure on the leader, aggression scaled to how often each player
  logs in.

## Other design rules

* Seasons with fixed start dates, so there's always a fresh game to
  join, and a catch-up for late joiners (Utopia gave them more).
* Few universes with enough people in each, topped up with bots, rather
  than many empty ones.
* Never lose a universe: finished seasons stay archived and replayable.
* The daily digest goes out by email too; friendships move outside the
  game (Koster).
* News may carry occasional false rumours (Space Rangers): leads,
  bluffs, and seeded caches for the first to arrive.
* A difficulty ladder with everything stated on the universe card.
* Period helpers available to everyone, or no-script seasons, so
  scripting doesn't decide the outcome.
