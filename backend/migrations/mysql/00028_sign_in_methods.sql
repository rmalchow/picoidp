-- Sign-in methods (openspec/specs/oidc "Sign-in policy"; sign-in-methods design.md Decisions 1, 2). No
-- upgrade path: the bar settings.sign_in is dropped; settings.second_factors (the second-factor
-- methods switched on, comma-separated in the order totp, passkey, mail; "" for none; NULL: the
-- built-in totp,passkey) takes its place. Every session and grant ends: sessions.factors and
-- grants.factors (the factor kinds a sign-in proved, space-separated) replace the level, NOT NULL
-- with no usable default: the CHECK refuses a row written without kinds.
--
-- IF EXISTS / IF NOT EXISTS: MariaDB commits each DDL statement at once, so a rerun after a failure
-- halfway must pass the steps already done. The DELETEs are re-runnable as they stand.

-- +goose Up
ALTER TABLE settings DROP COLUMN IF EXISTS sign_in;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS second_factors VARCHAR(32) NULL;
DELETE FROM grants;
DELETE FROM sessions;
ALTER TABLE sessions DROP COLUMN IF EXISTS level;
ALTER TABLE grants   DROP COLUMN IF EXISTS level;
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS factors VARCHAR(64) NOT NULL CHECK (factors <> '');
ALTER TABLE grants   ADD COLUMN IF NOT EXISTS factors VARCHAR(64) NOT NULL CHECK (factors <> '');
