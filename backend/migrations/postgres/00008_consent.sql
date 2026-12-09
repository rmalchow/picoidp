-- client-consent: the client switch implicit_consent and the stored consents (design.md Decisions 1,
-- 4). Every client existing now becomes implicit, so nothing changes on upgrade; a client created
-- later asks (the Go side writes the column on every create, the default is a safety net).
-- The column is added on for the existing rows, then its default turned off: the same two statements
-- as MariaDB's, where they make the file re-runnable.

-- +goose Up
ALTER TABLE clients ADD COLUMN IF NOT EXISTS implicit_consent BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE clients ALTER COLUMN implicit_consent SET DEFAULT FALSE;

-- One row per user and client: the effective scopes allowed so far (space-separated, sorted) and
-- when that set last grew.
CREATE TABLE IF NOT EXISTS consents (
  user_id     UUID        NOT NULL,
  client_id   UUID        NOT NULL,
  scope       TEXT        NOT NULL,
  granted_at  TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (user_id, client_id),
  CONSTRAINT consents_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
  CONSTRAINT consents_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS consents_client ON consents (client_id);
