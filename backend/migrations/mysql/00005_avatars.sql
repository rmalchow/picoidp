-- Profile: one avatar per user. See openspec/specs/directory and ../README.md (conventions).

-- +goose Up
CREATE TABLE avatars (
  user_id       CHAR(36) PRIMARY KEY,
  content_type  VARCHAR(16) NOT NULL,
  data          MEDIUMBLOB  NOT NULL,              -- BLOB holds only 64 KiB
  digest        CHAR(64)    NOT NULL,
  updated_at    DATETIME(6) NOT NULL,
  FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
