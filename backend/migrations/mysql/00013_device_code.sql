-- device-code: the device authorization grant (RFC 8628, design.md Decision 4). One row per device
-- authorization: its codes only as hashes, the browser that entered the user code only as the hash of its
-- cookie, its status pending | approved | denied, the last admitted poll. Deleted an hour after expiry.
-- clients.grant_types widens from 64 to 128 characters: the four grant types joined are 96, the device
-- grant's URN alone 44.
-- MariaDB commits each DDL statement: both statements are idempotent (MODIFY to the same type, IF NOT
-- EXISTS), so a rerun after any failure ends in the same schema (../README.md).

-- +goose Up
ALTER TABLE clients MODIFY grant_types VARCHAR(128) NOT NULL;

CREATE TABLE IF NOT EXISTS device_authorizations (
  id                CHAR(36)     NOT NULL PRIMARY KEY,
  client_id         CHAR(36)     NOT NULL,
  device_code_hash  CHAR(64)     NOT NULL UNIQUE,  -- hex SHA-256 of the device code
  user_code_hash    CHAR(64)     NOT NULL UNIQUE,  -- hex SHA-256 of the normalised user code
  browser_hash      CHAR(64),                      -- hex SHA-256 of __Host-idp_device of the browser that entered it
  scope             VARCHAR(255) NOT NULL,
  status            VARCHAR(16)  NOT NULL,         -- pending | approved | denied
  polled_at         DATETIME(6),
  created_at        DATETIME(6)  NOT NULL,
  expires_at        DATETIME(6)  NOT NULL,
  KEY device_authorizations_expiry (expires_at),
  CONSTRAINT device_authorizations_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
