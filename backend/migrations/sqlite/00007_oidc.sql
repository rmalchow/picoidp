-- OpenID Connect: clients (directory objects), their admitted groups, grants (one per sign-in to a
-- client: its code and current refresh token) and signing keys.
-- See openspec/specs/oidc and ../README.md (conventions).

-- +goose Up
CREATE TABLE clients (
  id                TEXT PRIMARY KEY,
  folder_id         TEXT     NOT NULL REFERENCES folders (id),
  slug              TEXT     NOT NULL UNIQUE,        -- the OIDC client_id
  name              TEXT     NOT NULL,
  confidential      INTEGER  NOT NULL,               -- fixed at creation
  secret_hash       TEXT,                            -- hex SHA-256; NULL for public clients
  restricted        INTEGER  NOT NULL,               -- 0: open; 1: admitted groups only
  redirect_uris     TEXT     NOT NULL,               -- JSON array
  post_logout_uris  TEXT     NOT NULL,               -- JSON array
  grant_types       TEXT     NOT NULL,               -- space-separated
  launch_url        TEXT     NOT NULL,               -- '' for none
  groups_claim      TEXT     NOT NULL,               -- 'client' | 'all'
  groups_format     TEXT     NOT NULL,               -- 'name' | 'path'
  access_token_ttl  INTEGER,                         -- seconds; NULL: default
  online_ttl        INTEGER,
  offline_idle_ttl  INTEGER,
  offline_max_ttl   INTEGER,
  created_at        DATETIME NOT NULL,
  updated_at        DATETIME NOT NULL
);
CREATE INDEX clients_folder ON clients (folder_id);

CREATE TABLE client_groups (
  id          TEXT PRIMARY KEY,
  client_id   TEXT     NOT NULL REFERENCES clients (id) ON DELETE CASCADE,
  group_id    TEXT     NOT NULL REFERENCES user_groups (id) ON DELETE CASCADE,
  created_at  DATETIME NOT NULL,
  UNIQUE (client_id, group_id)
);
CREATE INDEX client_groups_group ON client_groups (group_id);

CREATE TABLE grants (
  id              TEXT PRIMARY KEY,
  client_id       TEXT     NOT NULL REFERENCES clients (id) ON DELETE CASCADE,
  user_id         TEXT     NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  session_id      TEXT     NOT NULL,                 -- no FK: the session may end first
  scope           TEXT     NOT NULL,
  nonce           TEXT     NOT NULL,
  redirect_uri    TEXT     NOT NULL,
  code_challenge  TEXT     NOT NULL,
  code_hash       TEXT     NOT NULL UNIQUE,          -- hex SHA-256 of the code
  code_used_at    DATETIME,
  refresh_hash    TEXT,                              -- hex SHA-256 of the current refresh token
  auth_time       DATETIME NOT NULL,
  amr             TEXT     NOT NULL,
  expires_at      DATETIME NOT NULL,
  max_expires_at  DATETIME NOT NULL,
  created_at      DATETIME NOT NULL,
  updated_at      DATETIME NOT NULL
);
CREATE INDEX grants_client  ON grants (client_id);
CREATE INDEX grants_user    ON grants (user_id);
CREATE INDEX grants_session ON grants (session_id);
CREATE INDEX grants_expiry  ON grants (expires_at);

CREATE TABLE signing_keys (
  id            TEXT PRIMARY KEY,                    -- the kid
  window_start  DATETIME NOT NULL UNIQUE,
  private_key   TEXT     NOT NULL,                   -- kek format, purpose idp/signing-key, AAD the kid
  public_jwk    TEXT     NOT NULL,
  created_at    DATETIME NOT NULL
);
