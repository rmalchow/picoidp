-- One sign-in setting (openspec/specs/oidc "Sign-in policy"; one-sign-in-setting design.md Decisions 1,
-- 3, 9). No upgrade path: the per-client policies, require_mfa, require_passkey, the four passkey uses
-- and the overridable list are dropped; the sign-up fields stay on the default's row only (a client's
-- values are cleared, and a client row left without any value is deleted). The default gains sign_in
-- (password | second-factor | passkey, NULL: the built-in second-factor) and passkey_sign_in (NULL:
-- the built-in false). Every session and grant ends; sessions.level and grants.level (1 password,
-- 2 second-factor, 3 passkey) replace the passkey kinds, NOT NULL with no usable default: the CHECK
-- refuses a row written without one.
--
-- IF EXISTS / IF NOT EXISTS: MariaDB commits each DDL statement at once, so a rerun after a failure
-- halfway must pass the steps already done. The UPDATE and DELETEs are re-runnable as they stand.

-- +goose Up
ALTER TABLE settings DROP COLUMN IF EXISTS require_mfa;
ALTER TABLE settings DROP COLUMN IF EXISTS require_passkey;
ALTER TABLE settings DROP COLUMN IF EXISTS passkey_key_uv;
ALTER TABLE settings DROP COLUMN IF EXISTS passkey_key;
ALTER TABLE settings DROP COLUMN IF EXISTS passkey_synced_uv;
ALTER TABLE settings DROP COLUMN IF EXISTS passkey_synced;
ALTER TABLE settings DROP COLUMN IF EXISTS overridable;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS sign_in         VARCHAR(16) NULL;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS passkey_sign_in BOOLEAN NULL;
UPDATE settings SET allow_signup = NULL, require_approval = NULL, signup_folder_id = NULL
  WHERE id <> '00000000-0000-0000-0000-000000000000';
DELETE FROM settings WHERE id <> '00000000-0000-0000-0000-000000000000'
  AND wordmark = '' AND heading = '' AND message = '' AND accent = '' AND logo IS NULL AND background IS NULL;
DELETE FROM grants;
DELETE FROM sessions;
ALTER TABLE sessions DROP COLUMN IF EXISTS passkeys;
ALTER TABLE grants   DROP COLUMN IF EXISTS passkeys;
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS level SMALLINT NOT NULL CHECK (level BETWEEN 1 AND 3);
ALTER TABLE grants   ADD COLUMN IF NOT EXISTS level SMALLINT NOT NULL CHECK (level BETWEEN 1 AND 3);
