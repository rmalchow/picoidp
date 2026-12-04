-- Settings: one row for the default (the nil UUID) and at most one per client. Its first group of
-- columns is the login theme (openspec/specs/theming); later changes add their own groups. An empty
-- value inherits the default's. Conventions: ../README.md.

-- +goose Up
CREATE TABLE settings (
  id                 CHAR(36)     PRIMARY KEY,
  wordmark           VARCHAR(40)  NOT NULL,
  heading            VARCHAR(80)  NOT NULL,
  message            VARCHAR(500) NOT NULL,
  accent             VARCHAR(7)   NOT NULL,
  logo               MEDIUMBLOB,             -- BLOB holds only 64 KiB
  logo_type          VARCHAR(16)  NOT NULL,
  logo_digest        VARCHAR(64)  NOT NULL,
  background         MEDIUMBLOB,
  background_type    VARCHAR(16)  NOT NULL,
  background_digest  VARCHAR(64)  NOT NULL,
  updated_at         DATETIME(6)  NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
