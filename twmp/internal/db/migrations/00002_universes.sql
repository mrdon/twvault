-- +goose Up
-- Universes (games) and who plays in them. The initial universe files
-- are a write-once blob (see internal/blob); only its key lives here.

CREATE TABLE universes (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name           text NOT NULL,
    version        text NOT NULL DEFAULT '1.03d',
    -- Owned by a user for now; orgs later (see docs/accounts.md).
    owner_kind     text NOT NULL DEFAULT 'user' CHECK (owner_kind IN ('user', 'org')),
    owner_id       uuid NOT NULL,
    created_by     uuid REFERENCES users (id) ON DELETE SET NULL,
    -- public universes are listed on Browse; invite ones need the link.
    visibility     text NOT NULL DEFAULT 'invite' CHECK (visibility IN ('public', 'invite')),
    -- SHA-256 of the current invite link's token; NULL until one is made.
    invite_hash    bytea UNIQUE,
    -- TEDIT settings applied at the Big Bang (internal/tw103d/settings keys).
    settings       jsonb NOT NULL DEFAULT '{}',
    -- Chosen sysop add-ons (internal/mods keys). Not run yet.
    mods           text[] NOT NULL DEFAULT '{}',
    -- new: waiting for the Big Bang; banging: running it; ready; failed.
    status         text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'banging', 'ready', 'failed')),
    status_detail  text NOT NULL DEFAULT '',
    initial_blob   text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    banged_at      timestamptz
);
CREATE INDEX universes_owner_idx ON universes (owner_kind, owner_id);
CREATE INDEX universes_public_idx ON universes (created_at DESC) WHERE visibility = 'public';

-- Membership records who joined; trader names come later.
CREATE TABLE universe_members (
    universe_id uuid NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role        text NOT NULL DEFAULT 'player' CHECK (role IN ('owner', 'player')),
    joined_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (universe_id, user_id)
);
CREATE INDEX universe_members_user_idx ON universe_members (user_id);

-- +goose Down
-- Migrations are additive only; there is no going back.
