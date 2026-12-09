-- +goose Up
-- Players' own helper scripts (twmp/docs/helper-scripts.md). A script
-- belongs to its owner, not a game: it is offered in every game the
-- owner plays. owner_kind/owner_id so an org can own scripts later, and
-- so sharing (within a game, say) can be a table of its own beside
-- this one. name, description and when_cond are read from the source's
-- meta on save, for listing; the source is the truth.
CREATE TABLE helper_scripts (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_kind  text NOT NULL CHECK (owner_kind IN ('user', 'org')),
    owner_id    uuid NOT NULL,
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    when_cond   text NOT NULL DEFAULT 'at_command',
    source      text NOT NULL,
    -- origin: written by the player, or drafted by the model and saved.
    origin      text NOT NULL DEFAULT 'player' CHECK (origin IN ('player', 'ai')),
    created_by  uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX helper_scripts_owner ON helper_scripts (owner_kind, owner_id, name);

-- A player's own API keys for model providers, encrypted at rest
-- (AES-GCM under the server's TWMP_SECRET_KEY): the server must use the
-- key, so it can't keep only a hash. hint is the key's last 4
-- characters, all the pages ever show.
CREATE TABLE user_api_keys (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider   text NOT NULL CHECK (provider IN ('anthropic')),
    ciphertext bytea NOT NULL,
    hint       text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, provider)
);

-- +goose Down
-- Migrations are additive only; there is no going back.
