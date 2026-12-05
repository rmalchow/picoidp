-- Email verification (openspec/specs/authentication, email-verification design.md).
-- users.email_verified: whether the current address has been proven to receive mail (a sign-up link,
-- a reset link, or the verification code or link); existing users start unverified (Decision 1).
-- email_verifications: the one pending code-and-link pair of a user, valid 30 minutes; the code is
-- stored as an HMAC under the key encryption key, the link token as its SHA-256; email is the address
-- the pair was mailed to, and the pair works only while the user still has it. password_resets.email:
-- likewise for reset links (Decision 16); rows from before this migration get '', which matches no
-- address.

-- +goose Up
ALTER TABLE users ADD COLUMN email_verified BOOLEAN NOT NULL DEFAULT FALSE;
CREATE TABLE email_verifications (
  id          UUID        PRIMARY KEY,
  user_id     UUID        NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
  email       TEXT        NOT NULL,                  -- the address the code and link were mailed to
  code_hash   TEXT        NOT NULL,                  -- hex HMAC-SHA256 of user id and code
  token_hash  TEXT        NOT NULL UNIQUE,           -- hex SHA-256 of the emailed link token
  created_at  TIMESTAMPTZ NOT NULL,
  expires_at  TIMESTAMPTZ NOT NULL
);
ALTER TABLE password_resets ADD COLUMN email TEXT NOT NULL DEFAULT '';
