-- +goose Up
-- A helper script's conversation with the model (assist.Exchange, as
-- JSON): the player's asks and each version of the script, never game
-- text, latest 10 kept. Sent with each follow-up so the model changes
-- the script instead of starting over; a version the player saves
-- becomes the source.
ALTER TABLE helper_scripts ADD COLUMN session jsonb NOT NULL DEFAULT '[]'::jsonb;

-- +goose Down
-- Migrations are additive only; there is no going back.
