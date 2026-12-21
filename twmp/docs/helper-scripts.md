# Helper scripts

Kelvin Helper's errands can be written as Starlark scripts: the
player's own, and the helper's own menu items. The API a script gets
is `assist.ScriptAPI` (`internal/assist/script_api.go`), shown on the
scripts page and what the model is told of the API when it drafts one
(in a game it may also read the player's own data: Trader tools, below).

## Engine

* A script is one more errand (`internal/assist/script_run.go`). It
  runs on its own goroutine, but each builtin sends a request to the
  helper's goroutine and blocks for the answer, so the helper keeps its
  no-locks model. Queries are answered at once; an action becomes the
  errand's next step (so it gets every check a step gets: the density
  scan before a warp, the turn reserve, stopping when hurt); a library
  call runs a built-in errand as a sub-errand to its end.
* There is no allow-list: a script can do anything a player can,
  attacking included (the event API's named actions, from the table in
  `script_actions.go`). What stops it is meta's `stop_on`
  (`script_stopon.go`), a dict over the defaults: `damage` (the ship
  hurt; True), `turns` (spent by the run; 100, 0 for no limit),
  `density` (a scan shows density nothing known explains; False, as
  moves route around a suspect by themselves and an explore goes on) and
  `anomaly` (a scan shows an anomaly or nav hazard; True). Only a sector
  newly suspected stops it. A script with `"damage": False` fights on,
  and its losses mark no hazards. The helper's own scripts stop only on
  damage: their asks say how long they run.
* Esc marks the errand stopped; the script's next builtin raises and it
  ends at a prompt. A library errand under way gets the stop itself.
* Budgets: 2 million Starlark steps, 64 MB allocated and 500 actions a
  run (the helper's own scripts are exempt from the action cap: a
  999-round pair trade is one of them). The interpreter is
  `github.com/canonical/starlark`, a go.starlark.net fork that counts
  allocations in bytes and charges steps by the work an operation does
  (`[0] * (1 << 29)` is many steps, not one), so a script can't build a
  value big enough to take the server down; values the builtins return
  count too. The run requires every function it calls to declare
  itself CPU, memory, time and I/O safe. The helper waits at most 5
  seconds on a script between its calls (a backstop: the step budget
  ends one far sooner). No clock, randomness or I/O.
* Reading a script runs none of it (`script_parse.go`): it is compiled,
  `meta` must be a literal and `main` is found in the syntax tree.
  Compiled scripts are cached by hash. Its top level runs only when the
  player runs it, under the run's budgets.
* Fog of war: queries read only the player's own notebook (`world`).
  The one thing in it the player didn't see is the game's `warp_map`
  (docs/events.md): every sector's warps, which any player can map
  with the course plotter for no turns. The helper keeps it in
  `World.Map` (not saved; the game sends it each session), so routes,
  `path_to`, `sector(n).warps` and `known_map()` (`assist/known_map.go`)
  span the universe. A sector known only from it is still unexplored
  (`seen` False, no port): `explore` and `nearest_unexplored` still
  head for it. Rivals never get the map.
* Replays: actions go through the same action channel as any errand.
  The helper logs each run's script name and SHA-256.

## Format and conditions

A script has a top-level `meta` dict and `def main(answers)`. `meta`
names it and may declare `when` (`at_command` default, `at_port`,
`at_stardock`, `on_planet`), `runs_from`, `sectors`, `stop_on`, and up to 6 `asks` (prompt,
default, choices; the last answer is remembered as the next default, in
the game's notebook, unless `"remember": False`; a `"kind": "sector"`
ask only with `"remember": True`, for a fixed place rather than a
destination; a remembered choice the script no longer offers gives way
to its default). `"kind": "planet"` picks one of the
player's own planets (theirs or their corporation's, from
`world.Estate`), with `"citadel": n` and `"optional": True`; main gets
the planet's record, as `planets()` gives it, fresh at the start of the
run. The View's Ask lists the nearest 30 by stable key (`"4:12"`,
sector and planet number) with `labels` ("Home #12 (sector 4, Citadel
2, 3 hops)"); with more, `search` says the player may type a name,
`#number` or sector to find another. The pick is remembered by key and
falls back to the nearest when that planet is gone. With nothing to
pick the item stays listed, its detail "no planets known", and running
it is refused (`script_planets.go`). The item shows in the Scripts section
only while its condition holds; the helper never travels to satisfy
one. `on_planet` scripts run from the planet prompt.

`when` is the script's main prompt: where it is listed.
`runs_from` (a list of `command`, `planet`, `citadel`, `stardock`,
`computer`, `corp`, or `"any"`) names other prompts it can start from;
its sector conditions still apply. There it isn't listed, so the menu
stays short: one item, More scripts… (`morescripts`), picks among those
that can start here, and the View's `open` then opens the pick's item
for its asks (`script_elsewhere.go`). At such a prompt the helper is
`ready` and the View holds only scripts, reports and settings. The
script adapts: `prompt()` says where it started, `to_command()` runs
the game's `escape` action to the command prompt (sending nothing when
already there; `blocked` at an encounter). An action sent from a
prompt it doesn't start from comes back not ok, `wrong_prompt` (the
helper sends with `elsewhere: fail`); a move or a library errand is
refused before anything is sent. Lint flags a `runs_from` script that
never calls `prompt()`, `landed()` or `to_command()`. Bundled menu items
can have one too (`portable`: Move colonists starts landed).

## The helper's own scripts

`internal/assist/bundled/*.star`, embedded and read-only. The menu
still builds each item (keys, computed defaults, remembered answers)
and checks the answers (`buildErrand`); the item then runs its bundled
script with the resolved values. Most are one library call (`pair(...)`,
`explore(...)`), running the Go errand the menu built. Smart move is
written out with the primitives (`plot`, `scan`, `sector(n).suspect`,
`move`): it flies the game's course and stops next to a suspect. So is Planet bust (`bust.star`, key B, offered
while the ship's info shows Genesis torpedoes and Atomic Detonators
aboard): `genesis(name)`, `land(name=...)`, `destroy_planet()` until
either runs out or experience reaches the target, then optionally
`goto` the StarDock, `buy` the most of each, and `goto` back, while
credits stay above "Keep credits". Make a planet (`genesis.star`, offered
while a Genesis torpedo is aboard or the gear isn't known yet) is one
`genesis(name)` in the ship's sector, so Bridge can run "use the Genesis
torpedo" as a quick order. A run's ending note always says a planet it
made, whatever ends the run. So is Attack (`attack.star`): it sends
what the target needs, round after round, and follows a ship that
flees a warp. Its targets are any trader's, alien's or Ferrengi's ship
here, good or evil; never a Federal ship (`attack(who=...)` naming one
is an error), and its text warns that a good target costs alignment. The game's `left_sector` notice doesn't say where it
went, so it density-scans (free) just before each attack and again
after the ship leaves: the one neighbour whose `sector(n).density`
rose is where it went, and it follows with
`move(n, through_suspects=True)` (the ship's own mass makes that
sector a suspect), judging the sector's safety as it stood before the
rise. When none or several rose, a holo scan (1 turn) settles it if
the ship has a holo scanner; else it stops ("not following: can't tell
where it went (2 sectors changed)"). Its `stop_on` turns off `damage`
and `density`. `genesis`,
`destroy_planet` and `buy` look at the ship's info (`I`, free) after
they succeed, so `gear()` stays current. A request for something the
API can't do at all gets `CANT_SCRIPT:` and a sentence saying why
(`scriptai.CantError`); any other reply without a script stays
`ErrNotScript`. A script's library call builds its errand with the
same `buildErrand`, so menu and scripts can't differ, without changing
the menu's remembered answers.

Probe sweep (`probe_sweep.star`, no key, offered while the ship
carries probes) hunts traders with ether probes. Each probe goes where
`probe_plan(1, skip=...)` says it shows the most sectors the sweep
hasn't (`last_probe()` says what it did show); it reports each trader a
probe sees, stopping at the first unless told not to, optionally stops
when a probe is destroyed (someone's fighters, whose owner gets mail
naming the player), and can restock at
the StarDock while credits stay above "Keep credits": when it runs out
with more to send, and when its last probe aboard went out (the count
asked defaults to all aboard). It lists the planets its probes show
that aren't the player's or their corporation's (Terra aside), and can
stop at the first. `probe_plan`
(`assist/probe_plan.go`, the method in `assist/probeplan`) predicts the
game's own course: 1.03d's plotter searches level by level, each level
in sector-number order, so among equally short courses it takes the one
through the lowest-numbered sector of the level before; a queue-ordered
search picks differently in about one course in six. The helper's own
routes (`assist/routes.go`: `path_to`, hops, the `path` tool) use the
same search over the warps the player knows, with the sectors the
helper keeps out of cut from the graph, so with the warp map and no
hazard in the way a route is the course the game would fly. The port is checked against 290 courses a real 1.03d game
plotted (`probeplan/testdata/courses.json`, avoids included). The
courses from one sector form a tree, so the best n destinations are the
n heaviest chains of its long-path decomposition (exact; a test checks
it against brute force). LaunchProbe's quirks count: a probe dies in a
sector with others' fighters (and the owner learns whose it was), so no
target's course enters one; the destination isn't shown when the sector
before it has fighters of any owner. Weights come from the notebook
(unexplored, dead ends, ports, where traders were last seen; FedSpace
and the StarDock nothing, nor a sector displayed this call: calls take
turns, so nothing has moved there since) and the script may change
them. A never-seen sector is worth four of one seen on an earlier day,
so sweep after sweep from one sector reaches new ground instead of
re-flying long courses through known space. A probe's course can only
end at a dead end, so the weights choose which dead ends: a seen one
gains `stale` (1) a game day since it was last displayed, up to 3
days, so a dead end unwatched for three days is worth a never-seen one
and the sweep goes back to where traders park unseen. The notebook
keeps the game day each sector was last displayed (`shown_day`: up
close, holo or probe; `assist/shown_days.go`), scripts read it as
`sector(n).age`; a sector seen before the notebook kept days counts
from the day it began (`shown_since`). With
`launches`, it also ranks the sectors a few hops away by what the same
probes would show from each; flying there and back is the player's call.

Players read any script, theirs or built in, from the helper's
Reports › Scripts item (key S) and on the scripts page
(`/account/scripts`).

## Players' scripts

Stored per user in `helper_scripts` (`owner_kind`/`owner_id`, so orgs
or a game's shared scripts can come later). The page lists, shows
(read-only source), adds by pasting (checked by `ParseScript` before
saving) and deletes them. No in-browser editor yet.

## Ask (Claude)

With their own Claude API key on the scripts page, the helper's Scripts
section offers "New script" wherever the player is: writing sends the
game nothing, so it is an `anytime` item, usable when the helper isn't
Ready (reports and settings are too). `internal/scriptai` sends the API
doc and the player's goal, never game text (another player's text
could steer the model), to the model the player chose
beside their key: `claude-haiku-5-5`, `claude-sonnet-5-5` (the
default) or `claude-opus-5-5` (`scriptai.Models`, checked on save;
stored in `user_api_keys.model`, cleared when the key is removed). The
draft is shown in full before it can run or be saved; a saved draft is
an ordinary script.

In a game the helper also hands the model the player's own trader data
(the trader tools, below) for a tool phase before the first reply, so
it can pick sensible defaults for asks (a known pair); the script still
reads live state when it runs, and the prompt says so. Repairs come
after, with no more tool rounds. On a script's page there is no game:
no trader tools, and the prompt says no game is attached.

* Prompt (`scriptai/prompt.go`): a rules block, then one cached block
  with the API doc and general 1.03d facts
  (`scriptai/game_facts.md`, the one copy; `bot-playbook.md` links to
  it), framed as background. The player's words go inside
  `<request>` tags as data. Anything but a script to write or change
  gets the reply `NOT_A_SCRIPT`; that, or any reply that calls no
  `write_script`, is `scriptai.ErrNotScript` ("Ask only writes
  scripts."), never repaired or shown. The model hands the script over
  with the `write_script` tool (`source` and a one- or two-sentence
  `summary`: what a new script does, or for a change only what changed
  and why, never a retelling of the script; then assumptions to check); the
  summary is `Exchange.Reply`, cut to 400 characters. Once a script
  passes, the turn ends: no further call to sign off. Each reply is
  capped at `scriptai.MaxTokens` (16,000), each goal or change at
  `scriptai.MaxAsk` characters.
* Requests (`scriptai/api.go`): top-level automatic prompt caching, so
  each tool round and follow-up reads what came before from the cache
  (caches are per key and model, never shared); effort `medium` for
  scripts, `low` for game questions; up to 2 retries of a rate limit,
  overload or server error, backing off from 0.5s (doubling, to 8s, with
  jitter) unless the API asks for a wait. A rejected request (400)
  shows the API's message; every API error is logged with its status,
  type and `request-id`.
* Daily limits, so one player's key isn't spent on much beyond scripts:
  Sysop → Settings "Script asks per player a day" (30) and "Script
  tokens per player a day" (1,000,000; input, cache writes and output
  as the API reports them, cache reads at a tenth, about what they
  cost), per UTC day, in `script_ask_usage`. Each Ask (the
  helper's or a script page's) counts one before anything is sent and
  adds each call's tokens after; at either limit a new Ask is refused
  with "Today's Ask limit is used up".

* Lint (`assist.Lint`, `script_lint.go`) checks a draft without running
  it: it loads (meta a valid literal, `main(answers)`, every name
  defined), each call to a builtin or the script's own function uses
  arguments it has, and main reads only declared asks. Problems go back
  to the model, up to 2 repairs; a draft that still doesn't load is
  refused, other problems left show with it as warnings.
* Conversation (`assist.Exchange`): each script keeps the player's asks,
  Claude's replies and each version of the script, never game text, the latest 10
  (`helper_scripts.session`). A follow-up replays the asks and replies
  (not old scripts, nor the player's own edits as if Claude made them),
  then sends the script as it stands once, inside `<script>` tags as
  data, with the change, so the model changes the current script
  instead of starting over; a script changed
  outside the conversation (pasted, or saved from an older version)
  joins it first. In the helper: "Change draft" while drafting, "Change
  a script" for a saved one. The helper shows it as a chat
  (`Report.Chat`): the HUD's large dialog stays up from the ask to the
  draft, Claude "writing" meanwhile, each script folded under its reply,
  with a reply box for the next change and Run, Save and Discard; the
  classic layout reads the same chat as text rows. On a script's page: the history and a box
  to ask; the new version is shown in full and "Save this version"
  replaces the source (the previous one stays in the history).

## Ask about the game (Claude)

With a key, the helper's Scripts section also offers "Ask" (`Q`, at
the command prompt), as does the scripts page ("Ask about the game").
The question goes in a large box (`long`); the answer is Markdown
(`Report.markdown`): the HUD renders it in its large dialog
(`assist-md.js`), the classic box strips the marks. The
player's question about playing 1.03d is answered on the same key and
model by `scriptai.Answerer` (`scriptai/help.go`):

* Its own rules block (`help_prompt.go`), then the same game facts as a
  cached block. The question goes inside `<question>` tags as data; it
  is sent with, in a game only, the trader tools below; on the scripts
  page the prompt says no game is attached. Anything but a
  1.03d gameplay question gets `NOT_ABOUT_THE_GAME`, shown as "Ask
  about the game only answers questions about playing 1.03d."
* Tools `search_guides(query)` and `read_section(guide, section)` over
  the period guides (`archives/guides` `Index`: sections and BM25),
  their results framed as data. At most `scriptai.MaxToolRounds` (4, trader tools included)
  rounds; the call after them has `tool_choice: none`, so it answers.
* The answer is a few short lines, then `Sources: guide/section, ...`.
  Sources become links (`guides.Section.URL`, the vault's guide page
  anchored at the section) only for sections the tools returned for
  this question, at most 3. The helper shows it as a report with
  `links`.
* Limits: Sysop → Settings "Game questions per player a day" (50),
  counted in `script_ask_usage.questions` once per question however
  many tool rounds; every call's tokens count toward the shared
  "Script tokens per player a day".

## Trader tools (Claude, in a game)

In the helper (a game attached), both Claude items get read-only tools
over the player's own data, `assist.TraderView`, which the helper
answers on its own goroutine from its notebook
(`assist/trader_view.go`, `scriptai/trader_tools.go`):

* `my_status`: sector, prompt, turns, credits, fighters, shields, holds
  and cargo, colonists, ship type, scanner, probes, the StarDock if
  known, alignment, experience (the player's status events).
* `ports_near(sector, max_hops)`: known ports within `max_hops` (default
  3, at most 10) over known warps around hazards: class, trade pattern,
  hops, the last report seen and its age.
* `known_pairs(near, max_hops)`: known pairs with `unsure` and hops.
  (Scripts get the same from `pairs()`, with `.low`, and port stock
  from `sector(n).port.stock`; `pair()` returns reason `low` when a
  port ran low, before starting or part way.)
* `path(from, to)`: the shortest known route around hazards, through
  suspects only if there's no other, listing suspects and sectors never
  seen up close.
* `known_warps(sector, max_hops)`: the known map within `max_hops`
  (default 3, at most 10), nearest first: each sector's warps, hops and
  `seen` (`known_map()` for scripts).
* `probe_plan(n, launches)`: a script's `probe_plan(n)` from where
  the ship is, default weights: value, sectors, `exact`, targets best
  first (sector, path, shows, new, gain), and with `launches` (hops)
  the launch sectors nearby ranked. Cut to fit by halving launches,
  then targets (`launches_more`, `targets_more`).
* `hazards()`: hurt, avoided and today's suspected sectors.
* `victory()`: the game's win rules as its page shows them (day,
  length, days left, endless, result, each win that is on with its
  target and hold days) and the player's own progress toward each
  (`you`: value, share, what it was counted from), measured with
  `victory.Measure` on a standing built from their status, bank, own
  planets (not corporation ones) and own fighters, never the referee's
  census (`assist/game_view.go`).
* `rivals()`: other traders as the player was shown them, each by a
  handle (`you`, `rank N` by the latest rankings, `trader A`...),
  never a name: the rankings What happened lists (experience,
  alignment, corp, ship type), the Daily Log's bulletins (kind and win,
  who found by trader name), the Daily Journal (kinds only;
  announcements left out, being a player's words), ships and fighters
  the session saw, and who hurt the player (`assist/rivals_view.go`).
* `estate()`: corporation, bank (as last seen), gear, times blown up,
  the player's planets (no names) and their own fighters in space,
  kept in the notebook from the `deployed` listing, deploys, sector
  displays and the mail (personal fighters only; `assist/estate_view.go`).
* `last_runs()` (writing only, not game questions): up to 3 runs, this
  session, of the conversation's scripts, matched by source hash and
  marked `latest` or `earlier` (`assist/runlog.go`). Each has how it
  ended (kind, reason, note), actions, turns used, its action and errand
  calls with results (the first 10 and last 30; `steps_skipped` counts
  the middle) and its last 10 `status()` lines. Built from the helper's
  own results only, never `Done.Error`. Kept in memory, the last 6 runs
  of any script, not saved. The prompt says to call it when a run
  misbehaved, fix the cause it shows with the smallest change, and add
  `status()` lines instead of guessing when it shows none. A run of
  the draft that ends reopens the draft's chat with a `run` line
  saying how it ended.

`victory` and `rivals` read the game's public record through
`Options.Game` (`web/play_game_record.go`): rules, day and result,
the latest standings, the last 20 bulletins and 30 news entries.
For a question about winning the Ask prompt says to read them with
`my_status`, compare the wins by what is missing and its cost in
turns, credits and days left, weigh rivals' known progress, name one
plan (up to 6 lines), and say when the view is partial.

Fog of war: only what the player's session showed, or their own state,
plus the game's warp map (warps only, as above) and the game's public
record (what its pages show every member); never data files,
other players' records or the census. No game text
either (no port, planet or trader names), since another player could
have written it to steer the model. Results are compact JSON in
`<trader_data>` tags, framed as data, cut to 4,000 bytes (lists halved,
`more` counts what was cut). They count toward the same tool rounds. On
the scripts page there is no view: the tools aren't declared. The
scripts page says what Claude sees; the helper's dialogs don't repeat
it (players found it noise).

Keys are sealed with AES-256-GCM under a key derived from
`TWMP_SECRET_KEY` (at least 32 characters), with the user and provider
as additional data; only the last 4 characters are stored in the clear
and shown. Without the secret, keys and Ask are off. Keys are never
logged.
