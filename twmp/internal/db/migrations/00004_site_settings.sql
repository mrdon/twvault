-- +goose Up
-- Server-wide settings an admin changed in the sysop console. A setting
-- with no row uses its environment variable, else its built-in default
-- (internal/sitecfg).

CREATE TABLE site_settings (
    key         text PRIMARY KEY,
    value       jsonb NOT NULL,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    updated_by  uuid REFERENCES users (id) ON DELETE SET NULL
);

-- +goose Down
-- Migrations are additive only; there is no going back.
