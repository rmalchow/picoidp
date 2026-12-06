-- Sign-in by code (openspec/specs/authentication "Mail code"; sign-in-by-code design.md).
-- mail_codes: the one mail code of a pending sign-in flow (id = the flow id), six digits stored as an
-- HMAC under the key encryption key over code, purpose, user, address and flow; purpose sign-in or
-- confirm; valid 10 minutes; wrong counts the wrong entries (5 end it); stamp is the credential stamp
-- of the user when it was sent: a changed stamp voids it. users.code_window_until: until when an
-- address an administrator set may receive sign-in codes while unverified (7 days). The reset links
-- and the verification code-and-link pairs are retired with their tables.

-- +goose Up
CREATE TABLE mail_codes (
  id          UUID        PRIMARY KEY,
  user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  purpose     TEXT        NOT NULL,
  email       TEXT        NOT NULL,
  code_hash   TEXT        NOT NULL,
  stamp       TEXT        NOT NULL,
  wrong       INTEGER     NOT NULL DEFAULT 0,
  created_at  TIMESTAMPTZ NOT NULL,
  expires_at  TIMESTAMPTZ NOT NULL
);
CREATE INDEX mail_codes_user ON mail_codes (user_id);
ALTER TABLE users ADD COLUMN code_window_until TIMESTAMPTZ;
DROP TABLE password_resets;
DROP TABLE email_verifications;
