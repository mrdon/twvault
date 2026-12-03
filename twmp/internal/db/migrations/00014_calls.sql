-- +goose Up
-- Numbered 00014: 00013 is in flight on a parallel branch.

-- Each member's turns left (the game's daily turns) as of the end of
-- their last call, read from the game's status events; NULL until a call
-- has shown them. My games shows it.
ALTER TABLE universe_members ADD COLUMN turns_left integer;

-- The preset (internal/presets key) the creator started the settings
-- from, '' for none, so Browse games can say what the game is like.
ALTER TABLE universes ADD COLUMN preset text NOT NULL DEFAULT '';

-- Players who asked to be emailed when the game is free: each is emailed
-- once, when the current call ends, and their row removed.
CREATE TABLE universe_waiters (
    universe_id uuid NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    asked_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (universe_id, user_id)
);

-- +goose Down
-- Migrations are additive only; there is no going back.
