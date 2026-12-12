-- last-use-timestamps: when the user last completed a sign-in (design.md Decision 1); NULL: never since
-- this column exists. Written by every sign-in but a step-up, never by a session's use or a refresh.

-- +goose Up
ALTER TABLE users ADD COLUMN IF NOT EXISTS last_sign_in_at TIMESTAMPTZ;
