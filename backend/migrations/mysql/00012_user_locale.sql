-- i18n-sign-in: a user's language (design.md Decision 6), an offered tag such as de; NULL: none, the
-- user's pages and mails follow the other sources. Set by a sign-in after a pick and by sign-up.
-- MariaDB commits each DDL statement: one idempotent statement (IF NOT EXISTS), so a rerun after any
-- failure changes nothing (../README.md). 35 characters: what RFC 5646 asks a tag to fit in.

-- +goose Up
ALTER TABLE users ADD COLUMN IF NOT EXISTS locale VARCHAR(35);
