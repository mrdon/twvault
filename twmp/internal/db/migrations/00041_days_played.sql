-- +goose Up
-- A game with wins lasts its length in days played, not on the
-- calendar: a day nobody plays doesn't count, so a player who comes
-- back after a week finds the game where they left it. days_played
-- counts the game dates a member's call was saved on; last_day is the
-- latest, and last_day_ends when it ended (or ends) on the host's clock
-- for a game whose day turns at midnight. The game is over once it has
-- played its length and that last day has ended. ends_at, the old
-- calendar end date, is no longer read.
ALTER TABLE universes ADD COLUMN days_played int NOT NULL DEFAULT 0;
ALTER TABLE universes ADD COLUMN last_day date;
ALTER TABLE universes ADD COLUMN last_day_ends timestamptz;

-- A game under way keeps the days its calendar has already run, up to
-- yesterday; today counts as its next day played.
UPDATE universes SET
	days_played = least((victory->>'days')::int,
		greatest(0, current_date - (ends_at - make_interval(days => (victory->>'days')::int))::date)),
	last_day = current_date - 1,
	last_day_ends = current_date::timestamptz
WHERE ends_at IS NOT NULL AND ended_at IS NULL AND victory IS NOT NULL;

-- +goose Down
ALTER TABLE universes DROP COLUMN last_day_ends;
ALTER TABLE universes DROP COLUMN last_day;
ALTER TABLE universes DROP COLUMN days_played;
