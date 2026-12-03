# twmp

Turn-based multiplayer TradeWars 2002 on a server. See `CLAUDE.md` for
the rules of the road and `docs/accounts.md` for how accounts work.

## Run it locally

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

## Configuration

Everything is an environment variable. On Dokku, set them with
`dokku config:set twmp ...`.

| Variable | Needed | Meaning |
|---|---|---|
| `DATABASE_URL` | yes | Postgres; set by `dokku postgres:link twmp-db twmp` |
| `TWMP_BASE_URL` | yes (prod) | Public origin, e.g. `https://twmp.apps.twdata.org`; used for links, OAuth callbacks and `Secure` cookies |
| `TWMP_SMTP_HOST`, `TWMP_SMTP_PORT` (587), `TWMP_SMTP_USERNAME`, `TWMP_SMTP_PASSWORD` | yes (prod) | Outgoing mail relay |
| `TWMP_SMTP_SECURITY` | no | `tls` (implicit, default on 465), `starttls` (default otherwise) or `none` |
| `TWMP_MAIL_FROM` | with SMTP | e.g. `twmp <noreply@twdata.org>` |
| `TWMP_ADMIN_EMAILS` | no | Comma-separated addresses made admin when they sign in |
| `TWMP_GOOGLE_CLIENT_ID`, `TWMP_GOOGLE_CLIENT_SECRET` | no | Shows "Continue with Google" |
| `TWMP_GITHUB_CLIENT_ID`, `TWMP_GITHUB_CLIENT_SECRET` | no | Shows "Continue with GitHub" |
| `TWMP_GAME_RETENTION_DAYS` | no | Delete games nobody has touched (created, banged, joined) for this many days; default 14, `0` keeps them forever. Checked hourly |
| `TWMP_MAX_GAMES_PER_USER` | no | Games one user can own at once; default 3, `0` for no limit |
| `TWMP_MAX_GAMES` | no | Games on the whole server; default 1000, `0` for no limit |
| `TWMP_DEV` | never in prod | Dev shortcuts; refused unless the base URL is localhost |
| `TWMP_DATA`, `PORT`, `TW_LOG` | set by the Dockerfile | Data directory, listen port, log destination |

OAuth callback URLs to register with each provider:

* Google (Cloud Console, OAuth client of type "Web application"):
  `<TWMP_BASE_URL>/auth/google/callback`
* GitHub (Settings, Developer settings, OAuth Apps):
  `<TWMP_BASE_URL>/auth/github/callback`

## Admin

`/admin` is for admins only. It has counts, user search, and a page per
user with their identities, sessions, roles, enable/disable and "sign
out everywhere". Every admin action is written to the audit log at
`/admin/audit`.

Grant or revoke a role from the shell. The user must have signed in once.

    dokku run twmp twmp admin grant you@example.com          # admin
    dokku run twmp twmp admin revoke someone@example.com moderator
