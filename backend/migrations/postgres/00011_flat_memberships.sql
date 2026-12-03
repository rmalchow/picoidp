-- Groups do not nest: a member of a group is a user. Version 10 (flatten.go, a Go migration)
-- has replaced every group-in-group row by direct memberships. See openspec/specs/directory and
-- ../README.md (conventions, Go migrations).

-- +goose Up
-- Drops the column's foreign key, UNIQUE (group_id, member_group_id), the index
-- memberships_group and the two-column CHECK with it.
ALTER TABLE memberships DROP COLUMN member_group_id;
-- The guard: fails on any row the Go step did not flatten.
ALTER TABLE memberships ALTER COLUMN member_user_id SET NOT NULL;
