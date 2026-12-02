-- Sign-in: the password hash, browser sessions and password-reset tokens.
-- See openspec/specs/authentication and ../README.md (conventions).

-- +goose Up
ALTER TABLE users ADD COLUMN password_hash TEXT;     -- PHC string; NULL: no password set

CREATE TABLE sessions (
  id            UUID PRIMARY KEY,
  token_hash    TEXT        NOT NULL UNIQUE,         -- hex SHA-256 of the cookie value
  user_id       UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  auth_time     TIMESTAMPTZ NOT NULL,
  amr           TEXT        NOT NULL,                -- space-separated, "pwd"
  last_seen_at  TIMESTAMPTZ NOT NULL,
  expires_at    TIMESTAMPTZ NOT NULL,                -- auth_time + IDP_SESSION_MAX_AGE
  ip            TEXT        NOT NULL,
  user_agent    TEXT        NOT NULL
);
CREATE INDEX sessions_user   ON sessions (user_id);
CREATE INDEX sessions_expiry ON sessions (expires_at);

CREATE TABLE password_resets (
  id          UUID PRIMARY KEY,
  user_id     UUID        NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
  token_hash  TEXT        NOT NULL UNIQUE,           -- hex SHA-256 of the emailed token
  created_at  TIMESTAMPTZ NOT NULL,
  expires_at  TIMESTAMPTZ NOT NULL
);
