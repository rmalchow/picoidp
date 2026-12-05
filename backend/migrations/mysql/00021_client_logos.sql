-- Client logos (openspec/specs/directory "Client logo"; client-logos design.md Decision 1).
-- clients.logo: '' (none), a built-in logo's name, or 'upload:' + the hex SHA-256 of the uploaded
-- image kept in client_logos (shaped as avatars; one row per client, deleted with it).
--
-- IF NOT EXISTS and the named foreign key: MariaDB commits each DDL statement at once, so a rerun
-- after a failure halfway must pass the steps already done.

-- +goose Up
ALTER TABLE clients ADD COLUMN IF NOT EXISTS logo VARCHAR(80) NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS client_logos (
  client_id     CHAR(36) PRIMARY KEY,
  content_type  VARCHAR(16) NOT NULL,
  data          MEDIUMBLOB  NOT NULL,              -- BLOB holds only 64 KiB
  digest        CHAR(64)    NOT NULL,
  updated_at    DATETIME(6) NOT NULL,
  CONSTRAINT client_logos_client_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
