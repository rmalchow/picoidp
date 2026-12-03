-- The anchor of the built-in admin client's sign-ins (grants.client_id). Not a directory object:
-- the directory hides this row; its settings come from IDP_ADMIN_URL, never from these columns.
-- See openspec/specs/admin-api and ../README.md (conventions).

-- +goose Up
INSERT INTO clients (id, folder_id, slug, name, confidential, secret_hash, restricted,
                     redirect_uris, post_logout_uris, grant_types, launch_url,
                     groups_claim, groups_format, created_at, updated_at)
VALUES ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000001',
        'idp-admin', 'Administration', FALSE, NULL, FALSE, '[]', '[]', 'authorization_code', '',
        'client', 'name', '2026-01-01 00:00:00+00', '2026-01-01 00:00:00+00');
