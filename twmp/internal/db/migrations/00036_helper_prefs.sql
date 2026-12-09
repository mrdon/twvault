-- +goose Up
-- How a player's built-in helper looks on the play page: the layout
-- (classic, hud, off) and each layout's skin, kept on the account so
-- the choice follows the player from one computer to the next
-- (users.HelperPrefs). The browser keeps a copy in localStorage for
-- when the server can't be reached. skins maps a layout to its skin,
-- e.g. {"hud": "lcars"}.
CREATE TABLE helper_prefs (
    user_id    uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    layout     text NOT NULL,
    skins      jsonb NOT NULL DEFAULT '{}',
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
-- Migrations are additive only; there is no going back.
