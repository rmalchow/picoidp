## MODIFIED Requirements

### Requirement: Client band
A page of the sign-in flow SHALL begin its card, above everything else in it, with a band naming the
client when the page continues:
an authorization request (that request on `/oauth2/authorize`, the request a consent form carries, or a
page carrying it as its return target) that names a client and one of that client's registered redirect
URIs, as the authorization endpoint identifies them when the page is served; or a device confirmation
(the device confirmation page, a page answering its form, or a page carrying the confirmation as its
return target) of a device authorization stored and unexpired when the page is served.
Any other page, the sign-out pages, the page reporting an internal error, and a page whose request names
the built-in admin client SHALL show no band. A band whose client cannot be read SHALL be left out, the
page served otherwise unchanged.
The band SHALL show the client's logo, or a generic application icon when it has none, then the
client's display name on one line, cut with an ellipsis when it does not fit, and no other visible
text; it SHALL be no link. Assistive technology SHALL read it as "Creating an account for" and the name
on the sign-up pages and as "Signing in to" and the name on every other page, the logo being
decorative. The band SHALL take no colour from the page's theme; the theme's logo SHALL stay in the
page header. The name SHALL reach the page only as escaped text, and the logo only as an image at the
client's host-relative logo URL, under the pages' unchanged Content-Security-Policy.

#### Scenario: Client with a logo
- **WHEN** `/login?return=/oauth2/authorize?client_id=jellyfin&redirect_uri=https://jellyfin.example/sso/cb…` is served, `jellyfin` has an uploaded logo and `https://jellyfin.example/sso/cb` is one of its redirect URIs
- **THEN** the card begins, above the heading, with a band showing `/client-logos/{jellyfin}?v=…` with an empty text alternative and the name `Jellyfin`, read by assistive technology as "Signing in to Jellyfin"

#### Scenario: Client without logo shows the generic disc
- **WHEN** the same page is served for the client `wiki`, named `Company Wiki`, which has no logo
- **THEN** the band shows the generic application icon on a muted disc and `Company Wiki`

#### Scenario: Unvalidated request shows no band
- **WHEN** `/login?return=/oauth2/authorize?client_id=payroll` is served and no client is `payroll`, or `/login?return=/oauth2/authorize?client_id=jellyfin&redirect_uri=https://evil.example/cb` is served
- **THEN** the page shows no band, and the second page still shows jellyfin's theme

#### Scenario: Later pages of the flow
- **WHEN** alice signs in from jellyfin's validated request and is sent to `/login/mfa`, bob is sent to `/login/code` or `/login/password-new` from it, or carol's session is stepped up at `/login/mfa?return=` that request
- **THEN** that page shows the band for `Jellyfin`, read as "Signing in to Jellyfin"

#### Scenario: Sign-up pages
- **WHEN** nina opens `/signup` with jellyfin's validated request as return target, and later the link of the sign-up message she requested there
- **THEN** both pages show the band for `Jellyfin`, read as "Creating an account for Jellyfin"

#### Scenario: Pages without a band
- **WHEN** `/login` without a return target, `/login?return=/profile/`, or the sign-out confirmation for jellyfin is served
- **THEN** the page shows no band

#### Scenario: Built-in admin client
- **WHEN** `IDP_ADMIN_URL` is set and the admin app's sign-in serves `/login?return=/oauth2/authorize?client_id=idp-admin&redirect_uri=…/admin/login/callback…`
- **THEN** the page shows no band

#### Scenario: Client changed during the flow
- **WHEN** jellyfin's redirect URI is removed while alice is on the second-factor page and she submits a wrong code
- **THEN** the page served again shows no band

#### Scenario: Band beside a themed page
- **WHEN** jellyfin's theme has a logo and an accent, jellyfin has an uploaded logo, and jellyfin's sign-in page is served
- **THEN** the header shows the theme's logo, the band shows `/client-logos/{id}?v=…` on the page's own origin with its name not drawn in the accent, and the Content-Security-Policy is the one of the same page without a band

#### Scenario: Name escaped and cut
- **WHEN** a client is named `<b>Wiki</b>` followed by 110 more characters and its sign-in page is served
- **THEN** the band shows the characters `<b>Wiki</b>` literally on one line ending in an ellipsis, and the full name is in the page's text

#### Scenario: Consent pages
- **WHEN** the consent page for jellyfin's validated request is served, and its post is answered with the 403 page because the gate now refuses
- **THEN** both pages show the band for `Jellyfin`, read as "Signing in to Jellyfin"

#### Scenario: Device sign-in
- **WHEN** alice enters a right user code of `kubectl`, named `kubectl`, and is sent to `/login?return=/device/confirm?id=…`, then to `/login/mfa`, then to the confirmation page
- **THEN** each of these pages shows the band for `kubectl`, read as "Signing in to kubectl"

#### Scenario: Device code page
- **WHEN** `/device` is served, with or without `user_code`
- **THEN** the page shows no band
