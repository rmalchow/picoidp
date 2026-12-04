-- Self sign-up (openspec/specs/signup). Three more fields of the sign-in policy group of the settings
-- row; NULL inherits (on a client the default's value, on the default the built-in: off, no folder).
-- signup_folder_id has no foreign key on purpose: a deleted folder leaves sign-up closed for the
-- scopes using it (self-signup design.md Decision 3).
-- users.approved_at: when the user was approved; NULL = awaiting approval. Existing users were
-- created by an administrator or the bootstrap and count as approved when they were created.

-- +goose Up
ALTER TABLE settings ADD COLUMN allow_signup     BOOLEAN;
ALTER TABLE settings ADD COLUMN require_approval BOOLEAN;
ALTER TABLE settings ADD COLUMN signup_folder_id UUID;
ALTER TABLE users    ADD COLUMN approved_at      TIMESTAMPTZ;
UPDATE users SET approved_at = created_at WHERE approved_at IS NULL;
