-- theme-looks: a theme's background preset, corners and shadow (design.md Decisions 2, 4). '' inherits.
-- One statement; IF NOT EXISTS keeps a rerun harmless (../README.md).

-- +goose Up
ALTER TABLE settings
  ADD COLUMN IF NOT EXISTS background_preset VARCHAR(16) NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS corners VARCHAR(16) NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS shadow VARCHAR(16) NOT NULL DEFAULT '';
