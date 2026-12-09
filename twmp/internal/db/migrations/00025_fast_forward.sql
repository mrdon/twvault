-- +goose Up
-- Fast forwarding a game a day (turns.Service.FastForward) once every
-- player is out of turns. out_day is the game date on which the
-- member's last call ended out of turns or destroyed (NULL if it ended
-- with turns to spare, and after a fast forward); written only when the
-- call showed which, so a call that showed nothing keeps it. day_offset
-- is how many days the game's calendar runs ahead of the host's
-- (game.DayOffset), saved with each snapshot, so the game page knows
-- the game's date without unpacking it.
ALTER TABLE universe_members ADD COLUMN out_day date;
ALTER TABLE universes ADD COLUMN day_offset integer NOT NULL DEFAULT 0;

-- +goose Down
-- Migrations are additive only; there is no going back.
