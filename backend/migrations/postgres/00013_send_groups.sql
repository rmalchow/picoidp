-- Send groups: a client either sends the groups claim (the listed groups of the user, on the groups
-- scope) or sends none. Replaces groups_claim (client | all); every existing client keeps sending,
-- and one that had "all" now gets only its listed groups. See openspec/specs/oidc.

-- +goose Up
ALTER TABLE clients ADD COLUMN send_groups BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE clients DROP COLUMN groups_claim;
