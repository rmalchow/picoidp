-- remember-me: the browser's remembered sign-in (design.md Decisions 1, 5, 16). One row per browser
-- that ticked "Remember me": who signed in, how, and the browser key's public half (SPKI, P-256);
-- never a private key. A challenge of a resume is stored only as its hash, bound to one remembered
-- sign-in and one return target, and usable once.
-- MariaDB commits each DDL statement: both tables are CREATE TABLE IF NOT EXISTS with their indexes
-- and named foreign keys inline, so a rerun after a failure between the two statements creates the
-- missing table and changes nothing else (../README.md).

-- +goose Up
CREATE TABLE IF NOT EXISTS remembered_sign_ins (
  id            CHAR(36)     NOT NULL PRIMARY KEY,
  user_id       CHAR(36)     NOT NULL,
  amr           VARCHAR(64)  NOT NULL,              -- methods of the sign-in that made it, never mail
  factors       VARCHAR(64)  NOT NULL CHECK (factors <> ''),
  auth_time     DATETIME(6)  NOT NULL,
  proved_at     DATETIME(6),
  public_key    BLOB         NOT NULL,              -- SPKI of the browser key, P-256
  created_at    DATETIME(6)  NOT NULL,
  last_used_at  DATETIME(6)  NOT NULL,
  expires_at    DATETIME(6)  NOT NULL,              -- made or last resumed + 7 days
  ip            VARCHAR(45)  NOT NULL,
  user_agent    VARCHAR(255) NOT NULL,
  KEY remembered_sign_ins_user (user_id, last_used_at),
  KEY remembered_sign_ins_expiry (expires_at),
  CONSTRAINT remembered_sign_ins_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS remember_challenges (
  challenge_hash  CHAR(64)     NOT NULL PRIMARY KEY, -- hex SHA-256 of the 32 random bytes
  remembered_id   CHAR(36)     NOT NULL,
  return_hash     CHAR(64)     NOT NULL,             -- hex SHA-256 of the accepted return target
  created_at      DATETIME(6)  NOT NULL,
  expires_at      DATETIME(6)  NOT NULL,
  KEY remember_challenges_remembered (remembered_id, created_at),
  KEY remember_challenges_expiry (expires_at),
  CONSTRAINT remember_challenges_remembered_id_fk FOREIGN KEY (remembered_id) REFERENCES remembered_sign_ins (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
