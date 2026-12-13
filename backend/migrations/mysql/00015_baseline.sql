-- The baseline of the 0.8 series: the whole schema as of the last 0.7.x (migrations 00001-00015
-- of 0.3-0.7 folded into one file), carrying version 15 so that a database already at 15 skips it.
-- A database not at 15 is refused before goose runs (internal/db.Migrate); see ../README.md.
--
-- MariaDB commits every DDL statement at once, so this file is re-runnable instead of
-- transactional: every table IF NOT EXISTS with its indexes inline, the one key added later
-- FOREIGN KEY IF NOT EXISTS, the rows INSERT … WHERE NOT EXISTS. Column lengths are the Go limits.

-- +goose Up

-- Every folder, user, group and client: the list record (Decision 1). kind 0 folder, 1 user,
-- 2 group, 3 client. Kind-only columns are NULL for the other kinds. The table's collation is
-- binary, so path ranges compare bytes (Decision 2).
CREATE TABLE IF NOT EXISTS directory_objects (
  id               CHAR(36)      NOT NULL PRIMARY KEY,
  kind             SMALLINT      NOT NULL,
  parent_id        CHAR(36),                        -- the folder it sits in; NULL for the root only
  path             VARCHAR(640)  NOT NULL,          -- "/<root-id>/…/<own-id>/", for every kind
  name             VARCHAR(128)  NOT NULL,          -- folder name, username, group name, client slug
  name_key         VARCHAR(128)  NOT NULL,          -- db.Key(name)
  display_name     VARCHAR(128),                    -- user's display name, client's name
  display_key      TEXT,
  description      VARCHAR(1024),                   -- group's description
  description_key  TEXT,
  address          VARCHAR(512),                    -- user's email, client's launch URL
  address_key      VARCHAR(254),                    -- db.Key(email); NULL for clients
  enabled          BOOLEAN,                         -- users only, as are the next three
  approved_at      DATETIME(6),                     -- NULL: awaiting approval
  expires_at       DATETIME(6),
  email_verified   BOOLEAN,
  logo             VARCHAR(80),                     -- clients only: '', a built-in name, or upload:<digest>
  name_unique      VARCHAR(128) AS (CASE WHEN kind = 0 THEN NULL ELSE name_key END) PERSISTENT,
  created_at       DATETIME(6)   NOT NULL,
  updated_at       DATETIME(6)   NOT NULL,
  UNIQUE KEY directory_objects_parent_kind_name (parent_id, kind, name_key),
  KEY directory_objects_kind_name (kind, name_key, id),
  UNIQUE KEY directory_objects_path (path),
  UNIQUE KEY directory_objects_name_unique (kind, name_unique),
  UNIQUE KEY directory_objects_address_key (address_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS folders (
  id  CHAR(36) NOT NULL PRIMARY KEY,
  CONSTRAINT folders_id_fk FOREIGN KEY (id) REFERENCES directory_objects (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;
-- The circular pair: a folder with anything in it cannot be deleted, by the database too.
ALTER TABLE directory_objects ADD CONSTRAINT directory_objects_parent_id_fk
  FOREIGN KEY IF NOT EXISTS (parent_id) REFERENCES folders (id);

CREATE TABLE IF NOT EXISTS users (
  id                 CHAR(36)      NOT NULL PRIMARY KEY,
  given_name         VARCHAR(128)  NOT NULL,
  family_name        VARCHAR(128)  NOT NULL,
  password_hash      VARCHAR(255),                  -- PHC string; NULL: no password set
  code_window_until  DATETIME(6),
  last_sign_in_at   DATETIME(6),  -- the last completed sign-in; NULL: never
  locale            VARCHAR(35),  -- an offered language tag such as de; NULL: none
  CONSTRAINT users_id_fk FOREIGN KEY (id) REFERENCES directory_objects (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS user_groups (
  id  CHAR(36) NOT NULL PRIMARY KEY,
  CONSTRAINT user_groups_id_fk FOREIGN KEY (id) REFERENCES directory_objects (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS memberships (
  id               CHAR(36)      NOT NULL PRIMARY KEY,
  group_id         CHAR(36)      NOT NULL,
  member_user_id   CHAR(36)      NOT NULL,
  expires_at       DATETIME(6),
  note             VARCHAR(1024) NOT NULL,
  created_at       DATETIME(6)   NOT NULL,
  updated_at       DATETIME(6)   NOT NULL,
  UNIQUE (group_id, member_user_id),
  KEY memberships_group_created (group_id, created_at, id),
  KEY memberships_user_created (member_user_id, created_at, id),
  KEY memberships_expiry (expires_at),
  CONSTRAINT memberships_group_id_fk FOREIGN KEY (group_id) REFERENCES user_groups (id) ON DELETE CASCADE,
  CONSTRAINT memberships_member_user_id_fk FOREIGN KEY (member_user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS audit_events (
  id           CHAR(36)     NOT NULL PRIMARY KEY,
  occurred_at  DATETIME(6)  NOT NULL,
  actor_id     CHAR(36),                            -- NULL: the system or anonymous; no foreign key
  actor_name   VARCHAR(128) NOT NULL,
  action       VARCHAR(64)  NOT NULL,
  target_id    CHAR(36),                            -- NULL: an event without a target; no foreign key
  target_kind  VARCHAR(16),
  related_id   CHAR(36),
  detail       TEXT         NOT NULL,               -- JSON, never secrets
  client_addr  VARCHAR(50),                         -- recorded form of the client address
  KEY audit_events_target (target_id, occurred_at),
  KEY audit_events_related (related_id, occurred_at),
  KEY audit_events_time (occurred_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS sessions (
  id            CHAR(36)     NOT NULL PRIMARY KEY,
  token_hash    CHAR(64)     NOT NULL,              -- hex SHA-256 of the browser token (the cookie value)
  user_id       CHAR(36)     NOT NULL,
  auth_time     DATETIME(6)  NOT NULL,
  amr           VARCHAR(64)  NOT NULL,
  last_seen_at  DATETIME(6)  NOT NULL,
  expires_at    DATETIME(6)  NOT NULL,              -- auth_time + IDP_SESSION_MAX_AGE
  ip            VARCHAR(45)  NOT NULL,
  user_agent    VARCHAR(255) NOT NULL,
  proved_at     DATETIME(6),
  factors       VARCHAR(64)  NOT NULL CHECK (factors <> ''),
  app           VARCHAR(36)  NOT NULL DEFAULT 'profile', -- 'profile' or the client's object id
  UNIQUE KEY sessions_browser_app (token_hash, app),
  KEY sessions_user (user_id),
  KEY sessions_expiry (expires_at),
  CONSTRAINT sessions_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS acl_entries (
  id            CHAR(36)    NOT NULL PRIMARY KEY,
  target_id     CHAR(36)    NOT NULL,
  inherit       BOOLEAN     NOT NULL,               -- recursive: also everything below (folders only)
  principal_id  CHAR(36)    NOT NULL,               -- a user, group or folder
  permission    VARCHAR(16) NOT NULL,               -- 'read' … 'admin'
  created_at    DATETIME(6) NOT NULL,
  updated_at    DATETIME(6) NOT NULL,
  UNIQUE (target_id, principal_id, permission),
  KEY acl_entries_principal (principal_id),
  CONSTRAINT acl_entries_target_id_fk FOREIGN KEY (target_id) REFERENCES directory_objects (id) ON DELETE CASCADE,
  CONSTRAINT acl_entries_principal_id_fk FOREIGN KEY (principal_id) REFERENCES directory_objects (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS avatars (
  user_id       CHAR(36)    NOT NULL PRIMARY KEY,
  content_type  VARCHAR(16) NOT NULL,               -- image/png or image/jpeg
  data          MEDIUMBLOB  NOT NULL,               -- re-encoded by the idp, at most 512×512 pixels
  digest        CHAR(64)    NOT NULL,               -- hex SHA-256 of data: the ETag
  updated_at    DATETIME(6) NOT NULL,
  CONSTRAINT avatars_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS totp_secrets (
  user_id     CHAR(36)     NOT NULL PRIMARY KEY,
  secret      VARCHAR(255) NOT NULL,                -- kek format, AAD totp:<user-id>
  last_step   BIGINT       NOT NULL,                -- highest accepted 30-second step: the replay guard
  created_at  DATETIME(6)  NOT NULL,
  CONSTRAINT totp_secrets_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS recovery_codes (
  id          CHAR(36)    NOT NULL PRIMARY KEY,
  user_id     CHAR(36)    NOT NULL,
  code_hash   CHAR(64)    NOT NULL,                 -- hex HMAC-SHA256 under the idp/recovery-code subkey
  created_at  DATETIME(6) NOT NULL,
  KEY recovery_codes_user (user_id),
  CONSTRAINT recovery_codes_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS passkeys (
  id               CHAR(36)     NOT NULL PRIMARY KEY,
  user_id          CHAR(36)     NOT NULL,
  name             VARCHAR(255) NOT NULL,
  credential_id    TEXT         NOT NULL,           -- base64url, up to 1023 bytes raw
  credential_key   CHAR(64)     NOT NULL UNIQUE,    -- hex SHA-256 of the raw id
  public_key       BLOB         NOT NULL,           -- COSE key
  sign_count       BIGINT       NOT NULL,
  transports       VARCHAR(255) NOT NULL,           -- comma-separated, may be empty
  backup_eligible  BOOLEAN      NOT NULL,
  backup_state     BOOLEAN      NOT NULL,
  created_at       DATETIME(6)  NOT NULL,
  last_used_at     DATETIME(6),                     -- NULL: never used to sign in
  user_verified    BOOLEAN      NOT NULL DEFAULT 0,
  KEY passkeys_user (user_id),
  CONSTRAINT passkeys_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS clients (
  id                CHAR(36)    NOT NULL PRIMARY KEY,
  confidential      BOOLEAN     NOT NULL,           -- fixed at creation
  secret_hash       CHAR(64),                       -- hex SHA-256; NULL for public clients
  redirect_uris     TEXT        NOT NULL,           -- JSON array
  post_logout_uris  TEXT        NOT NULL,           -- JSON array
  grant_types       VARCHAR(128) NOT NULL,           -- space-separated
  send_groups       BOOLEAN     NOT NULL DEFAULT true,
  groups_format     VARCHAR(16) NOT NULL,           -- 'name' | 'path'
  access_token_ttl  INT,                            -- seconds; NULL: default
  online_ttl        INT,
  offline_idle_ttl  INT,
  offline_max_ttl   INT,
  require_second_factor BOOLEAN     NOT NULL DEFAULT FALSE,
  second_factor_methods VARCHAR(32) NOT NULL DEFAULT '',  -- '' or a list of totp, passkey
  require_user_verification BOOLEAN     NOT NULL DEFAULT FALSE,
  refuse_passkey_alone BOOLEAN     NOT NULL DEFAULT FALSE,
  refuse_mail_fallback BOOLEAN     NOT NULL DEFAULT FALSE,
  ask_every_time    BOOLEAN     NOT NULL DEFAULT FALSE,
  implicit_consent  BOOLEAN     NOT NULL DEFAULT FALSE,
  require_pkce      BOOLEAN     NOT NULL DEFAULT TRUE,
  CONSTRAINT clients_id_fk FOREIGN KEY (id) REFERENCES directory_objects (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS client_principals (
  client_id     CHAR(36)    NOT NULL,
  principal_id  CHAR(36)    NOT NULL,               -- a user, group or folder
  created_at    DATETIME(6) NOT NULL,
  PRIMARY KEY (client_id, principal_id),
  KEY client_principals_principal (principal_id),
  KEY client_principals_client_created (client_id, created_at, principal_id),
  CONSTRAINT client_principals_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE,
  CONSTRAINT client_principals_principal_id_fk FOREIGN KEY (principal_id) REFERENCES directory_objects (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS client_logos (
  client_id     CHAR(36)    NOT NULL PRIMARY KEY,
  content_type  VARCHAR(16) NOT NULL,               -- image/png or image/jpeg
  data          MEDIUMBLOB  NOT NULL,               -- re-encoded by the idp, at most 256×256 pixels
  digest        CHAR(64)    NOT NULL,               -- hex SHA-256 of data: the ETag
  updated_at    DATETIME(6) NOT NULL,
  CONSTRAINT client_logos_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS grants (
  id              CHAR(36)     NOT NULL PRIMARY KEY,
  client_id       CHAR(36)     NOT NULL,
  user_id         CHAR(36)     NOT NULL,
  session_id      CHAR(36)     NOT NULL,            -- no FK: the session may end first
  scope           VARCHAR(255) NOT NULL,
  nonce           VARCHAR(255) NOT NULL,
  redirect_uri    VARCHAR(512) NOT NULL,
  code_challenge  VARCHAR(64)  NOT NULL,
  code_hash       CHAR(64)     NOT NULL UNIQUE,     -- hex SHA-256 of the code
  code_used_at    DATETIME(6),
  refresh_hash    CHAR(64),                         -- hex SHA-256 of the current refresh token
  auth_time       DATETIME(6)  NOT NULL,
  amr             VARCHAR(64)  NOT NULL,
  expires_at      DATETIME(6)  NOT NULL,
  max_expires_at  DATETIME(6)  NOT NULL,
  created_at      DATETIME(6)  NOT NULL,
  updated_at      DATETIME(6)  NOT NULL,
  factors         VARCHAR(64)  NOT NULL CHECK (factors <> ''),
  KEY grants_client (client_id),
  KEY grants_user (user_id),
  KEY grants_session (session_id),
  KEY grants_expiry (expires_at),
  CONSTRAINT grants_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE,
  CONSTRAINT grants_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS signing_keys (
  id            CHAR(36)    NOT NULL PRIMARY KEY,   -- the kid
  window_start  DATETIME(6) NOT NULL UNIQUE,
  private_key   TEXT        NOT NULL,               -- kek format, purpose idp/signing-key, AAD the kid
  public_jwk    TEXT        NOT NULL,
  created_at    DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

-- The default's settings (id the nil UUID) and each client's; no foreign key: the default is no
-- object, and a client's row is deleted by DeleteClient.
CREATE TABLE IF NOT EXISTS settings (
  id                 CHAR(36)     NOT NULL PRIMARY KEY,
  wordmark           VARCHAR(40)  NOT NULL,         -- '' = inherit
  heading            VARCHAR(80)  NOT NULL,         -- '' = inherit
  message            VARCHAR(500) NOT NULL,         -- '' = inherit; may hold newlines
  accent             VARCHAR(7)   NOT NULL,         -- '' = inherit, else '#rrggbb', lower case
  logo               MEDIUMBLOB,                    -- NULL = inherit; re-encoded by the idp, fits 512×128
  logo_type          VARCHAR(16)  NOT NULL,         -- '' or image/png | image/jpeg
  logo_digest        VARCHAR(64)  NOT NULL,         -- '' or hex SHA-256 of logo
  background         MEDIUMBLOB,                    -- NULL = inherit; JPEG, fits 2560×1600
  background_type    VARCHAR(16)  NOT NULL,
  background_digest  VARCHAR(64)  NOT NULL,
  updated_at         DATETIME(6)  NOT NULL,
  allow_signup       BOOLEAN,
  require_approval   BOOLEAN,
  signup_folder_id   CHAR(36),                      -- no foreign key: a deleted folder closes sign-up
  theme_locked       VARCHAR(80)  NOT NULL DEFAULT '',
  font              VARCHAR(16) NOT NULL DEFAULT '',  -- '' = inherit, else roboto-condensed | noto-sans
  passkey_first_factor BOOLEAN,
  second_factor_required BOOLEAN,
  second_factor_methods VARCHAR(32),
  second_factor_user_verification BOOLEAN,
  mail_fallback     BOOLEAN,
  admin_second_factor_methods VARCHAR(32),
  admin_require_user_verification BOOLEAN,
  admin_refuse_passkey_alone BOOLEAN,
  admin_refuse_mail_fallback BOOLEAN,
  background_preset VARCHAR(16) NOT NULL DEFAULT '',  -- '' = inherit
  corners           VARCHAR(16) NOT NULL DEFAULT '',  -- '' = inherit
  shadow            VARCHAR(16) NOT NULL DEFAULT ''  -- '' = inherit
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS pending_signups (
  id             CHAR(36)      NOT NULL PRIMARY KEY,
  token_hash     CHAR(64)      NOT NULL UNIQUE,     -- hex SHA-256 of the emailed token
  username       VARCHAR(64)   NOT NULL,
  email          VARCHAR(254)  NOT NULL,
  display_name   VARCHAR(128)  NOT NULL,
  return_target  VARCHAR(2048) NOT NULL,            -- "" when none
  created_at     DATETIME(6)   NOT NULL,
  expires_at     DATETIME(6)   NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS event_counts (
  hour    DATETIME(6) NOT NULL,                     -- start of the UTC hour
  metric  VARCHAR(32) NOT NULL,                     -- the step, e.g. password
  action  VARCHAR(16) NOT NULL,                     -- the outcome, e.g. failure
  count   BIGINT      NOT NULL,
  PRIMARY KEY (hour, metric, action)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS mail_codes (
  id          CHAR(36)     NOT NULL PRIMARY KEY,
  user_id     CHAR(36)     NOT NULL,
  purpose     VARCHAR(16)  NOT NULL,
  email       VARCHAR(254) NOT NULL,
  code_hash   CHAR(64)     NOT NULL,
  stamp       CHAR(64)     NOT NULL,
  wrong       INT          NOT NULL DEFAULT 0,
  created_at  DATETIME(6)  NOT NULL,
  expires_at  DATETIME(6)  NOT NULL,
  KEY mail_codes_user (user_id),
  CONSTRAINT mail_codes_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

-- remember-me: the browser's remembered sign-in (Remember me) and the challenges of its resume.
CREATE TABLE IF NOT EXISTS remembered_sign_ins (
  id            CHAR(36)     NOT NULL PRIMARY KEY,
  user_id       CHAR(36)     NOT NULL,
  amr           VARCHAR(64)  NOT NULL,              -- methods of the sign-in that made it, never mail
  factors       VARCHAR(64)  NOT NULL CHECK (factors <> ''),
  auth_time     DATETIME(6)  NOT NULL,
  proved_at     DATETIME(6),
  public_key    BLOB         NOT NULL,              -- SPKI of the browser key, P-256
  created_at    DATETIME(6)  NOT NULL,
  last_used_at  DATETIME(6)  NOT NULL,
  expires_at    DATETIME(6)  NOT NULL,              -- made or last resumed + 7 days
  ip            VARCHAR(45)  NOT NULL,
  user_agent    VARCHAR(255) NOT NULL,
  device_hash   CHAR(64)     NOT NULL,              -- hex HMAC of id ‖ device
  KEY remembered_sign_ins_user (user_id, last_used_at),
  KEY remembered_sign_ins_expiry (expires_at),
  CONSTRAINT remembered_sign_ins_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

CREATE TABLE IF NOT EXISTS remember_challenges (
  challenge_hash  CHAR(64)     NOT NULL PRIMARY KEY, -- hex SHA-256 of the 32 random bytes
  remembered_id   CHAR(36)     NOT NULL,
  return_hash     CHAR(64)     NOT NULL,             -- hex SHA-256 of the accepted return target
  created_at      DATETIME(6)  NOT NULL,
  expires_at      DATETIME(6)  NOT NULL,
  KEY remember_challenges_remembered (remembered_id, created_at),
  KEY remember_challenges_expiry (expires_at),
  CONSTRAINT remember_challenges_remembered_id_fk FOREIGN KEY (remembered_id) REFERENCES remembered_sign_ins (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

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

-- known-browser: a user's known networks, as keyed hashes of their /24 or /48, never an address.
CREATE TABLE IF NOT EXISTS known_networks (
  user_id       CHAR(36)     NOT NULL,
  network_hash  CHAR(64)     NOT NULL,              -- hex HMAC of user id ‖ "net" ‖ prefix
  last_used_at  DATETIME(6)  NOT NULL,
  PRIMARY KEY (user_id, network_hash),
  KEY known_networks_last_used (last_used_at),
  CONSTRAINT known_networks_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

-- membership-requests: a user's open request to join a group or to have a membership extended.
CREATE TABLE IF NOT EXISTS membership_requests (
  id          CHAR(36)     NOT NULL PRIMARY KEY,
  group_id    CHAR(36)     NOT NULL,
  user_id     CHAR(36)     NOT NULL,
  kind        VARCHAR(8)   NOT NULL,              -- join | extend
  reason      VARCHAR(200) NOT NULL,              -- what the requester typed, at most 200 characters
  created_at  DATETIME(6)  NOT NULL,
  UNIQUE (group_id, user_id),
  KEY membership_requests_user (user_id),
  KEY membership_requests_created (created_at, id),
  CONSTRAINT membership_requests_group_id_fk FOREIGN KEY (group_id) REFERENCES user_groups (id) ON DELETE CASCADE,
  CONSTRAINT membership_requests_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

-- device-code: one row per device authorization (RFC 8628), its codes only as hashes.
CREATE TABLE IF NOT EXISTS device_authorizations (
  id                CHAR(36)     NOT NULL PRIMARY KEY,
  client_id         CHAR(36)     NOT NULL,
  device_code_hash  CHAR(64)     NOT NULL UNIQUE,  -- hex SHA-256 of the device code
  user_code_hash    CHAR(64)     NOT NULL UNIQUE,  -- hex SHA-256 of the normalised user code
  browser_hash      CHAR(64),                      -- hex SHA-256 of __Host-idp_device of the browser that entered it
  scope             VARCHAR(255) NOT NULL,
  status            VARCHAR(16)  NOT NULL,         -- pending | approved | denied
  polled_at         DATETIME(6),
  created_at        DATETIME(6)  NOT NULL,
  expires_at        DATETIME(6)  NOT NULL,
  KEY device_authorizations_expiry (expires_at),
  CONSTRAINT device_authorizations_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

-- The root folder.
INSERT INTO directory_objects (id, kind, parent_id, path, name, name_key, created_at, updated_at)
SELECT '00000000-0000-0000-0000-000000000001', 0, NULL,
       '/00000000-0000-0000-0000-000000000001/', '/', '/',
       '2026-01-01 00:00:00', '2026-01-01 00:00:00'
FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM directory_objects WHERE id = '00000000-0000-0000-0000-000000000001');
INSERT INTO folders (id)
SELECT '00000000-0000-0000-0000-000000000001'
FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM folders WHERE id = '00000000-0000-0000-0000-000000000001');

-- The built-in admin client's reserved row, the anchor of the admin app's sign-ins (grants); no
-- directory object: every query leaves its id out.
INSERT INTO directory_objects (id, kind, parent_id, path, name, name_key, display_name, display_key,
                               address, logo, created_at, updated_at)
SELECT '00000000-0000-0000-0000-000000000002', 3, '00000000-0000-0000-0000-000000000001',
       '/00000000-0000-0000-0000-000000000001/00000000-0000-0000-0000-000000000002/',
       'idp-admin', 'idp-admin', 'Administration', 'administration', '', '',
       '2026-01-01 00:00:00', '2026-01-01 00:00:00'
FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM directory_objects WHERE id = '00000000-0000-0000-0000-000000000002');
INSERT INTO clients (id, confidential, secret_hash, redirect_uris, post_logout_uris, grant_types,
                     send_groups, groups_format, implicit_consent)
SELECT '00000000-0000-0000-0000-000000000002', 0, NULL, '[]', '[]', 'authorization_code', 1, 'name', 1
FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM clients WHERE id = '00000000-0000-0000-0000-000000000002');
