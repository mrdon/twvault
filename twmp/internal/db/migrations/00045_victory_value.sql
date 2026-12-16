-- +goose Up
-- What each win counts for a trader at the last census (victory.Progress
-- Value: credits, points, planets at the level, sectors guarded), so the
-- game page can show a member their own progress in the win's terms.
-- NULL: measured before it was kept; the next census fills it in.
ALTER TABLE victory_progress ADD COLUMN value bigint;
ALTER TABLE rival_victory_progress ADD COLUMN value bigint;

-- +goose Down
-- Migrations are additive only; there is no going back.
