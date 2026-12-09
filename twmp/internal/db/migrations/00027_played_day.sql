-- +goose Up
-- Fast forward now waits for every member to have played since the
-- game's day began, whatever their turns left, so out_day (00025) holds
-- the game date of the member's last saved call, not the day they ran
-- out. Same column, new meaning: written down where it can't be missed.
COMMENT ON COLUMN universe_members.out_day IS
    'Game date of the member''s last saved call (fast forward waits until every member has played on the game''s date)';

-- +goose Down
-- Migrations are additive only; there is no going back.
