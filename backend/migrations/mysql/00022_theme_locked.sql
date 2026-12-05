-- Theming locks (openspec/specs/theming "Themes"; theming-follow-default design.md Decision 1).
-- theme_locked is meaningful on the default's row only and is stored NEGATIVELY: the theme fields
-- clients may NOT override, space-separated in canonical order (wordmark heading message accent logo
-- background). '' (every row today, and a missing row) means every theme field is overridable.
--
-- IF NOT EXISTS: MariaDB commits each DDL statement at once, so a rerun after a failure halfway
-- must pass the steps already done.

-- +goose Up
ALTER TABLE settings ADD COLUMN IF NOT EXISTS theme_locked VARCHAR(80) NOT NULL DEFAULT '';
