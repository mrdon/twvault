-- +goose Up
-- The helper's actions a player starred (users.HelperStars): the HUD's
-- actions bar and the top of its Game menu show those, so a long list
-- of built-in actions doesn't crowd them. A JSON array of item IDs
-- ("goto", "pair:3:2", "script:<id>"). NULL: never chosen, so the
-- helper's defaults apply. Kept on the account, so stars follow the
-- player to every game and computer.
ALTER TABLE helper_prefs ADD COLUMN stars jsonb;

-- +goose Down
-- Migrations are additive only; there is no going back.
