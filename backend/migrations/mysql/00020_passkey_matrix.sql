-- Passkey matrix (openspec/specs/oidc "Sign-in policy", authentication "Passkey use"; passkey-matrix
-- design.md Decisions 1, 7). Four more fields of the sign-in policy group of the settings row, one per
-- kind of passkey answer, each 'sign-in', 'second-factor', 'none' or NULL (inherit; on the default the
-- built-in: sign-in with user verification, second-factor without). sessions.passkeys and
-- grants.passkeys: the kinds of the passkey answers a sign-in was made with, space-separated in the
-- order key-uv key synced-uv synced (at most 27 characters); '' for none, and for rows from before
-- this migration, which are judged by amr alone. No backfill: passkeys.backup_eligible exists since
-- 00006.
--
-- IF NOT EXISTS: MariaDB commits each DDL statement at once, so a rerun after a failure halfway
-- must pass the steps already done.

-- +goose Up
ALTER TABLE settings ADD COLUMN IF NOT EXISTS passkey_key_uv    VARCHAR(16) NULL;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS passkey_key       VARCHAR(16) NULL;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS passkey_synced_uv VARCHAR(16) NULL;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS passkey_synced    VARCHAR(16) NULL;
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS passkeys VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE grants   ADD COLUMN IF NOT EXISTS passkeys VARCHAR(64) NOT NULL DEFAULT '';
