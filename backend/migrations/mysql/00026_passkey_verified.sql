-- My profile shows and removes (openspec/specs/profile "Security"; profile-show-remove design.md).
-- passkeys.user_verified: the passkey answered with user verification (a PIN, fingerprint or
-- face) at its registration or any later use, so that My profile can say it counts as two
-- factors. Shown only; no judgement reads it. Existing passkeys start as false until their next
-- use with user verification.

-- +goose Up
ALTER TABLE passkeys ADD COLUMN IF NOT EXISTS user_verified BOOLEAN NOT NULL DEFAULT false;
