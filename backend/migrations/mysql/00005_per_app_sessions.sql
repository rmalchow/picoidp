-- per-app-sign-ins: every session is for one application (design.md Decisions 1, 2, 14). `app` is
-- 'profile' (My profile) or a client's object id (the admin app: the reserved id of idp-admin); the
-- cookie names the browser, so token_hash is unique only together with app. An existing session
-- becomes the session of the client of its grant used last, or My profile's when it made none.
-- MariaDB commits each DDL statement: every statement is IF [NOT] EXISTS, and the UPDATE reads only
-- grants, which nothing writes before the migrations complete, so a rerun from any point after a
-- failure half way ends in the same schema and rows (../README.md). MariaDB names the inline
-- UNIQUE of the baseline after its column.

-- +goose Up
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS app VARCHAR(36) NOT NULL DEFAULT 'profile';

UPDATE sessions SET app = COALESCE(
  (SELECT g.client_id FROM grants g WHERE g.session_id = sessions.id ORDER BY g.updated_at DESC, g.id DESC LIMIT 1),
  'profile');

ALTER TABLE sessions DROP INDEX IF EXISTS token_hash;
CREATE UNIQUE INDEX IF NOT EXISTS sessions_browser_app ON sessions (token_hash, app);
