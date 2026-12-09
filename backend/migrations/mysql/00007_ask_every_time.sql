-- account-choice: whether every authorization request of a client asks for the account (design.md
-- Decision 12). Off for every existing and new client.
-- MariaDB commits each DDL statement: one idempotent statement (IF NOT EXISTS), so a rerun after any
-- failure changes nothing (../README.md).

-- +goose Up
ALTER TABLE clients ADD COLUMN IF NOT EXISTS ask_every_time BOOLEAN NOT NULL DEFAULT FALSE;
