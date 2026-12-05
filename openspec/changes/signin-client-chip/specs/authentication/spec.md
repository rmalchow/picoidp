## ADDED Requirements

### Requirement: Client band
A page of the sign-in flow SHALL begin its card, above everything else in it, with a band naming the
client the sign-in is for, when under the rule that picks a page's theme it belongs to an authorization
request, either the request on `/oauth2/authorize` itself or a return target whose path is
`/oauth2/authorize`, and that request names a client and a redirect URI registered for it, as the
authorization endpoint identifies them, at the time the page is served. Any other page, the sign-out
pages, the page reporting an internal error, and a page whose request names the built-in admin client
SHALL show no band; a band that cannot be looked up SHALL be left out and the page served otherwise
unchanged. The band SHALL show the client's logo, or a generic application icon when it has none, then
the client's display name cut with an ellipsis when it does not fit on one line, and no other visible
text; it SHALL be no link. Assistive technology SHALL read it as "Signing in to" followed by the name,
the logo being decorative. The band SHALL be independent of the page's theme: it SHALL take no theme
colour, and the theme's logo SHALL stay in the page header. The name SHALL reach the page only as
escaped text, and the logo only as an image at the client's host-relative logo URL, under the pages'
unchanged Content-Security-Policy.

#### Scenario: Client with a logo
- **WHEN** `/login?return=/oauth2/authorize?client_id=jellyfin&redirect_uri=https://jellyfin.example/sso/cb…` is served, `jellyfin` has the built-in logo `jellyfin` and `https://jellyfin.example/sso/cb` is one of its redirect URIs
- **THEN** the card begins, above the heading, with a band showing `/static/app-logos/jellyfin.svg` with an empty text alternative and the name `Jellyfin`, read by assistive technology as "Signing in to Jellyfin"

#### Scenario: Client without logo shows the generic disc
- **WHEN** the same page is served for the client `wiki`, named `Company Wiki`, which has no logo
- **THEN** the band shows the generic application icon on a muted disc and `Company Wiki`

#### Scenario: Plain /login shows no band
- **WHEN** `/login` is served without a return target, or with `return=/profile/`
- **THEN** the page shows no band

#### Scenario: Unvalidated client_id shows no band
- **WHEN** `/login?return=/oauth2/authorize?client_id=payroll` is served and no client is `payroll`, or `/login?return=/oauth2/authorize?client_id=jellyfin&redirect_uri=https://evil.example/cb` is served
- **THEN** the page shows no band, and the second page still shows jellyfin's theme

#### Scenario: Second factor and email verification
- **WHEN** alice signs in from jellyfin's validated request and is sent to `/login/mfa`, or bob, whose email is not verified, is sent to `/login/email` from it
- **THEN** that page shows the band for `Jellyfin`

#### Scenario: Sign-up
- **WHEN** nina opens `/signup` with jellyfin's validated request as return target, and later the link of the sign-up message she requested there
- **THEN** both pages show the band for `Jellyfin`

#### Scenario: Pages outside the flow
- **WHEN** `/password/forgot?return=/oauth2/authorize?client_id=jellyfin…`, the page an email verification link opens, or the sign-out confirmation for jellyfin is served
- **THEN** the page shows no band

#### Scenario: Built-in admin client
- **WHEN** `IDP_ADMIN_URL` is set and the admin app's sign-in serves `/login?return=/oauth2/authorize?client_id=idp-admin&redirect_uri=…/login/callback…`
- **THEN** the page shows no band

#### Scenario: Client removed during the flow
- **WHEN** jellyfin's redirect URI is removed while alice is on the second-factor page and she submits a wrong code
- **THEN** the page served again shows no band

#### Scenario: Theme logo and client logo
- **WHEN** jellyfin's theme has a logo and an accent, and jellyfin's sign-in page is served
- **THEN** the header shows the theme's logo, the band shows jellyfin's client logo, and the band's name is not drawn in the accent

#### Scenario: Name escaped and cut
- **WHEN** a client is named `<b>Wiki</b>` followed by 110 more characters and its sign-in page is served
- **THEN** the band shows the characters `<b>Wiki</b>` literally on one line ending in an ellipsis, and the full name is in the page's text

#### Scenario: Headers unchanged
- **WHEN** a page with a band showing an uploaded logo is served
- **THEN** the logo is `/client-logos/{id}?v=…` on the page's own origin, and the Content-Security-Policy is the one of the same page without a band
