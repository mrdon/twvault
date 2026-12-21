# TradeWars 2002 v1.03d: game facts

General facts about v1.03d, from the period guides (Iago's War Manual,
Stephen Whitis's 1.03D NP INFO and bug lists, the TW2002 Bible,
Polli's TWTIPS/TWINTRO, Martech's own docs) and from measuring 1.03d
itself. Nothing here is from guides for 2.x, 3.x, MBBS or TWGS.
"(unverified)" marks a guide's claim not yet checked in 1.03d.
twmp's rivals (twmp/docs/bot-playbook.md) and the script writer
(internal/scriptai, embedded in its prompt) both use this file.

## Ports and trading

Port classes by what they buy (B) or sell (S), in the order fuel ore,
organics, equipment: 1 BBS, 2 BSB, 3 SBB, 4 SSB, 5 SBS, 6 BSS, 7 SSS,
8 BBB. Class 0 (Sol, Alpha Centauri, Rylos) sells holds, fighters and
shields; class 9 is the StarDock. Good adjacent pairs: 1-2, 1-3, 1-4,
2-3, 2-5, 3-6, 4-6, 5-6. Equipment and organics pay best; a class 1
next to a class 4 trades all three. Ports regenerate 5% of their capacity
a day, for at most 10 days since the last dock, unless the game's
settings say otherwise (the game page lists them). Stop working a
port once a product falls to about 30%.

Haggling: the best price earns 5 experience, 99% earns 2 and 98% earns
1. Prices move in steps of the hold count. A refused overbid moves the
port's best price 30% of the way toward the bid, so overbidding is
safer than underbidding. Whitis: "Double their difference plus a bit."

Holds a to b cost `(194 + 10(a+b)) * (b-a+1)`. They get dearer as you
buy, so buy in bulk.

Fighter and shield prices swing daily between about 110 and 234,
inversely: when fighters are cheap, shields are dear. The schedule
follows the calendar (unverified).

## Players' words

What players say, meaning in this game:

- Pair trading (a pair, pairing): working two adjacent ports where each
  buys what the other sells, sailing between them buying and selling
  each way. Draining or working a pair down: trading it until a
  product's stock is too low to be worth another round (see above).
- xSB, BxS and the like: a port's class letters with x for "either",
  read in the order fuel ore, organics, equipment.
- Org, equip (equ), fuel (ore, FO): the three products.
- SSM (sell, steal, move): sell a product at a port, steal it back,
  move to the next port and repeat. It needs -100 alignment or lower.
- Density scan (D) and holo scan (H): the long range scanner's two
  modes; density shows each adjacent sector's density number and warps,
  holo shows their ports and what's in them.
- FedSpace, Feds: sectors 1-10 and the StarDock's, policed. Terra is
  sector 1, the StarDock's sector is shown on the map.
- Evil / good: alignment below 0, or 0 and up.
- Busted: caught stealing or robbing (see Crime).
- Ferrengi (Ferrs): the alien raiders that roam and attack.
- Bubble: a group of sectors whose only connection to the rest of the
  universe, warps in and out, one-way ones included, is through a
  single gate sector (the entrance, itself outside the bubble). It is
  known to be one only when every sector in it has its warps fully
  known: a sector with an unexplored or unknown neighbour or warp is
  unknown ground, never "closed". The classic place for a hidden base.
- Dead end: a single sector with one warp out and no other warp in, a
  bubble of one.
- Tunnel: a chain of sectors each with exactly two warps (one each
  way), usually leading to a dead end or bubble; easy to guard or mine
  and to trap someone in.

## Alignment, FedSpace and tax

FedSpace protects a trader with alignment 0 or more, experience under
1000, and 50 fighters or fewer on the ship. Overnight, the sysop's
squatter limit (0 by default) decides which ships stay in FedSpace; at
0 every ship is towed out.

-100 or lower opens the thievery menu (Rob, Steal). +500 lets a trader
apply for a Federal commission at the StarDock (it sets alignment to
+1000), which unlocks the Imperial StarShip; it is repossessed at -1.
A good trader carrying 50,000 credits or more at login pays a 10% tax;
below 0 alignment pays none. Paying the tax raises alignment by about 1
per 1,500 credits paid. Alignment drifts back toward 0 one point a day.

### Changing alignment at the StarDock

The quick way to move alignment either way is a bounty at the StarDock
(measured in 1.03d registered; each landing costs a turn):

- Down (evil, for -100 and the thievery menu): the Underground. Get its
  password from the grimy trader in the Tavern (T, then T): ask about
  UNDERGROUND, pay for his answer (600-1,500 credits) and say yes when
  he offers the password (it cost nothing). Remember it: it stays the
  same until someone inside gives the doorman a new one (always answer
  no when he asks). Then at the StarDock's own menu type U (it isn't
  listed) and give the password. P places a contract on any trader by
  name: alignment goes down 1 point per 250 credits (20,000 is -80;
  so 0 to -100 takes about 25,000). Never retry a password that failed:
  the bouncer threatens first, then beats you and takes every credit
  aboard, then kills you. Traders with alignment 200 or more are turned
  away at the door, so a very good trader can't use it.
- Up (good, for the +500 Federal commission): the police (P). P posts a
  reward on a trader on the Ten Most Wanted List (by rank; only evil
  traders the Federation already wants are listed, so it needs one):
  alignment goes up 1 point per 1,000 credits (30,000 is +30; 500,000
  takes a trader from 0 to about +500). Then A applies for the
  commission.

Scripts do these with underground_password(), underground_bounty() and
police_bounty(). The computer's rankings by values (C, L, V) show other
traders' alignment.

## Crime

Safe stealing is about experience / 20 holds (/ 15 is riskier). Safe
robbing is about experience x 7 credits (guides say x 6 to x 10).
Measured in 1.03d: each steal costs a turn, about 3 alignment and gives
1-3 experience. Bust odds per steal: experience/20 holds or fewer about
1-3%, /15 about 4%, /10 8-27%, /5 about 13% or more. A bust takes 10%
of experience, 1-7 holds, all cargo and 1-7 alignment; the port then
busts every steal there, and sometimes a plain docking, for at least 3
days, and remembers only its last bust. Selling equipment to a port and
stealing it back without moving earns about 120 credits a hold every
two turns, and leaves the port's buying amount where it was.

Jettisoning colonists (free at Terra) outside FedSpace costs one
alignment a hold, only for the first jettison of a day's first
session. Destroying a ship moves alignment against the victim's.

## Combat and Ferrengi

Fighters needed is about his fighters x his odds / your odds. Ship
odds: Merchant Cruiser 1.0, Scout 2.0, StarMaster 1.4, Imperial
StarShip 1.5; Ferrengi Assault Trader 1.0, BattleCruiser 1.2,
DreadNaught 1.4. Planet defenders fight at 3:1 (unverified; the Bible
says 4:1).

Ferrengi size their attacks to your fighters, so a ship with few
fighters and plenty of shields loses little to them. Attacking a
Ferrengi ship creates a grudge; fleeing them or attacking their sector
fighters may not (unverified). When they demand tribute, paying is
cheapest.

Each night the Federation destroys fighters and mines on the space
lanes: the plotter's shortest courses, both ways, between the StarDock
and each class 0 port, and between class 0 ports other than Sol.

Photon missiles are off unless the sysop turns them on. With them on,
a photon (40,000; Missile Frigate and Imperial StarShip only) fired
next door puts every guard fighter out of action for the wave; the
ship's own fighters still fight.

A cloak (25,000, one night; a ship carries 5) hides a ship completely
in 1.03d: not in the sector display, the holo scan or the density
reading, and a photon doesn't uncover it.

## Ships

A trader has one ship: the Shipyards only trade in, `W` tows another
trader's fighterless ship (4 turns a sector), and there is no
transporter.

| Ship | Cost | Moves a day | Max holds | Notes |
|---|---|---|---|---|
| Merchant Cruiser | 26,300 | 60 | 75 | start ship |
| Scout Marauder | 13,200 | 120 | 25 | twice the moves |
| StarMaster | 48,000 | 80 | 70 | best all-rounder |
| Taurean Mule | 53,600 | 50 | 150 | hauling and colonists |
| Imperial StarShip | 128,600 | 50 | 150 | needs a commission; TransWarp |

TransWarp (50,000, Imperial StarShip only) costs 3 fuel a hop and a
turn a jump, and needs the player's own fighters at the target (else a
blind jump is offered). Downer's buying rule: only switch ships when
you can also afford max holds, a scanner and a cloak.

## Planets

A Genesis torpedo (25,000; a Merchant Cruiser carries 5) always makes
a class M planet, +25 experience and +10 alignment. A dead end or bubble (see Players' words)
is the classic site; one-way back doors make it neither.
Terra's colonists are free, 1,000 a hold. Per 1,000 colonists a class
M planet makes a day about 1/3 fuel ore, 1/7 organics, 1/13 equipment;
fighters about colonists/70; growth about 1% a day.

Citadels take no credits: level 1 needs 500k colonists and 300/200/250
fuel ore, organics, equipment, 4 days; level 2 (combat control
computer) 1M and 200/50/250, 4 days; level 3 (quasar cannon) 2M and
500/250/500, 5 days. The treasury pays 4% a night, compounded and untaxed. Below
level 2 anyone can land, take the planet's fighters, claim it and
empty the treasury; a trader parked on it blocks landing. From level 2
the planet's fighters stop them.

## Mistakes the guides warn about

Exploring with turns, building a planet too
early, leaving fighters on a planet below level 2, carrying a photon
missile without a cloak, attacking Ferrengi, and a good trader logging
off rich and paying tax.
