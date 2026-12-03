-- OpenID Connect: clients (directory objects), their admitted groups, grants (one per sign-in to a
-- client: its code and current refresh token) and signing keys.
-- See openspec/specs/oidc and ../README.md (conventions).

-- +goose Up
CREATE TABLE clients (
  id                CHAR(36) PRIMARY KEY,
  folder_id         CHAR(36)     NOT NULL,
  slug              VARCHAR(64)  NOT NULL UNIQUE,    -- the OIDC client_id
  name              VARCHAR(128) NOT NULL,
  confidential      BOOLEAN      NOT NULL,           -- fixed at creation
  secret_hash       CHAR(64),                        -- hex SHA-256; NULL for public clients
  restricted        BOOLEAN      NOT NULL,           -- false: open; true: admitted groups only
  redirect_uris     TEXT         NOT NULL,           -- JSON array
  post_logout_uris  TEXT         NOT NULL,           -- JSON array
  grant_types       VARCHAR(64)  NOT NULL,           -- space-separated
  launch_url        VARCHAR(512) NOT NULL,           -- '' for none
  groups_claim      VARCHAR(16)  NOT NULL,           -- 'client' | 'all'
  groups_format     VARCHAR(16)  NOT NULL,           -- 'name' | 'path'
  access_token_ttl  INTEGER,                         -- seconds; NULL: default
  online_ttl        INTEGER,
  offline_idle_ttl  INTEGER,
  offline_max_ttl   INTEGER,
  created_at        DATETIME(6)  NOT NULL,
  updated_at        DATETIME(6)  NOT NULL,
  FOREIGN KEY (folder_id) REFERENCES folders (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
CREATE INDEX clients_folder ON clients (folder_id);

CREATE TABLE client_groups (
  id          CHAR(36) PRIMARY KEY,
  client_id   CHAR(36)    NOT NULL,
  group_id    CHAR(36)    NOT NULL,
  created_at  DATETIME(6) NOT NULL,
  UNIQUE (client_id, group_id),
  FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE,
  FOREIGN KEY (group_id) REFERENCES user_groups (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
CREATE INDEX client_groups_group ON client_groups (group_id);

CREATE TABLE grants (
  id              CHAR(36) PRIMARY KEY,
  client_id       CHAR(36)     NOT NULL,
  user_id         CHAR(36)     NOT NULL,
  session_id      CHAR(36)     NOT NULL,             -- no FK: the session may end first
  scope           VARCHAR(255) NOT NULL,
  nonce           VARCHAR(255) NOT NULL,
  redirect_uri    VARCHAR(512) NOT NULL,
  code_challenge  VARCHAR(64)  NOT NULL,
  code_hash       CHAR(64)     NOT NULL UNIQUE,      -- hex SHA-256 of the code
  code_used_at    DATETIME(6),
  refresh_hash    CHAR(64),                          -- hex SHA-256 of the current refresh token
  auth_time       DATETIME(6)  NOT NULL,
  amr             VARCHAR(64)  NOT NULL,
  expires_at      DATETIME(6)  NOT NULL,
  max_expires_at  DATETIME(6)  NOT NULL,
  created_at      DATETIME(6)  NOT NULL,
  updated_at      DATETIME(6)  NOT NULL,
  FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE,
  FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
CREATE INDEX grants_client  ON grants (client_id);
CREATE INDEX grants_user    ON grants (user_id);
CREATE INDEX grants_session ON grants (session_id);
CREATE INDEX grants_expiry  ON grants (expires_at);

CREATE TABLE signing_keys (
  id            CHAR(36) PRIMARY KEY,                -- the kid
  window_start  DATETIME(6) NOT NULL UNIQUE,
  private_key   TEXT        NOT NULL,                -- kek format, purpose idp/signing-key, AAD the kid
  public_jwk    TEXT        NOT NULL,
  created_at    DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
