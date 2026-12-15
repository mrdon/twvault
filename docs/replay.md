# Session recording and replay

`twvault --mode 1.03d --record FILE` records a game session so that
`twvault replay FILE` can run it again **exactly**: the same instructions,
the same screens, the same random numbers, the same game files at the
end. A replay runs headless and as fast as the CPU emulator goes (an 80
second session replays in under a second), or paced to the original with
`--speed 1`, and can stop at any turn and hand over to the keyboard
(`--fork`: play from here, in a copy of the game).

This is the foundation for server-hosted games: per universe, keep the
starting files, then each session's recording in order. Replays of key
moments, shareable clips and "play from here" forks are all a replay of
some prefix of that history.

The recording is not the event stream ([events.md](events.md)): the
event stream is what a player saw, the recording is what the machine
needs to reproduce it. A replay writes the event stream again
(`twvault replay --events OUT FILE`), so everything built on events
(trackers, UIs, clips) works on replays too.

## How it works

The CPU emulator is deterministic: given the same memory and the same
answers from the outside world, it executes the same instructions. So a
recording keeps the outside world, not the game state: everything the
program observed that did not come from its own memory and files, each
noted at the **instruction count** (`cpu.CPU.Cycles`, one per executed
instruction) where the program observed it. A replay restores the
starting files, then gives the program the same values at the same
counts, with no keyboard and no sleeping. This is how the rr debugger
records Linux processes.

### Alternatives considered

- **A virtual clock** (time derived from the instruction count, keys
  typed at prompts): needs no journal of times, but changes live play
  (the game's clock would run at the emulator's speed, idle loops would
  have to be throttled differently) and still needs the keys' exact
  arrival points, since TradeWars polls the serial port and draws random
  numbers between polls.
- **Re-typing the event stream's keys at each prompt**: compact and
  human-readable, but a key's effect depends on exactly when it arrives
  (type-ahead, a message printed between polls, the time-left display),
  and 1.03d seeds its RNG from the time of day once at start
  (`Randomize`, INT 21h AH=2Ch), so it cannot be exact.
- **Periodic full snapshots only**: exact at the snapshot points but
  nothing in between, and far larger.

Recording the inputs keeps live play unchanged, costs a few kilobytes a
minute, and makes any point of a session reachable by running to it.
Full snapshots fit on top of it as keyframes (below).

### Nondeterminism sources and how each is handled

| source | where | handling |
|--------|-------|----------|
| Time of day (INT 21h 2Ch, the RNG seed), date (2Ah), INT 1Ah | `int21_proc.go`, `bios.go` | read from the machine's clock (`Machine.Now`), which moves only at timer ticks, as DOS's clock did; journaled with each tick |
| The game's calendar (its days moved on by "Next day") | `game/gameclock.go` | the host's time plus the game's era (`.tw-era`, a game set in another year) and day offset (`.tw-clock`), given to the machine as its clock's start (`Machine.SetClock`, or `Record`'s start); the recording's `start` and every tick are on that calendar, so a replay needs no offset |
| BIOS tick counter (0040:006C) | `bios.go` | derived from the clock at each tick |
| IRQ0 (INT 08h/1Ch to hooked handlers) | `timerTick` | delivered only at ticks; a tick's instruction count is journaled (`JTick`), with CS:IP as a divergence check |
| Keystrokes, and the hang-up | `Input` | behind a gate: keys typed wait until the program next looks at the queue (any read, peek or status of it), and the first look at an instruction count lets them all through, journaled (`JKeys`). A replay lets them through at the same look. Keys queued before recording starts and not yet read (type-ahead) go behind the gate too |
| A helper (`Session.Helper`) | `game/helper.go` | the helper's PC is not recorded (its clock starts on the game's calendar, like every machine on the game): what it sends reaches the game on the game's input queue, through the same gate, so a replay needs no helper. What it sent before the game answered (its modem commands) is dropped, as a modem kept it from the door |
| Mouse (INT 33h, local screen only) | `mouse.go` | reports from the terminal are queue entries (`0x40000 \| col \| row<<7 \| buttons<<12`) on the keyboard `Input`, so they pass the same gate and are journaled with the keys |
| Serial port data / carrier, FOSSIL | `uart.go`, `fossil*.go` | read through the same gated queue; UART interrupts are checked every 64 instructions by count, not by position in a batch |
| PIT counter reads (port 40h, latches) | `pit.go` | follow the host clock between ticks for delay loops, so each read is journaled (`JPIT`) |
| Host file times (AH=57h, find first/next) | `int21_handles.go`, `find.go` | journaled per read (`JFileTime`); the snapshot holds contents, not times |
| Temp file names (AH=5Ah) | `int21_open.go` | seeded from the clock |
| FOSSIL / BIOS serial receive timeouts, screen scrape and screen watch pacing | `fossil.go`, `screenscrape.go`, `watch.go` | measured on the clock |
| Echo timeout and send timeouts in the event log | `internal/events` | measured on the machine's clock (`Log.SetClock`) so turns are cut where they were |
| Host sleeps while idle, the CPU share limit (`MaxBusy`), batch boundaries | `machine.go`, `input.go`, `throttle.go` | invisible to the program: anything it can notice (ticks, IRQ0, hang-up checks, the event log's turn cutting) happens only at a tick; a replay stops its batches exactly at the next journaled count |
| Video retrace (3DAh), ports 60h/61h, CMOS, PIC mask, disk free space | `machine.go`, `int21_files.go` | already deterministic (toggled per read, or constant) |
| Directory listing order | `find.go` | sorted by name |
| Game files | the game directory | snapshotted when the program starts (drop file written) |
| Unattended input timeout (`InputTimeout`) | `idle_script.go` | wall-clock; off in game sessions and ignored in replays |

Not covered: other processes changing the game files during a session
(multi-node play with players on at once). A turn-based server runs one
session at a time, so the game directory is the session's alone; a
recording of concurrent nodes would also have to journal file reads.
Win32 versions (3.x) run on another emulator and cannot be recorded yet;
asking to record one (or for its event stream) is an error.

Setup, the daily maintenance and the sysop add-ons (`--mods`, which run
after the maintenance and some after each session) are not recorded
either: they run before the recorded program starts or after it exits.
Their effect is still kept, since each recording snapshots the game
directory as the session found it, so a chain of recordings stays
consistent; but replaying the chain does not re-run them, and a
universe history built from recordings alone would need their runs
recorded too (each is an ordinary DOS run, so `Machine.Record` would
work on them unchanged).

### The game's calendar and "Next day"

twvault lets a player move a game on to the next day (`twvault tool
nextday`, the web page's Next day button): the game's day offset goes up
by one and that day's maintenance runs. Every DOS program run on the
game (the game, EXTERN, the add-ons) starts its clock at the host's time
plus the offset, and the once-a-day bookkeeping (`.tw-maintenance`, the
drop files' dates) uses the same calendar. Nothing reads the offset
during a run: it only sets where the clock starts, which a recording
already keeps (`start`, the ticks), so recordings of shifted games replay
exactly and old recordings are unaffected. TradeWars 1.03 hands out a
day's turns when a trader enters on a later date than they were last on
(EXTERN does not reset turns), so it is the date that has to move.

A game can also be set in another year (`game.SetYear`, before its
setup; TW Kelvin sets its games in 1992): a fixed number of days, its
era, between the host's calendar and the one its days count from. Like
the offset it only sets where the clock starts, so it needs nothing in
recordings either.

Known gap: within one run the clock moves only with the host's time, at
ticks. HooMan! reseeds its random numbers from the time for each of the
40 Ferrengi it builds, about 11,000 instructions apart (a few
milliseconds on a 386), well inside one 55 ms DOS clock tick, and it runs
in well under a tick here, so every Ferrengi comes out the same (and
other add-ons that reseed as often repeat themselves the same way). A
clock driven by the instruction count at period speed would not fix it
either: on a period PC the time between reseeds most likely came from
the disk, which the emulator does not charge. A fix would be a virtual clock for unattended runs (maintenance,
add-ons; never recorded) that charges period latency for file I/O as
well as instructions.

### Divergence

A replay checks itself: each journaled event must be taken at its count,
a tick's CS:IP must match, and the program must exit at the count it did.
Otherwise `Run` returns a `*dos.DivergedError` naming the instruction, so
an emulator change that breaks old recordings is caught, not silently
replayed wrong.

### Keeping failed runs

Unattended runs (rival seasons, maintenance) hit rare failures that
leave nothing to debug. With `TWVAULT_CRASH_DIR` set
(`game.CrashDirEnv`), every DOS program run on a game, sysop programs
included, is recorded; a run that ends well throws its recording away,
and one that exits non-zero or fails keeps a directory there with
`run.twrec`, `screen.txt` (the local screen, e.g. a Turbo Pascal
"Runtime error N at XXXX:YYYY", and where the CPU stopped) and
`after.zip` (the game directory as the run left it). `game.Replay` runs
the kept recording again exactly, sysop programs as the maintenance ran
them; `ReplayOptions.Patch` changes the restored files first (a bug fix,
say), and `Fork` lets the run go on live where the recording ends.
Recording costs a snapshot of the game directory per run, so leave it
unset for normal play.

### Resuming a run

A server that restarts (a deploy) can carry a live session over instead
of hanging up: the recording already holds everything needed to rebuild
it. The old server suspends the game (`Machine.Suspend`): at the next
batch boundary where the program waits for input it stops, with no
hang-up the program could see, and the recording ends there (an end
event with 1). The new server sets `Session.Resume` and runs the
session as usual: `Run` restores the snapshot, replays the journal at
full speed (`MaxBusy` held off) with the game's output going to
`Resume.CatchUp` (a screen model, to repaint the player's terminal from
one screen rather than the whole session's text), and at the end event
goes live (`Machine.GoLiveRecording`): keys come from `Session.In`, and
the run is recorded on.

- **One recording.** The resumed run writes a new file
  (`replay.CreateFrom`, `replay.Tee`): the old header and snapshot, the
  old journal without its end event, then the live run, so it replays
  start to finish as one session. Old files are never appended to: one
  may end in a torn gzip block, and blobs are written once.
- **The clock jumps.** Going live, the clock is set to the game's live
  time (`Session.now`, the host's time on the game's calendar), which
  is past the replayed time by however long the restart took. The
  program sees it at its next timer tick, which the journal notes like
  any tick, so the resumed recording replays; to the program it is a PC
  whose clock was set forward. A live time behind the replayed one
  (a pinned day across midnight, clock skew between hosts) is ignored.
- **What is lost.** Keys the player typed that the program had not yet
  looked at, and keys typed while catching up. A recording cut off
  without an end event (the process was killed) resumes from its last
  whole event, up to a second (`flushEvery`) before the program
  stopped: the player sees the game step back that far.
- **What cannot be resumed.** A session played through a helper: the
  helper's PC is not recorded. A replay that diverges (the new server's
  emulator runs the program differently, see Divergence) cannot resume
  either; the caller should restore into a scratch directory so the
  suspended game's files are still there to fall back on.

A 1.03d session at a prompt runs about 125,000 instructions a second
(idle polling, throttled by host sleeps), and a replay runs 60-70
million a second, so a session idle for two hours catches up in about
15 seconds; play that kept the CPU busy catches up at least twice as
fast as it was played (live play is held to `MaxBusy`).

## File format

Version 1. All integers are unsigned LEB128 varints unless noted.

1. Magic: the 8 bytes `TWVREC1\n`.
2. Header: length, then JSON:

   | field | |
   |-------|-|
   | `format` | 1 |
   | `twvault` | twvault's build version |
   | `game`, `version` | "tw2002", the version ID ("1.03d") |
   | `player`, `node` | the BBS user name, the node |
   | `start` | the program's clock at the start, RFC 3339 with its UTC offset; the whole run uses that offset |
   | `exe`, `tail`, `path`, `env` | how the DOS program was started |
   | `dir_sha256` | the starting game directory's tree hash |

3. Snapshot: length, then a zip of the game directory as the program
   started (every file and directory, entry times fixed at 1980-01-01).
   The tree hash is the SHA-256 of a line per entry in name order:
   `name\0<file sha256 hex>\n`, or `name/\n` for a directory. It names the
   starting state independently of the zip, so a server can store
   universe states once and refer to them.
4. Journal: a gzip stream, flushed at every keystroke and at least every
   second (a crash loses at most a second; a reader stops at the last
   whole event). Each event is a kind byte, the instruction count as a
   delta from the previous event's, then:

   | kind | | payload |
   |------|-|---------|
   | 1 | tick | clock as a signed varint delta (ns) from the previous tick's (the first from 0: Unix ns), CS:IP as `CS<<16 \| IP` |
   | 2 | keys | count, each input queue entry (a byte, `0x10000 \| BIOS key word`, or a mouse report, see above), then a byte: 1 if the hang-up became visible |
   | 3 | PIT read | the count read |
   | 4 | file time | DOS `date<<16 \| time` |
   | 5 | end | 0 if the program exited, 1 if the run stopped otherwise |

   Nothing follows the end event.

An 80 second 1.03d session (moves, trades, the computer) journals about
11 KB before compression; the snapshot of a 1.03d game is about 500 KB.

## Command line

```sh
twvault --mode 1.03d --record game.twrec      # play, recording
twvault replay game.twrec                     # show it, as fast as it runs
twvault replay --speed 1 game.twrec           # at the recorded pace
twvault replay --quiet --events ev.jsonl game.twrec   # its event stream
twvault replay --events ev.jsonl --to-turn 40 game.twrec  # stop after turn 40
twvault replay --events ev.jsonl --to-turn 40 --fork game.twrec  # play on from there
twvault replay --dir DIR game.twrec           # restore into DIR and keep it
twvault replay --quiet --gif clip.gif --from 1m --to 1m20s game.twrec  # a GIF clip
```

A replay restores the snapshot into a temporary directory (removed
after, unless `--dir` or `--fork`), never the player's game. It reports
whether the game exited where it did when recorded. `--to-turn` counts
the event stream's turns (`seq`), so it needs `--events`.

`--fork` replays to the end (or `--to-turn`), then hands the program the
keyboard and the host's clock, carrying on from the replayed time so the
game sees no jump. Keys typed while it replays are dropped. The game
directory is the fork's own copy, kept and named on exit. A fork is not
recorded yet: its recording would be "the parent recording up to count N,
then these inputs", which needs the parent's id in the header.

## Clips

`--gif FILE` renders the replay, or the part of it from `--from` to
`--to` (times into the session, e.g. `1m30s`), as an animated GIF of the
player's screen: `internal/clip` draws the output on the screen model
(`internal/screen`, which keeps each cell's VGA colours) in the IBM VGA
8x16 font, 9-dot cells, and the 16-colour palette, 720x400 pixels. A clip
from part way in opens on the screen as it was at `--from`.

Times come from the game's clock, which a replay reproduces
(`game.ReplayOptions.Output` gives each write with its time since the
recording's start), so a clip is paced as the session was played, at
the clock's 55 ms resolution. To keep clips small enough to share:
each frame stores only the rectangle of cells that changed, writes less
than 100 ms apart share a frame, a frame never shows for more than
1.5 s (a player thinking for a minute becomes a short pause), and the
last frame holds 3 s before the GIF loops. 20 seconds of play is
typically 100-300 KB. GIF and the standard library's `image/gif` only:
no ffmpeg, so the server and the vault build need nothing extra.

`--filters` restyles an exported clip (`clip.Filters`); a replay itself
never uses them. Each filter is named at most once, comma-separated:

| Filter | Values | Effect |
|---|---|---|
| `cut_dead_time` | on | pauses are cut to 100 ms instead of 1.5 s |
| `baud` | 14400, 9600, 2400 | text arrives at that modem speed (baud/10 characters a second), a frame's worth at a time |
| `timelapse` | 2, 4 | the clip plays that many times faster |
| `phosphor` | amber, green | a monochrome monitor: each VGA colour becomes a shade of the phosphor |
| `crt` | on | scanlines: every other row of pixels is dimmed |

The timeline filters apply in that order: pauses are capped first, a
modem then sends the squeezed session (a write starts when it was written
or when the one before has arrived, whichever is later, and pieces may
split escape sequences, as the screen model reads bytes one at a time),
and a timelapse divides the result. 2400 baud makes a clip about four
times as long as play. The visual filters change only the palette, so
frames still store just the cells that changed: a phosphor costs nothing
and scanlines about a quarter more. A barrel warp was left out: it made
text jagged and the GIF far bigger. `Options.GIFKey` names a rendered
GIF (range, pacing, filters and `clip.RendererVersion`) for caching.

## Verifying

`go test ./internal/dos -run Journal` records a small program that
hooks the timer, polls the keyboard while keys arrive at random moments
and prints what it reads of the clock, tick counts and PIT, then replays
it and requires the same output at the same instruction count; it also
checks a tampered journal is reported as diverged, and going live.

`go test ./internal/game -run TestRecordReplay103d` (about 45 s) makes a
1.03d universe, plays a new trader through alias and ship naming, the
computer (time, course plot), moves and a port trade with haggling, with
keys typed at random intervals, records it, replays it, and requires the
two event streams to match turn for turn (all fields but `t` and
`in_reply_to`) and the game directories to hash the same.
`TestRecordReplayWithHelper` (about 20 s) does the same for a session
played through Trade Wars Helper 8.8.

`go test ./internal/dos -run TestJournalSuspendResume` suspends a small
program, resumes it with the clock a year on, and replays the joined
journal. `go test ./internal/game -run TestSuspendResume103d` (about
35 s) plays a 1.03d session part way, suspends it, resumes it from the
recording into a new directory, requires the files and the screen at the
switch to be the suspended game's, plays on, and replays the resumed
recording to the same files and event stream. `TWVAULT_RESUME_TIMING=60s
go test ./internal/game -run TestResumeTiming` times the catch-up of a
session left idle that long.

`go test ./internal/game -run TestReplayClip103d` records a session,
replays it with its output timed and renders half of it as a GIF;
`go test ./internal/clip` renders that session's timed output
(`internal/clip/testdata`, written by the former with
`TWVAULT_CLIP_TESTDATA=1`) and checks frames, sizes and pacing.

What a replay does not repeat: each event's `t` (wall time since the
stream started), and `in_reply_to` (a helper's send id; the keys
themselves are journaled like the player's).

## Next: keyframes and seeking

Seeking to turn 4000 of a long game means replaying from the start of
its session. Full machine snapshots would make that fast: CPU registers,
the 1 MB of memory, the machine's device state (PIC, PIT, UART, video,
console, idle tracker, clock), the open file handles (name, mode,
position, locks) and find states, plus the game directory's files at
that instant, written as a keyframe tagged with its instruction count.
A replay would start from the nearest keyframe before the target and
apply the journal from its count on, since the journal is keyed by
count, not by position from the start. The design keeps that open:
journal events carry absolute counts (as deltas), all host-dependent
machine state is named above, and the gate's held keys and the journal's
`pullAt` are the only replay state outside the machine.

A keyframe would also bound how long resuming a run takes (above): a
suspended session would replay from its last keyframe, not its start.
A keyframe also makes a fork recordable on its own (start from the
keyframe instead of a directory snapshot), and lets the server store
per-session snapshots as the product plan has it.
