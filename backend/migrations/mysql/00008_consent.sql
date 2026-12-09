-- client-consent: the client switch implicit_consent and the stored consents (design.md Decisions 1,
-- 4). Every client existing now becomes implicit, so nothing changes on upgrade; a client created
-- later asks (the Go side writes the column on every create, the default is a safety net).
-- MariaDB commits each DDL statement, so a failure between them leaves the version unrecorded and
-- the file runs again (../README.md). Hence no UPDATE: the column is added on (existing rows take
-- the default), then its default is turned off. A rerun skips the ADD (IF NOT EXISTS), sets the same
-- default again and creates the table only when missing, so a client created in between by an old
-- replica is never turned on, and the schema ends the same from any point.

-- +goose Up
ALTER TABLE clients ADD COLUMN IF NOT EXISTS implicit_consent BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE clients ALTER COLUMN implicit_consent SET DEFAULT FALSE;

-- One row per user and client: the effective scopes allowed so far (space-separated, sorted) and
-- when that set last grew.
CREATE TABLE IF NOT EXISTS consents (
  user_id     CHAR(36)     NOT NULL,
  client_id   CHAR(36)     NOT NULL,
  scope       VARCHAR(255) NOT NULL,
  granted_at  DATETIME(6)  NOT NULL,
  PRIMARY KEY (user_id, client_id),
  KEY consents_client (client_id),
  CONSTRAINT consents_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
  CONSTRAINT consents_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
