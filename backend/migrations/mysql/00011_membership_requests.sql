-- membership-requests: a user's open request to join a group or to have a membership extended, at most
-- one per user and group; deleted when decided, withdrawn or moot (design.md Decisions 1, 2).

-- +goose Up
CREATE TABLE IF NOT EXISTS membership_requests (
  id          CHAR(36)     NOT NULL PRIMARY KEY,
  group_id    CHAR(36)     NOT NULL,
  user_id     CHAR(36)     NOT NULL,
  kind        VARCHAR(8)   NOT NULL,              -- join | extend
  reason      VARCHAR(200) NOT NULL,              -- what the requester typed, at most 200 characters
  created_at  DATETIME(6)  NOT NULL,
  UNIQUE (group_id, user_id),
  KEY membership_requests_user (user_id),
  KEY membership_requests_created (created_at, id),
  CONSTRAINT membership_requests_group_id_fk FOREIGN KEY (group_id) REFERENCES user_groups (id) ON DELETE CASCADE,
  CONSTRAINT membership_requests_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
