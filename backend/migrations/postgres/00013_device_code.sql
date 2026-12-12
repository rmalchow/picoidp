-- device-code: the device authorization grant (RFC 8628, design.md Decision 4). One row per device
-- authorization: its codes only as hashes, the browser that entered the user code only as the hash of its
-- cookie, its status pending | approved | denied, the last admitted poll. Deleted an hour after expiry.

-- +goose Up
CREATE TABLE IF NOT EXISTS device_authorizations (
  id                UUID PRIMARY KEY,
  client_id         UUID        NOT NULL,
  device_code_hash  TEXT        NOT NULL UNIQUE,   -- hex SHA-256 of the device code
  user_code_hash    TEXT        NOT NULL UNIQUE,   -- hex SHA-256 of the normalised user code
  browser_hash      TEXT,                          -- hex SHA-256 of __Host-idp_device of the browser that entered it
  scope             TEXT        NOT NULL,
  status            TEXT        NOT NULL,          -- pending | approved | denied
  polled_at         TIMESTAMPTZ,
  created_at        TIMESTAMPTZ NOT NULL,
  expires_at        TIMESTAMPTZ NOT NULL,
  CONSTRAINT device_authorizations_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS device_authorizations_expiry ON device_authorizations (expires_at);
