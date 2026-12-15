-- topbar-style: a theme's top bar style and logo plate (design.md Decision 1). '' inherits.

-- +goose Up
ALTER TABLE settings ADD COLUMN topbar TEXT NOT NULL DEFAULT '';
ALTER TABLE settings ADD COLUMN logo_plate TEXT NOT NULL DEFAULT '';
