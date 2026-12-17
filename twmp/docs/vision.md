# twmp: product vision

This brief records the current thinking for twmp, so agents building it
start from the same picture. The boundary, storage, deployment and
account rules in `twmp/CLAUDE.md` still apply and take precedence.

## What it is

twmp is server-hosted, turn-based multiplayer TradeWars 2002 v1.03d,
played in the browser. Players join small universes (by invite, or from
a public list) and take turns one at a time, as callers did on a
single-node BBS door. The original 1991 game binary runs unmodified on
twvault's emulator, on the server, so the server is authoritative and
players can't tamper with the game files.

What makes it worth building is what a live game server can't offer:
watching replays of the key moments, sharing clips (e.g. the moment your
base was destroyed), and starting a private "play from here" game from any
moment to try for a better result.

## Audience

* People in their 40s to 60s who played TradeWars on BBSes, many of whom
  haven't touched it in about 30 years. Don't design for new players.
* Approachable: a fast, low-friction path to the nostalgia hit. One click
  from an invite or an "it's your turn" email to playing.
* People find change and busy screens confusing. Keep it simple, with one
  main action per screen and plain words.
* Desktop first, around 1280 to 1440px wide. Mobile is deferred.
* Readable: large text (at least 18px body), high contrast, big click
  targets.
* Authentic: the 80x25 ANSI terminal is the experience. Modern UI around
  it stays quiet. Gentle reminders for rusty veterans, framed as "the help
  screen you used to print out", instead of tutorials, onboarding, badges
  or gamification.

## Core experiences (v2 mockups)

The mockups are static HTML in `/home/mrdon/dev/twvault/dist/` (gitignored,
on Don's machine): open `index.html`. Screenshots are in
`dist/screenshots/`. The `v2-*` set is current; `v1-*` was rejected as too
busy.

Navigation has three items, always in the same place: **My games**,
**What happened**, **Account**.

1. **Join:** an invite link shows the ANSI title screen, a name and email,
   and one "Join the game" button. Then the screen setup picker.
2. **My games:** a short list. The game where it's your turn has one big
   **Play** button. Others show their status, e.g. "Waiting for Zed: your
   turn in about 3 hours". Starting a new game takes few choices, with
   sensible defaults.
3. **Play:** the terminal, large and centred. Only a quiet top line: game
   name, turns left, **Leave game** (hang up, so the game saves).
4. **What happened:** news since your last turn as a plain list, styled
   like the game's own Daily Log. Each item has **Watch** and **Make a
   clip**.
5. **Replay:** the terminal replaying the real game, with Back, Play and
   Forward and a list of key moments. Two actions: **Send to a friend**
   (makes an animated GIF or MP4 clip of the chosen moment, to download or
   link) and **Try it yourself** (play from here).
6. **Account:** name, email, "email me when it's my turn", screen setup.

## Screen setup themes

Players choose how the screen around the game looks, the way Gmail offers
themes. The picker has big preview cards in two rows, one click each. It's
shown once after joining and is available later from Account:

* **Terminal program:** the look of the window around the game. Built in
  the mockups: Telix (default), Telemate, Qmodem, Terminate, ZOC, CRT,
  HyperTerminal. "Coming soon" because no reference was found: Procomm
  Plus, NetTerm.
* **Helper:** how the helper tools appear.
  * **TWX Proxy** (default): minimal. Just the terminal. The helper menu
    opens inside the terminal on a hotkey (`$`), drawn in ANSI with TWX's
    `Main>` prompt style.
  * **SWATH** and **ATTAC**: their own window layouts around the
    terminal. They replace the terminal-program choice, as they did back
    then.
  * "Coming soon": TW Helper, J-TWAT.

A theme is a skin and layout only. Every theme reaches the same
automations. Built so far, in Kelvin Helper (`docs/helper.md`): three
layouts (the `$` command menu, a panel beside the terminal, minimal
buttons) and two skins (Windows, BBS).

## Automations

These are helper features, in the tradition of SWATH and TWX scripts:
pair trading, exploring, buying down a port, plus read-only helpers
(ports you've seen, best pairs you know, a path to a sector, your notes).
They run on twvault's event stream and input channel. A running
automation shows a small status line, e.g. "Pair trading 83 ⇄ 996: round
3 of 10, +8,400 cr. Press Esc to stop". They must play by the same rules
as the player, using only what the player has seen. The first ones
are built: see `docs/helper.md`.

## Multiplayer model

* Turns are one at a time per universe, holding a lease. When you hang up
  or a timeout passes, the next player gets an "it's your turn" email.
  1.03d is single-node, so a universe needs at most one running emulator.
  Idle universes are just stored files.
* Universes are small, and their owner picks who can find them:
  private (joined through its invite link, which the owner can see,
  replace or revoke any time) or public (listed on **Browse games**, so
  anyone signed in can join an existing game). Each is still a small
  game run by its owner, not a public competitive server, which keeps
  moderation load, abuse and flooding down.
* Creating a universe takes a name, the visibility, a few TEDIT
  settings and optional period sysop add-ons; the server runs BIGBANG
  and stores the result as the universe's initial blob.
* The creator also decides, with two switches (both on by default;
  changeable any time), whether players get Kelvin Helper, the built-in
  helper, and whether they may play through a period helper. A player
  who hasn't chosen gets Kelvin Helper when it's allowed. Playing
  through a period helper, the turn shows the helper's PC, wired to the
  game by null modem (twvault's `game.Helper`), and its files (the
  player's own map of the universe) are saved per player and game
  between turns. Only the latest Trade
  Wars Helper (8.8) is offered; `internal/helpers` registers more.
* Nightly maintenance (EXTERN: aliens, Ferrengi, port regeneration) runs
  between sessions on the server's schedule.
* While waiting, players can read What happened and watch replays.

## Replays, clips and play-from-here

* Every session is recorded. A replay re-runs the real game binary from a
  real snapshot with the recorded inputs; nothing is reconstructed. See
  `docs/replay.md` (`twvault --record`, `twvault replay`, `--fork`).
* Highlights are tagged automatically from L2 events in `docs/events.md`:
  attacks, fighters destroyed, planets captured or destroyed, busts, big
  trades.
  A ship destroyed or a planet captured takes in the fight before it.
  A highlight (its viewer and GIF) plays paced: each screen shows at
  least 0.3 s and pauses shrink to 1.5 s, so a fight a helper ran
  through in a few timer ticks plays out (`replays/pace.go`).
* Fog of war: during a game you can replay only your own sessions. The
  full interleaved view of everyone unlocks when the game ends.
* The rule for what a player sees of others while the game runs: what
  the game shows every player anyway, plus what another player chose to
  share. What happened shows the game's own Daily Log and trader
  rankings (read after each call, rivals' moves included, from what the
  game displays, never from other players' records; `internal/news`),
  with movement since
  your last turn. A player can publish one of their highlights to the
  game: members see it in the feed, and a public game shows it to
  anyone, signed out too, as its moment only, never the rest of the turn.
* Clips are rendered to animated GIF or MP4 for sharing with old BBS
  buddies. Players choose their own: the viewer's scrub bar has start
  and end markers (I and O), at most 60 seconds apart, over one of their
  own turns; a highlight opens with its window already marked, else a
  15-second span, and watching it stops at its end. In a long turn the
  bar opens zoomed in on a few minutes, with an overview of the whole
  turn under it (Z toggles). A saved
  clip is a highlight like any other (GIF, share link, publish), and
  shows only its own range. Seeking redraws the stored screen output in
  the browser; nothing runs the game again. When saving, the clip's
  maker picks export filters for its GIF, as when posting a picture: a
  modem speed (14.4k, 9600, 2400), a 2x or 4x time-lapse, cutting dead
  time, an amber or green screen, and CRT scanlines, with a still and
  the GIF's length to preview (at most 2 minutes). They are stored with
  the clip; viewers can't change them, and the replay itself is never
  filtered.
* Play from here: fork any moment into a private copy and play on. It
  never affects the real game.
* Shared savepoints, "can you do better?": a player bookmarks a moment
  with a note. Others open it as a private fork with that player's ship,
  credits and known map, and their attempts become replays that can be
  compared. This replaces undo; nobody rewinds their own live game.
* Rewinding a live game was considered and rejected: it invites save
  scumming and leaks knowledge. At most, both players could agree to take
  back a session, and that is not planned.

## Bots

Computer rivals with personalities (e.g. "Krell the Raider", "Madame Oro
the Trader") fill sparse universes. They take their daily turns through
the same input channel and events as automations, mail taunts, and play
fair. Lower priority than the core experiences. Research behind this
(what makes AI rivals fun, a between-session game master, 1990s sysop
add-ons, data file layouts): `docs/rivals-and-fun.md`. Player types,
core loops, paths to success, the season antagonist and server-enforced
rules: `docs/player-research.md`.

## Engine capabilities already in twvault

These are on `main`; read the docs before using them:

* `docs/events.md`: the event stream. Turns with the rendered screen and
  prompt kind; L2 `status`, `sector`, `port`, `msg` and `notice` events.
  Also the input channel: `send` with `wait_for`, `timeout_ms` and
  `abort`. twmp must consume events through this schema, not by parsing
  terminal text.
* `docs/replay.md`: deterministic recording and replay, and `--fork`.
* Not built yet (add them to twvault as general engine features, never
  inside twmp):
  * full mid-session snapshots, for fast seeking and keyframes;
  * recording multi-node sessions;
  * GIF/MP4 rendering of a replay;
  * Win32 (3.x) support.

## Not in scope or parked

* Simultaneous turns merged afterwards: clever, but it makes a worse
  copy of 3.x.
* A public competitive server, or cosmetics for sale.
* A single-player-only product. Single-player/bot universes may come
  later on the same core.
* Mobile layouts (later).
* v3.x/TWGS support. The schema allows it, but 1.03d comes first.

## Suggested build order

1. Universes and invites: create a universe (runs the game's setup), an
   invite link, join, choose your trader name.
2. Play in the browser: server-run emulator per active universe, terminal
   over WebSocket, turn lease, Leave game, "it's your turn" email.
3. Record every session (blobs per `twmp/CLAUDE.md` storage rules) and
   tag highlights from events into Postgres.
4. What happened and the replay viewer.
5. Clips (needs GIF/MP4 rendering in twvault) and play from here.
6. Screen setup themes, starting with Telix + TWX Proxy.
7. Automations, then bots.
