-- Access control: ACL entries. See openspec/specs/access-control and ../README.md (conventions).

-- +goose Up
CREATE TABLE acl_entries (
  id              CHAR(36) PRIMARY KEY,
  target_id       CHAR(36)     NOT NULL,
  target_path     VARCHAR(640) NOT NULL,             -- depth 16 folder path (593) plus one leaf
  inherit         BOOLEAN      NOT NULL,
  principal_id    CHAR(36)     NOT NULL,
  principal_kind  VARCHAR(16)  NOT NULL,
  permission      VARCHAR(16)  NOT NULL,
  created_at      DATETIME(6)  NOT NULL,
  updated_at      DATETIME(6)  NOT NULL,
  UNIQUE (target_id, principal_id, permission)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
CREATE INDEX acl_entries_path      ON acl_entries (target_path);
CREATE INDEX acl_entries_principal ON acl_entries (principal_id);
