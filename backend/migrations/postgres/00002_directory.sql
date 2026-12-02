-- The directory: folders, users, groups, memberships and the audit trail.
-- See openspec/specs/directory and ../README.md (conventions).

-- +goose Up
CREATE TABLE folders (
  id          UUID PRIMARY KEY,
  parent_id   UUID REFERENCES folders (id),          -- NULL for the root only
  path        TEXT        NOT NULL UNIQUE,           -- "/<root-id>/…/<own-id>/"
  name        TEXT        NOT NULL,
  name_key    TEXT        NOT NULL,                  -- db.Key(name)
  created_at  TIMESTAMPTZ NOT NULL,
  updated_at  TIMESTAMPTZ NOT NULL,
  UNIQUE (parent_id, name_key)
);

CREATE TABLE users (
  id            UUID PRIMARY KEY,
  folder_id     UUID        NOT NULL REFERENCES folders (id),
  username      TEXT        NOT NULL,
  username_key  TEXT        NOT NULL UNIQUE,
  email         TEXT        NOT NULL,
  email_key     TEXT        NOT NULL UNIQUE,
  display_name  TEXT        NOT NULL,
  given_name    TEXT        NOT NULL,
  family_name   TEXT        NOT NULL,
  enabled       BOOLEAN     NOT NULL,
  expires_at    TIMESTAMPTZ,
  created_at    TIMESTAMPTZ NOT NULL,
  updated_at    TIMESTAMPTZ NOT NULL
);
CREATE INDEX users_folder ON users (folder_id);

CREATE TABLE user_groups (
  id           UUID PRIMARY KEY,
  folder_id    UUID        NOT NULL REFERENCES folders (id),
  name         TEXT        NOT NULL,
  name_key     TEXT        NOT NULL UNIQUE,
  description  TEXT        NOT NULL,
  created_at   TIMESTAMPTZ NOT NULL,
  updated_at   TIMESTAMPTZ NOT NULL
);
CREATE INDEX user_groups_folder ON user_groups (folder_id);

CREATE TABLE memberships (
  id               UUID PRIMARY KEY,
  group_id         UUID NOT NULL REFERENCES user_groups (id) ON DELETE CASCADE,
  member_user_id   UUID REFERENCES users (id) ON DELETE CASCADE,
  member_group_id  UUID REFERENCES user_groups (id) ON DELETE CASCADE,
  expires_at       TIMESTAMPTZ,
  note             TEXT        NOT NULL,
  created_at       TIMESTAMPTZ NOT NULL,
  updated_at       TIMESTAMPTZ NOT NULL,
  CHECK ((member_user_id IS NULL AND member_group_id IS NOT NULL)
      OR (member_user_id IS NOT NULL AND member_group_id IS NULL)),
  UNIQUE (group_id, member_user_id),
  UNIQUE (group_id, member_group_id)
);
CREATE INDEX memberships_user   ON memberships (member_user_id);
CREATE INDEX memberships_group  ON memberships (member_group_id);
CREATE INDEX memberships_expiry ON memberships (expires_at);

CREATE TABLE audit_events (
  id           UUID PRIMARY KEY,
  occurred_at  TIMESTAMPTZ NOT NULL,
  actor_id     UUID,                                 -- NULL: the system; no foreign key
  actor_name   TEXT        NOT NULL,
  action       TEXT        NOT NULL,
  target_id    UUID        NOT NULL,
  target_kind  TEXT        NOT NULL,
  related_id   UUID,
  detail       TEXT        NOT NULL                  -- JSON, never secrets
);
CREATE INDEX audit_events_target  ON audit_events (target_id, occurred_at);
CREATE INDEX audit_events_related ON audit_events (related_id, occurred_at);
CREATE INDEX audit_events_time    ON audit_events (occurred_at);

INSERT INTO folders (id, parent_id, path, name, name_key, created_at, updated_at)
VALUES ('00000000-0000-0000-0000-000000000001', NULL,
        '/00000000-0000-0000-0000-000000000001/', '/', '/',
        '2026-01-01 00:00:00+00', '2026-01-01 00:00:00+00');
