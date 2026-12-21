# Kelvin Helper, the built-in helper

TW Kelvin's own helper, in the tradition of SWATH and TWX Proxy's
scripts: a notebook of what the player has seen, lists drawn from it
(port pairs, the player's planets, unexplored sectors), reports (a
path, ports known, dead ends, hazards) and errands run for the player
(exploring, going to a sector, trading at a port, pair trading,
colonizing, finishing a haggle). It sits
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

How it looks is two choices on the play page, kept on the player's
account so they follow the player to any computer (player feedback:
a new computer showed a different skin). The play page hands the
saved layout and each layout's skin to the page in data- attributes
on the pickers; `assist-prefs.js` puts them over the browser's copy
on load, and POSTs each change to `/account/helper` (JSON, CSRF token
in the header; the server refuses names it doesn't know). The browser
keeps a copy in `localStorage`, for when the server can't be reached;
an account with nothing saved learns the browser's old choice the
first time.

* **Layout** is what it shows and how it is driven:
  * **Classic** (`classic`, default; the old command and minimal
    layouts merged): the terminal at its normal size, unframed, and a
    thin bar under it with the "here" items as buttons (Trade at this
    port, Auto-haggle, Again, a pair's trade, Explore), each with its
    key, how the last errand ended (the Note; a failure lit), and while
    an errand runs its label, progress, a meter and Stop (Esc). `$` at
    the command prompt opens the whole menu over the terminal, TWX
    Proxy's way, in the game's font and colours: every section, report
    and setting, by the same keys as the bar's buttons. An item's
    questions are put in that box one at a time (Enter takes the
    default; a choice by its number or a click) whether it was picked
    by key or button, and a report shows there until a key. The
    feedback box stays under the bar. Code: `assist-classic.js/.css`.
  * **HUD** (`hud`; was "panel"): a menu bar, three columns, then the
    page's bar (game, turns, Connected, Hang up) under them as the
    window's foot, then the feedback box. On the left the ship's stats
    and a Port group (the port here: name, class, each product's B/S
    and %, how old; the amounts on hover), in the middle the game's
    terminal as large as the window allows (it fills the column's
    width and the window's height), on the right the helper: the
    sector map (see **The sector map**), then the actions bar: the
    running errand and Stop, the starred and pinned actions (see
    **Stars**) grouped by section, questions, and a status bar. The
    Note (how the last errand ended) shows only in the status bar's
    message, which wraps, replaced by the next note; one that failed
    or was stopped (`note_kind`) is lit in the skin's warning colour. A
    report opens under the
    terminal, as wide as it, so the game stays in view. Below 1100px
    wide the columns fold: the terminal on top, as wide as the window,
    the stats and the helper under it (the page scrolls there). The
    site's footer is hidden, so at 1280, 1440 and 1920 the page fits
    the window without scrolling.
  * **Stars** (`assist/stars.go`): the built-in actions grew past
    what a bar or a menu can list flatly, so the player stars the ones
    they use. The View marks each action item `starred` (by its ID, so
    every item with that ID, and any item the core adds) or `pinned`
    (the "here" section, what follows from where the ship is, and the
    model's draft): the actions bar shows those, each with a star
    toggle beside it, and the rest are a step away in the Game menu.
    The page sends `{"star": id, "starred": true}` as an Input, any
    time, and draws the next View; it keeps no copy of its own. Stars
    are on the account (`helper_prefs.stars`, `users.HelperStars`), so
    they follow the player to every game; NULL until the first change,
    when the defaults are written down. The defaults are what the HUD
    showed before stars: Go to, Smart move, Explore, Probe, New script,
    Change a script, Ask, and the player's own scripts (a script saved
    later is starred as it is saved). Keys work for every item, starred
    or not. The bar groups actions by kind (Trade, Move, Fight,
    Planets, StarDock, Scripts: View `groups`, item `group`,
    `assist/groups.go`), not by section. A busy spot offered a dozen
    at once, so kinds with a `likely` item (what follows from where the
    ship is: a ship to fight here, else the port, else your planet,
    else the StarDock, else moving on; Again and the model's draft are
    always likely) are open and the rest fold to their header and a
    count (a ▾/▸ button, the whole caption; `assist-hud-groups.js`).
    The rule only orders what is shown; it never picks or runs. A kind
    whose item is asking its questions shows open while it asks; a
    folded kind that holds a likely item still shows that item's line.
    Keys work for folded items. What the player opens or folds is kept
    per kind for the session (sessionStorage `twmp.helperOpen`). The
    classic bar folds its "here" buttons the same way.
  * **The sector map** (`assist-hud-map.js/.css`), at the top of the
    HUD's helper pane, about 300px tall: the ship's sector as a dot,
    its warps on an inner ring and the sectors past them on an outer
    one, each warp's slice of the circle as wide as what lies past it,
    thin lines, each label on a halo of the ground's colour so lines
    stop short of it (labels are nudged along their ray when they
    would overlap). A warp shows its number and port (`317 BSS`, the
    letters in the port colour); a sector past it its number, ◆ and
    the number in the port colour for a port. Symbols, never words: ◒
    planet, ▲ fighters seen (not the player's), ✕ the player was hit
    there or others' mines seen, ● trader seen, ◇ FedSpace, ★ StarDock,
    ▪ dead end, → one-way (no warp back), ✎ the player's own sector
    note (Note sector; shown even on a crowded map), in a symbol font
    stack so every skin has them. The ship's sector has no label, so
    its note is one line under the map (cut with an ellipsis, all of it
    on hover). Density is the number's weight in four steps
    (0, 1-99, 100-499, 500+): lcars's Antonio has the weights, the VGA
    font and Tahoma regular and bold, so the steps between are a thin
    stroke. Unexplored sectors are dim. Past 20 outer sectors their
    labels are numbers alone, smaller. There is no key: each label
    (and the dot) is one tab stop with the arrows between them, and
    tells all on hover and focus (`tip.js`), a fact a line, only what
    applies: `Note: …` (the player's note; an "avoid" note is a
    hazard, ✕, as everywhere in the helper), `Port: BSS`, `Figs: 40 (Bob)`, `Mines: 12 (Bob)`,
    `Planet: yes` (or a count, and how many are yours), `Traders: Zed`,
    `Hit here: mines`, `FedSpace`, `StarDock`, `Dead end`, `One-way`,
    `Density: ~200` (`~`: guessed from what was seen; a scan's reading
    plain, with its age when a day or more old: `Density: 0 (3d)`);
    `Unexplored` first for a sector never shown. Its aria-label is the
    same, after "Sector 434". The data is the View's `nearby`
    (`assist/nearby.go`): computed on each publish from the notebook,
    the warp map when the game gave one, else the warps seen. Fog of
    war: contents come only from what the game showed the player (a
    display or holo scan; a port report for a port), and their own
    planets and hazards; a sector never shown carries its warps, a
    density reading if one was taken, and FedSpace and the StarDock,
    which anyone knows. The density readings are kept in the notebook
    (`densities`, by game day); a guess weighs what was seen at
    scan.go's masses (port 100, planet 500, fighter 5). Classic has no
    helper pane beside the terminal (its bar is under it, the port
    panel is the port's), so it has no map.
  * **The HUD's menu bar** (`assist-hud-menu.js`): Game (every action
    section as a submenu, each item with its star, then the starred
    actions, Stop while an errand runs, Hang up; the submenus come
    first so starring doesn't move them under the pointer; `*` stars
    the focused item), Reports
    (`reports`), Settings (`settings`, then Layout and Skin submenus,
    which replace the pickers in the HUD), Help (Keys, generated from
    the View, and About). Sections go to menus by id
    (`assist-hud-data.js` `menuOf`), so items the core adds appear by
    themselves; a section it doesn't know holds actions. An
    item that asks opens its form in the right panel. Items show their
    key at the right (Alt+G) and are disabled while the helper isn't
    ready or an errand runs (Stop, Hang up, Layout, Skin and Help stay
    live, so the player can always switch back). Keyboard: Alt+key is
    the items', and any letter can be one (lists take the letters
    commands don't), so the bar opens without a letter, as in Windows:
    F10, or Alt pressed and let go on its own, opens Game with its
    first item focused (the bar's right end says "F10: menu"); both are
    caught before the terminal sees them, so the game never gets F10's
    escape sequence. Then a menu's underlined letter, the arrows (Right opens a submenu), Enter, Esc (a submenu,
    the menu, then back to the game), and an item's own key picks it.
    Focus is in the bar while it is open, so no key reaches the game.
    `role=menubar`/`menu`/`menuitem`/`menuitemradio`, `aria-expanded`,
    `aria-checked`. Skins: win95 a Windows menu bar (98.css 0.1.21 has
    no menu styles, so they are drawn in `skin-win95.css`), bbs a DOS
    pull-down bar (cyan bar, double-ruled boxes with a shadow), lcars a
    top band of pills opening panels edged in the band's colour.
  * **off**: the status line alone; every key goes to the game.

  The picker offers Classic, HUD, Off. Saved `command` or `minimal`
  (and the older `menu` and `buttons`) load as `classic`, keeping
  minimal's saved skin.
* **The port panel** (`portpanel.js/.css`): the port here, from
  `View.port`, as a column beside the terminal in Classic (folded under
  it below 1100px); hidden in Off, and in the HUD, whose stats column
  has it as the Port group.
* **Explanations.** An item's `more` (the View's longer words) shows as
  a skin-styled tooltip (`tip.js`) on hover and keyboard focus, on the
  HUD's buttons, pairs and menu items and Classic's bar, given to
  screen readers through `aria-describedby`; in Classic's `$` menu the
  entry under the pointer puts it in the box's foot line. An item
  without `more` keeps its plain title.
* **Skin** is the look of HUD and Classic's bar, each keeping its own:
  **win95** (Windows 95 chrome; HUD's default; was "windows"),
  **bbs** (ANSI box drawing in the VGA palette; Classic's default) and,
  for HUD only, **lcars** (a starship console: black ground, elbow
  frames, pill buttons, condensed capitals). Classic's `$` menu has no
  skin: it is always the game's ANSI. Skins are pure CSS
  (`skin-<name>.css`), a class on the layout's roots, so a new one is
  a CSS file and a picker entry.
* **The terminal in a skin.** In HUD the skin frames the game's screen
  too (the class also goes on the play area): a title bar over it
  ("TradeWars 2002 – <game>") and a status line under it (sector,
  turns, the helper's keys), which `assist-hud.js` puts in the
  terminal's box. win95 draws a window (Windows title bar and buttons,
  sunken client edge, status fields) on a teal desktop; bbs the panels'
  double-line box with the title in its top border and a door's blue
  bottom line; lcars an elbow with a "Main viewer" band (no title:
  the game's name is in the page's bar) and a footer of segments. The
  win95 window's close button hangs up (after asking); lcars leaves
  that to the page bar's Hang up, so there is one.
  The side columns' title bands carry no words (lcars draws them
  empty, for its elbows; the other skins hide them), and the
  helper's status bar is the message and the sector. The skin also restyles the page's bar and the feedback box.
  Only the frame changes: the screen stays 80 columns in the game's
  own colours, and `play.js` counts the frame (whatever is in the
  terminal's box besides the screen) when it fits the font, and fits
  again on a skin change. In Classic the terminal is unframed.
* **The terminal's size** (`play.js` fit, told by CSS variables on the
  play area). Classic and Off: 80x25, the font in steps of 8px for
  crisp VGA pixels, as wide as the page allows. HUD (`--term-fill: 1`):
  a whole-pixel font, fractional steps if need be, and `--term-rows`:
  bbs and lcars use `auto` (the font the column's width allows, then as
  many rows as the height holds, 25 to 60), so the screen fills its
  column both ways; a cell is a whole number of pixels, so 80 columns
  can fall short of the width by up to 79px. win95 asks for 48 rows (a
  tall console window, centred on the desktop): the font is what the
  height allows for 48, but never under 14px (`--term-min-font`); where
  48 would need less, it takes as many rows as fit at 14px. Measured
  with the menu bar: 1920x1080 48 rows at 17px; 1440x900 and 1280x900
  43 rows at 14px. Folded (under 1100px, `--term-fill: width`): 25 rows,
  the largest whole-pixel font the width allows (1000px: 23px, 960
  wide; lcars 21px inside its elbow). A report under the terminal
  keeps only the room it needs, up to 220px.

  All of that is "Auto", the default. The player may fix the text size
  instead (12 to 32px: "Text" in the page's bar, "Terminal text" in the
  HUD's Settings menu), kept in this browser's localStorage
  (`twmp.termFont`), not the account, since the right size depends on
  the screen. A fixed size is in CSS pixels, so the browser's zoom
  (Ctrl +/-) scales the terminal with the rest of the page; rows still
  follow the height where the layout asks for `auto`, and a terminal
  wider than its room scrolls.

  More rows only show more of what scrolled. 1.03d writes lines; its
  few positioned screens (the title's ANSI art, the planet and
  computer displays) clear the screen first (ESC[2J, which also homes
  the cursor) and position within rows 1 to 25, from the top, so on a
  taller screen they draw at the top with blank rows under them; no
  screen of the game is anchored to row 25. The server has no notion
  of the screen's size, `dosterm.js` passes row positions through, and
  `feedback.js` reads `term.rows`, so nothing else assumes 25.
* **Scrollback.** The terminal keeps 2,000 lines. The wheel or
  trackpad and Shift+PageUp/PageDown scroll back (no key reaches the
  game); typing snaps to the bottom; new output doesn't move the view
  while the player reads back, and a cue over the screen's foot ("▼
  More below", in the skin's style) goes down on a click. There is no
  scrollbar: xterm.js's overlays the 80th column and a real one would
  take width from the fit, so it is hidden and the cue stands in.
  The wheel over the screen never scrolls the page (at the top or foot
  of the scrollback it stops there), and a resize or skin change keeps
  a player who was at the bottom at the bottom. The replay viewer
  (`replay.js`) has the same scrollback (`termscroll.js`, shared): a
  seek back redraws from the start after `term.reset()`, which empties
  it, so no line shows twice.

### Win95 and 98.css

Researched for the win95 skin (December 2026):

| Library | Licence | Size | Scope | Fidelity |
|---------|---------|------|-------|----------|
| [98.css](https://github.com/jdan/98.css) 0.1.21 | MIT; its pixel "MS Sans Serif" fonts are CC BY-SA 3.0 | 27 KB CSS, 4 fonts 29 KB, icons inline as data: SVGs | styles bare elements (`body`, `button`, `input`, `fieldset`, scrollbars, `h1`) | Windows 98: gradient title bars, otherwise as 95 |
| [95CSS](https://github.com/YoshiMannaert/95CSS) 0.4.2 | MIT | 49 KB | bare elements plus Bootstrap's reboot and grid | Windows 95, looser |
| [css95](https://www.npmjs.com/package/css95) 0.3.0 | MIT | 105 KB + 82 KB tokens | class-scoped (`.Window`, `.Button`) | Windows 95 (wes.dev's); young, React/Solid oriented |
| [React95](https://github.com/react95-io/React95) | MIT | large | React components only | Windows 95 |

We use **98.css**: the best known and most faithful pixel by pixel,
small, MIT, no JavaScript, and "Win98 is close enough". Its one problem
is that it styles bare elements, which would restyle the whole site, so
it is vendored scoped: `static/vendor/98css/98-win95.css` is the
package's `dist/98.css` with its two `@font-face` rules left at the top
and everything else wrapped in `@scope (.skin-win95) to (.xterm)`, its
`body` rule becoming `:scope` (the header of that file says how). It
applies only inside an element wearing the skin, never to the terminal
inside it, and with its own low specificity, so the layout's rules
win; it is a base. The HUD's terminal frame carries 98.css's class names
(`title-bar`, `title-bar-controls`, `status-bar`, `status-bar-field`),
so those come from 98.css as they are; the rest of the skin is our
`--hs-*` variables, in 98.css's bevels and its pixel font. Title bars
are overridden to Win95's solid navy. The skin keeps the id and label
win95. Licences: `vendor/98css/LICENSE` and the fonts' files beside it.

### LCARS and joernweissenborn/lcars

Researched for the lcars skin (December 2026), licence first, since a
library we vendor we redistribute:

| Library | Licence | Verdict |
|---------|---------|---------|
| [joernweissenborn/lcars](https://github.com/joernweissenborn/lcars) | MIT | **used**: 106 KB CSS, classes prefixed `lcars-`, no JavaScript needed, the canonical colour names |
| LCARS-SDK (Aricwithana) | custom: non-profit only, no sublicensing | rejected |
| TheLCARS.com templates | EULA: personal use, no redistribution | rejected |
| htmlcars (Xiphoseer) | MPL-2.0, Vue-based; its font's terms warn off commercial use | not chosen |
| louh/lcars | GPL-3.0, an app rather than a library | rejected |
| @kung-fu/lcars | MIT, 0.0.1; pulls Orbitron from Google's CDN | rejected |
| @openfantasymap/lcars-core | "MIT" in package.json, no licence file | rejected: terms unclear |
| @withstudiocms/lcars-stylus | MIT, a Stylus fork of joernweissenborn's | not chosen |

`static/vendor/lcars/lcars-skin.css` is its `lcars.min.css` scoped as
98.css is: `@font-face` and `@keyframes` left at the top, the rest in
`@scope (.skin-lcars) to (.xterm)` (its html, body and heading rules
then match nothing). The skin uses its classes where they fit (the
`lcars-bar horizontal` bands with their decorated end, the
`lcars-element button rounded` pills) and its palette
by name (neon carrot, golden tanoi, lilac, melrose, chestnut rose,
hopbush). Its font is Arial; ours is Antonio (SIL OFL 1.1, Google
Fonts' variable `Antonio[wght].ttf`, renamed), self-hosted in
`static/vendor/antonio/` with its licence: no CDN. Body text is 15px
and up for our readers; disabled text is #a3927a, 6.5:1 on black.

Every layout runs the same items; Classic's bar offers the "here"
ones, its `$` menu all of them.

### Future: slash-commands

A place is left in `assist-classic.js` (`key()`) for slash-commands
typed at the game's prompt in the TWHELP dialect (`/trade`,
`/haggle best`), read before keys go to the game. Not built: `/` is the
game's today.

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
  at the command prompt and send actions with `elsewhere: fail`; the
  one exception is Auto-haggle, offered only while the port asks the
  question the player clicked it for (`helper-features.md` F15). While
  one runs the page keeps keys from the game; Esc stops it after the
  action under way, so the player gets the game back at a prompt.
* **Its moves cost the player's turns,** as typing them would, and stop
  at the player's turn reserve.

## Safety

The game's own guard rails are not enough for an errand nobody is
watching, so the helper keeps its own:

* **The game's course, one warp at a time.** To go anywhere farther
  than next door (Go to, Smart move, a pair's or a colonize trip's
  travel, a script's `move`), an errand first has the computer plot the
  course (no turns), afresh each errand: the plotter knows every warp
  and the sectors the game avoids, and finds the shortest way; the
  helper's map knows only warps the player has seen. It then flies the
  course a warp at a time, never by the autopilot, so it can scan
  ahead before each warp and stop when hurt; the autopilot would fly on
  through both. A course through a sector the helper keeps out of (a
  hazard, others' mines or fighters seen, a suspect) is refused and the
  note names it: "Not going to 4: the game's course runs through 2 (hit
  by mines there)." Only a suspect (a density nobody explains, likely
  someone's ship) is gone round, by the helper's own known route, when
  one keeps out of everything it refuses; a suspect destination is
  still refused. For the rest it doesn't go round on its own map, nor
  add the sector to the game's avoid list (that changes the player's game): the
  player avoids it in the computer (C, V) and the next course goes
  round, or forgets it. Why the check: **1.03d doesn't always add a
  sector where mines destroyed the ship to its avoid list**: in QA an
  escape pod's course flew it back into those mines. Explore still
  picks its next sector by the helper's map (the plotter can't know
  what the player hasn't seen), as do hop counts in the menu and
  reports.
* **Never confirms the game's avoid warning.** A move into a sector the
  game avoids is declined (`move` ends `avoided`, `docs/events.md`);
  the errand stops and the sector becomes a hazard.
* **Stops when hurt.** Mines, attacking fighters or a quasar cannon
  don't stop a 1.03d move, only print a notice; the helper marks the
  sector (the one the notice names, else the one being entered) and
  stops at the next command prompt.
* **Off after the ship is destroyed,** for the rest of the call: the
  player is in an escape pod. Reports and settings still work.

## Feedback for agents

A box under the play page's terminal (every layout) and on the game's
page takes written feedback; Send or Ctrl+Enter saves it with a
snapshot of the moment, so an agent can later read what was wrong and
fix it. It needs no call: it works before dialling, after hanging up
or a takeover (4012), and with the socket dropped.

* **Who sees it:** any signed-in player, on the play and game pages of
  a game they can see (a member, or a public game). Signed out, or
  without the CSRF token, a request is refused and nothing is saved.
* **How it travels:** `POST /games/{id}/feedback`, JSON, with the CSRF
  token in `X-CSRF-Token` as the site's forms send theirs
  (`static/feedback.js`), up to 2 MB. The server adds what it knows,
  saves it and answers `{"id": n}` (the page shows "Thanks, saved
  (#n)") or `{"error"}`. Always HTTP, never the play socket: one path
  that works whether or not a call is up, and the server still finds
  the live call's recent helper events by itself, from its table of
  live calls (the same one a takeover uses), so nothing is lost by
  leaving the socket. A call on another server instance isn't found:
  `server.live_call` is then false.
* **How much:** a player may send 3 a minute and 10 a day, counted from
  the table (HTTP 429: "Give it a minute", "That's plenty for today").
  Caps: words 10,000 bytes, `state` 1.5 MB, the request 2 MB.
* **What's kept, and for how long:** nothing runs on a timer; each new
  entry prunes as it is written (`feedback.Store.Add`): entries handled
  over 30 days ago go, and the player's oldest beyond their newest 50.
  Open entries are otherwise kept.
* **Where it is:** the `helper_feedback` table: `id`, `created_at`,
  `user_id`, `universe_id`, `layout` (classic, hud, off), `skin`,
  `body` (the words), `state` (jsonb) and `handled_at` (null while
  open; migration 00023).
* **Reading it in a browser:** `/admin/feedback` (admins only) lists
  entries newest first, Open, Handled or All, linked to the player and
  the game. An entry's page (`/admin/feedback/{id}`) shows the words,
  the terminal's picture (`/admin/feedback/{id}/picture.png`), the
  screen's text, the moment's viewport, layout and skin, and the
  helper's View, regions, server events and transcript folded away;
  Mark handled / Reopen; and Download JSON (`/admin/feedback/{id}.json`,
  the same as `feedback show`). The dashboard counts the open ones.
* **Reading it from a shell:** `twmp feedback list [--open|--handled] [n]`
  lists the newest entries; `twmp feedback show <id>` prints one as
  JSON; `twmp feedback handle <id>` (or `reopen <id>`) marks it. All
  need `DATABASE_URL`. On production, from a machine with the Dokku
  key: `ssh dokku@apps.twdata.org run twkelvin twmp feedback list --open`.
* **For a local agent:** the Claude Code skill
  `.claude/skills/twmp-feedback/SKILL.md` walks through triage: list
  the open entries, dump one, extract its picture, reproduce it at its
  viewport with playwright-cli, find the code, fix it, mark it handled.

`state` holds:

| Field | What |
|-------|------|
| `url`, `at` | the page and the browser's time |
| `connected` | whether the page's call was up when sent |
| `viewport` | window `w`, `h` and `dpr` |
| `terminal` | `cols`, `rows`, `font_px`, and its size in pixels (`w`, `h`); null off the play page |
| `screen` | `lines`: the terminal's text, one string per row: up to 200 lines of scrollback, then the screen (its last `terminal.rows` lines); `cursor` `x`, `y` (on the screen) |
| `transcript` | the last 32 KB the game sent the terminal, ANSI codes and all: what scrolled off |
| `picture` | the terminal as a PNG data URL, or "" when too big |
| `regions` | the page's parts as boxes in CSS pixels (`x`, `y`, `w`, `h`, from the window's top left): `topbar`, `menubar`, `playarea`, `stats`, `terminal` (its frame), `screen`, `helper`, `report`, `classic_bar`, `port`, `playbar`, `feedback`, `footer`, each only when shown; and `page` (`w`, `h`: the scroll size; `scroll_x`, `scroll_y`). Gaps, overlaps and overflow read from these, which the terminal-only picture can't show |
| `helper` | the page's helper state, or null before the helper started: `layout`, `skin`, `busy`, `pending` (a Run sent, not yet shown), `report_open`, `report`, `asking` (the item whose questions are open: `id`, `key`, `label`, `asks`, `question`, `answers`, `typed`) and `view`, the last View drawn (`assist/view.go`) |
| `server` | what the server adds: `user_id`, `universe_id`, `time`, `live_call` (the player has a call on this game on this server), `helper_on`, and `events` (null with no call or no helper): the call's last 100 helper records, oldest first, each `{t, kind, data}` where `kind` is `event` (a line of the turn's event stream, `docs/events.md`) or `input` (an Input the page sent the helper) |

## Later

* Skins `futuristic` (sci-fi HUD) and `attac` (from ATTAC's real
  screens, once researched); a SWATH-faithful layout.
* A `twhelp` dialect for Classic: the same items by Trade Wars
  Helper's slash commands (`/x`, `/e`, `/23g`) typed at the game's
  prompt, through the items' stable IDs (the place is marked in
  `assist-classic.js` `key()`; see "Future: slash-commands" above).
* Per-feature switches for the game creator or sysop.
* Charted universes: give the helper the universe map.
* Scripts: built (helper-scripts.md); sharing within a game is next.
* A tutorial mode teaching new players.
* The research list (`helper-features.md`, Later): density-scan
  exploring, probe planning, bust tracking and more.
