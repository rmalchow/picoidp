-- theme-fonts: a theme's font (design.md Decision 7). '' inherits; else roboto-condensed or noto-sans.

-- +goose Up
ALTER TABLE settings ADD COLUMN font TEXT NOT NULL DEFAULT '';
