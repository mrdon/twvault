-- +goose Up
-- A load (internal/saves) puts the save it loads back as a new save,
-- with the game's calendar moved back to the save's date: loaded_from
-- names the save it is a copy of. Its state also keeps the players'
-- helper files (universe_helper_data's keys, "helpers"), which are now
-- kept as write-once blobs for every save rather than replaced.
ALTER TABLE universe_snapshots ADD COLUMN loaded_from integer;

-- +goose Down
-- Migrations are additive only; there is no going back.
