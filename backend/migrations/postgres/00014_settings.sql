-- Settings: one row for the default (the nil UUID) and at most one per client. Its first group of
-- columns is the login theme (openspec/specs/theming); later changes add their own groups. An empty
-- value inherits the default's. Conventions: ../README.md.

-- +goose Up
CREATE TABLE settings (
  id                 UUID PRIMARY KEY,     -- a client's id, or the nil UUID for the default
  wordmark           TEXT        NOT NULL, -- '' = inherit
  heading            TEXT        NOT NULL, -- '' = inherit
  message            TEXT        NOT NULL, -- '' = inherit; may hold newlines
  accent             TEXT        NOT NULL, -- '' = inherit, else '#rrggbb', lower case
  logo               BYTEA,                -- NULL = inherit; re-encoded by the idp, fits 512×128
  logo_type          TEXT        NOT NULL, -- '' or image/png | image/jpeg
  logo_digest        TEXT        NOT NULL, -- '' or hex SHA-256 of logo
  background         BYTEA,                -- NULL = inherit; JPEG, fits 2560×1600
  background_type    TEXT        NOT NULL,
  background_digest  TEXT        NOT NULL,
  updated_at         TIMESTAMPTZ NOT NULL
);
