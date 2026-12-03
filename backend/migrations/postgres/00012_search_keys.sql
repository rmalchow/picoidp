-- Search keys: the folded form (db.Key, Go) of users' display names, groups' descriptions and
-- clients' display names, so that search matches them under the directory's case folding on every
-- dialect. Never indexed (substring LIKE cannot use an index). Existing rows are filled by Go at
-- the first start (directory.FillSearchKeys), since SQL cannot compute db.Key. See
-- openspec/specs/admin-api and ../README.md (conventions).

-- +goose Up
ALTER TABLE users ADD COLUMN display_name_key TEXT NOT NULL DEFAULT '';
ALTER TABLE user_groups ADD COLUMN description_key TEXT NOT NULL DEFAULT '';
ALTER TABLE clients ADD COLUMN name_key TEXT NOT NULL DEFAULT '';
