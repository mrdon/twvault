# twvault

Play the classic **TradeWars** BBS door games, and the space-trading
doors that came before and after it, in the terminal you already use. It's
one binary with no DOS, DOSBox or setup needed. The original 1990s DOS
programs run unmodified on a built-in x86 emulator, which also emulates
the BBS around them: drop files, the serial port and nightly maintenance.

**Play in your browser at <https://twvault.twdata.org>**, or download the
binary below for the full experience, sysop tools included.

For multiplayer, [TW Kelvin](twmp/README.md) hosts TradeWars 2002 v1.03d
games that players take turns in, one caller at a time, as on a BBS.

## Gallery

![The version picker](docs/screenshots/picker.png)

<table>
<tr><td align="center"><img src="docs/screenshots/gallery-tradewars-2002.png" alt="TradeWars 2002 (1998)" width="100%"><br><sub>TradeWars 2002 (1998)</sub></td><td align="center"><img src="docs/screenshots/gallery-tradewars-2.png" alt="TradeWars 2 (1988)" width="100%"><br><sub>TradeWars 2 (1988)</sub></td><td align="center"><img src="docs/screenshots/gallery-yankee-trader.png" alt="Yankee Trader (1994)" width="100%"><br><sub>Yankee Trader (1994)</sub></td></tr>
<tr><td align="center"><img src="docs/screenshots/gallery-galactic-empire.png" alt="Galactic Empire (1997)" width="100%"><br><sub>Galactic Empire (1997)</sub></td><td align="center"><img src="docs/screenshots/gallery-ultimate-universe.png" alt="Ultimate Universe (1995)" width="100%"><br><sub>Ultimate Universe (1995)</sub></td><td align="center"><img src="docs/screenshots/gallery-star-trader-1000.png" alt="Star Trader 1000 (1994)" width="100%"><br><sub>Star Trader 1000 (1994)</sub></td></tr>
<tr><td align="center"><img src="docs/screenshots/gallery-galactic-warzone.png" alt="Galactic Warzone (1990)" width="100%"><br><sub>Galactic Warzone (1990)</sub></td><td align="center"><img src="docs/screenshots/gallery-tradewars-2001.png" alt="TradeWars 2001 (1988)" width="100%"><br><sub>TradeWars 2001 (1988)</sub></td><td align="center"><img src="docs/screenshots/gallery-tradewars-ii-quixplus.png" alt="TradeWars II QuixPlus (1988)" width="100%"><br><sub>TradeWars II QuixPlus (1988)</sub></td></tr>
</table>

The original sysop tools run full-screen too, like TradeWars 2002's TEDIT:

![TEDIT, the TradeWars 2002 sysop editor](docs/screenshots/tedit.png)

## Install

Download the binary for your platform from the
[latest release](https://github.com/mrdon/twvault/releases/latest)
(Linux x86_64/arm64, macOS universal, Windows x86_64) and put it on your
`PATH`. Everything the games need is inside it, and it works offline.

## Play

```bash
twvault                       # pick a game and version from a menu
twvault --list                # every game and version
twvault --mode 1.03d          # skip the menu
twvault --mode 1.03d --user alice   # play as another trader (default: $USER)
```

Set `TW_1X_KEY` to a TradeWars 2002 v1.x registration code and the menu
also offers registered copies of 1.01, 1.03 and 1.03d (`1.01-reg` and so
on), each with its own universe. 0.98 predates 1.0x codes; set
`TW_0X_KEY` to a 0.9x code for a registered 0.98. For the 2.0 wide betas,
set `TW_2X_NAME` to the BBS name a v2 code was issued for and `TW_2X_KEY`
to the code. The browser version offers them too when `twweb` runs with
them set; they are then readable by anyone who loads the page.

The first time you play a version, it is unpacked and its own setup
program creates the universe. You watch the program's screen while it
works. The nightly maintenance runs the same way, once a day. Press
**Ctrl-]** to hang up: the game saves and exits, just as it did when a
caller's modem dropped carrier.

## Playing with a period helper

Players of the day often ran a *helper*, a terminal program that sat
between them and the modem, mapping the universe as they flew and
typing routine commands for them. twvault can put you at such a PC:

```bash
twvault --mode 1.03d --helper twhelp90   # Trade Wars Helper 9.0 (1995)
```

Seven releases of Trade Wars Helper are included, from 4.0 (February
1993) to 9.0 (November 1995): `twvault --list` shows them. The 1993
releases before 7.2 know only TW 1.03; 7.2 onward also read the 2.0
betas.

The helper runs on its own emulated PC, its modem port (COM2) wired to
the game's COM1 like a null-modem cable, and you see that PC's screen.
The game answers once the helper takes the line. Quit the helper (`/q`
in TWHELP) or press **Ctrl-]** to hang up. It's the unregistered
shareware copy, so registered-only commands are refused, as they were.
`twvault --list` shows the helpers and the games each works with.

## Sysop add-ons

BBS sysops rarely ran TradeWars as it shipped. They added third-party
programs to the nightly event that roamed the StarDock, paid bank
interest, scattered rogue fighters or set new monsters loose. twvault
can run these too, on TradeWars 2002 1.03 and 1.03d:

```bash
twvault --mode 1.03d --mods roamsd,twbank,events   # from now on, on this game
twvault --mode 1.03d --mods none                   # back to the plain game
```

The choice is kept with the game. Each add-on is unpacked from its
original archive into the game's directory and runs after EXTERN in the
daily maintenance. A few also run after each session (TW Events, TW
Missions). `twvault --list` describes them all.

| Add-on | What it does |
|---|---|
| `roamsd` Roaming StarDock (David Proper, 1993) | moves the StarDock every night |
| `twbank` Galactic Bank Interest (Proper, 1992) | 1-5% a day on bank accounts |
| `fedfite` Federation Fighters (Jerry Woody, 1993) | Federation toll fighters in a random sector |
| `portdef` Port Defenders (Woody, 1993) | toll fighters guarding a random port |
| `rogue` Rogue Mercenaries (Proper, 1992) | rogue fighters in a random sector |
| `rmsg` Random Message (Woody, 1993) | messages to traders from the Feds and Ferrengi |
| `warpfail` Warp Fail (Proper, 1992) | a wandering black hole that cuts a sector's warps |
| `crystal` The Crystalline Entity (Proper, 1993) | eats colonists on a random sector's planets |
| `meteor` Meteor Showers (Proper, 1993) | kills colonists, leaves ore |
| `restock` Port Restocker (Jim Harding, 1993) | restocks ports every 14 days |
| `romulan` Romulan (William Counts, 1993) | turns a Ferrengi into a Romulan warship |
| `hooman`, `hoomlite` HooMan! (Patrick Powers, 1993) | randomizes the Ferrengi and adds three brutes |
| `events` TW Events (Brandon Bannerman, 1993) | random universe events |
| `missions` TW Missions (Bannerman, 1993) | missions for traders, with rewards |
| `wartax` Ferrengi War Tax (twvault's own, 1.03d) | ends the login tax once Ferrengal is taken |

Romulan and the two HooMan! versions all rewrite the Ferrengi, so only
one of them can be used at a time. They are the unregistered shareware
copies, so some stop for a while with a registration nag (Romulan
for 15 seconds, TW Events for 10). Add-ons change the game's files
outside play, so the daily maintenance that runs them is not part of a
session recording (see [docs/replay.md](docs/replay.md)).

## Sysop tools

```bash
twvault tool --list --mode 1.03d
twvault tool edit  --mode 1.03d   # the sysop editor
twvault tool reset --mode 1.03d   # a brand-new universe
twvault tool nextday --mode 1.03d # move the game on to tomorrow
```

`nextday` moves the game's own calendar on a day and runs that night's
maintenance and add-ons, so your next game starts with a fresh day's
turns; the web page's **Next day** button hangs up, does the same and
calls back. Only the game's calendar moves, never the computer's.

Tools and play lock each other out.

## Terminal tips

Use a truecolor terminal of at least 80×25. A VGA font such as
*Px437 IBM VGA 8x16* from the
[Ultimate Oldschool PC Font Pack](https://int10h.org/oldschool-pc-fonts/)
looks the most authentic. Colours are sent as the exact VGA palette, so
your terminal theme won't change them.

## Games

- **TradeWars 2002** (Gary Martin / Martech Software, 1990–98): 0.98, 1.01,
  1.03, 1.03d, 2.0 wide betas 1–8 and A (+ A patch 1), 3.01, 3.02, 3.04,
  3.05, 3.08, 3.09
- **TradeWars 2002 v3.34b** (John Pritchett / EIS, 2012): the 32-bit Windows
  game from the TradeWars Game Server (TWGS) 2.20b, run without Windows or
  TWGS on twvault's own Windows emulator, as an unregistered TWGS runs it.
  Set `TWGS_KEY` to your TWGS registration key (the site name) and the
  menu also offers `3.34b-reg`, registered to it, with its own universe.
  Unlike `TW_1X_KEY`, the browser version never gets it.
- **TradeWars 2001** (Gary Martin, 1988): 1.2
- **TradeWars 2** (Chris Sherrick & John Morris, 1988–93): 6.10, 10.0,
  10.20, 11.14, 11.20
- **TradeWars II QuixPlus** (Pascal TradeWars II, 1988)
- **Yankee Trader** (Alan Davenport, 1990–94): 1.0, 2.0, 2.8 beta, 3.0,
  3.1, 3.2, 3.6
- **Galactic Warzone** (Scott M. Baker, 1990): 6.1, 7.5, 7.6
- **Galactic Empire** (A. Walker & G. Albion, 1997): 6.2
- **Star Trader 1000** (EasySoft, 1994): 0.9b
- **Ultimate Universe** (Garth Bigelow / TopherSoft, 1995): 2.04

Each release is bundled as it was originally distributed (see
`archives/README.md`).

## In a browser

<https://twvault.twdata.org> runs every game in your browser. The emulator
runs as WebAssembly on your own computer, and each game starts from a
pre-made universe. Nothing is saved when you close the tab.

To host it yourself, `make web-serve` serves the same site locally
(`cmd/twweb`); `make seeds` regenerates the pre-made universes.

## Known issues

- Only TradeWars 2002 v3 takes several players at once, each on their
  own node.
  The v2 wide betas have nodes too, but they don't lock their data
  files, so they stay one player at a time.
- The DPMI builds of TradeWars 2002 3.05, 3.08 and 3.09 aren't supported.
- The browser version keeps nothing after the tab closes.
- A few doors ignore a hang-up at some screens (TradeWars 2002 2.0 wide
  beta A, Ultimate Universe), and Star Trader 1000 may lose unsaved stats
  on hang-up.
- Unregistered shareware runs with its unregistered limits.
- TradeWars 2002 v3.34b runs one player at a time.
- TradeWars 2002 v3.34b's alien manager doesn't work: Gold alien races,
  which TWGS runs as their own non-player servers (NONPSERV), stay
  inactive. Standard games are unaffected; the game itself runs their
  alien traders and Ferrengi.

## Building from source

Requires Go 1.26+.

```bash
make build      # bin/twvault
make test       # the full suite boots every version (make test-short doesn't)
```

## License

twvault's own code is licensed under the Apache License 2.0. The bundled
games and their documentation remain the property of their authors and
publishers, and are included for preservation. The browser version and the
screenshots use the IBM VGA 9x16 font from VileR's
[Ultimate Oldschool PC Font Pack](https://int10h.org/oldschool-pc-fonts/)
(CC BY-SA 4.0).
