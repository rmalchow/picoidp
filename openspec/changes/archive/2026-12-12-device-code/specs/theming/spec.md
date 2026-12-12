## MODIFIED Requirements

### Requirement: Theme of a page
Every server-rendered page SHALL show the theme of the client it belongs to, merged field by field over
the default theme: a field the client's theme sets SHALL win where the default lets clients override it,
any other field SHALL be taken from the default theme, and one empty in both SHALL show the built-in
look. A page SHALL belong to the client named by
`client_id` on `/oauth2/authorize`; on `/oauth2/consent`, to the `client_id` of the request its sealed
value carries, when that value authenticates, expired or not; on `/oauth2/logout`, to the audience of a verified `id_token_hint`,
else to its `client_id`, except a page refusing the hint; on `/device/confirm`, and on the pages answering its form, to the client of its device authorization
while that is stored and unexpired; on `/login`, `/login/password` and `/login/passkey`, to the
`client_id` of an accepted return target whose path is `/oauth2/authorize`, or to the client of the device
authorization of an accepted return target that is such a device confirmation; on `/signup`, likewise by its
return target; on the second-factor, code and new-password pages, to that of the pending sign-in flow's return
target; and on the pages
of a sign-up link, to that of the return target its pending sign-up holds. Any other page, and a page naming no directory
client, SHALL show the default theme. The client SHALL serve only to pick the theme. A page reporting
an internal error, and a page whose themes cannot be read, SHALL be served in the built-in look.

#### Scenario: Client's own heading, default's message
- **WHEN** the default theme has the wordmark `ACME` and the message `Use your company account.`, crm's theme has the heading `Sign in to Sales CRM`, and `/login?return=/oauth2/authorize?client_id=crm` is served
- **THEN** the page shows `Sign in to Sales CRM`, `Use your company account.` and the tab title `Sign in · ACME`

#### Scenario: Locked field
- **WHEN** the default theme has the accent `#0b5cad` and does not let clients override the accent, crm's theme has the accent `#c2410c`, and crm's sign-in page is served
- **THEN** the page and `/theme/{crm}.css` use `#0b5cad`

#### Scenario: Signing in to the profile
- **WHEN** `/login?return=/profile/` is served while the default and crm have themes
- **THEN** the page shows the default theme

#### Scenario: Unknown client
- **WHEN** `/login?return=/oauth2/authorize?client_id=nope` is served
- **THEN** the page shows the default theme

#### Scenario: Second factor
- **WHEN** alice signs in from `/login?return=/oauth2/authorize?client_id=crm` and is sent to `/login/mfa`
- **THEN** `/login/mfa` shows crm's theme

#### Scenario: Email verification
- **WHEN** bob, whose email is not verified, signs in from `/login?return=/oauth2/authorize?client_id=crm` and is sent to `/login/code`
- **THEN** `/login/code` shows crm's theme

#### Scenario: Forgot and new password
- **WHEN** alice chooses "Forgot your password?" on crm's password page and reaches `/login/code` and `/login/password-new`
- **THEN** both pages show crm's theme

#### Scenario: Logout by hint
- **WHEN** `/oauth2/logout` carries a valid `id_token_hint` issued to crm and no `client_id`
- **THEN** the sign-out confirmation shows crm's theme

#### Scenario: Database unavailable
- **WHEN** the themes cannot be read while `/login` is served
- **THEN** the page is served in the built-in look

#### Scenario: Sign-up form
- **WHEN** `/signup?return=/oauth2/authorize?client_id=crm…` is served while crm has a theme
- **THEN** the page shows crm's theme

#### Scenario: Sign-up link
- **WHEN** nina opens the sign-up link she requested from `/signup?return=/oauth2/authorize?client_id=crm…`
- **THEN** the confirmation page shows crm's theme

#### Scenario: Password page themed
- **WHEN** alice posts her name on `/login?return=/oauth2/authorize?client_id=crm` and is sent to `/login/password`
- **THEN** `/login/password` shows crm's theme, and the band naming crm when the request is one crm registered

#### Scenario: Consent post
- **WHEN** alice chooses Allow on crm's consent page and the post is answered with the consent page again, or with the 403 page because the gate now refuses
- **THEN** that page shows crm's theme

#### Scenario: Device sign-in
- **WHEN** kubectl has a theme, and alice enters a right user code of `kubectl` at `/device` and is sent to `/login?return=/device/confirm?id=…`, then to the confirmation page
- **THEN** `/device` shows the default theme, and the sign-in page and the confirmation page show kubectl's theme
