-- Email verification (openspec/specs/authentication, email-verification design.md).
-- users.email_verified: whether the current address has been proven to receive mail (a sign-up link,
-- a reset link, or the verification code or link); existing users start unverified (Decision 1).
-- email_verifications: the one pending code-and-link pair of a user, valid 30 minutes; the code is
-- stored as an HMAC under the key encryption key, the link token as its SHA-256; email is the address
-- the pair was mailed to, and the pair works only while the user still has it. password_resets.email:
-- likewise for reset links (Decision 16); rows from before this migration get '', which matches no
-- address.
--
-- IF NOT EXISTS: MariaDB commits each DDL statement at once, so a rerun after a failure halfway
-- must pass the steps already done.

-- +goose Up
ALTER TABLE users ADD COLUMN IF NOT EXISTS email_verified BOOLEAN NOT NULL DEFAULT FALSE;
CREATE TABLE IF NOT EXISTS email_verifications (
  id          CHAR(36)     PRIMARY KEY,
  user_id     CHAR(36)     NOT NULL UNIQUE,
  email       VARCHAR(254) NOT NULL,                 -- the address the code and link were mailed to
  code_hash   CHAR(64)     NOT NULL,                 -- hex HMAC-SHA256 of user id and code
  token_hash  CHAR(64)     NOT NULL UNIQUE,          -- hex SHA-256 of the emailed link token
  created_at  DATETIME(6)  NOT NULL,
  expires_at  DATETIME(6)  NOT NULL,
  FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
ALTER TABLE password_resets ADD COLUMN IF NOT EXISTS email VARCHAR(254) NOT NULL DEFAULT '';
