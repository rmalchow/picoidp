-- device-sign-ins: a grant made by the device flow is marked, so that its end is its own (device-grants-outlive-sessions
-- design.md Decision 5). Existing grants keep device = false and their rules until they end.

-- +goose Up
ALTER TABLE grants ADD COLUMN device BOOLEAN NOT NULL DEFAULT FALSE;
