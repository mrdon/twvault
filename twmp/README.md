# TW Kelvin (beta)

TradeWars 2002 v1.03d in your browser, with other players. Like a
single-node BBS, one person plays at a time.

### [▶ Play now at twkelvin.twdata.org](https://twkelvin.twdata.org)

Free, nothing to install. Sign in with your email and join a game.

## Gallery

<table>
<tr><td align="center"><img src="docs/images/hud-lcars.png" alt="HUD, LCARS skin" width="100%"><br><sub>HUD, LCARS skin</sub></td><td align="center"><img src="docs/images/hud-win95.png" alt="HUD, Win95 skin" width="100%"><br><sub>HUD, Win95 skin</sub></td><td align="center"><img src="docs/images/hud-bbs.png" alt="HUD, BBS skin" width="100%"><br><sub>HUD, BBS skin</sub></td></tr>
<tr><td align="center"><img src="docs/images/classic-bbs.png" alt="Classic, BBS skin" width="100%"><br><sub>Classic, BBS skin</sub></td><td align="center"><img src="docs/images/classic-menu.png" alt="Classic, the $ menu" width="100%"><br><sub>Classic, the $ menu</sub></td><td align="center"><img src="docs/images/classic-win95.png" alt="Classic, Win95 skin" width="100%"><br><sub>Classic, Win95 skin</sub></td></tr>
<tr><td align="center"><img src="docs/images/new-game.png" alt="Start a new game" width="100%"><br><sub>Start a new game</sub></td><td align="center"><img src="docs/images/new-game-addons.png" alt="Sysop add-ons" width="100%"><br><sub>Sysop add-ons</sub></td><td align="center"><img src="docs/images/new-game-tedit.png" alt="TEDIT settings" width="100%"><br><sub>TEDIT settings</sub></td></tr>
</table>

## For players

- The **original TW2002.EXE v1.03d**, unmodified, on an emulated PC
- **Never an empty game**: computer players take turns between yours
- Play through **Trade Wars Helper 8.8**, or use the **built-in helper**
- **Watch your calls again**, and save clips as GIFs

## For sysops

- **Create your own games**, private or public
- Change any **TEDIT setting**, plus **ship names, prices and stats**
- Set a **win condition**: most money, planet bases, most experience or
  area of control, over 5 to 60 days
- **Three ways to run the day**: at midnight like a BBS, **hot seat**
  (the day ends once everyone's done), or **rolling turns** that build
  up through the day
- Turn on **period add-ons**: Roaming StarDock, Galactic Bank Interest,
  Rogue Mercenaries, HooMan!, TW Missions and more
- **Fixes for 1.03d's known exploits** (the AEDIT patches), each one
  optional
- Add up to ten **computer players**, each with a style: merchant,
  raider, warlord and others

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
