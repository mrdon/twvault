# Known bugs in the games

Bugs in the original game programs and period mods, as found while
running them here. TradeWars 2.x bugs found in its Pascal source are in
`archives/tw2/README.md`.

## TradeWars 2002 1.01, 1.03 and 1.03d

- **Every sector looks avoided until the first course plot.** Move
  treats a sector as avoided when its entry in a warp table is all
  zeros, but only the course plotter fills that table, and Move never
  checks the "filled" flag that another caller checks. The table is an
  uninitialised Turbo Pascal global. On real PCs it held leftover
  non-zero memory, so nobody saw the bug; on zeroed memory every Move
  warns "You have marked sector N to be avoided!" while Computer → X
  lists no avoids. 0.98 doesn't have it. twvault fills the programs'
  uninitialised memory with a non-zero byte (`Version.StaleRAM`) to
  match old PCs.
- **A path check to a sector next door runs off the end of the path
  (seen in 1.03d).** Where an escape pod flees after its ship is
  destroyed (TW2002.OVR), and where the nightly maintenance tows ships
  out of crowded FedSpace ("Checking for excessive ships", EXTERN.EXE),
  the game picks a random sector and asks whether the course there is
  clear of fighters and mines. The check follows the plotter's "next
  sector" table, testing for the destination only after stepping on, so
  a one-hop course steps past the destination into entry 0 of that
  same warp table, which the plotter never sets. With twvault's
  stale-RAM byte that is sector -6683, read past the end of TWDATA.DAT:
  "Runtime error 100", so TW2002 or EXTERN exits with code 100. In zeroed
  memory the check would spin on sector 0 for ever. Rival seasons park
  many ships at StarDock, so about one first night in 80 hit it. The
  `path-walk` fix (`internal/tw103d/fixes`) ends the walk at the path's
  end.
- **The computer's port report crashes until the trader's cargo is
  set (1.03d).** Computer Interrogation Mode (the computer prompt's
  bytes 200-205, read by helper programs) has a port report, `R`. For
  each port it also takes `Trunc` of the trader's own cargo Reals into
  an array nothing reads. Those Reals are only set by trading at a
  port or planet or by the computer's port report, so earlier in a
  call they hold uninitialised memory, and Turbo Pascal's `Trunc` of a
  Real outside the LongInt range halts with "Runtime error 207". With
  twvault's stale-RAM byte every such report crashes at the first
  port; on real PCs it depended on leftover memory. The `cim-report` fix
  (`internal/tw103d/fixes`) jumps over the unused store.
- **The hardware Max goes negative with millions of credits (1.03d).**
  At Sol and the StarDock, "How many shield armor points do you want
  to buy (Max N)" and the other hardware prompts, and the commerce
  report's "You can buy" column, show `MinInt(Trunc(credits / price),
  room left)`, passing only the low 16 bits of the Trunc. From 32,768
  of an item (about 6 million credits of shields at Sol) the Max is
  wrong, often negative: 8,100,000 credits showed "(Max -21769)".
  Buying is unaffected (Enter buys 0; a typed count is checked against
  the credits). The `hardware-max` fix (`internal/tw103d/fixes`) clamps
  the count to 32,767.
- **Big sales break off on any counter-bid (1.03d).** While haggling a
  sale, the port works out how far a refused bid may go and stores the
  limit in a 16-bit Integer (TW2002.OVR, `ds:3D76`). For lots worth
  more than about 32,767 credits, such as 250 holds of equipment, the
  limit wraps negative, so any bid the port refuses ends the haggle:
  "I see you are as stupid as you look". 247 holds traded at +10% at a
  port where 250 holds broke off. Planet trading compares against the
  same value without setting it, so it uses whatever the last ship
  trade left there. twvault leaves the game alone. Its exact haggle bids
  only what the port must accept once the limit can wrap, and a trade
  that is broken off docks again and takes the port's price.

## TradeWars 2002 1.03d exploits

Players found over a hundred bugs in 1.03(d) (Joel Downer's count); the
ones that broke games, from period sources: Iago's War Manual 1.1
(`iagowm11.zip`, with Downer's "Top 14 Bugs"), TWUNBUG 2.1 and Overseer
(sysop tools that penalised bug use), and the TWTIPS files, all in The
Cave BBS's TW2002 area (<http://cd.textfiles.com/cavebbsfiles/tw2002/>).
1.03d itself fixed planet cloning, the % aliens bug, disappearing
citadels and repeated colonist dumps (`103DNOTE.TXT`).

| Bug | What players did | Fix |
|---|---|---|
| Fighter/shield overload | Gave a corp mate, or a planet's shield bank, a negative number of fighters or shields: up to 32,767 of each on any ship ("MegaScout"), enough to destroy StarDock | `negatives` |
| Holds bug | As an evil trader, tried to steal 365 equipment or 660 organics and got busted: the fine is a 16-bit product that wraps, so they were fined -32 holds | `steal-holds` (not AEDIT's: AEDIT cut the prompt to two digits, which left Enter open on ships with 365+ empty holds) |
| Colonist (classic and super) megaholds | Carried colonists through busts, which don't confiscate them, to keep more cargo than holds | `colonists` |
| Corporate megaholds (CMH) | Swapped corp ships in a citadel and loaded with the planet's (A) Take all, which skips the ship checks: up to 32,767 holds and goods from nothing, then port rejuvenation through 16-bit wrap | `take-all` |
| Invincible planet | 1,639+ planetary shields can't be invaded | none; period players counted it as strategy |
| 6666 | Landing with 26,215+ fighters makes all of a planet's fighters attack and die | none yet |
| Heir to the throne, cloaked exchange, player #2 | Records a deleted player or a left citadel leave behind (TWUNBUG's checks) | none yet: data, not code |

The fixes are AEDIT's four code patches (`steal-holds` done another way), found again on the emulator;
see [docs/tw103d-edits.md](docs/tw103d-edits.md#bug-fixes-built).
`internal/tw103d/fixes` plays each bug on stock 1.03d and shows it gone
when fixed (`TestBugsInGame`).

## TradeWars 2 v10.0

- **TWRI garbles TWMAIN.DAT, and maintenance can then hang.** TWRI
  writes the 375-byte TWMAIN.DAT record in binary, then reopens it in
  text mode ("r+") to fill in the Cabal's sectors and writes the whole
  record again, so every 0x0A byte goes out as 0x0D 0x0A. TWMAINT and
  TW2 read it as binary, so each extra byte shifts every later field by
  one. The idle minutes (10) always add one, garbling the settings after
  them. A Cabal sector of 10, 266, 522 or 778 (about one new game in
  40) adds one earlier: TWMAINT reads 1,538 Cabal groups, moves them past
  the end of its group table into its sector lists, and loops for ever
  walking a list that now has a cycle (CI, December 2026). twvault turns
  each CR LF in TWMAIN.DAT back into LF after TWRI (`fixTW2v10Main`),
  which restores the record exactly.

## Mods

- **rmsg and romulan both ship SYSOP.DOC.** Installing both into one
  game leaves only whichever was copied last.
- **TW Events hangs if it starts in an hour's last ten seconds.**
  EVENTS.EXE (0.45, shareware) shows "Pausing for ten seconds" and
  times the pause from the clock's minute and second alone, so a pause
  that crosses the hour never ends (seen from 8:59:52 on; 8:59:45 and
  earlier finish). A keypress doesn't end it. twvault starts
  unattended programs at the next hour if they would start in its last
  minute (`clearOfHourEnd`), and moves the clock on ten seconds when
  the pause shows, so EVENTS doesn't wait at all.
