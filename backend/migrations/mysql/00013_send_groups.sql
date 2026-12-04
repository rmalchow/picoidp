-- Send groups: a client either sends the groups claim (the listed groups of the user, on the groups
-- scope) or sends none. Replaces groups_claim (client | all); every existing client keeps sending,
-- and one that had "all" now gets only its listed groups. See openspec/specs/oidc.
--
-- IF [NOT] EXISTS: MariaDB commits each DDL statement at once, so a rerun after a failure halfway
-- must pass the steps already done.

-- +goose Up
ALTER TABLE clients ADD COLUMN IF NOT EXISTS send_groups BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE clients DROP COLUMN IF EXISTS groups_claim;
