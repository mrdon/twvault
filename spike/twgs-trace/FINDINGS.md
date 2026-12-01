# Spike: what TW2002 v3.1x+ (TWGS) needs from Windows

## Status (2026-12-01): playable

`internal/w32` + `cmd/w32run` run TW2002.EXE v3.34b with no Wine and no TWGS:
new and returning players, character and planet creation, moving between
sectors, the computer, quit and hang-up (Close callback; the game saves, logs
out and exits by itself), and an interactive `-play` mode in a terminal.

What it took beyond the API list below: a goroutine-per-thread scheduler with
Windows-like wake-ups (SetEvent/ReleaseMutex/replies switch to the woken
thread), owned recursive mutexes, per-thread message queues with cross-thread
SendMessage, real file mappings (TWMap.Dat), Windows delete-sharing rules,
SEH (RaiseException/RtlUnwind with a guest longjmp mapped onto a Go panic),
CPUID, and an x87 that keeps exact 64/80-bit bits for FILD/FISTP/FLD/FSTP
copies plus FBSTP.

Bugs were found by diffing against the real game: `winedbg` breakpoints and
single-steps in the twx/twgs container (`capture_play.sh`, `capture_out.sh`),
`stepdiff.py` to align traces, `memdiff.py` for global state, and w32run's
`-trace`/`-trace-from`/`-watch` on our side. See the list of fixes in the
session notes; each CPU one has a test in `internal/w32/cpu_test.go`.

Not done: BIGBANG/TEDIT/EXTERN, more than one player at a time (the gate's
user registry is per process), integration into the twvault binary, and the
distribution question for the TWGS files.

Question: can twvault run the TWGS-era TradeWars 2002 (v3.10 onward) without TWGS,
by emulating only the Windows API the game uses?

Measured on TWGS 2.20b (game banner: **TradeWars 2002 v3.34b**) under Wine 10.0, using
the `twx/twgs` image from twxproxy-db. Phases traced: a new player logs in, displays,
moves, opens the computer and quits; TEDIT shows a user; EXTERN runs maintenance;
BIGBANG creates a 1000-sector universe.

## How the game runs under TWGS

- One `TW2002.EXE` process per player session, started by TWGS with
  `TW3 SITE=<name> DATA=<url-encoded game dir> CPU=80 IP=<hex>`. TEDIT/EXTERN/BIGBANG
  get the same plus `SYSOP GLOBALIP=…`. Players share the data files through
  `LockFile`/`LockFileEx`, the same model as the DOS multi-node versions.
- All programs are 32-bit Delphi 4 programs: `prog.exe` + `Vcl40.bpl` (Borland's library,
  loaded as real code) + `TWGSGate.dll`.
- Terminal I/O goes only through `TWGSGate.dll`. The game never touches a socket for
  the player. (It opens one winsock socket and sends ICMP pings, probably to measure
  latency; both can be stubbed.)

## Windows API surface actually called (relay trace, calls from game code only)

| DLL | functions | notes |
|---|---|---|
| kernel32 | 80 | files + byte-range locks, file mapping, events, mutexes, semaphore, threads (incl. Suspend/ResumeThread ~1000x), TLS, resources, locale, time |
| user32 | 50 | one hidden window per program, message loop, timers, props. No real drawing |
| gdi32 | 12 | VCL startup only (fonts, palette, stock objects): stubs |
| ntdll | 4 | critical sections, DefWindowProc, ExitUserThread |
| version | 3 | reads its own version info |
| ws2_32 | 5 | one socket + gethostbyname: stub |
| iphlpapi | 3 | ICMP ping: stub |
| comctl32 | 3 | flat scrollbar init: stubs |
| advapi32, oleaut32 | 1 + 1 | RegOpenKeyEx (Delphi locale lookup), VariantClear |
| **total** | **162** | vs ~630 imported by Vcl40.bpl and the programs |

Full list with call counts: `surface.tsv` (regenerate with `analyze.py`).
Not called: console APIs, COM, printing, real GDI drawing, the registry beyond one lookup,
and `RaiseException` (no exceptions on these paths).

Caveat: this covers the paths exercised. Combat, Gold features, messaging and error
paths will add some calls, probably mostly more of the same kinds.

## TWGSGate.dll (the TWGS link)

47 exports; the game imports 37. Wine's relay and snoop can't trace a native DLL here
(snoop registered it as `TWGSGateway.dll` but logged nothing), so this comes from
disassembly (`gate_exports.py`):

- 7 are setters: `GS_setOpenEvent/CloseEvent/InitEvent/GameEvent/GetInput/GetPing`
  store a Delphi method pointer (code, self) in a singleton channel object. The gate
  then **calls back into the game** from its own threads.
- 6 are one-field getters (`GS_getUserID`, `GS_channelOpen`, `GS_getLatency`, …).
- The rest are 2–26 instructions that forward to one internal method:
  `GS_sendString` (output), `GS_initChannel`, `GS_waitForObject(s)`, `GS_registerUser`, game
  events between nodes, restart flags.

A Go replacement must implement these entry points and call the game's callbacks with
Delphi's register calling convention. The internal methods behind `sendString`, the
input path and `waitForObjects` still need reading to pin down the callback signatures.

## What twvault would need (option A)

1. **CPU:** flat 32-bit protected mode (32-bit default operand and address size, a FS
   segment for thread data, sparse memory up to 4 GB). Today `internal/cpu` is real mode only.
2. **PE loader:** sections, relocations, imports bound to Go stubs. Load `Vcl40.bpl` and
   the program as real code; replace `TWGSGate.dll` with Go.
3. **About 160 Win32 functions in Go.** Files and locks can reuse `internal/dos`'s
   share/lock code. The hard parts: threads (cooperative scheduling inside the interpreter,
   with Suspend/ResumeThread semantics), waitable objects, and the message queue plus
   timers dispatching into guest window procedures.
4. **Gate in Go:** wire `GS_sendString` and the input callback to twvault's terminal.
5. **Browser:** cooperative threads keep it single-threaded, so the WASM build stays possible.

## Verdict

Feasible. Nothing exotic is needed: no real GUI, no console, no COM. It's a bounded
"mini-Wine" of about 160 functions plus a 32-bit CPU mode. The riskiest parts are thread
semantics and the gate callbacks, not the API count.

Suggested first milestone: 32-bit mode + PE loader + stubs, enough to boot
`TW2002.EXE` until it calls `GS_sendString` with the TWHELLO screen.

## Open items

- The v3.10 binary isn't here: TWGS 2.20b ships v3.34b. TWGS 1.x archives (v3.10–3.13)
  still need finding.
- Why one login started TW2002.EXE twice (both ran the full game and exited normally).
- Licensing: running without TWGS also bypasses its registration and node limit.

## Files

- `run.sh OUTDIR [phases]`: traced throwaway container (`WINEDEBUG`, `SNOOP_INCLUDE` env)
- `drive.py`: the phases, run inside the container
- `analyze.py TRACE GAMEDIR OUTDIR`: reduces a relay trace to `surface.tsv`/`summary.txt`
- `gate_exports.py TWGSGate.dll TW2002.EXE`: classifies the gate's exports
