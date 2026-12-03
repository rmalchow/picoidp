-- OpenID Connect: clients (directory objects), their admitted groups, grants (one per sign-in to a
-- client: its code and current refresh token) and signing keys.
-- See openspec/specs/oidc and ../README.md (conventions).

-- +goose Up
CREATE TABLE clients (
  id                UUID PRIMARY KEY,
  folder_id         UUID        NOT NULL REFERENCES folders (id),
  slug              TEXT        NOT NULL UNIQUE,     -- the OIDC client_id
  name              TEXT        NOT NULL,
  confidential      BOOLEAN     NOT NULL,            -- fixed at creation
  secret_hash       TEXT,                            -- hex SHA-256; NULL for public clients
  restricted        BOOLEAN     NOT NULL,            -- false: open; true: admitted groups only
  redirect_uris     TEXT        NOT NULL,            -- JSON array
  post_logout_uris  TEXT        NOT NULL,            -- JSON array
  grant_types       TEXT        NOT NULL,            -- space-separated
  launch_url        TEXT        NOT NULL,            -- '' for none
  groups_claim      TEXT        NOT NULL,            -- 'client' | 'all'
  groups_format     TEXT        NOT NULL,            -- 'name' | 'path'
  access_token_ttl  INTEGER,                         -- seconds; NULL: default
  online_ttl        INTEGER,
  offline_idle_ttl  INTEGER,
  offline_max_ttl   INTEGER,
  created_at        TIMESTAMPTZ NOT NULL,
  updated_at        TIMESTAMPTZ NOT NULL
);
CREATE INDEX clients_folder ON clients (folder_id);

CREATE TABLE client_groups (
  id          UUID PRIMARY KEY,
  client_id   UUID        NOT NULL REFERENCES clients (id) ON DELETE CASCADE,
  group_id    UUID        NOT NULL REFERENCES user_groups (id) ON DELETE CASCADE,
  created_at  TIMESTAMPTZ NOT NULL,
  UNIQUE (client_id, group_id)
);
CREATE INDEX client_groups_group ON client_groups (group_id);

CREATE TABLE grants (
  id              UUID PRIMARY KEY,
  client_id       UUID        NOT NULL REFERENCES clients (id) ON DELETE CASCADE,
  user_id         UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  session_id      UUID        NOT NULL,              -- no FK: the session may end first
  scope           TEXT        NOT NULL,
  nonce           TEXT        NOT NULL,
  redirect_uri    TEXT        NOT NULL,
  code_challenge  TEXT        NOT NULL,
  code_hash       TEXT        NOT NULL UNIQUE,       -- hex SHA-256 of the code
  code_used_at    TIMESTAMPTZ,
  refresh_hash    TEXT,                              -- hex SHA-256 of the current refresh token
  auth_time       TIMESTAMPTZ NOT NULL,
  amr             TEXT        NOT NULL,
  expires_at      TIMESTAMPTZ NOT NULL,
  max_expires_at  TIMESTAMPTZ NOT NULL,
  created_at      TIMESTAMPTZ NOT NULL,
  updated_at      TIMESTAMPTZ NOT NULL
);
CREATE INDEX grants_client  ON grants (client_id);
CREATE INDEX grants_user    ON grants (user_id);
CREATE INDEX grants_session ON grants (session_id);
CREATE INDEX grants_expiry  ON grants (expires_at);

CREATE TABLE signing_keys (
  id            UUID PRIMARY KEY,                    -- the kid
  window_start  TIMESTAMPTZ NOT NULL UNIQUE,
  private_key   TEXT        NOT NULL,                -- kek format, purpose idp/signing-key, AAD the kid
  public_jwk    TEXT        NOT NULL,
  created_at    TIMESTAMPTZ NOT NULL
);
