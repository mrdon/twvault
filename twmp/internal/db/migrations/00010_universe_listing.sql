-- +goose Up
-- Numbered 00010: the helper (00008) and replay (00009) branches are in
-- flight in parallel.
-- How a game sells itself in Browse games: the creator's description, and
-- which generated picture they picked (gameart draws from the ID plus this
-- seed; 0 is the first one).
ALTER TABLE universes ADD COLUMN description text NOT NULL DEFAULT '';
ALTER TABLE universes ADD COLUMN art_seed integer NOT NULL DEFAULT 0;

-- One row per finished turn, so Browse games can show how much a game is
-- played (turns this week) the way a video shows its views.
CREATE TABLE universe_turn_log (
    universe_id uuid NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    ended_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX universe_turn_log_recent ON universe_turn_log (universe_id, ended_at);

-- +goose Down
-- Migrations are additive only; there is no going back.
