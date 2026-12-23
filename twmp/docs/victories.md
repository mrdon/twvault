# Win conditions, and how rivals chase them

Direction from December 2026. Most money, Planet bases, Most
experience and Area of control are built (see Built, below); Capitals
is not. The rivals section is a work order for whoever builds rivals
([bots.md](bots.md), [bot-architecture.md](bot-architecture.md)).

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
| **Area of control** | Your fighters guard X% of all sectors, at least F fighters in each, for D days in a row | Warlord |
| **Planet bases** | Own N planets with level 5 citadels for D days in a row | Builder |
| **Capitals** | Hold every other trader's capital and your own at a census | Conqueror |
| **Most money** | The most credits (ship, bank and citadel treasuries); off by default | Trader |
| **Most experience** | The most experience points, held a day | Trader, veteran |
| **Time** | The highest score when the game's last day ends | Everyone |

The game's creator picks which are on. **Time** is on by default: the
game lasts its length and, if nobody wins outright first, the highest
score wins (see Score, below). With Time off the game has no end date
and runs until someone wins another way; Time off replaces the old
**No end date** option.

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
* Capturing is claiming (1.03d registered, measured December 2026;
  docs/events.md): below a level 2 citadel anyone lands and claims;
  from level 2 the captor must first destroy every fighter on the
  planet (shields first at level 5, under the quasar cannon from level
  3), which only lands it: the planet stays the owner's until it
  claims it. The owner's mail tells of the invasion, not of a claim.
  Rivals that raid planets (bots.md, `goals/plunder.go`) already
  invade, empty treasuries and, as the persona says, claim; holding a
  capital (guarding it after) is still to come.

### Rules for all of them

* **Judge from the game's files, never from turn events.** A census
  (`internal/tw103d/census`) reads every trader's credits, bank,
  experience, fighters and planets straight from the data files, and
  every member is judged at each one. Only the referee reads it: what
  it learns decides wins and goes into bulletins that never say where.
* **Warn everyone at about 75%** in What happened, in the voice of the
  game's Daily Log, without saying where: "Long-range sensors report
  Zed's fortifications nearing completion."
* **Scale targets** to the universe's size and the game's length.

### Decided (December 2026)

* **The pace is set by rivals.** Every win is as valid as the others.
  An unhindered rival of the matching persona (merchant for money and
  experience, baron for bases) reaches each default target in about 30
  game days, or by the last day of a shorter game. A solo human has
  that pace to beat; slowing the rivals down is the PvE.
* **Games last 5, 7, 10, 14, 21, 30 or 60 days;** 30 by default.
* **The creator switches each win on or off and tunes every
  parameter:** target, citadel level, days held. The rules are stored
  as JSON (`universes.victory`), so new wins and parameters need no
  migration. Room is left for a difficulty setting; there is none yet.
* **A length in days played:** a game lasts its length in days someone
  played, not on the calendar (migration 00041): each save on a new
  game date counts one (`universes.days_played`, `last_day`), and a
  week nobody plays counts nothing, so a player who comes back finds
  the game where they left it. The game is over once it has played its
  length and its last day has ended: at the host's midnight
  (`last_day_ends`, or when a fast forward moves the date on), or as a
  day that ends when everyone is done does (`victory.DaysUp`). The page
  shows "Day 11 of 30" (`victory.DayNumber`), and the rivals count
  their days the same way. With Time off (`Rules.Endless`, stored as
  the old No end date, so games from before map as they are) it never
  ends; its length only sizes the targets.
* **Race to a target, and Time at the end:** reaching a target wins
  at once (or after its hold time). When the last day ends, the
  highest score wins by Time; a tie goes to the most money. This
  replaced settling by whoever was furthest toward any win.
* **Censuses:** after each turn is saved, while the turn still holds
  the game, and after the nightly maintenance a turn runs on waking
  (judged once that turn is saved). "At the end of your turn" is "at
  each census": a census in anyone's turn judges everyone.
* **Money is off by default** (December 2026, from the experience
  design study, runs/xpdesign): nobody sees anyone's money in 1.03d, so
  a money race can't be answered, and a solo merchant won it on day 30
  without meeting anyone. It stays a win: new games start with it off,
  the form keeps its target filled in for a creator to switch it on,
  and stored games keep whatever rules they have.
* **Experience is the trader's win by default,** for the facts measured
  in 1.03d registered (December 2026):
  * Experience is capped at 32,000: a gain that would pass it is
    dropped. Targets above 32,000 are refused; stored ones (from
    before the cap) are read as 32,000, so the game stays winnable.
  * The record is read as signed: 32,768 or more is reset to 0 at the
    next gain, so a census counts it as 0.
  * A planet bust gives 75 for 40,000 credits; a kill takes 10% of a
    ship's experience (51% of a pod's) and gives the killer a quarter to
    a half of it. Experience is public in the game's rankings.
  * Held 1 day, 26,000 at 30 days (the money curve's pace, less the
    turns busting takes from trading; never above 30,000 at more turns,
    room under the cap). Above 28,800 (90% of the
    cap) one kill breaks even a capped leader's hold, so a kill always
    answers it. The form notes a held target of 28,800 or less, and
    doesn't refuse it.
  * **Experience surge:** a rise of a tenth of the target in one game
    day (at least 1,000) is told in What happened, once a day per
    trader: "Federation records show Zed's experience soaring." 3,000
    at the default is 40 planet busts; trading earns about a point a
    turn, so only buying or a kill gets there, and everyone has a day
    to hunt. Counted from the last census before the day; told only in
    games where experience is a win; never says where.
* **Money** is credits aboard, the Galactic Bank (GALABANK.DAT; no
  interest, capped at 100,000) and the citadel treasuries of the
  planets the trader owns, all as the files hold them.
* **Planet bases:** 3 planets with level 4 citadels by default (4 at
  level 3 in games of 22-25 days, 2 at level 3 in 15-21, 1 at level 2 in 11-14, 1 at level 1
  under 10: level 2 takes 8 days of building), held 2 days. Level 5 is 1.03d's top.
* **Ownership** is the files' owner of each planet and sector's
  fighters: a planet or fighters a corporation owns count for no
  trader, even its members. A citadel level counts from the day its
  build finishes, though the game writes it only when someone lands.
* **Capitals** (not built): no founding for traders without one;
  destroying isn't capturing; traders only; all capitals while there
  are 4 or fewer, else all but one.
* **Area of control:** X = 75% at 30 days, following a curve for
  shorter games (5/11/20/31/53/75% at days 5/7/10/14/21/30, never below
  5%), F = 50, D = 2; all fighter modes count, personal fighters only;
  all sectors is the universe's 1000. Round 1 (December 2026): a solo
  warlord's medians were 4/10/17/27/47/62%; beside two merchants about
  50%. 20%, the first placeholder, fell on day 12-16.
* **Targets are raised each round** of the rival improvement loop: the
  rivals keep getting faster, and an unhindered rival should still
  need about 30 days. Round 1 (December 2026): money 9,000,000 (the
  old 2,000,000 fell on day 11), experience 7,000 (6,000 fell on day
  25-28). Round 1b: money 12,000,000 (9M fell on day 25 once rivals
  vaulted their money), experience 8,000 (7,000 fell on day 26-27 once
  they haggled side trades). Round 1c: experience 30,000. Experience
  can be bought: a planet bust gives 75 points for 40,000 credits, so
  8,000 fell on day 12 once merchants traded, vaulted, then busted
  planets for the gap. The experience target now tracks riches/549.
  Round 2: bases 3 planets at level 3 at 30 days (3 at level 2 by
  21, 1 at level 2 by 14, 1 at level 1 by 10). 3 at level 2 fell on
  day 17-24 once barons spread their planets; 3 at level 3 was
  reached on day 27 (solo, won about day 29) and 25.5 beside two
  merchants. Experience stays 30,000: with money off, merchants
  converted too late to reach it (16.8-25.5k by day 30), a rival
  problem, not a target one. Round 2b: experience 26,000. Merchants
  converting in time (busting from day 26-27) held 23-27k at day 30,
  mean 26k: busting's turns cost trading income, so 30,000 was out of
  reach for an unhindered merchant. Round 3: bases 4 planets at
  level 3. Barons racing the target (every planet at once, stacked in
  one sector) won 3 at level 3 on day 21-23 solo and 22-26 beside two
  merchants; a fourth level adds about 10 days of building, so a
  fourth planet is the raise. Area 70%: warlords that claim at 50,
  refill first and thicken where hunted won 65% alone on day 26-27 in
  every seed (67.8% median beside two merchants, 56% in mixed).
  Experience 26,000 and money 12M stand: merchants that convert on time
  won experience on day 30 in every solo seed, and money on day 29-30
  in 3 of 5 when racing it. Round 3b: bases 3 planets at level 4.
  Barons stacking all 4 planets in one sector and sleeping in level 1
  citadels won 4 at level 3 on day 22-23 solo (5/5), 23-27 beside two
  merchants (5/5) and 24-29 in mixed tables (4/5); 5 at level 3 won on
  day 24-25. 3 at level 4 was reached on day 30 solo. Round 4: area
  75%. Warlords won 70% alone on day 27 (4 of 5 seeds) and reached 75%
  on day 27-29. Bases 3 at level 4 stands: reached on day 29 solo, a
  day or two short because barons buy one Genesis torpedo a trip.
  Experience 26,000 stands (won day 29-30 solo, 5 of 5).
* **No TransWarp rule.**

### Score

Civ V style, one number for how a trader is doing
(`victory/score.go`), from the census, for players and rivals alike.
The weights are one table (`scoreWeights`), a first draft:

| Part | Points |
|---|---|
| Experience | 1 per 100 |
| Net worth (credits aboard, bank, own planets' treasuries) | 1 per 10,000 |
| Colonists on own planets (1,000s) | 1 per 100 |
| Citadel levels, summed over own planets | 100 each |
| Sectors held (50 or more of their own fighters) | 2 each |
| Capitals held | 100 each (0 until Capitals is built) |
| Traders' ships destroyed (others', all game) | 100 each |
| Alien ships destroyed (all game) | 10 each |

Kills (December 2026): a trader's ship is 100, since it means finding
a rival who hides and beating its guards; an alien's 10, as Ferrengi
come to you. Aliens are counted from the ship record's kill count
(`twdata.ShipKills`, traders' and aliens'), less the traders' ships
credited since the census before; a new ship starts at 0 and a ship
traded in between censuses takes its kills with it, so it undercounts.

Planets themselves never score (December 2026): at 50 each, an empty
Genesis planet was worth half a million credits, and in a 7-day game
torpedoes alone would have won. Colonists are free and Terra is
often a warp or two from a Genesis planet: at 1 per 25,000 a day's
hauling outscored a day's trading 5 to 20 times (turns per point,
`dist/score-cost.md` of 7-day game data), so they score 1 per 100,000
and Terra's whole stock is 100. A citadel level is the real work
(500,000 colonists and 4 days for the first, 1,000,000 and 4 more for
the second) and one spot to defend, so it scores most. Colonists are
the planet record's workers as of its last landing (the game grows
them then), so a planet left alone lags a little.

Alignment never scores. Kills are the stats' (a trader's BlownUp
rising with KilledBy naming the killer), counted along the timeline:
each census history row keeps every trader's kills so far and their
score, total and parts.

**Public while live, a fog-of-war exception.** The census reads
everyone, so nothing of it shows while a game is live, but for this:
the score's **total only**, **once a game day** (the day's last
census, published when the next day's first census is taken)
(`game_scores`, migration 00048, read by the save timeline). Parts, or
a total updated each call, would let anyone read a trade, a kill or a
new planet off it; a daily total blurs one call into the day. The game page's **Score** tab shows it to anyone who
can see the game ("As of day N"); Ask's victory tool sees the same
table, by handle. Once the stats show (`statsVisible`) the tab shows
exact totals and their parts at the day the game was decided.

Sanity check (December 2026, rival season TSVs, sectors taken as the
area win's guarded share): no part dominates the field, but each
persona's own part dominates its score. A warlord leads by about 2x
mid-game (866 of its 1,120 points were sectors at day 25, against
merchants' and barons' 450-500); merchants' net worth is about 90% of
theirs by day 40; experience is small everywhere (under 100 points).
Candidates for the next pass: sectors 1 each, experience 1 per 50.

Sectors held need 50 fighters (`ScoreFighters`, the area win's
default), December 2026: one fighter a sector made a held sector worth
2 points for about 200 credits, 100 times cheaper than net worth, and a
universe of single fighters cheap to lay. 50 is a real stack that a
scout still clears; a rival's lone decoys (bot-architecture.md) score
nothing. History rows from before lack the count (`strong`): their sectors
all count when the fighters average 50 a sector, else none.

### Time

* **On or off** in the form's "How to win" like the other wins
  (`win_time`); on by default. On: the game lasts its length in days
  played, and when the last day ends (`DaysUp`) the referee settles it
  (`settle.go`): the highest score at the last census (kept in its
  brief) wins by Time, the richer in a tie, then a player over a
  rival. Told as "Zed wins by Time: the highest score, 1,840." Off: no
  end date; the length only sizes the targets.
* **Countdown:** no 75% warning; the Daily Log says "5 days remain."
  and "The last day begins." once each (`time.go`).
* **To win:** a member's Time line: their published score and place
  and the days left ("You: score 1,200 · #2 · 6 days left").
* **After the end:** the podium's how-close line is the score (and its
  share of the winner's); the race chart has a Score tab; the stats
  list Score first.

### Built

* `internal/tw103d/census` (twvault): a thin read of everything over
  `internal/tw103d/twdata`, 1.03d's data file layout: per player name,
  BBS name, corp, credits, bank (GALABANK.DAT) and experience; per
  sector its fighters (count, owner, mode); per planet its number,
  name, sector, owner, citadel and treasury. Mapped on the emulator;
  testdata is a universe made that way.
* `twmp/internal/victory` owns the rest, as one package:
  * **Each win is one file** (`money.go`, `bases.go`, `experience.go`,
    `area.go`) implementing `Condition`: its stored `Win` ID, label,
    unit and largest target, whether new games start with it `On`, its own parameters for the form
    (`Params`: citadel level, fighters each) and their `Check`, its
    `Default` at a game's pace (every default number, marked as a
    placeholder to calibrate from 30-day rival seasons), `Measure` (a
    `Standing` to `Progress`), `Describe`, and its `Warn` and `Complete`
    bulletins in the Daily Log's voice. A win may also tell of a surge
    (`surger`: experience) and note a target on the form (`noter`).
    Each registers itself in its `init` with its place on the page.
  * **Generic over the registry:** `Rules` (stored as
    `universes.victory`; a stored target past its win's largest is read
    as the largest) and `Rules.Check`, `Defaults` (the wins that start
    on) and `Suggested` (every win, for the form), `Standing` (a
    trader at a census, with the census itself for wins that need
    more), `Check` and `Step` (warnings at 75%, re-armed below 50%;
    holds: two passing checks at least the hold apart with no failing
    check between, days without a census don't break it; surges, from
    the last census before the day, once a day), the won,
    settled and no-winner lines, and storage.
  * **The referee** (`Start`, `Referee`): turns shows it a game's files
    through `turns.Referee.Look(dir, universe, user, time)` after the
    night's maintenance and once the turn is saved; it takes the
    census then, and judges it only once the turn is saved. It judges
    every member by matching their trader name (the handle they joined
    with, kept in `universe_members.trader_name`) to the player record's BBS
    name, writes bulletins, records a won game's result (see "When a
    game is won", below), and settles games that have played their
    length by score (Time): as the fast forward or call that ended the
    last day finishes, or when anyone opens the game (`SettleGame`),
    else every few minutes.
  * **Pages:** `FormFor` and `ParseForm` are the new-game form's "How
    to win" as generic rows (the template renders any win's inputs),
    `SummaryOf` the game page's day, wins and result, and
    `Bulletins` What happened's Daily Log.
  * **To win tab:** while the game is on, a member sees their own
    standing (`MineOf`): per win the target, where they are in the
    win's terms (`Condition.Reached`: "2 of 3 planets with level 4
    citadels"), a bar of their share, the days held, and when the
    referee last measured them ("Measured after your first call."
    before any). Fog of war: only their own progress rows, plus what
    the game makes public: their place in the game's own trader
    rankings (`game_standings`, for experience) and the latest warning,
    target met or surge bulletin about each win, and with Time on the
    published score (Score, above). Nothing else about another trader
    comes from the census. Others, and everyone once the game
    ends, see the rules and the result.
* Migration 00016 (progress with wealth, bulletins, results); 00045
  (each progress row's `value`, what the win counts).
* `TestSeasonVictory` (rivals, gated by `TWMP_RIVALS_VICTORY=1`) judges
  rivals from a census of the season's files after each rival's day:
  the calibration hook.

### Stats (December 2026)

Once a game is over, anyone who can see it sees **every trader's numbers day by
day**, Civ V style, at `/games/{id}/stats`, linked from the game page.
While the game is live nothing shows them: the census reads everyone
(fog of war; CLAUDE.md's one exception is a game that has ended).

* **When:** a game with rules and a result (`statsVisible` in
  `web/games_stats.go`, the one place to change should play go on past
  a result). **Who:** anyone who can see the game: its members and
  owner, and a public game's onlookers too, since nothing is left to hide.
* **History** (`victory/stats_history.go`, migration 00046): at every
  census the referee takes (`Referee.Counted`, for any game with rules,
  ended or not), one `census_history` row: the save it was taken at
  (the game's latest when the judgement runs), 1.03d's own date
  (`census.Day`), and per trader, players and rivals alike:
  * **experience** as judged (a record past 32,767 counts 0),
  * **alignment** (`census.Records`, the player record's int16),
  * **net worth**: credits aboard, the bank and their planets'
    treasuries (`Standing.Wealth`, as Most money counts it),
  * **fighters deployed** and **sectors held**: their own fighters'
    sum and the sectors holding any (corporate fighters are nobody's),
  * **planets owned**, each `[number, sector, citadel level]`, which
    gives planets with citadels and the levels at the end,
  * **colonists** on those planets, in 1,000s (`census.Planet`; rows
    from before December 2026 lack them),
  * **times destroyed**: the record's BlownUp count (1.03d's own),
  * **killed by**: the record's KilledBy, the killer's record number
    from the destruction until the victim restarts the next day,
  * **progress**: their share of each win that is on, as the referee
    measures it (`Measure`), for the race on the game page (below),
  * **kills** so far and **score** (total and parts; see Score),
  * and the **territory**: `[sector, record number]` for every sector
    with a trader's fighters.
  A failed history row loses only itself (a savepoint), never the
  judgement.
* **Derived on reading** (`victory/stats.go`), over every census on
  the timeline in order: **planets created** counts a planet
  (number and sector) the first time any census sees it, for the
  trader owning it then (a planet made and captured between two
  censuses counts for its captor); **ships destroyed** credits a
  trader whenever another's BlownUp rises with KilledBy naming them
  (aliens, mines and self-destruction credit nobody). 1.03d's ship
  Kills field isn't used: its offset is a guess and it resets when the
  ship dies.
* **Days:** a day is a game date with a census, numbered in order, as
  days played counts dates with a saved call; its numbers are its last
  census's. The x axis runs to the game's length (or its last day if
  later); the day of the last census before the result is marked
  ("Zed wins, day 27"), and days after it shaded.
* **Rewind:** rows follow the save timeline (server.md, "Saves"), so
  loading a save leaves out what it undid.
* **Backfill** (`victory/stats_backfill.go`): games older than the
  history get it once, when their stats are first viewed (no sweep).
  Every save on the timeline (recorded saves and the snapshot blobs
  before them, the newest 3,000 at most) without a census row is read
  straight from its blob (`snapshot.ReadFile`: TWDATA.DAT and the
  bank), and the last of each game date the history lacks is recorded,
  marked `backfilled`. The Big Bang's save counts no day.
* **Map:** the territory view lays the warp map (`census.Warps`, read
  from the latest save) out by a seeded force-directed layout
  (`stats_layout.go`), once, kept in `game_stats_maps` with the
  backfill's done mark; the page tints each sector by whose fighters
  held it at each day's census, with a day slider and Play.
* **Colours:** `victory.TraderColour(i)` over `victory.TraderOrder`
  (members as they joined, then rivals by slot): use the same pair
  wherever traders are coloured (the podium), so a trader is one colour
  everywhere.
* **Page:** `templates/stats.html` server-renders `victory.Stats` as
  JSON. Like Civ V's demographics, one large chart shows the stat chosen
  from a list (`?stat=experience`, kept in the URL without a reload);
  `static/stats-chart.js` draws it (end labels, crosshair tooltip, the
  won day) and `static/stats.js` the list, legend and map (`?view=map`,
  `?day=`).

#### Adding or changing a win

1. Add a file in `twmp/internal/victory` with a `Win` ID constant (it is
   stored, so never rename or reuse one) and a type implementing
   `Condition`, registered in the file's `init` with its place on the
   page, and `On` saying whether new games start with it. Changing a win means changing its file.
2. If it needs a number no win has yet, add a field to `Target` (the
   rules are JSON, so no migration) and list it in `Params`; the form
   and its parsing pick it up.
3. If it measures something `Standing` doesn't hold, read it from
   `Standing.Census` and `Standing.Trader`; if the census doesn't
   read it, add it to `internal/tw103d/census` from `twdata`.
4. Test it in `check_test.go`; `TestEveryWinRoundTripsTheForm` covers
   its form and voice.

`rivals.Day.Wins` carries the targets, the game's length, size and
first day (public rules, as players see them). A rival weighs its
ambition by its own progress against the pace of each win
(bot-architecture.md, "Ambition"), and a trader buys the experience gap with
planet busts once its money covers it and that costs less than the
money target, or money is off (bots.md, "Buying experience"). A rival
that drew money in a game without it draws again among the wins the
game has. So experience is worth
about 533 credits a point to a rich trader: set the experience target
with that in mind. Not yet: rivals reacting to bulletins (rivals don't
run in production), Capitals. The warlord
(bots.md) spreads fighters for Area of control.

### When a game is won

Civilization V style (December 2026): a win, or the end date's
settling, records the game's result (winner, win, day: `game_results`)
and the game waits for its **owner** to choose (`victory.Choose`, POST
`/games/{id}/choice`, owner only, CSRF, audit-logged as `game.choice`
and told in the Daily Log):

* **Undecided:** nobody may call, the owner included: turns refuse
  with `ErrAwaitingChoice` ("This game is over."), and fast forward
  too: the game is over unless its owner keeps it going. Letting calls go on would play
  turns in a game that may then be ended, and a settled game is past
  its date anyway; the owner decides with one click. The owner sees a
  banner with **Keep playing** and **End the game**; members see the
  result and "Game over."
* **Keep playing:** the result stays recorded and play goes on, past
  the end date too (`victory.OverSQL`). The referee keeps measuring
  and tells warnings and surges, but awards nothing more: a later win
  is told once as a bulletin ("Krell also meets the Most money target
  ...", kind `also_won`, remembered in
  `State.Won`). There is no second settling.
* **End the game:** `universes.ended_at` is set and new turns get
  `ErrGameOver`, as every result did before choices existed (results
  from then have `ended_at` set and no choice).
  A game played on can still be ended by its owner (its page keeps an
  **End the game** button); the result keeps its `keep`.
* **Stats** (every trader's census) open with the result, except while
  a kept game is still played: then they wait for its end.
* **Saves** keep the result whole (choice, day, endings' facts) and
  the referee's last brief: loading a save from before the win clears
  the result and the choice; loading one after it puts them back.

### Endings

At the result the referee keeps the **endings' facts**
(`game_results.ending`, `ending.Facts`): every trader's name,
alignment, ship class, rank, credits, bank, treasuries, experience,
planets, best win and how far, from the census at the win (settling
has no census, so it uses the last one's, `victory_briefs`). The end
of the game is the one time everyone may see everyone's census.

`twmp/internal/ending` makes the movies from them, server-side, as the
replay viewer's chunk format with pause prompts (`w`) and a `final`
mark: the approved prototype's art, layered as framing by the winner's
alignment (good: the Federation's relay; evil: the Underground
hijacking it) × a centrepiece by win type (area, bases, capitals,
money, experience, time) × the final standings. Everyone but the winner,
and everyone when a rival won, gets **Signal lost** (their own finish),
then the standings. Time's centrepiece runs the last days down on a
chronometer, then tallies the top three's scores. A new win needs its
own centrepiece in `ending`'s `centres` map; without one it gets a
plain caption screen.

Members watch it at `/games/{id}/ending` (`ending.json` is the movie,
at 9600 baud), in their helper layout and skin, 80x25, no scrollback:
any key or a click answers a prompt, Esc skips to the standings. The
game page opens it by itself the first time (`game_ending_views`, by
the result's `decided_at`, so a result after a load plays again), and
"See the ending" replays it. Right after the deciding call the play
page plays it in the same terminal, once the call's job is done
(`forwardJSON.ending`).

### After the end

Once the stats show (the same gate, `statsVisible`), the game page
puts the end of the game first (`web/games_end.go`,
`templates/_finish.html`), as the approved prototype
(`dist/victory/ending.html`) has it:

* **Banner:** one panel, "Game over": the result as told ("Zed wins by
  Planet bases: ...") and the day ("Day 27 of 30."), with **Ending**
  (members), **Stats** and **Game log**, and the owner's **Keep
  playing** / **End the game** while they choose. No other text.
* **Podium** (`victory.FinishOf`, `podium.go`): the first three of the
  endings' facts: the winner, then the furthest toward any win (by
  score after a Time win), the richest in a tie;
  players and rivals alike (a rival shows its preset). Each shows rank
  and ship, how they won or how close they came (a bar), net worth
  (aboard, bank and treasuries, what Most money counts), experience,
  planets and their citadel levels at the census of the result (from
  the history). Colours are the stats' (`tcN` classes in `finish.css`,
  kept equal to `traderColours` by a test). A result from before the
  endings' facts has no podium.
* **Race** (`race.go`): Civ V's replay graph, one chart
  drawn by `stats-chart.js` (reference lines and event marks added for
  it): each trader's percent of the way at each day's last census,
  toward any win (their best share, the "Win progress" tab) or, by tab,
  toward one win; the won day's rule and the days after shaded, as on
  the stats. Shares are the referee's own, kept in the history; a row
  from before they were kept is measured again from its numbers (area
  only estimates fighters per sector, from the trader's average).
  Marked: targets met and later wins (`game_bulletins`), on the day of
  the census that told them; a rival's bulletin is the trader it
  names. Warnings and surges are not marked: they buried the chart.
* **Best moments** (`replays.Best`): up to five. Saved clips first,
  then the tagger's moments by kind: kill and capture (another's
  planet taken), claim, port, death, ambush and Federation fire, a
  trader's first planet, reward, robbery and theft, the game's single
  biggest trade, rank. Within a kind the biggest first: a highlight's
  `value` (a kill's experience gained; a capture's fighters destroyed
  taking it plus 1,000 a citadel level), times 1 + 1/place of the
  trader beaten (the winner doubles it). Mines, busts, escapes and
  attacks are never picked; at most two of a kind or of a game day
  (clips count toward the day); shown in game order, each opening the
  replay viewer. Moments are dated by each day's last census; a
  backfilled census counts at its save's time, not the backfill's.
  `twmp retag <game>` tags a game's calls again after a tagger change. **Privacy:** a highlight stays its player's unless
  published, the end of the game included, so a viewer sees only
  published moments and their own (`replays.Visible`), told about the
  player by name (`TextFor`). A moment's thumbnail is its clip's first
  frame, a PNG rendered once on first request and kept as a blob
  (`replays.Thumb`, `/games/{id}/highlights/{hl}/thumb.png`).
* **While a kept game plays on:** only the result and its buttons, as
  before; the podium, race and moments wait for the end, as the stats
  do. While the owner is still choosing, they show (the stats do too).
* **The ending's last prompt** ("Press any key for the podium") goes to
  the game page's `#podium`, from the ending's page and from the play
  page; to the page itself while the podium waits.
* An ended game no longer offers onlookers **Join the game**.

### Open questions

* **Calibration:** the default targets are placeholders until 30-day
  seasons with merchant and baron rivals measure them.
* **Capitals with no planet:** a trader who never builds one can't be
  captured; decided not to found one for them, so check it doesn't
  block every Capitals win in practice.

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

**A scored game without targets** (Time only, December 2026): every
ambition that builds a part of the score is a win there (money: net
worth; experience; bases: colonists and citadels; area: sectors held),
weighed by flavor alone, as no target sets a pace; capitals, not yet
built, is drawn again. Before, such a game looked to rivals like one
without wins, and a raider in a 7-day game reached for capitals. With
a real end (`world.Wins.Score`, any game with Time on), no citadel
level starts that would finish after the last day (1.03d takes 4 days
for level 1, 4 more for level 2): a baron in a 7-day game hauled for
level 2 on day 6.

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
