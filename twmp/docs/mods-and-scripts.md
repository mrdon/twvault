# Third-party mods and scripts

Research notes from December 2026 on letting players bring their own
mods and scripts safely. Code we ship is trusted; this is about code
from strangers. Pairs with [sandbox.md](sandbox.md) (running games) and
[rivals-and-fun.md](rivals-and-fun.md) (mods and the game master).

The two worries are escaping the sandbox and burning CPU on a host
shared with other apps.

## Modern mods: JavaScript

A mod is a pure function: a snapshot of the universe goes in, a JSON
list of typed actions comes out. It gets no file, network or game
handles. Trusted Go code validates and applies the actions.

Three layers:

1. **QuickJS (quickjs-ng) compiled to WebAssembly, run under wazero.**
   Pure Go; wazero is already used by the sandbox spike.
   * CPU: count calls to QuickJS's interrupt handler (about every 10k
     operations) and stop past a budget. Deterministic, like Shopify's
     instruction counts: the same mod with the same input stops at the
     same point.
   * Memory: `JS_SetMemoryLimit` plus wazero's page limit.
   * Determinism: the host supplies `Date` and a seeded `Math.random`.
   * Leave wazero's close-on-context-done off (much slower); the process
     layer handles hard kills.
   * The ready-made binding (`fastschema/qjs`) has its time limit
     commented out. Fork it or write a small shim, and pin the wasm
     build by hash.
2. **A short-lived worker process** per run: rlimits (CPU, data, open
   files, file size 0), `GOMEMLIMIT`, nice, SIGKILL on a wall-clock
   deadline, `PR_SET_NO_NEW_PRIVS`, a seccomp allowlist (no socket,
   execve or ptrace) and Landlock (nothing but an inherited pipe).
3. **A capability API.** Only typed, range-checked actions: place
   fighters, set a Ferrengi's mode (0-7), destination and grudges, move
   the StarDock, seed a cache, send mail, post news; caps on counts,
   lengths and actions per run. Every action is logged and shown to the
   universe owner; a snapshot before applying allows rollback; each
   universe has a kill switch.

Rejected or second choice:

| Engine | Why not first |
|---|---|
| goja / sobek | Same address space as the host; a 2026 out-of-bounds bug gave full code execution against real users. CPU interrupt is wall-clock only, no memory cap. Acceptable only inside the worker as a fallback |
| v8go | cgo, frequent V8 escapes needing urgent patches, upstream stalled |
| wasmtime + Javy | Good fuel metering, but cgo, and real escape CVEs (2023, 2026) |
| modernc.org/quickjs | C translated to Go: memory bugs become Go heap corruption |

On the Dokku host as it is: worker processes, rlimits, nice, seccomp
and Landlock work (Landlock needs kernel 5.13+; check apps.twdata.org).
bubblewrap and nsjail don't (no user namespaces under Docker's default
profile). gVisor would need host changes.

Open: do mods see the whole universe (as the game master does) or only
what players see? Should JavaScript mods be reviewed, or only
rate-limited?

## Uploaded DOS mods

The emulator core is memory-safe: no `unsafe` in `internal/cpu` or
`internal/dos`, every address masked to 1 MB and bounds-checked, EXEC
limited to the built-in shell and the overlay loader. The real attack
surface is the host-facing services (file access, about ten `os.*`
calls) and resource exhaustion.

Hardening before strangers can upload:

1. **Route all guest file access through `os.Root`.** Today
   `FS.Resolve` (`internal/dos/fs.go`) follows symlinks, so a symlink in
   the game directory escapes it. Not exploitable yet (only shipped
   archives are unpacked, and DOS can't make symlinks), but uploads
   would make it so. `os.Root` also covers the `..` cases fixed earlier.
2. **Unpack uploads strictly:** reject symlinks, devices, absolute and
   `..` paths; cap total size and file count.
3. **Fuzz:** path resolution (the result must stay inside the root),
   every INT 21h/10h/14h/16h function with random registers and memory,
   and random-byte .COM programs.
4. **Contain:** run in a worker against a scratch copy of the game
   directory, with file-size and open-file limits, `MaxBusy` and a
   watchdog; commit the result as a new snapshot only after it checks
   out.
5. **Approve:** quarantine and hash-pin uploads; an admin approves
   through `internal/admin` (audited); the universe owner opts in; the
   mod's effects are visible and roll back in one click.

## Players' own scripts

**Parked (December 2026).** No server-side script engine for now. Any
native scripting interface we build will sit on the event stream and
the input channel, and will likely be agent-driven rather than a period
script language. The research below is kept for when this comes back.

Players want their old scripts to work. Routes, in order:

1. **Period DOS terminals as helpers (recommended first).** Telix 3.20,
   Qmodem 4.6 and Telemate run on the emulated PC wired to the game by
   null modem, as Trade Wars Helper already does, with their original
   compiled scripts unchanged. The Cave BBS archive has the programs
   and TW script packs (`tlxtw208.zip`: about 80 of 94 files compiled
   `.slc`, some shelling out to DOS, so only the real program can run
   them). Needs a small Hayes AT responder on the null modem and setup
   answers. About a week per program. Fits 1.03d, the version these
   scripts targeted.
2. **Our own TWX script interpreter in Go (later, if asked for).** Fed
   terminal text and the input channel, with file commands sent to a
   per-player virtual store and no network. 6-10 weeks: a `.cts`
   loader, about 170 commands, triggers, the sector database.
   twxproxy-db's goldens are a ready-made oracle. Most TWX scripts
   expect 3.x output, so few would run unchanged on 1.03d.
3. **Don't:** run TWX Proxy, SWATH or ATTAC on the Win32 emulator (TWX
   uses 448 Windows functions; 291 are missing, including real sockets;
   SWATH and ATTAC are licensed), or run `twxpd` natively for players
   (the TWX language writes any path, opens outbound TCP and kills
   processes).

Policy for every route:

* Scripts run only while the player holds the turn and is connected,
  never while they're away.
* Rate-limited to about fast-typist speed.
* Each universe chooses: no scripts, period scripts only, or open.
* Autonomous bots (mombot and the like) only in bot universes.

### Scripts in the open

Scripts run on the server, so it can see every script in use (by file
hash) and what it achieves (credits or kills per turn while it runs).
Scripting becomes visible and shared instead of a hidden edge:

* Each universe lists the scripts in use and how they're doing.
* Scripts used in a universe become available to everyone there at
  season end (or once one clearly dominates), the way TWX's GPL release
  levelled the playing field.
* If one still dominates, the next season can rate-limit or ban it by
  house rule.

Uploads require consent to this ("scripts used here become public at
season end"). Compiled commercial packs can't be redistributed, so
publish their name and hash, not the file. Measuring "dominant" fairly
is harder than it looks.
