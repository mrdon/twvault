-- +goose Up
-- Ship class edits applied at the Big Bang (universes.Ships): a price
-- scale, and opt-in class renames that patch the universe's own copy of
-- the game programs. '{}' is a stock universe. Numbered 00005 to follow
-- main's 00003 and 00004.
ALTER TABLE universes ADD COLUMN ships jsonb NOT NULL DEFAULT '{}';

-- +goose Down
-- Migrations are additive only; there is no going back.
