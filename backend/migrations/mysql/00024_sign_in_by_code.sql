-- Sign-in by code (openspec/specs/authentication "Mail code"; sign-in-by-code design.md).
-- mail_codes: the one mail code of a pending sign-in flow (id = the flow id), six digits stored as an
-- HMAC under the key encryption key over code, purpose, user, address and flow; purpose sign-in or
-- confirm; valid 10 minutes; wrong counts the wrong entries (5 end it); stamp is the credential stamp
-- of the user when it was sent: a changed stamp voids it. users.code_window_until: until when an
-- address an administrator set may receive sign-in codes while unverified (7 days). The reset links
-- and the verification code-and-link pairs are retired with their tables.
--
-- IF NOT EXISTS: MariaDB commits each DDL statement at once, so a rerun after a failure halfway
-- must pass the steps already done.

-- +goose Up
CREATE TABLE IF NOT EXISTS mail_codes (
  id          CHAR(36)     PRIMARY KEY,
  user_id     CHAR(36)     NOT NULL,
  purpose     VARCHAR(16)  NOT NULL,
  email       VARCHAR(254) NOT NULL,
  code_hash   CHAR(64)     NOT NULL,
  stamp       CHAR(64)     NOT NULL,
  wrong       INT          NOT NULL DEFAULT 0,
  created_at  DATETIME(6)  NOT NULL,
  expires_at  DATETIME(6)  NOT NULL,
  INDEX mail_codes_user (user_id),
  FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
ALTER TABLE users ADD COLUMN IF NOT EXISTS code_window_until DATETIME(6) NULL;
DROP TABLE IF EXISTS password_resets;
DROP TABLE IF EXISTS email_verifications;
