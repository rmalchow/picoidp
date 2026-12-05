-- Client logos (openspec/specs/directory "Client logo"; client-logos design.md Decision 1).
-- clients.logo: '' (none), a built-in logo's name, or 'upload:' + the hex SHA-256 of the uploaded
-- image kept in client_logos (shaped as avatars; one row per client, deleted with it).

-- +goose Up
ALTER TABLE clients ADD COLUMN logo TEXT NOT NULL DEFAULT '';
CREATE TABLE client_logos (
  client_id     UUID PRIMARY KEY REFERENCES clients (id) ON DELETE CASCADE,
  content_type  TEXT        NOT NULL,              -- image/png or image/jpeg
  data          BYTEA       NOT NULL,              -- re-encoded by the idp, at most 256×256 pixels
  digest        TEXT        NOT NULL,              -- hex SHA-256 of data: the ETag
  updated_at    TIMESTAMPTZ NOT NULL
);
