# Game event stream

`twvault --events FILE` (or `TW_EVENTS=FILE`) writes a TradeWars session
as JSON lines, one event per line, so helpers (SWATH-style trackers,
bots, UIs) can follow the game without scraping a terminal. This document
is the contract. `internal/events/schema.go` holds the matching Go types;
when they disagree, fix the code.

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
| L2 semantic | `status` `sector` `port` `msg` `notice` | on |
| session | `start` `exit` | on |

L0 file events show everything the game reads, the whole universe
included, so they are opt-in: `--events-raw` (or `TW_EVENTS_RAW=1`).
`start.raw` says whether they are on.

Order: L0 file events come as the game makes them, before the turn whose
output they led to. A turn is written when the game waits for input. The
L2 events for a turn follow its `turn` line and carry its `seq`.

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
game printed until it next waited for input.

| field | |
|-------|-|
| `seq` | 1, 2, 3...: increases by one per turn |
| `keys` | keys sent (CP437 decoded to UTF-8) |
| `out` | output, CP437 decoded, ANSI escapes kept |
| `text` | `out` with escapes stripped. Cursor positioning is lost, so drawn screens garble; use `screen` for those |
| `screen` | the rendered 80x25 screen at the wait: rows, trailing blanks trimmed, blank rows at the bottom left out |
| `cursor` | `[row, col]`, 0-based |
| `prompt` | `{"kind", "line"}`: what the game waits for, and the cursor's row up to the cursor (or the row above, when the prompt ended with a newline) |
| `in_reply_to` | the `id` of the `send` that produced this turn (input channel; not yet implemented) |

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

### msg

A message: `channel` (`fedcomm`, `subspace`, `hail`, `private`,
`system`), `from`, `body` (lines joined with `\n`). 1.03d has no live
radio: its mail ("Received from X at ...") is `private`, or `system`
when from the game ("Deployed Fighters", "The Ferrengi", "Shipboard
Computer", "The Federation").

### notice

Something that happened to the player: `kind`, `text` (the line it came
from) and, when known, `sector`, `who`, `count`. Kinds are open-ended;
consumers ignore ones they do not know. Defined so far:

| kind | |
|------|-|
| `busted` | caught stealing at a port |
| `fighters_destroyed` | `who` destroyed `count` fighters |
| `probe_destroyed` | your fighters in `sector` destroyed an ether probe |

Reserved for decoders to come: `attacked`, `entered_sector`,
`left_sector`, `ship_destroyed`, `photon_hit`, `mine_hit`.

## Input side (specified, not implemented)

A helper will send commands as JSON lines on an input channel:

```json
{"type":"send","id":"a1","keys":"m83\r"}
```

`keys` are typed as if by the player. The turn their output ends up in
carries `"in_reply_to":"a1"`. Further command types (`wait_prompt`,
`abort`) will be added here before they are implemented.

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
