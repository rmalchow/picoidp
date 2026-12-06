-- Sign-in methods (openspec/specs/oidc "Sign-in policy"; sign-in-methods design.md Decisions 1, 2). No
-- upgrade path: the bar settings.sign_in is dropped; settings.second_factors (the second-factor
-- methods switched on, comma-separated in the order totp, passkey, mail; "" for none; NULL: the
-- built-in totp,passkey) takes its place. Every session and grant ends: sessions.factors and
-- grants.factors (the factor kinds a sign-in proved, space-separated) replace the level, NOT NULL
-- with no usable default: the CHECK refuses a row written without kinds.
-- SQLite cannot add a NOT NULL column without a default: the default '' fails the CHECK.

-- +goose Up
ALTER TABLE settings DROP COLUMN sign_in;
ALTER TABLE settings ADD COLUMN second_factors TEXT;
DELETE FROM grants;
DELETE FROM sessions;
ALTER TABLE sessions DROP COLUMN level;
ALTER TABLE grants   DROP COLUMN level;
ALTER TABLE sessions ADD COLUMN factors TEXT NOT NULL DEFAULT '' CHECK (factors <> '');
ALTER TABLE grants   ADD COLUMN factors TEXT NOT NULL DEFAULT '' CHECK (factors <> '');
