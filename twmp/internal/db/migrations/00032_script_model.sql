-- +goose Up
-- The model a player chose to draft their scripts with, beside their
-- key: '' is the default. Validated in code (scriptai.Models), so the
-- list can change without a migration. Removing the key clears it.
ALTER TABLE user_api_keys ADD COLUMN model text NOT NULL DEFAULT '';

-- +goose Down
-- Migrations are additive only; there is no going back.
