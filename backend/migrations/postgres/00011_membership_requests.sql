-- membership-requests: a user's open request to join a group or to have a membership extended, at most
-- one per user and group; deleted when decided, withdrawn or moot (design.md Decisions 1, 2).

-- +goose Up
CREATE TABLE IF NOT EXISTS membership_requests (
  id          UUID PRIMARY KEY,
  group_id    UUID        NOT NULL,
  user_id     UUID        NOT NULL,
  kind        TEXT        NOT NULL,                -- join | extend
  reason      TEXT        NOT NULL,                -- what the requester typed, at most 200 characters
  created_at  TIMESTAMPTZ NOT NULL,
  UNIQUE (group_id, user_id),
  CONSTRAINT membership_requests_group_id_fk FOREIGN KEY (group_id) REFERENCES user_groups (id) ON DELETE CASCADE,
  CONSTRAINT membership_requests_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS membership_requests_user ON membership_requests (user_id);
CREATE INDEX IF NOT EXISTS membership_requests_created ON membership_requests (created_at, id);
