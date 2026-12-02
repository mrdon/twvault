# Accounts: users, sign-in, roles, and where orgs go later

## Users are global

A user is one person, everywhere on twmp, like a GitHub account. The
`users` table holds the handle (unique ignoring case, chosen on first
sign-in), display name, avatar, `disabled_at`, `created_at` and
`last_seen_at`. Ids are UUIDs.

Users own their sign-in methods:

* `user_emails`: lowercased addresses, each owned by one user, with
  `verified_at`. An address becomes verified when its magic link is used
  or a provider vouches for it.
* `identities`: Google or GitHub logins, keyed `(provider, subject)`.
  A user can have several.

Nobody has a password. Sign-in is an email link, Google or GitHub, or,
in dev only, the dev-login form.

## Sign-in rules

* **Magic links.** The link holds 32 random bytes; the database stores
  only the SHA-256. A link lasts 15 minutes and works once (an atomic
  `UPDATE ... WHERE used_at IS NULL`). Each address gets at most 3 links
  per 15 minutes, and each IP at most 20. `login_tokens` rows are the
  ledger, so the limits survive restarts. Opening the link only shows a
  "Sign me in" button. The POST does the sign-in, because mail scanners
  that prefetch links would otherwise use them up.
* **OAuth.** The state and PKCE verifier travel in a short-lived cookie.
  A known identity signs in as its user. A signed-in user linking a new
  identity gets it attached. Otherwise a *verified* provider email that
  matches a verified address links to that user, or a new user is
  created. Unverified emails never link to or create an account.
* **Sessions.** A random token goes in an `HttpOnly`, `SameSite=Lax`
  cookie, `Secure` unless the base URL is plain-http localhost. Only the
  hash is stored. Sessions last 30 days and can be revoked one at a time
  (account page) or all at once (admin). Disabling a user ends all their
  sessions.
* **CSRF.** Go's `CrossOriginProtection` (Sec-Fetch-Site/Origin) plus a
  double-submit token on every POST form.

## Roles

There are global roles now: `admin`, `moderator` (reserved for later),
and the implicit `user`, which every enabled account has and which isn't
stored. Granted roles live in a `roles` table and a `user_roles` join.

Why a table and not an enum column:

* A user can hold several roles at once, and adding one is an
  `INSERT INTO roles`, not an `ALTER TYPE`.
* `user_roles` records who granted the role and when. Every change also
  writes an `audit_log` row in the same transaction.
* Org-scoped roles (below) will have the same shape on a different join
  table, so the checking code and the admin UI patterns carry over.

`RequireRole("admin")` reads roles from the database on every request,
so a revoked role takes effect immediately. The last enabled admin can't
be revoked or disabled.

The first admin comes from `TWMP_ADMIN_EMAILS`, which grants admin when
a listed address signs in with proof, or from
`twmp admin grant <email>` on the server.

## How orgs slot in later (not built)

GitHub-style organizations (a team that owns universes, with members
holding org roles) can be added without touching user identity:

1. **New tables, additive only.**
   `orgs (id uuid, handle, display_name, created_at, disabled_at)` and
   `org_members (org_id, user_id, role, invited_by, joined_at)`, with
   org roles such as `owner` and `member` in an `org_roles` table shaped
   like `roles`.
2. **One namespace for handles.** Orgs and users share URL space
   (`/zed`, `/cymbeline-crew`), so org handles must not collide with user
   handles. Add a `handles (handle_lower PRIMARY KEY, owner_kind,
   owner_id)` table, backfill it from `users.handle`, and claim new
   handles through it. Until then, `users.handle`'s unique index is the
   only guard.
3. **Ownership points at an owner, not a user.** Product tables
   (universes, invites, highlights) should carry
   `owner_kind text CHECK (owner_kind IN ('user','org'))` plus
   `owner_id uuid` from their first migration, even while every owner is
   a user. Both kinds use UUID ids, so ids never collide and no foreign
   keys need rewriting. Tables that record *who did something* (turns,
   audit) keep pointing at `users.id`: actions are always taken by a
   person.
4. **Checks get a scope.** Global roles stay site-wide (sysops). Org
   permissions get a `RequireOrgRole(orgFrom(r), "owner")` beside
   `RequireRole`, reading `org_members`. A global admin can still
   override for support.
5. **Sessions and sign-in don't change.** People sign in, not orgs.

## Out of scope for now

Account deletion and data export, changing your email address, email
change notifications, 2FA, and pruning old `login_tokens` and
`sessions` rows. The tables are small, so a periodic
`DELETE ... WHERE created_at < now() - interval '90 days'` can come
later.
