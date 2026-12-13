-- client-lifetimes: every client's tokens and grants live as long as the provider's fixed lifetimes;
-- the four per-client columns go (design.md Decision 1).

-- +goose Up
ALTER TABLE clients DROP COLUMN IF EXISTS access_token_ttl;
ALTER TABLE clients DROP COLUMN IF EXISTS online_ttl;
ALTER TABLE clients DROP COLUMN IF EXISTS offline_idle_ttl;
ALTER TABLE clients DROP COLUMN IF EXISTS offline_max_ttl;
