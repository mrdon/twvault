-- +goose Up
-- Period helpers (internal/helpers): the game's creator decides whether
-- players may play through one; each player then picks theirs (''
-- for none), per game, since a helper's database maps one universe.
ALTER TABLE universes ADD COLUMN allow_helpers boolean NOT NULL DEFAULT false;
ALTER TABLE universe_members ADD COLUMN helper text NOT NULL DEFAULT '';

-- A player's helper files for a game (its database of what they've
-- seen), saved after each turn as a write-once blob, so the helper
-- remembers the universe from turn to turn. One row per helper, so
-- switching helpers and back keeps each one's data.
CREATE TABLE universe_helper_data (
    universe_id uuid NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    helper      text NOT NULL,
    blob_key    text NOT NULL,
    saved_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (universe_id, user_id, helper)
);

-- +goose Down
-- Migrations are additive only; there is no going back.
