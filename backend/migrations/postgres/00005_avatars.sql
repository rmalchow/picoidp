-- Profile: one avatar per user. See openspec/specs/directory and ../README.md (conventions).

-- +goose Up
CREATE TABLE avatars (
  user_id       UUID PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
  content_type  TEXT        NOT NULL,              -- image/png or image/jpeg
  data          BYTEA       NOT NULL,              -- re-encoded by the idp, at most 512×512 pixels
  digest        TEXT        NOT NULL,              -- hex SHA-256 of data: the ETag
  updated_at    TIMESTAMPTZ NOT NULL
);
