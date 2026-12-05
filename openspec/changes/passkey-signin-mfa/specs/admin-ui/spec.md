## MODIFIED Requirements

### Requirement: Admin app
The admin app SHALL be served under `/admin/` on the host the layout assigns it to. A request for a regular
file of the app's build other than its entry page SHALL be answered with that file without a session. A
path whose last segment has a file extension and that names no such file SHALL be answered with 404. Any
other path under `/admin/` SHALL be answered with the app's entry page when the request carries a valid
session of the admin API's caller, and SHALL redirect to `/login` on the same host with that path as the
return target otherwise, except that, without `IDP_ADMIN_URL`, a valid idp session that holds the
password and does not meet the default's sign-in policy SHALL be sent to the step-up, `/login/mfa` with
that path as return target, when its user has a factor that would meet it, and SHALL otherwise be
answered with the page saying that the administration needs a second factor, or a passkey where the
default requires one, linking to `/profile/security`. Every response of the app SHALL carry the headers the profile app's responses
carry. One build of the app SHALL serve both layouts: every URL the app requests or links to on its own host
SHALL be host-relative, and its only absolute link SHALL be the profile app's URL as the admin API returns
it.

#### Scenario: Deep link while signed out
- **WHEN** `IDP_ADMIN_URL` is unset and `GET /admin/objects/{id}/access` arrives without a session
- **THEN** the response redirects to `/login?return=/admin/objects/{id}/access`

#### Scenario: Deep link on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /admin/objects/{id}/access` arrives on the admin host without an admin session
- **THEN** the response redirects to the admin host's `/login?return=/admin/objects/{id}/access`

#### Scenario: Signed in
- **WHEN** a request for `/admin/objects/{id}/access` carries a valid session of the admin API's caller
- **THEN** the response is the app's entry page with `Cache-Control: no-store`

#### Scenario: Stale asset
- **WHEN** `GET /admin/chunk-AAAAAAAA.js` names no file of the build
- **THEN** the response is 404

#### Scenario: Same build, both layouts
- **WHEN** the same release image runs once with `IDP_ADMIN_URL` unset and once with it set
- **THEN** the admin app works at `<base URL>/admin/` in the first and at `<admin URL>/admin/` in the second

#### Scenario: One host, second factor to be entered
- **WHEN** `IDP_ADMIN_URL` is unset, the default requires a second factor, and alice, who has a TOTP secret, opens `/admin/` with a session whose methods are `pwd`
- **THEN** the response redirects to the step-up `/login/mfa?return=/admin/`, and after her code the admin app is served

#### Scenario: One host, no second factor yet
- **WHEN** `IDP_ADMIN_URL` is unset, the default requires a second factor, and bob, who has none, opens `/admin/` with a valid session
- **THEN** the response is the page saying that the administration needs a second factor, linking to `/profile/security`

#### Scenario: One host, passkey sign-in not counted
- **WHEN** `IDP_ADMIN_URL` is unset, the default's `passkey_synced` is `second-factor`, and alice opens `/admin/` with a session whose methods are `hwk` from her synced passkey, made before that use was lowered
- **THEN** the response redirects to `/login?return=/admin/`

#### Scenario: One host, after a profile sign-in with user verification
- **WHEN** `IDP_ADMIN_URL` is unset, the default requires a second factor and lets `key` and `key-uv` sign in, and alice, an administrator, signed in to My profile with her security key and its PIN
- **THEN** `/admin/` serves the admin app without a further sign-in

#### Scenario: One host, after a profile sign-in without user verification
- **WHEN** in the same setting alice signed in to My profile with her security key without user verification and opens `/admin/`
- **THEN** the response redirects to `/login?return=/admin/`, whose page says that the administration requires two-step sign-in and whose passkey sign-in requests user verification as `required`, and after she signs in there with the key and its PIN the admin app is served
