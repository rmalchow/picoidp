-- Pending sign-ups (openspec/specs/signup, signup-opaque-link design.md Decision 1): one row per
-- emailed sign-up link, until it expires 24 hours later (the periodic purge deletes it). id is the id
-- the user will be created with; the link carries only a random token, stored here as its SHA-256.
-- The row is kept after the user is created: replay is answered by the user.create audit event.

-- +goose Up
CREATE TABLE IF NOT EXISTS pending_signups (
  id            CHAR(36)      PRIMARY KEY,
  token_hash    CHAR(64)      NOT NULL UNIQUE,      -- hex SHA-256 of the emailed token
  username      VARCHAR(64)   NOT NULL,
  email         VARCHAR(254)  NOT NULL,
  display_name  VARCHAR(128)  NOT NULL,
  password_hash VARCHAR(255)  NOT NULL,             -- as it will be stored on the user
  return_target VARCHAR(2048) NOT NULL,             -- "" when none
  created_at    DATETIME(6)   NOT NULL,
  expires_at    DATETIME(6)   NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
