-- The directory: folders, users, groups, memberships and the audit trail.
-- See openspec/specs/directory and ../README.md (conventions).

-- +goose Up
CREATE TABLE folders (
  id          TEXT PRIMARY KEY,
  parent_id   TEXT REFERENCES folders (id),          -- NULL for the root only
  path        TEXT        NOT NULL UNIQUE,           -- "/<root-id>/…/<own-id>/"
  name        TEXT        NOT NULL,
  name_key    TEXT        NOT NULL,                  -- db.Key(name)
  created_at  DATETIME    NOT NULL,
  updated_at  DATETIME    NOT NULL,
  UNIQUE (parent_id, name_key)
);

CREATE TABLE users (
  id            TEXT PRIMARY KEY,
  folder_id     TEXT        NOT NULL REFERENCES folders (id),
  username      TEXT        NOT NULL,
  username_key  TEXT        NOT NULL UNIQUE,
  email         TEXT        NOT NULL,
  email_key     TEXT        NOT NULL UNIQUE,
  display_name  TEXT        NOT NULL,
  given_name    TEXT        NOT NULL,
  family_name   TEXT        NOT NULL,
  enabled       INTEGER     NOT NULL,
  expires_at    DATETIME   ,
  created_at    DATETIME    NOT NULL,
  updated_at    DATETIME    NOT NULL
);
CREATE INDEX users_folder ON users (folder_id);

CREATE TABLE user_groups (
  id           TEXT PRIMARY KEY,
  folder_id    TEXT        NOT NULL REFERENCES folders (id),
  name         TEXT        NOT NULL,
  name_key     TEXT        NOT NULL UNIQUE,
  description  TEXT        NOT NULL,
  created_at   DATETIME    NOT NULL,
  updated_at   DATETIME    NOT NULL
);
CREATE INDEX user_groups_folder ON user_groups (folder_id);

CREATE TABLE memberships (
  id               TEXT PRIMARY KEY,
  group_id         TEXT NOT NULL REFERENCES user_groups (id) ON DELETE CASCADE,
  member_user_id   TEXT REFERENCES users (id) ON DELETE CASCADE,
  member_group_id  TEXT REFERENCES user_groups (id) ON DELETE CASCADE,
  expires_at       DATETIME   ,
  note             TEXT        NOT NULL,
  created_at       DATETIME    NOT NULL,
  updated_at       DATETIME    NOT NULL,
  CHECK ((member_user_id IS NULL AND member_group_id IS NOT NULL)
      OR (member_user_id IS NOT NULL AND member_group_id IS NULL)),
  UNIQUE (group_id, member_user_id),
  UNIQUE (group_id, member_group_id)
);
CREATE INDEX memberships_user   ON memberships (member_user_id);
CREATE INDEX memberships_group  ON memberships (member_group_id);
CREATE INDEX memberships_expiry ON memberships (expires_at);

CREATE TABLE audit_events (
  id           TEXT PRIMARY KEY,
  occurred_at  DATETIME    NOT NULL,
  actor_id     TEXT,                                 -- NULL: the system; no foreign key
  actor_name   TEXT        NOT NULL,
  action       TEXT        NOT NULL,
  target_id    TEXT        NOT NULL,
  target_kind  TEXT        NOT NULL,
  related_id   TEXT,
  detail       TEXT        NOT NULL                  -- JSON, never secrets
);
CREATE INDEX audit_events_target  ON audit_events (target_id, occurred_at);
CREATE INDEX audit_events_related ON audit_events (related_id, occurred_at);
CREATE INDEX audit_events_time    ON audit_events (occurred_at);

INSERT INTO folders (id, parent_id, path, name, name_key, created_at, updated_at)
VALUES ('00000000-0000-0000-0000-000000000001', NULL,
        '/00000000-0000-0000-0000-000000000001/', '/', '/',
        '2026-01-01 00:00:00+00:00', '2026-01-01 00:00:00+00:00');
