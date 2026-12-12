-- i18n-sign-in: a user's language (design.md Decision 6), an offered tag such as de; NULL: none, the
-- user's pages and mails follow the other sources. Set by a sign-in after a pick and by sign-up.

-- +goose Up
ALTER TABLE users ADD COLUMN IF NOT EXISTS locale TEXT;
