# TradeWars II / QuixPlus (Pascal, WWIV chain)

The original Turbo Pascal 3 source and data of "TradeWars 200/QuixPlus":
Lord Darkseid's 1986 Pascal conversion (Apokolips BBS, Central Texas) of
Chris Sherrick's BASIC TradeWars, with later changes by Sorcerer, Supreme
Dalek, The Omega Man and Preston Stroud, Quixotic Software (10/20/87) and
Dan Wright (WWIV 4.0 port, 4/22/88). tw runs the compiled `TW2.COM` in
its DOS emulator as version `tw2-pascal` (`internal/game/versions_tw2pascal.go`):
`archives.FS` embeds the program, overlays, data files and screens, which
are installed as loose files (the screens into `GFILES\`, as the source
names them).

## Origin

Downloaded 2026-11-29 from the SourceForge project "tradewarsc"
(<https://sourceforge.net/projects/tradewarsc/files/original%20source/>),
whose author ported it to C (TWC). Files kept byte-for-byte:

| File | SHA-256 | Notes |
|---|---|---|
| `tw40-source.7z` | `bb507d43031784b7638c6c76817ee556e03b829d468df7a68157d8274ed63d5b` | Extracted source/binary set, as uploaded |
| `sourceforge-readme.txt` | `1ae79fe6c4ef200a8eabdd421a2546727285f5177c4d1b93c7b9abd530433172` | The uploader's notes (`readme.txt`) |
| `SOURCE/` | see below | Contents of `tw40-source.7z` |

The same folder also holds `tw40.zip` (sha256
`e93945353c2247dc426974bcf8c995caf1290ba446d9106421dc9ef3ead545f5`), the
JAR-compressed archive the 7z was extracted from, and `jar102x.exe`; they
are not copied here.

Key files in `SOURCE/` (all dated 2016-02-15 by the upload):

| File | SHA-256 |
|---|---|
| `TW2.PAS` | `82074159e7d3a2d36e5fd472b02b00b461de54d1ac11c6f0595db1463f1b8475` |
| `TWOVER.PAS` | `31a93a633a0619df968420d35fd86b5abc6d25fd559b857c9d023df7f02a7d3b` |
| `TWMAINT.PAS` | `6bd4dd343e9797b4be3aba85712db895ad5e9af6743531654ec973715ddab827` |
| `COMMON.PAS` | `000d8933e61cea4de961903644b8e7cebb4589a1a789e5c74473abe8cd0b807a` |
| `TWEDIT.PAS` | `50c0cb001d9fc5f5d50d4c301e39eb2ad14ddc09f97d1b40d8af45761829ed6f` |
| `TEDIT.PAS` | `89dc3fc66f07625a95e9bc162633a047c604005819627678927e61f181a4bf78` |
| `TW2.COM` | `47020bdecefd731d2f93cf6325edb736bc001abb2c8378d51adbd8ac791e64cf` |
| `TWDATA.DAT` | `6c4deaca8a3b1bbd4069ea0fd40d9f3f2ae3f3deebc2a5ba24784397762ed139` |

## Contents

- `TW2.PAS` (main program), `TWOVER.PAS` (overlays: log-on, computer, port,
  combat, planets, help), `TWMAINT.PAS` (daily maintenance), `COMMON.PAS`
  (WWIV 4 chain I/O glue). Compiled with Turbo Pascal 3.0 into `TW2.COM`
  plus overlay files `TW2.000`-`TW2.005`.
- `TWEDIT.PAS`/`TWEDIT.COM` and `TEDIT.PAS`/`TEDIT.COM`: sysop editors.
- `TWDATA.DAT`: the universe (200 sectors, 70 ports, 50 planet slots, 150
  player slots), shipped as a snapshot of a running game.
- `TWSMF.DAT` (player messages), `TWOPENG.DAT` (news), `*.MSG` (screens),
  `TW2.DOC` (history and setup), `TWINSTR.DOC` (player instructions),
  `TWMAP200.DOC` (map notes).

## Known bugs in the original

Found while writing a (since retired) statement-by-statement Go port of
the Pascal source:

- **Maintenance can hang.** The Romulan movement loops in TWMAINT.PAS can
  spin forever (TW2.DOC: "the only thing to do is ALT-CTRL-DEL").
- **TWSMF.DAT compaction.** Maintenance copies an uninitialised record when
  TWSMF.DAT exists but is empty, and crashes (ERASE of a missing file)
  when it does not exist.
- **`value()`** on a number that fails to parse twice (e.g. "40000")
  returns an uninitialised local.
- **Debug output.** Maintenance WRITELNs debug lines ("3", "Entering
  Repeat #1", ...) to the player.
- **Dates.** COMMON.PAS's `date` has a two-digit year, and getdate compares
  it with the base year 1986, so the game's day number is just the day of
  the year. At New Year it drops from 365 to 1: players last on in
  December are told they "won't be allowed on for another ... day(s)" and
  daily maintenance does not run again until the day number passes the
  last run's.
- **Mines.** When a mine destroys a ship, enterroom writes the stale ship
  record back over the dead one, so the player is still alive next time
  but no longer in the sector's ship list. If other ships are in that
  sector when he logs on again, removeship walks off the end of the list
  and the session aborts with I/O error 91.
- Planet updates set the day number `d` to 0 when the elapsed time is
  negative (the code meant `DIM`), then grow stock by a negative amount.
- Taking negative amounts from a planet, taking fighters that belong to
  someone else with F, Romulan cattack never firing (it checks for fighter
  owner 1), "1" in a command reading a second key, the second "Are you
  absolutely sure" Y/N read even after answering N, and the missing
  GENEBOOM.MSG ("File not found.").
- Typeahead while a .MSG file is being shown is swallowed by `wkey`, and
  an input line finished more than 300 seconds after it was started hangs
  the caller up (input1's idle check).
- TW2 never calls RANDOMIZE, so every session starts from the random seed
  baked into TW2.COM (`$2E024489`; Turbo Pascal 3's generator is
  `seed := seed*129 + $361962E9`).
- The shipped TWDATA.DAT is a snapshot of a running game (players, ships
  and negative planet resources included; the distribution README asks the
  sysop to fix those with TEDIT). There is no universe generator.
