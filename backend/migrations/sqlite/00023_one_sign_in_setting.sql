-- One sign-in setting (openspec/specs/oidc "Sign-in policy"; one-sign-in-setting design.md Decisions 1,
-- 3, 9). No upgrade path: the per-client policies, require_mfa, require_passkey, the four passkey uses
-- and the overridable list are dropped; the sign-up fields stay on the default's row only (a client's
-- values are cleared, and a client row left without any value is deleted). The default gains sign_in
-- (password | second-factor | passkey, NULL: the built-in second-factor) and passkey_sign_in (NULL:
-- the built-in false). Every session and grant ends; sessions.level and grants.level (1 password,
-- 2 second-factor, 3 passkey) replace the passkey kinds, NOT NULL with no usable default: the CHECK
-- refuses a row written without one.
-- SQLite cannot add a NOT NULL column without a default: the default 0 fails the CHECK.

-- +goose Up
ALTER TABLE settings DROP COLUMN require_mfa;
ALTER TABLE settings DROP COLUMN require_passkey;
ALTER TABLE settings DROP COLUMN passkey_key_uv;
ALTER TABLE settings DROP COLUMN passkey_key;
ALTER TABLE settings DROP COLUMN passkey_synced_uv;
ALTER TABLE settings DROP COLUMN passkey_synced;
ALTER TABLE settings DROP COLUMN overridable;
ALTER TABLE settings ADD COLUMN sign_in         TEXT;
ALTER TABLE settings ADD COLUMN passkey_sign_in BOOLEAN;
UPDATE settings SET allow_signup = NULL, require_approval = NULL, signup_folder_id = NULL
  WHERE id <> '00000000-0000-0000-0000-000000000000';
DELETE FROM settings WHERE id <> '00000000-0000-0000-0000-000000000000'
  AND wordmark = '' AND heading = '' AND message = '' AND accent = '' AND logo IS NULL AND background IS NULL;
DELETE FROM grants;
DELETE FROM sessions;
ALTER TABLE sessions DROP COLUMN passkeys;
ALTER TABLE grants   DROP COLUMN passkeys;
ALTER TABLE sessions ADD COLUMN level INTEGER NOT NULL DEFAULT 0 CHECK (level BETWEEN 1 AND 3);
ALTER TABLE grants   ADD COLUMN level INTEGER NOT NULL DEFAULT 0 CHECK (level BETWEEN 1 AND 3);
