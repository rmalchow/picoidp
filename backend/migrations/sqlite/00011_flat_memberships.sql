-- Groups do not nest: a member of a group is a user. Version 10 (flatten.go, a Go migration)
-- has replaced every group-in-group row by direct memberships. See openspec/specs/directory and
-- ../README.md (conventions, Go migrations).

-- +goose Up
-- SQLite refuses DROP COLUMN for a column in an index, a UNIQUE, a CHECK or a foreign key: rebuild.
DROP TABLE IF EXISTS memberships_flat;
CREATE TABLE memberships_flat (
  id               TEXT PRIMARY KEY,
  group_id         TEXT NOT NULL REFERENCES user_groups (id) ON DELETE CASCADE,
  member_user_id   TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  expires_at       DATETIME   ,
  note             TEXT        NOT NULL,
  created_at       DATETIME    NOT NULL,
  updated_at       DATETIME    NOT NULL,
  UNIQUE (group_id, member_user_id)
);
-- The guard: fails on any row the Go step did not flatten (member_user_id NULL).
INSERT INTO memberships_flat (id, group_id, member_user_id, expires_at, note, created_at, updated_at)
SELECT id, group_id, member_user_id, expires_at, note, created_at, updated_at FROM memberships;
DROP TABLE memberships;
ALTER TABLE memberships_flat RENAME TO memberships;
CREATE INDEX memberships_user   ON memberships (member_user_id);
CREATE INDEX memberships_expiry ON memberships (expires_at);
