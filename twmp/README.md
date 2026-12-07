# TW Kelvin (beta)

TradeWars 2002 v1.03d, multiplayer, in your browser:
<https://twkelvin.twdata.org>.

This is the 1991 game. The original TW2002.EXE runs unmodified on
twvault's emulator, on the server, so nobody can edit the data files. One player is on at a time, as on a single-node BBS. You
call in, play your turns, hang up, and the next trader gets the game.
Hence the tagline, "where v2 never happened": in this timeline
TradeWars never went multi-node.

## What's different from the BBS

Whoever starts a game can add up to ten computer rivals, each with a
name and a style: merchant, careful, reckless, raider, pirate, baron,
warlord or thief. They play a few turns right after each human's call,
through the same door you use, with their own turns and only what the
game shows them. In the screenshots below, the docking log at Cantrel
says "Madame Oro just left". She's a merchant rival. A raider will
hunt you, a warlord fences off sectors with toll fighters, a baron
builds citadels. They race you for the game's win conditions (most
money, planet bases, most experience or area of control) over 5 to 60
days.

By default you get a day's turns at midnight, as on the BBS. A game can
instead use rolling turns, which come in through the day (every hour,
every 4 hours or once a day) and bank up to three days' worth. Or the
day can end early once every player is done.

If someone else is on when you call, press "Email me when it's free"
and you get one email when they hang up.

Between calls, the What happened page has the Daily Log and the
rankings. Every call is recorded, and you can watch your own turns
again. Cut a clip of up to 60 seconds (say, the moment your planet
fell), save it as a GIF and send the link to whoever you used to play
with.

There's no undo, and I left it out on purpose. On the BBS you lived
with a bad trade or a lost planet until tomorrow, and a rewind button
invites save-scumming.

Starting your own game takes a few clicks: the TEDIT settings, the
1990s sysop add-ons (Roaming StarDock, Galactic Bank Interest, Rogue
Mercenaries and the rest), renamed ships, or a starting point such as
ICE Tournament 2010. Make it private, with an invite link, or list it
on Browse for anyone to join.

## Kelvin Helper

Kelvin Helper is built in, in the spirit of SWATH and TWX Proxy
scripts. It keeps a notebook of what you've seen and runs errands for you:

- Trade at this port, and Auto-haggle when the port asks for an offer.
  It bids the way a patient player does: low first, then up toward the
  port's counters, one small bid past its final offer. The rules come
  from about 5,000 measured 1.03d haggles, and close bids earn the
  experience points the game gives for them.
- Pair trade two ports you know, back and forth for as many rounds as
  you say. It stops when either port drops under a percentage you set
  (30% by default), so it doesn't drain a pair to nothing.
- Explore, or go to a sector, one warp at a time. Before each warp it
  runs a density scan and steers around anything that reads like mines
  or fighters. It remembers where you got hit and won't route you back
  there.
- Reports: path to a sector, ports you know, dead ends, hazards.

Every move it makes costs your turns, it stops at a turn reserve you
set, and it only knows what your own screens showed you. Lists are sorted by hops, never by profit, so you still pick the
pair. Esc stops whatever it's doing. If you'd rather have the real
thing, a game can also let you play through Trade Wars Helper 8.8
(1995) on its own emulated PC.

You pick how it looks with two choices on the play page: the layout
(Classic, HUD or Off) and the skin (BBS, Win95 or LCARS).

**Classic** keeps the 80x25 screen as it was, with a bar of buttons
under it for what you can do here. A port panel on the right shows
what you know of the port.

![Classic layout, BBS skin](docs/images/classic-bbs.png)

Press `$` at the Command prompt for the whole menu, drawn over the
game in its own font, the way TWX Proxy did it.

![Classic layout, the $ menu](docs/images/classic-menu.png)

The same layout in the Win95 skin:

![Classic layout, Win95 skin](docs/images/classic-win95.png)

**HUD** puts your ship on the left, the terminal in the middle and the
helper on the right, with a menu bar on top (F10 opens it).

![HUD layout, Win95 skin](docs/images/hud-win95.png)

![HUD layout, BBS skin](docs/images/hud-bbs.png)

![HUD layout, LCARS skin](docs/images/hud-lcars.png)

**Off** is the game and a one-line status, nothing else.

![Helper off](docs/images/off.png)

## How to play

Go to <https://twkelvin.twdata.org> and sign in with your email
address; the site mails you a link. Pick a handle. Join a game from
Browse or from a friend's invite link, or start your own, and press
Play. Hang up when you're done, and the game saves as it did when your
modem dropped carrier.

## Development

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
