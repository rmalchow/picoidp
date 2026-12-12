-- known-browser: a remembered sign-in holds the keyed hash of its browser's device value (design.md),
-- and a user's known networks are kept as keyed hashes of their /24 or /48, never an address. Every
-- remembered sign-in made before has no device value to compare: all are deleted (their users sign in
-- once more), so that no row ever lacks one.

-- +goose Up
DELETE FROM remember_challenges;
DELETE FROM remembered_sign_ins;
-- SQLite adds a NOT NULL column only with a default; the table is empty and every insert sets it.
ALTER TABLE remembered_sign_ins ADD COLUMN device_hash TEXT NOT NULL DEFAULT '';  -- hex HMAC of id ‖ device

CREATE TABLE known_networks (
  user_id       TEXT        NOT NULL,
  network_hash  TEXT        NOT NULL,                -- hex HMAC of user id ‖ "net" ‖ prefix
  last_used_at  DATETIME    NOT NULL,
  PRIMARY KEY (user_id, network_hash),
  CONSTRAINT known_networks_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX known_networks_last_used ON known_networks (last_used_at);
