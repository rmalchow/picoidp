-- Client admission by principals: a client admits exactly the users, groups and folders listed on
-- it; the open/restricted flag goes. See openspec/specs/oidc and ../README.md (conventions).

-- +goose Up
CREATE TABLE client_principals (
  client_id       CHAR(36)    NOT NULL,
  principal_id    CHAR(36)    NOT NULL,              -- a user, group or folder; no foreign key
  principal_kind  VARCHAR(16) NOT NULL,              -- 'user' | 'group' | 'folder'
  created_at      DATETIME(6) NOT NULL,
  PRIMARY KEY (client_id, principal_id),
  FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
CREATE INDEX client_principals_principal ON client_principals (principal_id);

-- Admitted groups stay, for restricted and open clients alike (the groups claim lists them).
INSERT INTO client_principals (client_id, principal_id, principal_kind, created_at)
SELECT client_id, group_id, 'group', created_at FROM client_groups;

-- An open client admitted every active user: the root folder does the same. The reserved row of
-- the built-in admin client gets none; its rule lives in code.
INSERT INTO client_principals (client_id, principal_id, principal_kind, created_at)
SELECT id, '00000000-0000-0000-0000-000000000001', 'folder', created_at
FROM clients
WHERE restricted = FALSE AND id <> '00000000-0000-0000-0000-000000000002';

DROP TABLE client_groups;
ALTER TABLE clients DROP COLUMN restricted;
