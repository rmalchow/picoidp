-- Sign-in policy: the second group of the settings row (openspec/specs/oidc, "Sign-in policy").
-- NULL inherits: on a client, the default's value; on the default, the built-in value (off).
-- overridable is meaningful on the default's row only: the fields clients may set, space-separated
-- in canonical order; '' on every client row.
--
-- IF NOT EXISTS: MariaDB commits each DDL statement at once, so a rerun after a failure halfway
-- must pass the steps already done.

-- +goose Up
ALTER TABLE settings ADD COLUMN IF NOT EXISTS require_mfa     BOOLEAN NULL;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS require_passkey BOOLEAN NULL;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS overridable     VARCHAR(255) NOT NULL DEFAULT '';
