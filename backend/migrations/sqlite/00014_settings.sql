-- Settings: one row for the default (the nil UUID) and at most one per client. Its first group of
-- columns is the login theme (openspec/specs/theming); later changes add their own groups. An empty
-- value inherits the default's. Conventions: ../README.md.

-- +goose Up
CREATE TABLE settings (
  id                 TEXT PRIMARY KEY,
  wordmark           TEXT     NOT NULL,
  heading            TEXT     NOT NULL,
  message            TEXT     NOT NULL,
  accent             TEXT     NOT NULL,
  logo               BLOB,
  logo_type          TEXT     NOT NULL,
  logo_digest        TEXT     NOT NULL,
  background         BLOB,
  background_type    TEXT     NOT NULL,
  background_digest  TEXT     NOT NULL,
  updated_at         DATETIME NOT NULL
);
