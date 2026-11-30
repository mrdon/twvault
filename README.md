# twvault

Play every classic **TradeWars** and TradeWars-style BBS door game in the
terminal you already use. One binary, no DOS, no DOSBox, no setup.

Pick a game from the menu and you're playing. The original 1990s DOS
programs run unmodified on a built-in x86 emulator, with the BBS around
them (drop files, serial port, nightly maintenance) emulated for you.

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
[latest release](https://github.com/mrdon/twvault/releases/latest):

- **Linux:** `twvault_Linux_x86_64` or `twvault_Linux_arm64`
- **macOS:** `twvault_Darwin_universal`
- **Windows:** `twvault_Windows_x86_64.exe`

```bash
chmod +x twvault_Linux_x86_64
mv twvault_Linux_x86_64 ~/.local/bin/twvault
```

Everything the games need is inside the binary. It works offline.

## Play

```bash
twvault
```

Use **↑/↓** to pick a game and version, **Enter** to play. The first time you
pick a version it's unpacked and its universe is created; after that it
starts straight away and remembers your last choice.

Press **Ctrl-]** to hang up. The game saves and exits just as it did when a
caller's modem dropped carrier.

### Other ways to start

```bash
twvault --list                # every game and version
twvault --mode 1.03d          # skip the menu
twvault --mode 1.03d --user alice   # play as another trader (default: $USER)
```

Each player name is a separate trader in that game's universe. Single-player
era games (like TradeWars 2002 v1.x) let one person play at a time, exactly
as on a one-line BBS: if someone else is in, you'll be told who.

### Sysop tools

The original editors and maintenance programs are there too, run full-screen
with their original look:

```bash
twvault tool --list --mode 1.03d
twvault tool edit  --mode 1.03d   # TEDIT, the sysop editor
twvault tool maint --mode 1.03d   # run the nightly maintenance now
twvault tool reset --mode 1.03d   # Big Bang a brand-new universe
```

Tools and play lock each other out, so you can't edit a game someone is in.

## Terminal tips

These games were written for an 80×25 DOS screen with CP437 box-drawing
characters and ANSI colour. twvault translates all of that for modern
terminals, but a couple of settings make it look its best:

- Use a **truecolor** terminal (Konsole, GNOME Terminal, kitty, Ghostty,
  WezTerm, iTerm2, Windows Terminal) at least **80 columns × 25 rows**.
- A VGA-style font such as *Px437 IBM VGA 8x16* from the
  [Ultimate Oldschool PC Font Pack](https://int10h.org/oldschool-pc-fonts/)
  looks the most authentic, but any font with box-drawing characters works.
- Colours are sent as the exact VGA palette, so your terminal theme won't
  recolour the game.

## What's in the vault

TradeWars 2002 from its earliest surviving release through the 2.0 wide
betas and 3.x, its predecessors (TradeWars 2001, Sherrick & Morris's
TradeWars 2, the 1986 Pascal TradeWars II), and its contemporaries such as
Yankee Trader, Galactic Warzone, Star Trader 1000, Ultimate Universe and
Galactic Empire. `twvault --list` shows exactly what your build includes,
with each release's year and author.

Releases are bundled as originally distributed, including period repacks,
and are documented in `archives/README.md`. Unregistered
shareware runs as unregistered shareware, as it did on most BBSes.

## Running it for other people

twvault reads keystrokes from stdin and writes ANSI to stdout, so it slots
behind anything that can run a command per connection. For example, an
SSH-only account:

```
# /etc/ssh/sshd_config
Match User trader
    ForceCommand twvault --raw --mode 1.03d --user "$USER"
```

`--raw` passes the original CP437/ANSI bytes through untranslated, which is
what a remote BBS terminal (SyncTERM, NetRunner, Qodem) expects.

## Building from source

Requires Go 1.24+.

```bash
git clone https://github.com/mrdon/twvault
cd twvault
make build      # bin/twvault
make test
```

## How it works

- A real-mode **x86 interpreter** (8086/80186) written in Go, validated
  against the [SingleStepTests](https://github.com/SingleStepTests/8088)
  suite captured from real hardware.
- **DOS and BIOS services in Go**: files map onto a normal host directory,
  with real file locking for multi-node games.
- An emulated **16550 UART**, **FOSSIL driver** and screen scraper, so each
  door talks to you the way it talked to a modem caller: over COM1, through
  BNU/X00, or straight to the screen.
- The BBS's chores are automated: drop files (DOOR.SYS, DORINFO1.DEF,
  CHAIN.TXT), first-run setup, and the nightly maintenance event.

## License

twvault's own code is licensed under the [Apache License 2.0](LICENSE).
The bundled games and their documentation remain the property of their
respective authors and publishers, and are included for preservation.

Screenshots use the IBM VGA 9x16 font from
[The Ultimate Oldschool PC Font Pack](https://int10h.org/oldschool-pc-fonts/)
by VileR, licensed under
[CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/).
