-- sign-in-requirement: the former sign-in fields, carried over by 00003 (design.md Decision 2).

-- +goose Up
ALTER TABLE settings DROP COLUMN IF EXISTS second_factors;
ALTER TABLE settings DROP COLUMN IF EXISTS passkey_sign_in;
