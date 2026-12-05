# Changelog

All notable changes to PicoIDP are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow
[Semantic Versioning](https://semver.org/).

## [0.2.0] - 2026-12-05

### Upgrade notes

Back up the database first: the previous version refuses the new schema.

- **Migrations 00018 to 00022 run automatically at the first start.** 00019 rebuilds the audit
  table on SQLite and some MariaDB versions, which takes a moment on a large audit trail.
- **Every user's `email_verified` starts as false.** An unverified user's next sign-in stops at a
  new step that mails a code and a link; the sign-in completes once they confirm. Working mail
  delivery is now required for those sign-ins. Applications see `email_verified: false` until then.
- **Self-service password reset mails only verified addresses.** Sign in as an administrator once
  right after upgrading: an administrator who forgets the password before verifying can only be
  helped by another administrator or the SQL recovery in the troubleshooting docs. Reset links sent
  before the upgrade stop working.
- **Users can no longer change their own email address**, even with `write` on themselves.
  Administrators still can; any change of the address clears its verification.
- **`IDP_PASSKEY_LEVEL` is removed.** At the first start its value is copied once into the default
  sign-in policy's passkey table; every start warns while it is set. Remove it from the environment.
- **New setting `IDP_AUDIT_CLIENT_ADDRESS`** (`full` by default, `truncated` or `none`): how client
  addresses are recorded in the audit trail and access log. Set it before upgrading if addresses
  must not be kept.
- **New settings-file fields and variables:** `passkey_key_uv`, `passkey_key`, `passkey_synced_uv`,
  `passkey_synced` (`IDP_SETTING_PASSKEY_*`) and `theme_overridable`
  (`IDP_SETTING_THEME_OVERRIDABLE`).
- **At most 16 database connections per process** (fixed, no setting): make sure the database's
  `max_connections` covers replicas × 16. A MariaDB URL with a `character_set_*` or `collation_*`
  variable is now refused at start: remove it.
- **Form posts are capped at 64 KiB**, sign-in form fields have maximum lengths, and oversized JSON
  bodies get 413.
- **Passkey-only sign-in to an application that requires two-step sign-in** now needs the passkey's
  PIN or biometric; a key without one is refused with a message saying so.
- **Changing a password, or adding a first second factor, revokes the user's offline grants**
  (refresh tokens of `offline_access` sign-ins); those applications must sign the user in again.
- **An expired admin sign-in flow restarts once** instead of showing an error page.
- **`GET /api/folders/{id}/children` is paged** (50 by default, up to 200, with `next` and `total`):
  scripts that read a whole folder must follow `next`.
- **Logs:** `refresh token reused, sign-in revoked` is now `sign-in revoked` with a `reason`; lines
  carry `request_id`; abandoned requests log status 499.

### Added

- Sign-in statistics: an Overview card and a statistics page with hourly and daily counts of
  successful, failed and throttled sign-ins, kept for 13 months.
- Sign-ins (including failed and throttled ones) and reset requests are audited, with the client
  address on every audit event and in the access log.
- Email verification at sign-in by a six-digit code or a link; "Unverified" marks in the admin app and
  the verification state in My profile.
- A passkey table in the sign-in policy: for security keys and synced passkeys, with or without
  PIN or biometric, choose whether each signs in alone, serves as second factor, or does not count.
- Client logos: a set of 251 built-in application logos, or an uploaded PNG, JPEG or WebP image.
- Logos in My apps, a "My applications" section on the admin Overview, and a band with the
  application's logo and name at the top of the sign-in pages.
- An `/attributions` page with third-party licences and logo credits, and a footer in both apps
  linking Attributions, Documentation and GitHub.
- Theming: choose per field whether clients may override it; empty client fields follow the default.
- Admin app: a filter for long application lists, "/" to focus the search, a primary Approve button
  on users awaiting approval, renewing a membership inline below its row, and paged folder listings.

### Changed

- Any `#rrggbb` accent colour is accepted; text colours on it are derived for contrast.
- Sign-in policy panel reorganised into explained sections with aligned columns.
- Client editor: grant types and the groups claim grouped under one Protocol section; unavailable
  grant types are shown disabled with the reason.
- My profile: one Profile section; the picture is changed in edit mode and sent on Save.
- Licensed under Apache-2.0.

### Fixed

- A lost or expired admin sign-in cookie no longer ends in an error page.
- Keyboard focus moves into the admin app's dialogs and returns to the opener when they close.

### Security

- Size limits on all sign-in forms and fields; oversized input is never shown back.
- Credential changes revoke offline sign-ins; passwordless sign-in meets a two-step requirement only
  with PIN or biometric; users can no longer claim an email address in their own profile.

## [0.1.1] - 2026-12-04

First public release.
