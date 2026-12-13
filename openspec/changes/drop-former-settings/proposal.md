## Why

Three upgrade helpers from the 0.6 to 0.7 releases are still in the binary, written for databases and
configurations that no longer exist (every known installation runs 0.7.x):

- the replacement spelled out when a settings file or an `IDP_SETTING_…` variable still names the former
  sign-in fields `second_factors` or `passkey_sign_in` (`formerField`, `fileList`, `fileBool`, about
  100 lines of `backend/internal/config/settings.go`);
- the hint that `IDP_PUBLIC_URL` was renamed to `IDP_BASE_URL`;
- the empty Go-migrations hook `migrations.Go`, and the check in `AdminSignOut` that spared a session
  migrated with its admin grant.

Removing them changes no outcome: the former fields and variables still stop the start, now as an
"unknown setting", and a configuration without `IDP_BASE_URL` still stops it for the missing variable.
The replacement table stays in `deployment/README.md` and the admin docs.

## What Changes

- The former fields stop the start as unknown settings, without the replacement in the message.
- A start with only `IDP_PUBLIC_URL` fails as one without `IDP_BASE_URL`.
- `migrations.Go` goes; `migrations/README.md` says how the first Go migration adds its hook again.
- `AdminSignOut` ends the session its grant was made from without first checking that it is the
  admin app's: an admin grant is only made from a code issued to the admin app's session, and grants
  migrated in 0.7.0 expired with their one-hour idle limit long ago.
- `development/.env.example` no longer offers the former `IDP_SETTING_SECOND_FACTORS` (R-14).

## Impact

- `backend/internal/config`, `backend/internal/oidc/admin.go`, `backend/migrations`, `backend/internal/db/migrate.go`.
- Spec `platform`: "Base URL" and "Settings configuration" lose the rename hint and the spelled-out
  replacement.
- Docs: `deployment/README.md`, `docs/admin/{configuration,operations}.md`, `docs/development.md`.
