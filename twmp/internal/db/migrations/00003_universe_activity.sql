-- +goose Up
-- When a universe was last touched (created, banged, joined; played,
-- once play exists). Games untouched for TWMP_GAME_RETENTION_DAYS are
-- deleted.

ALTER TABLE universes ADD COLUMN last_active_at timestamptz NOT NULL DEFAULT now();
CREATE INDEX universes_last_active_idx ON universes (last_active_at);

-- +goose Down
-- Migrations are additive only; there is no going back.
