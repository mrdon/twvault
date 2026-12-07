# Kelvin Helper, the built-in helper

TW Kelvin's own helper, in the tradition of SWATH and TWX Proxy's
scripts: a notebook of what the player has seen, lists drawn from it
(port pairs, the player's planets, unexplored sectors), reports (a
path, ports known, dead ends, hazards) and errands run for the player
(exploring, going to a sector, pair trading, colonizing). It sits
beside the period helpers (Trade Wars Helper 8.8, `internal/helpers`),
which still run on their own emulated PC; a call through one of those
has no Kelvin Helper. What it does, item by item: `helper-features.md`.

## Shape: a client, not part of the server

```
 turn (server)                  helper core                   front ends
 ─────────────                  ───────────                   ──────────
 event stream (JSON lines) ──►  assist.Run  ──── View ────►   web: layouts × skins
 input channel (do/send)   ◄──  (errands)   ◄─── Input ────   textui (tests, telnet)
 notebook store (blob)     ◄─►
```

* **The seam is the event stream.** A turn offers its stream and its
  input channel (`play.Streamer`), the same seam as twvault's
  `--events-out`/`--events-in`. The core (`internal/assist`) imports
  none of the server's packages, so it could run behind a telnet front
  end, or against any server that speaks the event stream. The web app
  runs it beside the call (`web/play_assist.go`) and carries Views and
  Inputs as `assist:` text frames on the play socket.
* **Front ends only draw.** The core hands out a `View` (the Go doc in
  `assist/view.go` is the contract): sections of items, each with a
  stable ID, a key, a label and its questions; a note on how the last
  errand ended and what kind of ending it was; a report; the settings;
  the player's own ship. A front end sends back an `Input`: run an item
  by ID with its answers, or stop. The web page
  (`web/static/assist*.js`) and `assist/textui`, plain text, which the
  tests read, implement it.
* **Fog of war holds by construction.** The core knows only the L2
  events of the player's own session. Its model is the rivals' world
  (`rivals/world`), shared so both learn the same way.
* **The notebook is the player's.** It is saved per player and game, at
  the end of each call, as a blob in `universe_helper_data` (helper
  `notebook`), as a period helper's files are.

## Layouts and skins

How it looks is two choices on the play page, kept in the browser
(`localStorage`); the server never knows them.

* **Layout** is what it shows and how it is driven:
  * **command** (default): TWX Proxy's way. A status line under the
    terminal; `$` at the command prompt opens a boxed menu over it in
    the game's font and colours. Keys pick items; questions are put one
    at a time (Enter takes the default). No skins.
  * **panel**: a helper window beside the terminal: every section as
    buttons, a status bar, a report pane, Stop.
  * **minimal**: buttons for what follows from where the ship is, and
    Stop. No menu, lists, reports or questions: it takes every default.
  * **off**: the status line alone; every key goes to the game.
* **Skin** is the look of panel and minimal, each keeping its own:
  **windows** (Win 3.x/95 chrome; panel's default) and **bbs** (ANSI
  box drawing in the VGA palette; minimal's default). Skins are pure
  CSS (`skin-<name>.css`), a class on the layout's root, so a new one
  is a CSS file and a picker entry.

Every layout runs the same items; minimal only offers fewer of them.

Beside every layout but off, a **port panel** shows the View's `port`:
what the player knows of the port in the ship's sector and how old it
is (`helper-features.md`, F14).

## The game creator's switches

Two switches on the new-game form and in the game's settings, both on
by default and changeable any time (they decide what the next calls
run):

* **Let players use Kelvin Helper** (`universes.allow_assist`).
  Off: no notebook, no helper on any call.
* **Let players use Trade Wars Helper 8.8** (`allow_helpers`): players
  may play through the period helper's PC instead.

A boolean each, not a list, since Kelvin Helper isn't a "play through"
choice: it runs on every direct call the game allows it on. A player
who hasn't chosen gets Kelvin Helper when it is allowed, else the
period helper (`helpers.Chosen`); a call runs one or the other, never
both.

## The notebook

What the session showed, kept between calls: sectors and their warps,
ports and their last reports, courses plotted, the player's own
planets, the game's avoid list. Beside it the helper's own: settings
(turn reserve, haggle), the last colonize answers, turn costs learned,
the universe size, and **hazards**: sectors where the ship was hit by
mines, fighters or a quasar cannon, where it was destroyed, or that the
game avoids. Hazards stay until the player forgets one (the Hazards
report and the Forget item): only they know whether the mines were
swept. An unreadable notebook starts afresh; play goes on.

## Rules it keeps

* **Context first, never advice.** Items numbered first follow from
  where the player is (the pairs this port is in, the nearest
  unexplored sector, the last errand again). Lists are sorted by facts
  (hops), never by what pays best: "automations remove tedium; they
  never choose for you" (`design-direction.md`).
* **It never fights the player for the keyboard.** Errands start only
  at the command prompt and send actions with `elsewhere: fail`. While
  one runs the page keeps keys from the game; Esc stops it after the
  action under way, so the player gets the game back at a prompt.
* **Its moves cost the player's turns,** as typing them would, and stop
  at the player's turn reserve.

## Safety

The game's own guard rails are not enough for an errand nobody is
watching, so the helper keeps its own:

* **One warp at a time, on its own route.** Every errand moves a warp
  at a time along the helper's route around its hazards (and sectors
  seen holding others' mines or fighters), never by the game's
  autopilot to a far sector. With no route known it plots one (no
  turns) to learn the course; with none around the hazards it stops.
  Why: the autopilot knows only the game's avoid list, and **1.03d
  doesn't always add a sector where mines destroyed the ship to it**:
  in QA an escape pod's course flew it back into those mines.
* **Never confirms the game's avoid warning.** A move into a sector the
  game avoids is declined (`move` ends `avoided`, `docs/events.md`);
  the errand stops and the sector becomes a hazard.
* **Stops when hurt.** Mines, attacking fighters or a quasar cannon
  don't stop a 1.03d move, only print a notice; the helper marks the
  sector (the one the notice names, else the one being entered) and
  stops at the next command prompt.
* **Off after the ship is destroyed,** for the rest of the call: the
  player is in an escape pod. Reports and settings still work.

## Later

* Skins `futuristic` (sci-fi HUD) and `attac` (from ATTAC's real
  screens, once researched); a SWATH-faithful layout.
* A `twhelp` dialect for the command layout: the same items by Trade
  Wars Helper's slash commands (`/x`, `/e`, `/23g`), through the items'
  stable IDs.
* Per-feature switches for the game creator or sysop.
* Charted universes: give the helper the universe map.
* Scripts and macros.
* A tutorial mode teaching new players.
* The research list (`helper-features.md`, Later): density-scan
  exploring, probe planning, bust tracking and more.
