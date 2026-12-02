-- The directory: folders, users, groups, memberships and the audit trail.
-- See openspec/specs/directory and ../README.md (conventions). Column lengths are the Go limits.

-- +goose Up
CREATE TABLE folders (
  id          CHAR(36) PRIMARY KEY,
  parent_id   CHAR(36),
  path        VARCHAR(600) NOT NULL UNIQUE,
  name        VARCHAR(128) NOT NULL,
  name_key    VARCHAR(128) NOT NULL,
  created_at  DATETIME(6)  NOT NULL,
  updated_at  DATETIME(6)  NOT NULL,
  UNIQUE (parent_id, name_key),
  FOREIGN KEY (parent_id) REFERENCES folders (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE users (
  id            CHAR(36) PRIMARY KEY,
  folder_id     CHAR(36)     NOT NULL,
  username      VARCHAR(64)  NOT NULL,
  username_key  VARCHAR(64)  NOT NULL UNIQUE,
  email         VARCHAR(254) NOT NULL,
  email_key     VARCHAR(254) NOT NULL UNIQUE,
  display_name  VARCHAR(128) NOT NULL,
  given_name    VARCHAR(128) NOT NULL,
  family_name   VARCHAR(128) NOT NULL,
  enabled       BOOLEAN      NOT NULL,
  expires_at    DATETIME(6),
  created_at    DATETIME(6)  NOT NULL,
  updated_at    DATETIME(6)  NOT NULL,
  FOREIGN KEY (folder_id) REFERENCES folders (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
CREATE INDEX users_folder ON users (folder_id);

CREATE TABLE user_groups (
  id           CHAR(36) PRIMARY KEY,
  folder_id    CHAR(36)      NOT NULL,
  name         VARCHAR(128)  NOT NULL,
  name_key     VARCHAR(128)  NOT NULL UNIQUE,
  description  VARCHAR(1024) NOT NULL,
  created_at   DATETIME(6)   NOT NULL,
  updated_at   DATETIME(6)   NOT NULL,
  FOREIGN KEY (folder_id) REFERENCES folders (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
CREATE INDEX user_groups_folder ON user_groups (folder_id);

CREATE TABLE memberships (
  id               CHAR(36) PRIMARY KEY,
  group_id         CHAR(36)      NOT NULL,
  member_user_id   CHAR(36),
  member_group_id  CHAR(36),
  expires_at       DATETIME(6),
  note             VARCHAR(1024) NOT NULL,
  created_at       DATETIME(6)   NOT NULL,
  updated_at       DATETIME(6)   NOT NULL,
  CHECK ((member_user_id IS NULL AND member_group_id IS NOT NULL)
      OR (member_user_id IS NOT NULL AND member_group_id IS NULL)),
  UNIQUE (group_id, member_user_id),
  UNIQUE (group_id, member_group_id),
  FOREIGN KEY (group_id) REFERENCES user_groups (id) ON DELETE CASCADE,
  FOREIGN KEY (member_user_id) REFERENCES users (id) ON DELETE CASCADE,
  FOREIGN KEY (member_group_id) REFERENCES user_groups (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
CREATE INDEX memberships_user   ON memberships (member_user_id);
CREATE INDEX memberships_group  ON memberships (member_group_id);
CREATE INDEX memberships_expiry ON memberships (expires_at);

CREATE TABLE audit_events (
  id           CHAR(36) PRIMARY KEY,
  occurred_at  DATETIME(6)  NOT NULL,
  actor_id     CHAR(36),
  actor_name   VARCHAR(128) NOT NULL,
  action       VARCHAR(64)  NOT NULL,
  target_id    CHAR(36)     NOT NULL,
  target_kind  VARCHAR(16)  NOT NULL,
  related_id   CHAR(36),
  detail       TEXT         NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
CREATE INDEX audit_events_target  ON audit_events (target_id, occurred_at);
CREATE INDEX audit_events_related ON audit_events (related_id, occurred_at);
CREATE INDEX audit_events_time    ON audit_events (occurred_at);

INSERT INTO folders (id, parent_id, path, name, name_key, created_at, updated_at)
VALUES ('00000000-0000-0000-0000-000000000001', NULL,
        '/00000000-0000-0000-0000-000000000001/', '/', '/',
        '2026-01-01 00:00:00', '2026-01-01 00:00:00');
