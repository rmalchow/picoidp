-- per-app-sign-ins: every session is for one application (design.md Decisions 1, 2, 14). `app` is
-- 'profile' (My profile) or a client's object id (the admin app: the reserved id of idp-admin); the
-- cookie names the browser, so token_hash is unique only together with app. An existing session
-- becomes the session of the client of its grant used last, or My profile's when it made none.
-- SQLite cannot drop the automatic index of the inline UNIQUE on token_hash: the table is rebuilt,
-- every other column and constraint as before. No table has a foreign key to sessions.

-- +goose Up
CREATE TABLE sessions_new (
  id            TEXT PRIMARY KEY,
  token_hash    TEXT        NOT NULL,                -- hex SHA-256 of the browser token (the cookie value)
  user_id       TEXT        NOT NULL,
  auth_time     DATETIME    NOT NULL,
  amr           TEXT        NOT NULL,
  last_seen_at  DATETIME    NOT NULL,
  expires_at    DATETIME    NOT NULL,                -- auth_time + IDP_SESSION_MAX_AGE
  ip            TEXT        NOT NULL,
  user_agent    TEXT        NOT NULL,
  proved_at     DATETIME,
  factors       TEXT        NOT NULL CHECK (factors <> ''),
  app           TEXT        NOT NULL DEFAULT 'profile', -- 'profile' or the client's object id
  UNIQUE (token_hash, app),
  CONSTRAINT sessions_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);

INSERT INTO sessions_new (id, token_hash, user_id, auth_time, amr, last_seen_at, expires_at, ip, user_agent, proved_at, factors, app)
SELECT id, token_hash, user_id, auth_time, amr, last_seen_at, expires_at, ip, user_agent, proved_at, factors,
  COALESCE((SELECT g.client_id FROM grants g WHERE g.session_id = sessions.id ORDER BY g.updated_at DESC, g.id DESC LIMIT 1), 'profile')
FROM sessions;

DROP TABLE sessions;
ALTER TABLE sessions_new RENAME TO sessions;
CREATE INDEX sessions_user   ON sessions (user_id);
CREATE INDEX sessions_expiry ON sessions (expires_at);
