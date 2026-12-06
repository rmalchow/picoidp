-- theme-fonts: a theme's font (design.md Decision 7). '' inherits; else roboto-condensed or noto-sans.
-- One statement; IF NOT EXISTS keeps a rerun harmless (../README.md).

-- +goose Up
ALTER TABLE settings ADD COLUMN IF NOT EXISTS font VARCHAR(16) NOT NULL DEFAULT '';
