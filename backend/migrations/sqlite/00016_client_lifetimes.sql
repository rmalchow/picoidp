-- client-lifetimes: every client's tokens and grants live as long as the provider's fixed lifetimes;
-- the four per-client columns go (design.md Decision 1).

-- +goose Up
ALTER TABLE clients DROP COLUMN access_token_ttl;
ALTER TABLE clients DROP COLUMN online_ttl;
ALTER TABLE clients DROP COLUMN offline_idle_ttl;
ALTER TABLE clients DROP COLUMN offline_max_ttl;
