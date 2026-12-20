# Kelvin Helper: functionality spec (v1, as built)

The checklist coding agents built against and QA agents test against,
updated to what v1 settled while it was built. Design and rules:
`helper.md`; guardrails: `design-direction.md`; actions and events:
`docs/events.md`. Scope: 1.03d, single player per turn. Priorities come
from the 1.03d feature research (must-have first).

Terms: **core** = `twmp/internal/assist`; **fake game** = the scripted
universe in `assist_test.go` (extend it; real-session testdata where an
action's events are new); **textui** = `assist/textui`, what core tests
read; **page** = `web/static/assist*.js` on the play page.

## Layouts and skins

The look is two separate choices, each made on the play page and kept
on the player's account (`helper_prefs`, `POST /account/helper`), so
they follow the player to any computer, with a copy in the browser
(`localStorage`: `twmp.helperLayout`, and `twmp.helperSkin.<layout>`
for each layout's own skin) for when the server can't be reached
(`assist-prefs.js`).

| Layout | Drives by | Shows | Skins |
|--------|-----------|-------|-------|
| `classic` (Classic, default; merges the old `command` and `minimal`) | the bar's buttons for the `here` items; `$` at the command prompt opens the whole menu over the terminal, keys pick (the same keys as the bar's buttons); questions in that box from either | a thin bar under the terminal: `here` items with their keys, the Note (failures lit), the running errand with progress, a meter and Stop (Esc); the menu, its questions and reports only while open | the bar: `bbs` (default), `win95`; the `$` menu none: always ANSI |
| `hud` (HUD; was "panel", before that "window") | three columns: ship stats left, the terminal filling the middle, the helper right: the sector map over its buttons | every section, the sector map, status bar (no status line; the Note shows there only, failures lit), report pane under the terminal, Stop | `win95` (default), `bbs`, `lcars` |
| `off` | nothing | status line only; keys all go to the game | none |

* **Skins are pure CSS.** Each layout renders one DOM; the skin is a
  class on the layout's root elements (`skin-win95`, `skin-bbs`, `skin-lcars`) plus
  CSS variables. Adding a skin is one CSS file (`skin-<name>.css`) and
  one picker entry: no layout change. `win95` = Windows 95 chrome
  (grey bevels, title bar, system font); `bbs` = ANSI box drawing in the
  VGA 16-colour palette, the game's font; `lcars` (HUD only) = a
  starship console: black ground, elbow frames, pill buttons, condensed
  capitals, CSS shapes only.
* Two pickers: **Layout** (Classic, HUD, Off) and **Skin**. The skin
  picker is hidden for `off`. Stored values from before are renamed on
  first load: `command`, `minimal`, `menu` and `buttons` → `classic`
  (keeping a skin saved for `minimal`), `window`→`hud`+`win95`; the
  layout `panel` (or `window`) → `hud`, keeping its saved skin, and the
  skin `windows` → `win95` in every layout.
* Every layout reaches the same items; no layout can run something
  another can't offer in its own context.
* Future: TWHELP-dialect slash-commands typed at the game's prompt,
  read in Classic's `key()` (helper.md, "Future: slash-commands").

## The View

`twmp/internal/assist/view.go` is the contract (its Go doc is the
reference); Views and Inputs travel as JSON in `assist:` frames.

| Field | What |
|-------|------|
| `ready` | items can run: no errand runs and the game waits at its command prompt, or at a port's quantity or offer question while the player trades by hand (then only Auto-haggle, F15, reports and settings are in the View), or at another prompt (planet, citadel, StarDock, computer, corp menu) where a script can start (then only scripts, reports and settings) |
| `open` | an item ID whose questions a front end puts at once: the one just picked from More scripts… (`morescripts`). In the Views after the pick until the next Input; a front end opens it once per pick |
| `sector`, `running {label, progress, stopping}` | where the ship is; the errand under way |
| `note`, `note_kind` | how the last errand ended; `note_kind` `done` (finished as asked; also an errand ended by the turn reserve, a setting changed, a report with nothing to list), `stopped` (the player pressed Stop) or `failed` (the game refused or an action was not ok, nothing reachable, the game exited, an answer not understood, the ship hurt, or the reserve reached before the errand did anything), so front ends needn't read its words. Absent with no note |
| `report {title, columns, rows, links}` | a read-only result. Without `columns` a row is a line of text; with them a row is its cells joined by a tab, so a table splits on `\t` and a text front end prints the row as it is. `links [{label, url}]` (an answer's sources) follow the rows, each opened in a new tab; absent with none |
| `settings {keep, haggle}` | always present; `haggle` is `best` or `quick` |
| `ship` | the player's own state from `status` events, for a sidebar (`swath-reference.md`): `sector`, `turns`, `credits`, `holds`, `holds_empty`, `cargo {fuel_ore, organics, equipment}`, `colonists`, `fighters`, `shields`, `alignment`, `experience`, `ship_type`; each omitted while unknown, the whole object until a status is seen. `cargo` is the status event's, never adjusted by trade events (1.03d's status comes ahead of the trade events it already counts) |
| `port` | the port in the ship's sector as the player knows it, for the port panel (F18): `sector`, `name`, `class`; `kind` (`StarDock`, `Special`) for a special port, which shows nothing more; else `trades` ("Buys fuel ore · Sells organics, equipment"), `products [{product, status, amount, percent}]` from the latest report there (absent before one), `seen` ("Seen just now", "Seen 2 hours ago", "Seen 3 days ago", "Not docked yet"). Omitted where there is no port |
| `sections [{id, title, items}]` | in order `here`, `pairs`, `planets`, `commands`, `reports`, `settings`; empty ones left out. Classic's bar draws only `here` (its `$` menu all); tests address sections by ID |

An **item** is `{id, key, label, detail, more, note, submit, anytime, asks, group, likely}`. `group` is its kind and `likely` says it follows from where the ship is (`assist/groups.go`; absent in reports and settings); the View's `groups [{id, title, likely}]` lists the kinds in order (`trade`, `move`, `fight`, `planet`, `gear`, `scripts`, `other`), for a front end that folds all but the likely ones. `note`, optional, is one line a front end shows with the item's questions while it puts them. `submit` is the word on the button that sends the answers ("Ask", "Write"; default Run). `anytime` marks an item that sends the game nothing (reports, settings, writing a script): it runs even when the View is not Ready. Its `id` is a stable
command name, the same in every View while what it names exists:
`explore`, `goto`, `path`, `ports`, `deadends`, `ssmpairs`, `tradepairs`, `hazards`, `forget`, `note`,
`haggle`, `stopat`, `again`, `pair:<a>:<b>`, `colonize:<sector>:<number>:<name>`,
`trade`, `tradeto:<sector>`, `autohaggle`, `buyscanner`, `movecol`,
`script:<id>`, `morescripts` (More scripts…: one ask, Script, whose
choices are the item IDs of the scripts that can start at this prompt
though it isn't their main one, labelled with their names; picking one
lists its item and sets `open`).
Its `asks` are its questions in order, each `{prompt, default,
choices, labels, search, more, ends}` (with `choices` the answer must be one of them;
`labels`, when given, are what to show for each choice, the answer
sent still the choice; `search`: the choices are only the nearest few
of many, and typed text is sent when nothing listed matches;
an answer in `ends` ends the questions: the front end asks no more and
runs the item with the answers so far, which the helper refuses,
saying why). An errand's last Ask is always "Keep turns". With no long
range scanner aboard, `explore` asks "No scanner. Go blind?" (Yes/No,
default No, `ends: ["No"]`) first (F16). `trade` doesn't ask Buy when
Nothing is the only answer.

**Terse text, long form on hover.** An item's `label` and `detail` are
an old BBS helper's: the label fits a bar button ("Pair ⇄ 3", "Trade
here", "Explore"), the detail says what it does or what is wrong
("Equipment / Fuel Ore", "→ 279 (1 hop) · no scanner", "3 low (18%)").
Neither restates the section ("from here" in From here) nor a setting
the player chose (haggle, stop %, keep turns). The long form is the
optional `more` (on items and asks): route and hops, the settings that
apply ("Stops when a port drops below 30%"), the nearest buyer, why it
can't run. Front ends show it as a tooltip or hover; textui ignores it.
Notes keep their numbers and lose filler ("Stopped: hit 3 mines in 5.",
"Not going to 3: avoided.").

An **Input** is `{run: <item id>, answers: [...]}` (one per Ask; missing
or empty answers take the defaults), `{stop: true}`, or `{typed:
true, keys: "…"}`, which the server sends with each frame of keys the
player types into the game (F15). A Run while not `ready` is ignored. Any Input (Stop
included) clears the Report; running an item clears the Note. Haggle,
forget and the reports answer at once (`ready` stays true); only Path
with no known route runs (one `plot`) before its report.

Menu flow with several asks: one question at a time, Enter takes each
default, Esc backs out with nothing sent. HUD: one inline form with a
field (or select, for `choices`) per ask. A long list (over 9 choices,
or `search`): the HUD puts a Find box above its select; the classic
menu filters the list by what is typed, shows the first 9 matches a
line each, the arrows move the pick and Enter takes it.

**Numbers in notes** have thousands separators ("Keep 9,218 turns;
9,218 left."). Sector numbers don't, as in the game.

## v1 features

Key column: fixed keys are reserved; list keys are assigned after them
and skip any reserved key (see C1).

### F1 Notebook

* **Player:** nothing to press. What the session shows (L2 `sector`,
  `port`, `status`, `course`, `done.path`, own `planet`, `avoids`) is
  kept, and is there on the next call.
* **Behaviour:** loaded by `Run` before the first View; saved when the
  stream ends, the context ends or the page goes (30 s grace). One JSON
  blob: the world's memory plus a `helper` object (settings, last
  colonize answers, universe size, learned turn costs, hazards: F13),
  so older notebooks still load. Again is per call, not kept.
* **Ends / Note:** none. Unreadable notebook: start afresh, log an
  error, play goes on.
* **Guardrail:** records only; chooses nothing.
* **Accept (core):** after a call that saw ports 2 and 3, a new `Run`
  with the saved blob offers pair 2⇄3 before any event; a corrupt blob
  yields an empty but working helper; save happens when ctx is
  cancelled mid-errand.
* **Accept (page, all layouts):** hang up, call again: the pair and
  ports are listed before moving (HUD, Classic's `$` menu); Classic's
  bar offers "Pair ⇄ N" at once when the ship starts at a
  pair port.

### F2 Explore

* **Player:** explore the nearest unexplored sectors, N of them.
* **Shows:** `here` item "Explore" (detail "→ 279 (1 hop)", the
  nearest unexplored, and " · no scanner" without one) when one is reachable over known warps;
  `commands` item `X` "Explore" always. Asks: Sectors (default 5),
  Keep turns (F8).
* **Steps:** one warp at a time along the helper's route (F13) to the
  nearest unseen sector → on arrival count it → repeat. Nearest by
  hops, ties by sector number; hazards are never targets.
* **Ends:** count reached "Explored N sectors."; none reachable
  "Nothing unexplored in reach. Explored N.";
  stop "Stopped after N sectors."; failure `failed(done)`; reserve
  (F8); hurt (F13).
* **Guardrail:** nearest, never "most promising".
* **Accept (core):** fake game 1-2-3-4 from 1, explore 2 → moves to 2
  then 3, Note "Explored 2 sectors."; with all seen the `here` item is
  absent; `blocked` ends with "Stopped: something stopped the ship in
  sector N."
* **Accept (page):** Classic `$`,`1`,Enter (or its bar button, then
  Enter) runs it; HUD button + Run.

### F3 Go to a sector

* **Player:** fly to a sector.
* **Shows:** `commands` `G` "Go to". Asks: Sector, Keep turns.
* **Steps:** one warp at a time along the helper's hazard-free route
  (F13); with no route known, one `plot{to}` first (no turns).
* **Ends:** "Arrived at N." / `failed(done)` / reserve / hurt. A hazard
  as the destination is refused: "Not going to 3: avoided." (or
  "…: hurt there before."); no route around the hazards: "No safe
  route to N."
* **Guardrail:** the player names the sector.
* **Accept (core):** goto 4 from 1 with no route known sends `plot
  {"to":4}`, then `move` 2, 3, 4, Note "Arrived at 4."; a non-number
  answer, 0 or above the universe size gives "Sector number?" and sends
  nothing; with a hazard at 2 on a ring, it goes
  round by 5 and 6.
* **Accept (page):** Classic (`$` menu) and HUD.

### F4 Path to a sector (display)

* **Player:** see the route to a sector without moving.
* **Shows:** `reports` `P` "Path to". Ask: Sector. Result in
  `Report`: "Path to 83: 1 > 2 > 7 > 83 (3 hops)", from known warps.
  When the notebook has no route, it runs one `plot{to}` (computer;
  costs no turns) and shows the game's course, learning its warps.
* **Ends / Note:** no route either way: "No route to N."
* **Guardrail:** facts only; it does not move.
* **Accept (core):** path 4 from 1 shows `1 > 2 > 3 > 4 (3 hops)` and
  sends nothing; a sector with no known route sends exactly one `plot`
  and shows the `course` path; no turns spent.
* **Accept (page):** command shows the report in the menu box until a
  key; HUD in its report pane until the next action.

### F5 Port pairs and pair trading

* **Player:** list the adjacent port pairs known; trade one back and
  forth for N rounds.
* **Shows:** `pairs` section ("Pairs"), up to 8, nearest first, each
  "A ⇄ B" with its products, "Equipment / Fuel Ore" (" · avoided" when
  a port is a hazard: listed as a fact, never run; " · no route"; hops
  and the stop % are in `more`). `here` offers "Pair ⇄ B", B the other
  end, **only when the ship is at one of the pair's ports**: every pair
  that port is in, by hops of the other end, then its sector. Asks:
  Rounds (default 10), Stop at % (F17), Keep turns.
* **Steps:** at a pair port and not just traded: `trade{sell: what
  this port buys: "all", buy: {carry: "max"}, haggle: setting}`;
  then the other port, a warp at a time; a round = a sale at the far
  port. Away from the pair: the nearer port first. The last sale buys
  nothing, so no load is left aboard. With a load aboard, nothing to
  sell here and no hold free, it sails to the other port first; a sale
  there counts as a round. A load is bought only with turns for the
  trade, the sail and the sale above the reserve; otherwise the dock
  sells only and the errand ends there.
* **Ends:** "Done. N of N rounds, +X cr." (", +N exp" when the ports
  paid experience); "Stopped. …"; "Stopped: the port in S traded
  nothing. …"; `failed(done)` + summary (`refused`, `credits`,
  `blocked`, `no_turns`); reserve; hurt.
* **Guardrail:** listed by hops, never by profit; the player picks the
  pair and the rounds.
* **Accept (core):** at 2, the `here` item is pair 2⇄3; at 1 it is not
  (only the `pairs` entry); 2 rounds from 2 trades at 2, 3, 2, 3 and
  ends "Done. 2 of 2 rounds"; a port that stops buying ends with
  "traded nothing"; a port in three pairs offers all three.
* **Accept (page):** pair runs from each layout's control; Classic's
  bar shows it only at 2 or 3.

### F6 Again

* **Player:** repeat the last errand with the same answers.
* **Shows:** `here` item naming the action and answers: "Again: Explore
  5 sectors", "Again: Pair 3 ⇄ 2, 10 rounds", "Again: Go to 83",
  "Again: Colonize Home, 3 trips", once an errand has run this call.
  No asks. Left out when it would repeat an item already in `here`,
  go where the ship already is, or run a pair with a hazard; a Go to
  refused before its first warp ("No safe route to N.") leaves no
  Again.
* **Accept (core):** after explore 2, Again runs explore 2; a pair no
  longer known gives "A and B are no longer a pair you know."
* **Accept (page):** visible in all three layouts.

### F7 Stop

* **Player:** stop the errand; the game comes back at its command
  prompt.
* **Shows:** while running: Esc in every layout; HUD and Classic's bar a
  "Stop (Esc)" button, which turns "Stopping…" (disabled). Status:
  "<label>: <progress>. Press Esc to stop." then "… Stopping after this
  step."
* **Behaviour:** no `abort`: the action under way ends, nothing more is
  sent. Note is the errand's "Stopped…" text, `note_kind` `stopped`.
* **Accept (core):** Stop during a move: the move's `done` arrives, no
  further `do` is sent, View is Ready at the command prompt.
* **Accept (page):** Esc and the button each stop; keys typed while
  running never reach the game.

### F8 Turn reserve

* **Player:** every turn-spending errand (F2, F3, F5, F10) asks "Keep
  turns" (default: the last value, first time 0) and stops before
  dipping below it.
* **Behaviour:** before each step, estimate its cost: a warp = turns
  per warp (learned from `status.turns` drops on one-hop moves; until
  learned, 1), `trade` and `land` = largest drop seen for that action,
  else 1. If `turns − cost < keep`: end. Progress shows "keeping N
  turns".
* **Ends / Note:** "Stopped: keep N turns, M left." plus the
  errand's summary (`done`); reached before the errand did anything:
  "Keep 50 turns; 40 left." (`failed`).
* **Guardrail:** the player sets the number.
* **Accept (core):** turns 12, keep 10, pair trade: stops before the
  step that would cross 10, never sends it; keep 0 runs to `no_turns`
  with "Stopped: you're out of turns."; the answer is remembered in the
  notebook.
* **Accept (page):** asked in Classic and HUD (the remembered
  value is the default).

### F9 Better haggle

* **Player:** a setting, `settings` item `H` "Haggle: best / quick"
  (Ask with choices `best`, `quick`; default best). Pair trading and
  trade at this port (F14) use it; Auto-haggle (F15) always bids best.
* **Behaviour:** the `best` setting sends `do trade` haggle mode
  `"exact"` (`docs/events.md`, `internal/events/tw103d/haggle_model.go`;
  additive, schema `v` unchanged). It is Elder Prophet's "Perfect
  Haggle" (Mombot `ephaggle.ts`, written for 2002 v3) fitted to 1.03d,
  whose port formula, read from TW2002.OVR, is the same shape: each
  offer is the port's hidden price X times 1 + (m ± 3)/1000, m a number
  the port keeps per product; a refused bid moves X 30% toward it, and
  breaks off only past X(1 - m/(250n)) for bid n. So it keeps every m
  and X the offers allow, bids each round at that edge (dragging X down
  the most it can safely), and at the final offer bids the most X can
  still be. What a haggle shows of a port's m is kept for the session
  (the player's own haggles too), so the next visit opens harder. In
  the real game (500 trade actions, 40 holds) buys came 12.9% under
  the port's first price and sales 18.0% over, none lost, 2 experience
  nearly every time; the engine's stepwise mode, `"good"` (called
  `"best"` until exact beat it; open 10%, re-bid 80/60/45% back, one bid
  past the final offer) got 4.9% and 5.1%. When the offers fit no m and
  X, it bids as `"good"`. 1.03d keeps the break-off edge in a 16-bit
  Integer, so a sale whose edge reaches 32,768 (250 holds of equipment)
  breaks off at any bid it refuses; exact then bids only what the
  port's least possible X takes, and a trade the port broke off docks
  again once at the port's price. `quick` = `"none"`. When the game
  refuses `"exact"` (an `error` naming the haggle, on a build without
  it), the pair trade goes on with `"auto"`, and so do the call's later
  pair trades; the setting stays `best`. A script's `trade(haggle="best")`
  sends `"exact"` too; `trade(haggle="good")` sends the stepwise
  `"good"`.
* **Ends:** as F5. 1.03d pays 1 or 2 experience for a close bid; the
  Note adds it ("+2 exp") when `trade.done.experience` reported any.
* **Guardrail:** haggles the trade the player chose; picks nothing.
* **Accept (core, 1.03d decoder):** from captured testdata, `best`
  never pays more (buy) or receives less (sell) than `auto` on the same
  port state, and reports `experience` when the game awards it.
  `exact`: `TestReplayTradeExact` (`103d_trade_exact.jsonl`, every bid
  as typed in the real game, each trade at least 9% better than the
  first price, second visits bidding from the m learnt) and
  `TestExactHaggleSim` (ports simulated by the decoded rules: never
  broken off, twice `good`'s gain, more once the port is learnt).
  **Accept (core, helper):** pair trade sends `haggle: "exact"` or
  `"none"` per the setting; the setting survives a new call.
* **Accept (page):** setting changeable in command and HUD; shown in
  HUD's status bar.

### Move colonists

* **Player:** move colonists from one of their planets to another, a
  load a trip, each to the same production it worked on the source.
* **Shows:** `planets` section, item `movecol` "Move colonists" (no
  key; detail the planets known) at the command prompt once two or more
  planets are known. Asks: From and To (planet picks, nearest first, a
  Find box past 30), Most trips (default 10, remembered), Keep turns.
  The same planet for both is refused before anything is sent. Landed
  on a planet, it is offered through More scripts… (its `runs_from`
  is `["command", "planet"]`): landed on the source, the first load is
  taken there; landed anywhere else it lifts off first (`to_command()`).
* **Steps per trip** (`bundled/move_colonists.star`): to the source's
  sector (no warps when already there) → `land{planet: N}` →
  `planet{take: {colonists: {group: "max"}}}`, the largest group first,
  until the holds are full → `liftoff` → to the target → `land` →
  `planet{leave: {colonists: {group: n}}}` per group → `liftoff`.
  Colonists already aboard go to the target first.
* **Ends:** "Moved N colonists from A to B in T trips; A is empty.",
  or after the trips asked; target full: failed, "B is full: N
  colonists still aboard."; a failed landing or liftoff: failed, with
  the game's reason.

### F10 Auto-colonize

* **Player:** ferry colonists from Terra (sector 1) to a planet they
  own, N trips, into the production group they choose.
* **Shows:** `planets` section: each planet the notebook knows the
  player owns (own `planet` events only), "Colonize <name> (S)",
  detail hops to Terra and to it. `here` item "Colonize <name>" when at
  sector 1 or at that planet's sector. Asks: Trips (default 3), Work
  on (choices `Fuel Ore`, `Organics`, `Equipment`, default last used),
  Keep turns.
* **Steps per trip:** to 1 (a warp at a time) → `land` (Terra's menu)
  → `planet{take: {colonists: "max"}}` (lifts off) → to S → `land
  {planet: N}` → `planet{leave: {colonists: {group: "all"}}}` →
  `liftoff`.
* **Ends:** "Done. N trips, C colonists to <name>."; holds full of
  other cargo before Terra: "Stopped: no empty holds for colonists."
  (it never jettisons or sells cargo); `no_planet`/landing `blocked`:
  `failed(done)`; planet no longer the player's: "<name> is no longer
  yours."; stop; reserve; hurt.
* **Guardrail:** player picks planet, trips, group.
* **Accept (core):** fake game grows Terra at 1 and an owned planet at
  4: 1 trip moves to 1, lands, takes, moves to 4, lands 1, leaves
  {colonists:{organics:"all"}}, lifts off; a planet owned by another
  trader is never listed; stop mid-trip ends at a command prompt (stop
  is checked only where the ship is at the command prompt, i.e. after
  `planet take` on Terra and after `liftoff`).
* **Accept (page):** both questions in Classic and HUD (the
  remembered answers are the defaults).

### F11 Dead ends, tunnels and one-way warps

* **Player:** a report of hideouts the known map shows, for a planet
  base.
* **Shows:** `reports` `D` "Dead ends". Columns Kind, Sector,
  Detail, Depth, Hops, Known; rows deepest first, then nearest: dead
  end (a sector whose known warps are one way back; depth its tunnel's
  length, 1 without one), tunnel (a chain of 2-warp sectors ending in a
  dead end: entry and length), bubble (`world.Bubbles`, a pocket of up
  to 8 sectors behind one entrance that isn't a line: the entrance, its
  sectors; depth the farthest from the entrance), one-way warp (A→B
  where B's warps are known and lack A; no depth, last).
  Each row says "from what you've seen" confidence (share of the
  neighbours' warps known; reuse `world.Bubbles`).
* **Ends / Note:** none known: "No dead ends known."
* **Guardrail:** facts sorted by hops; no "best base" pick.
* **Accept (core):** fake 1-2-3-4: 1 and 4 are dead ends; adding 2→5
  with 5's warps lacking 2 lists one-way 2→5; unseen sectors never
  appear; nothing sent.
* **Accept (page):** Classic (`$` menu) and HUD.

### F12 Ports you know

* **Player:** list the ports seen, with class and what each buys and
  sells.
* **Shows:** `reports` `R` "Ports". Columns: sector, name,
  class, B/S per product (from `sector.port.trade`), last amounts and
  % when a `port` event was seen, `Seen` (the day of the last port
  report; a docking report without a sector is the ship's sector's),
  hops. Sorted by hops. Ports in sectors never displayed are absent.
* **Guardrail:** no "good port" marks.
* **Accept (core):** after visiting 2 and 3 the report lists both, 2
  "SBB" class 1, 1 hop from 1; nothing sent; the report survives a new
  call via F1.
* **Accept (page):** Classic shows a scrolling list in the `$` box;
  HUD a table.

### F13 Hazards and harm (added while building)

* **Player:** the helper keeps the ship out of sectors that hurt it.
* **Marks a hazard:** a sector where the ship was hurt (`mine_hit`,
  `attacked`, `quasar_blast` notices), destroyed (`ship_destroyed`), or
  that the game avoids (a move declined `avoided`, or the `avoids`
  list). A notice that names no sector marks the sector the errand's
  move was entering, not where the escape pod ended up. Kept in the
  notebook until the player forgets one: the helper never does.
* **Routes:** every errand (explore, go to, pair legs, colonize trips)
  moves one warp at a time along the helper's own route around hazards
  and sectors seen holding others' mines or fighters, never by the
  game's autopilot to a far sector: the game doesn't add a sector where
  mines destroyed the ship to its avoid list, and in QA an autopilot
  course flew the escape pod back into those mines. No route known: one
  `plot` (no turns) first; none around the hazards: `failed`, "No safe
  route to N."
* **Never confirms the avoid warning:** a move into a sector the game
  avoids is declined (`move` done `avoided`): "Stopped: sector N is
  marked to be avoided."
* **Hurt on the way:** a move into mines, attacking fighters or a
  quasar cannon succeeds in 1.03d with only a notice. Any errand then
  stops at the next command prompt, `failed`: "Stopped: fighters
  in 2, lost 328 fighters."
* **Destroyed:** the errand ends `failed`, "Ship destroyed in
  N." (also when the game then exits); `ship` shows the escape
  pod. No errand runs for the rest of the call ("Ship destroyed:
  helper off till your next call."); reports and
  settings still work.
* **Shows:** `reports` `Z` "Hazards" (ID `hazards`): columns Sector,
  Why (`ship destroyed`, `mines`, `fighters`, `quasar cannon`,
  `avoided by the game`; "mines, fighters" when one move met both, in
  the order met, so it agrees with the note, which names the first),
  Since. Ports that busted the player follow, Why `busted (SSM skips
  it)`, Since the game day of the bust: Sell-steal-move keeps out of
  them, routes don't. `settings` `U` "Forget hazard" (ID `forget`, Ask
  "Sector") also clears a bust, for one that no longer counts (a corp
  mate's, say).
* **Busted ports:** 1.03d's port keeps the one trader it last caught
  (`Robber`, the port record): a steal or rob there by that trader
  busts them outright ("caught stealing here before"), and docking to
  trade busts them one time in four. A successful steal records
  nothing: four steals in a row at one port went through (real game,
  December 2026). The port forgets when it catches someone else, or at
  the 14-day maintenance (README.103). So a script's `steal` or `rob`
  at a port that busted the player is refused, nothing sent (`.reason`
  `busted`, "Busted at 16 before: a sure bust."), and arriving there by
  hand, or starting a call there, notes "Sector 16: busted here, a
  steal or rob is a sure bust" (`busted_test.go`). The helper learns
  busts from `busted` notices only, the player's own events; it never
  reads the port record.
* **Last steal:** the helper keeps the sector of the player's own last
  steal or rob, whatever came of it (`stole`, `robbed`, `rob_failed`
  and `busted` notices), in the notebook (`last_steal`), in every game.
  A game with the `last-steal` backport (2.0's memory, `fixes.LastSteal`;
  `assist.Options.LastSteal` from the universe's fixes) busts a steal or
  rob there again before thieving anywhere else, until the call ends.
  There, this call only, a script's `steal` or `rob` at that sector is
  refused unsent (`.reason` `busted`, "Stole at 16 last: a sure bust."),
  and arriving there notes "Sector 16: stole here last, a steal or rob
  is a sure bust". Scripts read it with `last_steal()` and a port's
  `.last_steal` (`last_steal_test.go`).
* **Accept (core):** `hazard_test.go`: never back to where the ship
  died; a hurt sector is avoided; go to detours a hazard on a ring; an
  avoided sector is declined and marked.

### F14 Trade at this port (added after v1)

* **Player:** "the context-sensitive menu is missing basic port
  trading": trade at the port the ship is at, in one go.
* **Shows:** `here` items, after the pair trades (so a pair keeps key
  1), at every trading port (class 1-8, from the notebook's sector
  display; QA D1, D5, D6):
  * `trade` "Trade here", detail what it does ("sell Equipment, buy
    Fuel Ore"; `more` says why that load). Asks: Buy (choices:
    the products the port sells, and `Nothing`; default what the
    nearest known pair partner buys from this port, else the dearest
    product it sells: Equipment, Organics, Fuel Ore), Keep turns. Only
    products the credits buy a unit of are offered: at the price the
    port last asked for one (its first offer this call), else at what a
    unit costs by its last report, else the cheapest a unit goes for;
    never less the haggle, as the game sizes the most you can buy at
    its asking price (QA D9; QA engine 2: 6 credits, Fuel Ore asked at
    7, docked, offered 0, a turn gone). Cargo the port
    won't take adds " · 412 buys, 3 hops".
  * When it can do nothing, it stays, asks nothing, and its detail
    says why, tersely (`more` in full): "holds full: Equipment not
    bought; 412 buys, 3 hops", "nothing to sell", "holds full:
    colonists", "6 cr: can't buy"; in a hazard "hazard". Running
    it notes "Nothing to trade: <why>." and sends nothing: no
    dock, no turn. (No jettison item: dumping cargo is the player's
    call, and the nearest buyer is the useful pointer.)
  * `tradeto:<n>` "Trade → N", for the nearest known pair
    this port is in only (more would crowd `here`; the rest are a pair
    trade away), when the pair carries something from here: bought
    here, or already aboard with nothing to do here (holds full of
    it: it sails first, sells at N and trades there). Detail "Fuel
    Ore → 3", plus " · 3 low (25%)" when a port of the pair is under
    the stop % (F17). Ask: Keep turns.
* **Steps:** `trade{sell: every product aboard the port buys: "all",
  buy: {product: "max"}, haggle: setting}` (no buy with the holds full
  and nothing sold). `tradeto` then sails to N a warp at a time on the
  helper's route (F13) and trades there the same way, with the default
  Buy at N. A trip buys a load only with turns for the trade, the sail
  and the sale above the reserve; otherwise it sells here and ends.
* **Ends:** "Sold 30 Equipment for 1,234; bought 30 Fuel Ore for 456."
  (", +2 exp" when the port paid any); a trip "At 2: bought …. At 3:
  sold …; bought …."; "N traded nothing." (`failed`);
  `failed(done)` + what it traded; reserve (F8); hurt (F13). Again
  (F6) never repeats a trade: the items are right there.
* **Guardrail:** the default Buy follows the map (what next door buys)
  or the product's standing, never a price forecast; the player can
  pick another, or Nothing.
* **Accept (core):** `trade_test.go`: not at Sol; at 2 it buys Fuel
  Ore (what 3 buys) and notes it; absent with full holds of what the
  port doesn't buy; "Nothing" sells only; a product the port doesn't
  sell is refused with nothing sent; the trip trades at 2, moves to 3
  and trades there; in a hazard it says so; the reserve holds the trade
  back, and the trip sells only. `trade_plan_test.go`: full holds the
  port won't buy, class 8 empty, class 7 full, 6 credits: shown with
  the reason, nothing sent; unaffordable buys never offered or docked.

### F15 Auto-haggle (added after v1)

* **Player:** docked and trading by hand (`P`, `T`), at the port's
  "How many holds…" or "Your offer […]" question: one click finishes
  that product's trade with the best (`exact`) haggle.
* **Shows:** while the last turn was the port's quantity or offer
  question (`port_haggle` prompt and a `trade` event `quantity` or
  `offer`) and no errand runs, the View is `ready` with `here` holding
  only `autohaggle` "Auto-haggle", key 1, detail "buy 20 Fuel Ore" or
  "sell 20 Fuel Ore, offers 1,234"; reports and settings stay; pairs,
  planets and commands are left out (they start at the command prompt,
  and are refused mid-trade: "Finish trading first."). A turn at
  the same prompt with no question in it (the player typing an answer)
  withdraws it: it never types into a half answer.
* **Steps:** one `haggle{haggle: "exact"}` (`docs/events.md`; `"auto"`
  on a build that refuses `"exact"`, as F9): it answers the quantity
  with the game's suggestion, then bids by the `exact` model (F9). The
  session followed the player's own offers and counters before the
  click, so it bids on from them; a haggle it did not see from the
  first offer bids as `good`, taking a counter the player already made
  as its opening bid. It types
  nothing for the next product: that question, or the command prompt,
  is the player's again, and the item comes back at the next question.
* **Ends:** "Bought 20 Fuel Ore for 400." (", +1 exp"); "The port isn't
  asking anything now." (`wrong_prompt`); `failed(done)`.
* **Guardrail:** sends only the keys of the trade the player started
  and clicked for, never into a part typed answer (QA D3): the server
  sends `Input.typed` with each frame of the player's keys, so the
  first key withdraws the item at once (the stream holds an echo turn
  back up to `events.EchoTimeout`); a turn whose prompt line runs on
  past the question ("…[20]? 4") keeps it withdrawn, and erasing the
  answer brings it back: at once, by the keys (`Input.keys`, backspace
  or DEL), without waiting for the echo turn. Clicking it meanwhile notes "Finish your
  answer (Enter) or erase it first."; the haggle action refuses too (`wrong_prompt`).
* **Mid-answer** (QA D2): at the port's prompt with no question to
  answer, the View holds only reports and settings, no errands or
  commands. The same at the command prompt with anything typed and
  not sent (QA engine 2: "5" typed, then Explore sent "5M"): the
  helper tracks the line from `Input.keys` (unknown keys count as
  something typed) and each turn's prompt line (`events.PartAnswer`),
  withdraws the errands at the first key and gives them back once it
  is erased; one run anyway notes "Finish your answer (Enter) or erase
  it first." and sends nothing, and Path won't plot.
* **Part answers** (QA D4): the 1.03d decoder settles nothing on a
  turn of the player's half-typed answer (one who pauses gets the echo
  cut as a turn of its own): the answer is put together at Enter, so a
  pause no longer records a "sale" at the digits so far nor drops the
  quantity from the port's next offer, and haggle reports the sale.
* **Accept (events):** `tw103d/act_haggle_test.go` replays the action
  against real captures: `103d_trade_best.jsonl` and
  `103d_trade_exact.jsonl` (from the quantity, the first offer, after
  a counter) and `103d_haggle*.jsonl` (a player
  docked, answered and countered by hand, then the action finished).
  **Accept (core):** `trade_test.go` `TestAutoHaggle*`.
* **Accept (page):** the item shows at the port's questions in every
  layout (command: `$` at the question opens the menu with it).

### F16 Scanning ahead (added after v1)

* **Player:** "does auto explore run a density scanner? Otherwise it is
  way too reckless." Every errand that warps (Explore, Go to, Trade
  here then at N, pair legs, colonize routes) looks before it leaps.
* **Density scanner (or holo):** before each warp, one `scan{kind:
  density}` from the sector the ship is in, once per arrival (1.03d
  charges no turn for it: TW2002.OVR prints "One turn deducted" only
  for the holo). The errand is then asked again with what the scan
  showed, so routes go around any neighbour it suspects.
* **Suspected:** a neighbour whose density what is known of it cannot
  explain: known port 100, each known planet 500, own fighters 5 each;
  beyond that one unseen port and **at most two unseen planets**, and
  never more planets than the game allows a sector (its V listing's
  "Planets per sector", kept in the notebook; 5 until shown). More
  would explain almost any density near a multiple of 500 (QA: 8,601
  read as a port and 17 planets was 25 mines and 1,500 Ferrengi
  fighters, and the ship lost 1,672 fighters): a sector heavy with
  planets nobody has seen is rare, and being wrong costs the ship. A
  residue under 5 (a beacon reads 1) is ignored; a nav hazard or anomaly (versions that show them; 1.03d's
  table has neither) is always suspect. FedSpace (1-10, the StarDock,
  "The Federation", a FedSpace beacon) is never suspect. Suspects last
  the game day, are kept in the notebook, are hazards to routes and
  Explore's choice, and show in the Hazards report as "suspected:
  density 65, 0 expected" (or "holo scan: 13 fighters"); Forget clears
  them. Note and progress: "Skipped 109: density 65, 0 expected."; Explore's
  note counts them ("Explored 4 sectors, skipped 2 suspect.").
* **Holo, only when needed:** chosen over a setting so no turn is
  spent unless the errand would otherwise stop. With a holo scanner, a
  holo scan (1 turn, counted against Keep turns) is made only when the
  errand finds no other way and the sector it needs (the only way on,
  or where it is going) is suspected: from afar it goes the safe way to
  next door first (QA: Go to a suspected 693, 9 hops off, was refused).
  Others' fighters, mines or a Ferrengi keep it a hazard ("Holo 109 (1
  turn): 13 fighters."); anything else clears it for the call ("Holo
  109 (1 turn): clear (density 65, 0 expected).", replacing the
  "Skipped" line) and the errand goes on. The holo's "Mined Sector: avoid?" is answered yes by
  the action.
* **No scanner:** Explore's detail ends "no scanner"
  and it asks "No scanner. Go blind?" (default No); No refuses
  with a pointer to the 2,000-credit density scanner. Other errands go
  over known space and are unchanged. At the StarDock with gear known
  and no scanner, `buyscanner` "Buy scanner" (detail "density, 2,000 cr") sends `buy
  {items: {density_scanner: 1}}`.
* **Gear unknown** (a status without gear, as 1.03d's first after
  login): the helper claims nothing. Explore neither warns nor asks;
  every errand tries the density scan before its first warp. If it
  works, there is a scanner. If it is refused, there is none: Explore
  stops with the "No scanner: answer Yes to go blind. …" note unless it was told to go
  blind, and from then on it warns and asks. Other errands go on over
  known space.
* **Scan refused** (gear said a scanner was aboard): the errand stops before warping ("Stopped: scan
  refused (…)."), and from then on the helper treats
  the ship as having none.
* **Masses, measured on 1.03d** (dist/explore-scan): empty 0, beacon 1,
  port 100, planet 500, a ship 40, a fighter 5 (13 fighters read 65).
* **Accept (core):** `scan_test.go`: scans before every warp at no
  turn; a dense neighbour skipped, noted, reported and kept; a port and
  planet explained; holo only when it is the only way (fighters stop,
  a lone ship clears); no scanner asks; a refused scan stops; pair legs
  scan without docking twice; the scanner on sale at the StarDock.
  **Accept (e2e):** a real 1.03d run with planted fighters (density
  65 skipped; one holo showed 13 fighters).

### F17 Stop at % (added after v1)

* **Player:** "the port trading algo should stop when the ports are
  empty or ideally at a configurable %".
* **Watches:** each port's amount and percent of its most, as the
  player was shown them: the docking report (`port` event), less what
  the trades since took (`trade` events), regrown at the game's rate
  (the `port_regen` setting, 5% a day for at most 10 days in stock
  1.03d; `world.Stock`). A port never shown is not held against a pair.
* **Stops:** Pair trade, before each dock at a port of the pair, when
  the port selling the product or the one buying it has less than a
  full load (holds less colonists) or is under the percent: that dock
  sells what is aboard and buys nothing, so no cargo is stranded, and
  the errand ends: "Stopped: 3 Equipment at 18% (< 30%). 24 of 50
  rounds, +12,345 cr." (`done`); "Stopped: 3 Equipment: 10, under a
  load (20).". The load back is skipped, not a reason to
  stop, while its ports are low; the sale at home then ends a round.
  Trade here, then at N buys no load when either port is low.
* **Doesn't start** when a port is already low: "Not started: 3
  Equipment at 18% (< 30%); regrows 5%/day, retry in ~3 days." (the
  game's rate; "ports here never regrow" at 0%). Nothing is sent.
* **Shows:** setting `stopat` "Stop at: 30%" (key C, ask "Stop at %",
  0-100, kept in the notebook as `stop_at`, in
  `View.settings.stop_at`). Pair items ask it second (Rounds, Stop at
  %, Keep turns; default the setting); their detail ends " · 3 low
  (18%)" for a drained port, and their `more` says "Stops when a port
  drops below 30%".
* **Default 30%,** not 20: the measured 1.03d prices (world/market.go)
  make an Equipment pair's margin about 15+0.41s+0.37b credits a unit
  (s, b the ports' percents): 93 full, 38 at 30/30 (40%), 30 at 20/20
  (32%); 30% is also what the rivals leave ports at (knobs.PortFloor),
  so stock regrowth (5%/day) refills them in days, not a week.
* **Accept (core):** `stock_test.go`: stops at the percent, stops at
  less than a load, sells the load back before stopping, refuses to
  start when low (and the pair says so), Trade here then at N refuses
  when low, the setting persists and is the pair's default.

### F18 Port here (added on main beside F14–F17)

* **Player:** beside the terminal, what they know of the port in the
  sector they're in, and how old it is.
* **Shows:** View `port`, drawn by the page's port panel (`portpanel.js`)
  beside the terminal in Classic, and in the HUD as a Port group under
  Ship in the stats column (B/S and % a product, the amounts on hover);
  hidden in `off`: name, class, the pattern in words, each
  product's status, amount and % from the latest report there (docking
  or the computer's report), and its age. Ages go by days from the
  report's day (the world's `ReportDate`), within today by the wall
  clock (the notebook's `port_seen`, when the report was shown):
  "Seen just now" (under 2 minutes), "Seen 25 minutes ago",
  "Seen 2 hours ago", "Seen yesterday", "Seen 3 days ago". Never
  reported: the pattern and "Not docked yet". Special ports (class 0,
  class 9: the StarDock) show name and type only. No port: the panel
  says "No port", dimmed.
* **Guardrail:** facts only, no "good port" marks; only what the
  player's own session showed.
* **Accept (core):** `port_test.go` over a real session's stream:
  docked at Amber shows its report "Seen just now"; the next call shows
  it before docking; Thornastor "Not docked yet"; the StarDock its
  type; a sector without a port none.
* **Accept (page):** the play page has the panel's container; moving
  updates it at each turn's end.

### F19 SSM pairs (added after v1)

* **Player:** where to sell-steal-move equipment, before going evil or
  between runs of the Sell-steal-move errand.
* **Shows:** `reports` `T` "SSM pairs". Columns: pair ("12 ⇄ 13"),
  the ports' names, each one's equipment % from its latest report
  ("?" before one), a note, hops to the nearer end. A pair is two
  known ports a warp apart both ways that both buy equipment. The note
  says "busted at 12" for a port that busted the player, "12 a hazard"
  for one the helper keeps out of and "12 in FedSpace" for one there;
  such pairs are listed, not hidden. The Sell-steal-move errand works
  these same pairs (one finder), less those with such a note: it sells
  and steals at one port, warps to the other, and back; a port that
  won't buy (after one try at the port's price) or be stolen from
  drops its pair for the next nearest; with none it stops and says so,
  never going to a port outside a pair. At a port with no pair to work
  its item reads "no SSM pair known". It starts at the pair's nearer
  port (here, if here is in it) unless that is where the player last
  stole or robbed (F13): then at the other, fix on or off.
* **Sell-steal:** in a game without the `last-steal` backport, `here`
  "Sell-steal" (ID `sellsteal`, no key; offered where Sell-steal-move
  is) works one port: sell equipment (exact haggle, once more at the
  port's price) and steal it back the safe size, for Rounds (2 turns
  each; Safe holds shared with SSM). The port is the nearest that buys
  equipment, not busted, in FedSpace or a hazard
  (`sell_steal_ports()`); away from it, Go to first. A port that won't
  buy or be stolen from: the next nearest; none left: it stops and says
  so. A bust stops it. Detail "16 · 118 holds a steal", "→ 379 · …"
  when it must go there, "no port known" with none. Stock 1.03d lets
  this run all day (a successful steal is not remembered, and the port's
  buying amount comes back with the steal).
* **Ends / Note:** none known: "No SSM pairs known."
* **Guardrail:** facts sorted by hops; no "best pair" pick; only ports
  and warps the player's session showed.
* **Accept (core):** fake 2 (SBB) and 3 (BSB), a warp apart: one row,
  both in FedSpace; nothing sent.

### F20 Sector notes (added after v1)

* **Player:** marks sectors in their own words ("Ferrengal", "avoid:
  Pete's mines") and sees the mark again where it matters.
* **Shows:** `settings` `N` "Note sector", asking the sector (default:
  here) and the note; its More lists the notes, nearest first (12, then
  "and N more"). A blank note removes one. Notes are kept in the
  notebook (`sector_notes`) for good.
* **Where they show:** on arriving by hand ("Sector 4: Ferrengal"), or
  at the end of the errand that arrived; the Ports report's Note
  column; the Dead ends report's Detail; the SSM pairs report's note.
* **Avoid:** a note starting "avoid" (any case) is a hazard: routes keep
  out, Hazards lists it ("your note: ..."), and Forget hazard drops it
  with the note.
* **Ends / Note:** "Noted 4: Ferrengal", "Removed the note on 4.",
  "No note on 4 to remove.", "Sector? A sector number."
* **Accept (core):** `TestSectorNotes` (Ports column, avoid as hazard,
  forget, remove; nothing sent), `TestSectorNoteOnArrival` (Go to's
  last note ends with the sector's note).

### F21 Trading pairs (added after v1)

* **Player:** "we have a ports report but I want to know where to pair
  trade": every two-way pair known, not just the 8 the Pairs section
  lists.
* **Shows:** `reports` "Trading pairs", item `tradepairs`, with **no
  key** (picked by click; keys are moving to starred items only).
  Columns: pair ("12 ⇄ 13": buy the first product at 12, sell it at
  13, carry the second back); trades, the combination in that order
  ("Equipment ⇄ Organics"); stock, each way's seller % → buyer % from
  the latest reports ("?" before one); units, what the pair can trade
  now (each way the fewer of the seller's units on hand and the
  buyer's units wanted, then the fewer of the two ways; "?" while any
  amount is unknown); hops to the nearer end ("?" with no route); a
  note: "busted at 12" (and the day, as SSM pairs says it), "avoided"
  (a hazard), "12 low (8%)" (below Stop at %, as the Pairs item says
  it), "12 in FedSpace", and the player's own note ("12: Ferrengal").
* **Only two-way pairs:** one-way pairs, and pairs whose warp back
  isn't known (seen by holo scan), are left out. A busted port's pair
  is listed and noted, not hidden or demoted (`world.BustedPairs`; the
  bots' `Pairs` still drops them).
* **Order:** what it trades, at its best combination: equipment ⇄
  organics, then equipment ⇄ fuel ore, then the rest (organics ⇄ fuel
  ore); then hops to the nearer end, unknown routes last; then units,
  most first, unknown last. The player chose this order; it ranks by
  goods and stock, never by a profit figure (C9: the helper has none).
* **Ends / Note:** none known: "No trading pairs known."
* **Guardrail:** facts only; only ports and warps the player's session
  showed (C5).
* **Accept (core):** `TestTradingPairs`: three equipment ⇄ organics
  pairs (the one with 300 units known before the one unknown at the
  same hops, then the one 2 hops off with a sector note), then 3 ⇄ 2
  (equipment ⇄ fuel ore, busted at 2), then organics ⇄ fuel ore; the
  one-way 3 → 4 left out; nothing sent.

## Cross-cutting rules (all features)

* **C1 Keys unique per View.** Fixed: `1`–`9` (`here`), `G X P R D T H C
  Z U M E Y Q S B N` (`C` is "Stop at %", F17; `T` SSM pairs, F19; `N`
  Note sector, F20); list keys are the letters left (`A F I J K L O V
  W`), pairs first, then planets. An item may have no key (Trading
  pairs, F21): it is picked by click, and front ends show no key,
  "Alt+" or "<>" for it. Input sends the item ID, not the key.
  Test: 8 pairs + 1 planet, all non-empty keys distinct,
  case-insensitive; keyless items allowed.
* **C2 Command prompt only.** `Ready` only at `prompt.kind == command`
  with no errand, or at a port's question for Auto-haggle alone (F15);
  `Run` otherwise is ignored; every `do` has `elsewhere: fail`.
* **C3 Keys while running.** The page swallows every key except Esc
  (stop after the action under way), in every layout.
* **C4 Notebook per call.** Saved at the end of each call, restored on
  the next (F1).
* **C5 Fog of war.** Core reads only L2 events of the player's own
  session; no data files, no other players' records; reports show only
  what was displayed or plotted.
* **C6 Turns.** Errands spend the player's turns; no free actions
  beyond what the game makes free (computer reports, plots).
* **C7 One helper per call.** A call runs either the period helper
  (Trade Wars Helper's PC) or Kelvin Helper, never both: no `assist:`
  frames when the session is a helper PC.
* **C8 Creator's choice. Implemented as two booleans,** not the
  `helpers_allowed` list first specified: `allow_assist` (Kelvin
  Helper; migration `00019_kelvin_helper.sql`, existing games keep it
  on) beside the existing `allow_helpers` (period helpers, Trade Wars
  Helper 8.8). Two switches on the new-game form and the game's
  settings, both on by default, changeable any time. Kelvin Helper
  isn't a "play through" choice, so it needs no entry in the player's
  picker: it runs on every direct call the game allows it on. A player
  who hasn't chosen gets Kelvin Helper when allowed, else the first
  period helper (`helpers.Chosen`). Test: with `allow_assist` off no
  notebook and no `assist:` frames; through a period helper no
  built-in frames.
* **C9 Guardrail.** No item, label or sort says "recommended" or ranks
  by profit; "best" appears only as the haggle mode's name. Lists sort
  by hops, then sector number.

## Later

* Medium (research): explore by density scan, ether-probe planner,
  scan-before-move, port depletion tracking (with `port_report`
  refresh), fighter drop along a route, attack calculator, bust tracker
  and safe steal/rob limits.
* Low: ZTM, sentinels/alerts, corp notebook sharing, login/keepalive,
  chase/photon macros.
* Tutorial/assistant mode teaching new players.
* Scripts and macros.
* Sysop per-feature switches.
* Charted universes: give the helper the universe map.
* Classic's dialects (TWX by default; slash-commands to come, the place marked in `assist-classic.js` `key()`). Default `twx`
  (`$` opens the menu). `twhelp`: the same items by Trade Wars Helper's
  slash commands (its COMMANDS.TXT): `/x` pairs, `/e` explore nearest
  unexplored, `/u` nearest unexplored, `/23g` go to 23, `/23d` path to
  23, `/t` trade here, `/q` quit helper; an inline argument before the
  letter answers the first Ask. The stable item IDs (`goto`, `path`)
  already let a dialect map its own syntax to items without keys.
* Per-errand haggle choice, clickable sector numbers in the terminal,
  skins `futuristic` and `attac` (once screenshots are researched),
  SWATH-faithful layout.

## QA: browser script (playwright-cli)

Setup once: `make -C twmp serve` (http://localhost:8090; sign-in links
print in its log). Use a scratch data dir, never real player data.
Run three passes; together they cover each layout once and each skin
once:

| Pass | Layout | Skin |
|------|--------|------|
| 1 | classic | win95 |
| 2 | hud | win95 |
| 3 | classic | bbs |

Steps per pass (screenshot names `pN-<step>.png`):

1. Sign in as sysop@example.com via the printed link. New game:
   charted off, "Let players use Kelvin Helper" on, Trade Wars Helper
   off (pass 3: both on, then check the player can pick Kelvin Helper).
   Shot: `game-settings`.
2. Join, Play. Run the game's login (new trader) to the command prompt.
   Shot: `prompt` (helper visible, Ready).
3. Pick layout and skin in the pickers; reload: choice kept. Shot:
   `layout`.
4. Explore 3 (F2, keep 0). While running, type `zzz`: nothing reaches
   the terminal. Shot: `running`. Wait for "Explored 3 sectors."
5. Explore 20, then Esc after the first move (pass 2: Stop button).
   Shot: `stopping`; then confirm prompt is back and Note "Stopped
   after N sectors." (Classic: the Note in its bar).
6. Go to (F3) a sector seen 2+ hops away with keep turns 5. Shot:
   `arrived`.
7. Path to (F4) a known sector and to an unknown one. Shot: `path`.
8. Ports you know (F12), Dead ends (F11), Hazards (F13). Shots:
   `ports`, `deadends`, `hazards`.
9. Explore until a pair is listed; go to one of its ports; confirm the
   `here` item appears there and not one sector away. Pair trade 2
   rounds, haggle best (F5, F9). Shot: `pair-done` (Note shows rounds,
   credits, experience).
10. Again (F6). Stop it at once.
11. Colonize (F10): needs an owned planet: use a preset or patched
    universe where the trader owns one (see the capturing notes); one
    trip. Shot: `colonized`. Skip with a written reason if none.
12. Set keep turns near the turns left and pair trade 10: stops with
    "Stopped: keep N turns". Shot: `reserve`.
13. Hang up (quit the game). Call again: pairs, ports, hazards and
    settings are back before any move. Shot: `recalled`.

Pass 3 extras: confirm no status line, no Note, no list or report
anywhere, and no key opens a menu (`$` goes to the game).
Report per pass: pass/fail per step, console errors, screenshots.
