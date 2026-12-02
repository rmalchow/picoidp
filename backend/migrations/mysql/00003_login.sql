-- Sign-in: the password hash, browser sessions and password-reset tokens.
-- See openspec/specs/authentication and ../README.md (conventions).

-- +goose Up
ALTER TABLE users ADD COLUMN password_hash VARCHAR(255);

CREATE TABLE sessions (
  id            CHAR(36) PRIMARY KEY,
  token_hash    CHAR(64)     NOT NULL UNIQUE,
  user_id       CHAR(36)     NOT NULL,
  auth_time     DATETIME(6)  NOT NULL,
  amr           VARCHAR(64)  NOT NULL,
  last_seen_at  DATETIME(6)  NOT NULL,
  expires_at    DATETIME(6)  NOT NULL,
  ip            VARCHAR(45)  NOT NULL,
  user_agent    VARCHAR(255) NOT NULL,
  FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
CREATE INDEX sessions_user   ON sessions (user_id);
CREATE INDEX sessions_expiry ON sessions (expires_at);

CREATE TABLE password_resets (
  id          CHAR(36) PRIMARY KEY,
  user_id     CHAR(36)    NOT NULL UNIQUE,
  token_hash  CHAR(64)    NOT NULL UNIQUE,
  created_at  DATETIME(6) NOT NULL,
  expires_at  DATETIME(6) NOT NULL,
  FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
