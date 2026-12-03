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

## Mods

- **rmsg and romulan both ship SYSOP.DOC.** Installing both into one
  game leaves only whichever was copied last.
