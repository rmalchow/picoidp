-- The baseline of the 0.8 series: the whole schema as of the last 0.7.x (migrations 00001-00015
-- of 0.3-0.7 folded into one file), carrying version 15 so that a database already at 15 skips it.
-- A database not at 15 is refused before goose runs (internal/db.Migrate); see ../README.md.

-- +goose Up

-- Every folder, user, group and client: the list record (Decision 1). kind 0 folder, 1 user,
-- 2 group, 3 client. Kind-only columns are NULL for the other kinds.
CREATE TABLE directory_objects (
  id               TEXT PRIMARY KEY,
  kind             SMALLINT    NOT NULL,
  parent_id        TEXT,                          -- the folder it sits in; NULL for the root only
  path             TEXT        NOT NULL,          -- "/<root-id>/…/<own-id>/", for every kind
  name             TEXT        NOT NULL,          -- folder name, username, group name, client slug
  name_key         TEXT        NOT NULL,          -- db.Key(name)
  display_name     TEXT,                          -- user's display name, client's name
  display_key      TEXT,
  description      TEXT,                          -- group's description
  description_key  TEXT,
  address          TEXT,                          -- user's email, client's launch URL
  address_key      TEXT,                          -- db.Key(email); NULL for clients
  enabled          INTEGER,                       -- users only, as are the next three
  approved_at      DATETIME,                   -- NULL: awaiting approval
  expires_at       DATETIME,
  email_verified   INTEGER,
  logo             TEXT,                          -- clients only: '', a built-in name, or upload:<digest>
  name_unique      TEXT GENERATED ALWAYS AS (CASE WHEN kind = 0 THEN NULL ELSE name_key END) STORED,
  created_at       DATETIME    NOT NULL,
  updated_at       DATETIME    NOT NULL,
  -- The circular pair: SQLite checks keys on writes, so folders may come later. A folder with
  -- anything in it cannot be deleted, by the database too.
  CONSTRAINT directory_objects_parent_id_fk FOREIGN KEY (parent_id) REFERENCES folders (id)
);
CREATE UNIQUE INDEX directory_objects_parent_kind_name ON directory_objects (parent_id, kind, name_key);
CREATE INDEX directory_objects_kind_name ON directory_objects (kind, name_key, id);
CREATE UNIQUE INDEX directory_objects_path ON directory_objects (path);
CREATE UNIQUE INDEX directory_objects_name_unique ON directory_objects (kind, name_unique);
CREATE UNIQUE INDEX directory_objects_address_key ON directory_objects (address_key);

CREATE TABLE folders (
  id  TEXT PRIMARY KEY,
  CONSTRAINT folders_id_fk FOREIGN KEY (id) REFERENCES directory_objects (id) ON DELETE CASCADE
);

CREATE TABLE users (
  id                 TEXT PRIMARY KEY,
  given_name         TEXT        NOT NULL,
  family_name        TEXT        NOT NULL,
  password_hash      TEXT,                        -- PHC string; NULL: no password set
  code_window_until  DATETIME,
  last_sign_in_at   DATETIME,  -- the last completed sign-in; NULL: never
  locale            TEXT,  -- an offered language tag such as de; NULL: none
  CONSTRAINT users_id_fk FOREIGN KEY (id) REFERENCES directory_objects (id) ON DELETE CASCADE
);

CREATE TABLE user_groups (
  id  TEXT PRIMARY KEY,
  CONSTRAINT user_groups_id_fk FOREIGN KEY (id) REFERENCES directory_objects (id) ON DELETE CASCADE
);

CREATE TABLE memberships (
  id               TEXT PRIMARY KEY,
  group_id         TEXT        NOT NULL,
  member_user_id   TEXT        NOT NULL,
  expires_at       DATETIME,
  note             TEXT        NOT NULL,
  created_at       DATETIME    NOT NULL,
  updated_at       DATETIME    NOT NULL,
  UNIQUE (group_id, member_user_id),
  CONSTRAINT memberships_group_id_fk FOREIGN KEY (group_id) REFERENCES user_groups (id) ON DELETE CASCADE,
  CONSTRAINT memberships_member_user_id_fk FOREIGN KEY (member_user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX memberships_group_created ON memberships (group_id, created_at, id);
CREATE INDEX memberships_user_created ON memberships (member_user_id, created_at, id);
CREATE INDEX memberships_expiry ON memberships (expires_at);

CREATE TABLE audit_events (
  id           TEXT PRIMARY KEY,
  occurred_at  DATETIME    NOT NULL,
  actor_id     TEXT,                                 -- NULL: the system or anonymous; no foreign key
  actor_name   TEXT        NOT NULL,
  action       TEXT        NOT NULL,
  target_id    TEXT,                                 -- NULL: an event without a target; no foreign key
  target_kind  TEXT,
  related_id   TEXT,
  detail       TEXT        NOT NULL,                 -- JSON, never secrets
  client_addr  TEXT                                  -- recorded form of the client address
);
CREATE INDEX audit_events_target  ON audit_events (target_id, occurred_at);
CREATE INDEX audit_events_related ON audit_events (related_id, occurred_at);
CREATE INDEX audit_events_time    ON audit_events (occurred_at);

CREATE TABLE sessions (
  id            TEXT PRIMARY KEY,
  token_hash    TEXT        NOT NULL,                -- hex SHA-256 of the browser token (the cookie value)
  user_id       TEXT        NOT NULL,
  auth_time     DATETIME    NOT NULL,
  amr           TEXT        NOT NULL,
  last_seen_at  DATETIME    NOT NULL,
  expires_at    DATETIME    NOT NULL,                -- auth_time + IDP_SESSION_MAX_AGE
  ip            TEXT        NOT NULL,
  user_agent    TEXT        NOT NULL,
  proved_at     DATETIME,
  factors       TEXT        NOT NULL CHECK (factors <> ''),
  app           TEXT        NOT NULL DEFAULT 'profile', -- 'profile' or the client's object id
  UNIQUE (token_hash, app),
  CONSTRAINT sessions_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX sessions_user   ON sessions (user_id);
CREATE INDEX sessions_expiry ON sessions (expires_at);

CREATE TABLE acl_entries (
  id            TEXT PRIMARY KEY,
  target_id     TEXT        NOT NULL,
  inherit       INTEGER     NOT NULL,                -- recursive: also everything below (folders only)
  principal_id  TEXT        NOT NULL,                -- a user, group or folder
  permission    TEXT        NOT NULL,                -- 'read' … 'admin'
  created_at    DATETIME    NOT NULL,
  updated_at    DATETIME    NOT NULL,
  UNIQUE (target_id, principal_id, permission),
  CONSTRAINT acl_entries_target_id_fk FOREIGN KEY (target_id) REFERENCES directory_objects (id) ON DELETE CASCADE,
  CONSTRAINT acl_entries_principal_id_fk FOREIGN KEY (principal_id) REFERENCES directory_objects (id) ON DELETE CASCADE
);
CREATE INDEX acl_entries_principal ON acl_entries (principal_id);

CREATE TABLE avatars (
  user_id       TEXT PRIMARY KEY,
  content_type  TEXT        NOT NULL,              -- image/png or image/jpeg
  data          BLOB        NOT NULL,              -- re-encoded by the idp, at most 512×512 pixels
  digest        TEXT        NOT NULL,              -- hex SHA-256 of data: the ETag
  updated_at    DATETIME    NOT NULL,
  CONSTRAINT avatars_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);

CREATE TABLE totp_secrets (
  user_id     TEXT PRIMARY KEY,
  secret      TEXT        NOT NULL,                -- kek format, AAD totp:<user-id>
  last_step   BIGINT      NOT NULL,                -- highest accepted 30-second step: the replay guard
  created_at  DATETIME    NOT NULL,
  CONSTRAINT totp_secrets_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);

CREATE TABLE recovery_codes (
  id          TEXT PRIMARY KEY,
  user_id     TEXT        NOT NULL,
  code_hash   TEXT        NOT NULL,                -- hex HMAC-SHA256 under the idp/recovery-code subkey
  created_at  DATETIME    NOT NULL,
  CONSTRAINT recovery_codes_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX recovery_codes_user ON recovery_codes (user_id);

CREATE TABLE passkeys (
  id               TEXT PRIMARY KEY,
  user_id          TEXT        NOT NULL,
  name             TEXT        NOT NULL,
  credential_id    TEXT        NOT NULL,           -- base64url, up to 1023 bytes raw
  credential_key   TEXT        NOT NULL UNIQUE,    -- hex SHA-256 of the raw id
  public_key       BLOB        NOT NULL,           -- COSE key
  sign_count       BIGINT      NOT NULL,
  transports       TEXT        NOT NULL,           -- comma-separated, may be empty
  backup_eligible  INTEGER     NOT NULL,
  backup_state     INTEGER     NOT NULL,
  created_at       DATETIME    NOT NULL,
  last_used_at     DATETIME,                    -- NULL: never used to sign in
  user_verified    INTEGER     NOT NULL DEFAULT 0,
  CONSTRAINT passkeys_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX passkeys_user ON passkeys (user_id);

CREATE TABLE clients (
  id                TEXT PRIMARY KEY,
  confidential      INTEGER     NOT NULL,          -- fixed at creation
  secret_hash       TEXT,                          -- hex SHA-256; NULL for public clients
  redirect_uris     TEXT        NOT NULL,          -- JSON array
  post_logout_uris  TEXT        NOT NULL,          -- JSON array
  grant_types       TEXT        NOT NULL,          -- space-separated
  send_groups       INTEGER     NOT NULL DEFAULT 1,
  groups_format     TEXT        NOT NULL,          -- 'name' | 'path'
  access_token_ttl  INTEGER,                       -- seconds; NULL: default
  online_ttl        INTEGER,
  offline_idle_ttl  INTEGER,
  offline_max_ttl   INTEGER,
  require_second_factor INTEGER     NOT NULL DEFAULT 0,
  second_factor_methods TEXT        NOT NULL DEFAULT '',  -- '' or a list of totp, passkey
  require_user_verification INTEGER     NOT NULL DEFAULT 0,
  refuse_passkey_alone INTEGER     NOT NULL DEFAULT 0,
  refuse_mail_fallback INTEGER     NOT NULL DEFAULT 0,
  ask_every_time    INTEGER     NOT NULL DEFAULT 0,
  implicit_consent  INTEGER     NOT NULL DEFAULT 0,
  require_pkce      INTEGER     NOT NULL DEFAULT 1,
  CONSTRAINT clients_id_fk FOREIGN KEY (id) REFERENCES directory_objects (id) ON DELETE CASCADE
);

CREATE TABLE client_principals (
  client_id     TEXT        NOT NULL,
  principal_id  TEXT        NOT NULL,              -- a user, group or folder
  created_at    DATETIME    NOT NULL,
  PRIMARY KEY (client_id, principal_id),
  CONSTRAINT client_principals_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE,
  CONSTRAINT client_principals_principal_id_fk FOREIGN KEY (principal_id) REFERENCES directory_objects (id) ON DELETE CASCADE
);
CREATE INDEX client_principals_principal ON client_principals (principal_id);
CREATE INDEX client_principals_client_created ON client_principals (client_id, created_at, principal_id);

CREATE TABLE client_logos (
  client_id     TEXT PRIMARY KEY,
  content_type  TEXT        NOT NULL,              -- image/png or image/jpeg
  data          BLOB        NOT NULL,              -- re-encoded by the idp, at most 256×256 pixels
  digest        TEXT        NOT NULL,              -- hex SHA-256 of data: the ETag
  updated_at    DATETIME    NOT NULL,
  CONSTRAINT client_logos_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE
);

CREATE TABLE grants (
  id              TEXT PRIMARY KEY,
  client_id       TEXT        NOT NULL,
  user_id         TEXT        NOT NULL,
  session_id      TEXT        NOT NULL,            -- no FK: the session may end first
  scope           TEXT        NOT NULL,
  nonce           TEXT        NOT NULL,
  redirect_uri    TEXT        NOT NULL,
  code_challenge  TEXT        NOT NULL,
  code_hash       TEXT        NOT NULL UNIQUE,     -- hex SHA-256 of the code
  code_used_at    DATETIME,
  refresh_hash    TEXT,                            -- hex SHA-256 of the current refresh token
  auth_time       DATETIME    NOT NULL,
  amr             TEXT        NOT NULL,
  expires_at      DATETIME    NOT NULL,
  max_expires_at  DATETIME    NOT NULL,
  created_at      DATETIME    NOT NULL,
  updated_at      DATETIME    NOT NULL,
  factors         TEXT        NOT NULL CHECK (factors <> ''),
  CONSTRAINT grants_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE,
  CONSTRAINT grants_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX grants_client  ON grants (client_id);
CREATE INDEX grants_user    ON grants (user_id);
CREATE INDEX grants_session ON grants (session_id);
CREATE INDEX grants_expiry  ON grants (expires_at);

CREATE TABLE signing_keys (
  id            TEXT PRIMARY KEY,                  -- the kid
  window_start  DATETIME    NOT NULL UNIQUE,
  private_key   TEXT        NOT NULL,              -- kek format, purpose idp/signing-key, AAD the kid
  public_jwk    TEXT        NOT NULL,
  created_at    DATETIME    NOT NULL
);

-- The default's settings (id the nil TEXT) and each client's; no foreign key: the default is no
-- object, and a client's row is deleted by DeleteClient.
CREATE TABLE settings (
  id                 TEXT PRIMARY KEY,
  wordmark           TEXT        NOT NULL,         -- '' = inherit
  heading            TEXT        NOT NULL,         -- '' = inherit
  message            TEXT        NOT NULL,         -- '' = inherit; may hold newlines
  accent             TEXT        NOT NULL,         -- '' = inherit, else '#rrggbb', lower case
  logo               BLOB ,                        -- NULL = inherit; re-encoded by the idp, fits 512×128
  logo_type          TEXT        NOT NULL,         -- '' or image/png | image/jpeg
  logo_digest        TEXT        NOT NULL,         -- '' or hex SHA-256 of logo
  background         BLOB ,                        -- NULL = inherit; JPEG, fits 2560×1600
  background_type    TEXT        NOT NULL,
  background_digest  TEXT        NOT NULL,
  updated_at         DATETIME    NOT NULL,
  allow_signup       INTEGER,
  require_approval   INTEGER,
  signup_folder_id   TEXT,                         -- no foreign key: a deleted folder closes sign-up
  theme_locked       TEXT        NOT NULL DEFAULT '',
  font              TEXT        NOT NULL DEFAULT '',  -- '' = inherit, else roboto-condensed | noto-sans
  passkey_first_factor INTEGER,
  second_factor_required INTEGER,
  second_factor_methods TEXT,
  second_factor_user_verification INTEGER,
  mail_fallback     INTEGER,
  admin_second_factor_methods TEXT,
  admin_require_user_verification INTEGER,
  admin_refuse_passkey_alone INTEGER,
  admin_refuse_mail_fallback INTEGER,
  background_preset TEXT        NOT NULL DEFAULT '',  -- '' = inherit
  corners           TEXT        NOT NULL DEFAULT '',  -- '' = inherit
  shadow            TEXT        NOT NULL DEFAULT ''  -- '' = inherit
);

CREATE TABLE pending_signups (
  id             TEXT        PRIMARY KEY,
  token_hash     TEXT        NOT NULL UNIQUE,      -- hex SHA-256 of the emailed token
  username       TEXT        NOT NULL,
  email          TEXT        NOT NULL,
  display_name   TEXT        NOT NULL,
  return_target  TEXT        NOT NULL,             -- "" when none
  created_at     DATETIME    NOT NULL,
  expires_at     DATETIME    NOT NULL
);

CREATE TABLE event_counts (
  hour    DATETIME    NOT NULL,                    -- start of the UTC hour
  metric  TEXT        NOT NULL,                    -- the step, e.g. password
  action  TEXT        NOT NULL,                    -- the outcome, e.g. failure
  count   INTEGER     NOT NULL,
  PRIMARY KEY (hour, metric, action)
);

CREATE TABLE mail_codes (
  id          TEXT        PRIMARY KEY,
  user_id     TEXT        NOT NULL,
  purpose     TEXT        NOT NULL,
  email       TEXT        NOT NULL,
  code_hash   TEXT        NOT NULL,
  stamp       TEXT        NOT NULL,
  wrong       INTEGER     NOT NULL DEFAULT 0,
  created_at  DATETIME    NOT NULL,
  expires_at  DATETIME    NOT NULL,
  CONSTRAINT mail_codes_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX mail_codes_user ON mail_codes (user_id);

-- remember-me: the browser's remembered sign-in (Remember me) and the challenges of its resume.
CREATE TABLE remembered_sign_ins (
  id            TEXT PRIMARY KEY,
  user_id       TEXT        NOT NULL,
  amr           TEXT        NOT NULL,                -- methods of the sign-in that made it, never mail
  factors       TEXT        NOT NULL CHECK (factors <> ''),
  auth_time     DATETIME    NOT NULL,
  proved_at     DATETIME,
  public_key    BLOB        NOT NULL,                -- SPKI of the browser key, P-256
  created_at    DATETIME    NOT NULL,
  last_used_at  DATETIME    NOT NULL,
  expires_at    DATETIME    NOT NULL,                -- made or last resumed + 7 days
  ip            TEXT        NOT NULL,
  user_agent    TEXT        NOT NULL,
  device_hash   TEXT        NOT NULL DEFAULT '',     -- hex HMAC of id ‖ device
  CONSTRAINT remembered_sign_ins_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX remembered_sign_ins_user   ON remembered_sign_ins (user_id, last_used_at);
CREATE INDEX remembered_sign_ins_expiry ON remembered_sign_ins (expires_at);

CREATE TABLE remember_challenges (
  challenge_hash  TEXT PRIMARY KEY,                  -- hex SHA-256 of the 32 random bytes
  remembered_id   TEXT        NOT NULL,
  return_hash     TEXT        NOT NULL,              -- hex SHA-256 of the accepted return target
  created_at      DATETIME    NOT NULL,
  expires_at      DATETIME    NOT NULL,
  CONSTRAINT remember_challenges_remembered_id_fk FOREIGN KEY (remembered_id) REFERENCES remembered_sign_ins (id) ON DELETE CASCADE
);
CREATE INDEX remember_challenges_remembered ON remember_challenges (remembered_id, created_at);
CREATE INDEX remember_challenges_expiry     ON remember_challenges (expires_at);

-- One row per user and client: the effective scopes allowed so far (space-separated, sorted) and
-- when that set last grew.
CREATE TABLE consents (
  user_id     TEXT     NOT NULL,
  client_id   TEXT     NOT NULL,
  scope       TEXT     NOT NULL,
  granted_at  DATETIME NOT NULL,
  PRIMARY KEY (user_id, client_id),
  CONSTRAINT consents_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
  CONSTRAINT consents_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE
);
CREATE INDEX consents_client ON consents (client_id);

-- known-browser: a user's known networks, as keyed hashes of their /24 or /48, never an address.
CREATE TABLE known_networks (
  user_id       TEXT        NOT NULL,
  network_hash  TEXT        NOT NULL,                -- hex HMAC of user id ‖ "net" ‖ prefix
  last_used_at  DATETIME    NOT NULL,
  PRIMARY KEY (user_id, network_hash),
  CONSTRAINT known_networks_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX known_networks_last_used ON known_networks (last_used_at);

-- membership-requests: a user's open request to join a group or to have a membership extended.
CREATE TABLE membership_requests (
  id          TEXT PRIMARY KEY,
  group_id    TEXT        NOT NULL,
  user_id     TEXT        NOT NULL,
  kind        TEXT        NOT NULL,                -- join | extend
  reason      TEXT        NOT NULL,                -- what the requester typed, at most 200 characters
  created_at  DATETIME    NOT NULL,
  UNIQUE (group_id, user_id),
  CONSTRAINT membership_requests_group_id_fk FOREIGN KEY (group_id) REFERENCES user_groups (id) ON DELETE CASCADE,
  CONSTRAINT membership_requests_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX membership_requests_user ON membership_requests (user_id);
CREATE INDEX membership_requests_created ON membership_requests (created_at, id);

-- device-code: one row per device authorization (RFC 8628), its codes only as hashes.
CREATE TABLE device_authorizations (
  id                TEXT PRIMARY KEY,
  client_id         TEXT        NOT NULL,
  device_code_hash  TEXT        NOT NULL UNIQUE,   -- hex SHA-256 of the device code
  user_code_hash    TEXT        NOT NULL UNIQUE,   -- hex SHA-256 of the normalised user code
  browser_hash      TEXT,                          -- hex SHA-256 of __Host-idp_device of the browser that entered it
  scope             TEXT        NOT NULL,
  status            TEXT        NOT NULL,          -- pending | approved | denied
  polled_at         DATETIME,
  created_at        DATETIME    NOT NULL,
  expires_at        DATETIME    NOT NULL,
  CONSTRAINT device_authorizations_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE
);
CREATE INDEX device_authorizations_expiry ON device_authorizations (expires_at);

-- The root folder.
INSERT INTO directory_objects (id, kind, parent_id, path, name, name_key, created_at, updated_at)
VALUES ('00000000-0000-0000-0000-000000000001', 0, NULL,
        '/00000000-0000-0000-0000-000000000001/', '/', '/',
        '2026-01-01 00:00:00+00:00', '2026-01-01 00:00:00+00:00');
INSERT INTO folders (id) VALUES ('00000000-0000-0000-0000-000000000001');

-- The built-in admin client's reserved row, the anchor of the admin app's sign-ins (grants); no
-- directory object: every query leaves its id out.
INSERT INTO directory_objects (id, kind, parent_id, path, name, name_key, display_name, display_key,
                               address, logo, created_at, updated_at)
VALUES ('00000000-0000-0000-0000-000000000002', 3, '00000000-0000-0000-0000-000000000001',
        '/00000000-0000-0000-0000-000000000001/00000000-0000-0000-0000-000000000002/',
        'idp-admin', 'idp-admin', 'Administration', 'administration', '', '',
        '2026-01-01 00:00:00+00:00', '2026-01-01 00:00:00+00:00');
INSERT INTO clients (id, confidential, secret_hash, redirect_uris, post_logout_uris, grant_types,
                     send_groups, groups_format, implicit_consent)
VALUES ('00000000-0000-0000-0000-000000000002', 0, NULL, '[]', '[]', 'authorization_code',
        1, 'name', 1);
