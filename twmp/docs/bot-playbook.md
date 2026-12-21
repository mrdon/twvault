# How rivals play 1.03d

Research from December 2026 on how TradeWars 2002 v1.03d was played,
and how computer rivals ([bots.md](bots.md)) should use it. Period
guides tell us the facts of the game and what good play looked like.
Rivals use the facts, but mostly don't play like the experts.

## Sources

The 1.03d-era guides worth reading, best first:

| Guide | Who | When | Where |
|---|---|---|---|
| Iago's War Manual v1.1 | Jim Bianchi, collecting FIDO echo posts by Joel Downer, Stephen Whitis, Albin Gersich, Leonard Adolph and others | Apr 1994 | <https://twvault.twdata.org/guides/iago.html> (`archives/guides/iagowm11/`); from Cave archive `iagowm11.zip`; <https://wiki.classictw.com/index.php?curid=103229> |
| 1.03D NP INFO #1-4 (with Downer's Top 14 Bugs) | Stephen Whitis | Mar 1994 | <https://twvault.twdata.org/guides/103d-np-info.html> (`archives/guides/103dbugs/`); from <http://textfiles.com/messages/103dbugs.txt> (and `103dbug2..4.txt`) |
| The TradeWars 2002 Bible | Justin Curry ("Psycho") | 1993-94 | <https://twvault.twdata.org/guides/tw-bible.html> (`archives/guides/twbible1/`); from Cave archive `twbible1.zip`; classictw wiki |
| TWTIPS / TWINTRO | Frederick Polli | 1992 | <https://twvault.twdata.org/guides/twinfo.html> (`archives/guides/twinfo/`); from Cave archive `twinfo.arj` |
| Short FIDO echo answers (5POINTS, ROB-SELL, ATTKFTRS ...) | Hung, Downer, Lewis, Gersich, Hebert | 1992 | <https://twvault.twdata.org/guides/twtips12.html> (`archives/guides/twtips12/`); from Cave archive `twtips12.zip` (supersedes `twinfo10.arj`) |
| Home-base finders (cut and head sectors) | Weaver; Gustafson | 1993 | <https://twvault.twdata.org/guides/compupgr.html>, <https://twvault.twdata.org/guides/twkiller.html>; from `compupgr.zip`, `twkiller.zip` |
| Official instructions, README.103 and the 1.03d note | Martech; Dan Roseen | 1991-92 | <https://twvault.twdata.org/guides/martech.html>; from `archives/tw2002/2002V103.EXE` (TWSUPP.EXE: TWINSTR.DOC) and `2002103D.ZIP` (103DNOTE.TXT) |

Cave archive: <http://cd.textfiles.com/cavebbsfiles/tw2002/>. Later
guides (Slice, Xeulian, Someguy, Guardian, Trahern) target 2.x, MBBS or
TWGS. Their numbers mostly don't apply to 1.03d.

The Mad Hatter wrote no strategy guide we could find. His surviving
1.03 work is the Universe Expander, a sysop add-on; its docs note that
on his board "Ferrengal usually dies inside of 6 weeks. The players are
VERY experienced."

The guides say the official docs are "sometimes wrong or intentionally
misleading". The guides also disagree with each other. Anything marked
**verify** gets tested in the emulator before a rival relies on it.

## Facts rivals can rely on

The game facts (ports, haggling, holds, prices, alignment and tax,
crime, combat, Ferrengi, space lanes, cloaks, ships, planets and
citadels) are in
[internal/scriptai/game_facts.md](../internal/scriptai/game_facts.md),
the one copy: the script writer's prompt embeds it, so it holds only
general 1.03d facts. Every rival has the same facts; skill decides what
it does with them. Rival notes and measurements that aren't in it:

* Space lanes: rivals chart them with one `plot` per course and never
  park or guard on them. The owner of cleared fighters gets mail
  (`lane_cleared`).
* FedSpace overnight follows `fedspace_ship_limit` ("FS-32.4b limits
  squatters to 0 per sector", shown at quit). At 5, a 0-experience ship
  with 30 fighters stayed; one with 130 was towed ("limited
  armaments").
* Photons need `game.photon_wave`. After one, a hunter walked past
  2,500 guards. A hunter that fired one at a cloaked ship's sector and
  moved in within the wave, and again after it, was told "There are no
  other ships in this sector".
* Cloaks: any rival with enough credits aboard sleeps cloaked
  (goals/cloak.go). The line falls with Caution (squared) and a hunter
  seen, and an evil trader always counts itself hunted; rich and
  hunted, it also flies a StarMaster with an army aboard.
* Busts: a port remembers only its last bust, until another trader is
  busted there (a veteran player). 1.03d shows nobody else's bust, so
  rivals never work a port that busted them again. (2.x removed
  sell-steal; 1.03d has it.)
* A planet bust (Genesis 25,000, Atomic Detonator 15,000, no turns: make
  the planet, land, `Z`, `D`) gives 25 + 50 experience and +10 - 50
  alignment, and next day's news says `who DESTROYED the planet name`:
  not a kill.
* Seasons measurements: no login tax at -28 alignment, 10% at +21;
  176,000 credits of tax paid gave +118 alignment; destroying a ship
  gave +186 to a thief at -210 and -146 to a merchant at +258; a
  citadel treasury of 45.5M grew to 51.18M in 3 nights.
* The StarDock's Underground (`U`) asks for a password; the Tavern's
  grimy trader sells it (`UNDERGROUND`: "BEWARE THE JAWS THAT BITE!" in
  a new game). Alignment 200 and more is turned away at the door. A
  contract there is -1 alignment per 250 credits on any trader (even
  an evil one, even yourself); a police reward +1 per 1,000 on a
  trader on the Ten Most Wanted List (December 2026; `goals/bounty.go`).
* Planets: about 1000 colonist holds on each product is the optimum
  (**verify** the fighters a day: 34 or 55).
* A found base is left (bots.md, "Leaving a found base"). A planet counts as found if
  it was claimed, attacked or robbed, or if its sector's fighters or
  mines hit someone or reported a ship. The rival stops investing in it,
  takes its treasury and colonists to a new planet away from it, and,
  if it raids planets, comes back every few days to see whether someone
  claimed it and built it up. It counts for whoever owns it.

## Skill, not omniscience

Iago's manual is how a disciplined 1994 corp crushed a game: 95% of
turns on sell-steal, mapping with database tools, a hidden level 5
citadel, and keeping everyone else below level 2. A rival playing that
way would flatten a returning veteran in a week. That's no fun and
it's against [rivals-and-fun.md](rivals-and-fun.md) ("play to lose").

So:

* **By default, rivals play like an ordinary 1993 caller.** Pair
  trade, buy holds, explore with turns, take some bad trades.
* **Difficulty turns on single expert habits**, never the whole Iago
  plan. Each one is a switch in the rival's persona.
* **No bug exploits at any level.** Many BBS games banned them by
  agreement, and a rival using one would feel like cheating (below).

### Habits by difficulty

| Habit | Cadet | Trader | Pirate Haven |
|---|---|---|---|
| Trades | first pair it finds, takes the first price | good pairs, haggles | best pairs, haggles for 5 experience, stops at 30% |
| Explores | with turns, wanders | with turns toward unexplored paths | buys ether probes once it has money |
| Ships | keeps the Merchant Cruiser for a long time | StarMaster when it can afford holds too | Scout opening, then StarMaster; Imperial StarShip if good |
| Gear | random fighters and shields | holds first, then cheap-day fighters or shields | Downer's rule; cloak at night once evil |
| Crime (evil archetypes) | robs small amounts now and then | steals at experience / 25 | steals at experience / 20, sell-steal at one port |
| Planets | builds one early in a poor spot | dead end, gets it to level 2 | dead end with fighters next door, pushes to level 3+ |
| Ferrengi | sometimes attacks them (and earns a grudge) | leaves them alone | pays tribute, carries few fighters |
| Attacks players | rarely, and badly | when its ledger says so, with enough fighters by the formula | targets planets below level 2, warns first |

The common mistakes the guides list make good learnable habits for
lower levels: exploring with turns, building a planet too early,
leaving fighters on a planet before level 2, carrying a photon missile
without a cloak, attacking Ferrengi, a good trader logging off rich and
paying tax. A rival doing one of these consistently gives veterans
something to notice and exploit.

### Archetypes, at Trader level

* **Merchant.** Good alignment. Pair trades all day, buys holds in
  bulk, moves to a StarMaster, keeps a bank reserve, applies for a
  commission at 500 alignment. Defends with a few fighters on its route;
  never steals.
* **Pirate.** Trades to about 400 experience, turns evil, then steals
  and robs at its safe limits. Never works a port it was busted at
  until the 14 days pass. Uses its loot on fighters, posts insults, and
  attacks traders weaker than the formula says.
* **Planet Baron.** Trades to afford a Genesis torpedo, picks a dead
  end, ferries colonists from Terra in a high-hold ship, takes the
  planet's fighters daily until level 2, then guards it. Its grudges
  are about its planets. Terra's colonists are shared (750 thousand
  grow back each night by default), so when Terra runs dry the
  rival stops landing there for the day and trades or hauls instead.
  After a dry day it ferries colonists first thing, before the others.
  When Terra is dry most days, it makes two trips at most and builds
  with products and trade.

## Never used, at any level

Bugs the guides document, which rivals never use:

* The 1639-shield level 5 citadel that can't be invaded.
* The 6666 fighter bug, the +32 holds bug, and negative transfers that
  overload ships.
* Self-destruct or escape-pod tricks for a free ship.
* Corp disband tricks to inherit assets.

If a universe's house rules allow a bug, a later version could let a
sysop switch it on; it is off by default.

## Verify in the emulator

Each of these sets a rival's numbers, so test before relying on it:

* Steal and rob odds, holds lost in a bust, and the 14-day bust memory.
* Port regeneration (5% a day, the 10-day limit; both are game
  settings now, `port_regen` and `port_regen_days`, and the rivals
  read the game's).
* Planet defenders' odds (3:1 or 4:1) and fighters a day from colonists.
* Whether fleeing a Ferrengi creates a grudge.
* The fighter and shield price calendar.
* Which of these the event stream already shows (for example a bust is
  the `busted` notice); anything missing goes to the agents extending
  `docs/events.md`.
