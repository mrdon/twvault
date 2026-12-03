-- +goose Up
-- When each member last finished a turn: the game page lists players
-- with it, and My games shows who played last.
ALTER TABLE universe_members ADD COLUMN last_played_at timestamptz;

-- The current invite link's token, kept so the owner can see and copy
-- the link any time, as Discord shows its invites; revoking clears it.
-- invite_hash stays the lookup key. Links made before this was added
-- have only their hash.
ALTER TABLE universes ADD COLUMN invite_token text;

-- +goose Down
-- Migrations are additive only; there is no going back.
