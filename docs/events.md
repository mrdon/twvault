# Game event stream

`twvault --events FILE` (or `TW_EVENTS=FILE`) writes a TradeWars session
as JSON lines, one event per line, so helpers (SWATH-style trackers,
bots, UIs) can follow the game without scraping a terminal. This document
is the contract. `internal/events/schema.go` holds the matching Go types;
when they disagree, fix the code. A session recorded with `--record`
replays to the same stream ([replay.md](replay.md)).

Schema version: **1**.

## Rules

- Every line is one JSON object with `v` (schema version), `t`
  (milliseconds since the stream started) and `type`.
- Consumers must ignore fields and event types they do not know. Adding
  an optional field or a new event type is not a breaking change; it is
  documented here first. Renaming, removing or changing the meaning of a
  field is breaking and bumps `v`.
- Optional fields are left out when unknown. Absent means "not known",
  never zero.
- Semantic (L2) events are **version-neutral**: the same fields mean the
  same thing for TW2002 1.03d and 3.x. Version-specific knowledge lives
  in decoders, not in the schema.
- **Fog of war**: L2 events hold only what the game showed the player,
  or the player's own state. A decoder reading data files may only
  decode the player's own records, and records of things the game is
  displaying to the player at that moment.

## Layers

| Layer | Events | Default |
|-------|--------|---------|
| L0 raw | `open` `close` `read` `write` `lock` `unlock`; a turn's `keys`/`out` | file events only with `--events-raw` |
| L1 turns | `turn` | on |
| L2 semantic | `status` `sector` `port` `trade` `msg` `notice` | on |
| session | `start` `exit` | on |
| input channel | `error` | with `--events-in` |

L0 file events show everything the game reads, the whole universe
included, so they are opt-in: `--events-raw` (or `TW_EVENTS_RAW=1`).
`start.raw` says whether they are on.

Order: L0 file events come as the game makes them, before the turn whose
output they led to. A turn is written when the game waits for input (see
"Where a turn ends"). The L2 events for a turn follow its `turn` line and
carry its `seq`.

## Session events

`start`: `game` ("tw2002"), `version` (twvault's version ID, e.g.
"1.03d", "3.34b"), `player` (the BBS user name the game was given; the
trader may use an alias), `node`, `raw`.

`exit`: the game exited.

## L0: file events (raw only)

| type | fields |
|------|--------|
| `open`, `close` | `file`, `handle` |
| `read`, `write` | `file`, `off`, `len`, `data` (hex, at most 4096 bytes), `truncated` (true if `data` is cut) |
| `lock`, `unlock` | `file`, `off`, `len` |

Back-to-back reads (or writes) continuing through a file are merged into
one event.

## L1: turn

One exchange: what the player sent since the previous turn and what the
game printed until it next waited for input with an answer to show.

| field | |
|-------|-|
| `seq` | 1, 2, 3...: increases by one per turn |
| `keys` | keys sent (CP437 decoded to UTF-8) |
| `out` | output, CP437 decoded, ANSI escapes kept |
| `text` | `out` with escapes stripped. Cursor positioning is lost, so drawn screens garble; use `screen` for those |
| `screen` | the rendered 80x25 screen at the wait: rows, trailing blanks trimmed, blank rows at the bottom left out |
| `cursor` | `[row, col]`, 0-based |
| `prompt` | `{"kind", "line"}`: what the game waits for, and the cursor's row up to the cursor (or the row above, when the prompt ended with a newline) |
| `in_reply_to` | the `id` of the `send` whose keys this turn holds (see "Input channel"); absent for the player's own keys |

### Where a turn ends

The game "waits" when it sits polling or blocked on the keyboard with
nothing to read. At each wait, everything printed and typed since the
previous turn becomes a turn, except when the output is only the echo of
the keys typed, which means the player is typing an answer at a line
prompt. Then nothing is written and the turn goes on. Output counts as
echo when, ANSI escapes aside, every character is one of the keys typed
(in either case), a `*` in place of one (passwords), or the backspace,
space and backspace that erase one, and there are at most three
characters per key. No output at all is echo too: the game has not read
the keys yet, or ignored them. Anything else, a newline included, is an
answer. Output with no keys typed is always a turn (a message arriving).

So `m`, `8`, `3`, Enter at "To which Sector [1] ?" gives two turns: keys
`m` with the move prompt, then keys `83\r` with the warp and the next
prompt. A key the game answers right away (a command key, Y/N, a menu
choice) is a turn of its own. A key the game ignores joins the next
turn's `keys`. A port trade is a turn per question: the quantity, each
offer.

A turn held back as echo is written anyway once nothing more has been
typed or printed for 5 seconds (a line left half typed), and when the
game exits.

Prompt kinds: `command`, `computer`, `cim`, `port_haggle` (any prompt in
port trading: quantity or offer), `planet`, `citadel`, `stardock`,
`corp`, `yes_no`, `number`, `text`, `pause`, `menu`, `unknown`.
Classification is heuristic (`internal/events/prompt.go`); `unknown` is
an honest answer.

## L2: semantic events

All carry `seq` (the turn they came from) and `source`:

- `text`: parsed from what the game printed
- `file`: decoded from the game's own data file I/O
- `cim`: parsed from 3.x's computer interrogation mode

A consumer that gets the same kind of event from two sources should
prefer the later one; `file` is exact, `text` is what the player saw.

### status

The player's own state. A `file` status is a full snapshot of what the
version's records hold, sent when it changes. A `text` status has only
what that screen showed (the `I` display, or "You have 263 credits and 15
empty cargo holds.").

| field | type | |
|-------|------|-|
| `trader` | string | trader name, rank title removed |
| `rank` | string | rank title ("Civilian") |
| `ship`, `ship_type` | string | |
| `sector` | int | current sector |
| `turns` | int | turns left |
| `credits` | int | |
| `holds` | int | total holds |
| `holds_empty` | int | |
| `cargo` | object | `fuel_ore`, `organics`, `equipment`: holds of each |
| `colonists` | int | holds of colonists |
| `fighters`, `shields` | int | |
| `alignment`, `experience` | int | |
| `corp` | int | corp number, 0 when on none |
| `times_blown_up` | int | |

### sector

A sector display the player was shown.

| field | type | |
|-------|------|-|
| `sector` | int | |
| `cluster` | string | "The Federation", "uncharted space"... |
| `unexplored` | bool | the display said it was unexplored |
| `beacon` | string | |
| `port` | object | `name`, `class` (0-9), `trade` ("BBS": buys or sells fuel ore, organics, equipment; absent for special classes) |
| `planets` | list | `{name, class}` |
| `traders` | list | `{name, rank, kind, corp, fighters, ship, ship_type}`; `kind` absent for players, else "ferrengi", "alien", "federal" |
| `ships` | list | unmanned ships, same shape |
| `fighters`, `mines` | object | `{count, owner, mode}`: owner "yours" or as printed; fighters' mode "defensive", "offensive", "toll" |
| `nav_haz` | int | percent |
| `warps` | list of int | |
| `unparsed` | list of string | display lines not understood, for decoders to grow into |

### port

A port's trade report (docking, or the computer's port report).

| field | type | |
|-------|------|-|
| `sector` | int | when known |
| `name` | string | |
| `class` | int | when known |
| `products` | list | `{product, status, amount, percent, on_board}`: product `fuel_ore`/`organics`/`equipment`, status `buying`/`selling` |

### trade

A step of trading one product at a port, so a helper can trade and
haggle without reading the text. Each question the port asks is a
`port_haggle` prompt and a `trade` event of that turn; one turn can hold
several steps (the end of one product's trade and the next product's
quantity question).

| field | type | |
|-------|------|-|
| `step` | string | `quantity`, `offer`, `done` or `failed` (below) |
| `product` | string | `fuel_ore`, `organics`, `equipment` |
| `side` | string | the player's side: `buy` (the port sells) or `sell` |
| `sector`, `port` | int, string | where, when known (the port's name) |
| `available` | int | `quantity`: how many the port will trade ("We are selling up to 1760") |
| `on_board` | int | `quantity`: holds of the product the player has |
| `default` | int | `quantity`: the amount the game suggests, what Enter answers: the most the player can trade |
| `quantity` | int | `offer`, `done`, `failed`: the units agreed |
| `price` | int | `offer`: the port's price for all the units, what Enter answers. `done`: the credits paid or received. `failed`: the port's last price |
| `counter` | int | the player's offer this step answers; absent when the player took the port's price |
| `final` | bool | `offer`: the port called it its final offer |
| `experience` | int | `done`: experience points the trade earned, when the game said |
| `text` | string | what the port said beyond the numbers, lines joined with `\n`: a complaint about the amount, the haggling banter ("My patience grows short with you."), the words it accepted or refused with |

Steps:

- `quantity`: the port asks how many to buy or sell. Answer with a
  number and `\r` (`0\r` skips the product). An amount the port refuses
  asks again: another `quantity` with the complaint in `text`.
- `offer`: the port names its `price` for `quantity` units. Answer
  with `\r` to take it, or with a counter-offer and `\r`. The port may
  come back with another `offer` (`counter` holds what the player
  offered).
- `done`: the trade went through at `price`.
- `failed`: the port broke off the haggling ("We're not interested.",
  or a counter-offer it found insulting); nothing was traded.

### msg

A message: `channel` (`fedcomm`, `subspace`, `hail`, `private`,
`system`), `from`, `body` (lines joined with `\n`). 1.03d has no live
radio: its mail ("Received from X at ...") is `private`, or `system`
when from the game ("Deployed Fighters", "The Ferrengi", "Shipboard
Computer", "The Federation").

### notice

Something that happened to the player: `kind`, `text` (the line or
lines it came from) and, when known, `sector`, `who`, `count`. Kinds are
open-ended; consumers ignore ones they do not know. Notices come from
what the game printed live and from the lines of the player's mail (a
`msg` event of the same turn), which is how 1.03d reports what happened
while the player was away. Defined so far:

| kind | |
|------|-|
| `busted` | caught stealing at a port |
| `fighters_destroyed` | `who` destroyed `count` fighters |
| `probe_destroyed` | your fighters in `sector` destroyed an ether probe |
| `attacked` | fighters attacked the player's ship in `sector`: `count` of the player's fighters were destroyed; `who` owns the attackers, when shown |
| `ship_destroyed` | the player's ship or escape pod was destroyed, by `who` when shown |
| `destroyed_ship` | the player destroyed `who`'s ship |
| `entered_sector` | `who` entered `sector`, the player's or one the player's fighters guard |
| `left_sector` | `who` left the player's sector |
| `no_turns` | the player has no turns left for what they tried (a move, docking) |

Reserved for decoders to come: `photon_hit`, `mine_hit`.

## Input channel

`twvault --events-in PATH` (or `TW_EVENTS_IN=PATH`, needs `--events`)
reads commands from PATH, one JSON object per line, and types keys into
the game for the player. Replies come back on the event stream.

PATH is a regular file or a FIFO. A regular file is followed like
`tail -f`: it is created if missing, lines already in it when twvault
starts are skipped (they were for an earlier session), and lines
appended later are read (a truncated file is read again from the top).
So, by hand:

```sh
echo '{"type":"send","id":"1","keys":"i"}' >> in.jsonl
```

A FIFO (`mkfifo`) works the same, without the history. The web build
will take the same commands from JavaScript (`Log.Command`, `Log.Send`
in `internal/events`).

### send

```json
{"type":"send","id":"a1","keys":"m83\r"}
```

| field | |
|-------|-|
| `keys` | what to type, as if by the player. A JSON string: write Enter as `\r`, backspace `\b`, Escape `\u001b`. `\n` is sent as a line feed, which games do not take for Enter. Every character must be in CP437 (`é` is fine, `☃` is not); at most 1024 bytes |
| `id` | optional; echoed as the reply turn's `in_reply_to`. Without one the reply is not marked |
| `wait_for` | optional: a prompt kind (`"command"`) or a list of them (`["command","computer"]`). The keys are typed only when the game waits at a prompt of one of these kinds |
| `timeout_ms` | optional: if the send is still queued this many milliseconds after it was accepted, it is dropped with an `error` event |

Unknown fields are ignored. Delivery:

- Sends are queued (at most 64) and typed one at a time, in order. A
  send is typed only when the game is waiting for input and nothing is
  pending since the last turn: never into output still printing, nor into
  a line the player is part way through typing (that line is finished
  first, or cut by the 5 second echo timeout).
- All of a send's keys go into the game's keyboard queue at once. Games
  often empty the queue before asking something, so keys meant for the
  next prompt can be lost: 1.03d drops the `83\r` of `m83\r`, and waits
  at "To which Sector". Send one prompt's answer at a time, and the next
  when its prompt comes (`wait_for` helps). Its turn is the next one cut after
  typing; the turn carries `in_reply_to` and holds the send's keys (and
  any keys the player typed in the meantime). The next send waits for
  that turn.
- Without `wait_for`, a send is typed at whatever prompt the game is
  waiting on: check the last turn's `prompt` before sending. A key the
  prompt ignores gives an empty reply turn after the 5 second echo
  timeout. End a line answer with `\r`, or its reply also waits for the
  timeout.
- With `wait_for`, the prompt is the last turn's `prompt.kind` (nothing
  is pending, so the game is still waiting there). At any other prompt
  the send stays queued and the player plays on; the sends behind it
  wait too, so order is kept. So a helper can queue
  `{"keys":"i","wait_for":"command"}` while the player sits at a Y/N
  question, and the `i` is typed once the player has answered and the
  game is back at the command prompt. Prompt kinds are heuristic: an
  `unknown` prompt only matches `wait_for` `"unknown"`.
- `timeout_ms` is checked each time the game waits for input, so a send
  times out at the first wait after its deadline. The error says why:
  "timed out waiting for a command prompt", or "timed out before the keys
  were typed" (no `wait_for`: the game never waited with nothing pending).
- The player keeps typing as usual; their keys and a helper's share one
  keyboard queue.

### abort

```json
{"type":"abort"}
```

Drops every queued send; each gets an `error` event, "aborted". A send
already typed is not undone (its reply turn still comes).

### error

A command was rejected, or never typed.

| field | |
|-------|-|
| `id` | the command's `id`, when it had one |
| `error` | why: not JSON, unknown type, no keys, a character not in CP437, too long, queue full, an unknown `wait_for` kind, a negative `timeout_ms`, timed out, "aborted", or "the game exited before the keys were typed" (sends still queued at exit, written before `exit`) |
| `line` | for a line that could not be taken as a command, the line as read (first 200 bytes) |

Commands that are accepted get no event of their own: the reply is the
turn. Commands after `exit` are ignored.

### Playing from events alone

`examples/pairtrader` is a bot that plays 1.03d from this stream and
`send` alone, never reading `text`: the `status`, `sector`, `trade` and
`notice` events, and each turn's `prompt.kind`. It explores until it
knows two adjacent ports where one sells what the other buys, then
trades between them. Its test (`go test ./examples/pairtrader`) runs it
on a new universe and checks it bought, sold and came back to buy
again at a profit. Two things it relies on: it answers a turn only once
the stream has been quiet for a moment (a turn's L2 events follow its
line, with nothing marking the last), and it sends one prompt's answer
at a time, each with `wait_for` the prompt kind it expects.

### Planned: named commands

Not implemented; a design for a later version. A `do` command would
name an action instead of its keys, and a version-specific layer (next
to the decoders) would type it one prompt at a time and answer with a
`done` event carrying the command's `id` and `ok` (or `error`):

```json
{"type":"do","id":"m1","action":"move","sector":83}
{"type":"do","id":"t1","action":"trade","buy":{"organics":"max"},"sell":"all","haggle":"auto"}
```

`move` would answer warnings about avoided sectors and report
`no_turns` or a non-adjacent sector as an error; `trade` would dock,
answer each `trade` step, and report what was traded. Until then a
helper does the same with `send`, as the example bot does.

## Versions

| version | decoder | L2 sources |
|---------|---------|------------|
| 1.03d | `internal/events/tw103d` | text; status from the player record in TWDATA.DAT |
| others | `internal/events/twtext` | text only |

Adding a version: write a decoder (implementing `events.Decoder`) in
`internal/events/<version>`, register it for its version IDs, add it to
`internal/events/decoders`, and test it on captured real output.

Notes for 3.x (TW2002 v3.34b, on the Win32 emulator): CIM (`^` gives
the `:` prompt; `I` prints warp lines like ` 260  399  659`, `R` port
lines like ` 320 -  890 100% - 1790 100%   2516  99%`, `F` routes, `Q`
prints ENDINTERROG) should produce `sector` (warps only) and `port`
events with source `cim`. Data: twsect.dat (150-byte records),
twuser.dat (500), twship.dat (153), twport.dat (126, by port id), the
current sector in TWINDEX.NDX, credits as Turbo Pascal Real48
(`events.Real48`). The 3.x sector display brackets unexplored warps,
`(2)`, which `twtext` already handles.
