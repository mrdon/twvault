# twmp

twmp is an experimental product built on twvault: turn-based multiplayer
TradeWars 2002 v1.03d, run on a server. Players take turns one at a time
in small invite-only universes, as BBS callers did. Planned features:
replays and highlight clips, shared "can you do better?" savepoints, and
bot rivals.

It lives in this repository for now and may move to its own repository,
or be deleted.

## Boundary rules (mandatory)

* Dependencies go one way. twmp may import any twvault package, including
  `internal/...`. Nothing outside `twmp/` may import twmp.
  `architecture_test.go` enforces this.
* Engine features belong in twvault, not here: emulator hooks, the event
  stream (`internal/events`, `docs/events.md`), the screen model,
  recording and replay, and snapshots. If twmp needs one, add it to
  twvault as a general feature that the vault can use too.
* The product belongs here: the server, lobby, turn leases, storage,
  bots, highlights, the replay viewer and challenge UI, and twmp's own
  web app.
* Consume game events only through the schema in `docs/events.md`. Don't
  parse terminal text in twmp.
* twmp has its own binary (`twmp/cmd/twmp`). Don't add it to twvault's
  release (`.goreleaser.yaml`) or to twvault's web build.

## Audience

The audience is people who played TradeWars on BBSes and may not have
touched it in 30 years. Make it easy and quick to get the nostalgia hit,
on any device, phones included. Keep it authentic: the ANSI terminal is
the centre of the experience. Don't add onboarding aimed at new players.

## Deployment

twmp deploys to Dokku on apps.twdata.org as its own app, like twvault's
twweb and ../kit. It builds from the repository root using
`twmp/Dockerfile` and `twmp/app.json` (health check `GET /health`;
listens on `$PORT`). One-time setup, done by Don:

    dokku apps:create twmp
    dokku builder-dockerfile:set twmp dockerfile-path twmp/Dockerfile
    dokku app-json:set twmp appjson-path twmp/app.json

Universe data will need a persistent volume (`dokku storage:mount`) once
the server stores games. Keep it a separate app from twweb and kit, so a
flood or crash in twmp can't take them down.
