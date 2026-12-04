# twmp

twmp is an experimental product built on twvault: turn-based multiplayer
TradeWars 2002 v1.03d, run on a server. Players take turns one at a time
in small invite-only universes, as BBS callers did. Planned features:
replays and highlight clips, shared "can you do better?" savepoints, and
bot rivals.

Players see it as **TW Kelvin**: an alternate timeline where TradeWars
stayed one caller at a time instead of going multi-node. Use that name in
anything players see (pages, emails), never "twmp", and don't use
"TradeWars" as the product's name (it may describe the game it runs).
The code, binary and env vars stay `twmp`; the Dokku app is `twkelvin`.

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
touched it in 30 years. Make it easy and quick to get the nostalgia hit.
Desktop first; mobile is deferred. Keep it authentic: the ANSI terminal
is the centre of the experience. Don't add onboarding aimed at new
players.

Read `docs/vision.md` before building product features. It holds the
current product direction: core screens, themes, replays and clips, the
multiplayer model, what's parked, and the build order.

## Deployment

twmp deploys to Dokku on apps.twdata.org as its own app, like twvault's
twweb and ../kit, at https://twkelvin.twdata.org. CI's `deploy-twmp` job
pushes main to it after twmp's tests pass against Postgres. It builds
from the repository root using `twmp/Dockerfile` and `twmp/app.json`
(health check `GET /health`; listens on `$PORT`). One-time setup (done):

    dokku apps:create twkelvin
    dokku builder-dockerfile:set twkelvin dockerfile-path twmp/Dockerfile
    dokku app-json:set twkelvin appjson-path twmp/app.json
    dokku storage:ensure-directory twkelvin
    dokku storage:mount twkelvin /var/lib/dokku/data/storage/twkelvin:/data
    dokku postgres:create twkelvin-db
    dokku postgres:link twkelvin-db twkelvin  # sets DATABASE_URL
    dokku domains:set twkelvin twkelvin.twdata.org
    dokku config:set twkelvin TWMP_BASE_URL=https://twkelvin.twdata.org ...
    dokku letsencrypt:enable twkelvin     # once DNS points at the host
    dokku config:set --encoded twkelvin TW_1X_KEY=...  # plays 1.03d registered

Keep it a separate app from twweb and kit, so a flood or crash in twmp
can't take them down.

## Storage

Games live in the data directory (`-data` / `$TWMP_DATA`; `/data` in
the container, a Dokku storage mount on the host). twmp refuses to start
if the directory isn't writable. The container runs as uid 32767, which
matches what `storage:ensure-directory` gives the host directory.

Design storage so it can move to an object store (DigitalOcean Spaces)
later without a redesign:

* The durable record of a game is write-once blobs: the initial universe
  files, each session's recording, and periodic snapshots, keyed by
  universe and session. Never edit a blob in place; write a new one.
* Put blob access behind a small interface (put/get/list by key) with a
  filesystem implementation first. Spaces then becomes a second
  implementation.
* The game runs from a local working directory, because the emulator
  maps a real directory as drive C:. Treat it as a cache that can be
  rebuilt from the latest snapshot and the recordings after it.
* Mutable state that isn't a blob (players, universes, the turn queue
  and leases, invites, highlight and challenge metadata, blob keys)
  belongs in Postgres, through `$DATABASE_URL`. Use twmp's own Dokku
  Postgres service (`twkelvin-db`), never kit's database, so twmp's data and
  load stay isolated from the brewery app.

## Web app and accounts (mandatory)

Layout: `internal/config` (env), `internal/sitecfg` (admin settings), `internal/db` (pool, embedded goose
migrations, `testdb`), `internal/users`, `internal/auth` (sign-in,
sessions, CSRF, `RequireUser`/`RequireRole`), `internal/admin` (audited
admin actions), `internal/audit`, `internal/mail`, `internal/web`
(handlers, `templates/`, `static/`). Design: `docs/accounts.md`.

* Migrations are additive only: new tables, columns and indexes. Never
  drop, rename or rewrite in place. They run at boot, before serving.
* Users are global. Never add a tenant column to `users`. Things users
  own get `owner_kind`/`owner_id` so orgs can own them later (see the
  design doc).
* Check access with `auth.RequireUser` / `auth.RequireRole(role)`. Never
  compare roles inline in handlers. Admin changes go through
  `internal/admin` so each one writes an audit row in the same
  transaction.
* Store only hashes of tokens (sessions, sign-in links). The exceptions
  are a game's invite link and a clip's share link: their tokens are kept
  so the owner can see and copy the link any time, as with Discord
  invites, and the owner can revoke it or replace it with a new one. Every POST form includes `{{template "csrf" $}}`.
* The CSP allows no inline script or style. Templates use classes from
  `static/twmp.css`, never `style=` attributes (a test checks this).
* Server-wide settings admins can change belong in `internal/sitecfg`
  (one definition each: label, help, range, default, env var), changed
  through `internal/admin` and shown on Sysop → Settings. Read them on
  each use instead of caching them at boot.
* Dev shortcuts (`TWMP_DEV`) stay behind config's localhost check.
* Tests use a real Postgres via `internal/db/testdb` (`make -C twmp
  test`). They make their own uniquely named users and don't truncate
  tables. Use `testdb.Fresh` when a test depends on global counts.
