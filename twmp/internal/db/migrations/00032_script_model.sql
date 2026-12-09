-- +goose Up
-- The model a player chose to draft their scripts with, beside their
-- key: '' is the default. Validated in code (scriptai.Models), so the
-- list can change without a migration. Removing the key clears it.
ALTER TABLE user_api_keys ADD COLUMN model text NOT NULL DEFAULT '';

-- Each player's Ask use per UTC day, against the daily limits in
-- sitecfg: asks started, and tokens the API reported for them.
CREATE TABLE script_ask_usage (
    user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    day     date NOT NULL,
    asks    integer NOT NULL DEFAULT 0,
    tokens  bigint NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, day)
);

-- +goose Down
-- Migrations are additive only; there is no going back.
