## ADDED Requirements

### Requirement: Device code page
`GET /device` SHALL serve, under the heading "Sign in on a device", a form taking a user code in two fields of
four characters joined by a dash, both posted as `code` and joined by the server, the first also taking a
whole code; its script SHALL spread a pasted code over both fields. With a `user_code` parameter the fields
SHALL be prefilled with it and nothing else SHALL happen. The page SHALL work without scripts. A post SHALL
be compared without case, white space and dashes; an entry that is not then eight letters of the user code
alphabet SHALL be answered with 400 and an error giving the form of a code, without being counted or looked
up. Every other entry SHALL be counted under the sign-in throttle before it is looked up. An entry that is
not the user code of a pending, unexpired device authorization SHALL be answered with 401 and the error "That
code was not accepted. Check the code on your device; a code is valid for 10 minutes.", the same whatever the
reason and whichever client a code belongs to. A right code SHALL bind the authorization to
the browser that entered it, through the cookie `__Host-idp_device` (`Path=/`, `Secure`, `HttpOnly`,
`SameSite=Lax`, 10 minutes, 256 random bits, kept when the browser already holds a valid one), whose value the
authorization holds only as a hash, replacing an earlier binding; and SHALL redirect with 303 to
`/device/confirm?id=` followed by that authorization's id. The language picker of a page answering a post of
`/device` SHALL lead to `/device` with `lang` and nothing else.

#### Scenario: Code typed
- **WHEN** alice posts `kdrt wqpl` to `/device` while `KDRT-WQPL` is the user code of a pending authorization of `kubectl`
- **THEN** the response redirects with 303 to `/device/confirm?id=` followed by that authorization's id

#### Scenario: Prefilled from the device's link
- **WHEN** alice opens `/device?user_code=KDRT-WQPL`
- **THEN** the two fields hold `KDRT` and `WQPL`, nothing is counted or looked up, and the authorization stays pending

#### Scenario: Wrong code says nothing
- **WHEN** `/device` is posted an expired code of `kubectl`, a denied code of `tv`, and a code no authorization has
- **THEN** the three responses are 401 with the same page and error, naming no application

#### Scenario: Malformed code
- **WHEN** `/device` is posted `KDRT-WQP`
- **THEN** the response is 400 with an error saying that a device code is 8 letters, such as `BCDF-GHJK`, and nothing is counted

#### Scenario: Bound to the browser
- **WHEN** alice posts a right code to `/device`
- **THEN** the response sets `__Host-idp_device` with `Secure`, `HttpOnly` and `SameSite=Lax`, and no column holds its value in plain text

#### Scenario: Picker after a wrong code
- **WHEN** a wrong code re-renders `/device` in English
- **THEN** its "Deutsch" link leads to `/device?lang=de` and carries no code

#### Scenario: Without scripts
- **WHEN** alice, without scripts, types `KDRT-WQPL` into the first field and leaves the second empty
- **THEN** the code is accepted

### Requirement: Device confirmation page
The device confirmation page SHALL be served with status 200 and SHALL show, in its card, the client band, the
heading "Sign in to" followed by the client's name and "on a device?", which is also its title, the user's
card as on the consent page, the consent page's rows for every effective scope except `openid`, the sentence
"Only allow this if you started it yourself, just now, on a device in front of you.", and one form with the
buttons Deny and Allow side by side, Allow the primary. The form SHALL post to `POST /device/confirm` the
authorization's id, the session the page was shown to, the effective scopes shown, the answer and the form
token bound to the browser token. A post SHALL be refused with 403, deciding nothing, when it is
cross-origin or when the browser holds a valid session for the authorization's client other than the one
shown; a post whose form token does not match while that session is the one shown SHALL decide nothing and
redirect with 303 to the confirmation; any other post whose form token does not match SHALL be refused with
403 as an expired form. Allow SHALL be answered, once approved, with a page saying "Your device is signed in.
You can close this page."; Deny, once it denied the authorization, with a page saying "Cancelled. Your device was
not signed in."; an answer for an authorization unknown, expired or no longer pending with a page saying "This
code has expired or was already used. Start again on your device." The language picker of a page answering a
post of `/device/confirm` SHALL lead to `/device` with `lang` once the post approved or denied the
authorization or found it no longer pending, and otherwise to `/device/confirm?id=…` with `lang`; neither SHALL
carry the form token.

#### Scenario: Page for kubectl
- **WHEN** the confirmation page is served for `kubectl`'s authorization for `openid offline_access` and alice, display name `Alice Smith`
- **THEN** the card shows the band for `kubectl`, the heading "Sign in to kubectl on a device?", alice's card with `Alice Smith` and `alice`, the row Stay signed in, the sentence beginning "Only allow this if you started it yourself", Deny and Allow

#### Scenario: Another session
- **WHEN** alice's confirmation page for `kubectl` is open in one tab, she signs out of `kubectl` and signs in as bob in another, and then chooses Allow in the first
- **THEN** the post is refused with 403 and the authorization stays pending

#### Scenario: Token stale, session unchanged
- **WHEN** alice's confirmation page for `kubectl` is open in one tab, she signs in for wiki in another, and then chooses Allow in the first
- **THEN** nothing is decided and the response redirects with 303 to the confirmation, which shows the page again

#### Scenario: In German
- **WHEN** the device code page and the confirmation page for `kubectl` are rendered in German
- **THEN** their headings, the warning, the buttons and every notice are German, and the placeholders are `BCDF` and `GHJK`

#### Scenario: After Allow
- **WHEN** alice chooses Allow and the authorization is approved
- **THEN** the page says "Your device is signed in. You can close this page."

## MODIFIED Requirements

### Requirement: Sign-in throttle
Sign-in attempts SHALL be counted in memory per account name as entered and per client address, TOTP and
recovery-code attempts per user and per client address, mail code entries per name as entered together
with the client address, passkey answers per client address, and sign-up requests per
email address as entered and per client address, the client-address count of sign-up being
kept apart from those of sign-in; "Forgot your password?" requests SHALL be counted per client address; user code entries on the device code
page SHALL be counted per client address on a count of their own, apart from every other count. Posts of a name alone to the first sign-in
page SHALL be counted per client address on a count of their own, apart from every other count: at most
30 SHALL be admitted in a minute, counted from the first, and a further one SHALL be refused with 429 until
that minute has passed; this count SHALL never be taken back by a success and SHALL NOT delay a password,
code or passkey check. An empty
account name or sign-up email address, or one over its maximum under the form request limits, SHALL be
counted per client address only. An attempt SHALL be counted when it is admitted, so that concurrent attempts cannot pass
together. After five counted failures of a key, the next attempt on it SHALL be refused without checking
the password, code or passkey, and without sending any email, with status 429, until a delay has passed
since the last counted attempt: one second after the fifth, doubling with each further one, up to one
minute for an account name, a mail code's name or a sign-up's email address, and
fifteen minutes for a user's second-factor count and an address, the device code page's included. A success SHALL clear the count of
the key it succeeded on and SHALL NOT add to the address's, except that a right user code SHALL only take back its
own entry from the device code page's count; a correct password of a user awaiting approval SHALL count as a
success; a correct password SHALL NOT clear the user's second-factor count; every admitted sign-up
request SHALL count as a failure. A user's second-factor count SHALL be forgotten only on a success on it or
24 hours after its last counted attempt, and the device code page's count only 24 hours after its last counted
entry; any other count
SHALL be forgotten fifteen minutes after its delay has run out. Accounts SHALL NOT be locked.

#### Scenario: Sixth attempt too soon
- **WHEN** a sixth sign-in for `alice` arrives within one second of the fifth failure
- **THEN** it is refused with 429 without the password being checked

#### Scenario: Parallel attempts
- **WHEN** ten sign-ins for `alice` arrive at once after five failures and the delay has passed
- **THEN** one password is checked and the others are refused with 429

#### Scenario: After the delay
- **WHEN** the correct password for `alice` arrives after the delay has passed
- **THEN** the sign-in succeeds

#### Scenario: Second-factor guesses
- **WHEN** a sixth TOTP code for alice arrives at `/login/mfa` within one second of the fifth wrong one
- **THEN** it is refused with 429 without the code being checked

#### Scenario: Second-factor count kept
- **WHEN** an hour after ten wrong TOTP codes for alice another wrong code arrives, and then another at once
- **THEN** the second is refused with 429

#### Scenario: Mail code guesses
- **WHEN** a sixth code for `bob` arrives at `/login/code` from one client address within one second of the fifth wrong one
- **THEN** it is refused with 429 without the code being checked

#### Scenario: Sign-up mails to one address
- **WHEN** a sixth sign-up for `nina@example.org` arrives within one second of the fifth
- **THEN** it is refused with 429 and no email is sent

#### Scenario: Sign-ups do not slow sign-ins
- **WHEN** ten sign-ups arrive from one client address within a second, and then alice signs in from that address with her correct password
- **THEN** her sign-in is not refused with 429

#### Scenario: Over-long names are not keys
- **WHEN** fifty sign-ins with fifty different names of 300 characters arrive from one client address
- **THEN** those admitted are counted on that address only, and no account name count holds any of the names

#### Scenario: First page limit
- **WHEN** a 31st name is posted alone to `/login` from one client address within a minute of the first
- **THEN** it is refused with 429 and a `Retry-After` header, and alice's correct password posted from that address to `/login/password` still signs her in

#### Scenario: Device code guesses
- **WHEN** a sixth wrong user code arrives at `/device` from one client address within one second of the fifth
- **THEN** it is refused with 429 without any device authorization being looked up

#### Scenario: Device codes do not slow sign-ins
- **WHEN** ten wrong user codes arrive at `/device` from one client address, and then alice signs in from that address with her correct password
- **THEN** her sign-in is not refused with 429

#### Scenario: Device code count kept
- **WHEN** an hour after ten wrong user codes from one client address another wrong one arrives from it, and then another at once
- **THEN** the second is refused with 429

#### Scenario: Own right code does not reset
- **WHEN** after five wrong user codes from one client address a right code of the same address's own pending authorization is entered, and then a wrong one within one second
- **THEN** the wrong one is refused with 429

#### Scenario: Malformed user code not counted
- **WHEN** `KDRT-WQPA`, which holds a vowel, is posted to `/device` twenty times from one client address
- **THEN** none is refused with 429 and none is counted

### Requirement: Cross-site request forgery
Every request with a method other than GET, HEAD or OPTIONS to the pages SHALL be refused with 403 when
the browser marks it as cross-origin (`Sec-Fetch-Site`, or `Origin` not matching the host). The forms that
act on a session (sign-out, the session card of the account choice, the consent form and the device
confirmation form) SHALL also carry a token bound
to the browser token, the same for the forms of every application in that browser, and SHALL be refused with 403 without a matching one; a form
loaded before a sign-in in another tab issued a new browser token SHALL be refused that way, as an
expired form, except a consent form and a device confirmation form, which SHALL be answered as the consent
page and device confirmation page requirements say. The forms of the sign-in page's remembered account (Continue and forget) SHALL also
carry a token bound to that remembered sign-in's id under a key of the idp, which stays valid while the
remembered sign-in does, and SHALL be refused with 403 without a matching one. The sign-in,
second-factor, passkey sign-in, code, "Forgot your
password?", new-password, resume, sign-up and device code forms, the confirmation of a sign-up link included, SHALL be protected by the cross-origin check only, whether or not the request carries a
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

#### Scenario: Cross-site device code
- **WHEN** `POST /device` arrives with a right user code and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403 and no device authorization is looked up

#### Scenario: Device confirmation without its token
- **WHEN** `POST /device/confirm` arrives from the same origin with Allow for a pending authorization of `kubectl`, from a browser holding a session for `kubectl` other than the one the form names, and no matching token
- **THEN** it is refused with 403 and the authorization stays pending

### Requirement: Page responses
Every server-rendered page SHALL be sent with `Cache-Control: no-store`, `Referrer-Policy: no-referrer`,
`X-Content-Type-Options: nosniff` and a Content-Security-Policy allowing only the idp's own stylesheets,
images and fonts, no inline style and no framing. It SHALL allow no scripts, except that the pages
offering a passkey, the pages offering "Remember me", the resume page, the recovery codes page, the code page and the device
code page SHALL allow scripts from the idp itself, and no inline script. Without scripts, every
sign-in method except passkeys SHALL work, "Remember me" SHALL NOT be shown, a resume SHALL lead to the
password page, and the recovery codes page SHALL work except its copy
button, which SHALL then not be shown.

#### Scenario: Code page
- **WHEN** `/login/code` is served
- **THEN** the response carries `Referrer-Policy: no-referrer` and `Cache-Control: no-store`, and its Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`

#### Scenario: Sign-in page
- **WHEN** `/login` is served
- **THEN** its Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`

#### Scenario: Recovery codes page
- **WHEN** the recovery codes are shown after a first second factor
- **THEN** the page's Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`, and its copy button is hidden until the script shows it

#### Scenario: Themed sign-in page
- **WHEN** `/login` is served with a theme that sets an accent, a logo and a background
- **THEN** its Content-Security-Policy is the same as without a theme, `style-src 'self'` and `img-src 'self'` and no `'unsafe-inline'`

#### Scenario: Resume and new password pages
- **WHEN** `/login/resume` or `/login/password-new` is served
- **THEN** its Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`, and the page loads its script from `/static/remember.js`

#### Scenario: Device code page
- **WHEN** `/device` is served
- **THEN** its Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`, and the page loads its script from `/static/code.js`

### Requirement: Session per application
Every session SHALL be for exactly one application: a client, the admin app (the built-in client
`idp-admin`), or My profile. The application of a return target SHALL be the client named by
`client_id` when the target is an authorization request (`/oauth2/authorize?…`) of a known client, the
admin app for `idp-admin`, the client of the device authorization when the target is a device
confirmation (`/device/confirm?id=…`) of a stored, unexpired one, and My profile for every other target. A sign-in, a step-up, an enrolment
link and `/logout` SHALL act on the browser's session for the application of their return target;
`/`, `/profile/` and `/api/me/` on the session for My profile; the authorization endpoint on the session
for its client; the device confirmation on the session for its authorization's client. A session SHALL NOT be used for another application: a browser without a session for
an application SHALL be treated as signed out there, whatever other sessions it holds.

#### Scenario: My profile does not open the wiki
- **WHEN** bob signs in at `/login?return=/profile/` and then opens wiki, which sends him to `/oauth2/authorize?client_id=wiki…`
- **THEN** the response redirects to `/login` with wiki's request as return target

#### Scenario: Two applications, two sign-ins
- **WHEN** bob then signs in at that page
- **THEN** his browser holds a session for My profile and one for wiki, and wiki's next authorization request issues a code without a form

#### Scenario: Administration is its own application
- **WHEN** carol, holding a session for My profile, chooses "Administration" in My profile
- **THEN** the admin app's entry leads to the sign-in page whose return target is the admin app's authorization request

#### Scenario: Unknown client in the return target
- **WHEN** alice signs in at `/login?return=/oauth2/authorize?client_id=nosuch…`
- **THEN** the session made is for My profile

#### Scenario: Device confirmation
- **WHEN** bob, holding a session for My profile only, enters a right user code of `kubectl` at `/device` and signs in at the page he is sent to
- **THEN** his browser holds a session for My profile and one for `kubectl`

#### Scenario: Unknown device authorization in the return target
- **WHEN** alice signs in at `/login?return=/device/confirm?id=` followed by an id no device authorization has
- **THEN** the session made is for My profile

### Requirement: Client band
A page of the sign-in flow SHALL begin its card, above everything else in it, with a band naming the
client when the page continues an authorization request, being that request on `/oauth2/authorize`, the
request a consent form carries, or carrying it as its return target, and the request names a client and one of that client's registered
redirect URIs, as the authorization endpoint identifies them at the time the page is served; and when the
page continues a device confirmation, being the device confirmation page or a page answering its form, or
carrying the confirmation as its return target, of a device authorization stored and unexpired at that time. Any other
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

#### Scenario: Device sign-in
- **WHEN** alice enters a right user code of `kubectl`, named `kubectl`, and is sent to `/login?return=/device/confirm?id=…`, then to `/login/mfa`, then to the confirmation page
- **THEN** each of these pages shows the band for `kubectl`, read as "Signing in to kubectl"

#### Scenario: Device code page
- **WHEN** `/device` is served, with or without `user_code`
- **THEN** the page shows no band
