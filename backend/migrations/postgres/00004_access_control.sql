-- Access control: ACL entries. See openspec/specs/access-control and ../README.md (conventions).

-- +goose Up
CREATE TABLE acl_entries (
  id              UUID PRIMARY KEY,
  target_id       UUID        NOT NULL,              -- a folder, user or group; no foreign key
  target_path     TEXT        NOT NULL,              -- the target's path, rewritten on move
  inherit         BOOLEAN     NOT NULL,              -- recursive: also everything below (folders only)
  principal_id    UUID        NOT NULL,              -- a user, group or folder; no foreign key
  principal_kind  TEXT        NOT NULL,              -- 'user' | 'group' | 'folder'
  permission      TEXT        NOT NULL,              -- 'read' … 'admin'
  created_at      TIMESTAMPTZ NOT NULL,
  updated_at      TIMESTAMPTZ NOT NULL,
  UNIQUE (target_id, principal_id, permission)
);
CREATE INDEX acl_entries_path      ON acl_entries (target_path);
CREATE INDEX acl_entries_principal ON acl_entries (principal_id);
