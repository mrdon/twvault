-- +goose Up
-- Which server process holds the turn: the second key of the advisory
-- lock that process holds for as long as it runs (turns.Presence). A
-- lease whose server no longer holds its lock was left by a crash, and
-- is freed at once rather than after its expiry. NULL: a lease taken
-- before this column, which waits out its expiry as before.
ALTER TABLE universe_turns ADD COLUMN server_id integer;

-- +goose Down
ALTER TABLE universe_turns DROP COLUMN server_id;
