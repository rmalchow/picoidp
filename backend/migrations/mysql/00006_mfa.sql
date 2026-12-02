-- Second factors: TOTP secrets, recovery codes and passkeys.
-- See openspec/specs/authentication and ../README.md (conventions).

-- +goose Up
CREATE TABLE totp_secrets (
  user_id     CHAR(36) PRIMARY KEY,
  secret      VARCHAR(255) NOT NULL,          -- kek format, AAD totp:<user-id>
  last_step   BIGINT       NOT NULL,          -- highest accepted 30-second step: the replay guard
  created_at  DATETIME(6)  NOT NULL,
  FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE recovery_codes (
  id          CHAR(36) PRIMARY KEY,
  user_id     CHAR(36)    NOT NULL,
  code_hash   CHAR(64)    NOT NULL,           -- hex HMAC-SHA256 under the idp/recovery-code subkey
  created_at  DATETIME(6) NOT NULL,
  FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
CREATE INDEX recovery_codes_user ON recovery_codes (user_id);

CREATE TABLE passkeys (
  id               CHAR(36) PRIMARY KEY,
  user_id          CHAR(36)     NOT NULL,
  name             VARCHAR(255) NOT NULL,     -- at most 64 characters
  credential_id    TEXT         NOT NULL,     -- base64url, up to 1023 bytes raw
  credential_key   CHAR(64)     NOT NULL UNIQUE, -- hex SHA-256 of the raw id (index length)
  public_key       BLOB         NOT NULL,     -- COSE key
  sign_count       BIGINT       NOT NULL,
  transports       VARCHAR(255) NOT NULL,     -- comma-separated, may be empty
  backup_eligible  BOOLEAN      NOT NULL,
  backup_state     BOOLEAN      NOT NULL,
  created_at       DATETIME(6)  NOT NULL,
  last_used_at     DATETIME(6),               -- NULL: never used to sign in
  FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
CREATE INDEX passkeys_user ON passkeys (user_id);
