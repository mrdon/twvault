-- +goose Up
-- A turn suspended by a server restart (a deploy), kept for its player
-- to come back to: the new server rebuilds the call from its recording
-- (turns/resume.go). Set, the lease has no server and expires when the
-- reconnect window does; after that the call is salvaged as left.
ALTER TABLE universe_turns ADD COLUMN suspended_at timestamptz;

-- +goose Down
ALTER TABLE universe_turns DROP COLUMN suspended_at;
