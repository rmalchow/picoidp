-- known-browser: a remembered sign-in holds the keyed hash of its browser's device value (design.md),
-- and a user's known networks are kept as keyed hashes of their /24 or /48, never an address. Every
-- remembered sign-in made before has no device value to compare: all are deleted (their users sign in
-- once more), so that no row ever lacks one.
-- MariaDB commits each DDL statement: the deletes may run again, the column is added IF NOT EXISTS and
-- the table is CREATE TABLE IF NOT EXISTS with its index and named foreign key inline, so a rerun after
-- any failure changes nothing else (../README.md).

-- +goose Up
DELETE FROM remember_challenges;
DELETE FROM remembered_sign_ins;
ALTER TABLE remembered_sign_ins ADD COLUMN IF NOT EXISTS device_hash CHAR(64) NOT NULL;  -- hex HMAC of id ‖ device

CREATE TABLE IF NOT EXISTS known_networks (
  user_id       CHAR(36)     NOT NULL,
  network_hash  CHAR(64)     NOT NULL,              -- hex HMAC of user id ‖ "net" ‖ prefix
  last_used_at  DATETIME(6)  NOT NULL,
  PRIMARY KEY (user_id, network_hash),
  KEY known_networks_last_used (last_used_at),
  CONSTRAINT known_networks_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
