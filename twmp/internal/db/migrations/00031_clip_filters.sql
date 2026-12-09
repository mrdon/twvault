-- +goose Up
-- The export filters a clip's maker chose when saving it (clip.Filters
-- in its text form, e.g. 'baud=2400,phosphor=amber,crt'): they restyle
-- the clip's GIF only, never the replay. '' is none, as for every
-- highlight tagged before this. Viewers can't change them.
ALTER TABLE highlights ADD COLUMN filters text NOT NULL DEFAULT '';

-- +goose Down
-- Migrations are additive only; there is no going back.
