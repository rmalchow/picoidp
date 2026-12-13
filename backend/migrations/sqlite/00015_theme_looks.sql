-- theme-looks: a theme's background preset, corners and shadow (design.md Decisions 2, 4). '' inherits.

-- +goose Up
ALTER TABLE settings ADD COLUMN background_preset TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN corners TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN shadow TEXT NOT NULL DEFAULT '';
