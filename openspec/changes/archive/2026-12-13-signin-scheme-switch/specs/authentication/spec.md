## MODIFIED Requirements

### Requirement: Page responses
Every server-rendered page SHALL be sent with `Cache-Control: no-store`, `Referrer-Policy: no-referrer`,
`X-Content-Type-Options: nosniff` and a Content-Security-Policy allowing only the idp's own stylesheets,
images and fonts, no inline style and no framing, and scripts from the idp itself and no inline script. Without scripts, every
sign-in method except passkeys SHALL work, "Remember me" SHALL NOT be shown, a resume SHALL lead to the
password page, the recovery codes page SHALL work except its copy button, and the scheme switch, each
of which SHALL then not be shown.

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

#### Scenario: Page without a page script of its own
- **WHEN** `/logout` is served
- **THEN** its Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`

### Requirement: Page top bar
Every server-rendered page SHALL begin with a top bar across the window's full width, drawn to the same
written values as the profile and admin apps' top bar: height, padding, bottom border, opaque
background, and a slight shadow below it in the light colour scheme, none in the dark. Its left SHALL hold the brand the theming capability defines, linking to `/`.

Its right SHALL hold a scheme switch: one button, shown only where scripts run, naming and showing the
other colour scheme ("Dark mode" with a moon in the light scheme, "Light mode" with a sun in the dark
one). Choosing it SHALL switch the page at once and store the choice in the browser under the same name
as the profile and admin apps' theme switch, so that each sets it for the other on the same host. A
stored choice SHALL apply before the page is first drawn; without one the page SHALL follow the system's
colour scheme.

Its right SHALL hold an account menu when a page of the sign-in flow is rendered for a browser holding
a valid session for the page's application (that of its return target, or that of the client of the
request a consent form carries), or for the session the response makes. The account menu SHALL be the
user's avatar, or else their initials, and display name as one control that opens, without script, a
menu offering "My profile" (`/profile/`) and "Sign out" (`/logout`, carrying the page's return target
when it has one). Otherwise, and on the attributions page, the top bar SHALL hold no account menu.

The card SHALL stay below the bar, the client band inside the card; on a narrow window the card SHALL
start directly below the bar.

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

#### Scenario: Switching
- **WHEN** a browser whose system uses the light scheme, with nothing stored, shows `/login` and the switch is chosen
- **THEN** the page turns dark at once, the switch then names "Light mode", and `/login/code` opened next is dark from its first frame

#### Scenario: Choice shared with My profile
- **WHEN** alice chooses Dark mode in My profile's account menu and later opens `/login` on the same host
- **THEN** the sign-in page is dark although her system uses the light scheme

#### Scenario: Without scripts
- **WHEN** `/login` is shown in a browser that runs no scripts and whose system uses the dark scheme
- **THEN** the page is dark and the top bar shows no scheme switch
