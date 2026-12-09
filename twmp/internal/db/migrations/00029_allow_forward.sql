-- +goose Up
-- The game creator, the game's sysop, may turn fast forward off, so the
-- game keeps real time (docs/server.md, "Fast forward"). On by default.
ALTER TABLE universes ADD COLUMN allow_forward boolean NOT NULL DEFAULT true;

-- +goose Down
-- Migrations are additive only; there is no going back.
