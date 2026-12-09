-- client-consent: the client switch implicit_consent and the stored consents (design.md Decisions 1,
-- 4). Every client existing now becomes implicit, so nothing changes on upgrade; a client created
-- later asks (the Go side writes the column on every create, the default is a safety net).
-- SQLite's DDL is transactional: the column and its UPDATE land together or not at all.

-- +goose Up
ALTER TABLE clients ADD COLUMN implicit_consent INTEGER NOT NULL DEFAULT 0;
UPDATE clients SET implicit_consent = 1;

-- One row per user and client: the effective scopes allowed so far (space-separated, sorted) and
-- when that set last grew.
CREATE TABLE consents (
  user_id     TEXT     NOT NULL,
  client_id   TEXT     NOT NULL,
  scope       TEXT     NOT NULL,
  granted_at  DATETIME NOT NULL,
  PRIMARY KEY (user_id, client_id),
  CONSTRAINT consents_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
  CONSTRAINT consents_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE
);
CREATE INDEX consents_client ON consents (client_id);
