-- remember-me: the browser's remembered sign-in (design.md Decisions 1, 5, 16). One row per browser
-- that ticked "Remember me": who signed in, how, and the browser key's public half (SPKI, P-256);
-- never a private key. A challenge of a resume is stored only as its hash, bound to one remembered
-- sign-in and one return target, and usable once.

-- +goose Up
CREATE TABLE remembered_sign_ins (
  id            TEXT PRIMARY KEY,
  user_id       TEXT        NOT NULL,
  amr           TEXT        NOT NULL,                -- methods of the sign-in that made it, never mail
  factors       TEXT        NOT NULL CHECK (factors <> ''),
  auth_time     DATETIME    NOT NULL,
  proved_at     DATETIME,
  public_key    BLOB        NOT NULL,                -- SPKI of the browser key, P-256
  created_at    DATETIME    NOT NULL,
  last_used_at  DATETIME    NOT NULL,
  expires_at    DATETIME    NOT NULL,                -- made or last resumed + 7 days
  ip            TEXT        NOT NULL,
  user_agent    TEXT        NOT NULL,
  CONSTRAINT remembered_sign_ins_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX remembered_sign_ins_user   ON remembered_sign_ins (user_id, last_used_at);
CREATE INDEX remembered_sign_ins_expiry ON remembered_sign_ins (expires_at);

CREATE TABLE remember_challenges (
  challenge_hash  TEXT PRIMARY KEY,                  -- hex SHA-256 of the 32 random bytes
  remembered_id   TEXT        NOT NULL,
  return_hash     TEXT        NOT NULL,              -- hex SHA-256 of the accepted return target
  created_at      DATETIME    NOT NULL,
  expires_at      DATETIME    NOT NULL,
  CONSTRAINT remember_challenges_remembered_id_fk FOREIGN KEY (remembered_id) REFERENCES remembered_sign_ins (id) ON DELETE CASCADE
);
CREATE INDEX remember_challenges_remembered ON remember_challenges (remembered_id, created_at);
CREATE INDEX remember_challenges_expiry     ON remember_challenges (expires_at);
