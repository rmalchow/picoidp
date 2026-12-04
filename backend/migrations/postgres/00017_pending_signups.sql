-- Pending sign-ups (openspec/specs/signup, signup-opaque-link design.md Decision 1): one row per
-- emailed sign-up link, until it expires 24 hours later (the periodic purge deletes it). id is the id
-- the user will be created with; the link carries only a random token, stored here as its SHA-256.
-- The row is kept after the user is created: replay is answered by the user.create audit event.

-- +goose Up
CREATE TABLE pending_signups (
  id            UUID        PRIMARY KEY,
  token_hash    TEXT        NOT NULL UNIQUE,        -- hex SHA-256 of the emailed token
  username      TEXT        NOT NULL,
  email         TEXT        NOT NULL,
  display_name  TEXT        NOT NULL,
  password_hash TEXT        NOT NULL,               -- as it will be stored on the user
  return_target TEXT        NOT NULL,               -- "" when none
  created_at    TIMESTAMPTZ NOT NULL,
  expires_at    TIMESTAMPTZ NOT NULL
);
