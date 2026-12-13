-- The baseline of the 0.8 series: the whole schema as of the last 0.7.x (migrations 00001-00015
-- of 0.3-0.7 folded into one file), carrying version 15 so that a database already at 15 skips it.
-- A database not at 15 is refused before goose runs (internal/db.Migrate); see ../README.md.

-- +goose Up

-- Every folder, user, group and client: the list record (Decision 1). kind 0 folder, 1 user,
-- 2 group, 3 client. Kind-only columns are NULL for the other kinds.
CREATE TABLE directory_objects (
  id               UUID PRIMARY KEY,
  kind             SMALLINT    NOT NULL,
  parent_id        UUID,                          -- the folder it sits in; NULL for the root only
  path             TEXT COLLATE "C" NOT NULL,     -- "/<root-id>/…/<own-id>/", for every kind
  name             TEXT        NOT NULL,          -- folder name, username, group name, client slug
  name_key         TEXT        NOT NULL,          -- db.Key(name)
  display_name     TEXT,                          -- user's display name, client's name
  display_key      TEXT,
  description      TEXT,                          -- group's description
  description_key  TEXT,
  address          TEXT,                          -- user's email, client's launch URL
  address_key      TEXT,                          -- db.Key(email); NULL for clients
  enabled          BOOLEAN,                       -- users only, as are the next three
  approved_at      TIMESTAMPTZ,                   -- NULL: awaiting approval
  expires_at       TIMESTAMPTZ,
  email_verified   BOOLEAN,
  logo             TEXT,                          -- clients only: '', a built-in name, or upload:<digest>
  name_unique      TEXT GENERATED ALWAYS AS (CASE WHEN kind = 0 THEN NULL ELSE name_key END) STORED,
  created_at       TIMESTAMPTZ NOT NULL,
  updated_at       TIMESTAMPTZ NOT NULL
);
CREATE UNIQUE INDEX directory_objects_parent_kind_name ON directory_objects (parent_id, kind, name_key);
CREATE INDEX directory_objects_kind_name ON directory_objects (kind, name_key, id);
CREATE UNIQUE INDEX directory_objects_path ON directory_objects (path);
CREATE UNIQUE INDEX directory_objects_name_unique ON directory_objects (kind, name_unique);
CREATE UNIQUE INDEX directory_objects_address_key ON directory_objects (address_key);

CREATE TABLE folders (
  id  UUID PRIMARY KEY,
  CONSTRAINT folders_id_fk FOREIGN KEY (id) REFERENCES directory_objects (id) ON DELETE CASCADE
);
-- The circular pair: a folder with anything in it cannot be deleted, by the database too.
ALTER TABLE directory_objects ADD CONSTRAINT directory_objects_parent_id_fk
  FOREIGN KEY (parent_id) REFERENCES folders (id);

CREATE TABLE users (
  id                 UUID PRIMARY KEY,
  given_name         TEXT        NOT NULL,
  family_name        TEXT        NOT NULL,
  password_hash      TEXT,                        -- PHC string; NULL: no password set
  code_window_until  TIMESTAMPTZ,
  last_sign_in_at   TIMESTAMPTZ,  -- the last completed sign-in; NULL: never
  locale            TEXT,  -- an offered language tag such as de; NULL: none
  CONSTRAINT users_id_fk FOREIGN KEY (id) REFERENCES directory_objects (id) ON DELETE CASCADE
);

CREATE TABLE user_groups (
  id  UUID PRIMARY KEY,
  CONSTRAINT user_groups_id_fk FOREIGN KEY (id) REFERENCES directory_objects (id) ON DELETE CASCADE
);

CREATE TABLE memberships (
  id               UUID PRIMARY KEY,
  group_id         UUID        NOT NULL,
  member_user_id   UUID        NOT NULL,
  expires_at       TIMESTAMPTZ,
  note             TEXT        NOT NULL,
  created_at       TIMESTAMPTZ NOT NULL,
  updated_at       TIMESTAMPTZ NOT NULL,
  UNIQUE (group_id, member_user_id),
  CONSTRAINT memberships_group_id_fk FOREIGN KEY (group_id) REFERENCES user_groups (id) ON DELETE CASCADE,
  CONSTRAINT memberships_member_user_id_fk FOREIGN KEY (member_user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX memberships_group_created ON memberships (group_id, created_at, id);
CREATE INDEX memberships_user_created ON memberships (member_user_id, created_at, id);
CREATE INDEX memberships_expiry ON memberships (expires_at);

CREATE TABLE audit_events (
  id           UUID PRIMARY KEY,
  occurred_at  TIMESTAMPTZ NOT NULL,
  actor_id     UUID,                                 -- NULL: the system or anonymous; no foreign key
  actor_name   TEXT        NOT NULL,
  action       TEXT        NOT NULL,
  target_id    UUID,                                 -- NULL: an event without a target; no foreign key
  target_kind  TEXT,
  related_id   UUID,
  detail       TEXT        NOT NULL,                 -- JSON, never secrets
  client_addr  TEXT                                  -- recorded form of the client address
);
CREATE INDEX audit_events_target  ON audit_events (target_id, occurred_at);
CREATE INDEX audit_events_related ON audit_events (related_id, occurred_at);
CREATE INDEX audit_events_time    ON audit_events (occurred_at);

CREATE TABLE sessions (
  id            UUID PRIMARY KEY,
  token_hash    TEXT        NOT NULL,                -- hex SHA-256 of the browser token (the cookie value)
  user_id       UUID        NOT NULL,
  auth_time     TIMESTAMPTZ NOT NULL,
  amr           TEXT        NOT NULL,
  last_seen_at  TIMESTAMPTZ NOT NULL,
  expires_at    TIMESTAMPTZ NOT NULL,                -- auth_time + IDP_SESSION_MAX_AGE
  ip            TEXT        NOT NULL,
  user_agent    TEXT        NOT NULL,
  proved_at     TIMESTAMPTZ,
  factors       TEXT        NOT NULL CHECK (factors <> ''),
  app           TEXT        NOT NULL DEFAULT 'profile', -- 'profile' or the client's object id
  CONSTRAINT sessions_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX sessions_browser_app ON sessions (token_hash, app);
CREATE INDEX sessions_user   ON sessions (user_id);
CREATE INDEX sessions_expiry ON sessions (expires_at);

CREATE TABLE acl_entries (
  id            UUID PRIMARY KEY,
  target_id     UUID        NOT NULL,
  inherit       BOOLEAN     NOT NULL,                -- recursive: also everything below (folders only)
  principal_id  UUID        NOT NULL,                -- a user, group or folder
  permission    TEXT        NOT NULL,                -- 'read' … 'admin'
  created_at    TIMESTAMPTZ NOT NULL,
  updated_at    TIMESTAMPTZ NOT NULL,
  UNIQUE (target_id, principal_id, permission),
  CONSTRAINT acl_entries_target_id_fk FOREIGN KEY (target_id) REFERENCES directory_objects (id) ON DELETE CASCADE,
  CONSTRAINT acl_entries_principal_id_fk FOREIGN KEY (principal_id) REFERENCES directory_objects (id) ON DELETE CASCADE
);
CREATE INDEX acl_entries_principal ON acl_entries (principal_id);

CREATE TABLE avatars (
  user_id       UUID PRIMARY KEY,
  content_type  TEXT        NOT NULL,              -- image/png or image/jpeg
  data          BYTEA       NOT NULL,              -- re-encoded by the idp, at most 512×512 pixels
  digest        TEXT        NOT NULL,              -- hex SHA-256 of data: the ETag
  updated_at    TIMESTAMPTZ NOT NULL,
  CONSTRAINT avatars_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);

CREATE TABLE totp_secrets (
  user_id     UUID PRIMARY KEY,
  secret      TEXT        NOT NULL,                -- kek format, AAD totp:<user-id>
  last_step   BIGINT      NOT NULL,                -- highest accepted 30-second step: the replay guard
  created_at  TIMESTAMPTZ NOT NULL,
  CONSTRAINT totp_secrets_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);

CREATE TABLE recovery_codes (
  id          UUID PRIMARY KEY,
  user_id     UUID        NOT NULL,
  code_hash   TEXT        NOT NULL,                -- hex HMAC-SHA256 under the idp/recovery-code subkey
  created_at  TIMESTAMPTZ NOT NULL,
  CONSTRAINT recovery_codes_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX recovery_codes_user ON recovery_codes (user_id);

CREATE TABLE passkeys (
  id               UUID PRIMARY KEY,
  user_id          UUID        NOT NULL,
  name             TEXT        NOT NULL,
  credential_id    TEXT        NOT NULL,           -- base64url, up to 1023 bytes raw
  credential_key   TEXT        NOT NULL UNIQUE,    -- hex SHA-256 of the raw id
  public_key       BYTEA       NOT NULL,           -- COSE key
  sign_count       BIGINT      NOT NULL,
  transports       TEXT        NOT NULL,           -- comma-separated, may be empty
  backup_eligible  BOOLEAN     NOT NULL,
  backup_state     BOOLEAN     NOT NULL,
  created_at       TIMESTAMPTZ NOT NULL,
  last_used_at     TIMESTAMPTZ,                    -- NULL: never used to sign in
  user_verified    BOOLEAN     NOT NULL DEFAULT false,
  CONSTRAINT passkeys_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX passkeys_user ON passkeys (user_id);

CREATE TABLE clients (
  id                UUID PRIMARY KEY,
  confidential      BOOLEAN     NOT NULL,          -- fixed at creation
  secret_hash       TEXT,                          -- hex SHA-256; NULL for public clients
  redirect_uris     TEXT        NOT NULL,          -- JSON array
  post_logout_uris  TEXT        NOT NULL,          -- JSON array
  grant_types       TEXT        NOT NULL,          -- space-separated
  send_groups       BOOLEAN     NOT NULL DEFAULT true,
  groups_format     TEXT        NOT NULL,          -- 'name' | 'path'
  access_token_ttl  INTEGER,                       -- seconds; NULL: default
  online_ttl        INTEGER,
  offline_idle_ttl  INTEGER,
  offline_max_ttl   INTEGER,
  require_second_factor BOOLEAN     NOT NULL DEFAULT FALSE,
  second_factor_methods TEXT        NOT NULL DEFAULT '',  -- '' or a list of totp, passkey
  require_user_verification BOOLEAN     NOT NULL DEFAULT FALSE,
  refuse_passkey_alone BOOLEAN     NOT NULL DEFAULT FALSE,
  refuse_mail_fallback BOOLEAN     NOT NULL DEFAULT FALSE,
  ask_every_time    BOOLEAN     NOT NULL DEFAULT FALSE,
  implicit_consent  BOOLEAN     NOT NULL DEFAULT FALSE,
  require_pkce      BOOLEAN     NOT NULL DEFAULT TRUE,
  CONSTRAINT clients_id_fk FOREIGN KEY (id) REFERENCES directory_objects (id) ON DELETE CASCADE
);

CREATE TABLE client_principals (
  client_id     UUID        NOT NULL,
  principal_id  UUID        NOT NULL,              -- a user, group or folder
  created_at    TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (client_id, principal_id),
  CONSTRAINT client_principals_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE,
  CONSTRAINT client_principals_principal_id_fk FOREIGN KEY (principal_id) REFERENCES directory_objects (id) ON DELETE CASCADE
);
CREATE INDEX client_principals_principal ON client_principals (principal_id);
CREATE INDEX client_principals_client_created ON client_principals (client_id, created_at, principal_id);

CREATE TABLE client_logos (
  client_id     UUID PRIMARY KEY,
  content_type  TEXT        NOT NULL,              -- image/png or image/jpeg
  data          BYTEA       NOT NULL,              -- re-encoded by the idp, at most 256×256 pixels
  digest        TEXT        NOT NULL,              -- hex SHA-256 of data: the ETag
  updated_at    TIMESTAMPTZ NOT NULL,
  CONSTRAINT client_logos_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE
);

CREATE TABLE grants (
  id              UUID PRIMARY KEY,
  client_id       UUID        NOT NULL,
  user_id         UUID        NOT NULL,
  session_id      UUID        NOT NULL,            -- no FK: the session may end first
  scope           TEXT        NOT NULL,
  nonce           TEXT        NOT NULL,
  redirect_uri    TEXT        NOT NULL,
  code_challenge  TEXT        NOT NULL,
  code_hash       TEXT        NOT NULL UNIQUE,     -- hex SHA-256 of the code
  code_used_at    TIMESTAMPTZ,
  refresh_hash    TEXT,                            -- hex SHA-256 of the current refresh token
  auth_time       TIMESTAMPTZ NOT NULL,
  amr             TEXT        NOT NULL,
  expires_at      TIMESTAMPTZ NOT NULL,
  max_expires_at  TIMESTAMPTZ NOT NULL,
  created_at      TIMESTAMPTZ NOT NULL,
  updated_at      TIMESTAMPTZ NOT NULL,
  factors         TEXT        NOT NULL CHECK (factors <> ''),
  CONSTRAINT grants_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE,
  CONSTRAINT grants_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX grants_client  ON grants (client_id);
CREATE INDEX grants_user    ON grants (user_id);
CREATE INDEX grants_session ON grants (session_id);
CREATE INDEX grants_expiry  ON grants (expires_at);

CREATE TABLE signing_keys (
  id            UUID PRIMARY KEY,                  -- the kid
  window_start  TIMESTAMPTZ NOT NULL UNIQUE,
  private_key   TEXT        NOT NULL,              -- kek format, purpose idp/signing-key, AAD the kid
  public_jwk    TEXT        NOT NULL,
  created_at    TIMESTAMPTZ NOT NULL
);

-- The default's settings (id the nil UUID) and each client's; no foreign key: the default is no
-- object, and a client's row is deleted by DeleteClient.
CREATE TABLE settings (
  id                 UUID PRIMARY KEY,
  wordmark           TEXT        NOT NULL,         -- '' = inherit
  heading            TEXT        NOT NULL,         -- '' = inherit
  message            TEXT        NOT NULL,         -- '' = inherit; may hold newlines
  accent             TEXT        NOT NULL,         -- '' = inherit, else '#rrggbb', lower case
  logo               BYTEA,                        -- NULL = inherit; re-encoded by the idp, fits 512×128
  logo_type          TEXT        NOT NULL,         -- '' or image/png | image/jpeg
  logo_digest        TEXT        NOT NULL,         -- '' or hex SHA-256 of logo
  background         BYTEA,                        -- NULL = inherit; JPEG, fits 2560×1600
  background_type    TEXT        NOT NULL,
  background_digest  TEXT        NOT NULL,
  updated_at         TIMESTAMPTZ NOT NULL,
  allow_signup       BOOLEAN,
  require_approval   BOOLEAN,
  signup_folder_id   UUID,                         -- no foreign key: a deleted folder closes sign-up
  theme_locked       TEXT        NOT NULL DEFAULT '',
  font              TEXT        NOT NULL DEFAULT '',  -- '' = inherit, else roboto-condensed | noto-sans
  passkey_first_factor BOOLEAN,
  second_factor_required BOOLEAN,
  second_factor_methods TEXT,
  second_factor_user_verification BOOLEAN,
  mail_fallback     BOOLEAN,
  admin_second_factor_methods TEXT,
  admin_require_user_verification BOOLEAN,
  admin_refuse_passkey_alone BOOLEAN,
  admin_refuse_mail_fallback BOOLEAN,
  background_preset TEXT        NOT NULL DEFAULT '',  -- '' = inherit
  corners           TEXT        NOT NULL DEFAULT '',  -- '' = inherit
  shadow            TEXT        NOT NULL DEFAULT ''  -- '' = inherit
);

CREATE TABLE pending_signups (
  id             UUID        PRIMARY KEY,
  token_hash     TEXT        NOT NULL UNIQUE,      -- hex SHA-256 of the emailed token
  username       TEXT        NOT NULL,
  email          TEXT        NOT NULL,
  display_name   TEXT        NOT NULL,
  return_target  TEXT        NOT NULL,             -- "" when none
  created_at     TIMESTAMPTZ NOT NULL,
  expires_at     TIMESTAMPTZ NOT NULL
);

CREATE TABLE event_counts (
  hour    TIMESTAMPTZ NOT NULL,                    -- start of the UTC hour
  metric  TEXT        NOT NULL,                    -- the step, e.g. password
  action  TEXT        NOT NULL,                    -- the outcome, e.g. failure
  count   BIGINT      NOT NULL,
  PRIMARY KEY (hour, metric, action)
);

CREATE TABLE mail_codes (
  id          UUID        PRIMARY KEY,
  user_id     UUID        NOT NULL,
  purpose     TEXT        NOT NULL,
  email       TEXT        NOT NULL,
  code_hash   TEXT        NOT NULL,
  stamp       TEXT        NOT NULL,
  wrong       INTEGER     NOT NULL DEFAULT 0,
  created_at  TIMESTAMPTZ NOT NULL,
  expires_at  TIMESTAMPTZ NOT NULL,
  CONSTRAINT mail_codes_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX mail_codes_user ON mail_codes (user_id);

-- remember-me: the browser's remembered sign-in (Remember me) and the challenges of its resume.
CREATE TABLE remembered_sign_ins (
  id            UUID PRIMARY KEY,
  user_id       UUID        NOT NULL,
  amr           TEXT        NOT NULL,                -- methods of the sign-in that made it, never mail
  factors       TEXT        NOT NULL CHECK (factors <> ''),
  auth_time     TIMESTAMPTZ NOT NULL,
  proved_at     TIMESTAMPTZ,
  public_key    BYTEA       NOT NULL,                -- SPKI of the browser key, P-256
  created_at    TIMESTAMPTZ NOT NULL,
  last_used_at  TIMESTAMPTZ NOT NULL,
  expires_at    TIMESTAMPTZ NOT NULL,                -- made or last resumed + 7 days
  ip            TEXT        NOT NULL,
  user_agent    TEXT        NOT NULL,
  device_hash   CHAR(64)    NOT NULL,                -- hex HMAC of id ‖ device
  CONSTRAINT remembered_sign_ins_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX remembered_sign_ins_user   ON remembered_sign_ins (user_id, last_used_at);
CREATE INDEX remembered_sign_ins_expiry ON remembered_sign_ins (expires_at);

CREATE TABLE remember_challenges (
  challenge_hash  CHAR(64) PRIMARY KEY,              -- hex SHA-256 of the 32 random bytes
  remembered_id   UUID        NOT NULL,
  return_hash     CHAR(64)    NOT NULL,              -- hex SHA-256 of the accepted return target
  created_at      TIMESTAMPTZ NOT NULL,
  expires_at      TIMESTAMPTZ NOT NULL,
  CONSTRAINT remember_challenges_remembered_id_fk FOREIGN KEY (remembered_id) REFERENCES remembered_sign_ins (id) ON DELETE CASCADE
);
CREATE INDEX remember_challenges_remembered ON remember_challenges (remembered_id, created_at);
CREATE INDEX remember_challenges_expiry     ON remember_challenges (expires_at);

-- One row per user and client: the effective scopes allowed so far (space-separated, sorted) and
-- when that set last grew.
CREATE TABLE consents (
  user_id     UUID        NOT NULL,
  client_id   UUID        NOT NULL,
  scope       TEXT        NOT NULL,
  granted_at  TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (user_id, client_id),
  CONSTRAINT consents_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
  CONSTRAINT consents_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE
);
CREATE INDEX consents_client ON consents (client_id);

-- known-browser: a user's known networks, as keyed hashes of their /24 or /48, never an address.
CREATE TABLE known_networks (
  user_id       UUID        NOT NULL,
  network_hash  CHAR(64)    NOT NULL,                -- hex HMAC of user id ‖ "net" ‖ prefix
  last_used_at  TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (user_id, network_hash),
  CONSTRAINT known_networks_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX known_networks_last_used ON known_networks (last_used_at);

-- membership-requests: a user's open request to join a group or to have a membership extended.
CREATE TABLE membership_requests (
  id          UUID PRIMARY KEY,
  group_id    UUID        NOT NULL,
  user_id     UUID        NOT NULL,
  kind        TEXT        NOT NULL,                -- join | extend
  reason      TEXT        NOT NULL,                -- what the requester typed, at most 200 characters
  created_at  TIMESTAMPTZ NOT NULL,
  UNIQUE (group_id, user_id),
  CONSTRAINT membership_requests_group_id_fk FOREIGN KEY (group_id) REFERENCES user_groups (id) ON DELETE CASCADE,
  CONSTRAINT membership_requests_user_id_fk FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX membership_requests_user ON membership_requests (user_id);
CREATE INDEX membership_requests_created ON membership_requests (created_at, id);

-- device-code: one row per device authorization (RFC 8628), its codes only as hashes.
CREATE TABLE device_authorizations (
  id                UUID PRIMARY KEY,
  client_id         UUID        NOT NULL,
  device_code_hash  TEXT        NOT NULL UNIQUE,   -- hex SHA-256 of the device code
  user_code_hash    TEXT        NOT NULL UNIQUE,   -- hex SHA-256 of the normalised user code
  browser_hash      TEXT,                          -- hex SHA-256 of __Host-idp_device of the browser that entered it
  scope             TEXT        NOT NULL,
  status            TEXT        NOT NULL,          -- pending | approved | denied
  polled_at         TIMESTAMPTZ,
  created_at        TIMESTAMPTZ NOT NULL,
  expires_at        TIMESTAMPTZ NOT NULL,
  CONSTRAINT device_authorizations_client_id_fk FOREIGN KEY (client_id) REFERENCES clients (id) ON DELETE CASCADE
);
CREATE INDEX device_authorizations_expiry ON device_authorizations (expires_at);

-- The root folder.
INSERT INTO directory_objects (id, kind, parent_id, path, name, name_key, created_at, updated_at)
VALUES ('00000000-0000-0000-0000-000000000001', 0, NULL,
        '/00000000-0000-0000-0000-000000000001/', '/', '/',
        '2026-01-01 00:00:00+00', '2026-01-01 00:00:00+00');
INSERT INTO folders (id) VALUES ('00000000-0000-0000-0000-000000000001');

-- The built-in admin client's reserved row, the anchor of the admin app's sign-ins (grants); no
-- directory object: every query leaves its id out.
INSERT INTO directory_objects (id, kind, parent_id, path, name, name_key, display_name, display_key,
                               address, logo, created_at, updated_at)
VALUES ('00000000-0000-0000-0000-000000000002', 3, '00000000-0000-0000-0000-000000000001',
        '/00000000-0000-0000-0000-000000000001/00000000-0000-0000-0000-000000000002/',
        'idp-admin', 'idp-admin', 'Administration', 'administration', '', '',
        '2026-01-01 00:00:00+00', '2026-01-01 00:00:00+00');
INSERT INTO clients (id, confidential, secret_hash, redirect_uris, post_logout_uris, grant_types,
                     send_groups, groups_format, implicit_consent)
VALUES ('00000000-0000-0000-0000-000000000002', FALSE, NULL, '[]', '[]', 'authorization_code',
        TRUE, 'name', TRUE);
