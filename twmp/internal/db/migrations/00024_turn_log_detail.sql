-- +goose Up
-- More about each call in universe_turn_log, for /admin/activity, all
-- written by the one insert at the call's end (turns.lease.finish);
-- NULL on rows from before this. started_at is when the call took the
-- turn (universe_turns.taken_at); turns_used is the game's turns left
-- at the first status it showed minus at the last, when it showed
-- both; helper is the helper the call went through: none, kelvin (the
-- built-in Kelvin Helper on the play page) or a period helper's key
-- (twhelp). Rivals' turns are not calls and are not logged here.
ALTER TABLE universe_turn_log ADD COLUMN started_at timestamptz;
ALTER TABLE universe_turn_log ADD COLUMN turns_used integer;
ALTER TABLE universe_turn_log ADD COLUMN helper text;
CREATE INDEX universe_turn_log_ended ON universe_turn_log (ended_at);

-- +goose Down
-- Migrations are additive only; there is no going back.
