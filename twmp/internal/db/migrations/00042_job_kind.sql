-- +goose Up
-- What a game's background job is: a fast forward, or the work after a
-- player's call (saving, the rivals' moves), whose log the play and
-- game pages show the same way (internal/forwards).
ALTER TABLE forward_jobs ADD COLUMN kind text NOT NULL DEFAULT 'forward';

-- +goose Down
-- Migrations are additive only; there is no going back.
