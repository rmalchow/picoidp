-- Email-only sign-up (openspec/specs/signup; email-only-sign-up design.md): the sign-up form takes no
-- password any more. The user chooses one in the sign-in flow after following the link, so the
-- pending sign-up keeps no password hash.

-- +goose Up
ALTER TABLE pending_signups DROP COLUMN IF EXISTS password_hash;
