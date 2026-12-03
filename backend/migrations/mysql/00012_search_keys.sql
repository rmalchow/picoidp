-- Search keys: the folded form (db.Key, Go) of users' display names, groups' descriptions and
-- clients' display names, so that search matches them under the directory's case folding on every
-- dialect. Never indexed (substring LIKE cannot use an index). Existing rows are filled by Go at
-- the first start (directory.FillSearchKeys), since SQL cannot compute db.Key. See
-- openspec/specs/admin-api and ../README.md (conventions).
--
-- TEXT, not VARCHAR(n): full case folding can make a key longer than its value (ß folds to ss),
-- and an unindexed column needs no length. IF NOT EXISTS: MariaDB commits each DDL statement at
-- once, so a rerun after a failure halfway must pass the columns already added.

-- +goose Up
ALTER TABLE users ADD COLUMN IF NOT EXISTS display_name_key TEXT NOT NULL DEFAULT '';
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS description_key TEXT NOT NULL DEFAULT '';
ALTER TABLE clients ADD COLUMN IF NOT EXISTS name_key TEXT NOT NULL DEFAULT '';
