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

These are the facts that go into the rival's knowledge. Every rival has
the same facts; skill decides what it does with them.

**Ports.** Classes by what they buy (B) or sell (S), in the order fuel
ore, organics, equipment: 1 BBS, 2 BSB, 3 SBB, 4 SSB, 5 SBS, 6 BSS,
7 SSS, 8 BBB. Class 0 (Sol, Alpha Centauri, Rylos) sells holds,
fighters and shields; class 9 is StarDock. Good adjacent pairs: 1-2,
1-3, 1-4, 2-3, 2-5, 3-6, 4-6, 5-6. Equipment and organics pay best;
a class 1 next to a class 4 trades all three. Ports regenerate about 5%
a day, but only for 10 days after the last visit (**verify**). Stop
working a port once a product falls to about 30%.

**Haggling.** The best price earns 5 experience, 99% earns 2 and 98%
earns 1. Prices move in steps of the hold count. A refused overbid
moves the port's best price 30% of the way toward the bid, so
overbidding is safer than underbidding. Whitis: "Double their
difference plus a bit."

**Holds.** Holds a to b cost `(194 + 10(a+b)) * (b-a+1)`. They get
dearer as you buy, so buy in bulk.

**Fighters and shields.** Prices swing daily between about 110 and 234,
inversely: when fighters are cheap, shields are dear. The schedule
follows the calendar (**verify**). Ferrengi size their attacks to your
fighters, so a ship with few fighters and plenty of shields loses
little to them.

**FedSpace protection.** Alignment 0 or more, experience under 1000, and
50 fighters or fewer on the ship.

**Alignment thresholds.** -100 or lower to rob or steal. +500 to apply
for a Federal commission (it sets alignment to +1000). +1000 to buy an
Imperial StarShip; it is repossessed at -1. A good trader carrying
50,000 credits or more at login pays a 10% tax.

**Crime.** Safe stealing is about experience / 20 holds (/ 15 is
riskier). Safe robbing is about experience x 7 credits (sources say x 6
to x 10). A bust costs 10% of experience and some holds. The port then
remembers you for its 14-day cycle, or until someone else is busted
there. In 1.03d you can sell equipment to a port and steal it back
without moving; 2.x removed that.

**Measured on the emulator (December 2026).** The thievery menu (Rob,
Steal) opens at alignment -100. Each steal costs a turn, takes about 3
alignment and gives 1-3 experience; sell-steal of equipment earns about
120 credits a hold every two turns, and leaves the port's buying amount
where it was. Bust odds a steal (a few dozen ports each): experience/20
holds or fewer about 1-3%, /15 about 4%, /10 8-27%, /5 about 13%+. A
bust takes 10% of experience, 1-7 holds, all cargo and 1-7 alignment;
the port then busts every steal there, and sometimes a plain docking,
for at least 3 days. A port remembers only its last bust, until another
trader is busted there (a veteran player); 1.03d shows nobody else's
bust, so rivals never work a port that busted them again. Jettisoning colonists (free at Terra) outside
FedSpace costs one alignment a hold, only for the first jettison of the
trader's first session of a day. A planet bust (Genesis 25,000, Atomic
Detonator 15,000, no turns: make the planet, land, `Z`, `D`) gives 25 +
50 experience and +10 - 50 alignment, and next day's news says `who
DESTROYED the planet name`: not a kill. A trader below 0 alignment pays no login tax
(seasons: none at -28, 10% at +21), the evil path's largest gain;
alignment drifts back one point a day. Paying the login tax raises
alignment by about 1 per 1,500 credits paid (seasons: 176,000 paid,
+118), so a good trader carrying millions drifts ever better; and
destroying a ship moves it against the victim's alignment (+186 for a
thief at -210, -146 for a merchant at +258). In 1.03d a trader has one ship:
the Shipyards only trade in, `W` tows another trader's fighterless ship
(4 turns a sector), and there is no transporter, so SST (two ships) is
not possible for one trader. The StarDock's Underground (`U`) asks for
a password at any alignment.

**Combat.** Fighters needed is about his fighters x his odds / your
odds. Ship odds: Merchant Cruiser 1.0, Scout 2.0, StarMaster 1.4,
Imperial StarShip 1.5. Ferrengi Assault Trader 1.0, BattleCruiser 1.2,
DreadNaught 1.4. Planet defenders fight at 3:1 (**verify**: the Bible
says 4:1).

**Ferrengi.** Attacking a Ferrengi ship creates a grudge. One tester
found that fleeing or attacking their sector fighters does not
(**verify**). When they demand tribute, paying is cheapest.

**Planets.** A dead end with one warp in and out is the classic site;
check for one-way back doors. A planet is easy prey until it has a
level 2 citadel; fighters left on a planet below level 2 can be taken
by anyone who lands. The citadel treasury earns 4% a day (README.103).
About 1000 colonist holds on each product is the optimum (**verify**
the fighters a day: 34 or 55).

**Ships** (cost, moves a day, max holds; full table in the Iago
manual):

| Ship | Cost | Moves | Holds | Use |
|---|---|---|---|---|
| Merchant Cruiser | 26,300 | 60 | 75 | start ship; Iago calls it underrated |
| Scout Marauder | 13,200 | 120 | 25 | twice the moves; the expert opening |
| StarMaster | 48,000 | 80 | 70 | best all-rounder |
| Taurean Mule | 53,600 | 50 | 150 | hauling and colonists |
| Imperial StarShip | 128,600 | 50 | 150 | needs a commission; TransWarp |

Downer's buying rule: only switch ships when you can also afford max
holds, a scanner and a cloak.

**Probed in the emulator (1.03d registered, December 2026):**

- Space lanes: each night the Federation destroys fighters and mines
  on the plotter's shortest courses, both ways, between the StarDock
  and each class 0 port (Sol included) and between class 0 ports other
  than Sol; Sol's courses to the others are not lanes. The owner gets
  mail (`lane_cleared`). Rivals chart these with one `plot` per course
  and never park or guard on them.
- FedSpace overnight: governed by the sysop's squatter limit
  (`fedspace_ship_limit`, 0 by default: "FS-32.4b limits squatters to
  0 per sector", shown at quit). At 0 every ship is towed out; at 5 a
  0-experience ship with 30 fighters stayed, one with 130 was towed
  ("limited armaments").
- Photon missiles are off unless the sysop sets a wave
  (`game.photon_wave`). With them on, a photon (40,000; Missile Frigate
  and Imperial StarShip only) fired next door puts every guard out of
  action for the wave: a hunter walked past 2,500 guards. The ship's
  own fighters still fight.
- A cloak (25,000, one night) hides the ship completely in 1.03d: not
  in the sector display, the holo scan or the density reading (a lone
  cloaked ship reads 0; 1.03d's density scan has no anomaly column),
  and a photon doesn't uncover it: a hunter that fired one and moved in
  within the wave, and again after it, was told "There are no other
  ships in this sector". A ship carries 5. Any rival with enough
  credits aboard sleeps cloaked (goals/cloak.go): the line falls with
  Caution (squared) and a hunter seen, and an evil trader always
  counts itself hunted; rich and hunted, it also flies a StarMaster
  with an army aboard.
- Planets: a Genesis torpedo (25,000; a Merchant Cruiser carries 5)
  always makes a class M planet, +25 experience and +10 alignment.
  Terra's colonists are free, 1,000 a hold. Per 1,000 colonists a class
  M planet makes a day about 1/3 fuel ore, 1/7 organics, 1/13
  equipment; fighters about colonists/70; growth about 1% a day.
- Citadels take no credits: level 1 500k colonists and 300/200/250 of
  fuel ore, organics, equipment, 4 days; level 2 (combat control
  computer) 1M and 200/50/250, 4 days; level 3 (quasar cannon) 2M and
  500/250/500, 5 days. The treasury pays 4% a night, compounded,
  untaxed, with no limit measured (45.5M grew to 51.18M in 3 nights).
  On level 1 anyone can land, claim the planet (no notice to the owner)
  and empty the treasury; a trader parked on it blocks landing. From
  level 2 the planet's fighters stop them.
- A Federal commission (the police at the StarDock) is granted from
  alignment 500 and sets it to 1,000; it unlocks the Imperial StarShip
  (128,600). TransWarp (50,000, ISS only) costs 3 fuel a hop and a turn
  a jump, and needs the player's own fighters at the target (else a
  blind jump is offered).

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
  are about its planets.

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
* Port regeneration (5% a day, the 10-day limit).
* Planet defenders' odds (3:1 or 4:1) and fighters a day from colonists.
* Whether fleeing a Ferrengi creates a grudge.
* The fighter and shield price calendar.
* Which of these the event stream already shows (for example a bust is
  the `busted` notice); anything missing goes to the agents extending
  `docs/events.md`.
