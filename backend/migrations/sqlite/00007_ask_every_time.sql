-- account-choice: whether every authorization request of a client asks for the account (design.md
-- Decision 12). Off for every existing and new client.

-- +goose Up
ALTER TABLE clients ADD COLUMN ask_every_time INTEGER NOT NULL DEFAULT 0;
