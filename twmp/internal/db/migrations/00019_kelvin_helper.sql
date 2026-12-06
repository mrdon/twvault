-- +goose Up
-- Kelvin Helper, the built-in helper (internal/assist), is the game
-- creator's choice too, apart from the period helpers: allow_helpers
-- keeps meaning those (Trade Wars Helper 8.8), so its rows and the turn
-- lease's check stay as they are. A boolean, not a list of allowed
-- helpers, since Kelvin Helper isn't a "play through" choice: it runs on
-- every direct call the game allows it on. Existing games keep it, as
-- they had it before it could be switched off.
ALTER TABLE universes ADD COLUMN allow_assist boolean NOT NULL DEFAULT true;

-- +goose Down
-- Migrations are additive only; there is no going back.
