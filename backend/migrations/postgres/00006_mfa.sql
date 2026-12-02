-- Second factors: TOTP secrets, recovery codes and passkeys.
-- See openspec/specs/authentication and ../README.md (conventions).

-- +goose Up
CREATE TABLE totp_secrets (
  user_id     UUID PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
  secret      TEXT        NOT NULL,           -- kek format, AAD totp:<user-id>
  last_step   BIGINT      NOT NULL,           -- highest accepted 30-second step: the replay guard
  created_at  TIMESTAMPTZ NOT NULL
);

CREATE TABLE recovery_codes (
  id          UUID PRIMARY KEY,
  user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  code_hash   TEXT        NOT NULL,           -- hex HMAC-SHA256 under the idp/recovery-code subkey
  created_at  TIMESTAMPTZ NOT NULL
);
CREATE INDEX recovery_codes_user ON recovery_codes (user_id);

CREATE TABLE passkeys (
  id               UUID PRIMARY KEY,
  user_id          UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  name             TEXT        NOT NULL,
  credential_id    TEXT        NOT NULL,      -- base64url, up to 1023 bytes raw
  credential_key   TEXT        NOT NULL UNIQUE, -- hex SHA-256 of the raw id
  public_key       BYTEA       NOT NULL,      -- COSE key
  sign_count       BIGINT      NOT NULL,
  transports       TEXT        NOT NULL,      -- comma-separated, may be empty
  backup_eligible  BOOLEAN     NOT NULL,
  backup_state     BOOLEAN     NOT NULL,
  created_at       TIMESTAMPTZ NOT NULL,
  last_used_at     TIMESTAMPTZ                -- NULL: never used to sign in
);
CREATE INDEX passkeys_user ON passkeys (user_id);
