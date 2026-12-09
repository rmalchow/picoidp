## ADDED Requirements

### Requirement: Consent page
The consent page SHALL be served with status 200 and SHALL show, in its card, the client band, a
downward arrow hidden from assistive technology, the user's card (avatar or else initial, display
name and username, no control), one row for each effective scope of the request except `openid`, in
the order `profile`, `email`, `groups`, `offline_access`, each an icon hidden from assistive technology
beside its words (Name, Email, Groups, Stay signed in), and one form with the buttons Deny and Allow
side by side, Allow the primary. Its heading, read only by assistive technology, and its title SHALL
ask whether to allow the client by its name. It SHALL show no theme message and no other text. The
form SHALL post to `POST /oauth2/consent` the form token bound to the browser token, the answer, and,
sealed by the idp for one hour, the authorization request with its `max_age` and choice mark, the
session the page was shown to, that session's user and the effective scopes shown. A post SHALL be
refused with 403, storing nothing, when it is cross-origin, when its sealed value does not
authenticate as one the idp sealed for this form, and when the browser holds a valid session for the
request's client other than the sealed one. A post whose sealed value has expired, or whose form token
does not match while the browser's valid session for the client is the sealed one, SHALL store
nothing and redirect with 303 to the sealed request with its `max_age` and without its choice mark;
any other post whose form token does not match SHALL be refused with 403 as an expired form.

#### Scenario: Page in few words
- **WHEN** the consent page is served for `notes`, named `Notes`, and alice, display name `Alice Smith`, for `openid profile email offline_access`, under a theme that sets a message
- **THEN** the card shows the band for `Notes`, an arrow, alice's card with `Alice Smith` and `alice`, the rows Name, Email and Stay signed in in that order, Deny and Allow, a heading read only by assistive technology as "Allow Notes?", the title "Allow Notes?", and no message and no other sentence

#### Scenario: openid alone
- **WHEN** the consent page is served for a request of `notes` for `openid`
- **THEN** it shows the band, the arrow, the user's card and the buttons, and no row

#### Scenario: Scopes in the form cannot be changed
- **WHEN** alice's consent page for `notes` for `openid email` is open and the sealed value is posted with one byte altered and Allow
- **THEN** the post is refused with 403 and no consent is stored

#### Scenario: Another session
- **WHEN** alice's consent page for `notes` is open in one tab, she signs in as bob in another, and then chooses Allow in the first
- **THEN** the post is refused with 403, and no consent is stored for alice or bob

#### Scenario: Token stale, session unchanged
- **WHEN** alice's consent page for `notes` is open in one tab, she signs in as alice for wiki in another, and then chooses Allow in the first
- **THEN** no consent is stored and the response redirects with 303 to `notes`'s request, which shows the consent page again

#### Scenario: Expired form
- **WHEN** alice chooses Allow on a consent page served 61 minutes earlier for Harbor's request with `max_age=86400` and her choice mark
- **THEN** no consent is stored and the response redirects with 303 to Harbor's request with `max_age=86400` and without `idp_chosen`

#### Scenario: Forged seal
- **WHEN** a same-origin post to `/oauth2/consent` with a matching form token carries a value sealed under another key
- **THEN** it is refused with 403 and no consent is stored

## MODIFIED Requirements

### Requirement: Cross-site request forgery
Every request with a method other than GET, HEAD or OPTIONS to the pages SHALL be refused with 403 when
the browser marks it as cross-origin (`Sec-Fetch-Site`, or `Origin` not matching the host). The forms that
act on a session (sign-out, the session card of the account choice, and the consent form) SHALL also carry a token bound
to the browser token, the same for the forms of every application in that browser, and SHALL be refused with 403 without a matching one; a form
loaded before a sign-in in another tab issued a new browser token SHALL be refused that way, as an
expired form, except a consent form, which SHALL be answered as the consent page requirement says. The forms of the sign-in page's remembered account (Continue and forget) SHALL also
carry a token bound to that remembered sign-in's id under a key of the idp, which stays valid while the
remembered sign-in does, and SHALL be refused with 403 without a matching one. The sign-in,
second-factor, passkey sign-in, code, "Forgot your
password?", new-password, resume and sign-up forms, the confirmation of a sign-up link included, SHALL be protected by the cross-origin check only, whether or not the request carries a
session.

#### Scenario: Cross-site post
- **WHEN** `POST /login` arrives with `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403

#### Scenario: Cross-site second factor
- **WHEN** `POST /login/mfa` arrives with a valid pending sign-in and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403 and no session is created

#### Scenario: Cross-site email code
- **WHEN** `POST /login/code` arrives with a valid pending sign-in flow, the correct code and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403, no session is created and the email stays unverified

#### Scenario: Missing form token
- **WHEN** a signed-in user's `POST /logout` carries no CSRF token
- **THEN** it is refused with 403 and the session still exists

#### Scenario: Cross-site sign-up confirmation
- **WHEN** `POST /signup/verify` arrives with a valid token and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403, and no user and no session are created

#### Scenario: Form older than another tab's sign-in
- **WHEN** alice opens the sign-out form of My profile, signs in for wiki in another tab, and then posts the first form
- **THEN** it is refused with 403 as an expired form and her session for My profile still exists

#### Scenario: Cross-site resume
- **WHEN** `POST /login/resume` arrives with a valid challenge and signature and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403, no session is made and the challenge stays unused

#### Scenario: Forget without its token
- **WHEN** `POST /login/forget` arrives from the same origin with alice's remembered cookie and no matching token
- **THEN** it is refused with 403 and her remembered sign-in is still valid

#### Scenario: Forget after a resume in another tab
- **WHEN** alice opens the sign-in page with her card, her remembered sign-in is resumed in another tab, and she then presses × on the first page
- **THEN** her remembered sign-in is forgotten

#### Scenario: Continue without its token
- **WHEN** `POST /login/continue` arrives from the same origin with alice's remembered cookie and no matching token
- **THEN** it is refused with 403 and no challenge is issued

#### Scenario: Session card without its token
- **WHEN** `POST /login/choose` arrives from the same origin with Harbor's request, from a browser holding bob's session for Harbor, and no matching token
- **THEN** it is refused with 403 and no mark is made

#### Scenario: Consent without its token
- **WHEN** `POST /oauth2/consent` arrives from the same origin with alice's valid sealed request for `notes`, Allow, and no matching token
- **THEN** it is refused with 403 and no consent is stored

### Requirement: Sign-in page wording
The server-rendered sign-in, sign-up and notice pages SHALL say what is asked or shown by what they
show: one heading, the controls of one question, and no explanatory sentence under the heading, except
one short sentence for what the page cannot show (that only a passkey is accepted where a held factor
is left out, what an application requires of a signed-in user). A page that continues a flow for a
known name SHALL show that name at the top of the card as a chip, a link holding the name's initial and
the name, leading where the page's way back leads, which it replaces, and named to assistive technology
by "Not" and the name, or "Cancel" and the name where the way back leaves for the return target (an
enrolment link of a signed-in user); a chip without a name SHALL read "Back". Every icon SHALL be
hidden from assistive technology beside visible words, or carry an accessible name of its own. Further
detail SHALL be given only in the page's error or notice, or in an accessible name where assistive
technology needs words the eye does not. The primary action SHALL be the full-width button under the
input, except on the account choice, which has no input and no such button: its cards are its controls,
and it SHALL NOT show the theme's message; and except on the consent page, which has no input,
whose Deny and Allow share one row, and whose heading is read only by assistive technology.

#### Scenario: Name as a chip
- **WHEN** the password page is served for `alice` with the return target `/profile/`
- **THEN** the card begins with a link to `/login?return=%2Fprofile%2F` showing `A` and `alice`, read as "Not alice?", and the page has no other link back to `/login`

#### Scenario: Locked name
- **WHEN** alice, signed in, opens `/login?enrol=totp&return=/profile/security`
- **THEN** the chip shows `alice`, leads to `/profile/security` and is read as "Cancel, alice"

#### Scenario: Locked name on later pages
- **WHEN** alice, signed in and holding a TOTP secret, follows `/login?enrol=password&return=/profile/security` and reaches `/login/mfa` after her password, or bob, signed in with his password alone and holding no second factor, follows `/login?enrol=totp&return=/profile/security` and reaches `/login/code` for the confirm code
- **THEN** that page's chip leads to `/profile/security` and is read as "Cancel, alice" or "Cancel, bob"

#### Scenario: Name not held
- **WHEN** the password page is served for a name over its maximum, held as an empty name
- **THEN** its chip shows "Back" and no initial, and leads to `/login`

#### Scenario: No explanation under the heading
- **WHEN** the authenticator app's set-up page is served
- **THEN** it shows the heading "Add an authenticator app", the QR code, the key behind "Can't scan? Show the key" and the field "Code from your app", and no sentence under the heading

#### Scenario: Detail in the error
- **WHEN** a wrong code is posted to `/login/code`
- **THEN** the error, not the page before it, says that a code is valid for 10 minutes

#### Scenario: Decorative icons
- **WHEN** the code page is served
- **THEN** its envelope icon is hidden from assistive technology, and the code field's accessible name is "Code, 6 digits"

#### Scenario: Refused by an application
- **WHEN** bob, signed in for wiki, is refused by wiki's client gate
- **THEN** the 403 page shows a no-entry sign hidden from assistive technology, bob's avatar or initials with his display name and username, "No access to Team wiki" and "Sign out", and no further sentence

#### Scenario: Account choice in few words
- **WHEN** the account choice is served for Harbor's request with alice's card, under a theme that sets a message
- **THEN** the page shows its heading, the card with its ×, the card "Another account", and no input, no full-width button, no message and no other sentence

#### Scenario: Consent in few words
- **WHEN** the consent page is served for Notes's request for `openid email`
- **THEN** it shows no visible heading, no sentence, the row Email, and Deny and Allow side by side, Allow filled

### Requirement: Client band
A page of the sign-in flow SHALL begin its card, above everything else in it, with a band naming the
client when the page continues an authorization request, being that request on `/oauth2/authorize`, the
request a consent form carries, or carrying it as its return target, and the request names a client and one of that client's registered
redirect URIs, as the authorization endpoint identifies them at the time the page is served. Any other
page, the sign-out pages, the page reporting an internal error, and a page whose request names the
built-in admin client SHALL show no band; a band whose client cannot be read SHALL be left out and the
page served otherwise unchanged. The band SHALL show the client's logo, or a generic application icon
when it has none, then the client's display name on one line, cut with an ellipsis when it does not
fit, and no other visible text; it SHALL be no link. Assistive technology SHALL read it as "Creating an
account for" followed by the name on the sign-up pages and as "Signing in to" followed by the name on
every other page, the logo being decorative. The band SHALL take no colour from the page's theme, and
the theme's logo SHALL stay in the page header. The name SHALL reach the page only as escaped text, and
the logo only as an image at the client's host-relative logo URL, under the pages' unchanged
Content-Security-Policy.

#### Scenario: Client with a logo
- **WHEN** `/login?return=/oauth2/authorize?client_id=jellyfin&redirect_uri=https://jellyfin.example/sso/cb…` is served, `jellyfin` has the built-in logo `jellyfin` and `https://jellyfin.example/sso/cb` is one of its redirect URIs
- **THEN** the card begins, above the heading, with a band showing `/static/app-logos/jellyfin.svg` with an empty text alternative and the name `Jellyfin`, read by assistive technology as "Signing in to Jellyfin"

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

### Requirement: Page top bar
Every server-rendered page SHALL begin with a top bar across the window's full width, drawn to the same
written values as the profile and admin apps' top bar: height, padding, bottom border, opaque background,
no shadow. Its left SHALL hold the brand the theming capability defines, linking to `/`. When a page of the
sign-in flow is rendered for a browser holding a valid session for the page's application, that of its
return target, that of the client of the request a consent form carries, or for the session the
response makes, its right SHALL hold
the user's avatar, or else their initials, and display name as one control that opens, without script, a
menu offering "My profile" (`/profile/`) and "Sign out" (`/logout`, carrying the page's return target
when it has one); otherwise, and on the attributions page,
which is the same for every visitor, the right SHALL be empty. The
card SHALL stay below the bar, the client band inside the card; on a narrow window the card SHALL start
directly below the bar.

#### Scenario: Signed out
- **WHEN** `/login` is served to a request without a session
- **THEN** the top bar holds the brand and no account menu

#### Scenario: Signed in
- **WHEN** alice, signed in to My profile, opens `/logout`
- **THEN** the top bar's right holds her avatar or initials and display name, opening a menu with "My profile" and "Sign out"

#### Scenario: Signed in to another application only
- **WHEN** alice's browser holds only a session for wiki and opens `/login?return=/profile/`
- **THEN** the top bar holds the brand and no account menu

#### Scenario: Session started by the page's response
- **WHEN** bob completes his first authenticator in a sign-in and is shown his recovery codes
- **THEN** that page carries the account menu

#### Scenario: Phone
- **WHEN** `/login` is shown 390 pixels wide
- **THEN** the card starts directly below the top bar, not centred in the window

#### Scenario: Page answering the consent form
- **WHEN** alice, holding a session for `notes`, chooses Allow on the consent page and the post is answered with the consent page again
- **THEN** that page's top bar holds her account menu, its "Sign out" carrying `notes`'s request as return target
