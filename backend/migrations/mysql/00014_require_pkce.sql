-- oidc-conformance: whether a client's authorization requests must carry a PKCE code challenge
-- (design.md Decision 1). On for every existing and new client, so nothing changes on upgrade; only a
-- confidential client may be switched off (the Go side checks, and writes the column on every create).
-- MariaDB commits each DDL statement: one idempotent statement (IF NOT EXISTS), so a rerun after any
-- failure changes nothing (../README.md).

-- +goose Up
ALTER TABLE clients ADD COLUMN IF NOT EXISTS require_pkce BOOLEAN NOT NULL DEFAULT TRUE;
