-- +goose Up
-- Accounts: global users, their emails and social identities, roles,
-- server-side sessions, sign-in links and the admin audit log.
-- See twmp/docs/accounts.md for the design (and how orgs slot in later).

-- Users are global, like GitHub accounts. ids are UUIDs so a future
-- "owner" reference can point at a user or an org without collisions.
CREATE TABLE users (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    handle       text,                         -- NULL until chosen on first sign-in
    display_name text NOT NULL DEFAULT '',
    avatar_url   text NOT NULL DEFAULT '',
    disabled_at  timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz
);
-- Handles are unique ignoring case, as on a BBS: "Zed" and "ZED" are one caller.
CREATE UNIQUE INDEX users_handle_lower_key ON users (lower(handle));

-- Emails are stored lowercased; an address belongs to at most one user.
CREATE TABLE user_emails (
    email       text PRIMARY KEY,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    verified_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX user_emails_user_id_idx ON user_emails (user_id);

-- A social login (Google, GitHub). subject is the provider's stable id.
CREATE TABLE identities (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider     text NOT NULL,
    subject      text NOT NULL,
    email        text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, subject)
);
CREATE INDEX identities_user_id_idx ON identities (user_id);

-- Grantable global roles. "user" is implicit (every enabled account) and
-- is not stored. Org-scoped roles will live on org memberships instead.
CREATE TABLE roles (
    name        text PRIMARY KEY,
    description text NOT NULL
);
INSERT INTO roles (name, description) VALUES
    ('admin', 'Runs the site: users, roles and the admin pages'),
    ('moderator', 'Reserved for future moderation tools');

CREATE TABLE user_roles (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role       text NOT NULL REFERENCES roles (name),
    granted_by uuid REFERENCES users (id) ON DELETE SET NULL,
    granted_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, role)
);

-- Sessions keep only a SHA-256 of the cookie token, so a database leak
-- doesn't hand out live sessions.
CREATE TABLE sessions (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash   bytea NOT NULL UNIQUE,
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    revoked_at   timestamptz,
    user_agent   text NOT NULL DEFAULT '',
    ip           text NOT NULL DEFAULT ''
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);

-- One-time email sign-in links, hashed like sessions. Rows double as the
-- rate-limit ledger (per email and per IP), so keep them after use.
CREATE TABLE login_tokens (
    token_hash bytea PRIMARY KEY,
    email      text NOT NULL,
    ip         text NOT NULL DEFAULT '',
    next_path  text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);
CREATE INDEX login_tokens_email_idx ON login_tokens (email, created_at);
CREATE INDEX login_tokens_ip_idx ON login_tokens (ip, created_at);

-- What admins did, and to whom. actor_id is NULL for the system
-- (bootstrap from TWMP_ADMIN_EMAILS, or the CLI).
CREATE TABLE audit_log (
    id             bigserial PRIMARY KEY,
    actor_id       uuid REFERENCES users (id) ON DELETE SET NULL,
    action         text NOT NULL,
    target_user_id uuid REFERENCES users (id) ON DELETE SET NULL,
    detail         jsonb NOT NULL DEFAULT '{}',
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_created_idx ON audit_log (created_at DESC);

-- +goose Down
-- Migrations are additive only; there is no going back.
