-- Passkey matrix (openspec/specs/oidc "Sign-in policy", authentication "Passkey use"; passkey-matrix
-- design.md Decisions 1, 7). Four more fields of the sign-in policy group of the settings row, one per
-- kind of passkey answer, each 'sign-in', 'second-factor', 'none' or NULL (inherit; on the default the
-- built-in: sign-in with user verification, second-factor without). sessions.passkeys and
-- grants.passkeys: the kinds of the passkey answers a sign-in was made with, space-separated in the
-- order key-uv key synced-uv synced; '' for none, and for rows from before this migration, which are
-- judged by amr alone. No backfill: passkeys.backup_eligible exists since 00006.

-- +goose Up
ALTER TABLE settings ADD COLUMN passkey_key_uv    TEXT;
ALTER TABLE settings ADD COLUMN passkey_key       TEXT;
ALTER TABLE settings ADD COLUMN passkey_synced_uv TEXT;
ALTER TABLE settings ADD COLUMN passkey_synced    TEXT;
ALTER TABLE sessions ADD COLUMN passkeys TEXT NOT NULL DEFAULT '';
ALTER TABLE grants   ADD COLUMN passkeys TEXT NOT NULL DEFAULT '';
