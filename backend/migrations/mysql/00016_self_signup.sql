-- Self sign-up (openspec/specs/signup). Three more fields of the sign-in policy group of the settings
-- row; NULL inherits (on a client the default's value, on the default the built-in: off, no folder).
-- signup_folder_id has no foreign key on purpose: a deleted folder leaves sign-up closed for the
-- scopes using it (self-signup design.md Decision 3).
-- users.approved_at: when the user was approved; NULL = awaiting approval. Existing users were
-- created by an administrator or the bootstrap and count as approved when they were created.
--
-- IF NOT EXISTS: MariaDB commits each DDL statement at once, so a rerun after a failure halfway
-- must pass the steps already done. The UPDATE is re-runnable as it stands.

-- +goose Up
ALTER TABLE settings ADD COLUMN IF NOT EXISTS allow_signup     BOOLEAN NULL;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS require_approval BOOLEAN NULL;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS signup_folder_id CHAR(36) NULL;
ALTER TABLE users    ADD COLUMN IF NOT EXISTS approved_at      DATETIME(6) NULL;
UPDATE users SET approved_at = created_at WHERE approved_at IS NULL;
