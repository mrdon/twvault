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
in the browser (`localStorage`: `twmp.helperLayout`, and
`twmp.helperSkin.<layout>` for each layout's own skin); the server
never knows them.

| Layout | Drives by | Shows | Skins |
|--------|-----------|-------|-------|
| `command` (default; was "menu") | `$` at the command prompt opens a boxed menu over the terminal; keys pick | status line under the terminal; menu only while open | none: always ANSI, the game's font and colours |
| `panel` (was "window") | buttons in an always-visible window beside the terminal | every section, status bar (no status line), report pane, Stop | `windows` (default), `bbs` |
| `minimal` (new) | buttons only | only the `here` section's items, and a Stop button while an errand runs. No status line, no Note, no lists, no hotkeys | `bbs` (default), `windows` |
| `off` | nothing | status line only; keys all go to the game | none |

* **Skins are pure CSS.** Each layout renders one DOM; the skin is a
  class on the layout's root elements (`skin-windows`, `skin-bbs`) plus
  CSS variables. Adding a skin is one CSS file (`skin-<name>.css`) and
  one picker entry: no layout change. `windows` = Win 3.x/95 chrome
  (grey bevels, title bar, system font); `bbs` = ANSI box drawing in the
  VGA 16-colour palette, the game's font.
* Two pickers: **Layout** and **Skin**. The skin picker is hidden for
  `command` and `off`. Stored values from before are renamed on first
  load: `menu`→`command`, `window`→`panel`+`windows`, `buttons`→`minimal`.
* Every layout reaches the same items except where the table says
  `minimal` hides them; no layout can run something another can't
  offer in its own context.

## The View

`twmp/internal/assist/view.go` is the contract (its Go doc is the
reference); Views and Inputs travel as JSON in `assist:` frames.

| Field | What |
|-------|------|
| `ready` | items can run: the game waits at its command prompt and no errand runs |
| `sector`, `running {label, progress, stopping}` | where the ship is; the errand under way |
| `note`, `note_kind` | how the last errand ended; `note_kind` `done` (finished as asked; also an errand ended by the turn reserve, a setting changed, a report with nothing to list), `stopped` (the player pressed Stop) or `failed` (the game refused or an action was not ok, nothing reachable, the game exited, an answer not understood, the ship hurt, or the reserve reached before the errand did anything), so front ends needn't read its words. Absent with no note |
| `report {title, columns, rows}` | a read-only result. Without `columns` a row is a line of text; with them a row is its cells joined by a tab, so a table splits on `\t` and a text front end prints the row as it is |
| `settings {keep, haggle}` | always present; `haggle` is `best` or `quick` |
| `ship` | the player's own state from `status` events, for a sidebar (`swath-reference.md`): `sector`, `turns`, `credits`, `holds`, `holds_empty`, `cargo {fuel_ore, organics, equipment}`, `colonists`, `fighters`, `shields`, `alignment`, `experience`, `ship_type`; each omitted while unknown, the whole object until a status is seen. `cargo` is the status event's, never adjusted by trade events (1.03d's status comes ahead of the trade events it already counts) |
| `port` | the port in the ship's sector as the player knows it, for the port panel (F14): `sector`, `name`, `class`; `kind` (`StarDock`, `Special`) for a special port, which shows nothing more; else `trades` ("Buys fuel ore · Sells organics, equipment"), `products [{product, status, amount, percent}]` from the latest report there (absent before one), `seen` ("Seen just now", "Seen today, 2 hours ago", "Seen 3 days ago", "Not docked yet"). Omitted where there is no port |
| `sections [{id, title, items}]` | in order `here`, `pairs`, `planets`, `commands`, `reports`, `settings`; empty ones left out. `minimal` draws only `here`; tests address sections by ID |

An **item** is `{id, key, label, detail, asks}`. Its `id` is a stable
command name, the same in every View while what it names exists:
`explore`, `goto`, `path`, `ports`, `deadends`, `hazards`, `forget`,
`haggle`, `again`, `pair:<a>:<b>`, `colonize:<sector>:<number>:<name>`.
Its `asks` are its questions in order, each `{prompt, default,
choices}` (with `choices` the answer must be one of them). An errand's
last Ask is always "Keep turns".

An **Input** is `{run: <item id>, answers: [...]}` (one per Ask; missing
or empty answers take the defaults, so minimal sends `answers: []`) or
`{stop: true}`. A Run while not `ready` is ignored. Any Input (Stop
included) clears the Report; running an item clears the Note. Haggle,
forget and the reports answer at once (`ready` stays true); only Path
with no known route runs (one `plot`) before its report.

Menu flow with several asks: one question at a time, Enter takes each
default, Esc backs out with nothing sent. Panel: one inline form with a
field (or select, for `choices`) per ask.

**Numbers in notes** have thousands separators ("Keeping 9,218 turns;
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
  ports are listed before moving (panel, command); `minimal` offers
  "Pair trade from here" at once when the ship starts at a pair port.

### F2 Explore

* **Player:** explore the nearest unexplored sectors, N of them.
* **Shows:** `here` item "Explore from here" (detail: nearest
  unexplored and hops) when one is reachable over known warps;
  `commands` item `X` "Explore" always. Asks: Sectors (default 5),
  Keep turns (F8).
* **Steps:** one warp at a time along the helper's route (F13) to the
  nearest unseen sector → on arrival count it → repeat. Nearest by
  hops, ties by sector number; hazards are never targets.
* **Ends:** count reached "Explored N sectors."; none reachable
  "Nothing unexplored within reach of the warps you know. Explored N.";
  stop "Stopped after N sectors."; failure `failed(done)`; reserve
  (F8); hurt (F13).
* **Guardrail:** nearest, never "most promising".
* **Accept (core):** fake game 1-2-3-4 from 1, explore 2 → moves to 2
  then 3, Note "Explored 2 sectors."; with all seen the `here` item is
  absent; `blocked` ends with "Stopped: something stopped the ship in
  sector N."
* **Accept (page):** command `$`,`1`,Enter runs it; panel button +
  Run; minimal button runs it with defaults (no question asked:
  minimal takes every default).

### F3 Go to a sector

* **Player:** fly to a sector.
* **Shows:** `commands` `G` "Go to a sector". Asks: Sector, Keep turns.
* **Steps:** one warp at a time along the helper's hazard-free route
  (F13); with no route known, one `plot{to}` first (no turns).
* **Ends:** "Arrived at N." / `failed(done)` / reserve / hurt. A hazard
  as the destination is refused: "Not going to 3: it is marked to be
  avoided." (or "…: the ship was hurt there before."); no route around
  the hazards: "No route to N that avoids your hazards."
* **Guardrail:** the player names the sector.
* **Accept (core):** goto 4 from 1 with no route known sends `plot
  {"to":4}`, then `move` 2, 3, 4, Note "Arrived at 4."; a non-number
  answer, 0 or above the universe size gives "Which sector? Give its
  number." and sends nothing; with a hazard at 2 on a ring, it goes
  round by 5 and 6.
* **Accept (page):** command and panel; absent in minimal.

### F4 Path to a sector (display)

* **Player:** see the route to a sector without moving.
* **Shows:** `reports` `P` "Path to a sector". Ask: Sector. Result in
  `Report`: "Path to 83: 1 > 2 > 7 > 83 (3 hops)", from known warps.
  When the notebook has no route, it runs one `plot{to}` (computer;
  costs no turns) and shows the game's course, learning its warps.
* **Ends / Note:** no route either way: "No route to N known, and the
  computer found none."
* **Guardrail:** facts only; it does not move.
* **Accept (core):** path 4 from 1 shows `1 > 2 > 3 > 4 (3 hops)` and
  sends nothing; a sector with no known route sends exactly one `plot`
  and shows the `course` path; no turns spent.
* **Accept (page):** command shows the report in the menu box until a
  key; panel in its report pane until the next action.

### F5 Port pairs and pair trading

* **Player:** list the adjacent port pairs known; trade one back and
  forth for N rounds.
* **Shows:** `pairs` section, up to 8, nearest first, each "A ⇄ B"
  with product(s) and hops ("· here" at 0 hops; "· avoided" when a port
  is a hazard: listed as a fact, never run). `here` offers "Pair trade
  from here: A ⇄ B" **only when the ship is at one of the pair's
  ports**: every pair that port is in, by hops of the other end, then
  its sector. Asks: Rounds (default 10), Keep turns.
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
* **Accept (page):** pair runs from each layout's control; minimal
  shows it only at 2 or 3.

### F6 Again

* **Player:** repeat the last errand with the same answers.
* **Shows:** `here` item naming the action and answers: "Again: Explore
  5 sectors", "Again: Pair trade 3 ⇄ 2, 10 rounds", "Again: Go to 83",
  "Again: Colonize Home, 3 trips", once an errand has run this call.
  No asks. Left out when it would repeat an item already in `here`,
  go where the ship already is, or run a pair with a hazard.
* **Accept (core):** after explore 2, Again runs explore 2; a pair no
  longer known gives "A and B are no longer a pair you know."
* **Accept (page):** visible in all three layouts.

### F7 Stop

* **Player:** stop the errand; the game comes back at its command
  prompt.
* **Shows:** while running: Esc in every layout; panel and minimal a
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
* **Ends / Note:** "Stopped: keeping N turns (M left)." plus the
  errand's summary (`done`); reached before the errand did anything:
  "Keeping 50 turns; 40 left." (`failed`).
* **Guardrail:** the player sets the number.
* **Accept (core):** turns 12, keep 10, pair trade: stops before the
  step that would cross 10, never sends it; keep 0 runs to `no_turns`
  with "Stopped: you're out of turns."; the answer is remembered in the
  notebook.
* **Accept (page):** asked in command and panel; minimal uses the
  remembered value.

### F9 Better haggle

* **Player:** a setting, `settings` item `H` "Haggle: best / quick"
  (Ask with choices `best`, `quick`; default best). Pair trading uses
  it.
* **Behaviour:** `do trade` haggle mode `"best"` (`docs/events.md`,
  `internal/events/tw103d`; additive, schema `v` unchanged), fixed from
  about 5,000 measured 1.03d haggles: open 10% the player's way, re-bid
  toward the port's counters, one small bid past its final offer, then
  take the price; it never ends a trade with no deal when the plain
  price was there. `quick` = `"none"`. When the game refuses `"best"`
  (an `error` naming the haggle, on a build without it), the pair trade
  goes on with `"auto"`, and so do the call's later pair trades; the
  setting stays `best`.
* **Ends:** as F5. 1.03d pays 1 or 2 experience for a close bid; the
  Note adds it ("+2 exp") when `trade.done.experience` reported any.
* **Guardrail:** haggles the trade the player chose; picks nothing.
* **Accept (core, 1.03d decoder):** from captured testdata, `best`
  never pays more (buy) or receives less (sell) than `auto` on the same
  port state, and reports `experience` when the game awards it.
  **Accept (core, helper):** pair trade sends `haggle: "best"` or
  `"none"` per the setting; the setting survives a new call.
* **Accept (page):** setting changeable in command and panel; shown in
  panel's status bar.

### F10 Auto-colonize

* **Player:** ferry colonists from Terra (sector 1) to a planet they
  own, N trips, into the production group they choose.
* **Shows:** `planets` section: each planet the notebook knows the
  player owns (own `planet` events only), "Colonize <name> (sector S)",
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
* **Accept (page):** both questions in command and panel; minimal
  "Colonize" at 1 runs with remembered answers.

### F11 Dead ends, tunnels and one-way warps

* **Player:** a report of hideouts the known map shows, for a planet
  base.
* **Shows:** `reports` `D` "Dead ends and tunnels". Report rows,
  nearest first: dead end (a sector whose known warps are one way
  back), tunnel (a chain of 2-warp sectors ending in a dead end: entry
  and length), one-way warp (A→B where B's warps are known and lack A).
  Each row says "from what you've seen" confidence (share of the
  neighbours' warps known; reuse `world.Bubbles`).
* **Ends / Note:** none known: "No dead ends among the sectors you've
  seen."
* **Guardrail:** facts sorted by hops; no "best base" pick.
* **Accept (core):** fake 1-2-3-4: 1 and 4 are dead ends; adding 2→5
  with 5's warps lacking 2 lists one-way 2→5; unseen sectors never
  appear; nothing sent.
* **Accept (page):** command and panel; not in minimal.

### F12 Ports you know

* **Player:** list the ports seen, with class and what each buys and
  sells.
* **Shows:** `reports` `R` "Ports you know". Columns: sector, name,
  class, B/S per product (from `sector.port.trade`), last amounts and
  % when a `port` event was seen, `Seen` (the day of the last port
  report; a docking report without a sector is the ship's sector's),
  hops. Sorted by hops. Ports in sectors never displayed are absent.
* **Guardrail:** no "good port" marks.
* **Accept (core):** after visiting 2 and 3 the report lists both, 2
  "SBB" class 1, 1 hop from 1; nothing sent; the report survives a new
  call via F1.
* **Accept (page):** command shows a scrolling list in the box; panel
  a table; not in minimal.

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
  `plot` (no turns) first; none around the hazards: `failed`, "No route
  to N that avoids your hazards."
* **Never confirms the avoid warning:** a move into a sector the game
  avoids is declined (`move` done `avoided`): "Stopped: sector N is
  marked to be avoided."
* **Hurt on the way:** a move into mines, attacking fighters or a
  quasar cannon succeeds in 1.03d with only a notice. Any errand then
  stops at the next command prompt, `failed`: "Stopped: fighters
  attacked the ship in sector 2 (328 fighters lost)."
* **Destroyed:** the errand ends `failed`, "Your ship was destroyed in
  sector N." (also when the game then exits); `ship` shows the escape
  pod. No errand runs for the rest of the call ("Your ship was
  destroyed: the helper is off until your next call."); reports and
  settings still work.
* **Shows:** `reports` `Z` "Hazards" (ID `hazards`): columns Sector,
  Why (`ship destroyed`, `mines`, `fighters attacked`, `quasar cannon`,
  `avoided by the game`), Since. `settings` `U` "Forget a hazard" (ID
  `forget`, Ask "Sector to forget").
* **Accept (core):** `hazard_test.go`: never back to where the ship
  died; a hurt sector is avoided; go to detours a hazard on a ring; an
  avoided sector is declined and marked.

### F14 Port here (added while building)

* **Player:** beside the terminal, what they know of the port in the
  sector they're in, and how old it is.
* **Shows:** View `port`, drawn by the page's port panel (`portpanel.js`)
  in every layout but `off`: name, class, the pattern in words, each
  product's status, amount and % from the latest report there (docking
  or the computer's report), and its age. Ages go by days from the
  report's day (the world's `ReportDate`), within today by the wall
  clock (the notebook's `port_seen`, when the report was shown):
  "Seen just now" (under 2 minutes), "Seen today, 25 minutes ago",
  "Seen today, 2 hours ago", "Seen yesterday", "Seen 3 days ago". Never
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

## Cross-cutting rules (all features)

* **C1 Keys unique per View.** Fixed: `1`–`9` (`here`), `G X P R D H C
  Z U` (`C` unused in v1); list keys are `A B E F I J K L M N O Q S T V
  W Y`, pairs first, then planets. Input sends the item ID, not the
  key. Test: 8 pairs + 3 planets, all keys distinct, case-insensitive.
* **C2 Command prompt only.** `Ready` only at `prompt.kind == command`
  with no errand; `Run` otherwise is ignored; every `do` has
  `elsewhere: fail`.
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
* Command-layout dialects (the command layout's skin). Default `twx`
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
| 1 | command | (none) |
| 2 | panel | windows |
| 3 | minimal | bbs |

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
   after N sectors." (minimal: no Note; prompt is back).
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
    "Stopped: keeping N turns". Shot: `reserve`.
13. Hang up (quit the game). Call again: pairs, ports, hazards and
    settings are back before any move. Shot: `recalled`.

Pass 3 extras: confirm no status line, no Note, no list or report
anywhere, and no key opens a menu (`$` goes to the game).
Report per pass: pass/fail per step, console errors, screenshots.
