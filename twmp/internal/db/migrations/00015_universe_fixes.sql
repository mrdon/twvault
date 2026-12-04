-- +goose Up
-- The 1.03d bug fixes (internal/tw103d/fixes IDs) patched into the
-- universe's copy of the game at its Big Bang. Games made before the
-- fixes existed have none: their programs are stock.
ALTER TABLE universes ADD COLUMN fixes text[] NOT NULL DEFAULT '{}';

-- +goose Down
-- Migrations are additive only; there is no going back.
