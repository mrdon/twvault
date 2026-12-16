# twvault

Runs 1990s TradeWars-era DOS doors (and 3.x Win32 builds) on built-in
emulators: `internal/cpu` + `internal/dos` (DOS), `internal/w32` (Win32),
`internal/game` (versions, sessions, setup). `cmd/twvault` is the CLI,
`cmd/twweb-wasm` the browser build; keep it compiling
(`GOOS=js GOARCH=wasm go build ./cmd/twweb-wasm`).

- `go test ./internal/dos ./internal/game` runs real games and takes
  minutes; run the package you touched first.
- Never point a test run at a real player's data: set `XDG_DATA_HOME` to
  a scratch directory.
- Comments explain why; keep files under ~500 lines.

## Event stream (mandatory)

Any work on game events (new versions, decoders, parsers, UIs) MUST
conform to [docs/events.md](docs/events.md):

- Do not invent ad-hoc fields or event types. Extend docs/events.md and
  `internal/events/schema.go` first; bump the schema version (`v`) on any
  breaking change.
- L2 events (status, sector, port, msg, notice) stay version-neutral.
  Version-specific knowledge belongs in a decoder under
  `internal/events/<version>`, registered by version ID.
- Respect fog of war: L2 events carry only what the player was shown, or
  their own state. Decode only the player's own records from data files,
  never other players', sectors or ports the game is not displaying.
  Exception: every sector's warps are player knowledge (the course
  plotter maps them all for no turns), sent as `warp_map`; nothing else
  of an undisplayed sector is. Raw file I/O stays behind `--events-raw`. Only a referee may read all
  records (`internal/tw103d/census`), and what it reads never feeds
  events, players or rivals. Exception: once a game has ended, its
  end-of-game stats may show every trader's census, day by day; never
  while it is live. Exception: while a game is live, its public score
  may show each trader's total only, once a game day, rounded to the
  nearest 100.
- Test parsers and decoders against output captured from a real session
  (testdata), not invented samples, wherever one can be produced.

## Recording and replay

Recordings ([docs/replay.md](docs/replay.md)) replay a DOS session
exactly from a journal of what the program observed from the host. Any
new way for a DOS program to observe the host (time, input, host file
metadata, anything nondeterministic) must go through the machine's clock
(`Machine.Now`), the input gate, or `Machine.observe`, and be listed in
docs/replay.md; otherwise replays diverge.
