# Sysop edits for TradeWars 2002 v1.03d

What a 1990s sysop could change in a 1.03d game, where each thing lives,
and how twvault changes it. Findings from December 2026, checked against
the stock release (TW2002.EXE 08-19-92) on the emulator.

## Data files: edit freely

The game reads these at run time. Changing them is what TEDIT and the
period add-ons did, and needs no change to any program.

| Edit | File | Package / status |
|---|---|---|
| Game settings (turns, starting stake, corps, FedSpace, photons, Ferrengi and alien odds) | TWDATA.DAT general record | `internal/tw103d/settings` |
| Ship class stats: the four costs, max and starting holds, fighters, shields, combat odds, mines, beacons, genesis, photons, fighters per wave, scanner and TransWarp fitments, turns-per-warp | SHIPSTAT.DAT, 16 × 45 bytes | `internal/tw103d/ships` (stats.go) |
| Ship catalog pages (picture and description per class) | SHIP1.ANS … SHIP15.ANS | not built |
| Title, welcome and scene screens | TWHELLO*.ANS, TWHELLO.MSG, other *.ANS | not built |
| Menus and help text | MENUFILE.TXT | not built |
| Ferrengi, aliens, ports, planets, mail, daily log | FERRENGI.DAT, ALIENS.DAT, TWDATA.DAT, TWSMF.DAT, TWOPENG.DAT | layouts in TWFiles (see `twmp/docs/rivals-and-fun.md`) |

SHIPSTAT.DAT follows "TWFiles Version Two". BIGBANG deletes it and it
is back, with the stock values, once setup (BIGBANG, then EXTERN) has
run; after that, neither a game session nor EXTERN rewrites it. `TestShipEditsReachTheGame` (internal/game) writes new Merchant
Cruiser stats and the game's ship catalog shows them. The catalog is
the only place checked; that the game also enforces the new limits in
play (e.g. refuses fighters over the new maximum) is assumed, not tested.

## Inside the programs: patch a copy, opt-in

### Ship class names (built)

The names are a Turbo Pascal typed constant, `array[0..15] of
string[22]`, in a unit linked into three programs:

| File | SHA-256 (stock) | Table offset |
|---|---|---|
| TW2002.EXE | d81e91e5…7b9513 | 0x14D96 |
| TEDIT.EXE | 4a59b79a…888145 | 0xF2A6 |
| EXTERN.EXE | a63e0960…087157 | 0xC2D6 |

Each slot is 23 bytes: a length byte and up to 22 characters, stored
with TradeWars colour codes, e.g. `~cMerchant Cruiser~5`. Keeping the
codes leaves 18 visible characters. A rename changes the length byte and
the bytes inside its slot, so no file changes length. The slots are in
initialized data with no relocations, the MZ checksum is 0 (DOS ignores
it), and nothing in the game checks its own bytes. TW2002.OVR (a Turbo
Pascal "FBOV" overlay) holds no copy of the table.

The game stores class numbers, not names, in its data files, so a rename
shows wherever the table is used: christening, ship info, the catalog's
list, sector displays and mail. Stock names remain in two overlay
sentences ("A Scout Marauder can only carry a Density Scanner", the
Corporate Flagship rule), in SHIPn.ANS catalog pages, MENUFILE.TXT and
the docs.

`ships.PatchNames` patches only files whose hash is the stock one (no
stacking, nothing else touched), keeps each class's colour, and refuses
names with `~` (colour codes) or `(`, `)` and `,`, which the sector
display puts around ship types.

### Other limits (not built; proposals)

| Limit | Where | Patchable? |
|---|---|---|
| Universe size, 1,000 sectors | Immediate `1000`s in BIGBANG, TW2002 (EXE and overlay), EXTERN and TEDIT (about 20 code sites by a rough byte search), and TWDATA.DAT's fixed regions (sectors start at a fixed offset; ports and planets follow) | Hard. Shrinking means finding every loop bound and `Random(1000)` site in code, in four programs and an overlay, while keeping the file layout. Weeks of disassembly with a real risk of subtle bugs |
| Number of ship classes, 16 | Array bounds in code and data in every program; SHIPSTAT.DAT size | Not feasible without rewriting code |
| Turns per day, 9,999 | TEDIT's input limit; the field is 16-bit | Data file (route a) up to 32,767; no patch needed |
| Planets per sector, corp size | TWDATA.DAT settings | Already settings |
| Text in the overlay (messages) | TW2002.OVR, Pascal strings | Same-length patches only, or in-slot shorter ones; overlay sections are offset-addressed, so lengths can't grow |

## Design: patched programs as an engine feature

* A patch set is data plus the stock hashes it applies to, applied to a
  copy of the programs once, before a universe is first saved
  (`ships.PatchNames` is the only one so far). The stock install is
  never changed; unpatched stays the default.
* The universe keeps the patch set's inputs (twmp stores the renames in
  `universes.ships`) and, because twmp zips the whole game directory as
  the universe's initial blob, its own patched programs. Every session,
  replay and fork runs the programs in that directory.
* Determinism and replay: a recording's `dir_sha256` covers every file
  in the game directory, programs included, so a replay or fork can only
  start from the exact patched copy it was recorded against. The patch
  changes no input the program observes, so no new journal entries are
  needed (`docs/replay.md`).
* Event stream: twtext reads ship types as free text (`Ship Info`,
  sector `in Ship (Type)` lines), so renamed classes flow into
  `ship_type` unchanged. That is why names can't contain brackets or
  commas. Nothing in internal/events or twmp keys on a class name; the
  "Escape Pod" notices come from overlay sentences the patch doesn't
  touch.
* Automations and bots must not match class names. A future need for
  the class (e.g. "is this a Scout Marauder?") should come from the
  player's own SHIPFILE.DAT record (class number), not the name.

## Display-only renames (route c): not recommended

Rewriting names in the terminal output instead of the program would
leave the program authentic but split what the player sees from what the
program printed: the event stream (parsed from the program's output)
would carry stock names unless the rewrite ran before the parser, the
recording would replay stock text, and every place that shows text
(clips, replays, the helper) would need the same filter. It is also
fragile (names wrap across lines and colour codes). Patching the name
table is smaller, exact and replays for free.
