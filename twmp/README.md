# TW Kelvin (beta)

Multiplayer **TradeWars 2002 v1.03d** in your browser. The original
TW2002.EXE runs unmodified on twvault's emulator. One trader plays at a
time, as on a single-node BBS: call in, play your turns, hang up, and the
next trader gets the game.

### [▶ Play now at twkelvin.twdata.org](https://twkelvin.twdata.org)

Sign in with your email, pick a handle, join a game from Browse and press
Play. Free, nothing to install.

## Gallery

<table>
<tr><td align="center"><img src="docs/images/hud-lcars.png" alt="HUD, LCARS skin" width="100%"><br><sub>HUD, LCARS skin</sub></td><td align="center"><img src="docs/images/hud-win95.png" alt="HUD, Win95 skin" width="100%"><br><sub>HUD, Win95 skin</sub></td><td align="center"><img src="docs/images/hud-bbs.png" alt="HUD, BBS skin" width="100%"><br><sub>HUD, BBS skin</sub></td></tr>
<tr><td align="center"><img src="docs/images/classic-bbs.png" alt="Classic, BBS skin" width="100%"><br><sub>Classic, BBS skin</sub></td><td align="center"><img src="docs/images/classic-menu.png" alt="Classic, the $ menu" width="100%"><br><sub>Classic, the $ menu</sub></td><td align="center"><img src="docs/images/classic-win95.png" alt="Classic, Win95 skin" width="100%"><br><sub>Classic, Win95 skin</sub></td></tr>
</table>

## Features

- Computer rivals with their own styles (merchant, raider, warlord,
  baron...) who play between human calls
- Daily or rolling turns, and "Email me when it's free" when someone else
  is on
- Kelvin Helper: trade at any port, auto-haggle, pair trading, explore with
  density scans, path and port reports
- Classic, HUD or Off layouts, in BBS, Win95 or LCARS skins
- Trade Wars Helper 8.8 (1995) for players who want the real thing
- Daily Log, rankings, recordings of every call and GIF clips
- Your own games: TEDIT settings, 1990s sysop add-ons, renamed ships and
  presets, private or public

## Run your own

TW Kelvin is one Go server plus Postgres. To try it locally (Go and
Docker needed):

    make -C twmp serve      # Postgres on 5491, then the server on http://localhost:8090

For a real server, build `twmp/Dockerfile` from the repo root, give it a
`DATABASE_URL`, and set `TWMP_BASE_URL` and the SMTP variables (see
Configuration under Development). It runs on Dokku as-is.

<details>
<summary>Development</summary>

Turn-based multiplayer TradeWars 2002 on a server, shown to players as
TW Kelvin. See `CLAUDE.md` for
the rules of the road and `docs/accounts.md` for how accounts work.

### Run it locally

You need Go and Docker.

    make -C twmp serve      # starts Postgres (port 5491), then twmp in dev mode

Open http://localhost:8090 and sign in. Dev mode (`TWMP_DEV=1`) gives you
two shortcuts:

* With no SMTP configured, the email sign-in link is printed in the
  terminal instead of sent.
* A "Dev login" form on the sign-in page signs you in as any address.
  `sysop@example.com` is an admin, via `TWMP_ADMIN_EMAILS`.

Other targets: `make -C twmp test` (tests against the local Postgres),
`vet`, `db` (psql), `db-reset`, `down`, `docker-build`. Tests skip
themselves when no database is reachable. Point them elsewhere with
`TWMP_TEST_DATABASE_URL`.

### Configuration

Everything is an environment variable. On Dokku, set them with
`dokku config:set twkelvin ...`.

| Variable | Needed | Meaning |
|---|---|---|
| `DATABASE_URL` | yes | Postgres; set by `dokku postgres:link twkelvin-db twkelvin` |
| `TWMP_BASE_URL` | yes (prod) | Public origin, e.g. `https://twkelvin.twdata.org`; used for links, OAuth callbacks and `Secure` cookies |
| `TWMP_SMTP_HOST`, `TWMP_SMTP_PORT` (587), `TWMP_SMTP_USERNAME`, `TWMP_SMTP_PASSWORD` | yes (prod) | Outgoing mail relay |
| `TWMP_SMTP_SECURITY` | no | `tls` (implicit, default on 465), `starttls` (default otherwise) or `none` |
| `TWMP_MAIL_FROM` | with SMTP | e.g. `TW Kelvin <noreply@twdata.org>` |
| `TWMP_ADMIN_EMAILS` | no | Comma-separated addresses made admin when they sign in |
| `TWMP_GOOGLE_CLIENT_ID`, `TWMP_GOOGLE_CLIENT_SECRET` | no | Shows "Continue with Google" |
| `TWMP_GITHUB_CLIENT_ID`, `TWMP_GITHUB_CLIENT_SECRET` | no | Shows "Continue with GitHub" |
| `TWMP_GAME_RETENTION_DAYS`, `TWMP_MAX_GAMES_PER_USER`, `TWMP_MAX_GAMES` | no | Starting values for the game limits (defaults 14 days, 3, 1000; `0` means none). Admins change them live under Sysop → Settings, which overrides these |
| `TWMP_DEV` | never in prod | Dev shortcuts; refused unless the base URL is localhost |
| `TWMP_DATA`, `PORT`, `TW_LOG` | set by the Dockerfile | Data directory, listen port, log destination |

OAuth callback URLs to register with each provider:

* Google (Cloud Console, OAuth client of type "Web application"):
  `<TWMP_BASE_URL>/auth/google/callback`
* GitHub (Settings, Developer settings, OAuth Apps):
  `<TWMP_BASE_URL>/auth/github/callback`

### Admin

`/admin` is for admins only. It has counts, user search, and a page per
user with their identities, sessions, roles, enable/disable and "sign
out everywhere". Every admin action is written to the audit log at
`/admin/audit`.

Grant or revoke a role from the shell. The user must have signed in once.

    dokku run twkelvin twmp admin grant you@example.com          # admin
    dokku run twkelvin twmp admin revoke someone@example.com moderator

</details>
