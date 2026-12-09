-- +goose Up
-- Each player's "Ask about the game" questions per UTC day, beside
-- their script asks; their tokens count toward the same daily tokens.
ALTER TABLE script_ask_usage ADD COLUMN questions integer NOT NULL DEFAULT 0;

-- +goose Down
-- Migrations are additive only; there is no going back.
