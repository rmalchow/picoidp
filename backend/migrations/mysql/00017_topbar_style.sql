-- topbar-style: a theme's top bar style and logo plate (design.md Decision 1). '' inherits.
-- One statement; IF NOT EXISTS keeps a rerun harmless (../README.md).

-- +goose Up
ALTER TABLE settings
  ADD COLUMN IF NOT EXISTS topbar VARCHAR(16) NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS logo_plate VARCHAR(16) NOT NULL DEFAULT '';
