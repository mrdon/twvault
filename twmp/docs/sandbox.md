# Sandboxing running games

How twmp runs 1.03d game sessions on its server so each one can be
killed and resource-limited, above all CPU-limited, because the same
Dokku host (apps.twdata.org) also runs twweb and kit. This is the result
of a spike; the spike's code is in `twmp/internal/sandbox`.

## Recommendation

Run each live emulator **natively, in its own worker process**, with
four layers of limits:

1. **The app's own cgroup** (outer wall, protects twweb and kit): give the
   twmp Dokku app a CPU and memory ceiling, e.g.
   `dokku resource:limit --cpu 2 --memory 1536m twkelvin`. Docker enforces
   it in the kernel whatever twmp does, including bugs in the limits
   below. This is the only layer that needs nothing from our code.
2. **A CPU share per machine, in the emulator** (`dos.Machine.MaxBusy`,
   added by the spike): the emulator sleeps at batch boundaries so it
   uses at most, say, half a core. The guest cannot tell (see
   "Determinism" below). `Machine.CPUTime` reports busy time for a
   watchdog.
3. **A worker process per running machine**: twmp re-executes its own
   binary (`twmp worker`) per live session or background job, connected
   by pipes carrying terminal bytes, the event stream (already JSONL) and
   input. The worker sets its own `RLIMIT_DATA` (memory),
   `RLIMIT_CPU` (backstop), a nice value, and `GOMEMLIMIT`, and the
   parent kills it with SIGKILL when the watchdog or lease says so. All
   of this works as uid 32767 in the container.
4. **Admission control in twmp**: a cap on concurrent live sessions and
   a small queue (1-2 at a time) for heavy jobs: universe creation,
   maintenance, replays for clips and forks.

Plus path confinement in the DOS file mapping (a real escape was found
and fixed; see below).

WebAssembly (the user's idea) is **not recommended now**: under wazero
the emulator runs 50-70 times slower than native with kill enabled, and
everything wasm adds (a memory cap, a hard kill, a confined file system)
is available from a process at native speed. Details below.

If a worker protocol is too much for the first milestone, run machines
as goroutines in the twmp process with layers 1, 2 and 4, `recover`
around each game, and `GOMEMLIMIT`; move to workers before inviting
people beyond friends. Design the runner interface (start, input, output
and events, stop, wait) so that swap is local.

## Measurements

Spike host: 32-core x86-64 Linux, Go 1.26, wazero v1.11.0, Node 24.
"MIPS" is emulated instructions (`cpu.CPU.Cycles`) per wall second. The
workloads are the guest program (`twmp/internal/sandbox/guest`), built
natively and for `GOOS=wasip1`:

* **spin**: `JMP $`, a game stuck in a loop (stopped after 2 s);
* **replay**: replaying a recorded 1.03d session (new trader, moves,
  port trades, the computer: 15.0 M instructions);
* **setup**: creating a 1.03d universe (BIGBANG and first maintenance:
  about 0.9-1.0 G instructions, the heaviest thing a game does).

| runtime | spin MIPS | replay | setup | vs native |
|---------|-----------|--------|-------|-----------|
| native | 112 | 0.29 s (52 MIPS) | 17.9 s (55 MIPS), 11 MB RSS | 1x |
| Node 24 / V8, wasip1 | 27 | 1.31 s (11.5 MIPS) | 75 s (11.8 MIPS) | 4.5x slower |
| wazero compiler, no kill | 12.6 | | | 9x slower |
| wazero compiler, `WithCloseOnContextDone` | 1.7 | 15.4 s (0.98 MIPS) | 17 min (0.90 MIPS), host heap 91 MB | 53-67x slower |
| wazero interpreter | 0.2 | | | 500x slower |

Other numbers:

* wazero compiles the 34 MB guest in 2.0 s (once per process; a
  compilation cache would keep it across restarts); instantiating a guest
  then takes 35-45 ms. A native worker process starts in about 3 ms.
* `MaxBusy = 0.25` held spin to 0.25 of a core (busy 0.252 s per wall
  second, 24 of 108 MIPS) natively, and in wasm. A replay under
  `MaxBusy = 0.25` ran the same 15,029,872 instructions with no
  divergence, in 1.28 s instead of 0.29 s.
* Killing a spinning guest in wazero (context cancelled, with
  `WithCloseOnContextDone`) took under 1 ms. Without that option, or in
  the interpreter without it, a spinning guest cannot be stopped at all;
  the spike's first run hung until the test timeout.
* A 256 MB wasm memory cap (`WithMemoryLimitPages`) stopped a guest
  allocating 16 MB at a time at 208 MB with Go's "out of memory"; the
  host was unaffected. Natively, `prlimit --data=256M` stopped the same
  program at 192 MB. (`RLIMIT_AS` is unusable for Go: the runtime's
  address-space reservation fails at start-up.)
* A wasm guest with one directory mounted could not open `/etc/passwd`,
  `../../../../etc/passwd` or `/proc/self/environ`.

Rough capacity: a live 1.03d session is idle almost all the time (the
machine sleeps while the game waits for keys). The CPU goes on setup and
maintenance (18 s of a core natively per universe) and replays. Ten
people creating universes at once is 180 core-seconds: under a 2-CPU app
limit and a heavy-job queue of 2, the last one waits about 90 s. A pool
of universes made ahead of time at low priority would make it instant.

## Why not WebAssembly

* **Speed.** The emulator is an interpreter; compiled to wasm by Go and
  run by wazero's compiler with context checks on, it runs at 1-2% of
  native. Creating a universe took 17 minutes, against 18 s native.
  The termination checks are most of the cost (not profiled; Go's wasm
  output, with its many calls and resume-point jump tables, likely hits
  them unusually often); without them wazero is 9x
  slower, but then a spinning guest cannot be killed, which is the
  point. V8 is better (4.5x) but means hosting Node.
* **No preemption.** Go on wasm is single-threaded and cooperative, so
  goroutines inside the guest (timers, the watchdog's `Stop`) run only
  when the emulator sleeps. The spike's 2-second stop timer never fired
  in a free-running spin; it did once `MaxBusy` made the machine sleep.
  Kills must come from outside (wazero's context), and anything inside
  the guest that depends on another goroutine (input arriving, events
  flushing) is starved while it computes.
* **CPU limiting.** wazero has no fuel or instruction metering; the only
  levers are context cancellation and the guest sleeping. A CPU share
  would still come from `MaxBusy` inside the guest.
* **What it protects against.** The untrusted code is the DOS program,
  already confined by the interpreter: it can only do what our DOS
  services implement. Wasm would add a second wall around our own Go
  code (a bug in a DOS service, a runaway Go loop). A process gives the
  same wall (separate memory, kill, rlimits) at native speed.
* **Plumbing.** Files would go through WASI preopens, and the event
  stream, input and terminal through pipes: the same protocol a worker
  process needs, with a slower guest behind it.

Revisit if Go gets a better wasm target or wazero gets cheap
interruption; the guest builds for wasip1 unchanged today
(`GOOS=wasip1 GOARCH=wasm go build ./twmp/internal/sandbox/guest`).

## What a Dokku container allows

The app runs as uid 32767 in a Docker container:

* **Works**: `setrlimit` lowering its own or a child's limits
  (`RLIMIT_DATA`, `RLIMIT_CPU`, `RLIMIT_NOFILE`, `RLIMIT_NPROC`),
  `setpriority` raising niceness, `GOMEMLIMIT`, SIGKILL of its own
  children, and Dokku's app-level limits (`resource:limit`,
  `resource:reserve`), which Docker applies to the whole container.
* **Doesn't**: creating cgroups per game. `/sys/fs/cgroup` is read-only
  inside an unprivileged container and there is no systemd, so
  `systemd-run --scope` and cgroup v2 delegation are out without
  changing how Dokku runs the app (e.g. `--cgroupns` plus a writable
  delegated subtree, which needs root on the host). Per-game CPU shares
  therefore come from `MaxBusy`, not the kernel; the kernel enforces the
  app's total.
* nice only matters between processes in the same container's cgroup;
  it does not give twweb or kit priority. Their protection is the app
  limit (and optionally `resource:reserve` on them).

## Failure scenarios

| scenario | handled by |
|----------|------------|
| 10 people start universes at once | admission: heavy jobs queue (1-2 at a time); each at `MaxBusy`; the app's CPU limit caps the total. Later: a pool of pre-made universes. Live sessions stay responsive because they are mostly idle and are not queued. |
| A player makes the game or emulator spin (exploit, odd input, emulator bug) | `MaxBusy` caps it at its share; the watchdog sees `CPUTime` near the share for a minute while the game never waits for input, and stops it (`Machine.Stop`, then SIGKILL of the worker). The game's last save is the game directory; the recording (flushed every second) shows what happened. |
| A loop in our Go code that never returns to the run loop (so `Stop` can't act) | worker process: SIGKILL. In-process there is no remedy short of restarting twmp. `RLIMIT_CPU` is the backstop if the parent itself is wedged. Note: in 386 mode (3.x only) one `REP` with ECX near 2^32 runs billions of iterations inside one instruction; 1.03d's 8086 mode caps it at 65,535. |
| A game hangs waiting for input | not a resource problem: the turn lease. When the lease ends, twmp hangs up (closes the input, as a dropped carrier) so the game saves and exits; if it hasn't exited a few seconds later, `Stop`, then kill. |
| Memory blowup | the DOS program's memory is a fixed 1 MB, so growth is on the Go side (output buffering, event log, a decoder bug). Worker: `RLIMIT_DATA` (e.g. 256 MB) ends that worker only. In-process: `GOMEMLIMIT` plus the app's memory limit, which kills the whole app; bound every buffer that grows with guest output. |
| Path or file escape from the mapped C: drive | the DOS file mapping resolves every guest path inside the root. The spike found that `.. ` (".." with a trailing space, which DOS treats as "..") escaped it: `C:\.. \.. \x` resolved outside the root. Fixed in `internal/dos/fs.go`, with `TestResolveStaysInRoot`. Snapshots restore with a zip-slip check and write symlink entries as plain files. A worker can additionally run with its working directory as the game directory and nothing else writable. |
| Panic in emulator code | worker: that worker exits, the parent marks the session ended. In-process: `recover` in each game's goroutine; fatal runtime errors (e.g. concurrent map writes) still kill the app. |

## Determinism

docs/replay.md requires anything the guest can observe to go through the
machine's clock, the input gate or `Machine.observe`. The throttle sleeps
only at batch boundaries, which the guest cannot see: it reads time only
at timer ticks, from the clock, so a throttled machine looks like a
slower PC. Replays take their clock from the journal and run the same
instruction count either way (checked above with `MaxBusy = 0.25`). The
determinism table in docs/replay.md lists it.

The throttle measures wall time spent running instructions, not
instruction counts, because one `REP MOVSW` is up to 65,535 iterations
counted as one instruction. Host sleeps while the game waits for input
don't count, so an idle game can bank up to 200 ms of unused share and
answer a keystroke at full speed.

## Open questions

* The numbers for `dokku resource:limit` (and whether to
  `resource:reserve` twweb and kit) depend on the host's core count and
  memory; check `nproc` and `free` on apps.twdata.org, and that Docker
  there uses cgroup v2 with the cpu controller.
* `MaxBusy` per machine: 0.5 is a guess. Too low makes universe creation
  slow; too high lets one game hog the app's share.
* Worker protocol: which of the existing streams (terminal bytes, events
  JSONL, input with `send`/`wait_for`) cross the pipe as they are, and
  how `Stop` and the lease's hang-up are signalled.
* Watchdog thresholds: what "spinning" means for 1.03d. It never computes
  for long in a live session except during maintenance, so a minute at
  the cap without waiting for input is a reasonable first rule.
* A pool of pre-made universes vs. creating on demand.
* Decompression limits when restoring snapshots and recordings that
  twmp did not write itself (uploads, if ever).
* wazero's compilation cache and newer releases were not tried; nor was
  `GOOS=js` under a JS engine embedded in Go.

## The spike's code

* `internal/dos/throttle.go`: `Machine.MaxBusy` and `Machine.CPUTime`,
  tested in `throttle_test.go`.
* `internal/dos/fs.go`: the path confinement fix, tested in
  `fs_confine_test.go`.
* `twmp/internal/sandbox/guest`: the headless workload (setup, replay,
  spin, alloc, escape), for native and wasip1 builds.
* `twmp/internal/sandbox/wasmhost`: a separate Go module (so wazero stays
  out of twvault's `go.mod`) whose tests run the guest under wazero:
  speed, replay, setup, kill, memory cap, file confinement. Run with
  `GUEST_WASM=guest.wasm REC=session.twrec go test -v` from that
  directory; `go test ./...` at the root skips it.
