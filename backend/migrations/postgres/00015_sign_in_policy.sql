-- Sign-in policy: the second group of the settings row (openspec/specs/oidc, "Sign-in policy").
-- NULL inherits: on a client, the default's value; on the default, the built-in value (off).
-- overridable is meaningful on the default's row only: the fields clients may set, space-separated
-- in canonical order; '' on every client row.

-- +goose Up
ALTER TABLE settings ADD COLUMN require_mfa     BOOLEAN;
ALTER TABLE settings ADD COLUMN require_passkey BOOLEAN;
ALTER TABLE settings ADD COLUMN overridable     TEXT NOT NULL DEFAULT '';
