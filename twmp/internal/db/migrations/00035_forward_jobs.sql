-- +goose Up
-- A game's latest fast forward, run in the background: its state and
-- the progress the game page shows (internal/forwards). One row per
-- game, replaced by the next fast forward. A running row the server
-- stopped touching (updated_at) was cut off by a restart.
CREATE TABLE forward_jobs (
    universe_id uuid PRIMARY KEY REFERENCES universes (id) ON DELETE CASCADE,
    user_id     uuid REFERENCES users (id) ON DELETE SET NULL,
    state       text NOT NULL CHECK (state IN ('running', 'done', 'failed')),
    progress    jsonb NOT NULL DEFAULT '{}',
    started_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
-- Migrations are additive only; there is no going back.
