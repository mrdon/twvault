# Win conditions, and how rivals chase them

Direction from December 2026. Nothing here is built. The win conditions
are tentative: the list is agreed, but the numbers and details are
still open. The rivals section is a work order for whoever builds
rivals ([bots.md](bots.md), [bot-architecture.md](bot-architecture.md)).

## Why

1.03d has no way to win, only rankings, and a universe goes flat once
everyone is fortified ([rivals-and-fun.md](rivals-and-fun.md)). Games
are short, with an end date ([design-direction.md](design-direction.md)),
so they need a finish line. Several win types, as in Civilization,
give each path in [player-research.md](player-research.md) its own:
raiders, builders, traders and veterans of the grind.

What other games taught us:

* **Civ IV–VI and Endless Space 2:** the creator turns each win type on
  or off when making the game. Endless Space 2 found its economic win
  too easy, so targets scale with the universe and the game's length.
* **Civ's "X is close to victory" warning** makes everyone go stop the
  leader. In a turn-based game it is also a reason to log in tomorrow.
* **Civ V domination:** hold every original capital. Losing yours
  doesn't knock you out.
* **Neptune's Pride:** first to own a set share of the stars. One
  number, set by the creator.
* **Subterfuge:** a resource race where a rival can take some of yours,
  so a lead is never safe.

## The win conditions

| Win | Rule (numbers are placeholders) | Path |
|---|---|---|
| **Area of control** | Your fighters guard X% of all sectors, at least F fighters in each, at the end of your day for D days in a row | Raider |
| **Planet bases** | Own N planets with level 5 citadels for D days in a row | Builder |
| **Capitals** | Hold every other trader's capital and your own at the end of one of your turns | Conqueror |
| **Most money** | The most credits (ship, bank and citadel treasuries) | Trader |
| **Most experience** | The most experience points | Veteran |

The game's creator picks which are on. If nobody wins outright, the
end date settles it.

### Capitals

* Your capital is the first planet you make with a Genesis torpedo. It
  stays your capital all game.
* It counts as captured while anyone else owns it. Retake it and it's
  yours again.
* Losing your capital doesn't knock you out; you just can't win by
  capitals until you retake it.
* Capitals aren't revealed. Finding them is part of the game, through
  exploring and scans.
* What happened reports the change of owner ("Zed's capital has fallen
  to Krell"), never where the capital is.

### Rules for all of them

* **Check at the end of the winner's own turn, from their own state**
  (`status`, `bank`, `deployed`, `planet` in `docs/events.md`). That
  keeps fog of war and keeps the checks small.
* **Warn everyone at about 75%** in What happened, in the voice of the
  game's Daily Log, without saying where: "Long-range sensors report
  Zed's fortifications nearing completion."
* **Scale targets** to the universe's size and the game's length.

### Open questions

* **Capitals:** a trader who never builds a planet can't be captured,
  so they block everyone's win. Should the game master found a capital
  for anyone without one by day 2 or 3?
* **Capitals:** does destroying a capital count as capturing it? The
  suggestion is no: the owner's next planet becomes the capital, so
  nobody can lock in a win, or block one, by blowing it up.
* **Capitals:** does a corp member holding your capital count?
  Suggestion: traders only at first.
* **Capitals with many players:** all capitals, or a majority?
* **Most money and most experience:** a target to race to (first to X)
  or the leader on the end date? The first gives the 75% warning and a
  chase; the second is simpler.
* **Area of control:** how to stop 1-fighter "flags" from counting
  (the minimum F above), and whether toll and offensive fighters count
  the same as defensive ones.
* **Planet bases:** the `planet` event doesn't report citadel level
  yet. That's an engine change in twvault, not twmp.
* **Capture events:** does claiming a planet show its new owner in a
  `planet` event or a notice? Check on a scratch universe.

## Rivals: traits, not one optimised AI

The rule: every choice a rival makes, including which win to chase,
comes from its persona, Civ V style: flavors, dials and one hidden
trait ([bot-architecture.md](bot-architecture.md), "Races and persona"
and "Strategist"). Two rivals in the same spot should be able to make
different choices, each in character. Don't write goals that hard-code
one best way to play.

Build the persona and the Strategist **before** adding more goals, so
new goals read the persona from the start.

### The ambition layer

Above the daily focus, each rival has a long-term **ambition**: one of
the win conditions above, or `none` ("just a trader"; some rivals are
the cast, not contenders).

* Picked on day one from its flavors plus a seeded roll.
* Reconsidered every few days, and changed only when another option
  clearly wins (Civ V's commitment, so it doesn't flip-flop).
* It tilts the daily focus scores and doesn't override them:

| Ambition | Leans toward | High flavors |
|---|---|---|
| Area of control | defend, raid, buy fighters | Defend, Raid |
| Planet bases | build, defend | Build, Defend |
| Capitals | explore (to find them), raid, defend its own | Raid, Explore |
| Most money | trade, hoard | Trade, Hoard |
| Most experience | trade, raid | Trade, Raid |

Until the goals each ambition needs exist (Genesis, claim, citadels,
bank), the ambition is a scoring input and a log line, nothing more.
Don't build win checking in rivals.

### Variety

* **A weighted choice, not the best score.** Pick the focus, and later
  the ambition, with a seeded weighted roll among the top two or three
  options. This is the main lever against one optimised AI, and it
  stays deterministic.
* **Hidden traits that react to a leader**, one per rival from the
  seed, weighted by its race:
  * *opportunist:* turns to stopping whoever is close to winning;
  * *stubborn:* never changes its ambition;
  * *spoiler:* goes after the leader whatever its own ambition;
  * *turtle:* fortifies its own planets first.
* **Weaknesses come from traits.** A Merchant guards its capital
  weakly; veterans should learn and exploit that (play to lose).
* **Races can split roles.** A race's leader chases capitals while its
  members guard the leader's capital. A role adjusts the flavors; it
  needs no code of its own now.

### First slice

1. **Persona:** flavors (Trade, Raid, Build, Defend, Explore, Hoard;
   0–10), dials (Boldness, Forgiveness, Loyalty, Chattiness), a hidden
   trait and an ambition, drawn from a race preset plus seeded jitter.
   Merchant, Pirate and Planet Baron presets in code. No storage or web
   pages yet.
2. **Strategist:** score each daily focus as flavor × considerations,
   pick with the weighted roll, log the reasons ("focus raid:
   Boldness 7 × grudge 40 = 280; trade 190").
3. **Goals read the persona:** the trade goal plus Explore, BuyGear and
   Defend take their numbers from it: how far to explore, how picky to
   be about port pairs, gear ratios, fighters to deploy.
4. **Tests:**
   * The same seed, events and memory give the same choices.
   * Merchant and Pirate rivals have measurably different days.
   * The benchmark where ten rivals drained one port pair now spreads
     them out.

The rules in [bots.md](bots.md) still hold: deterministic (seeded PCG,
no wall clock, no ranging over Go maps), fog of war (L2 events only),
no LLM, rivals code under `twmp/internal/rivals` with only the top
package importable. New events and actions belong to whoever works on
`internal/events`: ask rather than adding them. Benchmark before
scaling up runs; the dev machine is slow.

When this lands, add the ambition layer to bot-architecture.md and
update the Phases and Status sections of bots.md.
