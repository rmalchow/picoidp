-- Groups do not nest: a member of a group is a user. Version 10 (flatten.go, a Go migration)
-- has replaced every group-in-group row by direct memberships. See openspec/specs/directory and
-- ../README.md (conventions, Go migrations).
--
-- MariaDB commits every DDL statement at once, so this file is re-runnable instead of
-- transactional: the first three statements clear what an interrupted earlier run left behind
-- (the copy, the old table after the swap, the named foreign keys of a completed swap), and the
-- swap itself is one atomic RENAME TABLE.

-- +goose Up
DROP TABLE IF EXISTS memberships_flat;
DROP TABLE IF EXISTS memberships_nested;
ALTER TABLE memberships DROP FOREIGN KEY IF EXISTS memberships_group_fk, DROP FOREIGN KEY IF EXISTS memberships_user_fk;
CREATE TABLE memberships_flat (
  id               CHAR(36) PRIMARY KEY,
  group_id         CHAR(36)      NOT NULL,
  member_user_id   CHAR(36)      NOT NULL,
  expires_at       DATETIME(6),
  note             VARCHAR(1024) NOT NULL,
  created_at       DATETIME(6)   NOT NULL,
  updated_at       DATETIME(6)   NOT NULL,
  UNIQUE (group_id, member_user_id),
  CONSTRAINT memberships_group_fk FOREIGN KEY (group_id) REFERENCES user_groups (id) ON DELETE CASCADE,
  CONSTRAINT memberships_user_fk FOREIGN KEY (member_user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
CREATE INDEX memberships_user   ON memberships_flat (member_user_id);
CREATE INDEX memberships_expiry ON memberships_flat (expires_at);
-- The guard: fails on any row the Go step did not flatten (member_user_id NULL).
INSERT INTO memberships_flat (id, group_id, member_user_id, expires_at, note, created_at, updated_at)
SELECT id, group_id, member_user_id, expires_at, note, created_at, updated_at FROM memberships;
RENAME TABLE memberships TO memberships_nested, memberships_flat TO memberships;
DROP TABLE memberships_nested;
