-- +goose Up
-- How big a tagged moment was, to rank the best moments by: a kill's
-- experience gained, a captured planet's citadel and the fighters
-- destroyed taking it. 0 when unknown (tagged before this column).
ALTER TABLE highlights ADD COLUMN value bigint NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE highlights DROP COLUMN value;
