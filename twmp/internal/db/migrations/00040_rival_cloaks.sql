-- +goose Up
-- Whether the game's computer rivals may sleep cloaked. Off by default:
-- a cloaked ship can't be found, and hunting rivals is part of the fun.
-- Without cloaks a rich rival hides, sleeps in a citadel or parks in
-- FedSpace instead.
ALTER TABLE universes ADD COLUMN rival_cloaks boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE universes DROP COLUMN rival_cloaks;
